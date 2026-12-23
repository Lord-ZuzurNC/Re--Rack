package handlers

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

var (
	tokenRe = regexp.MustCompile(`\b[0-9a-f]{64}\b`)
	codeRe  = regexp.MustCompile(`\b[0-9]{6}\b`)
)

// lastCode is the confirmation code in the most recent mail, sent to want.
func (a *api) lastCode(want string) string {
	a.t.Helper()
	if n := len(a.mail.to); n == 0 || a.mail.to[n-1] != want {
		a.t.Fatalf("last mail to %v, want %q", a.mail.to, want)
	}
	code := codeRe.FindString(a.mail.bodies[len(a.mail.bodies)-1])
	if code == "" {
		a.t.Fatalf("no code in mail %q", a.mail.bodies[len(a.mail.bodies)-1])
	}
	return code
}

// newAccount creates an account the way an admin does: request, then confirm
// the mailed code. It returns the confirm reply.
func (a *api) newAccount(body, email string) response {
	a.t.Helper()
	p := a.must(202, "POST", "/api/v1/accounts", body)
	return a.must(201, "POST", "/api/v1/accounts/confirm", fmt.Sprintf(`{"id":%v,"code":%q}`, p.json["id"], a.lastCode(email)))
}

// exists reports whether an account with email is stored.
func (a *api) exists(email string) bool {
	return a.gdb.Where("email = ?", email).Find(&[]models.Account{}).RowsAffected > 0
}

// resetLinkLimit forgets every login link sent, as linkGap passing does.
func resetLinkLimit() {
	linkLimit.Lock()
	defer linkLimit.Unlock()
	clear(linkLimit.last)
}

// lastToken is the login token in the most recent mail, sent to want.
func (a *api) lastToken(want string) string {
	a.t.Helper()
	links.Wait() // request-link mails after replying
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
	links.Wait()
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
	r := a.as("", "POST", "/api/v1/auth/verify", fmt.Sprintf(`{"token":%q,"client":"api"}`, tok))
	if r.code != 200 {
		t.Fatalf("verify = %d %s", r.code, r.body)
	}
	if len(r.header.Values("Set-Cookie")) != 0 {
		t.Error("API bearer login should not set cookies")
	}
	if at := lastLogin("tech@example.com"); at == nil || time.Since(*at) > time.Minute {
		t.Errorf("last_login_at after verify = %v", at)
	}
	// Read-only: neither a create nor an update writes it.
	id := a.newAccount(`{"email":"new@example.com","global_role":"tech"}`, "new@example.com").json["id"]
	if lastLogin("new@example.com") != nil {
		t.Error("a create set last_login_at")
	}
	var tech models.Account
	a.gdb.Where("email = ?", "tech@example.com").First(&tech)
	a.must(200, "PUT", fmt.Sprintf("/api/v1/accounts/%d", tech.ID), `{"email":"tech@example.com","global_role":"tech"}`)
	if lastLogin("tech@example.com") == nil {
		t.Error("an update cleared last_login_at")
	}
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/accounts/%v", id), "")
	session, _ := r.json["token"].(string)
	exp, _ := time.Parse(time.RFC3339Nano, fmt.Sprint(r.json["expires_at"]))
	if !tokenRe.MatchString(session) || session == tok {
		t.Errorf("session token = %q", session)
	}
	if ttl := time.Until(exp); ttl < sessionTTL-time.Minute || ttl > sessionTTL {
		t.Errorf("session ttl = %v", ttl)
	}
	if n := a.gdb.Find(&[]models.LoginToken{}).RowsAffected; n != 0 {
		t.Errorf("%d login tokens left, want the used one gone", n)
	}

	hq := a.must(201, "POST", "/api/v1/buildings", `{"name":"HQ"}`).json["id"]
	if r := a.as(session, "POST", "/api/v1/floors", fmt.Sprintf(`{"name":"F1","building_id":%v}`, hq)); r.code != 201 {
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

	// One link per address per linkGap, whoever asks, known address or not.
	for _, email := range []string{"tech@example.com", "nobody@example.com"} {
		r := a.as("", "POST", "/api/v1/auth/request-link", fmt.Sprintf(`{"email":%q}`, email))
		if wait, _ := strconv.Atoi(r.header.Get("Retry-After")); r.code != 429 || wait < 1 || wait > int(linkGap.Seconds()) {
			t.Errorf("%s again = %d %s, Retry-After %q", email, r.code, r.body, r.header.Get("Retry-After"))
		}
	}
	resetLinkLimit()

	// An expired login token is refused and stays unusable.
	a.as("", "POST", "/api/v1/auth/request-link", `{"email":"tech@example.com"}`)
	tok = a.lastToken("tech@example.com")
	a.gdb.Model(&models.LoginToken{}).Where("1 = 1").Update("expires_at", time.Now().Add(-time.Second))
	if r := a.as("", "POST", "/api/v1/auth/verify", fmt.Sprintf(`{"token":%q}`, tok)); r.code != 401 {
		t.Errorf("expired token = %d %s", r.code, r.body)
	}
}

func TestBrowserSession(t *testing.T) {
	a := newAPI(t)
	resetLinkLimit()
	a.as("", "POST", "/api/v1/auth/request-link", `{"email":"admin@example.com"}`)
	loginToken := a.lastToken("admin@example.com")
	call := func(req *http.Request, code int) *http.Response {
		t.Helper()
		rec := httptest.NewRecorder()
		a.h.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("%s %s = %d %s, want %d", req.Method, req.URL, rec.Code, rec.Body, code)
		}
		if code == 403 && !strings.Contains(rec.Body.String(), "CSRF") {
			t.Errorf("missing readable CSRF error: %s", rec.Body)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Error("session response must not be cached")
		}
		if strings.Contains(rec.Body.String(), `"token":`) {
			t.Error("browser reply exposed a session token")
		}
		return rec.Result()
	}
	cookies := func(res *http.Response, maxAge int) map[string]*http.Cookie {
		t.Helper()
		out := map[string]*http.Cookie{}
		for _, c := range res.Cookies() {
			if c.Path != "/" || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.MaxAge != maxAge || c.Domain != "" {
				t.Errorf("invalid cookie attributes: %v", c)
			}
			out[c.Name] = c
		}
		if len(out) != 2 || out["rerack_session"] == nil || out["rerack_csrf"] == nil {
			t.Fatalf("want session and CSRF cookies, got %v", out)
		}
		if !out["rerack_session"].HttpOnly || out["rerack_csrf"].HttpOnly {
			t.Error("only the session cookie should be HttpOnly")
		}
		return out
	}
	const origin = "https://rerack.example"
	login := httptest.NewRequest("POST", "http://rerack.example/api/v1/auth/verify", strings.NewReader(fmt.Sprintf(`{"token":%q}`, loginToken)))
	login.Header.Set("X-Forwarded-Proto", "https")
	login.Header.Set("Origin", origin)
	jar := cookies(call(login, 200), int(sessionTTL.Seconds()))
	session, csrf := jar["rerack_session"], jar["rerack_csrf"]
	if !tokenRe.MatchString(session.Value) || !tokenRe.MatchString(csrf.Value) || session.Value == csrf.Value {
		t.Error("expected independent random credentials")
	}
	get := func() *http.Request {
		req := httptest.NewRequest("GET", origin+"/api/v1/me", nil)
		req.AddCookie(session)
		req.AddCookie(csrf)
		return req
	}
	bearer := httptest.NewRequest("GET", origin+"/api/v1/me", nil)
	bearer.Header.Set("Authorization", "Bearer "+session.Value)
	call(bearer, 401)
	if got := call(get(), 200).Cookies(); len(got) != 0 {
		t.Errorf("fresh cookies should not be renewed: %v", got)
	}
	if err := a.gdb.Model(&models.Session{}).Where("1 = 1").Update("expires_at", time.Now().Add(time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	renewed := cookies(call(get(), 200), int(sessionTTL.Seconds()))
	for name, c := range renewed {
		if c.Value != jar[name].Value {
			t.Errorf("renewal changed %s", name)
		}
	}
	var saved models.Session
	if err := a.gdb.Where("account_id = ?", 1).Order("expires_at DESC").First(&saved).Error; err != nil || time.Until(saved.ExpiresAt) < sessionTTL-time.Minute {
		t.Errorf("database expiry was not renewed: %v, %v", saved.ExpiresAt, err)
	}

	write := func(path, source, referer, token string, withCSRF bool) *http.Request {
		req := httptest.NewRequest("POST", origin+"/api/v1/"+path, strings.NewReader(`{"name":"HQ"}`))
		req.AddCookie(session)
		if withCSRF {
			req.AddCookie(csrf)
		}
		if source != "" {
			req.Header.Set("Origin", source)
		}
		req.Header.Set("Referer", referer)
		req.Header.Set("X-CSRF-Token", token)
		// If both credentials are present, the cookie still requires CSRF.
		req.Header.Set("Authorization", "Bearer "+a.token)
		return req
	}
	for _, tt := range []struct {
		name, source, referer, token string
		cookie                       bool
	}{
		{"missing header", origin, "", "", true},
		{"missing cookie", origin, "", csrf.Value, false},
		{"wrong token", origin, "", strings.Repeat("x", len(csrf.Value)), true},
		{"null origin", "null", origin + "/building/", csrf.Value, true},
		{"cross origin", origin + ".other", origin + "/building/", csrf.Value, true},
		{"different scheme", "http://rerack.example", "", csrf.Value, true},
		{"different port", origin + ":8443", "", csrf.Value, true},
		{"missing origin and referer", "", "", csrf.Value, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			call(write("buildings", tt.source, tt.referer, tt.token, tt.cookie), 403)
		})
	}
	proxied := write("buildings", "", origin+"/building/?id=1", csrf.Value, true)
	proxied.TLS = nil
	proxied.Header.Set("X-Forwarded-Proto", "https")
	call(proxied, 201)
	// A proxy that rewrites Host and drops X-Forwarded-Proto: PUBLIC_URL still matches the Origin.
	rewritten := write("buildings", origin, "", csrf.Value, true)
	rewritten.Host, rewritten.TLS = "rerack:2463", nil
	rewritten.Body = io.NopCloser(strings.NewReader(`{"name":"Annex"}`))
	call(rewritten, 403)
	PublicURL = origin
	t.Cleanup(func() { PublicURL = "" })
	rewritten = write("buildings", origin, "", csrf.Value, true)
	rewritten.Host, rewritten.TLS = "rerack:2463", nil
	rewritten.Body = io.NopCloser(strings.NewReader(`{"name":"Annex"}`))
	call(rewritten, 201)
	rewritten = write("buildings", "https://evil.example", "", csrf.Value, true)
	rewritten.Host = "rerack:2463"
	call(rewritten, 403)
	PublicURL = ""
	call(write("auth/logout", origin, "", "", true), 403)
	anonymousLogout := httptest.NewRequest("POST", origin+"/api/v1/auth/logout", nil)
	if got := call(anonymousLogout, 204).Cookies(); len(got) != 0 {
		t.Errorf("anonymous logout should not change browser cookies: %v", got)
	}
	call(get(), 200)
	for _, c := range cookies(call(write("auth/logout", origin+":443", "", csrf.Value, true), 204), -1) {
		if c.Value != "" {
			t.Errorf("logout did not clear %s", c.Name)
		}
	}
	call(get(), 401)
}

func TestSetSessionCookies(t *testing.T) {
	for _, tt := range []struct {
		name      string
		https     bool
		raw, csrf string
		maxAge    int
	}{
		{"issue over https", true, "s1", "c1", 3600},
		{"issue over http", false, "s2", "c2", 60},
		{"clear", true, "", "", -1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://rerack.example/", nil)
			if tt.https {
				r.Header.Set("X-Forwarded-Proto", "https")
			}
			rec := httptest.NewRecorder()
			setSessionCookies(rec, r, tt.raw, tt.csrf, tt.maxAge)
			got := rec.Result().Cookies()
			if len(got) != 2 || got[0].Name != sessionCookie || got[1].Name != csrfCookie {
				t.Fatalf("want session then CSRF cookie, got %v", got)
			}
			for i, want := range []struct {
				value    string
				httpOnly bool
			}{{tt.raw, true}, {tt.csrf, false}} {
				c := got[i]
				if c.Value != want.value || c.HttpOnly != want.httpOnly || c.Secure != tt.https ||
					c.Path != "/" || c.SameSite != http.SameSiteLaxMode || c.MaxAge != tt.maxAge || c.Domain != "" {
					t.Errorf("cookie %s = %+v", c.Name, c)
				}
			}
		})
	}
}

func TestSessionCookiesOverHTTP(t *testing.T) {
	a := newAPI(t)
	resetLinkLimit()
	a.as("", "POST", "/api/v1/auth/request-link", `{"email":"admin@example.com"}`)
	loginToken := a.lastToken("admin@example.com")
	req := httptest.NewRequest("POST", "http://localhost:2463/api/v1/auth/verify", strings.NewReader(fmt.Sprintf(`{"token":%q}`, loginToken)))
	req.Header.Set("Origin", "http://localhost:2463")
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	cookies := rec.Result().Cookies()
	if rec.Code != 200 || len(cookies) != 2 {
		t.Fatalf("HTTP verify = %d, want 200 with both cookies", rec.Code)
	}
	for _, c := range cookies {
		if c.Secure {
			t.Errorf("%s is Secure over HTTP", c.Name)
		}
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
	a.create("projects", `{"project_code":"P","project_name":"P","color":"red"}`)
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
		{viewer, "GET", "/api/v1/project-memberships", "", 200}, // a team is no secret
		{viewer, "GET", "/api/v1/people", "", 200},
		{tech, "GET", "/api/v1/accounts", "", 403},
		{tech, "GET", "/api/v1/accounts/1", "", 403},
		{tech, "POST", "/api/v1/accounts", `{"email":"me@example.com","global_role":"admin"}`, 403},
		{tech, "POST", "/api/v1/accounts/confirm", `{"id":1,"code":"000000"}`, 403},
		{tech, "PUT", "/api/v1/accounts/2", `{"email":"tech@example.com","global_role":"admin"}`, 403},
		{tech, "POST", "/api/v1/project-memberships", `{"account_id":3,"project_id":1,"role":"project-manager"}`, 403},
		{tech, "PUT", one, `{"name":"Head office"}`, 200},
		{tech, "POST", "/api/v1/buildings", `{"name":"Annex"}`, 403}, // admin only (SPEC §5)
		{tech, "DELETE", one, "", 403},                               // a spatial container: admin only (SPEC §5)
	} {
		if r := a.as(tt.token, tt.method, tt.path, tt.body); r.code != tt.code {
			t.Errorf("%s %s %s = %d %s, want %d", tt.token[:6], tt.method, tt.path, r.code, r.body, tt.code)
		}
	}
	if r := a.must(200, "GET", one, ""); r.json["name"] != "Head office" {
		t.Errorf("viewer writes leaked through: %s", r.body)
	}
	if r := a.must(200, "GET", "/api/v1/accounts/3", ""); r.json["global_role"] != models.RoleTech {
		t.Errorf("tech promoted itself: %s", r.body)
	}
}

func TestAccounts(t *testing.T) {
	a := newAPI(t)
	// Asking creates nothing yet: a pending account, a code mailed to its address.
	p := a.must(202, "POST", "/api/v1/accounts", `{"email":"New@Example.com","global_role":"tech"}`)
	if p.json["email"] != "new@example.com" || p.json["global_role"] != "tech" || p.json["code_hash"] != nil {
		t.Errorf("request = %s", p.body)
	}
	code := a.lastCode("new@example.com")
	var pending models.PendingAccount
	a.gdb.First(&pending)
	if pending.CodeHash != hashToken(code) {
		t.Errorf("stored %q, want the hash of the code only", pending.CodeHash)
	}
	if ttl := time.Until(pending.ExpiresAt); ttl < 14*time.Minute || ttl > pendingTTL {
		t.Errorf("pending ttl = %v", ttl)
	}
	if a.exists("new@example.com") {
		t.Fatal("account stored before its code was confirmed")
	}
	if strings.Contains(a.must(200, "GET", "/api/v1/accounts", "").body, "new@example.com") {
		t.Error("pending account listed")
	}

	// The right code creates it and mails its first login link.
	confirm := fmt.Sprintf(`{"id":%v,"code":%q}`, p.json["id"], code)
	r := a.must(201, "POST", "/api/v1/accounts/confirm", confirm)
	if r.body != `{"id":2,"email":"new@example.com","global_role":"tech","display_name":"","mute_mail":false,"mute_in_app":false,"last_login_at":null,"deactivated":false}`+"\n" {
		t.Errorf("confirm = %s", r.body)
	}
	tok := a.lastToken("new@example.com")
	if r := a.as("", "POST", "/api/v1/auth/verify", fmt.Sprintf(`{"token":%q}`, tok)); r.code != 200 {
		t.Errorf("first link = %d %s", r.code, r.body)
	}
	// A code is single-use.
	a.must(404, "POST", "/api/v1/accounts/confirm", confirm)
	list := a.must(200, "GET", "/api/v1/accounts", "").body
	// The admin's session was made without a login; the new account just logged in.
	if !strings.HasPrefix(list, `[{"id":1,"email":"admin@example.com","global_role":"admin","display_name":"","mute_mail":false,"mute_in_app":false,"last_login_at":null,"deactivated":false},{"id":2,"email":"new@example.com","global_role":"tech","display_name":"","mute_mail":false,"mute_in_app":false,"last_login_at":"`) {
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

	// A mail failure keeps neither a pending account nor an account.
	a.mail.err = errors.New("smtp down")
	a.must(500, "POST", "/api/v1/accounts", `{"email":"lost@example.com","global_role":"tech"}`)
	a.mail.err = nil
	if n := a.gdb.Find(&[]models.PendingAccount{}).RowsAffected; n != 0 || a.exists("lost@example.com") {
		t.Error("pending account kept after failed mail")
	}
	// Nor does one of the login link, at confirmation: the code stays usable.
	p = a.must(202, "POST", "/api/v1/accounts", `{"email":"lost@example.com","global_role":"tech"}`)
	confirm = fmt.Sprintf(`{"id":%v,"code":%q}`, p.json["id"], a.lastCode("lost@example.com"))
	a.mail.err = errors.New("smtp down")
	a.must(500, "POST", "/api/v1/accounts/confirm", confirm)
	a.mail.err = nil
	if a.exists("lost@example.com") {
		t.Error("account kept after failed mail")
	}
	a.must(201, "POST", "/api/v1/accounts/confirm", confirm)
	// A login mail failing is only logged: the reply never says whether an account exists.
	a.mail.err = errors.New("smtp down")
	resetLinkLimit()
	a.must(200, "POST", "/api/v1/auth/request-link", `{"email":"new@example.com"}`)
	links.Wait()
	a.mail.err = nil
}

// TestAccountWrongCode: a wrong code creates nothing and counts an attempt;
// the right one still works before the last; the last wrong one drops the
// pending account, so even the right code is then refused.
func TestAccountWrongCode(t *testing.T) {
	a := newAPI(t)
	p := a.must(202, "POST", "/api/v1/accounts", `{"email":"new@example.com","global_role":"tech"}`)
	code := a.lastCode("new@example.com")
	wrong := fmt.Sprintf("%06d", (mustAtoi(t, code)+1)%1_000_000)
	body := func(c string) string { return fmt.Sprintf(`{"id":%v,"code":%q}`, p.json["id"], c) }

	for i := 1; i < pendingAttempts; i++ {
		r := a.must(422, "POST", "/api/v1/accounts/confirm", body(wrong))
		if want := fmt.Sprintf("%s left", models.Plural(int64(pendingAttempts-i), "attempt")); !strings.Contains(r.body, want) {
			t.Errorf("wrong code #%d = %s, want %q", i, r.body, want)
		}
		if a.exists("new@example.com") {
			t.Fatal("a wrong code created the account")
		}
	}
	a.must(422, "POST", "/api/v1/accounts/confirm", body(""))
	if a.must(404, "POST", "/api/v1/accounts/confirm", body(code)); a.exists("new@example.com") {
		t.Error("account created after the attempts ran out")
	}
	// Starting over works.
	a.newAccount(`{"email":"new@example.com","global_role":"tech"}`, "new@example.com")
	if !a.exists("new@example.com") {
		t.Error("start over did not create the account")
	}

	// Below the limit, the right code still creates it.
	p = a.must(202, "POST", "/api/v1/accounts", `{"email":"two@example.com","global_role":"viewer"}`)
	code = a.lastCode("two@example.com")
	a.must(422, "POST", "/api/v1/accounts/confirm", body("000000x"))
	a.must(201, "POST", "/api/v1/accounts/confirm", body(code))
	if !a.exists("two@example.com") {
		t.Error("right code after a wrong one refused")
	}
}

// TestAccountCodeExpiry: an expired code creates nothing; asking again
// replaces the code, the old one no longer works.
func TestAccountCodeExpiry(t *testing.T) {
	a := newAPI(t)
	p := a.must(202, "POST", "/api/v1/accounts", `{"email":"new@example.com","global_role":"tech"}`)
	old := a.lastCode("new@example.com")
	a.gdb.Model(&models.PendingAccount{}).Where("1 = 1").Update("expires_at", time.Now().Add(-time.Second))
	a.must(404, "POST", "/api/v1/accounts/confirm", fmt.Sprintf(`{"id":%v,"code":%q}`, p.json["id"], old))
	if a.exists("new@example.com") {
		t.Fatal("expired code created the account")
	}

	p = a.must(202, "POST", "/api/v1/accounts", `{"email":"new@example.com","global_role":"tech"}`)
	code := a.lastCode("new@example.com")
	if n := a.gdb.Find(&[]models.PendingAccount{}).RowsAffected; n != 1 {
		t.Errorf("%d pending accounts, want the new one only", n)
	}
	if old != code {
		a.must(422, "POST", "/api/v1/accounts/confirm", fmt.Sprintf(`{"id":%v,"code":%q}`, p.json["id"], old))
	}
	a.must(201, "POST", "/api/v1/accounts/confirm", fmt.Sprintf(`{"id":%v,"code":%q}`, p.json["id"], code))
	if !a.exists("new@example.com") {
		t.Error("fresh code refused")
	}
}

func mustAtoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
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

func TestPendingAccountListAndCancel(t *testing.T) {
	a := newAPI(t)
	tech := a.user("operator@example.com", models.RoleTech, nil)
	viewer := a.user("reader@example.com", models.RoleViewer, nil)
	const list = "/api/v1/accounts/pending"
	p := a.must(202, "POST", "/api/v1/accounts", `{"email":"invite@example.com","global_role":"tech"}`)
	code := a.lastCode("invite@example.com")
	expired := a.must(202, "POST", "/api/v1/accounts", `{"email":"expired@example.com","global_role":"viewer"}`)
	if err := a.gdb.Model(&models.PendingAccount{}).Where("id = ?", expired.json["id"]).Update("expires_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("%s/%v", list, p.json["id"])
	for _, u := range []user{tech, viewer} {
		a.asUser(u, 403, "GET", list, "")
		a.asUser(u, 403, "DELETE", path, "")
	}
	got := a.must(200, "GET", list, "").body
	if !strings.Contains(got, "invite@example.com") || !strings.Contains(got, "expires_at") || strings.Contains(got, "expired@example.com") || strings.Contains(got, "hash") {
		t.Fatalf("unexpected pending list: %s", got)
	}
	a.must(204, "DELETE", path, "")
	a.must(404, "DELETE", path, "")
	a.must(404, "POST", "/api/v1/accounts/confirm", fmt.Sprintf(`{"id":%v,"code":%q}`, p.json["id"], code))
	if got := strings.TrimSpace(a.must(200, "GET", list, "").body); got != "[]" {
		t.Fatalf("pending list after cancel = %s", got)
	}
}

func TestVerifyRequiresBrowserOriginAndSingleJSONValue(t *testing.T) {
	a := newAPI(t)
	const verify = "/api/v1/auth/verify"
	const originError = "forbidden: login CSRF requires a same-origin Origin or Referer"
	const jsonError = "bad request: unexpected data after JSON value"
	for _, tt := range []struct {
		name, origin, body string
		code               int
		message            string
	}{
		{"missing origin", "", `{"token":"unused"}`, 403, originError},
		{"foreign origin", "http://other.example", `{"token":"unused"}`, 403, originError},
		{"two values", "http://example.com", `{"token":"unused"} {}`, 400, jsonError},
		{"trailing garbage", "http://example.com", `{"token":"unused"} broken`, 400, jsonError},
		{"trailing whitespace", "http://example.com", "{\"token\":\"unused\"} \n\t", 401, "unauthorized: invalid or expired token"},
		{"api without origin", "", `{"token":"unused","client":"api"}`, 401, "unauthorized: invalid or expired token"},
		{"unknown client", "", `{"token":"unused","client":"other"}`, 400, "bad request: unknown login client"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", verify, strings.NewReader(tt.body))
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			rec := httptest.NewRecorder()
			a.h.ServeHTTP(rec, req)
			if want := fmt.Sprintf("{\"error\":%q}\n", tt.message); rec.Code != tt.code || rec.Body.String() != want || len(rec.Result().Cookies()) != 0 {
				t.Fatalf("verify = %d %s, want %d %s", rec.Code, rec.Body, tt.code, want)
			}
		})
	}
}

func TestLoginLinkRateLimitByRemoteIP(t *testing.T) {
	a := newAPI(t)
	resetLinkLimit()
	t.Cleanup(resetLinkLimit)
	call := func(remote, forwarded, email string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/v1/auth/request-link", strings.NewReader(fmt.Sprintf(`{"email":%q}`, email)))
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", forwarded)
		rec := httptest.NewRecorder()
		a.h.ServeHTTP(rec, req)
		links.Wait()
		return rec
	}
	for i := 0; i < linkIPMax; i++ {
		r := call(fmt.Sprintf("[2001:db8::1]:%d", 100+i), "203.0.113.1", fmt.Sprintf("unknown-%d@example.com", i))
		if r.Code != 200 {
			t.Fatalf("request %d = %d %s", i, r.Code, r.Body)
		}
	}
	r := call("[2001:db8::1]:999", "203.0.113.99", "admin@example.com")
	if r.Code != 429 || !strings.Contains(r.Body.String(), "too many login link requests from this IP address") || r.Header().Get("Retry-After") == "" || len(a.mail.to) != 0 {
		t.Fatalf("rate-limited request = %d %s, mail = %v", r.Code, r.Body, a.mail.to)
	}
	r = call("[2001:db8::2]:999", "203.0.113.99", "admin@example.com")
	if r.Code != 200 || len(a.mail.to) != 1 || a.mail.to[0] != "admin@example.com" {
		t.Fatalf("other IP = %d %s, mail = %v", r.Code, r.Body, a.mail.to)
	}
}

func TestLoginLinkLimiterCapacityAndExpiry(t *testing.T) {
	resetLinkLimit()
	t.Cleanup(resetLinkLimit)
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	const capacity = 4096
	for i := 0; i < capacity-2; i++ {
		linkLimit.last[fmt.Sprintf("email:filled-%d", i)] = linkAttempt{at: now}
	}
	linkLimit.last["email:extra"] = linkAttempt{at: now}
	if wait, reason := linkWait("first", "new", now); wait != time.Minute || reason != "too many login link requests" || len(linkLimit.last) != capacity-1 {
		t.Fatalf("one slot left, two needed = %v %q, size %d", wait, reason, len(linkLimit.last))
	}
	delete(linkLimit.last, "email:extra")
	if wait, reason := linkWait("first", "new", now); wait != 0 || reason != "" || len(linkLimit.last) != capacity {
		t.Fatalf("at capacity = %v %q, size %d", wait, reason, len(linkLimit.last))
	}
	if wait, reason := linkWait("second", "new", now.Add(time.Minute-time.Nanosecond)); wait != time.Minute || reason != "too many login link requests" || len(linkLimit.last) != capacity {
		t.Fatalf("full = %v %q, size %d", wait, reason, len(linkLimit.last))
	}
	if wait, reason := linkWait("second", "new", now.Add(time.Minute)); wait != 0 || reason != "" || len(linkLimit.last) != 2 {
		t.Fatalf("expiry boundary = %v %q, size %d", wait, reason, len(linkLimit.last))
	}
}

func TestAccountEmailChangeWithHistory(t *testing.T) {
	a := newAPI(t)
	u := a.user("author@example.com", models.RoleTech, nil)
	path := fmt.Sprintf("/api/v1/accounts/%d", u.acc.ID)
	a.must(200, "PUT", path, `{"email":"new@example.com","global_role":"tech"}`)
	rep := models.Report{Type: models.ReportProject, CreatedBy: "new@example.com", PDF: []byte("pdf")}
	if err := a.gdb.Create(&rep).Error; err != nil {
		t.Fatal(err)
	}
	if r := a.must(200, "PUT", path, `{"email":"New@Example.com","global_role":"tech"}`); r.json["email"] != "new@example.com" {
		t.Fatalf("same normalized email = %s", r.body)
	}
	if r := a.must(409, "PUT", path, `{"email":"other@example.com","global_role":"tech"}`); r.json["error"] != "conflict: new@example.com has history (1 report): its email cannot be changed" {
		t.Fatalf("email change = %s", r.body)
	}
	if r := a.must(200, "GET", path, ""); r.json["email"] != rep.CreatedBy {
		t.Fatalf("stored email = %s", r.body)
	}
	a.must(409, "DELETE", path, "")
}
