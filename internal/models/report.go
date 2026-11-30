package models

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

const KindScheduledReport Kind = "scheduled-report"

// Report types (DESIGN §12).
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
	ScheduleID *uint     `json:"schedule_id"`
	CreatedBy  string    `gorm:"not null" json:"created_by"`
	CreatedAt  time.Time `json:"created_at"`
	PDF        []byte    `gorm:"not null" json:"-"`
	// CanDelete is read-only: whether the account reading it may delete it.
	CanDelete bool `gorm:"-" json:"can_delete"`
}

// ScheduledReport generates the report of its scope (ProjectID nil: global) on
// its Cadence, bundling the last LastAlerts alerts or, with LastAlerts 0, the
// alerts fired from AlertsFrom's day to AlertsTo's.
type ScheduledReport struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	ProjectID  *uint      `gorm:"index" json:"project_id"`
	Cadence    string     `gorm:"not null" json:"cadence"`
	LastAlerts int        `gorm:"not null;default:0" json:"last_alerts"`
	AlertsFrom *time.Time `json:"alerts_from"`
	AlertsTo   *time.Time `json:"alerts_to"`
	CreatedBy  string     `gorm:"not null" json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	// Recipients is read-only, computed on every read.
	Recipients []string `gorm:"-" json:"recipients"`
}

func (*ScheduledReport) Kind() Kind      { return KindScheduledReport }
func (s *ScheduledReport) GetID() uint   { return s.ID }
func (s *ScheduledReport) SetID(id uint) { s.ID = id }

// Validate requires a cadence and one alert window: a positive count, or a
// from-to range, not both.
func (s *ScheduledReport) Validate() error {
	var errs []error
	ranged := s.AlertsFrom != nil || s.AlertsTo != nil
	switch {
	case s.LastAlerts < 0:
		errs = append(errs, invalid("last_alerts must not be negative, got %d", s.LastAlerts))
	case s.LastAlerts > 0 && ranged:
		errs = append(errs, invalid("give last_alerts or alerts_from/alerts_to, not both"))
	case s.LastAlerts == 0 && (s.AlertsFrom == nil || s.AlertsTo == nil):
		errs = append(errs, invalid("give last_alerts, or both alerts_from and alerts_to"))
	case s.LastAlerts == 0 && s.AlertsTo.Before(*s.AlertsFrom):
		errs = append(errs, invalid("alerts_to must not precede alerts_from"))
	}
	return errors.Join(append(errs, oneOf("cadence", s.Cadence, Cadences))...)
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

// FiredAlert is the history of the alerts (DESIGN §11): one row each time a
// trigger becomes true, whoever it reached. A scheduled report bundles them.
type FiredAlert struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Trigger    string    `gorm:"not null" json:"trigger"`
	ObjectKind Kind      `gorm:"not null" json:"object_kind"`
	ObjectID   uint      `gorm:"not null" json:"object_id"`
	ProjectID  uint      `gorm:"not null;index" json:"project_id"` // 0: none (internal)
	Message    string    `gorm:"not null" json:"message"`
	FiredAt    time.Time `gorm:"not null;index" json:"fired_at"`
}
