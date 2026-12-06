package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	KindAccount           Kind = "account"
	KindProjectMembership Kind = "project-membership"
)

// Global roles (DESIGN §5).
const (
	RoleViewer = "viewer"
	RoleTech   = "tech"
	RoleAdmin  = "admin"
)

// Project roles (DESIGN §5).
const (
	RoleEngineer       = "engineer"
	RoleSystemEngineer = "system-engineer"
	RoleProjectManager = "project-manager"
)

var (
	GlobalRoles  = []string{RoleViewer, RoleTech, RoleAdmin}
	ProjectRoles = []string{RoleEngineer, RoleSystemEngineer, RoleProjectManager}
)

// Account is a login identity. There is no password: login is by a single-use
// token mailed to Email (DESIGN §5).
type Account struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	Email      string `gorm:"not null;uniqueIndex" json:"email"`
	GlobalRole string `gorm:"not null" json:"global_role"`
	// DisplayName is how the app names the account, optional: Label falls back
	// to the email. The account sets its own, on PUT /me.
	DisplayName string `gorm:"not null;default:''" json:"display_name"`
	// WebhookURL, when set, receives a POST for each alert (DESIGN §11). It is
	// write-only: an admin sets it, no one reads it back (see MarshalJSON).
	WebhookURL string `gorm:"not null;default:''" json:"webhook_url,omitempty"`
	// WebhookSet is all a reply tells of WebhookURL: whether one is set.
	// Ignored on input.
	WebhookSet bool `gorm:"-" json:"webhook_set"`
	// The alert channels the account opted out of (DESIGN §13 Settings). An
	// alert still counts as sent on a muted channel: unmuting does not replay it.
	MuteMail    bool `gorm:"not null;default:false" json:"mute_mail"`
	MuteWebhook bool `gorm:"not null;default:false" json:"mute_webhook"`
	MuteInApp   bool `gorm:"not null;default:false" json:"mute_in_app"`
	// LastLoginAt is read-only: set by a completed login (auth/verify), never
	// by a create or an update; null until the first one (DESIGN §12).
	LastLoginAt *time.Time `gorm:"<-:false" json:"last_login_at"`
}

// MarshalJSON leaves webhook_url out of every reply, webhook_set in its place:
// the server POSTs to that URL, so it may carry a secret (a token in its path
// or query) that no one, other admins included, should read back.
func (a Account) MarshalJSON() ([]byte, error) {
	type plain Account // no methods: no recursion
	a.WebhookSet, a.WebhookURL = a.WebhookURL != "", ""
	return json.Marshal(plain(a))
}

// KeepWebhook gives m, an account update whose body left webhook_url out, old's
// back: a client never holds the URL to send it again.
func KeepWebhook(old, m Model) {
	if a, ok := m.(*Account); ok {
		a.WebhookURL = old.(*Account).WebhookURL
	}
}

func (*Account) Kind() Kind      { return KindAccount }
func (a *Account) GetID() uint   { return a.ID }
func (a *Account) SetID(id uint) { a.ID = id }

func (a *Account) Validate() error {
	var bad error
	if addr, err := mail.ParseAddress(a.Email); err != nil || addr.Address != a.Email {
		bad = invalid("email must be a plain address, got %q", a.Email)
	}
	if len(a.DisplayName) > 100 {
		bad = errors.Join(bad, invalid("display_name must be at most 100 bytes"))
	}
	return errors.Join(bad, oneOf("global_role", a.GlobalRole, GlobalRoles), validWebhook(a.WebhookURL))
}

// Label is how the app names a: its display name, else its email, as every
// page named accounts before display names existed.
func (a *Account) Label() string {
	if a.DisplayName != "" {
		return a.DisplayName
	}
	return a.Email
}

// validWebhook accepts no URL, or an absolute http(s) one.
func validWebhook(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return invalid("webhook_url must be an http or https URL, got %q", raw)
	}
	return nil
}

// BeforeSave stores the email lowercased so lookups and uniqueness ignore case.
func (a *Account) BeforeSave(*gorm.DB) error {
	a.Email = NormalizeEmail(a.Email)
	a.DisplayName = strings.TrimSpace(a.DisplayName)
	return nil
}

// NormalizeEmail is the stored form of an email address.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// Check refuses to turn an account holding project roles into a viewer: a
// viewer can never hold a project role (DESIGN §5).
func (a *Account) Check(tx *gorm.DB) error {
	if a.GlobalRole != RoleViewer || a.ID == 0 {
		return nil
	}
	var n int64
	if err := tx.Model(&ProjectMembership{}).Where("account_id = ?", a.ID).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%w: account %d holds %d project role(s), remove them before making it a viewer", ErrConflict, a.ID, n)
	}
	return nil
}

// DeletedAccount replaces the email of a deleted account where a schedule
// names its creator: no personal data outlives the account (DESIGN §1).
const DeletedAccount = "(deleted account)"

// BeforeDelete refuses deleting an account that filed requests still stored:
// delete them first, as for its project roles.
func (a *Account) BeforeDelete(tx *gorm.DB) error {
	n, err := count(tx.Model(&Request{}).Where("account_id = ?", a.ID))
	if err == nil && n > 0 {
		err = fmt.Errorf("%w: account %d filed %d request(s), delete them first", ErrConflict, a.ID, n)
	}
	return err
}

// AfterDelete drops what still names the account: the reports it created
// (the PDF itself prints its email), its email on its schedules, its id on the
// requests it decided. Its sessions, login tokens, notifications and alert log
// go by foreign key.
func (a *Account) AfterDelete(tx *gorm.DB) error {
	return errors.Join(
		tx.Where("created_by = ?", a.Email).Delete(&Report{}).Error,
		tx.Model(&ScheduledReport{}).Where("created_by = ?", a.Email).Update("created_by", DeletedAccount).Error,
		tx.Model(&Request{}).Where("decided_by = ?", a.ID).Update("decided_by", nil).Error,
	)
}

// ProjectMembership gives an account a role on one project.
type ProjectMembership struct {
	ID        uint    `gorm:"primaryKey" json:"id"`
	AccountID uint    `gorm:"not null;uniqueIndex:idx_membership" json:"account_id"`
	ProjectID uint    `gorm:"not null;uniqueIndex:idx_membership" json:"project_id"`
	Role      string  `gorm:"not null" json:"role"`
	Account   Account `json:"-"` // foreign key: refuses deleting a member account or project
	Project   Project `json:"-"` // foreign key: refuses deleting a member account or project
}

func (*ProjectMembership) Kind() Kind      { return KindProjectMembership }
func (m *ProjectMembership) GetID() uint   { return m.ID }
func (m *ProjectMembership) SetID(id uint) { m.ID = id }

func (m *ProjectMembership) Validate() error { return oneOf("role", m.Role, ProjectRoles) }

// Check requires an existing project and an existing, non-viewer account.
func (m *ProjectMembership) Check(tx *gorm.DB) error {
	var a Account
	err := tx.First(&a, m.AccountID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return invalid("account %d does not exist", m.AccountID)
	}
	if err != nil {
		return err
	}
	if a.GlobalRole == RoleViewer {
		return invalid("account %d is a viewer and cannot hold a project role", a.ID)
	}
	var n int64
	if err := tx.Model(&Project{}).Where("id = ?", m.ProjectID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return invalid("project %d does not exist", m.ProjectID)
	}
	return nil
}

// LoginToken is a pending magic link. Only the token's hash is stored; the row
// is deleted when the token is used.
type LoginToken struct {
	ID        uint      `gorm:"primaryKey"`
	TokenHash string    `gorm:"not null;uniqueIndex"`
	AccountID uint      `gorm:"not null;index"`
	ExpiresAt time.Time `gorm:"not null"`
	Account   Account   `gorm:"constraint:OnDelete:CASCADE"`
}

// PendingAccount is an account an admin asked for, created only once the
// 6-digit code mailed to Email is confirmed, before ExpiresAt and within a few
// attempts. Only the code's hash is stored.
type PendingAccount struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Email      string    `gorm:"not null;uniqueIndex" json:"email"`
	GlobalRole string    `gorm:"not null" json:"global_role"`
	CodeHash   string    `gorm:"not null" json:"-"`
	Attempts   int       `gorm:"not null;default:0" json:"-"`
	ExpiresAt  time.Time `gorm:"not null" json:"expires_at"`
}

// Session is a logged-in client, identified by the hash of its bearer token.
type Session struct {
	ID        uint      `gorm:"primaryKey"`
	TokenHash string    `gorm:"not null;uniqueIndex"`
	AccountID uint      `gorm:"not null;index"`
	ExpiresAt time.Time `gorm:"not null"`
	Account   Account   `gorm:"constraint:OnDelete:CASCADE"`
}

// Tables lists every table to migrate: the entities plus the tag and auth-only tables.
func Tables() []any {
	return append(All[:len(All):len(All)], &Tag{}, &LoginToken{}, &PendingAccount{}, &Session{}, &Request{},
		&MilestoneEvent{}, &Notification{}, &AlertLog{}, &Report{}, &ScheduledReport{}, &FiredAlert{},
		&BuildingTemplate{})
}

// BootstrapAdmin creates an admin account for email when no account exists
// yet, so a fresh install has someone to create the others. It reports
// whether it created one.
func BootstrapAdmin(tx *gorm.DB, email string) (bool, error) {
	if email == "" {
		return false, nil
	}
	a := &Account{Email: NormalizeEmail(email), GlobalRole: RoleAdmin}
	if err := a.Validate(); err != nil {
		return false, err
	}
	created := false
	err := tx.Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&Account{}).Count(&n).Error; err != nil || n > 0 {
			return err
		}
		created = true
		return tx.Create(a).Error
	})
	return created && err == nil, err
}
