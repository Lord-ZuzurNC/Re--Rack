package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// lastEvent is the newest audit event for action on (k, id), failing when none.
func (a *api) lastEvent(action string, k models.Kind, id int) models.AuditEvent {
	a.t.Helper()
	var e models.AuditEvent
	if err := a.gdb.Where("action = ? AND target_kind = ? AND target_id = ?", action, k, id).Order("id DESC").First(&e).Error; err != nil {
		a.t.Fatalf("no %s event on %s %d: %v", action, k, id, err)
	}
	return e
}

func (a *api) events() int64 {
	var n int64
	a.gdb.Model(&models.AuditEvent{}).Count(&n)
	return n
}

func TestAuditRecordsBusinessChanges(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	admin := a.user("boss@example.com", models.RoleAdmin, nil)
	var adminID models.Account
	a.gdb.Where("email = ?", "admin@example.com").First(&adminID)

	// Move: a server from rack four to an empty internal rack two, with its U.
	srv := a.create("servers", fmt.Sprintf(`{"name":"web","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","rail":"front","u_position":20}`, s.four))
	a.must(200, "PUT", fmt.Sprintf("/api/v1/servers/%d", srv), fmt.Sprintf(`{"name":"web","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","rail":"front","u_position":3,"project_id":null,"tags":["internal"]}`, s.two))
	e := a.lastEvent("move", models.KindServer, srv)
	if e.ActorID != adminID.ID || e.At.Location().String() != "UTC" || e.At.IsZero() {
		t.Errorf("move actor/time = %d %v", e.ActorID, e.At)
	}
	if c := e.Changes["parent_id"]; c.Before != float64(s.four) || c.After != float64(s.two) {
		t.Errorf("move parent_id = %+v", c)
	}
	if c := e.Changes["u_position"]; c.Before != float64(20) || c.After != float64(3) {
		t.Errorf("move u_position = %+v", c)
	}
	if _, ok := e.Changes["name"]; ok {
		t.Errorf("name is not whitelisted: %v", e.Changes)
	}

	// A rename is no business change: nothing logged.
	before := a.events()
	a.must(200, "PUT", fmt.Sprintf("/api/v1/servers/%d", srv), fmt.Sprintf(`{"name":"web-2","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","rail":"front","u_position":3,"project_id":null,"tags":["internal"]}`, s.two))
	if a.events() != before {
		t.Error("a rename wrote an audit event")
	}

	// Delete keeps the identifiers and the last placement.
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/servers/%d", srv), "")
	if e := a.lastEvent("delete", models.KindServer, srv); e.Changes["parent_id"].Before != float64(s.two) || e.Changes["parent_id"].After != nil {
		t.Errorf("delete changes = %v", e.Changes)
	}

	// Roles: a project role granted, changed; a global role changed. No email.
	tech := a.user("tech@example.com", models.RoleTech, nil)
	m := a.create("project-memberships", fmt.Sprintf(`{"account_id":%d,"project_id":%d,"role":"engineer"}`, tech.acc.ID, s.projA))
	if e := a.lastEvent("create", models.KindProjectMembership, m); e.ProjectID == nil || *e.ProjectID != uint(s.projA) || e.Changes["role"].After != "engineer" {
		t.Errorf("grant = %+v", e)
	}
	a.must(200, "PUT", fmt.Sprintf("/api/v1/project-memberships/%d", m), fmt.Sprintf(`{"account_id":%d,"project_id":%d,"role":"project-manager"}`, tech.acc.ID, s.projA))
	if c := a.lastEvent("update", models.KindProjectMembership, m).Changes["role"]; c.Before != "engineer" || c.After != "project-manager" {
		t.Errorf("role change = %+v", c)
	}
	a.asUser(admin, 200, "PUT", fmt.Sprintf("/api/v1/accounts/%d", tech.acc.ID), `{"email":"tech@example.com","global_role":"admin"}`)
	e = a.lastEvent("update", models.KindAccount, int(tech.acc.ID))
	if e.ActorID != admin.acc.ID || e.Changes["global_role"].After != "admin" {
		t.Errorf("global role change = %+v", e)
	}
	if _, ok := e.Changes["email"]; ok {
		t.Error("email logged")
	}

	// Decisions: approve, then a manager's override.
	pm := a.user("pm@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleProjectManager})
	se := a.user("se@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleSystemEngineer})
	req := int(a.asUser(pm, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs1)).json["id"].(float64))
	a.asUser(se, 200, "POST", fmt.Sprintf("/api/v1/requests/%d/approve", req), "")
	e = a.lastEvent(models.StatusApproved, models.KindRequest, req)
	if e.ActorID != se.acc.ID || *e.ProjectID != uint(s.projA) || e.Changes["status"].Before != "pending" || e.Changes["status"].After != "approved" || e.Changes["item_id"].After == nil {
		t.Errorf("approval = %+v", e)
	}
	if _, ok := e.Changes["item"]; ok {
		t.Error("request payload logged")
	}
	a.asUser(pm, 200, "POST", fmt.Sprintf("/api/v1/requests/%d/reject", req), `{"reason":"secret reason"}`)
	if c := a.lastEvent(models.StatusRejected, models.KindRequest, req).Changes["status"]; c.Before != "approved" || c.After != "rejected" {
		t.Errorf("override = %+v", c)
	}
	var leaked int64
	a.gdb.Model(&models.AuditEvent{}).Where("changes LIKE ? OR changes LIKE ?", "%secret%", "%@example.com%").Count(&leaked)
	if leaked != 0 {
		t.Error("audit holds a reason or an email")
	}
	a.asUser(pm, 204, "DELETE", fmt.Sprintf("/api/v1/requests/%d", req), "")
	a.lastEvent("delete", models.KindRequest, req)

	// Emptying a rack is logged with the choice made for its contents.
	a.create("servers", fmt.Sprintf(`{"name":"x","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","rail":"front","u_position":1}`, s.four))
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/racks/%d?cascade=true", s.four), "")
	if e := a.lastEvent("empty", models.KindRack, s.four); e.Changes["cascade"].After != true || *e.ProjectID != uint(s.projA) {
		t.Errorf("empty = %+v", e)
	}
	a.lastEvent("delete", models.KindRack, s.four)

	// Closing a project is logged; closing it again changes nothing.
	path := fmt.Sprintf("/api/v1/projects/%d/closed", s.projB)
	a.must(200, "PATCH", path, `{"closed":true}`)
	if c := a.lastEvent("update", models.KindProject, s.projB).Changes["closed"]; c.Before != false || c.After != true {
		t.Errorf("close = %+v", c)
	}
	before = a.events()
	a.must(200, "PATCH", path, `{"closed":true}`)
	if a.events() != before {
		t.Error("a no-op close wrote an audit event")
	}
}

func TestAuditReadAdminOnlyPaginated(t *testing.T) {
	a := newAPI(t)
	for i := range 3 {
		a.create("buildings", fmt.Sprintf(`{"name":"b%d"}`, i))
	}
	for _, role := range []string{models.RoleTech, models.RoleViewer} {
		u := a.user(role+"@example.com", role, nil)
		a.asUser(u, 403, "GET", "/api/v1/audit", "")
	}
	if r := a.as("", "GET", "/api/v1/audit", ""); r.code != 401 {
		t.Errorf("anonymous = %d", r.code)
	}
	var page []models.AuditEvent
	if err := json.Unmarshal([]byte(a.must(200, "GET", "/api/v1/audit?limit=2", "").body), &page); err != nil || len(page) != 2 || page[0].ID <= page[1].ID {
		t.Fatalf("first page = %v %v", page, err)
	}
	var rest []models.AuditEvent
	json.Unmarshal([]byte(a.must(200, "GET", fmt.Sprintf("/api/v1/audit?limit=2&before=%d", page[1].ID), "").body), &rest)
	if len(rest) != 1 || rest[0].ID >= page[1].ID || rest[0].Action != "create" || rest[0].TargetKind != models.KindBuilding {
		t.Errorf("second page = %+v", rest)
	}
	// Both bounds are inclusive.
	for q, want := range map[string]int{"limit=1": 1, "limit=200": 3} {
		var got []models.AuditEvent
		if err := json.Unmarshal([]byte(a.must(200, "GET", "/api/v1/audit?"+q, "").body), &got); err != nil || len(got) != want {
			t.Errorf("%s = %d events, want %d (%v)", q, len(got), want, err)
		}
	}
	for _, q := range []string{"limit=0", "limit=201", "limit=x", "before=0", "before=-1"} {
		a.must(400, "GET", "/api/v1/audit?"+q, "")
	}
}

// TestAuditRollback: a refused change logs nothing, and a failed audit write
// undoes the change it records.
func TestAuditRollback(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{uint(s.projB): models.RoleEngineer})
	srv := a.create("servers", fmt.Sprintf(`{"name":"web","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","rail":"front","u_position":20}`, s.four))
	before := a.events()
	a.asUser(eng, 403, "DELETE", fmt.Sprintf("/api/v1/servers/%d", srv), "")
	if a.events() != before {
		t.Error("a refused delete wrote an audit event")
	}

	boom := errors.New("audit store down")
	if err := a.gdb.Callback().Create().Before("gorm:create").Register("fail-audit", func(d *gorm.DB) {
		if d.Statement.Table == "audit_events" {
			d.AddError(boom)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if r := a.do("DELETE", fmt.Sprintf("/api/v1/servers/%d", srv), ""); r.code != 500 {
		t.Fatalf("delete with audit down = %d %s", r.code, r.body)
	}
	a.must(200, "GET", fmt.Sprintf("/api/v1/servers/%d", srv), "")
	if r := a.do("PUT", fmt.Sprintf("/api/v1/servers/%d", srv), fmt.Sprintf(`{"name":"web","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","rail":"front","u_position":5}`, s.four)); r.code != 500 {
		t.Fatalf("move with audit down = %d", r.code)
	}
	if u := a.must(200, "GET", fmt.Sprintf("/api/v1/servers/%d", srv), "").json["u_position"]; u != float64(20) {
		t.Errorf("move committed without its audit: u_position %v", u)
	}
	if r := a.do("POST", "/api/v1/buildings", `{"name":"ghost"}`); r.code != 500 || strings.Contains(a.must(200, "GET", "/api/v1/buildings", "").body, "ghost") {
		t.Errorf("create committed without its audit: %d", r.code)
	}
}
