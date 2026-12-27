package models

import "time"

// AlertMail is one scheduler alert mail waiting for delivery: the outbox that
// lets a failed or interrupted send be retried after a restart. It is written
// with its AlertLog in the same transaction and deleted once sent, dropped or
// abandoned. The recipient's address is read at send time, never stored.
type AlertMail struct {
	ID            uint      `gorm:"primaryKey"`
	Trigger       string    `gorm:"not null;uniqueIndex:alert_mail_key,priority:1"`
	ObjectKind    Kind      `gorm:"not null;uniqueIndex:alert_mail_key,priority:2"`
	ObjectID      uint      `gorm:"not null;uniqueIndex:alert_mail_key,priority:3"`
	AccountID     uint      `gorm:"not null;uniqueIndex:alert_mail_key,priority:4"`
	Account       Account   `gorm:"constraint:OnDelete:CASCADE"`
	ProjectID     uint      `gorm:"not null"` // 0: internal, admins only
	Subject       string    `gorm:"not null"`
	Body          string    `gorm:"not null"`
	Attempts      int       `gorm:"not null;default:0"`
	NextAttemptAt time.Time `gorm:"not null;index"`
	CreatedAt     time.Time
}
