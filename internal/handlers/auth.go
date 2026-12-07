package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/authz"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

const (
	loginTTL = 15 * time.Minute
	// sessionTTL is how long a session lasts unused: each use pushes its end
	// back (sliding), at most once per sessionRenew.
	sessionTTL   = 7 * 24 * time.Hour
	sessionRenew = time.Hour
	// linkGap is the least time between two login links to one address.
	linkGap = time.Minute
)

// PublicURL is the address users open the app at, such as
// https://rerack.example.com, from the PUBLIC_URL setting: a login mail then
// carries a link that signs in. Empty, it carries the token alone. Never taken
// from the request: a forged Host would mail a victim a link to another site.
var PublicURL string

var (
	errUnauthorized = errors.New("unauthorized")
	errForbidden    = errors.New("forbidden")
	errTooMany      = errors.New("too many requests")
)

// ponytail: expired login tokens and sessions are never purged, and the
// per-address limit (linkGap) is in memory, per process: add a periodic
// DELETE ... WHERE expires_at < now() and a shared limit if that ever matters.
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

// sendLink stores a new login token for a, dropping any earlier one (only the
// latest mail works), and mails it: a link that signs in when PublicURL is
// set, the token to paste on the login page either way.
func sendLink(ctx context.Context, tx *gorm.DB, m mail.Mailer, a *models.Account) error {
	raw, hash := newToken()
	if err := tx.Where("account_id = ?", a.ID).Delete(&models.LoginToken{}).Error; err != nil {
		return err
	}
	t := &models.LoginToken{TokenHash: hash, AccountID: a.ID, ExpiresAt: time.Now().Add(loginTTL)}
	if err := tx.Create(t).Error; err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("Someone, hopefully you, asked to log in to Re::Rack with this address.\n\n")
	if PublicURL != "" {
		fmt.Fprintf(&b, "Open this link to log in:\n%s/login/?token=%s\n\nOr paste this login token on the login page:\n%s\n\n", PublicURL, raw, raw)
	} else {
		fmt.Fprintf(&b, "Paste this login token on the Re::Rack login page:\n%s\n\n", raw)
	}
	fmt.Fprintf(&b, "It works once, for %d minutes. Asking for another one cancels this one.\nIf you did not ask, ignore this mail: nobody can log in without it.", int(loginTTL.Minutes()))
	return m.Send(ctx, a.Email, "Your Re::Rack login link", b.String())
}

// linkLimit spaces login links to one address by linkGap.
var linkLimit = struct {
	sync.Mutex
	last map[string]time.Time
}{last: map[string]time.Time{}}

// linkWait is how long email must still wait for another link, 0 when it may
// have one now, which it then records.
func linkWait(email string, now time.Time) time.Duration {
	linkLimit.Lock()
	defer linkLimit.Unlock()
	for e, at := range linkLimit.last { // keep the map small
		if now.Sub(at) >= linkGap {
			delete(linkLimit.last, e)
		}
	}
	if at, ok := linkLimit.last[email]; ok {
		return linkGap - now.Sub(at)
	}
	linkLimit.last[email] = now
	return 0
}

// links counts the login mails being sent in the background (tests wait on it).
var links sync.WaitGroup

// requestLink mails a login token to the active account with the given email.
// The reply is the same, and as fast, whether or not the account exists: the
// lookup and the mail happen after it, and a failure is only logged. One
// address gets one link per linkGap (429 with Retry-After), whoever asks.
// "delivery":"log" says no mail server is set up: the link is in the app log.
func (au auth) requestLink(w http.ResponseWriter, r *http.Request) {
	serve(func(r *http.Request) (int, any, error) {
		var in struct {
			Email string `json:"email"`
		}
		if err := decode(r, &in); err != nil {
			return 0, nil, err
		}
		email := models.NormalizeEmail(in.Email)
		if wait := linkWait(email, time.Now()); wait > 0 {
			secs := int(wait.Seconds()) + 1
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			return 0, nil, fmt.Errorf("%w: a login link was just sent to this address: wait %d s before asking for another", errTooMany, secs)
		}
		links.Add(1)
		go func() {
			defer links.Done()
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if err := au.mailLink(ctx, email); err != nil {
				log.Printf("login link: %v", err)
			}
		}()
		body := map[string]string{"status": "if the account exists, a login link was sent"}
		if _, ok := au.mailer.(mail.LogMailer); ok {
			body["delivery"] = "log"
		}
		return http.StatusOK, body, nil
	})(w, r)
}

// mailLink sends a login link to the active account with email, if any.
func (au auth) mailLink(ctx context.Context, email string) error {
	var a models.Account
	err := au.db.Where("email = ? AND deactivated = ?", email, false).Limit(1).Find(&a).Error
	if err != nil || a.ID == 0 {
		return err
	}
	return au.db.Transaction(func(tx *gorm.DB) error { return sendLink(ctx, tx, au.mailer, &a) })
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
		var n int64
		if err := tx.Model(&models.Account{}).Where("id = ? AND deactivated = ?", t.AccountID, false).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w: this account is deactivated: ask an admin", errUnauthorized)
		}
		s.AccountID = t.AccountID
		if err := tx.Create(&s).Error; err != nil {
			return err
		}
		// A completed login, not a link sent: what a scheduled report's
		// recipients need (SPEC §12). The column is read-only to GORM.
		return tx.Exec("UPDATE accounts SET last_login_at = ? WHERE id = ?", time.Now(), t.AccountID).Error
	})
	body := map[string]any{"token": raw, "expires_at": s.ExpiresAt}
	return http.StatusOK, body, err
}

// logout ends the session whose bearer token the request carries, if any: a
// token left in a browser after logging out no longer works. Always 204.
func (au auth) logout(r *http.Request) (int, any, error) {
	raw, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if raw == "" {
		return http.StatusNoContent, nil, nil
	}
	return http.StatusNoContent, nil, au.db.Where("token_hash = ?", hashToken(raw)).Delete(&models.Session{}).Error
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

// sessionAccount resolves the request's bearer token to its active account,
// and pushes the session's end back to sessionTTL from now (sliding), at most
// once per sessionRenew.
func sessionAccount(db *gorm.DB, r *http.Request) (models.Account, error) {
	var a models.Account
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || raw == "" {
		return a, fmt.Errorf("%w: missing bearer token", errUnauthorized)
	}
	now := time.Now()
	err := db.Joins("JOIN sessions ON sessions.account_id = accounts.id").
		Where("sessions.token_hash = ? AND sessions.expires_at > ? AND accounts.deactivated = ?", hashToken(raw), now, false).
		First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return a, fmt.Errorf("%w: invalid or expired session", errUnauthorized)
	}
	if err != nil {
		return a, err
	}
	return a, db.Model(&models.Session{}).
		Where("token_hash = ? AND expires_at < ?", hashToken(raw), now.Add(sessionTTL-sessionRenew)).
		Update("expires_at", now.Add(sessionTTL)).Error
}
