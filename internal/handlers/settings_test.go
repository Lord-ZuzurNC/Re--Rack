package handlers

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// TestMeSettings: every account but a viewer sets its own channel opt-outs
// through PUT /me, and nothing else of itself.
func TestMeSettings(t *testing.T) {
	a := newAPI(t)
	tech := a.user("tech@example.com", models.RoleTech, nil)
	viewer := a.user("viewer@example.com", models.RoleViewer, nil)

	r := a.asUser(tech, 200, "PUT", "/api/v1/me", `{"mute_mail":true,"mute_in_app":true}`)
	if r.json["mute_mail"] != true || r.json["mute_in_app"] != true || r.json["global_role"] != "tech" {
		t.Errorf("PUT /me = %s", r.body)
	}
	var got models.Account
	a.gdb.First(&got, tech.acc.ID)
	if !got.MuteMail || !got.MuteInApp || got.Email != "tech@example.com" || got.GlobalRole != models.RoleTech {
		t.Errorf("stored = %+v", got)
	}
	if r := a.asUser(tech, 200, "GET", "/api/v1/me", ""); r.json["mute_mail"] != true {
		t.Errorf("GET /me = %s", r.body)
	}
	r = a.asUser(tech, 200, "PUT", "/api/v1/me", `{"display_name":"Night shift"}`)
	if r.json["mute_mail"] != true || r.json["mute_in_app"] != true {
		t.Errorf("display name edit changed mute settings: %s", r.body)
	}
	r = a.asUser(tech, 200, "PUT", "/api/v1/me", `{"mute_in_app":false}`)
	a.gdb.First(&got, tech.acc.ID)
	if !got.MuteMail || got.MuteInApp || r.json["mute_in_app"] != false {
		t.Errorf("after unmuting only in-app: %+v, response %s", got, r.body)
	}

	// Role and email are not settings.
	for _, body := range []string{`{"global_role":"admin"}`, `{"email":"x@example.com"}`} {
		if r := a.asUser(tech, 400, "PUT", "/api/v1/me", body); !strings.Contains(r.body, "unknown field") {
			t.Errorf("PUT /me %s = %s", body, r.body)
		}
	}
	a.asUser(viewer, 403, "PUT", "/api/v1/me", `{"mute_mail":false}`)
	if r := a.asUser(viewer, 200, "PUT", "/api/v1/me", `{"display_name":" Example reader "}`); r.json["display_name"] != "Example reader" {
		t.Errorf("viewer name = %s", r.body)
	}
	a.gdb.First(&got, tech.acc.ID)
	if got.GlobalRole != models.RoleTech || !got.MuteMail {
		t.Errorf("refused writes changed it: %+v", got)
	}
	// Sessions carry the account as of login: an admin's change of another
	// account is no PUT /me of the admin.
	a.must(200, "PUT", "/api/v1/me", `{"mute_in_app":true}`)
	a.gdb.First(&got, tech.acc.ID)
	if got.MuteInApp {
		t.Error("the admin's PUT /me wrote another account")
	}
}

// TestDisplayName: an account sets its own display name on PUT /me (trimmed,
// cleared when left out like every other setting); requests name their
// requester and approver by it, by email when unset, "(deleted account)" for
// a decider deleted since, nobody while pending. Its target is named too.
func TestDisplayName(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	A := uint(s.projA)
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer})
	se := a.user("se@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})

	if r := a.asUser(eng, 200, "PUT", "/api/v1/me", `{"display_name":"  Night shift  ","mute_mail":true}`); r.json["display_name"] != "Night shift" || r.json["mute_mail"] != true {
		t.Errorf("PUT /me = %s", r.body)
	}
	a.asUser(eng, 422, "PUT", "/api/v1/me", fmt.Sprintf(`{"display_name":%q}`, strings.Repeat("x", 101)))

	url := func(id any) string { return fmt.Sprintf("/api/v1/requests/%v", id) }
	id := a.asUser(eng, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs1)).json["id"]
	if r := a.asUser(eng, 200, "GET", url(id), "").json; r["requester"] != "Night shift" || r["approver"] != "" || r["target_name"] != "rs" {
		t.Errorf("pending = requester %v, approver %v, target %v", r["requester"], r["approver"], r["target_name"])
	}
	a.asUser(se, 200, "POST", url(id)+"/reject", "")
	for _, r := range a.asUser(eng, 200, "GET", "/api/v1/requests", "").jsonList() {
		if r["requester"] != "Night shift" || r["approver"] != "se@example.com" {
			t.Errorf("rejected, listed = requester %v, approver %v", r["requester"], r["approver"])
		}
	}
	a.asUser(eng, 200, "PUT", "/api/v1/me", `{}`)
	a.gdb.Model(&models.Request{}).Where("id = ?", id).Update("decided_by", nil) // as deleting se does
	if r := a.asUser(eng, 200, "GET", url(id), "").json; r["requester"] != "eng@example.com" || r["approver"] != models.DeletedAccount {
		t.Errorf("unnamed filer, deleted decider = requester %v, approver %v", r["requester"], r["approver"])
	}
}

// TestWithdrawRequest: DELETE /requests/{id} by its filer, an admin, or a
// system-engineer or project-manager of its project (authz.CanWithdraw); an
// approved request's item stays.
func TestWithdrawRequest(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	A, B := uint(s.projA), uint(s.projB)
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer})
	eng2 := a.user("eng2@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer})
	se := a.user("se@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	pmB := a.user("pmb@example.com", models.RoleTech, map[uint]string{B: models.RoleProjectManager})
	viewer := a.user("viewer@example.com", models.RoleViewer, nil)
	file := func() any { return a.asUser(eng, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs1)).json["id"] }
	url := func(id any) string { return fmt.Sprintf("/api/v1/requests/%v", id) }

	id := file()
	for u, want := range map[*user]bool{&eng: true, &eng2: false, &se: true, &pmB: false, &viewer: false} {
		if got := a.asUser(*u, 200, "GET", url(id), "").json["can_delete"]; got != want {
			t.Errorf("can_delete for %s = %v, want %v", u.acc.Email, got, want)
		}
	}
	for _, u := range []user{eng2, pmB} {
		if r := a.asUser(u, 403, "DELETE", url(id), ""); !strings.Contains(fmt.Sprint(r.json["error"]), fmt.Sprintf(`ask the filer, an admin, or a system engineer or project manager of project "A" to delete request #%v`, id)) {
			t.Errorf("refusal = %s", r.body)
		}
	}
	a.asUser(viewer, 403, "DELETE", url(id), "")
	a.asUser(eng, 204, "DELETE", url(id), "")
	a.asUser(eng, 404, "GET", url(id), "")
	a.asUser(eng, 404, "DELETE", url(id), "")
	a.asUser(eng, 400, "DELETE", "/api/v1/requests/x", "")

	id = file()
	a.must(204, "DELETE", url(id), "") // the admin
	id = file()
	item := a.asUser(se, 200, "POST", url(id)+"/approve", "").json["item_id"]
	a.asUser(se, 204, "DELETE", url(id), "")
	a.must(200, "GET", fmt.Sprintf("/api/v1/racks/%v", item), "")
	var n int64
	a.gdb.Model(&models.Request{}).Count(&n)
	if n != 0 {
		t.Errorf("%d request rows left", n)
	}
}

// TestDeleteReport: a report is deleted by its creator, an admin, or a
// system-engineer or project-manager of its project, not by whoever may view
// it; each listed report says whether the reader may. Then it is gone, PDF
// included.
func TestDeleteReport(t *testing.T) {
	w := newReports(t)
	body := fmt.Sprintf(`{"type":"project-report","project_id":%d}`, w.s.projA)
	byPM := w.asUser(w.pm, 201, "POST", "/api/v1/reports", body).json["id"]
	byEng := w.asUser(w.eng, 201, "POST", "/api/v1/reports", body).json["id"]
	byEng2 := w.asUser(w.eng, 201, "POST", "/api/v1/reports", body).json["id"]
	global := w.must(201, "POST", "/api/v1/reports", `{"type":"global-report"}`).json["id"]
	url := func(id any) string { return fmt.Sprintf("/api/v1/reports/%v", id) }
	mayDelete := func(u user) map[any]any {
		m := map[any]any{}
		for _, x := range w.asUser(u, 200, "GET", "/api/v1/reports", "").jsonList() {
			m[x["id"]] = x["can_delete"]
		}
		return m
	}
	for _, tt := range []struct {
		u    user
		want map[any]any
	}{
		{w.eng, map[any]any{byPM: false, byEng: true, byEng2: true}},
		{w.se, map[any]any{byPM: true, byEng: true, byEng2: true}},
		{w.pm, map[any]any{byPM: true, byEng: true, byEng2: true}},
		{w.admin, map[any]any{byPM: true, byEng: true, byEng2: true, global: true}},
		{w.pmB, map[any]any{}},
	} {
		if got := mayDelete(tt.u); fmt.Sprint(got) != fmt.Sprint(tt.want) {
			t.Errorf("%s: can_delete %v, want %v", tt.u.acc.Email, got, tt.want)
		}
	}
	for _, u := range []user{w.eng, w.pmB, w.tech, w.viewer} {
		w.asUser(u, 403, "DELETE", url(byPM), "") // an engineer may view it, not delete it
	}
	w.asUser(w.eng, 403, "DELETE", url(global), "")
	w.asUser(w.se, 403, "DELETE", url(global), "") // a global one has no project to lead
	w.asUser(w.eng, 204, "DELETE", url(byEng), "") // its creator
	w.asUser(w.se, 204, "DELETE", url(byEng2), "") // a system-engineer of A
	w.asUser(w.pm, 204, "DELETE", url(byPM), "")
	w.asUser(w.pm, 404, "GET", url(byPM)+"/pdf", "")
	w.asUser(w.pm, 404, "DELETE", url(byPM), "")
	w.asUser(w.pm, 400, "DELETE", url("x"), "")
	w.must(204, "DELETE", url(global), "")
	var n int64
	w.gdb.Model(&models.Report{}).Count(&n)
	if n != 0 {
		t.Errorf("%d report rows left", n)
	}
	// No memberships table: refused (500), not let through, list and delete alike.
	id := w.asUser(w.eng, 201, "POST", "/api/v1/reports", body).json["id"]
	w.gdb.Migrator().DropTable(&models.ProjectMembership{})
	w.must(500, "GET", "/api/v1/reports", "")
	w.must(500, "DELETE", url(id), "")
}

// count is the number of rows of m matching where.
func (a *api) count(m any, where string, args ...any) int64 {
	a.t.Helper()
	var n int64
	if err := a.gdb.Model(m).Where(where, args...).Count(&n).Error; err != nil {
		a.t.Fatal(err)
	}
	return n
}

// alertRows stores a notification (for account), an alert log row and an
// alert history row on (k, id), as the scheduler would.
func (a *api) alertRows(k models.Kind, id, account, project uint) {
	a.t.Helper()
	for _, v := range []any{
		&models.Notification{AccountID: account, Trigger: "t", ObjectKind: k, ObjectID: id, Message: "m"},
		&models.AlertLog{Trigger: "t", ObjectKind: k, ObjectID: id, AccountID: account},
		&models.FiredAlert{Trigger: "t", ObjectKind: k, ObjectID: id, ProjectID: project, Message: "m", FiredAt: time.Now()},
	} {
		if err := a.gdb.Create(v).Error; err != nil {
			a.t.Fatal(err)
		}
	}
}

// alertsOn counts the notification, log and history rows left on (k, id).
func (a *api) alertsOn(k models.Kind, id uint) int64 {
	a.t.Helper()
	var n int64
	for _, m := range []any{&models.Notification{}, &models.AlertLog{}, &models.FiredAlert{}} {
		n += a.count(m, "object_kind = ? AND object_id = ?", k, id)
	}
	return n
}

// TestDeleteLeavesNothing: SPEC §1, no history. Deleting an object, a rack
// with its contents or a milestone-event drops its alerts and the requests
// that made or target it; deleting a project its alert history, refused
// while requests, reports or schedules still name it; deleting an account
// the reports it made and its email and id everywhere else, refused while it
// filed requests.
func TestDeleteLeavesNothing(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	A := uint(s.projA)
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer})
	se := a.user("se@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	admin := uint(1)

	// An object: its alerts and the approved request that created it.
	rid := a.asUser(eng, 201, "POST", "/api/v1/requests", posReq(s.projA, s.four, srv5)).json["id"]
	srv := uint(a.asUser(se, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/approve", rid), "").json["item_id"].(float64))
	a.alertRows(models.KindServer, srv, admin, A)
	a.alertRows(models.KindServer, srv+100, admin, A) // another object's: kept
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/servers/%d", srv), "")
	if n := a.alertsOn(models.KindServer, srv); n != 0 {
		t.Errorf("%d alert rows left on the deleted server", n)
	}
	if n := a.alertsOn(models.KindServer, srv+100); n != 3 {
		t.Errorf("%d alert rows on another server, want 3 kept", n)
	}
	a.must(404, "GET", fmt.Sprintf("/api/v1/requests/%v", rid), "")

	// A rack deleted with its contents: the contents' alerts, the rack's, and
	// the requests into it, pending or not.
	pending := a.asUser(eng, 201, "POST", "/api/v1/requests", posReq(s.projA, s.four, srv5)).json["id"]
	kept := a.asUser(eng, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs1)).json["id"]
	in := a.create("servers", fmt.Sprintf(`{"name":"in","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":20,"rail":"front"}`, s.four))
	a.alertRows(models.KindServer, uint(in), admin, A)
	a.alertRows(models.KindRack, uint(s.four), admin, A)
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/racks/%d?cascade=true", s.four), "")
	if n := a.alertsOn(models.KindServer, uint(in)) + a.alertsOn(models.KindRack, uint(s.four)); n != 0 {
		t.Errorf("%d alert rows left on the deleted rack and its contents", n)
	}
	a.must(404, "GET", fmt.Sprintf("/api/v1/requests/%v", pending), "")
	a.must(200, "GET", fmt.Sprintf("/api/v1/requests/%v", kept), "")

	// A rack-space: the requests for it.
	rs := a.create("rack-spaces", fmt.Sprintf(`{"name":"rs3","room_id":%d}`, a.roomOf(s.rs1)))
	forRS := a.asUser(eng, 201, "POST", "/api/v1/requests", spaceReq(s.projA, rs)).json["id"]
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/rack-spaces/%d", rs), "")
	a.must(404, "GET", fmt.Sprintf("/api/v1/requests/%v", forRS), "")

	// A milestone-event: its alerts.
	ev := a.create("milestone-events", fmt.Sprintf(`{"project_id":%d,"name":"go-live","from":"2099-01-01T00:00:00Z","to":"2099-01-02T00:00:00Z","advance_days":1}`, A))
	a.alertRows(models.KindMilestoneEvent, uint(ev), admin, A)
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/milestone-events/%d", ev), "")
	if n := a.alertsOn(models.KindMilestoneEvent, uint(ev)); n != 0 {
		t.Errorf("%d alert rows left on the deleted milestone-event", n)
	}

	// A project: refused while a request, a report or a schedule names it.
	p := a.create("projects", `{"project_code":"P","project_name":"Gone","color":"red"}`)
	a.must(201, "POST", "/api/v1/project-memberships", fmt.Sprintf(`{"account_id":%d,"project_id":%d,"role":"engineer"}`, eng.acc.ID, p))
	req := a.asUser(eng, 201, "POST", "/api/v1/requests", spaceReq(p, s.rs2)).json["id"]
	rep := a.must(201, "POST", "/api/v1/reports", fmt.Sprintf(`{"type":"project-report","project_id":%d}`, p)).json["id"]
	sched := a.must(201, "POST", "/api/v1/scheduled-reports", fmt.Sprintf(`{"project_id":%d,"cadence":"daily","last_alerts":5}`, p)).json["id"]
	a.gdb.Where("account_id = ? AND project_id = ?", eng.acc.ID, p).Delete(&models.ProjectMembership{})
	for _, ref := range []struct{ name, url string }{
		{"request", fmt.Sprintf("/api/v1/requests/%v", req)},
		{"report", fmt.Sprintf("/api/v1/reports/%v", rep)},
		{"scheduled report", fmt.Sprintf("/api/v1/scheduled-reports/%v", sched)},
	} {
		if r := a.must(409, "DELETE", fmt.Sprintf("/api/v1/projects/%d", p), ""); !strings.Contains(r.body, fmt.Sprintf(" is still set on 1 %s", ref.name)) {
			t.Errorf("project delete refusal = %s, want the %s named", r.body, ref.name)
		}
		a.must(204, "DELETE", ref.url, "")
	}
	a.alertRows(models.KindServer, 999, admin, uint(p)) // alerted while it was the project's, moved since
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/projects/%d", p), "")
	if n := a.count(&models.FiredAlert{}, "project_id = ?", p); n != 0 {
		t.Errorf("%d alert history rows left naming the deleted project", n)
	}

	// An account with history is kept: deleting it is refused, naming the
	// history, and deactivating it closes it instead. One without history goes,
	// its sessions with it.
	a.must(201, "POST", "/api/v1/reports", fmt.Sprintf(`{"type":"project-report","project_id":%d}`, A))
	a.asUser(se, 201, "POST", "/api/v1/reports", fmt.Sprintf(`{"type":"project-report","project_id":%d}`, A))
	a.asUser(se, 201, "POST", "/api/v1/scheduled-reports", fmt.Sprintf(`{"project_id":%d,"cadence":"weekly","last_alerts":5}`, A))
	decided := a.asUser(eng, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs2)).json["id"]
	a.asUser(se, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/reject", decided), "")
	a.asUser(se, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs2))
	seURL := fmt.Sprintf("/api/v1/accounts/%d", se.acc.ID)
	if r := a.must(409, "DELETE", seURL, ""); !strings.Contains(r.body, "has history (1 filed request, 1 decided request, 1 report, 1 scheduled report): deactivate it instead") {
		t.Errorf("account delete refusal = %s", r.body)
	}
	a.must(200, "PUT", seURL, `{"email":"se@example.com","global_role":"tech","deactivated":true}`)
	if r := a.as(se.token, "GET", "/api/v1/me", ""); r.code != 401 {
		t.Errorf("deactivated account's session = %d %s, want 401", r.code, r.body)
	}
	if n := a.count(&models.Report{}, "created_by = ?", "se@example.com"); n != 1 {
		t.Errorf("%d report(s) of the deactivated account, want its 1 kept", n)
	}
	a.must(200, "PUT", seURL, `{"email":"se@example.com","global_role":"tech","deactivated":false}`)
	if r := a.as(se.token, "GET", "/api/v1/me", ""); r.code != 200 {
		t.Errorf("reactivated account's session = %d %s, want 200", r.code, r.body)
	}
	fresh := a.user("fresh@example.com", models.RoleTech, nil)
	a.alertRows(models.KindRack, 555, fresh.acc.ID, A)
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/accounts/%d", fresh.acc.ID), "")
	for what, n := range map[string]int64{
		"its notifications": a.count(&models.Notification{}, "account_id = ?", fresh.acc.ID),
		"its alert log":     a.count(&models.AlertLog{}, "account_id = ?", fresh.acc.ID),
		"its sessions":      a.count(&models.Session{}, "account_id = ?", fresh.acc.ID),
	} {
		if n != 0 {
			t.Errorf("%s: %d row(s) left", what, n)
		}
	}
}

// roomOf is the room of rack-space rs.
func (a *api) roomOf(rs int) int {
	a.t.Helper()
	var r models.RackSpace
	if err := a.gdb.First(&r, rs).Error; err != nil {
		a.t.Fatal(err)
	}
	return int(r.RoomID)
}
