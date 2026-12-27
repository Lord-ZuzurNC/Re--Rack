package models

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// Kinds of the alert layer (SPEC §11).
const (
	KindMilestoneEvent Kind = "milestone-event"
	KindNotification   Kind = "notification"
)

// MilestoneEvent is a project-level event (SPEC §11): a window From..To, both
// ends counted as whole days, and an advance alert AdvanceDays before From.
type MilestoneEvent struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	ProjectID   uint      `gorm:"not null;index" json:"project_id"`
	Project     *Project  `json:"-"` // foreign key: refuses deleting a project that still has events
	Name        string    `gorm:"not null" json:"name"`
	From        time.Time `gorm:"column:starts_at;not null" json:"from"`
	To          time.Time `gorm:"column:ends_at;not null" json:"to"`
	AdvanceDays int       `gorm:"not null" json:"advance_days"`
}

func (*MilestoneEvent) Kind() Kind      { return KindMilestoneEvent }
func (e *MilestoneEvent) GetID() uint   { return e.ID }
func (e *MilestoneEvent) SetID(id uint) { e.ID = id }

func (e *MilestoneEvent) Validate() error {
	var errs []error
	if e.ProjectID == 0 {
		errs = append(errs, invalid("project_id is required"))
	}
	if e.From.IsZero() || e.To.IsZero() {
		errs = append(errs, invalid("from and to are required"))
	}
	if !TimeInRange(e.From) || !TimeInRange(e.To) {
		errs = append(errs, invalid("from and to must be in year 1 or later, with a zone offset within ±14:00"))
	}
	if e.To.Before(e.From) {
		errs = append(errs, invalid("to must not precede from"))
	}
	return errors.Join(append(errs, required("name", e.Name), atLeast("advance_days", e.AdvanceDays, 0))...)
}

// Check requires an existing project.
func (e *MilestoneEvent) Check(tx *gorm.DB) error {
	n, err := count(tx.Model(&Project{}).Where("id = ?", e.ProjectID))
	if err == nil && n == 0 {
		err = invalid("project %d does not exist", e.ProjectID)
	}
	return err
}

// Notification is one in-app ("push", SPEC §11) alert for one account.
type Notification struct {
	ID         uint      `gorm:"primaryKey;index:,composite:inbox,priority:2" json:"id"`
	AccountID  uint      `gorm:"not null;index:,composite:inbox,priority:1" json:"account_id"`
	Account    Account   `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	Trigger    string    `gorm:"not null" json:"trigger"`
	ObjectKind Kind      `gorm:"not null;index:,composite:object,priority:1" json:"object_kind"`
	ObjectID   uint      `gorm:"not null;index:,composite:object,priority:2" json:"object_id"`
	Message    string    `gorm:"not null" json:"message"`
	Read       bool      `gorm:"not null;default:false" json:"read"`
	CreatedAt  time.Time `json:"created_at"`
}

// AlertLog records that one account was alerted on one trigger of one object,
// so a scheduler tick never re-sends it. The row is dropped once the
// condition clears, so a later re-trigger alerts again.
type AlertLog struct {
	Trigger    string  `gorm:"primaryKey"`
	ObjectKind Kind    `gorm:"primaryKey;index:,composite:object,priority:1"`
	ObjectID   uint    `gorm:"primaryKey;index:,composite:object,priority:2"`
	AccountID  uint    `gorm:"primaryKey"`
	Account    Account `gorm:"constraint:OnDelete:CASCADE"`
}
