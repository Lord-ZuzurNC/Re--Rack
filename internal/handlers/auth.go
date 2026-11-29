package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/authz"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

const (
	loginTTL   = 15 * time.Minute
	sessionTTL = 24 * time.Hour
)

var (
	errUnauthorized = errors.New("unauthorized")
	errForbidden    = errors.New("forbidden")
)

// ponytail: expired login tokens and sessions are never purged, and
// request-link has no rate limit. Add a periodic DELETE ... WHERE expires_at <
// now() and a per-email limit before exposing the app beyond a trusted network.
type auth struct {
	db     *gorm.DB
	mailer mail.Mailer
}

// newToken returns a random opaque token and the hash stored in its place.
func newToken() (raw, hash string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails (crypto/rand, Go 1.24+)
	raw = hex.EncodeToString(b)
	return raw, hashToken(raw)
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// sendLink stores a new login token for a and mails it.
func sendLink(ctx context.Context, tx *gorm.DB, m mail.Mailer, a *models.Account) error {
	raw, hash := newToken()
	t := &models.LoginToken{TokenHash: hash, AccountID: a.ID, ExpiresAt: time.Now().Add(loginTTL)}
	if err := tx.Create(t).Error; err != nil {
		return err
	}
	body := fmt.Sprintf("Your Re::Rack login token, valid for %v and usable once: %s\n"+
		`Exchange it for a session with POST /api/v1/auth/verify {"token":"<token>"}.`, loginTTL, raw)
	return m.Send(ctx, a.Email, "Re::Rack login link", body)
}

// requestLink mails a login token to the account with the given email. The
// reply is the same whether or not the account exists.
func (au auth) requestLink(r *http.Request) (int, any, error) {
	var in struct {
		Email string `json:"email"`
	}
	if err := decode(r, &in); err != nil {
		return 0, nil, err
	}
	sent := map[string]string{"status": "if the account exists, a login link was sent"}
	var a models.Account
	err := au.db.Where("email = ?", models.NormalizeEmail(in.Email)).First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return http.StatusOK, sent, nil
	}
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, sent, au.db.Transaction(func(tx *gorm.DB) error {
		return sendLink(r.Context(), tx, au.mailer, &a)
	})
}

// verify consumes a login token and opens a session.
func (au auth) verify(r *http.Request) (int, any, error) {
	var in struct {
		Token string `json:"token"`
	}
	if err := decode(r, &in); err != nil {
		return 0, nil, err
	}
	raw, hash := newToken()
	s := models.Session{TokenHash: hash, ExpiresAt: time.Now().Add(sessionTTL)}
	err := au.db.Transaction(func(tx *gorm.DB) error {
		var t models.LoginToken
		err := tx.Where("token_hash = ? AND expires_at > ?", hashToken(in.Token), time.Now()).First(&t).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("%w: invalid or expired token", errUnauthorized)
		}
		if err != nil {
			return err
		}
		// Deleting is what makes the token single-use: of two concurrent
		// verifies, only one deletes the row.
		res := tx.Delete(&t)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("%w: invalid or expired token", errUnauthorized)
		}
		s.AccountID = t.AccountID
		if err := tx.Create(&s).Error; err != nil {
			return err
		}
		// A completed login, not a link sent: what a scheduled report's
		// recipients need (DESIGN §12). The column is read-only to GORM.
		return tx.Exec("UPDATE accounts SET last_login_at = ? WHERE id = ?", time.Now(), t.AccountID).Error
	})
	body := map[string]any{"token": raw, "expires_at": s.ExpiresAt}
	return http.StatusOK, body, err
}

// RequireSession guards /api/v1: every route except /api/v1/auth/* needs an
// "Authorization: Bearer <session token>" header (401 otherwise), and the
// account's global role must allow the call (403 otherwise).
func RequireSession(db *gorm.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean(r.URL.Path)
		if !strings.HasPrefix(p, "/api/v1/") || strings.HasPrefix(p, "/api/v1/auth/") {
			next.ServeHTTP(w, r)
			return
		}
		a, err := sessionAccount(db, r)
		if err == nil && !authz.RouteAllowed(a.GlobalRole, r.Method, p) {
			err = fmt.Errorf("%w: a %s account cannot %s %s", errForbidden, a.GlobalRole, r.Method, p)
		}
		if err != nil {
			serve(func(*http.Request) (int, any, error) { return 0, nil, err })(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), accountKey{}, a)))
	})
}

type accountKey struct{}

// account is the logged-in account of a request that went through
// RequireSession.
func account(r *http.Request) models.Account {
	a, _ := r.Context().Value(accountKey{}).(models.Account)
	return a
}

// sessionAccount resolves the request's bearer token to its account.
func sessionAccount(db *gorm.DB, r *http.Request) (models.Account, error) {
	var a models.Account
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || raw == "" {
		return a, fmt.Errorf("%w: missing bearer token", errUnauthorized)
	}
	err := db.Joins("JOIN sessions ON sessions.account_id = accounts.id").
		Where("sessions.token_hash = ? AND sessions.expires_at > ?", hashToken(raw), time.Now()).
		First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return a, fmt.Errorf("%w: invalid or expired session", errUnauthorized)
	}
	return a, err
}
