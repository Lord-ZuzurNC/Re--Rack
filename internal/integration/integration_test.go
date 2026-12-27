package integration

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

var (
	tokA = strings.Repeat("a", 43) // project 1, every scope
	tokB = strings.Repeat("b", 64) // project 1, requests:read only
	tokC = strings.Repeat("c", 43) // project 2, every scope
)

func env(v string) func(string) string {
	return func(k string) string {
		if k == "SERVICE_ACCOUNTS" {
			return v
		}
		return ""
	}
}

const validEnv = `[
 {"name":"itsm","token":"` + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" + `","project_id":1,"scopes":["requests:read","tickets:write","alerts:read","power:write"]},
 {"name":"ro","token":"` + "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" + `","project_id":1,"scopes":["requests:read"]},
 {"name":"other","token":"` + "ccccccccccccccccccccccccccccccccccccccccccc" + `","project_id":2,"scopes":["requests:read","tickets:write","alerts:read","power:write"]}]`

func TestFromEnv(t *testing.T) {
	for _, v := range []string{"", "  \n"} {
		if s, err := FromEnv(env(v)); s != nil || err != nil {
			t.Fatalf("FromEnv(%q) = %v, %v; want off", v, s, err)
		}
	}
	s, err := FromEnv(env(validEnv))
	if err != nil || len(s.accounts) != 3 {
		t.Fatalf("valid: %v, %v", s, err)
	}
	if a := s.lookup(tokB); a == nil || a.name != "ro" || a.projectID != 1 {
		t.Fatalf("lookup(tokB) = %+v", a)
	}
	if s.lookup(tokA[:42]) != nil || s.lookup("") != nil {
		t.Fatal("lookup matched a wrong token")
	}
	tok := strings.Repeat("Z", 43)
	one := func(name, token, project, scopes string) string {
		return `[{"name":` + name + `,"token":` + token + `,"project_id":` + project + `,"scopes":` + scopes + `}]`
	}
	q := func(s string) string { return `"` + s + `"` }
	bad := []string{
		`{}`, `[]`, `[`, `[] []`, `[] ]`, `null`,
		`[{"name":"x","token":"` + tok + `","project_id":1,"scopes":["alerts:read"],"extra":1}]`,
		one(q(""), q(tok), "1", `["alerts:read"]`),
		one(q("Bad Name"), q(tok), "1", `["alerts:read"]`),
		one(q("x"), q(tok[:42]), "1", `["alerts:read"]`),
		one(q("x"), q(strings.Repeat("Z", 42)+"="), "1", `["alerts:read"]`),
		one(q("x"), q(tok), "0", `["alerts:read"]`),
		one(q("x"), q(tok), "-1", `["alerts:read"]`),
		one(q("x"), q(tok), "1", `[]`),
		one(q("x"), q(tok), "1", `null`),
		one(q("x"), q(tok), "1", `["alerts:write"]`),
		one(q("x"), q(tok), "9223372036854775808", `["alerts:read"]`),
		one(q("x"), q(tok), "18446744073709551615", `["alerts:read"]`),
		one(q("x"), q(tok), "18446744073709551616", `["alerts:read"]`),
		one(q("x"), q(tok), "1.5", `["alerts:read"]`),
		one(q("x"), q(tok), `"1"`, `["alerts:read"]`),
		one(q("x"), q(tok), "1", `["alerts:read","leak\u001b[31m"]`),
		one(q("leak"+tok), q(tok), "1", `["alerts:read"]`),
		one(q("x"), q(tok), "1", `["alerts:read","alerts:read"]`),
		`[{"name":"x","token":"` + tok + `","project_id":1,"scopes":["alerts:read"]},{"name":"x","token":"` + tokA + `","project_id":1,"scopes":["alerts:read"]}]`,
		`[{"name":"x","token":"` + tok + `","project_id":1,"scopes":["alerts:read"]},{"name":"y","token":"` + tok + `","project_id":1,"scopes":["alerts:read"]}]`,
	}
	for _, v := range bad {
		s, err := FromEnv(env(v))
		if err == nil || s != nil {
			t.Errorf("FromEnv(%s) = %v, nil; want an error", v, s)
			continue
		}
		// Neither a token, an unvalidated name or scope, nor the raw config.
		if e := err.Error(); strings.Contains(e, tok[:20]) || strings.Contains(e, tokA[:20]) || strings.Contains(e, "leak") ||
			strings.Contains(e, "alerts:write") || strings.Contains(e, `"token"`) || strings.Contains(e, "\x1b") {
			t.Errorf("error leaks input: %v", err)
		}
	}
	// A 32-bit uint must refuse ids it would wrap (4294967297 → 1); a 64-bit one keeps the bigint range.
	for _, id := range []uint64{1<<32 + 1, math.MaxInt64} {
		s, err := FromEnv(env(one(q("x"), q(tok), strconv.FormatUint(id, 10), `["alerts:read"]`)))
		if fits := id <= math.MaxUint; fits && (err != nil || uint64(s.accounts[0].projectID) != id) || !fits && (err == nil || s != nil) {
			t.Errorf("project_id %d: %v, %v", id, s, err)
		}
	}
}

type fixture struct {
	t  *testing.T
	db *gorm.DB
	h  http.Handler
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open("file::memory:?_pragma=foreign_keys(1)"), &gorm.Config{Logger: logger.Discard, TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := gdb.AutoMigrate(&models.Project{}, &models.Request{}, &models.FiredAlert{}, &models.RequestTicket{}); err != nil {
		t.Fatal(err)
	}
	s, err := FromEnv(env(validEnv))
	if err != nil {
		t.Fatal(err)
	}
	raw := gdb.Session(&gorm.Session{SkipHooks: true})
	for _, p := range []*models.Project{{ID: 1, ProjectName: "one", Tag: "one"}, {ID: 2, ProjectName: "two", Tag: "two"}} {
		if err := raw.Create(p).Error; err != nil {
			t.Fatal(err)
		}
	}
	decided := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	// requests 1..5 in project 1, 6 in project 2
	for i := 1; i <= 6; i++ {
		r := &models.Request{ID: uint(i), AccountID: 42, ProjectID: 1, Type: models.RequestVM, Status: models.StatusPending,
			Item: json.RawMessage(`{"name":"secret-vm"}`), RejectionReason: "call jane.doe@example.com", DecidedAt: &decided}
		if i == 6 {
			r.ProjectID = 2
		}
		if err := raw.Create(r).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i, p := range []uint{1, 2, 1} {
		if err := raw.Create(&models.FiredAlert{ID: uint(i + 1), Trigger: "reservation-end", ObjectKind: models.KindServer, ObjectID: 9,
			ProjectID: p, Message: "owner jane.doe@example.com", FiredAt: decided}).Error; err != nil {
			t.Fatal(err)
		}
	}
	return &fixture{t, gdb, s.Handler(gdb)}
}

func (f *fixture) do(method, path, token, body string) (int, map[string]any, string) {
	f.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Header().Get("Cache-Control") != "no-store" {
		f.t.Errorf("%s %s: Cache-Control %q", method, path, rec.Header().Get("Cache-Control"))
	}
	return rec.Code, out, rec.Body.String()
}

func ids(out map[string]any) []float64 {
	var got []float64
	items, _ := out["items"].([]any)
	for _, it := range items {
		got = append(got, it.(map[string]any)["id"].(float64))
	}
	return got
}

func TestPathIDMaxInt64(t *testing.T) {
	// MaxInt64 is the inclusive cap on 64-bit builds; 386 rejects it at uint width.
	id, ok := pathID(strconv.FormatUint(math.MaxInt64, 10))
	if want := strconv.IntSize == 64; ok != want || want && uint64(id) != math.MaxInt64 {
		t.Fatalf("pathID(MaxInt64) = %d, %v; want ok=%v", id, ok, want)
	}
}

func TestAuthAndScope(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct{ method, path, token string }{
		{"GET", "/integrations/v1/requests", ""},
		{"GET", "/integrations/v1/requests", tokA[:42] + "x"},
		{"GET", "/integrations/v1/nope", ""},
		{"DELETE", "/integrations/v1/requests", ""},
	} {
		code, _, _ := f.do(tc.method, tc.path, tc.token, "")
		if code != http.StatusUnauthorized {
			t.Errorf("%s %s with %q: %d, want 401", tc.method, tc.path, tc.token, code)
		}
	}
	// a cookie or a non-Bearer scheme carries no credentials
	for _, set := range []func(*http.Request){
		func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "session", Value: tokA}) },
		func(r *http.Request) { r.Header.Set("Authorization", "Basic "+tokA) },
		func(r *http.Request) { r.Header.Set("Authorization", tokA) },
	} {
		req := httptest.NewRequest("GET", "/integrations/v1/requests", nil)
		set(req)
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || !strings.HasPrefix(rec.Header().Get("WWW-Authenticate"), "Bearer") {
			t.Errorf("got %d %q, want 401 with a Bearer challenge", rec.Code, rec.Header().Get("WWW-Authenticate"))
		}
	}
	if code, _, _ := f.do("GET", "/integrations/v1/alerts", tokB, ""); code != http.StatusForbidden {
		t.Errorf("alerts without scope: %d", code)
	}
	if code, _, _ := f.do("PUT", "/integrations/v1/requests/1/ticket", tokB, `{"reference":"INC1","url":"https://itsm.example/INC1"}`); code != http.StatusForbidden {
		t.Errorf("ticket without scope: %d", code)
	}
	if code, _, _ := f.do("GET", "/integrations/v1/requests", tokB, ""); code != http.StatusOK {
		t.Errorf("requests with scope: %d", code)
	}
}

func TestListRequests(t *testing.T) {
	f := newFixture(t)
	code, out, body := f.do("GET", "/integrations/v1/requests", tokA, "")
	if code != http.StatusOK || len(ids(out)) != 5 {
		t.Fatalf("%d %s", code, body)
	}
	for _, leak := range []string{"jane", "secret-vm", "account_id", "rejection_reason", `"item"`, "project_id"} {
		if strings.Contains(body, leak) {
			t.Errorf("response leaks %q: %s", leak, body)
		}
	}
	first := out["items"].([]any)[0].(map[string]any)
	if first["type"] != "vm" || first["status"] != "pending" || first["decided_at"] != "2026-01-02T03:04:05Z" || first["ticket"] != nil {
		t.Errorf("first = %v", first)
	}
	if _, out, _ := f.do("GET", "/integrations/v1/requests?limit=2&after=1", tokA, ""); !equal(ids(out), 2, 3) {
		t.Errorf("page = %v", ids(out))
	}
	if _, out, _ := f.do("GET", "/integrations/v1/requests?after=5", tokA, ""); !equal(ids(out)) {
		t.Errorf("past the end = %v", ids(out))
	}
	if _, out, _ := f.do("GET", "/integrations/v1/requests?limit=200", tokC, ""); !equal(ids(out), 6) {
		t.Errorf("project 2 = %v", ids(out))
	}
	if _, out, _ := f.do("GET", "/integrations/v1/requests?limit=1", tokA, ""); !equal(ids(out), 1) {
		t.Errorf("limit 1 = %v", ids(out))
	}
	if code, out, _ := f.do("GET", "/integrations/v1/requests?after=9223372036854775807", tokA, ""); code != http.StatusOK || !equal(ids(out)) {
		t.Errorf("after max bigint: %d %v", code, ids(out))
	}
	for _, q := range []string{"limit=0", "limit=201", "limit=x", "limit=", "limit=1&limit=2", "after=-1", "after=x", "after=9223372036854775808", "after=18446744073709551616"} {
		if code, _, _ := f.do("GET", "/integrations/v1/requests?"+q, tokA, ""); code != http.StatusBadRequest {
			t.Errorf("?%s: %d, want 400", q, code)
		}
	}
}

func TestListAlerts(t *testing.T) {
	f := newFixture(t)
	code, out, body := f.do("GET", "/integrations/v1/alerts", tokA, "")
	if code != http.StatusOK || !equal(ids(out), 1, 3) || strings.Contains(body, "jane") || strings.Contains(body, "message") {
		t.Fatalf("%d %s", code, body)
	}
	a := out["items"].([]any)[0].(map[string]any)
	if a["trigger"] != "reservation-end" || a["object_kind"] != "server" || a["object_id"] != 9.0 || a["fired_at"] != "2026-01-02T03:04:05Z" {
		t.Errorf("alert = %v", a)
	}
	if _, out, _ := f.do("GET", "/integrations/v1/alerts?after=1&limit=1", tokA, ""); !equal(ids(out), 3) {
		t.Errorf("page = %v", ids(out))
	}
	if code, _, _ := f.do("GET", "/integrations/v1/alerts?limit=500", tokA, ""); code != http.StatusBadRequest {
		t.Errorf("limit 500: %d", code)
	}
}

func TestPutTicket(t *testing.T) {
	f := newFixture(t)
	const path = "/integrations/v1/requests/2/ticket"
	const body = `{"reference":"INC-0042","url":"https://itsm.example/browse/INC-0042"}`
	code, out, raw := f.do("PUT", path, tokA, body)
	if code != http.StatusCreated {
		t.Fatalf("%d %s", code, raw)
	}
	tk := out["ticket"].(map[string]any)
	if out["request_id"] != 2.0 || tk["reference"] != "INC-0042" || tk["service"] != "itsm" || !strings.HasSuffix(tk["linked_at"].(string), "Z") {
		t.Errorf("created = %v", out)
	}
	// PostgreSQL keeps microseconds: the created answer must match what a replay reads back.
	if at, err := time.Parse(time.RFC3339Nano, tk["linked_at"].(string)); err != nil || at.Nanosecond()%1000 != 0 {
		t.Errorf("linked_at %v is finer than a microsecond (%v)", tk["linked_at"], err)
	}
	if code, again, _ := f.do("PUT", path, tokA, body); code != http.StatusOK || again["ticket"].(map[string]any)["linked_at"] != tk["linked_at"] {
		t.Errorf("repeat: %d %v", code, again)
	}
	for _, b := range []string{
		`{"reference":"INC-0043","url":"https://itsm.example/browse/INC-0042"}`,
		`{"reference":"INC-0042","url":"https://itsm.example/browse/other"}`,
	} {
		if code, _, _ := f.do("PUT", path, tokA, b); code != http.StatusConflict {
			t.Errorf("overwrite %s: %d, want 409", b, code)
		}
	}
	_, list, _ := f.do("GET", "/integrations/v1/requests?after=1&limit=1", tokA, "")
	if got := list["items"].([]any)[0].(map[string]any)["ticket"].(map[string]any); got["reference"] != "INC-0042" || got["url"] != "https://itsm.example/browse/INC-0042" {
		t.Errorf("listed ticket = %v", got)
	}
	// 4294967297 wraps to 1 in a 32-bit uint; the others exceed bigint or uint64.
	for _, p := range []string{"/integrations/v1/requests/6/ticket", "/integrations/v1/requests/99/ticket", "/integrations/v1/requests/0/ticket", "/integrations/v1/requests/x/ticket",
		"/integrations/v1/requests/4294967297/ticket", "/integrations/v1/requests/9223372036854775807/ticket",
		"/integrations/v1/requests/9223372036854775808/ticket", "/integrations/v1/requests/18446744073709551617/ticket"} {
		if code, _, _ := f.do("PUT", p, tokA, body); code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", p, code)
		}
	}
	if code, _, _ := f.do("PUT", "/integrations/v1/requests/1/ticket", tokC, body); code != http.StatusNotFound {
		t.Errorf("other project's account: %d, want 404", code)
	}
	var n int64
	f.db.Model(&models.RequestTicket{}).Count(&n)
	if n != 1 {
		t.Fatalf("%d tickets stored, want 1", n)
	}
	// the ticket goes with its request
	if err := f.db.Session(&gorm.Session{SkipHooks: true}).Delete(&models.Request{}, 2).Error; err != nil {
		t.Fatal(err)
	}
	f.db.Model(&models.RequestTicket{}).Count(&n)
	if n != 0 {
		t.Errorf("ticket survived its request")
	}
}

func TestPutTicketClosedProject(t *testing.T) {
	f := newFixture(t)
	f.db.Model(&models.Project{}).Where("id = 1").UpdateColumn("closed", true)
	if code, _, _ := f.do("PUT", "/integrations/v1/requests/1/ticket", tokA, `{"reference":"INC1","url":"https://itsm.example/INC1"}`); code != http.StatusConflict {
		t.Errorf("closed project: %d, want 409", code)
	}
}

func TestPutTicketValidation(t *testing.T) {
	f := newFixture(t)
	for _, b := range []string{
		``, `[]`, `{}`, `{"reference":"INC1"}`,
		`{"reference":"INC1","url":"https://x.example/a","extra":1}`,
		`{"reference":"INC1","url":"https://x.example/a"} {}`,
		`{"reference":"INC1","url":"https://x.example/a","pad":"` + strings.Repeat("p", 5000) + `"}`,
		`{"reference":"","url":"https://x.example/a"}`,
		`{"reference":" INC1","url":"https://x.example/a"}`,
		`{"reference":"-INC1","url":"https://x.example/a"}`,
		`{"reference":"INC 1","url":"https://x.example/a"}`,
		`{"reference":"` + strings.Repeat("R", 65) + `","url":"https://x.example/a"}`,
		`{"reference":"INC1","url":"http://x.example/a"}`,
		`{"reference":"INC1","url":"javascript:alert(1)"}`,
		`{"reference":"INC1","url":"https:x.example"}`,
		`{"reference":"INC1","url":"https:///a"}`,
		`{"reference":"INC1","url":"https://user:pw@x.example/a"}`,
		`{"reference":"INC1","url":"https://user@x.example/a"}`,
		`{"reference":"INC1","url":"https://x.example/a?token=1"}`,
		`{"reference":"INC1","url":"https://x.example/a?"}`,
		`{"reference":"INC1","url":"https://x.example/a#frag"}`,
		`{"reference":"INC1","url":"https://x.example/a#"}`,
		`{"reference":"INC1","url":"https://x.example/a b"}`,
		`{"reference":"INC1","url":"https://x.example/a\u0000"}`,
		`{"reference":"INC1","url":"/relative"}`,
		`{"reference":"INC1","url":"https://x.example:/a"}`,
		`{"reference":"INC1","url":"https://x.example:"}`,
		`{"reference":"INC1","url":"https://x.example:0/a"}`,
		`{"reference":"INC1","url":"https://x.example:00/a"}`,
		`{"reference":"INC1","url":"https://x.example:0443/a"}`,
		`{"reference":"INC1","url":"https://x.example:65536/a"}`,
		`{"reference":"INC1","url":"https://x.example:99999999999999999999/a"}`,
		`{"reference":"INC1","url":"https://x.example:-1/a"}`,
		`{"reference":"INC1","url":"https://x.example:+443/a"}`,
		`{"reference":"INC1","url":"https://x.example:443:443/a"}`,
		`{"reference":"INC1","url":"https://x.example:https/a"}`,
		`{"reference":"INC1","url":"https://[::1]:/a"}`,
		`{"reference":"INC1","url":"https://[::1]:070000/a"}`,
		`{"reference":"INC1","url":"https://::1:443/a"}`,
		`{"reference":"INC1","url":"https://x.example/` + strings.Repeat("a", 2040) + `"}`,
	} {
		if code, _, raw := f.do("PUT", "/integrations/v1/requests/1/ticket", tokA, b); code != http.StatusBadRequest {
			t.Errorf("%.80s: %d %s, want 400", b, code, raw)
		}
	}
	ok := `{"reference":"` + strings.Repeat("R", 64) + `","url":"https://x.example:8443/a/INC_1.2:3#"}`
	if code, _, _ := f.do("PUT", "/integrations/v1/requests/1/ticket", tokA, ok); code != http.StatusBadRequest {
		t.Errorf("trailing # accepted")
	}
	ok = `{"reference":"` + strings.Repeat("R", 64) + `","url":"https://x.example:8443/a/INC_1.2:3"}`
	if code, _, raw := f.do("PUT", "/integrations/v1/requests/1/ticket", tokA, ok); code != http.StatusCreated {
		t.Errorf("boundary input: %d %s", code, raw)
	}
	for i, u := range []string{"https://x.example:1/a", "https://x.example:65535/a", "https://[::1]:8443/a", "https://[::1]/a"} { // requests 2..5, project 1
		path := "/integrations/v1/requests/" + strconv.Itoa(i+2) + "/ticket"
		if code, _, raw := f.do("PUT", path, tokA, `{"reference":"INC1","url":"`+u+`"}`); code != http.StatusCreated {
			t.Errorf("%s: %d %s, want 201", u, code, raw)
		}
	}
}

// Cross-project lookups answer exactly like missing ones, and nothing from
// project 1 shows to project 2's account.
func TestCrossProject(t *testing.T) {
	f := newFixture(t)
	if code, _, raw := f.do("PUT", "/integrations/v1/requests/1/ticket", tokA, `{"reference":"SECRET-1","url":"https://itsm.example/SECRET-1"}`); code != http.StatusCreated {
		t.Fatalf("%d %s", code, raw)
	}
	_, _, missing := f.do("PUT", "/integrations/v1/requests/99/ticket", tokC, `{"reference":"INC1","url":"https://itsm.example/INC1"}`)
	for _, p := range []string{"/integrations/v1/requests/1/ticket", "/integrations/v1/requests/2/ticket"} {
		code, _, raw := f.do("PUT", p, tokC, `{"reference":"INC1","url":"https://itsm.example/INC1"}`)
		if code != http.StatusNotFound || raw != missing {
			t.Errorf("project 2 writing %s: %d %s, want the missing-request 404 %s", p, code, raw, missing)
		}
	}
	if code, _, raw := f.do("PUT", "/integrations/v1/requests/6/ticket", tokA, `{"reference":"INC1","url":"https://itsm.example/INC1"}`); code != http.StatusNotFound || raw != missing {
		t.Errorf("project 1 writing request 6: %d %s", code, raw)
	}
	for _, path := range []string{"/integrations/v1/requests?limit=200", "/integrations/v1/requests?after=0", "/integrations/v1/alerts?limit=200"} {
		code, out, raw := f.do("GET", path, tokC, "")
		if code != http.StatusOK || strings.Contains(raw, "SECRET") || strings.Contains(raw, "itsm") {
			t.Errorf("%s: %d %s", path, code, raw)
		}
		want := 6.0
		if strings.Contains(path, "alerts") {
			want = 2
		}
		if !equal(ids(out), want) {
			t.Errorf("%s ids = %v, want [%v]", path, ids(out), want)
		}
	}
	var n int64
	f.db.Model(&models.RequestTicket{}).Count(&n)
	if n != 1 {
		t.Errorf("%d tickets, want 1", n)
	}
}

// A failed query answers 500 with a fixed body and logs neither the
// token nor the request body.
func TestDatabaseError(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	const body = `{"reference":"INC-77","url":"https://itsm.example/INC-77"}`
	check := func(name string, f *fixture, method, path string) {
		t.Helper()
		code, _, raw := f.do(method, path, tokA, body)
		if code != http.StatusInternalServerError || raw != `{"error":"internal error"}`+"\n" {
			t.Errorf("%s: %d %s, want 500 internal error", name, code, raw)
		}
	}
	// the ticket lookup fails after the requests query succeeded
	f := newFixture(t)
	if err := f.db.Migrator().DropTable(&models.RequestTicket{}); err != nil {
		t.Fatal(err)
	}
	check("ticket table gone, list", f, "GET", "/integrations/v1/requests")
	// an empty page skips the ticket lookup, so the missing table stays unseen
	if code, out, raw := f.do("GET", "/integrations/v1/requests?after=999999", tokA, ""); code != http.StatusOK || !equal(ids(out)) {
		t.Errorf("ticket table gone, empty page: %d %s, want 200 and no items", code, raw)
	}
	check("ticket table gone, put", f, "PUT", "/integrations/v1/requests/1/ticket")
	f = newFixture(t)
	if err := f.db.Migrator().DropTable(&models.Project{}); err != nil {
		t.Fatal(err)
	}
	check("project table gone, put", f, "PUT", "/integrations/v1/requests/1/ticket")
	f = newFixture(t)
	sqlDB, _ := f.db.DB()
	_ = sqlDB.Close()
	for _, p := range []string{"/integrations/v1/requests", "/integrations/v1/alerts"} {
		check("closed DB", f, "GET", p)
	}
	check("closed DB", f, "PUT", "/integrations/v1/requests/1/ticket")
	if !strings.Contains(logs.String(), "integration request failed") {
		t.Errorf("no error logged: %s", logs.String())
	}
	if l := logs.String(); strings.Contains(l, tokA[:20]) || strings.Contains(l, "INC-77") {
		t.Errorf("log leaks input: %s", l)
	}
}

func equal(got []float64, want ...float64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
