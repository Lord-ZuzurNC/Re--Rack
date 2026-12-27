package handlers

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// TestMilestoneEvents: a milestone-event of a project is written only by an
// admin or a system-engineer/project-manager of that project (SPEC §11, the
// rule of every project-owned write), on create, update (both the project it
// had and the one it gets) and delete; anyone reads them.
func TestMilestoneEvents(t *testing.T) {
	a := newAPI(t)
	pa := uint(a.create("projects", `{"project_code":"A","project_name":"A","color":"red"}`))
	pb := uint(a.create("projects", `{"project_code":"B","project_name":"B","color":"pink"}`))
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{pa: models.RoleEngineer})
	se := a.user("se@example.com", models.RoleTech, map[uint]string{pa: models.RoleSystemEngineer})
	pm := a.user("pm@example.com", models.RoleTech, map[uint]string{pa: models.RoleProjectManager})
	pmb := a.user("pmb@example.com", models.RoleTech, map[uint]string{pb: models.RoleProjectManager})
	viewer := a.user("viewer@example.com", models.RoleViewer, nil)
	ev := func(project uint, name string) string {
		return fmt.Sprintf(`{"project_id":%d,"name":%q,"from":"2026-12-10T00:00:00Z","to":"2026-12-12T00:00:00Z","advance_days":3}`, project, name)
	}
	const path = "/api/v1/milestone-events"

	for _, tt := range []struct {
		name  string
		token string
		body  string
		code  int
	}{
		{"engineer of A", eng.token, ev(pa, "x"), 403},
		{"project-manager of B, on A", pmb.token, ev(pa, "x"), 403},
		{"viewer", viewer.token, ev(pa, "x"), 403},
		{"system-engineer of A", se.token, ev(pa, "se"), 201},
		{"project-manager of A", pm.token, ev(pa, "pm"), 201},
		{"admin, no role", a.token, ev(pb, "admin"), 201},
		{"invalid: to before from", a.token, `{"project_id":1,"name":"x","from":"2026-12-10T00:00:00Z","to":"2026-12-09T00:00:00Z","advance_days":0}`, 422},
		{"invalid: year 0", a.token, `{"project_id":1,"name":"x","from":"0000-12-10T00:00:00Z","to":"2026-12-12T00:00:00Z","advance_days":0}`, 422},
		{"invalid: offset past +14:00", a.token, `{"project_id":1,"name":"x","from":"2026-12-10T00:00:00Z","to":"2026-12-12T00:00:00+14:01","advance_days":0}`, 422},
		{"unknown project", a.token, ev(99, "x"), 422},
	} {
		t.Run("POST "+tt.name, func(t *testing.T) {
			if r := a.as(tt.token, "POST", path, tt.body); r.code != tt.code {
				t.Errorf("= %d %s, want %d", r.code, r.body, tt.code)
			}
		})
	}
	r := a.as(se.token, "GET", path+"/1", "")
	if r.code != 200 || !strings.Contains(r.body, `"project_id":1,"name":"se","from":"2026-12-10T00:00:00Z","to":"2026-12-12T00:00:00Z","advance_days":3`) {
		t.Errorf("GET = %d %s", r.code, r.body)
	}
	if r := a.as(viewer.token, "GET", path, ""); r.code != 200 || strings.Count(r.body, `"id"`) != 3 {
		t.Errorf("viewer list = %d %s", r.code, r.body)
	}

	for _, tt := range []struct {
		name, token, method, path, body string
		code                            int
	}{
		{"engineer edits A's", eng.token, "PUT", path + "/1", ev(pa, "renamed"), 403},
		{"PM of B takes A's event", pmb.token, "PUT", path + "/1", ev(pb, "mine"), 403},
		{"PM of A hands it to B", pm.token, "PUT", path + "/1", ev(pb, "theirs"), 403},
		{"SE of A edits", se.token, "PUT", path + "/1", ev(pa, "renamed"), 200},
		{"engineer deletes", eng.token, "DELETE", path + "/2", "", 403},
		{"PM of B deletes A's", pmb.token, "DELETE", path + "/2", "", 403},
		{"PM of A deletes", pm.token, "DELETE", path + "/2", "", 204},
		{"admin moves B's to A", a.token, "PUT", path + "/3", ev(pa, "moved"), 200},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if r := a.as(tt.token, tt.method, tt.path, tt.body); r.code != tt.code {
				t.Errorf("= %d %s, want %d", r.code, r.body, tt.code)
			}
		})
	}
	if got := a.must(200, "GET", path+"/1", "").json["name"]; got != "renamed" {
		t.Errorf("event 1 name = %v, want renamed", got)
	}
	if r := a.do("DELETE", fmt.Sprint("/api/v1/projects/", pa), ""); r.code != 409 {
		t.Errorf("deleting a project with events = %d %s, want 409", r.code, r.body)
	}
	r = a.as(eng.token, "POST", path, ev(pa, "x"))
	if !strings.Contains(r.body, "only a system-engineer or project-manager of project 1, or an admin, may write its milestone-events") {
		t.Errorf("refusal = %s", r.body)
	}
}

// TestNotifications: each account lists and marks read only its own.
func TestNotifications(t *testing.T) {
	a := newAPI(t)
	u := a.user("u@example.com", models.RoleTech, nil)
	for _, n := range []models.Notification{
		{AccountID: u.acc.ID, Trigger: "power-alert", ObjectKind: models.KindPowerSupply, ObjectID: 1, Message: "first"},
		{AccountID: 1, Trigger: "power-alert", ObjectKind: models.KindPowerSupply, ObjectID: 1, Message: "admin's"},
		{AccountID: u.acc.ID, Trigger: "reservation-expired", ObjectKind: models.KindRack, ObjectID: 2, Message: "second"},
	} {
		if err := a.gdb.Create(&n).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := a.as(u.token, "GET", "/api/v1/notifications", "")
	if r.code != 200 || !strings.Contains(r.body, `"message":"second"`) || strings.Index(r.body, "second") > strings.Index(r.body, "first") || strings.Contains(r.body, "admin's") {
		t.Errorf("list = %d %s, want own only, newest first", r.code, r.body)
	}
	if r := a.as(u.token, "POST", "/api/v1/notifications/2/read", ""); r.code != 404 {
		t.Errorf("marking another's = %d, want 404", r.code)
	}
	if r := a.as(u.token, "POST", "/api/v1/notifications/x/read", ""); r.code != 400 {
		t.Errorf("bad id = %d, want 400", r.code)
	}
	if r := a.as(u.token, "POST", "/api/v1/notifications/1/read", ""); r.code != 200 || r.json["read"] != true {
		t.Errorf("mark read = %d %s", r.code, r.body)
	}
	var n models.Notification
	a.gdb.First(&n, 1)
	if !n.Read {
		t.Error("read not stored")
	}
	if r := a.as(u.token, "GET", "/api/v1/notifications", ""); !strings.Contains(r.body, `"read":true`) || !strings.Contains(r.body, `"read":false`) {
		t.Errorf("list after = %s", r.body)
	}
	count := func(where string, args ...any) (n int64) {
		a.gdb.Model(&models.Notification{}).Where(where, args...).Count(&n)
		return n
	}
	// Mark all / delete all read / delete one: the caller's own rows only.
	if r := a.as(u.token, "POST", "/api/v1/notifications/read", ""); r.code != 204 || count("account_id = ? AND NOT read", u.acc.ID) != 0 || count("id = 2 AND NOT read") != 1 {
		t.Errorf("mark all read = %d, want own all read, admin's untouched", r.code)
	}
	a.gdb.Model(&models.Notification{}).Where("id = 2").Update("read", true)
	a.gdb.Create(&models.Notification{AccountID: u.acc.ID, Trigger: "t", ObjectKind: models.KindRack, ObjectID: 3, Message: "third"})
	if r := a.as(u.token, "DELETE", "/api/v1/notifications/read", ""); r.code != 204 || count("account_id = ?", u.acc.ID) != 1 || count("id = 2") != 1 {
		t.Errorf("delete all read = %d, want own read gone, unread and admin's kept", r.code)
	}
	if r := a.as(u.token, "DELETE", "/api/v1/notifications/2", ""); r.code != 404 || count("id = 2") != 1 {
		t.Errorf("deleting another's = %d, want 404", r.code)
	}
	if r := a.as(u.token, "DELETE", "/api/v1/notifications/4", ""); r.code != 204 || count("account_id = ?", u.acc.ID) != 0 {
		t.Errorf("delete one = %d", r.code)
	}
}

func TestMilestoneNotificationLink(t *testing.T) {
	a := newAPI(t)
	u := a.user("u@example.com", models.RoleTech, nil)
	project := a.create("projects", `{"project_code":"A","project_name":"A","color":"red"}`)
	event := a.create("milestone-events", fmt.Sprintf(`{"project_id":%d,"name":"Switch-over","from":"2026-12-01T00:00:00Z","to":"2026-12-02T00:00:00Z","advance_days":3}`, project))
	for _, n := range []models.Notification{
		{AccountID: u.acc.ID, Trigger: "milestone-advance", ObjectKind: models.KindMilestoneEvent, ObjectID: uint(event), Message: "Switch-over"},
		{AccountID: u.acc.ID, Trigger: "milestone-advance", ObjectKind: models.KindMilestoneEvent, ObjectID: uint(event + 1), Message: "Missing milestone"},
		{AccountID: u.acc.ID, Trigger: "power-alert", ObjectKind: models.KindPowerSupply, ObjectID: uint(event), Message: "Overload"},
	} {
		if err := a.gdb.Create(&n).Error; err != nil {
			t.Fatal(err)
		}
	}
	list := a.asUser(u, 200, "GET", "/api/v1/notifications", "").jsonList()
	if len(list) != 3 || list[0]["milestone_url"] != nil || list[1]["milestone_url"] != nil ||
		list[2]["milestone_url"] != fmt.Sprintf("/calendar/?month=2026-12&project=%d", project) {
		t.Fatalf("unexpected notification destinations: %v", list)
	}
}
