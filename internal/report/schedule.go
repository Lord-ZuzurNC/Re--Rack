package report

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// Specs are the cron specs of the cadences, in UTC: every day, every Sunday,
// every 1st of the month, at midnight (DESIGN §12). REPORT_DAILY_SPEC,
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
// on it, never a viewer) and have logged in at least once (DESIGN §12).
func Recipients(tx *gorm.DB, project uint) ([]models.Account, error) {
	var to []models.Account
	err := tx.Where("last_login_at IS NOT NULL").
		Where("global_role = ? OR (global_role <> ? AND id IN (?))", models.RoleAdmin, models.RoleViewer,
			tx.Model(&models.ProjectMembership{}).Select("account_id").Where("project_id = ?", project)).
		Order("id").Find(&to).Error
	return to, err
}

// Runner generates the scheduled reports of a cadence when it comes round.
type Runner struct {
	DB     *gorm.DB
	Mailer mail.Mailer
	Now    func() time.Time
}

// Run generates every schedule of cadence: its report, stored as a scheduled
// one created by whoever scheduled it, then a mail to each recipient saying
// where to fetch it. A failed schedule or mail does not stop the others.
func (r Runner) Run(ctx context.Context, cadence string) error {
	var list []models.ScheduledReport
	if err := r.DB.Where("cadence = ?", cadence).Order("id").Find(&list).Error; err != nil {
		return err
	}
	var errs []error
	for _, s := range list {
		errs = append(errs, r.one(ctx, s))
	}
	return errors.Join(errs...)
}

func (r Runner) one(ctx context.Context, s models.ScheduledReport) error {
	w := Window{Last: s.LastAlerts}
	if s.LastAlerts == 0 {
		w.From, w.To = *s.AlertsFrom, *s.AlertsTo
	}
	project := deref(s.ProjectID)
	names, err := models.Labels(r.DB, s.CreatedBy)
	if err != nil {
		return fmt.Errorf("schedule %d: %w", s.ID, err)
	}
	b, err := Generate(r.DB, r.Now(), project, &w, fmt.Sprintf("%s (%s schedule %d)", names[s.CreatedBy], s.Cadence, s.ID))
	if err != nil {
		return fmt.Errorf("schedule %d: %w", s.ID, err)
	}
	rep := models.Report{Type: models.ReportScheduled, ProjectID: s.ProjectID, ScheduleID: &s.ID, CreatedBy: s.CreatedBy, PDF: b}
	if err := r.DB.Create(&rep).Error; err != nil {
		return err
	}
	to, err := Recipients(r.DB, project)
	if err != nil {
		return err
	}
	var errs []error
	for _, a := range to {
		body := fmt.Sprintf("Your %s scheduled report (schedule %d) is ready as report %d: GET /api/v1/reports/%d/pdf, or the Reports page.", s.Cadence, s.ID, rep.ID, rep.ID)
		errs = append(errs, r.Mailer.Send(ctx, a.Email, "Re::Rack report", body))
	}
	return errors.Join(errs...)
}

// Start runs r on each cadence of specs, in UTC, until ctx ends. It sits
// beside the alert scheduler's ticker: cron owns the calendar cadences.
func Start(ctx context.Context, r Runner, specs map[string]string) (*cron.Cron, error) {
	c := cron.New(cron.WithLocation(time.UTC))
	for cadence, spec := range specs {
		if _, err := c.AddFunc(spec, func() {
			if err := r.Run(ctx, cadence); err != nil {
				log.Printf("report: %s: %v", cadence, err)
			}
		}); err != nil {
			return nil, fmt.Errorf("report: %s spec %q: %w", cadence, spec, err)
		}
	}
	c.Start()
	go func() {
		<-ctx.Done()
		c.Stop()
	}()
	return c, nil
}
