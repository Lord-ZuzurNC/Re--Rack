package handlers

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

const (
	pendingTTL      = 15 * time.Minute
	pendingAttempts = 5 // wrong codes before the pending account is dropped
)

// newCode returns a random 6-digit code.
func newCode() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000)) // never fails (crypto/rand)
	return fmt.Sprintf("%06d", n)
}

// requestAccount (POST /accounts, admin only) creates no account: it stores a
// pending one and mails its address a 6-digit code, which the admin gets from
// the new user and confirms (confirmAccount). Asking again for the same email
// starts over with a new code.
func (au auth) requestAccount(r *http.Request) (int, any, error) {
	var in struct {
		Email      string `json:"email"`
		GlobalRole string `json:"global_role"`
	}
	if err := decode(r, &in); err != nil {
		return 0, nil, err
	}
	a := models.Account{Email: in.Email, GlobalRole: in.GlobalRole}
	if err := a.Validate(); err != nil {
		return 0, nil, err
	}
	code := newCode()
	p := models.PendingAccount{Email: models.NormalizeEmail(a.Email), GlobalRole: a.GlobalRole,
		CodeHash: hashToken(code), ExpiresAt: time.Now().Add(pendingTTL)}
	return http.StatusAccepted, &p, au.db.Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&models.Account{}).Where("email = ?", p.Email).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("%w: account %s already exists", models.ErrConflict, p.Email)
		}
		if err := tx.Where("email = ?", p.Email).Delete(&models.PendingAccount{}).Error; err != nil {
			return err
		}
		if err := tx.Create(&p).Error; err != nil {
			return err
		}
		body := fmt.Sprintf("A Re::Rack admin is creating an account for this address. "+
			"Give them this confirmation code, valid for %v: %s\nOnce it is confirmed, your first login token follows in another mail.", pendingTTL, code)
		return au.mailer.Send(r.Context(), p.Email, "Re::Rack account confirmation code", body)
	})
}

// confirmAccount (POST /accounts/confirm {"id","code"}) creates the pending
// account id when code is its code, unexpired, and mails its first login
// token. A wrong code counts an attempt; the last one drops the pending
// account, as does expiry: the admin starts over.
func (au auth) confirmAccount(r *http.Request) (int, any, error) {
	var in struct {
		ID   uint   `json:"id"`
		Code string `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		return 0, nil, err
	}
	var a models.Account
	left := -1 // attempts left after a wrong code; -1: the code was right
	err := au.db.Transaction(func(tx *gorm.DB) error {
		var p models.PendingAccount
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND expires_at > ?", in.ID, time.Now()).First(&p).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("%w: no pending account %d, or its code expired: start over", errNotFound, in.ID)
		}
		if err != nil {
			return err
		}
		if subtle.ConstantTimeCompare([]byte(hashToken(in.Code)), []byte(p.CodeHash)) != 1 {
			// Counted in a committed transaction: the refusal is returned after.
			left = pendingAttempts - p.Attempts - 1
			if left == 0 {
				return tx.Delete(&p).Error
			}
			return tx.Model(&p).Update("attempts", p.Attempts+1).Error
		}
		if err := tx.Delete(&p).Error; err != nil {
			return err
		}
		a = models.Account{Email: p.Email, GlobalRole: p.GlobalRole}
		if err := insert(tx, account(r), &a); err != nil {
			return err
		}
		if err := sendLink(r.Context(), tx, au.mailer, &a); err != nil {
			return err
		}
		return models.Annotate(tx, &a)
	})
	switch {
	case err != nil:
	case left == 0:
		err = fmt.Errorf("%w: wrong code, no attempt left: start over", models.ErrInvalid)
	case left > 0:
		err = fmt.Errorf("%w: wrong code, %s left", models.ErrInvalid, models.Plural(int64(left), "attempt"))
	}
	return http.StatusCreated, &a, err
}

// listPendingAccounts lists live invitations without their codes or attempts.
func (au auth) listPendingAccounts(_ *http.Request) (int, any, error) {
	pending := []models.PendingAccount{}
	err := au.db.Where("expires_at > ?", time.Now()).Order("email").Find(&pending).Error
	return http.StatusOK, pending, err
}

// cancelPendingAccount removes the pending invite so its code cannot be used.
func (au auth) cancelPendingAccount(r *http.Request) (int, any, error) {
	id, err := pathID(r)
	if err != nil {
		return 0, nil, err
	}
	deleted := au.db.Where("id = ? AND expires_at > ?", id, time.Now()).Delete(&models.PendingAccount{})
	if deleted.Error != nil {
		return 0, nil, deleted.Error
	}
	if deleted.RowsAffected == 0 {
		return 0, nil, fmt.Errorf("%w: no pending invitation %d", errNotFound, id)
	}
	return http.StatusNoContent, nil, nil
}
