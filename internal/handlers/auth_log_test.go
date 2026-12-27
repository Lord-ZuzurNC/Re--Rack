package handlers

import (
	"bytes"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/logging"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	prev := slog.Default()
	var buf bytes.Buffer
	logging.Setup(&buf)
	t.Cleanup(func() { slog.SetDefault(prev); log.SetOutput(os.Stderr) })
	return &buf
}

func TestAuthSecurityLogsLeakNothing(t *testing.T) {
	a := newAPI(t)
	a.h = logging.HTTP(http.NewServeMux(), a.h)
	resetLinkLimit()
	defer resetLinkLimit()
	techSession := a.session("tech@example.com", models.RoleTech)
	buf := captureLogs(t)

	a.as("", "POST", "/api/v1/auth/request-link", `{"email":"tech@example.com"}`)
	tok := a.lastToken("tech@example.com")
	ok := a.as("", "POST", "/api/v1/auth/verify", `{"token":"`+tok+`","client":"api"}`)
	apiToken, _ := ok.json["token"].(string)
	if ok.code != 200 || apiToken == "" {
		t.Fatalf("verify = %d %s", ok.code, ok.body)
	}
	a.as("", "POST", "/api/v1/auth/verify", `{"token":"`+tok+`","client":"api"}`) // reused: refused
	a.as("", "POST", "/api/v1/auth/verify", `{"token":"x","client":"evil-client-value"}`)
	a.as("not-a-session-secret", "GET", "/api/v1/buildings?email=tech@example.com", "")
	if r := a.as(techSession, "POST", "/api/v1/accounts", `{"email":"new@example.com"}`); r.code != 403 {
		t.Fatalf("tech creating an account = %d", r.code)
	}
	a.as(apiToken, "POST", "/api/v1/auth/logout", "")
	resetLinkLimit()
	a.mail.err = errors.New("550 5.1.1 <tech@example.com> unknown user")
	a.as("", "POST", "/api/v1/auth/request-link", `{"email":"tech@example.com"}`)
	links.Wait()

	out := buf.String()
	for _, leak := range []string{"tech@example.com", "new@example.com", tok, apiToken, techSession,
		"not-a-session-secret", "evil-client-value", "unknown user", "/api/v1/", "SELECT", "token_hash"} {
		if strings.Contains(out, leak) {
			t.Errorf("security log leaks %q:\n%s", leak, out)
		}
	}
	for _, want := range []string{
		`"event":"login_link_request","outcome":"success"`,
		`"client":"api","account_id":2,"event":"login","outcome":"success"`,
		`"reason":"unauthorized","event":"login","outcome":"failure"`,
		`"reason":"bad_request","event":"login","outcome":"failure"`,
		`"reason":"unauthorized","event":"access","outcome":"failure"`,
		`"account_id":2,"role":"tech","reason":"forbidden","event":"access","outcome":"failure"`,
		`"event":"logout","outcome":"success"`,
		`"event":"login_link_mail"`,
		`"outcome":"failure","reason":"internal"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("security log lacks %s:\n%s", want, out)
		}
	}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.Contains(l, `"msg":"security"`) && !strings.Contains(l, `"request_id":"`) {
			t.Errorf("security line without request id: %s", l)
		}
	}
}

func TestRequestLinkDevModeOnly(t *testing.T) {
	a := newAPI(t)
	resetLinkLimit()
	defer resetLinkLimit()
	a.session("tech@example.com", models.RoleTech)
	buf := captureLogs(t)
	for _, tc := range []struct {
		mailer   mail.LogMailer
		delivery bool
	}{{mail.LogMailer{}, false}, {mail.LogMailer{Dev: &bytes.Buffer{}}, true}} {
		resetLinkLimit()
		buf.Reset()
		mux := http.NewServeMux()
		API(mux, a.gdb, tc.mailer)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/auth/request-link", strings.NewReader(`{"email":"tech@example.com"}`))
		RequireSession(a.gdb, mux).ServeHTTP(rec, req)
		links.Wait()
		body := rec.Body.String()
		if rec.Code != 200 || strings.Contains(body, `"delivery":"log"`) != tc.delivery || tokenRe.MatchString(body) {
			t.Errorf("dev %v: reply %d %s", tc.delivery, rec.Code, body)
		}
		if tokenRe.MatchString(buf.String()) || strings.Contains(buf.String(), "tech@example.com") {
			t.Errorf("dev %v: JSON log carries the token or address: %s", tc.delivery, buf.String())
		}
		if dev, _ := tc.mailer.Dev.(*bytes.Buffer); dev != nil && !tokenRe.MatchString(dev.String()) {
			t.Errorf("dev output lacks the token: %q", dev.String())
		}
	}
}
