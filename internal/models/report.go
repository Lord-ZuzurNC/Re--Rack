package models

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

const KindScheduledReport Kind = "scheduled-report"

// Report types (SPEC §12).
const (
	ReportGlobal    = "global-report"
	ReportProject   = "project-report"
	ReportScheduled = "scheduled"
)

// Cadences of a scheduled report.
var Cadences = []string{"daily", "weekly", "monthly"}

// Report is one generated report. ProjectID nil is the global scope. CreatedBy
// is the email of the account that generated it (or scheduled it), kept as
// text so the report outlives the account. The PDF is stored with it.
//
// ponytail: the PDF lives in the database row; move it to disk or object
// storage if reports grow past a few MB or pile up.
type Report struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Type       string    `gorm:"not null" json:"type"`
	ProjectID  *uint     `gorm:"index" json:"project_id"`
	ScheduleID *uint     `gorm:"index" json:"schedule_id"`
	CreatedBy  string    `gorm:"not null" json:"created_by"`
	CreatedAt  time.Time `json:"created_at"`
	PDF        []byte    `gorm:"not null" json:"-"`
	// The alert window as it was when the PDF was generated, if recorded.
	LastAlerts int        `gorm:"not null;default:0" json:"last_alerts"`
	AlertsFrom *time.Time `json:"alerts_from"`
	AlertsTo   *time.Time `json:"alerts_to"`
	// SincePrevious marks a window that ran from the schedule's previous run
	// (AlertsFrom, at full precision) rather than between two fixed days.
	SincePrevious bool `gorm:"not null;default:false" json:"since_previous"`
	// CanDelete is read-only: whether the account reading it may delete it.
	CanDelete bool `gorm:"-" json:"can_delete"`
}

// MaxLastAlerts bounds a schedule's last-n alert window.
const MaxLastAlerts = 1000

// Results of a schedule's last run (LastRunStatus; "" before the first).
const (
	RunSent      = "sent"       // stored and mailed to every recipient
	RunNotMailed = "not-mailed" // stored, nobody mailed: mail is off, or no recipient
	RunFailed    = "failed"     // not generated, or a mail failed
)

// ScheduledReport generates the report of its scope (ProjectID nil: global) on
// its Cadence unless Paused, bundling one alert window: the alerts fired since
// its previous stored report (SincePrevious), the last LastAlerts alerts, or the alerts
// fired from AlertsFrom's day to AlertsTo's.
type ScheduledReport struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	ProjectID     *uint      `gorm:"index" json:"project_id"`
	Cadence       string     `gorm:"not null" json:"cadence"`
	Paused        bool       `gorm:"not null;default:false" json:"paused"`
	SincePrevious bool       `gorm:"not null;default:false" json:"since_previous"`
	LastAlerts    int        `gorm:"not null;default:0" json:"last_alerts"`
	AlertsFrom    *time.Time `json:"alerts_from"`
	AlertsTo      *time.Time `json:"alerts_to"`
	CreatedBy     string     `gorm:"not null" json:"created_by"`
	CreatedAt     time.Time  `json:"created_at"`
	// The last run, scheduled or asked for: when, its result, and a sentence on it.
	LastRunAt     *time.Time `json:"last_run_at"`
	LastRunStatus string     `gorm:"not null;default:''" json:"last_run_status"`
	LastRunDetail string     `gorm:"not null;default:''" json:"last_run_detail"`
	// LastSuccessAt preserves the last stored cutoff if its PDF is deleted.
	LastSuccessAt *time.Time `json:"-"`
	// Recipients and NextRun (nil while paused) are read-only, computed on every read.
	Recipients []string   `gorm:"-" json:"recipients"`
	NextRun    *time.Time `gorm:"-" json:"next_run"`
}

func (*ScheduledReport) Kind() Kind      { return KindScheduledReport }
func (s *ScheduledReport) GetID() uint   { return s.ID }
func (s *ScheduledReport) SetID(id uint) { s.ID = id }

// Validate requires a cadence and exactly one alert window: since the
// previous run, a count from 1 to MaxLastAlerts, or a from-to range.
func (s *ScheduledReport) Validate() error {
	var errs []error
	windows := 0
	for _, given := range []bool{s.SincePrevious, s.LastAlerts > 0, s.AlertsFrom != nil || s.AlertsTo != nil} {
		if given {
			windows++
		}
	}
	switch {
	case s.LastAlerts < 0:
		errs = append(errs, invalid("the number of alerts cannot be negative"))
	case s.LastAlerts > MaxLastAlerts:
		errs = append(errs, invalid("choose at most %d alerts", MaxLastAlerts))
	case windows > 1:
		errs = append(errs, invalid("choose one alert window"))
	case windows == 0, !s.SincePrevious && s.LastAlerts == 0 && (s.AlertsFrom == nil || s.AlertsTo == nil):
		errs = append(errs, invalid("choose an alert window; a fixed range needs both dates"))
	case s.AlertsTo != nil && s.AlertsTo.Before(*s.AlertsFrom):
		errs = append(errs, invalid("the end date must be on or after the start date"))
	case s.AlertsFrom != nil && (!TimeInRange(*s.AlertsFrom) || !TimeInRange(*s.AlertsTo)):
		errs = append(errs, invalid("alert dates must be in year 1 or later, with a zone offset within ±14:00"))
	}
	return errors.Join(append(errs, oneOf("frequency", s.Cadence, Cadences))...)
}

// Check requires the project of a project-scoped schedule to exist.
func (s *ScheduledReport) Check(tx *gorm.DB) error {
	if s.ProjectID == nil {
		return nil
	}
	n, err := count(tx.Model(&Project{}).Where("id = ?", *s.ProjectID))
	if err == nil && n == 0 {
		err = invalid("project %d does not exist", *s.ProjectID)
	}
	return err
}

// FiredAlert is the history of the alerts (SPEC §11): one row each time a
// trigger becomes true, whoever it reached. A scheduled report bundles them.
type FiredAlert struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Trigger    string    `gorm:"not null" json:"trigger"`
	ObjectKind Kind      `gorm:"not null;index:,composite:object,priority:1" json:"object_kind"`
	ObjectID   uint      `gorm:"not null;index:,composite:object,priority:2" json:"object_id"`
	ProjectID  uint      `gorm:"not null;index" json:"project_id"` // 0: none (internal)
	Message    string    `gorm:"not null" json:"message"`
	FiredAt    time.Time `gorm:"not null;index" json:"fired_at"`
}
