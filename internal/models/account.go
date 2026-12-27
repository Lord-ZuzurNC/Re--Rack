package models

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	KindAccount           Kind = "account"
	KindProjectMembership Kind = "project-membership"
)

// Global roles (SPEC §5).
const (
	RoleViewer = "viewer"
	RoleTech   = "tech"
	RoleAdmin  = "admin"
)

// Project roles (SPEC §5).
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
// token mailed to Email (SPEC §5).
type Account struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	Email      string `gorm:"not null;uniqueIndex" json:"email"`
	GlobalRole string `gorm:"not null" json:"global_role"`
	// DisplayName is how the app names the account, optional: Label falls back
	// to the email. The account sets its own, on PUT /me.
	DisplayName string `gorm:"not null;default:''" json:"display_name"`
	// The alert channels the account opted out of (SPEC §13 Settings). An
	// alert still counts as sent on a muted channel: unmuting does not replay it.
	MuteMail  bool `gorm:"not null;default:false" json:"mute_mail"`
	MuteInApp bool `gorm:"not null;default:false" json:"mute_in_app"`
	// LastSeenVersion is private to the account and written through its About endpoint.
	LastSeenVersion string `gorm:"<-:false;not null;default:''" json:"-"`
	// LastLoginAt is read-only: set by a completed login (auth/verify), never
	// by a create or an update; null until the first one (SPEC §12).
	LastLoginAt *time.Time `gorm:"<-:false" json:"last_login_at"`
	// Deactivated keeps the account and its history (the requests it filed or
	// decided, its reports) but closes it: no login link, no session. An admin
	// sets it on PUT /accounts/{id}, as a role; clearing it reopens the account.
	Deactivated bool `gorm:"not null;default:false" json:"deactivated"`
}

// MigrateAccounts drops the columns of the removed webhook channel from an
// accounts table that still has them (AutoMigrate only adds). A table
// already migrated, or none yet, is left alone.
func MigrateAccounts(tx *gorm.DB) error {
	for _, col := range []string{"webhook_url", "mute_webhook"} {
		if tx.Migrator().HasColumn("accounts", col) {
			if err := tx.Exec("ALTER TABLE accounts DROP COLUMN " + col).Error; err != nil {
				return err
			}
		}
	}
	return nil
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
	return errors.Join(bad, oneOf("global_role", a.GlobalRole, GlobalRoles))
}

// Label is how the app names a: its display name, else its email, as every
// page named accounts before display names existed.
func (a *Account) Label() string {
	if a.DisplayName != "" {
		return a.DisplayName
	}
	return a.Email
}

// BeforeSave stores the email lowercased so lookups and uniqueness ignore case.
func (a *Account) BeforeSave(*gorm.DB) error {
	a.Email = NormalizeEmail(a.Email)
	a.DisplayName = strings.TrimSpace(a.DisplayName)
	return nil
}

// NormalizeEmail is the stored form of an email address.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// Check refuses to turn an account holding project roles into a viewer (a
// viewer can never hold a project role, SPEC §5), and to demote or
// deactivate the last active admin: nobody could then manage accounts.
func (a *Account) Check(tx *gorm.DB) error {
	if a.ID == 0 {
		return nil
	}
	var stored Account
	if err := tx.Select("email", "display_name").Where("id = ?", a.ID).Find(&stored).Error; err != nil {
		return err
	}
	if stored.Email != NormalizeEmail(a.Email) {
		history, err := a.history(tx, stored.Email)
		if err != nil {
			return err
		}
		if len(history) > 0 {
			return fmt.Errorf("%w: %s has history (%s): its email cannot be changed", ErrConflict, stored.Label(), strings.Join(history, ", "))
		}
	}
	if a.GlobalRole == RoleViewer {
		var n int64
		if err := tx.Model(&ProjectMembership{}).Where("account_id = ?", a.ID).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("%w: %s holds %s, remove them before making it a viewer", ErrConflict, a.Label(), Plural(n, "project role"))
		}
	}
	if a.GlobalRole != RoleAdmin || a.Deactivated {
		return lastAdmin(tx, a.ID, "demote or deactivate")
	}
	return nil
}

// lastAdmin refuses what (to demote, deactivate or delete) account id when it
// is the one active admin left.
func lastAdmin(tx *gorm.DB, id uint, what string) error {
	// Lock active admins in a consistent order until the enclosing write
	// commits. A competing removal must observe the remaining admins.
	var active []uint
	if err := tx.Model(&Account{}).Where("global_role = ? AND deactivated = ?", RoleAdmin, false).
		Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Pluck("id", &active).Error; err != nil {
		return err
	}
	if len(active) == 1 && active[0] == id {
		var a Account
		if err := tx.Select("email", "display_name").First(&a, id).Error; err != nil {
			return err
		}
		return fmt.Errorf("%w: %s is the last active admin. Make another account an admin before you %s this account", ErrConflict, a.Label(), what)
	}
	return nil
}

// Plural is "1 thing" or "n things" ("days", "power-supplies"; "equipment" stays as it is).
func Plural(n int64, thing string) string {
	switch {
	case n == 1 || strings.HasSuffix(thing, "equipment"):
	case strings.HasSuffix(thing, "y") && !strings.ContainsAny(thing[len(thing)-2:len(thing)-1], "aeiou"):
		thing = strings.TrimSuffix(thing, "y") + "ie"
		fallthrough
	default:
		thing += "s"
	}
	return fmt.Sprintf("%d %s", n, thing)
}

// DeletedAccount names the decider of a request whose account was deleted
// before deleting an account with history was refused (see BeforeDelete).
const DeletedAccount = "(deleted account)"

// BeforeDelete refuses deleting the last active admin or an account with
// project roles or history. Deactivation retains the account's activity
// (SPEC §5). A deletion also removes sessions, login tokens, notifications
// and the alert log by foreign key.
func (a *Account) BeforeDelete(tx *gorm.DB) error {
	if err := lastAdmin(tx, a.ID, "delete"); err != nil {
		return err
	}
	var stored Account
	if err := tx.Select("email", "display_name").Where("id = ?", a.ID).Find(&stored).Error; err != nil {
		return err
	}
	history, err := a.history(tx, stored.Email)
	if err != nil {
		return err
	}
	if len(history) > 0 {
		return fmt.Errorf("%w: %s has history (%s): deactivate it instead, which keeps who did what", ErrConflict, stored.Label(), strings.Join(history, ", "))
	}
	var projects []string
	roles := tx.Model(&ProjectMembership{}).Select("project_id").Where("account_id = ?", a.ID)
	if err := tx.Model(&Project{}).Where("id IN (?)", roles).Order("project_name, id").Pluck("project_name", &projects).Error; err != nil {
		return err
	}
	if len(projects) > 0 {
		for i, name := range projects {
			projects[i] = fmt.Sprintf("%q", name)
		}
		return fmt.Errorf("%w: %s holds a project role on %s. Remove their project roles before deleting this account", ErrConflict, stored.Label(), strings.Join(projects, ", "))
	}
	return nil
}

func (a *Account) history(tx *gorm.DB, email string) ([]string, error) {
	var history []string
	for _, h := range []struct {
		q     *gorm.DB
		thing string
	}{
		{tx.Model(&Request{}).Where("account_id = ?", a.ID), "filed request"},
		{tx.Model(&Request{}).Where("decided_by = ? OR previous_decided_by = ?", a.ID, a.ID), "decided request"},
		{tx.Model(&Report{}).Where("created_by = ?", email), "report"},
		{tx.Model(&ScheduledReport{}).Where("created_by = ?", email), "scheduled report"},
		{tx.Model(&BuildingTemplate{}).Where("created_by = ?", email), "template"},
	} {
		n, err := count(h.q)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			history = append(history, Plural(n, h.thing))
		}
	}
	return history, nil
}

// ProjectMembership gives an account a role on one project.
type ProjectMembership struct {
	ID        uint    `gorm:"primaryKey" json:"id"`
	AccountID uint    `gorm:"not null;uniqueIndex:idx_membership" json:"account_id"`
	ProjectID uint    `gorm:"not null;uniqueIndex:idx_membership;index" json:"project_id"`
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
		return invalid("the selected account no longer exists. Choose an active account")
	}
	if err != nil {
		return err
	}
	if a.GlobalRole == RoleViewer {
		return invalid("%s is a viewer. Choose a tech or admin account for this project role", a.Label())
	}
	var p Project
	if err := tx.Limit(1).Find(&p, m.ProjectID).Error; err != nil {
		return err
	}
	if p.ID == 0 {
		return invalid("the selected project no longer exists. Choose an existing project")
	}
	var held ProjectMembership
	if err := tx.Where("account_id = ? AND project_id = ? AND id <> ?", m.AccountID, m.ProjectID, m.ID).Limit(1).Find(&held).Error; err != nil {
		return err
	}
	if held.ID != 0 {
		return fmt.Errorf("%w: %s is already %s on %s: change that role instead", ErrConflict, a.Label(), held.Role, p.ProjectName)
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
		&RequestTicket{}, &MilestoneEvent{}, &Notification{}, &AlertLog{}, &Report{}, &ScheduledReport{}, &FiredAlert{},
		&BuildingTemplate{}, &AuditEvent{}, &AlertMail{}, &SNMPEpisode{}, &SNMPTrap{},
		&WebhookEpisode{}, &WebhookTrap{}, &RackPower{})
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
