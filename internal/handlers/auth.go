package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/authz"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/logging"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

const (
	loginTTL = 15 * time.Minute
	// sessionTTL is how long a session lasts unused: each use pushes its end
	// back (sliding), at most once per sessionRenew.
	sessionTTL    = 7 * 24 * time.Hour
	sessionRenew  = time.Hour
	sessionCookie = "rerack_session"
	csrfCookie    = "rerack_csrf"
	// linkGap is the least time between two login links to one address.
	linkGap = time.Minute
	// linkIPMax is per client IP and minute; behind a reverse proxy every user shares one IP.
	linkIPMax         = 30
	linkLimitCapacity = 4096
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

// ponytail: expired sessions are never purged, and login link limits are
// in memory, per process.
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

// sendLink stores a new login token for a, keeping the newest unexpired
// earlier one, and mails it: a link that signs in when PublicURL is
// set, the token to paste on the login page either way.
func sendLink(ctx context.Context, tx *gorm.DB, m mail.Mailer, a *models.Account) error {
	raw, hash := newToken()
	now := time.Now()
	previous := tx.Model(&models.LoginToken{}).Select("id").
		Where("account_id = ? AND expires_at > ?", a.ID, now).Order("id DESC").Limit(1)
	if err := tx.Where("account_id = ? AND id NOT IN (?)", a.ID, previous).Delete(&models.LoginToken{}).Error; err != nil {
		return err
	}
	t := &models.LoginToken{TokenHash: hash, AccountID: a.ID, ExpiresAt: now.Add(loginTTL)}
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
	fmt.Fprintf(&b, "It works once, for %d minutes. Only the two newest unexpired tokens can be used.\nIf you did not ask, ignore this mail: nobody can log in without it.", int(loginTTL.Minutes()))
	subject := "Your Re::Rack login token"
	if PublicURL != "" {
		subject = "Your Re::Rack login link"
	}
	return m.Send(ctx, a.Email, subject, b.String())
}

type linkAttempt struct {
	at    time.Time
	count int
}

// Address and IP limits share a bounded map. New keys are refused while the
// map is full, until an existing entry expires.
var linkLimit = struct {
	sync.Mutex
	last map[string]linkAttempt
}{last: map[string]linkAttempt{}}

func linkWait(email, ip string, now time.Time) (time.Duration, string) {
	linkLimit.Lock()
	defer linkLimit.Unlock()
	for key, attempt := range linkLimit.last {
		if now.Sub(attempt.at) >= linkGap {
			delete(linkLimit.last, key)
		}
	}
	ipKey, emailKey := "ip:"+ip, "email:"+email
	ipAttempt, knownIP := linkLimit.last[ipKey]
	if ipAttempt.count >= linkIPMax {
		return ipAttempt.at.Add(linkGap).Sub(now), "too many login link requests from this IP address"
	}
	if attempt, ok := linkLimit.last[emailKey]; ok {
		return attempt.at.Add(linkGap).Sub(now), "a login link was just sent to this address"
	}
	needed := 1
	if !knownIP {
		needed++
		ipAttempt.at = now
	}
	if len(linkLimit.last)+needed > linkLimitCapacity {
		return linkGap, "too many login link requests"
	}
	ipAttempt.count++
	linkLimit.last[ipKey] = ipAttempt
	linkLimit.last[emailKey] = linkAttempt{at: now}
	return 0, ""
}

// links counts the login mails being sent in the background (tests wait on it).
var links sync.WaitGroup

// requestLink mails a login token to the active account with the given email.
// The reply is the same, and as fast, whether or not the account exists: the
// lookup and the mail happen after it, and a failure is only logged. One
// address gets one link per linkGap (429 with Retry-After), whoever asks.
// "delivery":"log" says the server runs the MAIL_DEV_LOG developer mailer:
// the link is on its stderr, never in the JSON log or this reply.
func (au auth) requestLink(w http.ResponseWriter, r *http.Request) {
	serve(func(r *http.Request) (_ int, _ any, err error) {
		var in struct {
			Email string `json:"email"`
		}
		if err := decode(r, &in); err != nil {
			return 0, nil, err
		}
		defer func() { authEvent(r, "login_link_request", err) }()
		email := models.NormalizeEmail(in.Email)
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		if wait, reason := linkWait(email, ip, time.Now()); wait > 0 {
			secs := int(math.Ceil(wait.Seconds()))
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			return 0, nil, fmt.Errorf("%w: %s: wait %d s before asking for another", errTooMany, reason, secs)
		}
		links.Add(1)
		id := logging.RequestID(r.Context())
		go func() {
			defer links.Done()
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if err := au.mailLink(ctx, email); err != nil {
				slog.LogAttrs(ctx, slog.LevelWarn, "security", slog.String("event", "login_link_mail"),
					slog.String("request_id", id), slog.String("outcome", "failure"), slog.String("reason", logging.ErrorKind(err)))
			}
		}()
		body := map[string]string{"status": "if the account exists, a login link was sent"}
		if mail.DevLog(au.mailer) {
			body["delivery"] = "log"
		}
		return http.StatusOK, body, nil
	})(w, r)
}

// mailLink sends a login link to the active account with email, if any.
func (au auth) mailLink(ctx context.Context, email string) error {
	return au.db.Transaction(func(tx *gorm.DB) error {
		var a models.Account
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("email = ? AND deactivated = ?", email, false).Limit(1).Find(&a).Error
		if err != nil || a.ID == 0 {
			return err
		}
		return sendLink(ctx, tx, au.mailer, &a)
	})
}

// verify consumes a login token and opens a session.
func (au auth) verify(w http.ResponseWriter, r *http.Request) {
	serve(func(r *http.Request) (_ int, _ any, err error) {
		var in struct {
			Token  string `json:"token"`
			Client string `json:"client"`
		}
		var s models.Session
		defer func() {
			client := "browser"
			if in.Client != "" {
				client = "api" // anything else was refused: never log the raw value
			}
			attrs := []slog.Attr{slog.String("client", client)}
			if s.AccountID != 0 {
				attrs = append(attrs, slog.Uint64("account_id", uint64(s.AccountID)))
			}
			authEvent(r, "login", err, attrs...)
		}()
		if err := decode(r, &in); err != nil {
			return 0, nil, err
		}
		if in.Client != "" && in.Client != "api" {
			return 0, nil, fmt.Errorf("%w: unknown login client", errBadRequest)
		}
		browser := in.Client == ""
		if browser && !sameOrigin(r) {
			return 0, nil, fmt.Errorf("%w: login CSRF requires a same-origin Origin or Referer", errForbidden)
		}
		raw, _ := newToken()
		s = models.Session{TokenHash: sessionHash(raw, browser), ExpiresAt: time.Now().Add(sessionTTL)}
		err = au.db.Transaction(func(tx *gorm.DB) error {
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
		if err != nil {
			return 0, nil, err
		}
		body := map[string]any{"expires_at": s.ExpiresAt}
		if browser {
			csrf, _ := newToken()
			setSessionCookies(w, r, raw, csrf, int(sessionTTL.Seconds()))
		} else {
			body["token"] = raw
		}
		return http.StatusOK, body, nil
	})(w, r)
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") || strings.HasPrefix(PublicURL, "https://")
}

func setSessionCookies(w http.ResponseWriter, r *http.Request, raw, csrf string, maxAge int) {
	secure := isHTTPS(r)
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: raw, Path: "/", MaxAge: maxAge,
		SameSite: http.SameSiteLaxMode, Secure: secure, HttpOnly: true,
	})
	// The CSRF cookie must stay readable so the client can echo it in X-CSRF-Token.
	http.SetCookie(w, &http.Cookie{
		Name: csrfCookie, Value: csrf, Path: "/", MaxAge: maxAge,
		SameSite: http.SameSiteLaxMode, Secure: secure, HttpOnly: false,
	})
}

// Browser session credentials and API bearer credentials use different hash inputs.
func sessionHash(raw string, browser bool) string {
	if browser {
		return hashToken(sessionCookie + ":" + raw)
	}
	return hashToken(raw)
}

func sessionCredential(r *http.Request) (raw string, browser bool) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		return c.Value, true
	}
	raw, _ = strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return raw, false
}

func checkCSRF(r *http.Request) error {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return nil
	}
	if !sameOrigin(r) {
		return fmt.Errorf("%w: CSRF requires a same-origin Origin or Referer", errForbidden)
	}
	c, err := r.Cookie(csrfCookie)
	if err != nil || c.Value == "" || subtle.ConstantTimeCompare([]byte(c.Value), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
		return fmt.Errorf("%w: CSRF token is missing or does not match", errForbidden)
	}
	return nil
}

func sameOrigin(r *http.Request) bool {
	source := r.Header.Values("Origin")
	var u *url.URL
	var err error
	switch len(source) {
	case 0:
		u, err = url.Parse(r.Referer())
	case 1:
		u, err = url.Parse(source[0])
		if err == nil && (u.Path != "" || u.ForceQuery || u.RawQuery != "" || strings.Contains(source[0], "#")) {
			return false
		}
	default:
		return false
	}
	if err != nil || u.Host == "" || u.User != nil {
		return false
	}
	// Behind a proxy that rewrites Host or drops X-Forwarded-Proto, the configured address still matches.
	if p, err := url.Parse(PublicURL); PublicURL != "" && err == nil && u.Scheme == p.Scheme && strings.EqualFold(u.Host, p.Host) {
		return true
	}
	scheme, port := "http", ":80"
	if isHTTPS(r) {
		scheme, port = "https", ":443"
	}
	return u.Scheme == scheme && strings.EqualFold(strings.TrimSuffix(u.Host, port), strings.TrimSuffix(r.Host, port))
}

// logout revokes the presented session and clears browser credentials.
func (au auth) logout(w http.ResponseWriter, r *http.Request) {
	serve(func(r *http.Request) (_ int, _ any, err error) {
		defer func() { authEvent(r, "logout", err) }()
		raw, browser := sessionCredential(r)
		if browser {
			if err := checkCSRF(r); err != nil {
				return 0, nil, err
			}
		}
		if raw != "" {
			if err := au.db.Where("token_hash = ?", sessionHash(raw, browser)).Delete(&models.Session{}).Error; err != nil {
				return 0, nil, err
			}
		}
		if browser {
			setSessionCookies(w, r, "", "", -1)
		}
		return http.StatusNoContent, nil, nil
	})(w, r)
}

// RequireSession guards the API with a session cookie or an API bearer token.
// Cookie-authenticated writes also require CSRF validation.
func RequireSession(db *gorm.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean(r.URL.Path)
		if !strings.HasPrefix(p, "/api/v1/") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		switch p {
		case "/api/v1/auth/mail-mode", "/api/v1/auth/request-link", "/api/v1/auth/verify", "/api/v1/auth/logout":
			next.ServeHTTP(w, r)
			return
		}
		raw, browser := sessionCredential(r)
		a, err := sessionAccount(db, w, r, raw, browser)
		if err == nil && !authz.RouteAllowed(a.GlobalRole, r.Method, p) {
			err = fmt.Errorf("%w: a %s account cannot %s %s", errForbidden, a.GlobalRole, r.Method, p)
		}
		if err != nil {
			var attrs []slog.Attr
			if a.ID != 0 {
				attrs = append(attrs, slog.Uint64("account_id", uint64(a.ID)), slog.String("role", string(a.GlobalRole)))
			}
			authEvent(r, "access", err, attrs...)
			serve(func(*http.Request) (int, any, error) { return 0, nil, err })(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), accountKey{}, a)))
	})
}

// authEvent logs one security event with its outcome and, on failure, a
// reason label: never the address, token, cookie, path or raw error.
func authEvent(r *http.Request, event string, err error, attrs ...slog.Attr) {
	level, outcome := slog.LevelInfo, "success"
	if err != nil {
		level, outcome = slog.LevelWarn, "failure"
		attrs = append(attrs, slog.String("reason", authReason(err)))
	}
	attrs = append(attrs, slog.String("event", event), slog.String("outcome", outcome),
		slog.String("request_id", logging.RequestID(r.Context())))
	slog.LogAttrs(r.Context(), level, "security", attrs...)
}

func authReason(err error) string {
	switch {
	case errors.Is(err, errUnauthorized):
		return "unauthorized"
	case errors.Is(err, errForbidden):
		return "forbidden"
	case errors.Is(err, errTooMany):
		return "rate_limited"
	case errors.Is(err, errBadRequest):
		return "bad_request"
	}
	return logging.ErrorKind(err)
}

type accountKey struct{}

// account is the logged-in account of a request that went through
// RequireSession.
func account(r *http.Request) models.Account {
	a, _ := r.Context().Value(accountKey{}).(models.Account)
	return a
}

// sessionAccount resolves the credential to an active account and renews its
// expiry at most once per sessionRenew.
func sessionAccount(db *gorm.DB, w http.ResponseWriter, r *http.Request, raw string, browser bool) (models.Account, error) {
	var a models.Account
	if raw == "" {
		return a, fmt.Errorf("%w: missing session", errUnauthorized)
	}
	hash := sessionHash(raw, browser)
	now := time.Now()
	err := db.Joins("JOIN sessions ON sessions.account_id = accounts.id").
		Where("sessions.token_hash = ? AND sessions.expires_at > ? AND accounts.deactivated = ?", hash, now, false).
		First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return a, fmt.Errorf("%w: invalid or expired session", errUnauthorized)
	}
	if err != nil {
		return a, err
	}
	if browser {
		if err := checkCSRF(r); err != nil {
			return a, err
		}
	}
	res := db.Model(&models.Session{}).
		Where("token_hash = ? AND expires_at < ?", hash, now.Add(sessionTTL-sessionRenew)).
		Update("expires_at", now.Add(sessionTTL))
	if res.Error == nil && res.RowsAffected != 0 && browser {
		csrf, _ := r.Cookie(csrfCookie)
		var value string
		if csrf != nil {
			value = csrf.Value
		}
		if value == "" {
			value, _ = newToken()
		}
		setSessionCookies(w, r, raw, value, int(sessionTTL.Seconds()))
	}
	return a, res.Error
}
