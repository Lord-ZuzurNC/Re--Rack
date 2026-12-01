package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

var tokenRe = regexp.MustCompile(`\b[0-9a-f]{64}\b`)

// lastToken is the login token in the most recent mail, sent to want.
func (a *api) lastToken(want string) string {
	a.t.Helper()
	if len(a.mail.to) == 0 {
		a.t.Fatal("no mail sent")
	}
	if to := a.mail.to[len(a.mail.to)-1]; to != want {
		a.t.Fatalf("mail sent to %q, want %q", to, want)
	}
	tok := tokenRe.FindString(a.mail.bodies[len(a.mail.bodies)-1])
	if tok == "" {
		a.t.Fatalf("no token in mail %q", a.mail.bodies[len(a.mail.bodies)-1])
	}
	return tok
}

func TestLoginFlow(t *testing.T) {
	a := newAPI(t)
	created, err := models.BootstrapAdmin(a.gdb, "root@example.com")
	if err != nil || created {
		t.Fatalf("bootstrap on a non-empty table = %v, %v; want false, nil", created, err)
	}
	a.session("tech@example.com", models.RoleTech)

	sent := `{"status":"if the account exists, a login link was sent"}` + "\n"
	if r := a.as("", "POST", "/api/v1/auth/request-link", `{"email":"Tech@Example.com"}`); r.code != 200 || r.body != sent {
		t.Fatalf("request-link = %d %s", r.code, r.body)
	}
	tok := a.lastToken("tech@example.com")
	var stored models.LoginToken
	a.gdb.First(&stored)
	if stored.TokenHash == tok || stored.TokenHash != hashToken(tok) {
		t.Errorf("stored %q, want the hash of the token only", stored.TokenHash)
	}
	if ttl := time.Until(stored.ExpiresAt); ttl < 14*time.Minute || ttl > loginTTL {
		t.Errorf("login token ttl = %v", ttl)
	}

	// Unknown emails get the same answer and no mail.
	if r := a.as("", "POST", "/api/v1/auth/request-link", `{"email":"nobody@example.com"}`); r.code != 200 || r.body != sent {
		t.Errorf("unknown email = %d %s", r.code, r.body)
	}
	if len(a.mail.to) != 1 {
		t.Errorf("mails = %v, want only the one to tech", a.mail.to)
	}

	lastLogin := func(email string) *time.Time {
		var acc models.Account
		a.gdb.Where("email = ?", email).First(&acc)
		return acc.LastLoginAt
	}
	if lastLogin("tech@example.com") != nil {
		t.Error("a link sent is no login: last_login_at set")
	}
	r := a.as("", "POST", "/api/v1/auth/verify", fmt.Sprintf(`{"token":%q}`, tok))
	if r.code != 200 {
		t.Fatalf("verify = %d %s", r.code, r.body)
	}
	if at := lastLogin("tech@example.com"); at == nil || time.Since(*at) > time.Minute {
		t.Errorf("last_login_at after verify = %v", at)
	}
	// Read-only: neither a create nor an update writes it.
	id := a.create("accounts", `{"email":"new@example.com","global_role":"tech","last_login_at":"2020-01-01T00:00:00Z"}`)
	if lastLogin("new@example.com") != nil {
		t.Error("a create set last_login_at")
	}
	var tech models.Account
	a.gdb.Where("email = ?", "tech@example.com").First(&tech)
	a.must(200, "PUT", fmt.Sprintf("/api/v1/accounts/%d", tech.ID), `{"email":"tech@example.com","global_role":"tech"}`)
	if lastLogin("tech@example.com") == nil {
		t.Error("an update cleared last_login_at")
	}
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/accounts/%d", id), "")
	session, _ := r.json["token"].(string)
	exp, _ := time.Parse(time.RFC3339Nano, fmt.Sprint(r.json["expires_at"]))
	if !tokenRe.MatchString(session) || session == tok {
		t.Errorf("session token = %q", session)
	}
	if ttl := time.Until(exp); ttl < 23*time.Hour || ttl > sessionTTL {
		t.Errorf("session ttl = %v", ttl)
	}
	if n := a.gdb.Find(&[]models.LoginToken{}).RowsAffected; n != 0 {
		t.Errorf("%d login tokens left, want the used one gone", n)
	}

	a.must(201, "POST", "/api/v1/buildings", `{"name":"HQ"}`)
	if r := a.as(session, "POST", "/api/v1/buildings", `{"name":"Annex"}`); r.code != 201 {
		t.Errorf("tech session create = %d %s", r.code, r.body)
	}
	if r := a.as(session, "GET", "/api/v1/accounts", ""); r.code != 403 {
		t.Errorf("tech session accounts = %d %s", r.code, r.body)
	}

	for _, body := range []string{
		fmt.Sprintf(`{"token":%q}`, tok), // already used
		`{"token":"` + strings.Repeat("0", 64) + `"}`,
		`{"token":""}`,
	} {
		if r := a.as("", "POST", "/api/v1/auth/verify", body); r.code != 401 {
			t.Errorf("verify %s = %d %s, want 401", body, r.code, r.body)
		}
	}
	a.must(400, "POST", "/api/v1/auth/verify", `{"token":`)
	a.must(400, "POST", "/api/v1/auth/request-link", `{"mail":"tech@example.com"}`)

	// An expired login token is refused and stays unusable.
	a.as("", "POST", "/api/v1/auth/request-link", `{"email":"tech@example.com"}`)
	tok = a.lastToken("tech@example.com")
	a.gdb.Model(&models.LoginToken{}).Where("1 = 1").Update("expires_at", time.Now().Add(-time.Second))
	if r := a.as("", "POST", "/api/v1/auth/verify", fmt.Sprintf(`{"token":%q}`, tok)); r.code != 401 {
		t.Errorf("expired token = %d %s", r.code, r.body)
	}
}

func TestRequireSession(t *testing.T) {
	a := newAPI(t)
	viewer := a.session("viewer@example.com", models.RoleViewer)
	expired := a.session("late@example.com", models.RoleTech)
	a.gdb.Model(&models.Session{}).Where("token_hash = ?", hashToken(expired)).Update("expires_at", time.Now().Add(-time.Second))

	for _, h := range []string{"", "Bearer", "Bearer ", "Basic " + a.token, "bearer " + a.token,
		"Bearer " + strings.Repeat("0", 64), "Bearer " + expired} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/buildings", nil)
		req.Header.Set("Authorization", h)
		a.h.ServeHTTP(rec, req)
		if rec.Code != 401 || !strings.Contains(rec.Body.String(), `"error":"unauthorized: `) {
			t.Errorf("Authorization %q = %d %s, want 401", h, rec.Code, rec.Body)
		}
	}
	// Path tricks resolve to the protected route.
	for _, p := range []string{"/api/v1/auth/../buildings", "/api/v1//buildings", "/api/v1/accounts/"} {
		if r := a.as("", "GET", p, ""); r.code != 401 {
			t.Errorf("GET %s without session = %d, want 401", p, r.code)
		}
	}
	if r := a.as(viewer, "POST", "/api/v1/auth/../buildings", `{"name":"x"}`); r.code != 403 {
		t.Errorf("viewer POST via ../ = %d, want 403", r.code)
	}

	// Outside /api/v1/ and under /api/v1/auth/ no session is needed.
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(299) })
	open := RequireSession(a.gdb, mux)
	for _, p := range []string{"/healthz", "/", "/api/v1", "/api/v1/", "/api/v1/auth/verify", "/api/v1/auth/request-link"} {
		rec := httptest.NewRecorder()
		open.ServeHTTP(rec, httptest.NewRequest("POST", p, nil))
		if rec.Code != 299 {
			t.Errorf("POST %s = %d, want it passed through", p, rec.Code)
		}
	}
}

func TestGlobalRoles(t *testing.T) {
	a := newAPI(t)
	viewer := a.session("viewer@example.com", models.RoleViewer)
	tech := a.session("tech@example.com", models.RoleTech)
	b := a.create("buildings", `{"name":"HQ"}`)
	one := fmt.Sprintf("/api/v1/buildings/%d", b)

	for _, tt := range []struct {
		token, method, path, body string
		code                      int
	}{
		{viewer, "GET", "/api/v1/buildings", "", 200},
		{viewer, "GET", one, "", 200},
		{viewer, "POST", "/api/v1/buildings", `{"name":"x"}`, 403},
		{viewer, "PUT", one, `{"name":"x"}`, 403},
		{viewer, "DELETE", one, "", 403},
		{viewer, "GET", "/api/v1/accounts", "", 403},
		{viewer, "GET", "/api/v1/project-memberships", "", 403},
		{tech, "GET", "/api/v1/accounts", "", 403},
		{tech, "GET", "/api/v1/accounts/1", "", 403},
		{tech, "POST", "/api/v1/accounts", `{"email":"me@example.com","global_role":"admin"}`, 403},
		{tech, "PUT", "/api/v1/accounts/2", `{"email":"tech@example.com","global_role":"admin"}`, 403},
		{tech, "GET", "/api/v1/project-memberships", "", 403},
		{tech, "POST", "/api/v1/project-memberships", `{"account_id":3,"project_id":1,"role":"project-manager"}`, 403},
		{tech, "PUT", one, `{"name":"Head office"}`, 200},
		{tech, "POST", "/api/v1/buildings", `{"name":"Annex"}`, 201},
		{tech, "DELETE", "/api/v1/buildings/2", "", 403}, // a spatial container: admin only (DESIGN §5)
	} {
		if r := a.as(tt.token, tt.method, tt.path, tt.body); r.code != tt.code {
			t.Errorf("%s %s %s = %d %s, want %d", tt.token[:6], tt.method, tt.path, r.code, r.body, tt.code)
		}
	}
	a.must(204, "DELETE", "/api/v1/buildings/2", "")
	if r := a.must(200, "GET", one, ""); r.json["name"] != "Head office" {
		t.Errorf("viewer writes leaked through: %s", r.body)
	}
	if r := a.must(200, "GET", "/api/v1/accounts/3", ""); r.json["global_role"] != models.RoleTech {
		t.Errorf("tech promoted itself: %s", r.body)
	}
}

func TestAccounts(t *testing.T) {
	a := newAPI(t)
	r := a.must(201, "POST", "/api/v1/accounts", `{"id":9,"email":"New@Example.com","global_role":"tech"}`)
	if r.body != `{"id":2,"email":"new@example.com","global_role":"tech","display_name":"","webhook_url":"","mute_mail":false,"mute_webhook":false,"mute_in_app":false,"last_login_at":null}`+"\n" {
		t.Errorf("create = %s", r.body)
	}
	// Creating an account sends its first login link.
	tok := a.lastToken("new@example.com")
	if r := a.as("", "POST", "/api/v1/auth/verify", fmt.Sprintf(`{"token":%q}`, tok)); r.code != 200 {
		t.Errorf("first link = %d %s", r.code, r.body)
	}
	list := a.must(200, "GET", "/api/v1/accounts", "").body
	// The admin's session was made without a login; the new account just logged in.
	if !strings.HasPrefix(list, `[{"id":1,"email":"admin@example.com","global_role":"admin","display_name":"","webhook_url":"","mute_mail":false,"mute_webhook":false,"mute_in_app":false,"last_login_at":null},{"id":2,"email":"new@example.com","global_role":"tech","display_name":"","webhook_url":"","mute_mail":false,"mute_webhook":false,"mute_in_app":false,"last_login_at":"`) {
		t.Errorf("list = %s", list)
	}

	for _, tt := range []struct {
		body string
		code int
	}{
		{`{"email":"NEW@example.com","global_role":"viewer"}`, 409},
		{`{"email":"x@example.com","global_role":"root"}`, 422},
		{`{"email":"x@example.com"}`, 422},
		{`{"email":"not-an-email","global_role":"tech"}`, 422},
		{`{"email":"X <x@example.com>","global_role":"tech"}`, 422},
		{`{"email":"","global_role":"tech"}`, 422},
		{`{"email":"x@example.com","global_role":"tech","token_hash":"x"}`, 400},
	} {
		if r := a.do("POST", "/api/v1/accounts", tt.body); r.code != tt.code {
			t.Errorf("POST %s = %d %s, want %d", tt.body, r.code, r.body, tt.code)
		}
	}

	// A mail failure rolls the account back.
	a.mail.err = errors.New("smtp down")
	a.must(500, "POST", "/api/v1/accounts", `{"email":"lost@example.com","global_role":"tech"}`)
	a.mail.err = nil
	if n := a.gdb.Where("email = ?", "lost@example.com").Find(&[]models.Account{}).RowsAffected; n != 0 {
		t.Error("account kept after failed mail")
	}
	a.mail.err = errors.New("smtp down")
	a.must(500, "POST", "/api/v1/auth/request-link", `{"email":"new@example.com"}`)
	a.mail.err = nil
}

func TestMemberships(t *testing.T) {
	a := newAPI(t)
	tech := a.session("tech@example.com", models.RoleTech)
	a.session("viewer@example.com", models.RoleViewer)
	p := a.create("projects", `{"project_code":"P-1","project_name":"Net","color":"red"}`)

	member := func(account, project int, role string) string {
		return fmt.Sprintf(`{"account_id":%d,"project_id":%d,"role":%q}`, account, project, role)
	}
	r := a.must(201, "POST", "/api/v1/project-memberships", member(2, p, "project-manager"))
	if r.body != `{"id":1,"account_id":2,"project_id":1,"role":"project-manager"}`+"\n" {
		t.Errorf("create = %s", r.body)
	}
	a.must(201, "POST", "/api/v1/project-memberships", member(1, p, "engineer")) // admins may hold project roles
	for _, tt := range []struct {
		body string
		code int
	}{
		{member(3, p, "engineer"), 422}, // viewer
		{member(2, p, "engineer"), 409}, // already a member
		{member(2, p, "owner"), 422},
		{member(2, p, ""), 422},
		{member(9, p, "engineer"), 422},
		{member(2, 9, "engineer"), 422},
	} {
		if r := a.do("POST", "/api/v1/project-memberships", tt.body); r.code != tt.code {
			t.Errorf("POST %s = %d %s, want %d", tt.body, r.code, r.body, tt.code)
		}
	}
	if r := a.do("POST", "/api/v1/project-memberships", member(3, p, "engineer")); !strings.Contains(r.body, "viewer") {
		t.Errorf("viewer rejection = %s", r.body)
	}
	// Moving a membership onto a viewer is rejected too.
	a.must(422, "PUT", "/api/v1/project-memberships/1", member(3, p, "engineer"))
	a.must(200, "PUT", "/api/v1/project-memberships/1", member(2, p, "system-engineer"))

	// A member cannot be made a viewer, deleted, or lose its project.
	a.must(409, "PUT", "/api/v1/accounts/2", `{"email":"tech@example.com","global_role":"viewer"}`)
	a.must(409, "DELETE", "/api/v1/accounts/2", "")
	a.must(409, "DELETE", fmt.Sprintf("/api/v1/projects/%d", p), "")
	a.must(200, "PUT", "/api/v1/accounts/3", `{"email":"viewer@example.com","global_role":"viewer"}`)
	a.must(200, "PUT", "/api/v1/accounts/2", `{"email":"tech@example.com","global_role":"admin"}`)

	// Once its role is gone the account can be deleted, which ends its sessions.
	a.must(204, "DELETE", "/api/v1/project-memberships/1", "")
	a.must(200, "PUT", "/api/v1/accounts/2", `{"email":"tech@example.com","global_role":"viewer"}`)
	a.must(204, "DELETE", "/api/v1/accounts/2", "")
	if r := a.as(tech, "GET", "/api/v1/buildings", ""); r.code != 401 {
		t.Errorf("deleted account's session = %d, want 401", r.code)
	}
}

func TestNewToken(t *testing.T) {
	raw, hash := newToken()
	raw2, _ := newToken()
	if !tokenRe.MatchString(raw) || raw == raw2 || hash != hashToken(raw) || hash == raw {
		t.Errorf("newToken = %q, %q (second %q)", raw, hash, raw2)
	}
	if hashToken("abc") != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Error("hashToken is not hex sha256")
	}
}
