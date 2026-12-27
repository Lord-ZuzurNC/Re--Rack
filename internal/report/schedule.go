package report

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/logging"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// Specs are the cron specs of the cadences, in UTC: every day, every Sunday,
// every 1st of the month, at midnight (SPEC §12). REPORT_DAILY_SPEC,
// REPORT_WEEKLY_SPEC and REPORT_MONTHLY_SPEC replace one, e.g. so an
// end-to-end run can watch a schedule fire in seconds.
func Specs(getenv func(string) string) map[string]string {
	s := map[string]string{"daily": "@daily", "weekly": "@weekly", "monthly": "@monthly"}
	for cadence := range s {
		if v := getenv("REPORT_" + strings.ToUpper(cadence) + "_SPEC"); v != "" {
			s[cadence] = v
		}
	}
	return s
}

// Recipients of a report of project (0: global) are the accounts that may view
// it (authz.CanReport: every admin, and on a project every holder of a role
// on it, never a viewer) and have logged in at least once (SPEC §12).
func Recipients(tx *gorm.DB, project uint) ([]models.Account, error) {
	var to []models.Account
	err := tx.Where("last_login_at IS NOT NULL AND NOT deactivated").
		Where("global_role = ? OR (global_role <> ? AND id IN (?))", models.RoleAdmin, models.RoleViewer,
			tx.Model(&models.ProjectMembership{}).Select("account_id").Where("project_id = ?", project)).
		Order("id").Find(&to).Error
	return to, err
}

// Runner generates the scheduled reports of a cadence when it comes round.
// Specs (see Specs) tells when a schedule runs next; PublicURL, the address
// users open the app at, is where the mails link to.
type Runner struct {
	DB        *gorm.DB
	Mailer    mail.Mailer
	Now       func() time.Time
	Specs     map[string]string
	PublicURL string
}

// Run generates every schedule of cadence that is not paused (see RunOne).
// A failed schedule or mail does not stop the others.
func (r Runner) Run(ctx context.Context, cadence string) error {
	var list []models.ScheduledReport
	if err := r.DB.Where("cadence = ? AND NOT paused", cadence).Order("id").Find(&list).Error; err != nil {
		return err
	}
	var errs []error
	for i := range list {
		errs = append(errs, r.RunOne(ctx, &list[i]))
	}
	return errors.Join(errs...)
}

// RunOne generates s now, paused or not: its report, stored as a scheduled
// one created by whoever scheduled it, then a mail to each recipient linking
// to it. When, how it went and a sentence on it are kept on s and its row,
// those columns alone so an edit made meanwhile stays.
func (r Runner) RunOne(ctx context.Context, s *models.ScheduledReport) error {
	now := r.Now()
	status, detail, err := r.one(ctx, *s, now)
	if err != nil && status == "" {
		// The detail reaches the UI: error kind only, never SQL or relay replies.
		status, detail = models.RunFailed, "report not generated ("+logging.ErrorKind(err)+")"
	}
	s.LastRunAt, s.LastRunStatus, s.LastRunDetail = &now, status, detail
	return errors.Join(err, r.DB.Model(&models.ScheduledReport{}).Where("id = ?", s.ID).
		Updates(map[string]any{"last_run_at": now, "last_run_status": status, "last_run_detail": detail}).Error)
}

// Next is when s runs next, in UTC: nil while it is paused.
func (r Runner) Next(s models.ScheduledReport) *time.Time {
	sched, err := cron.ParseStandard(r.Specs[s.Cadence])
	if err != nil || s.Paused {
		return nil
	}
	t := sched.Next(r.Now().UTC())
	return &t
}

// window is the alert window of a run of s at now: its last n, its fixed
// range, or from its previous successful generation (its creation before the first) to now.
func window(s models.ScheduledReport, now time.Time) Window {
	w := Window{Last: s.LastAlerts}
	switch {
	case s.SincePrevious:
		w.From, w.To, w.SincePrevious = s.CreatedAt, now, true
		if s.LastSuccessAt != nil {
			w.From = *s.LastSuccessAt
		}
	case s.LastAlerts == 0:
		w.From, w.To = *s.AlertsFrom, *s.AlertsTo
	}
	return w
}

// latestSuccess also looks up reports stored before the success timestamp
// was added. Other window modes use the report's generation time.
func (r Runner) latestSuccess(s *models.ScheduledReport) error {
	var stored models.ScheduledReport
	if err := r.DB.Select("last_success_at").First(&stored, s.ID).Error; err != nil {
		return err
	}
	s.LastSuccessAt = stored.LastSuccessAt
	var rep models.Report
	if err := r.DB.Select("created_at", "alerts_to", "since_previous").
		Where("schedule_id = ? AND type = ?", s.ID, models.ReportScheduled).
		Order("created_at DESC, id DESC").Limit(1).Find(&rep).Error; err != nil {
		return err
	}
	at := rep.CreatedAt
	if rep.SincePrevious && rep.AlertsTo != nil {
		at = *rep.AlertsTo
	}
	if !at.IsZero() && (s.LastSuccessAt == nil || at.After(*s.LastSuccessAt)) {
		s.LastSuccessAt = &at
	}
	return nil
}

func (r Runner) one(ctx context.Context, s models.ScheduledReport, now time.Time) (status, detail string, err error) {
	if s.SincePrevious {
		if err := r.latestSuccess(&s); err != nil {
			return "", "", err
		}
	}
	w := window(s, now)
	project := deref(s.ProjectID)
	b, err := Generate(r.DB, now, project, &w, fmt.Sprintf("%s (%s schedule)", s.CreatedBy, s.Cadence))
	if err != nil {
		return "", "", fmt.Errorf("schedule %d: %w", s.ID, err)
	}
	rep := models.Report{Type: models.ReportScheduled, ProjectID: s.ProjectID, ScheduleID: &s.ID, CreatedBy: s.CreatedBy, CreatedAt: now, PDF: b, LastAlerts: w.Last}
	switch {
	case s.SincePrevious:
		// The previous run's moment is the window: two days would hide it.
		from, to := w.From.UTC(), w.To.UTC()
		rep.AlertsFrom, rep.AlertsTo, rep.SincePrevious = &from, &to, true
	case w.Last == 0:
		from, to := w.From.UTC().Truncate(day), w.To.UTC().Truncate(day)
		rep.AlertsFrom, rep.AlertsTo = &from, &to
	}
	if err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&rep).Error; err != nil {
			return err
		}
		return tx.Model(&models.ScheduledReport{}).
			Where("id = ? AND (last_success_at IS NULL OR last_success_at < ?)", s.ID, now).
			Update("last_success_at", now).Error
	}); err != nil {
		return "", "", err
	}
	// From here the report is stored: a failure says so, with its kind only.
	notMailed := func(err error) (string, string, error) {
		return models.RunFailed, fmt.Sprintf("report %d stored, but not mailed to everyone (%s)", rep.ID, logging.ErrorKind(err)),
			fmt.Errorf("report %d stored, but not mailed to everyone: %w", rep.ID, err)
	}
	to, err := Recipients(r.DB, project)
	if err != nil {
		return notMailed(err)
	}
	// Without a PublicURL there is no address to link to, as for a login mail.
	where := fmt.Sprintf("report %d on the Reports page", rep.ID)
	if r.PublicURL != "" {
		where = fmt.Sprintf("%s/reports/?report=%d", r.PublicURL, rep.ID)
	}
	var errs []error
	for _, a := range to {
		body := fmt.Sprintf("Your %s scheduled report (schedule %d) is ready: %s", s.Cadence, s.ID, where)
		errs = append(errs, r.Mailer.Send(ctx, a.Email, "Re::Rack report", body))
	}
	switch err := errors.Join(errs...); {
	case err != nil:
		return notMailed(err)
	case !mail.On(r.Mailer):
		return models.RunNotMailed, fmt.Sprintf("report %d stored; mail is off (SMTP_HOST unset), nobody was mailed", rep.ID), nil
	case len(to) == 0:
		return models.RunNotMailed, fmt.Sprintf("report %d stored; no recipient has logged in yet", rep.ID), nil
	}
	return models.RunSent, fmt.Sprintf("report %d mailed to %s", rep.ID, models.Plural(int64(len(to)), "recipient")), nil
}

// Parse reads specs with the parser cron.New uses, so startup can check them
// before the database; Start runs what it returns.
func Parse(specs map[string]string) (map[string]cron.Schedule, error) {
	scheds := make(map[string]cron.Schedule, len(specs))
	for cadence, spec := range specs {
		sched, err := cron.ParseStandard(spec)
		if err != nil {
			return nil, fmt.Errorf("report: %s spec %q: %w", cadence, spec, err)
		}
		scheds[cadence] = sched
	}
	return scheds, nil
}

// Start runs r on each cadence of specs, in UTC, until ctx ends. It sits
// beside the alert scheduler's ticker: cron owns the calendar cadences.
func Start(ctx context.Context, r Runner, specs map[string]string) (*cron.Cron, error) {
	scheds, err := Parse(specs)
	if err != nil {
		return nil, err
	}
	c := cron.New(cron.WithLocation(time.UTC))
	for cadence, sched := range scheds {
		c.Schedule(sched, cron.FuncJob(func() {
			if err := r.Run(ctx, cadence); err != nil {
				// The error may carry relay replies naming recipients: kind only.
				slog.ErrorContext(ctx, "report run failed", "cadence", cadence, "error", logging.ErrorKind(err))
			}
		}))
	}
	c.Start()
	go func() {
		<-ctx.Done()
		c.Stop()
	}()
	return c, nil
}
