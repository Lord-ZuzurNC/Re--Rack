package handlers

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func TestClosedProject(t *testing.T) {
	a := newAPI(t)
	const list = "/api/v1/projects"
	const project = list + "/1"
	const state = project + "/closed"
	const milestone = "/api/v1/milestone-events"
	const ev = `{"project_id":1,"name":"Delivery","from":"2026-12-10T00:00:00Z","to":"2026-12-12T00:00:00Z","advance_days":3}`
	const body = `{"project_code":"A","project_name":"Delivery","color":"red"}`
	a.must(201, "POST", list, body)
	a.must(201, "POST", milestone, ev)
	pm := a.user("manager@example.com", models.RoleTech, map[uint]string{1: models.RoleProjectManager})
	eng := a.user("engineer@example.com", models.RoleTech, map[uint]string{1: models.RoleEngineer})
	a.asUser(eng, 403, "PATCH", state, `{"closed":true}`)
	a.asUser(pm, 400, "PATCH", state, `{}`)
	if got := a.asUser(pm, 200, "PATCH", state, `{"closed":true}`).json["closed"]; got != true {
		t.Errorf("closed = %v", got)
	}
	for _, tc := range []struct{ method, path, body string }{
		{"PUT", project, body},
		{"DELETE", project, ""},
		{"POST", milestone, ev},
		{"PUT", milestone + "/1", ev},
		{"DELETE", milestone + "/1", ""},
		{"POST", "/api/v1/project-memberships", fmt.Sprintf(`{"project_id":1,"account_id":%d,"role":"engineer"}`, a.user("new-member@example.com", models.RoleTech, nil).acc.ID)},
		{"POST", "/api/v1/requests", `{"project_id":1}`},
	} {
		r := a.asUser(pm, 409, tc.method, tc.path, tc.body)
		if !strings.Contains(r.body, "is closed") {
			t.Errorf("%s %s: %s", tc.method, tc.path, r.body)
		}
	}
	for _, path := range []string{list, "/api/v1/me/projects"} {
		if got := strings.TrimSpace(a.asUser(pm, 200, "GET", path, "").body); got != "[]" {
			t.Errorf("GET %s = %s", path, got)
		}
	}
	if got := a.must(200, "GET", list+"?include_closed=true", "").body; !strings.Contains(got, `"closed":true`) {
		t.Errorf("inclusive list = %s", got)
	}
	a.asUser(pm, 200, "PATCH", state, `{"closed":false}`)
	a.asUser(pm, 200, "PUT", project, body)
	a.asUser(pm, 201, "POST", milestone, ev)
	if got := a.must(200, "GET", list, "").body; !strings.Contains(got, `"closed":false`) {
		t.Errorf("open list = %s", got)
	}
}

func TestTechCreatorCanManageProject(t *testing.T) {
	a := newAPI(t)
	tech := a.user("creator@example.com", models.RoleTech, nil)
	const body = `{"project_code":"A","project_name":"Delivery","color":"red"}`
	a.asUser(tech, 201, "POST", "/api/v1/projects", body)
	a.asUser(tech, 200, "PUT", "/api/v1/projects/1", body)
	a.asUser(tech, 200, "PATCH", "/api/v1/projects/1/closed", `{"closed":true}`)
}

func TestClosedProjectInventory(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	body := func(u, project int) string {
		explicit := ""
		if project != 0 {
			explicit = fmt.Sprintf(`,"project_id":%d`, project)
		}
		return fmt.Sprintf(`{"name":"Server","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","rail":"front","u_position":%d%s}`, s.four, u, explicit)
	}
	const servers = "/api/v1/servers"
	owned := fmt.Sprintf("%s/%d", servers, a.create("servers", body(3, 0)))
	other := fmt.Sprintf("%s/%d", servers, a.create("servers", body(4, s.projB)))
	state := fmt.Sprintf("/api/v1/projects/%d/closed", s.projA)
	a.must(200, "PATCH", state, `{"closed":true}`)
	a.must(200, "GET", owned, "")
	a.must(409, "POST", servers, body(5, 0)) // inherits the rack's closed project
	a.must(409, "PUT", owned, body(3, 0))
	a.must(409, "PUT", owned, body(3, s.projB))
	a.must(409, "PUT", other, body(4, s.projA))
	a.must(409, "DELETE", owned, "")
	a.must(200, "PATCH", state, `{"closed":false}`)
	a.must(201, "POST", servers, body(5, 0))
}
