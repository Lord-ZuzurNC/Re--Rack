package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/report"
)

type reportsWorld struct {
	*api
	s                                     site
	admin, eng, se, pm, pmB, tech, viewer user
}

// newReports: projects A and B; eng, se, pm hold engineer, system-engineer,
// project-manager on A, pmB project-manager on B, tech no role.
func newReports(t *testing.T) *reportsWorld {
	a := newAPI(t)
	w := &reportsWorld{api: a, s: a.site()}
	A, B := uint(w.s.projA), uint(w.s.projB)
	w.admin = user{token: a.token}
	a.gdb.Where("email = ?", "admin@example.com").First(&w.admin.acc)
	w.eng = a.user("eng@x.io", models.RoleTech, map[uint]string{A: models.RoleEngineer})
	w.se = a.user("se@x.io", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	w.pm = a.user("pm@x.io", models.RoleTech, map[uint]string{A: models.RoleProjectManager})
	w.pmB = a.user("pmb@x.io", models.RoleTech, map[uint]string{B: models.RoleProjectManager})
	w.tech = a.user("tech@x.io", models.RoleTech, nil)
	w.viewer = a.user("viewer@x.io", models.RoleViewer, nil)
	return w
}

func (w *reportsWorld) list(u user, path string) []string {
	w.t.Helper()
	var out []string
	for _, x := range w.asUser(u, 200, "GET", path, "").jsonList() {
		out = append(out, fmt.Sprintf("%v p%v %v", x["type"], x["project_id"], x["created_by"]))
	}
	return out
}

func (r response) jsonList() []map[string]any {
	var l []map[string]any
	_ = json.Unmarshal([]byte(r.body), &l)
	return l
}

func eq(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

// TestReportAuthz is DESIGN §12's matrix through the API: a global-report is
// generated and seen by admins only; a project-report by its project's role
// holders and admins; a viewer generates nothing.
func TestReportAuthz(t *testing.T) {
	w := newReports(t)
	global := `{"type":"global-report"}`
	projA := fmt.Sprintf(`{"type":"project-report","project_id":%d}`, w.s.projA)
	projB := fmt.Sprintf(`{"type":"project-report","project_id":%d}`, w.s.projB)

	r := w.asUser(w.admin, 201, "POST", "/api/v1/reports", global)
	if r.json["type"] != "global-report" || r.json["project_id"] != nil || r.json["created_by"] != "admin@example.com" || r.json["pdf"] != nil {
		t.Errorf("created = %s", r.body)
	}
	for _, u := range []user{w.eng, w.se, w.pm, w.pmB, w.tech} {
		if r := w.asUser(u, 403, "POST", "/api/v1/reports", global); !strings.Contains(r.body, "only an admin may generate or view a global-report") {
			t.Errorf("refusal = %s", r.body)
		}
	}
	w.asUser(w.viewer, 403, "POST", "/api/v1/reports", global) // refused before: a viewer writes nothing
	for _, u := range []user{w.eng, w.se, w.pm, w.admin} {
		w.asUser(u, 201, "POST", "/api/v1/reports", projA)
	}
	for _, u := range []user{w.pmB, w.tech, w.viewer} {
		w.asUser(u, 403, "POST", "/api/v1/reports", projA)
	}
	if r := w.asUser(w.pmB, 403, "POST", "/api/v1/reports", projA); !strings.Contains(r.body, fmt.Sprintf("only an admin or a holder of a role on project %d", w.s.projA)) {
		t.Errorf("refusal = %s", r.body)
	}
	w.asUser(w.pmB, 201, "POST", "/api/v1/reports", projB)

	for _, tt := range []struct{ body, want string }{
		{`{"type":"scheduled"}`, "type must be"},
		{`{"type":"global-report","project_id":1}`, "has no project_id"},
		{`{"type":"project-report"}`, "needs a project_id"},
		{`{"type":"project-report","project_id":99}`, "project 99 does not exist"},
	} {
		if r := w.asUser(w.admin, 422, "POST", "/api/v1/reports", tt.body); !strings.Contains(r.body, tt.want) {
			t.Errorf("%s: %s", tt.body, r.body)
		}
	}
	w.asUser(w.admin, 400, "POST", "/api/v1/reports", `{"type":"global-report","pdf":"x"}`)

	// The list: newest first, each with who made it, only what one may view.
	A, B := fmt.Sprint(w.s.projA), fmt.Sprint(w.s.projB)
	all := []string{"project-report p" + B + " pmb@x.io", "project-report p" + A + " admin@example.com", "project-report p" + A + " pm@x.io",
		"project-report p" + A + " se@x.io", "project-report p" + A + " eng@x.io", "global-report p<nil> admin@example.com"}
	eq(t, "admin", w.list(w.admin, "/api/v1/reports"), all)
	eq(t, "eng: A's only", w.list(w.eng, "/api/v1/reports"), all[1:5])
	eq(t, "pmB: B's only", w.list(w.pmB, "/api/v1/reports"), all[:1])
	eq(t, "tech: nothing", w.list(w.tech, "/api/v1/reports"), nil)
	eq(t, "viewer: nothing", w.list(w.viewer, "/api/v1/reports"), nil)

	// Download, under the same rule.
	pdf := func(u user, id, code int) {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/reports/%d/pdf", id), nil)
		req.Header.Set("Authorization", "Bearer "+u.token)
		w.h.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("pdf %d as %s = %d %s", id, u.acc.Email, rec.Code, rec.Body)
		}
		if code == 200 && (rec.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(rec.Body.String(), "%PDF-") ||
			rec.Header().Get("Content-Disposition") != fmt.Sprintf(`inline; filename="rerack-report-%d.pdf"`, id)) {
			t.Errorf("pdf %d: %v %.20q", id, rec.Header(), rec.Body)
		}
	}
	pdf(w.admin, 1, 200)
	pdf(w.eng, 2, 200)
	pdf(w.viewer, 2, 403)
	pdf(w.eng, 1, 403)
	pdf(w.pmB, 2, 403)
	pdf(w.pmB, 6, 200)
	pdf(w.admin, 99, 404)
	if r := w.as(w.admin.token, "GET", "/api/v1/reports/x/pdf", ""); r.code != 400 {
		t.Errorf("bad id = %d", r.code)
	}

	// What the UI may offer each account.
	for _, tt := range []struct {
		u                user
		report, schedule string
	}{
		{w.admin, "[0 1 2]", "[0 1 2]"},
		{w.eng, "[1]", "[]"},
		{w.se, "[1]", "[1]"},
		{w.pmB, "[2]", "[2]"},
		{w.tech, "[]", "[]"},
		{w.viewer, "[]", "[]"},
	} {
		r := w.asUser(tt.u, 200, "GET", "/api/v1/reports/allowed", "")
		if fmt.Sprint(r.json["report"]) != tt.report || fmt.Sprint(r.json["schedule"]) != tt.schedule {
			t.Errorf("%s allowed = %s", tt.u.acc.Email, r.body)
		}
	}
}

// TestScheduledReports: who may schedule which scope, recipients computed as
// the scope's viewers who have logged in at least once, visibility, deletion,
// and a run landing in the reports list for the right accounts.
func TestScheduledReports(t *testing.T) {
	w := newReports(t)
	// Logged in at least once: admin, eng, pm, the viewer. se and pmB never did.
	w.gdb.Exec("UPDATE accounts SET last_login_at = ? WHERE email IN ?", time.Now(), []string{"admin@example.com", "eng@x.io", "pm@x.io", "viewer@x.io"})
	body := func(project string, extra string) string {
		return fmt.Sprintf(`{"project_id":%s,"cadence":"daily",%s}`, project, extra)
	}
	A, B := fmt.Sprint(w.s.projA), fmt.Sprint(w.s.projB)
	last := `"last_alerts":5`

	r := w.asUser(w.se, 201, "POST", "/api/v1/scheduled-reports", body(A, last))
	if fmt.Sprint(r.json["recipients"]) != "[admin@example.com eng@x.io pm@x.io]" || r.json["created_by"] != "se@x.io" || r.json["last_alerts"] != 5.0 {
		t.Errorf("created = %s", r.body)
	}
	w.asUser(w.pmB, 201, "POST", "/api/v1/scheduled-reports", fmt.Sprintf(`{"project_id":%s,"cadence":"weekly","alerts_from":"2026-01-01T00:00:00Z","alerts_to":"2026-02-01T00:00:00Z"}`, B))
	if r := w.asUser(w.admin, 201, "POST", "/api/v1/scheduled-reports", `{"cadence":"monthly","last_alerts":1,"created_by":"forged@x.io","id":7}`); r.json["created_by"] != "admin@example.com" || r.json["id"] != 3.0 ||
		fmt.Sprint(r.json["recipients"]) != "[admin@example.com]" {
		t.Errorf("global = %s", r.body)
	}
	for _, tt := range []struct {
		u    user
		body string
		code int
	}{
		{w.eng, body(A, last), 403},     // an engineer reads, does not schedule
		{w.se, body("null", last), 403}, // only an admin schedules the global scope
		{w.se, body(B, last), 403},      // not its project
		{w.tech, body(A, last), 403},
		{w.viewer, body(A, last), 403},
		{w.admin, body("99", last), 422},
		{w.admin, body(A, `"last_alerts":0`), 422},
		{w.admin, `{"cadence":"hourly","last_alerts":1}`, 422},
		{w.admin, `{"cadence":"daily","last_alerts":1,"recipients":["x@x.io"]}`, 201}, // recipients are never taken from the body
	} {
		if r := w.as(tt.u.token, "POST", "/api/v1/scheduled-reports", tt.body); r.code != tt.code || tt.code == 201 && fmt.Sprint(r.json["recipients"]) != "[admin@example.com]" {
			t.Errorf("%s %s = %d %s, want %d", tt.u.acc.Email, tt.body, r.code, r.body, tt.code)
		}
	}
	w.asUser(w.admin, 400, "POST", "/api/v1/scheduled-reports", `{"cadence":"daily","last_alerts":1,"bogus":1}`)

	sched := func(u user) []string {
		var out []string
		for _, x := range w.asUser(u, 200, "GET", "/api/v1/scheduled-reports", "").jsonList() {
			out = append(out, fmt.Sprintf("%v p%v %v %v", x["cadence"], x["project_id"], x["created_by"], x["recipients"]))
		}
		return out
	}
	all := []string{"daily p" + A + " se@x.io [admin@example.com eng@x.io pm@x.io]", "weekly p" + B + " pmb@x.io [admin@example.com]",
		"monthly p<nil> admin@example.com [admin@example.com]", "daily p<nil> admin@example.com [admin@example.com]"}
	eq(t, "admin", sched(w.admin), all)
	eq(t, "eng", sched(w.eng), all[:1])
	eq(t, "pmB", sched(w.pmB), all[1:2])
	eq(t, "viewer", sched(w.viewer), nil)

	// The daily run: A's schedule reaches admin, eng, pm (logged in), not se
	// (never logged in) nor the viewer; its report is listed as created by se.
	w.mail.to = nil
	if err := (report.Runner{DB: w.gdb, Mailer: w.mail, Now: time.Now}).Run(context.Background(), "daily"); err != nil {
		t.Fatal(err)
	}
	eq(t, "mailed", w.mail.to, []string{"admin@example.com", "eng@x.io", "pm@x.io", "admin@example.com"})
	eq(t, "eng's reports", w.list(w.eng, "/api/v1/reports"), []string{"scheduled p" + A + " se@x.io"})
	eq(t, "pmB's reports", w.list(w.pmB, "/api/v1/reports"), nil)
	eq(t, "admin's reports", w.list(w.admin, "/api/v1/reports"), []string{"scheduled p<nil> admin@example.com", "scheduled p" + A + " se@x.io"})
	// Once se logs in, it is a recipient too.
	w.gdb.Exec("UPDATE accounts SET last_login_at = ? WHERE email = ?", time.Now(), "se@x.io")
	eq(t, "after se's login", sched(w.eng), []string{"daily p" + A + " se@x.io [admin@example.com eng@x.io se@x.io pm@x.io]"})

	for _, tt := range []struct {
		u    user
		id   int
		code int
	}{{w.eng, 1, 403}, {w.pmB, 1, 403}, {w.se, 3, 403}, {w.pm, 1, 204}, {w.admin, 1, 404}, {w.admin, 3, 204}} {
		w.asUser(tt.u, tt.code, "DELETE", fmt.Sprintf("/api/v1/scheduled-reports/%d", tt.id), "")
	}
	w.asUser(w.admin, 400, "DELETE", "/api/v1/scheduled-reports/x", "")
	eq(t, "left", sched(w.admin), []string{all[1], all[3]})
}
