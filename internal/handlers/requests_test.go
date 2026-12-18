package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/authz"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// user is an account with a live session and its project roles.
type user struct {
	token string
	acc   models.Account
	ms    []models.ProjectMembership
}

// user creates an account with global role and project roles (project id ->
// role) and logs it in.
func (a *api) user(email, global string, roles map[uint]string) user {
	a.t.Helper()
	u := user{token: a.session(email, global)}
	a.gdb.Where("email = ?", email).First(&u.acc)
	for p, role := range roles {
		m := models.ProjectMembership{AccountID: u.acc.ID, ProjectID: p, Role: role}
		if err := a.gdb.Create(&m).Error; err != nil {
			a.t.Fatal(err)
		}
		u.ms = append(u.ms, m)
	}
	return u
}

// asUser performs the request as u and fails unless it returns code.
func (a *api) asUser(u user, code int, method, path, body string) response {
	a.t.Helper()
	r := a.as(u.token, method, path, body)
	if r.code != code {
		a.t.Fatalf("%s as %s: %s %s: got %d %s, want %d", method, u.acc.Email, path, body, r.code, r.body, code)
	}
	return r
}

// site is a room with two empty rack-spaces (rs1, rs2), one holding rack
// four (42U, 4-posts) of project A and one holding rack two (12U, 2-posts),
// internal, plus projects A and B.
type site struct{ rs1, rs2, four, two, projA, projB int }

func (a *api) site() site {
	b := a.create("buildings", `{"name":"b"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"f","building_id":%d}`, b))
	r := a.create("rooms", fmt.Sprintf(`{"name":"r","floor_id":%d}`, f))
	rs := func() int { return a.create("rack-spaces", fmt.Sprintf(`{"name":"rs","room_id":%d}`, r)) }
	s := site{rs1: rs(), rs2: rs()}
	held4, held2 := rs(), rs()
	s.projA = a.create("projects", `{"project_code":"A1","project_name":"A","color":"red"}`)
	s.projB = a.create("projects", `{"project_code":"B1","project_name":"B","color":"red"}`)
	s.four = a.create("racks", fmt.Sprintf(`{"name":"four","parent_type":"rack-space","parent_id":%d,"height":42,"shape":"4-posts","project_id":%d}`, held4, s.projA))
	s.two = a.create("racks", fmt.Sprintf(`{"name":"two","parent_type":"rack-space","parent_id":%d,"height":12,"shape":"2-posts","tags":["internal"]}`, held2))
	return s
}

// openToA tags the internal rack two a::srv, as an approved request of A
// into it would, so A's items may be moved there.
func (a *api) openToA(s site) {
	a.t.Helper()
	a.relate(models.KindRack, s.two, "a::srv")
}

// newRackIn creates a rack in a new rack-space of room, of project p (0:
// none), tagged tags (`"x","y"`); its relation tags are written as approving
// a request would, not through the API, which refuses them.
func (a *api) newRackIn(room int, p uint, tags string) int {
	a.t.Helper()
	rs := a.create("rack-spaces", fmt.Sprintf(`{"name":"rs","room_id":%d}`, room))
	owner := ""
	if p != 0 {
		owner = fmt.Sprintf(`,"project_id":%d`, p)
	}
	var plain, relations []string
	for _, t := range strings.Split(tags, ",") {
		if _, ok := models.Relation(t); ok {
			relations = append(relations, strings.Trim(t, `"`))
		} else if t != "" {
			plain = append(plain, t)
		}
	}
	id := a.create("racks", fmt.Sprintf(`{"name":"r","parent_type":"rack-space","parent_id":%d,"height":42,"shape":"4-posts"%s,"tags":[%s]}`, rs, owner, strings.Join(plain, ",")))
	for _, t := range relations {
		a.relate(models.KindRack, id, t)
	}
	return id
}

const window = `"reservation_from":"2099-01-01T00:00:00Z","reservation_to":"2099-02-01T00:00:00Z"`

func posReq(project, rack int, item string) string {
	return fmt.Sprintf(`{"type":"rack-position","project_id":%d,"rack_id":%d,"item_kind":"server","item":%s,%s}`, project, rack, item, window)
}

func spaceReq(project, rs int) string {
	return fmt.Sprintf(`{"type":"rack-space","project_id":%d,"rack_space_id":%d,"item_kind":"rack","item":{"name":"new","height":24,"shape":"2-posts"},%s}`, project, rs, window)
}

const srv5 = `{"name":"s","size":2,"depth":"half","u_position":5,"rail":"front"}`

func TestFileRequest(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	a.create("servers", fmt.Sprintf(`{"name":"there","parent_type":"rack","parent_id":%d,"size":1,"depth":"full","u_position":20}`, s.four))
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleEngineer})
	viewer := a.user("viewer@example.com", models.RoleViewer, nil)

	r := a.asUser(eng, 201, "POST", "/api/v1/requests", posReq(s.projA, s.four, srv5))
	j := r.json
	if j["status"] != "pending" || j["account_id"] != float64(eng.acc.ID) || j["can_approve"] != false || j["item_id"] != nil || j["decided_by"] != nil {
		t.Errorf("filed = %s", r.body)
	}
	// The server, not the client, sets requester, status and decision.
	forged := fmt.Sprintf(`{"type":"rack-space","project_id":%d,"rack_space_id":%d,"item_kind":"rack","item":{"name":"x","height":6,"shape":"4-posts"},`+
		`"account_id":1,"status":"approved","item_id":9,"decided_by":1,"decided_at":"2020-01-01T00:00:00Z",`+
		`"previous_decision":{"status":"rejected","decided_by":1},"decision_reason":"forged","can_approve":true,"id":77}`, s.projA, s.rs1)
	r = a.asUser(eng, 201, "POST", "/api/v1/requests", forged)
	if j := r.json; j["status"] != "pending" || j["account_id"] != float64(eng.acc.ID) || j["item_id"] != nil || j["decided_by"] != nil || j["decided_at"] != nil || j["previous_decision"] != nil || j["decision_reason"] == "forged" || j["id"] == float64(77) {
		t.Errorf("forged fields kept: %s", r.body)
	}
	a.asUser(viewer, 403, "POST", "/api/v1/requests", posReq(s.projA, s.four, srv5))

	for _, tt := range []struct {
		name, body string
		code       int
		err        string
	}{
		{"bad json", `{`, 400, "bad request"},
		{"unknown field", `{"rack":1}`, 400, "unknown field"},
		{"unknown type", fmt.Sprintf(`{"type":"room","project_id":%d}`, s.projA), 422, "type must be"},
		{"no rack", posReq(s.projA, 999, srv5), 422, "the selected rack could not be found. Choose an existing rack"},
		{"no project", posReq(999, s.four, srv5), 403, "only be filed against a project you hold a role on"},
		{"bad item", posReq(s.projA, s.four, `{"name":"s","size":9,"depth":"half","u_position":5,"rail":"front"}`), 422, "size must be between 1 and 5"},
		{"item sets parent", posReq(s.projA, s.four, `{"name":"s","parent_id":3}`), 422, "item cannot set parent_id"},
		{"overlaps a real occupant", posReq(s.projA, s.four, `{"name":"s","size":1,"depth":"half","u_position":20,"rail":"rear"}`), 409,
			`U20 overlaps server`},
		{"outside the rack", posReq(s.projA, s.four, `{"name":"s","size":2,"depth":"half","u_position":42,"rail":"front"}`), 422, "outside the rack"},
		{"full on 2-posts", posReq(s.projA, s.two, `{"name":"s","size":1,"depth":"full","u_position":1}`), 422, "needs a 4-posts rack"},
		{"rear rail on 2-posts", posReq(s.projA, s.two, `{"name":"s","size":1,"depth":"half","u_position":1,"rail":"rear"}`), 422, "no rear rail"},
		{"rack-space taken", spaceReq(s.projA, int(mustRackSpace(a, s.four))), 409, `rack-space \"rs\" already holds rack \"four\". Choose an empty rack-space`},
		{"no rack-space", spaceReq(s.projA, 999), 422, "the selected rack-space could not be found. Choose an existing rack-space"},
		{"from in the past", strings.Replace(spaceReq(s.projA, s.rs1), "2099-01-01", "2000-01-01", 1), 422, "must not be in the past"},
		{"from without to", strings.Replace(spaceReq(s.projA, s.rs1), `,"reservation_to":"2099-02-01T00:00:00Z"`, "", 1), 422, "reservation_to is required"},
		{"to before from", strings.Replace(spaceReq(s.projA, s.rs1), "2099-02-01", "2098-01-01", 1), 422, "must not precede"},
		{"bad rack-space item", strings.Replace(spaceReq(s.projA, s.rs1), `"height":24`, `"height":50`, 1), 422, "height must be between 6 and 48"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := a.as(eng.token, "POST", "/api/v1/requests", tt.body)
			if r.code != tt.code || !strings.Contains(r.body, tt.err) {
				t.Errorf("got %d %s, want %d %q", r.code, r.body, tt.code, tt.err)
			}
		})
	}
	var n int64
	a.gdb.Model(&models.Request{}).Count(&n)
	if n != 2 {
		t.Errorf("%d requests stored, want only the 2 valid ones", n)
	}
	var srvs int64
	a.gdb.Model(&models.Server{}).Count(&srvs)
	if srvs != 1 {
		t.Errorf("%d servers, want filing to create none", srvs)
	}
}

func mustRackSpace(a *api, rack int) float64 {
	return a.must(200, "GET", fmt.Sprintf("/api/v1/racks/%d", rack), "").json["parent_id"].(float64)
}

// TestPendingRequestsRace: a pending request occupies nothing, so two may
// ask for the same slot. The first approved wins; the other then fails with a
// 409 naming what is now in the way and stays pending.
func TestPendingRequestsRace(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleEngineer})
	se := a.user("se@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleSystemEngineer})
	first := a.asUser(eng, 201, "POST", "/api/v1/requests", posReq(s.projA, s.four, srv5)).json["id"]
	second := a.asUser(eng, 201, "POST", "/api/v1/requests", posReq(s.projA, s.four, strings.Replace(srv5, `"u_position":5`, `"u_position":6`, 1))).json["id"]
	// Filed by a system-engineer of its project, it says at once that they
	// may not approve it; filed by a project-manager, that they may.
	filed := a.asUser(se, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs1)).json
	if filed["can_approve"] != false {
		t.Errorf("filed by a system-engineer of its project: can_approve = %v", filed["can_approve"])
	}
	pm := a.user("pm@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleProjectManager})
	if own := a.asUser(pm, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs2)).json; own["can_approve"] != true {
		t.Errorf("filed by a project-manager of its project: can_approve = %v", own["can_approve"])
	}
	spaceA := filed["id"]
	spaceB := a.asUser(eng, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs1)).json["id"]

	a.asUser(se, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/approve", first), "")
	r := a.asUser(se, 409, "POST", fmt.Sprintf("/api/v1/requests/%v/approve", second), "")
	if want := fmt.Sprintf(`Blocked by approved #%v`, first); !strings.Contains(r.body, want) {
		t.Errorf("second approval = %s, want %q", r.body, want)
	}
	a.asUser(pm, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/approve", spaceA), "")
	r = a.asUser(se, 409, "POST", fmt.Sprintf("/api/v1/requests/%v/approve", spaceB), "")
	if !strings.Contains(r.body, fmt.Sprintf("Blocked by approved #%v", spaceA)) {
		t.Errorf("second rack-space approval = %s", r.body)
	}
	for _, pair := range [][2]any{{second, first}, {spaceB, spaceA}} {
		id, blocker := pair[0], pair[1]
		got := a.asUser(se, 200, "GET", fmt.Sprintf("/api/v1/requests/%v", id), "").json
		if got["status"] != "pending" || got["item_id"] != nil || got["can_approve"] != true || got["blocked_by"] != blocker {
			t.Errorf("request %v after a failed approval = %v", id, got)
		}
		a.asUser(se, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/reject", id), "")
	}
	var n int64
	a.gdb.Model(&models.Server{}).Count(&n)
	if n != 1 {
		t.Errorf("%d servers, want only the first approval's", n)
	}

	// A target deleted after filing takes the request with it (SPEC §1).
	a.openToA(s)
	gone := a.asUser(eng, 201, "POST", "/api/v1/requests", posReq(s.projA, s.two, `{"name":"s","size":1,"depth":"half","u_position":1,"rail":"front"}`)).json["id"]
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/racks/%d", s.two), "")
	a.asUser(se, 404, "POST", fmt.Sprintf("/api/v1/requests/%v/approve", gone), "")
}

// TestDecideGate checks approve and reject against authz.CanApprove, the
// engine's own tested matrix, for every kind of decider.
func TestDecideGate(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	A, B := uint(s.projA), uint(s.projB)
	filer := a.user("filer@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer})
	deciders := []user{
		filer,
		a.user("none@example.com", models.RoleTech, nil),
		a.user("se-a@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer}),
		a.user("pm-a@example.com", models.RoleTech, map[uint]string{A: models.RoleProjectManager}),
		a.user("pm-b@example.com", models.RoleTech, map[uint]string{B: models.RoleProjectManager}),
		a.user("se-b@example.com", models.RoleTech, map[uint]string{B: models.RoleSystemEngineer}),
		a.user("admin2@example.com", models.RoleAdmin, nil),
		a.user("admin-pm-a@example.com", models.RoleAdmin, map[uint]string{A: models.RoleProjectManager}),
		a.user("admin-eng-a@example.com", models.RoleAdmin, map[uint]string{A: models.RoleEngineer, B: models.RoleProjectManager}),
		a.user("viewer@example.com", models.RoleViewer, nil),
	}
	allowed := 0
	for _, d := range deciders {
		want := authz.CanApprove(d.acc, d.ms, A, filer.acc.ID)
		if want {
			allowed++
		}
		for _, verb := range []string{"approve", "reject"} {
			t.Run(d.acc.Email+"/"+verb, func(t *testing.T) {
				id := a.asUser(filer, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs1)).json["id"]
				got := a.asUser(d, 200, "GET", fmt.Sprintf("/api/v1/requests/%v", id), "")
				if got.json["can_approve"] != want {
					t.Errorf("can_approve = %v, want %v", got.json["can_approve"], want)
				}
				code := map[bool]int{true: 200, false: 403}[want]
				r := a.asUser(d, code, "POST", fmt.Sprintf("/api/v1/requests/%v/%s", id, verb), "")
				if st := a.asUser(filer, 200, "GET", fmt.Sprintf("/api/v1/requests/%v", id), "").json["status"]; !want && st != "pending" {
					t.Errorf("refused decision changed status to %v", st)
				}
				if want {
					// Free the rack-space for the next request.
					if verb == "approve" {
						a.must(204, "DELETE", fmt.Sprintf("/api/v1/racks/%v", r.json["item_id"]), "")
					}
				} else if d.acc.GlobalRole != models.RoleViewer && !strings.Contains(fmt.Sprint(r.json["error"]), `Awaiting a system engineer or project manager of project "A"`) {
					t.Errorf("refusal = %s", r.body)
				}
			})
		}
	}
	if allowed != 3 {
		t.Errorf("%d deciders allowed, want se-a, pm-a and admin-pm-a", allowed)
	}
	// A system-engineer of B may decide B's requests, not A's.
	seB := deciders[5]
	engB := a.user("eng-b@example.com", models.RoleTech, map[uint]string{B: models.RoleEngineer})
	id := a.asUser(engB, 201, "POST", "/api/v1/requests", spaceReq(s.projB, s.rs2)).json["id"]
	a.asUser(seB, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/reject", id), "")
}

func TestApproveCreatesPlaceholder(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleEngineer})
	pm := a.user("pm@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleProjectManager})
	approve := func(body string) map[string]any {
		t.Helper()
		id := a.asUser(eng, 201, "POST", "/api/v1/requests", body).json["id"]
		r := a.asUser(pm, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/approve", id), "").json
		if r["status"] != "approved" || r["decided_by"] != float64(pm.acc.ID) || r["decided_at"] == nil || r["can_approve"] != false || r["item_id"] == nil {
			t.Fatalf("approved = %v", r)
		}
		again := a.asUser(pm, 409, "POST", fmt.Sprintf("/api/v1/requests/%v/approve", id), "")
		if !strings.Contains(again.body, "This decision is final. File a new request") {
			t.Errorf("approving twice = %s", again.body)
		}
		a.asUser(pm, 409, "POST", fmt.Sprintf("/api/v1/requests/%v/reject", id), "")
		return r
	}
	check := func(path string, id any, want map[string]any) {
		t.Helper()
		got := a.must(200, "GET", fmt.Sprintf("/api/v1/%s/%v", path, id), "").json
		want["project_id"] = float64(s.projA)
		want["reservation_from"], want["reservation_to"] = "2099-01-01T00:00:00Z", "2099-02-01T00:00:00Z"
		for k, v := range want {
			if fmt.Sprint(got[k]) != fmt.Sprint(v) {
				t.Errorf("%s %v: %s = %v, want %v", path, id, k, got[k], v)
			}
		}
	}

	r := approve(spaceReq(s.projA, s.rs1))
	check("racks", r["item_id"], map[string]any{"name": "new", "parent_type": "rack-space", "parent_id": s.rs1, "height": 24, "shape": "2-posts"})

	r = approve(posReq(s.projA, s.four, srv5))
	check("servers", r["item_id"], map[string]any{"name": "s", "parent_type": "rack", "parent_id": s.four, "size": 2, "depth": "half", "u_position": 5, "rail": "front"})

	eq := strings.Replace(posReq(s.projA, s.four, `{"name":"e","size_u":1,"depth":"full","u_position":10}`), `"server"`, `"equipment"`, 1)
	r = approve(eq)
	check("equipment", r["item_id"], map[string]any{"name": "e", "parent_type": "rack", "parent_id": s.four, "size_u": 1, "depth": "full", "u_position": 10, "rail": nil})

	a.openToA(s)
	psu := strings.Replace(posReq(s.projA, s.two, `{"name":"p","outlet_count":8,"socket_type":"IEC 60320 C13","size_u":1,"mount_mode":"0u"}`), `"server"`, `"power-supply"`, 1)
	r = approve(psu)
	check("power-supplies", r["item_id"], map[string]any{"name": "p", "parent_type": "rack", "parent_id": s.two, "mount_mode": "0u", "u_position": nil})

	// Reject: no item, decision recorded, final as a project-manager's.
	id := a.asUser(eng, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs2)).json["id"]
	r = a.asUser(pm, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/reject", id), "").json
	if r["status"] != "rejected" || r["decided_by"] != float64(pm.acc.ID) || r["decided_by_role"] != "project-manager" || r["decided_at"] == nil || r["item_id"] != nil {
		t.Errorf("rejected = %v", r)
	}
	if body := a.asUser(pm, 409, "POST", fmt.Sprintf("/api/v1/requests/%v/approve", id), "").body; !strings.Contains(body, "This decision is final. File a new request") {
		t.Errorf("approving a rejected request = %s", body)
	}
	var racks int64
	a.gdb.Model(&models.Rack{}).Where("parent_type = ? AND parent_id = ?", models.KindRackSpace, s.rs2).Count(&racks)
	if racks != 0 {
		t.Errorf("rejecting created %d rack(s)", racks)
	}

	// The list carries every request, with can_approve per reader.
	list := a.asUser(pm, 200, "GET", "/api/v1/requests", "")
	pending := a.asUser(eng, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs2)).json["id"]
	for _, tt := range []struct {
		u    user
		want bool
	}{{pm, true}, {eng, false}} {
		var got []map[string]any
		if err := json.Unmarshal([]byte(a.asUser(tt.u, 200, "GET", "/api/v1/requests", "").body), &got); err != nil {
			t.Fatal(err)
		}
		last := got[len(got)-1]
		if len(got) != 6 || last["id"] != pending || last["can_approve"] != tt.want || got[0]["can_approve"] != false {
			t.Errorf("list as %s = %v", tt.u.acc.Email, got)
		}
	}
	if !strings.HasPrefix(list.body, "[") {
		t.Errorf("list = %s", list.body)
	}

	a.asUser(pm, 404, "POST", "/api/v1/requests/999/approve", "")
	a.asUser(pm, 404, "GET", "/api/v1/requests/999", "")
	a.asUser(pm, 400, "POST", "/api/v1/requests/x/reject", "")
	a.asUser(pm, 400, "GET", "/api/v1/requests/x", "")
}

func TestMe(t *testing.T) {
	a := newAPI(t)
	u := a.user("me@example.com", models.RoleViewer, nil)
	r := a.asUser(u, http.StatusOK, "GET", "/api/v1/me", "")
	if r.json["id"] != float64(u.acc.ID) || r.json["email"] != "me@example.com" || r.json["global_role"] != "viewer" {
		t.Errorf("me = %s", r.body)
	}
	if r := a.as("", "GET", "/api/v1/me", ""); r.code != 401 {
		t.Errorf("me without a session = %d", r.code)
	}
}

// TestFileNeedsCanFile: RequireSession already stops a viewer's POST; file
// refuses one on its own too.
func TestFileNeedsCanFile(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	r := httptest.NewRequest("POST", "/api/v1/requests", strings.NewReader(spaceReq(s.projA, s.rs1)))
	r = r.WithContext(context.WithValue(r.Context(), accountKey{}, models.Account{ID: 1, GlobalRole: models.RoleViewer}))
	if _, _, err := (requests{a.gdb, time.Now}).file(r); !errors.Is(err, errForbidden) {
		t.Errorf("viewer filing = %v, want forbidden", err)
	}
}

// TestFileScope: a request goes only against a project the filer holds a role
// on, whatever role, whatever it hosts on internal racks; no exception.
func TestFileScope(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	A := uint(s.projA)
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer})
	se := a.user("se@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	pm := a.user("pm@example.com", models.RoleTech, map[uint]string{A: models.RoleProjectManager})
	nobody := a.user("nobody@example.com", models.RoleTech, nil)
	admin := a.user("admin2@example.com", models.RoleAdmin, nil)
	// An internal rack serving B changes nothing for anyone not on B.
	four := fmt.Sprint("/api/v1/racks/", s.four)
	a.must(200, "PUT", four, fmt.Sprintf(`{"name":"four","parent_type":"rack-space","parent_id":%v,"height":42,"shape":"4-posts","project_id":null,"tags":["internal"]}`, a.must(200, "GET", four, "").json["parent_id"]))
	a.relate(models.KindRack, s.four, "b::srv")
	for _, u := range []user{eng, se, pm, nobody, admin} {
		for _, body := range []string{spaceReq(s.projB, s.rs1), posReq(s.projB, s.four, srv5)} {
			r := a.asUser(u, 403, "POST", "/api/v1/requests", body)
			if !strings.Contains(fmt.Sprint(r.json["error"]), `Choose one of your projects or ask a project manager of project "B" for a role`) {
				t.Errorf("%s filing against B = %s", u.acc.Email, r.body)
			}
		}
	}
	a.asUser(nobody, 403, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs1))
	a.asUser(admin, 403, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs1))
	for _, u := range []user{eng, se, pm} {
		a.asUser(u, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs1))
	}
	// Nothing was stored for a refused filing.
	var n int64
	a.gdb.Model(&models.Request{}).Count(&n)
	if n != 3 {
		t.Errorf("%d requests stored, want 3", n)
	}
}

// TestSelfApproval: a system-engineer may not decide what they filed, a
// project-manager may.
func TestSelfApproval(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	A := uint(s.projA)
	se := a.user("se@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	se2 := a.user("se2@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	pm := a.user("pm@example.com", models.RoleTech, map[uint]string{A: models.RoleProjectManager})
	for _, verb := range []string{"approve", "reject"} {
		id := a.asUser(se, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs1)).json["id"]
		r := a.asUser(se, 403, "POST", fmt.Sprintf("/api/v1/requests/%v/%s", id, verb), "")
		if !strings.Contains(r.body, "You filed this request. Ask another system engineer") {
			t.Errorf("self-%s = %s", verb, r.body)
		}
		if got := a.asUser(se2, 200, "GET", fmt.Sprintf("/api/v1/requests/%v", id), "").json; got["status"] != "pending" || got["can_approve"] != true {
			t.Errorf("after a refused self-%s, as another system-engineer: %v", verb, got)
		}
		a.asUser(se2, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/reject", id), "")
	}
	id := a.asUser(pm, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs1)).json["id"]
	r := a.asUser(pm, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/approve", id), "").json
	if r["status"] != "approved" || r["decided_by"] != float64(pm.acc.ID) || r["decided_by_role"] != "project-manager" || r["item_id"] == nil {
		t.Errorf("project-manager self-approval = %v", r)
	}
}

// TestOverride: a project-manager of the project may redo a system-engineer's
// decision, once: their own is final, like any other project-manager's.
func TestOverride(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	A := uint(s.projA)
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer})
	se := a.user("se@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	se2 := a.user("se2@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	pm := a.user("pm@example.com", models.RoleTech, map[uint]string{A: models.RoleProjectManager})
	pm2 := a.user("pm2@example.com", models.RoleTech, map[uint]string{A: models.RoleProjectManager})
	pmB := a.user("pm-b@example.com", models.RoleTech, map[uint]string{uint(s.projB): models.RoleProjectManager})
	url := func(id any, verb string) string { return fmt.Sprintf("/api/v1/requests/%v/%s", id, verb) }
	decided := func(body, verb string) any {
		t.Helper()
		id := a.asUser(eng, 201, "POST", "/api/v1/requests", body).json["id"]
		r := a.asUser(se, 200, "POST", url(id, verb), "").json
		if r["decided_by_role"] != "system-engineer" {
			t.Fatalf("%s by a system-engineer = %v", verb, r)
		}
		return id
	}
	canApprove := func(u user, id any) any {
		return a.asUser(u, 200, "GET", fmt.Sprintf("/api/v1/requests/%v", id), "").json["can_approve"]
	}
	racksIn := func(rs int) int64 {
		var n int64
		a.gdb.Model(&models.Rack{}).Where("parent_type = ? AND parent_id = ?", models.KindRackSpace, rs).Count(&n)
		return n
	}

	// Rejected by a system-engineer, approved by a project-manager: the
	// placeholder now exists, and the decision is final.
	id := decided(spaceReq(s.projA, s.rs1), "reject")
	for u, want := range map[*user]bool{&pm: true, &pm2: true, &se: false, &se2: false, &eng: false, &pmB: false} {
		if got := canApprove(*u, id); got != want {
			t.Errorf("can_approve for %s on a system-engineer's rejection = %v, want %v", u.acc.Email, got, want)
		}
	}
	a.asUser(se2, 409, "POST", url(id, "approve"), "")
	a.asUser(pmB, 403, "POST", url(id, "approve"), "")
	if r := a.asUser(pm, 409, "POST", url(id, "reject"), ""); !strings.Contains(r.body, fmt.Sprintf("request #%v is already rejected", id)) {
		t.Errorf("re-rejecting = %s", r.body)
	}
	r := a.asUser(pm, 200, "POST", url(id, "approve"), "").json
	if r["status"] != "approved" || r["decided_by"] != float64(pm.acc.ID) || r["decided_by_role"] != "project-manager" || r["item_id"] == nil || r["can_approve"] != false {
		t.Errorf("override into approval = %v", r)
	}
	a.must(200, "GET", fmt.Sprintf("/api/v1/racks/%v", r["item_id"]), "")
	// Another project-manager cannot undo it.
	if r := a.asUser(pm2, 409, "POST", url(id, "reject"), ""); !strings.Contains(r.body, "This decision is final. File a new request") {
		t.Errorf("overriding a project-manager = %s", r.body)
	}
	if canApprove(pm2, id) != false {
		t.Error("a project-manager's decision offered for override")
	}

	// Approved by a system-engineer, rejected by a project-manager: the
	// placeholder is gone.
	id = decided(spaceReq(s.projA, s.rs2), "approve")
	r = a.asUser(pm, 200, "POST", url(id, "reject"), "").json
	if r["status"] != "rejected" || r["item_id"] != nil || r["decided_by_role"] != "project-manager" || racksIn(s.rs2) != 0 {
		t.Errorf("override into rejection = %v, %d rack(s) left", r, racksIn(s.rs2))
	}
	if prior, ok := r["previous_decision"].(map[string]any); !ok || prior["status"] != "approved" || prior["decided_by"] != float64(se.acc.ID) {
		t.Errorf("override into rejection lost first approval: %v", r)
	}

	// Its placeholder deleted since: the request went with it (SPEC §1).
	id = decided(spaceReq(s.projA, s.rs2), "approve")
	item := a.asUser(pm, 200, "GET", fmt.Sprintf("/api/v1/requests/%v", id), "").json["item_id"]
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/racks/%v", item), "")
	a.asUser(pm, 404, "POST", url(id, "reject"), "")

	// Something placed into the placeholder since: the conflict is reported
	// and nothing changes.
	id = decided(spaceReq(s.projA, s.rs2), "approve")
	item = a.asUser(pm, 200, "GET", fmt.Sprintf("/api/v1/requests/%v", id), "").json["item_id"]
	a.create("servers", fmt.Sprintf(`{"name":"in","parent_type":"rack","parent_id":%v,"size":1,"depth":"half","u_position":1,"rail":"front"}`, item))
	if r := a.asUser(pm, 409, "POST", url(id, "reject"), ""); !strings.Contains(r.json["error"].(string), fmt.Sprintf(`request #%v cannot be rejected: conflict: rack "new" still contains server "in"`, id)) {
		t.Errorf("rejecting an occupied placeholder = %s", r.body)
	}
	if got := a.asUser(pm, 200, "GET", fmt.Sprintf("/api/v1/requests/%v", id), "").json; got["status"] != "approved" || got["item_id"] != item || got["can_approve"] != true {
		t.Errorf("after the refused override = %v", got)
	}

	// Rejected, then the slot taken: the override's placement check fails.
	id = decided(posReq(s.projA, s.four, srv5), "reject")
	a.create("servers", fmt.Sprintf(`{"name":"taker","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":6,"rail":"front"}`, s.four))
	if r := a.asUser(pm, 409, "POST", url(id, "approve"), ""); !strings.Contains(r.body, "U5–U6 overlaps server") {
		t.Errorf("approving into a taken slot = %s", r.body)
	}
	if got := a.asUser(pm, 200, "GET", fmt.Sprintf("/api/v1/requests/%v", id), "").json; got["status"] != "rejected" || got["decided_by_role"] != "system-engineer" || got["previous_decision"] != nil {
		t.Errorf("after the refused override = %v", got)
	}
}

// TestMoveGate: a PUT that moves an item (new container, mount or project)
// needs authz.CanMove on the item's project, set or inherited from its rack
// alike; an internal item, or any other edit, only the generic tech/admin
// write.
func TestMoveGate(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	A, B := uint(s.projA), uint(s.projB)
	ownedRack := a.create("racks", fmt.Sprintf(`{"name":"a","parent_type":"rack-space","parent_id":%d,"height":42,"shape":"4-posts","project_id":%d}`, s.rs1, A))
	srv := func(name string, rack int, u float64, extra string) string {
		return fmt.Sprintf(`{"name":%q,"parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":%v,"rail":"front"%s}`, name, rack, u, extra)
	}
	type item struct {
		path       string
		rack       int
		name, more string
	}
	items := []item{
		{"", s.four, "own", fmt.Sprintf(`,"project_id":%d`, A)}, // A set on it
		{"", ownedRack, "inh", ""},                              // A from its rack, on create
		{"", s.four, "free", `,"tags":["internal"]`},            // internal: no project
	}
	for i, it := range items {
		items[i].path = fmt.Sprint("/api/v1/servers/", a.create("servers", srv(it.name, it.rack, float64(10*i+1), it.more)))
	}
	if got := a.must(200, "GET", items[1].path, "").json["project_id"]; got != float64(A) {
		t.Fatalf("inh project = %v, want %d", got, A)
	}
	at := func(i int, u float64) string { return srv(items[i].name, items[i].rack, u, items[i].more) }
	type codes struct{ own, inh, free int }
	for _, tt := range []struct {
		u    user
		move codes
		edit int // a rename, no move, on each item
	}{
		{a.user("admin2@example.com", models.RoleAdmin, nil), codes{200, 200, 200}, 200},
		{a.user("tech@example.com", models.RoleTech, nil), codes{403, 403, 200}, 200},
		{a.user("viewer@example.com", models.RoleViewer, map[uint]string{A: models.RoleSystemEngineer}), codes{403, 403, 403}, 403},
		{a.user("eng-a@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer}), codes{403, 403, 200}, 200},
		{a.user("se-a@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer}), codes{200, 200, 200}, 200},
		{a.user("pm-a@example.com", models.RoleTech, map[uint]string{A: models.RoleProjectManager}), codes{200, 200, 200}, 200},
		{a.user("se-b@example.com", models.RoleTech, map[uint]string{B: models.RoleSystemEngineer}), codes{403, 403, 200}, 200},
		{a.user("pm-b@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer, B: models.RoleProjectManager}), codes{403, 403, 200}, 200},
	} {
		for i, want := range []int{tt.move.own, tt.move.inh, tt.move.free} {
			home := float64(10*i + 1)
			r := a.asUser(tt.u, want, "PUT", items[i].path, at(i, home+2))
			if want == 403 && tt.u.acc.GlobalRole != models.RoleViewer &&
				!strings.Contains(r.json["error"].(string), fmt.Sprintf(`only a system-engineer or project-manager of project "A" may move server %q`, items[i].name)) {
				t.Errorf("%s: refusal %s", tt.u.acc.Email, r.body)
			}
			got := a.must(200, "GET", items[i].path, "").json["u_position"]
			if wantU := map[bool]float64{true: home + 2, false: home}[want == 200]; got != wantU {
				t.Errorf("%s moving %s: u_position %v, want %v", tt.u.acc.Email, items[i].name, got, wantU)
			}
			a.must(200, "PUT", items[i].path, at(i, home))
			// Same place, other fields: no move, the generic write rule only.
			a.asUser(tt.u, tt.edit, "PUT", items[i].path, strings.Replace(at(i, home), `"size":1`, `"size":2`, 1))
			a.must(200, "PUT", items[i].path, at(i, home))
		}
	}

	// Re-parenting is a move too, for an item and for a rack, and so is a new
	// project; neither the mover's role elsewhere nor the new project helps.
	tech, se := a.user("tech2@example.com", models.RoleTech, nil), a.user("se2@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	seB := a.user("se3@example.com", models.RoleTech, map[uint]string{B: models.RoleSystemEngineer})
	home := srv("own", s.four, 1, items[0].more)
	owner := func(p uint) string { return srv("own", s.four, 1, fmt.Sprintf(`,"project_id":%d`, p)) }
	a.asUser(tech, 403, "PUT", items[0].path, owner(B))
	a.asUser(seB, 403, "PUT", items[0].path, owner(B))
	a.asUser(se, 200, "PUT", items[0].path, owner(B)) // a bare reassignment lands nowhere new
	a.asUser(se, 403, "PUT", items[0].path, home)     // now B's: out of se's hands
	a.must(200, "PUT", items[0].path, home)
	// Left out on a PUT in its rack, the project is kept, never the rack's
	// again: B's server in A's rack, saved without one, stays B's, no move.
	a.must(200, "PUT", items[0].path, owner(B))
	a.asUser(tech, 200, "PUT", items[0].path, strings.Replace(srv("own", s.four, 1, ""), `"size":1`, `"size":2`, 1))
	if got := a.must(200, "GET", items[0].path, "").json["project_id"]; got != float64(B) {
		t.Errorf("project left out in A's rack = %v, want %d", got, B)
	}
	a.asUser(se, 403, "PUT", items[0].path, owner(A))  // A's own rack, but B's item
	a.asUser(seB, 200, "PUT", items[0].path, owner(A)) // B's role on B's item

	// Where it lands (SPEC §4-5): a rack of the item's own project, or one
	// tagged internal carrying "a::srv"; any other container, freely.
	room := int(a.must(200, "GET", fmt.Sprint("/api/v1/rack-spaces/", s.rs1), "").json["room_id"].(float64))
	newRack := func(p uint, tags string) int { return a.newRackIn(room, p, tags) }
	stock := a.create("stock-areas", fmt.Sprintf(`{"name":"sa","parent_type":"room","parent_id":%d}`, room))
	toStock := fmt.Sprintf(`{"name":"own","parent_type":"stock-area","parent_id":%d,"size":1,"depth":"half"%s}`, stock, items[0].more)
	refusal := func(rack, owner string) string {
		return fmt.Sprintf(`rack %q %s and cannot hold server "own" from project "A". Choose a rack of project "A" or a rack tagged "internal" and "a::srv"`, rack, owner)
	}
	cSrv := newRack(0, `"internal","a::srv"`)
	for _, tt := range []struct {
		name string
		id   int    // a rack, 0 for the stock-area
		of   string // the destination's project, "" when allowed
	}{
		{"own project's rack", ownedRack, ""},
		{"internal rack with a::srv", cSrv, ""},
		{"internal rack with a::srv and b::srv", newRack(0, `"internal","b::srv","a::srv"`), ""},
		{"a stock-area", 0, ""},
		{"internal rack, no relation", s.two, "has no project"},
		{"other project's rack", newRack(B, ""), `belongs to project "B"`},
		{"internal rack, b::srv only", newRack(0, `"internal","b::srv","a"`), "has no project"},
		{"B's rack, plain tags", newRack(B, `"a","noc"`), `belongs to project "B"`},
	} {
		body := toStock
		if tt.id != 0 {
			body = srv("own", tt.id, 5, items[0].more)
		}
		if tt.of == "" {
			a.asUser(se, 200, "PUT", items[0].path, body)
		} else {
			rackName := a.must(200, "GET", fmt.Sprintf("/api/v1/racks/%d", tt.id), "").json["name"].(string)
			if r := a.asUser(se, 403, "PUT", items[0].path, body); !strings.Contains(r.json["error"].(string), refusal(rackName, tt.of)) {
				t.Errorf("%s: refusal %s", tt.name, r.body)
			}
		}
		a.must(200, "PUT", items[0].path, home)
	}
	bRack := newRack(B, "")
	a.asUser(se, 403, "PUT", items[0].path, srv("own", bRack, 5, fmt.Sprintf(`,"project_id":%d`, B))) // judged as A's, not as B's to be
	a.asUser(se, 422, "PUT", items[0].path, srv("own", bRack, 5, ""))                                 // ... nor inherits B there: cleared
	a.must(200, "PUT", items[0].path, srv("own", bRack, 5, items[0].more))                            // an admin lands anywhere
	a.must(200, "PUT", items[0].path, home)
	a.asUser(tech, 200, "PUT", items[2].path, srv("free", bRack, 7, items[2].more)) // an internal server: no landing rule
	a.must(200, "PUT", items[2].path, at(2, 21))
	// Inside a foreign rack it landed in legitimately, a new U is no landing.
	if err := models.AddRelation(a.gdb, models.KindRack, uint(cSrv), "a::srv"); err != nil {
		t.Fatal(err)
	}
	a.asUser(se, 200, "PUT", items[0].path, srv("own", cSrv, 5, items[0].more))
	a.asUser(se, 200, "PUT", items[0].path, srv("own", cSrv, 9, items[0].more))
	a.must(200, "PUT", items[0].path, home)

	// A rack moves into any free rack-space or stock-area: those belong to no one.
	rackPath := fmt.Sprint("/api/v1/racks/", ownedRack)
	rack := func(pt string, id int, height int) string {
		return fmt.Sprintf(`{"name":"a","parent_type":%q,"parent_id":%d,"height":%d,"shape":"4-posts","project_id":%d}`, pt, id, height, A)
	}
	a.asUser(tech, 200, "PUT", rackPath, rack("rack-space", s.rs1, 40))
	a.asUser(tech, 403, "PUT", rackPath, rack("rack-space", s.rs2, 40))
	a.asUser(se, 200, "PUT", rackPath, rack("rack-space", s.rs2, 40))
	a.asUser(se, 200, "PUT", rackPath, rack("stock-area", stock, 40))
	a.asUser(se, 200, "PUT", rackPath, rack("rack-space", s.rs1, 40))
	// The gate judges where the item is now: what fails validation is a 422 first.
	a.asUser(tech, 422, "PUT", items[1].path, srv("inh", ownedRack, 99, ""))

	// A broken store fails the move (500), never lets it through: the item's
	// project gone from under it, then no memberships table.
	c := uint(a.create("projects", `{"project_code":"C1","project_name":"C","color":"red"}`))
	seC := a.user("se-c@example.com", models.RoleTech, map[uint]string{c: models.RoleSystemEngineer})
	x := fmt.Sprint("/api/v1/servers/", a.create("servers", srv("x", s.four, 30, fmt.Sprintf(`,"project_id":%d`, c))))
	a.gdb.Exec("PRAGMA foreign_keys = OFF")
	a.gdb.Exec("DELETE FROM projects WHERE id = ?", c)
	a.asUser(seC, 500, "PUT", x, srv("x", ownedRack, 30, fmt.Sprintf(`,"project_id":%d`, A))) // into A's rack as A's: a move off C
	a.gdb.Migrator().DropTable(&models.ProjectMembership{})
	a.must(500, "PUT", items[2].path, at(2, 35))
}

// TestRequestLanding: a rack-position request targets its project's own
// rack, or any internal one, relation or not (SPEC §5-6): approving it into
// an internal rack marks the rack "<tag>::srv", into the project's own rack
// nothing. Re-checked on approval; a rack-space request targets no project's
// rack and is not concerned.
func TestRequestLanding(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	A, B := uint(s.projA), uint(s.projB)
	engB := a.user("eng-b@example.com", models.RoleTech, map[uint]string{B: models.RoleEngineer})
	pmB := a.user("pm-b@example.com", models.RoleTech, map[uint]string{B: models.RoleProjectManager})
	engA := a.user("eng-a@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer})
	pmA := a.user("pm-a@example.com", models.RoleTech, map[uint]string{A: models.RoleProjectManager})
	tags := func(rack int) string {
		return fmt.Sprint(a.must(200, "GET", fmt.Sprint("/api/v1/racks/", rack), "").json["tags"])
	}
	at := func(u int) string {
		return fmt.Sprintf(`{"name":"s","size":1,"depth":"half","u_position":%d,"rail":"front"}`, u)
	}
	// B into A's rack: refused, by whoever of B files it, nothing stored.
	for _, u := range []user{engB, pmB} {
		if r := a.asUser(u, 403, "POST", "/api/v1/requests", posReq(s.projB, s.four, srv5)); !strings.Contains(fmt.Sprint(r.json["error"]), `rack "four" is unavailable to project "B". Pick one of that project's racks or an internal rack`) {
			t.Errorf("refusal = %s", r.body)
		}
	}
	if n := a.count(&models.Request{}, "1 = 1"); n != 0 {
		t.Errorf("%d requests stored", n)
	}
	// A into its own rack; A and B into the internal rack, no relation needed
	// to ask; B into a rack-space.
	own := a.asUser(engA, 201, "POST", "/api/v1/requests", posReq(s.projA, s.four, srv5)).json["id"]
	inA := a.asUser(engA, 201, "POST", "/api/v1/requests", posReq(s.projA, s.two, at(1))).json["id"]
	inB := a.asUser(engB, 201, "POST", "/api/v1/requests", posReq(s.projB, s.two, at(3))).json["id"]
	space := a.asUser(engB, 201, "POST", "/api/v1/requests", spaceReq(s.projB, s.rs1)).json["id"]
	approve := func(u user, code int, id any) response {
		t.Helper()
		return a.asUser(u, code, "POST", fmt.Sprintf("/api/v1/requests/%v/approve", id), "")
	}
	approve(pmA, 200, own)
	approve(pmB, 200, space)
	if got := tags(s.four); got != "[]" {
		t.Errorf("A's own rack after an approval into it = %s, want no relation", got)
	}
	placedA := approve(pmA, 200, inA).json["item_id"]
	approve(pmB, 200, inB)
	if got := tags(s.two); got != "[a::srv b::srv internal]" {
		t.Errorf("internal rack after A's and B's approvals = %s", got)
	}

	// Another approval or hardware of the project keeps its relation.
	seA := a.user("se-a@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	inA2 := a.asUser(engA, 201, "POST", "/api/v1/requests", posReq(s.projA, s.two, at(5))).json["id"]
	approve(seA, 200, inA2)
	reject := func(id any) {
		t.Helper()
		a.asUser(pmA, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/reject", id), "")
	}
	reject(inA2)
	if got := tags(s.two); got != "[a::srv b::srv internal]" {
		t.Errorf("after one of A's two approvals is overridden = %s, want a::srv kept", got)
	}
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/requests/%v", inA), "") // withdrawn: undoes nothing, no longer counts
	inA3 := a.asUser(engA, 201, "POST", "/api/v1/requests", posReq(s.projA, s.two, at(7))).json["id"]
	approve(seA, 200, inA3)
	reject(inA3)
	if got := tags(s.two); got != "[a::srv b::srv internal]" {
		t.Errorf("A has no approval but still has hardware: %s", got)
	}
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/servers/%v", placedA), "")
	if got := tags(s.two); got != "[b::srv internal]" {
		t.Errorf("after deleting A's last item = %s, want only B's relation", got)
	}

	// Moving a placed item out preserves the relation while its approval remains.
	moveReq := a.asUser(engA, 201, "POST", "/api/v1/requests", posReq(s.projA, s.two, at(1))).json["id"]
	moved := approve(pmA, 200, moveReq).json["item_id"]
	a.must(200, "PUT", fmt.Sprintf("/api/v1/servers/%v", moved), fmt.Sprintf(
		`{"name":"moved","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","rail":"front","u_position":12,"project_id":%d}`, s.four, A))
	if got := tags(s.two); got != "[a::srv b::srv internal]" {
		t.Errorf("A's approval still targets the old rack: %s", got)
	}
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/requests/%v", moveReq), "")
	if got := tags(s.two); got != "[b::srv internal]" {
		t.Errorf("after withdrawing the last approval = %s, want only B's relation", got)
	}

	// Withdrawing first leaves the item. Moving that last item out drops the tag.
	moveReq = a.asUser(engA, 201, "POST", "/api/v1/requests", posReq(s.projA, s.two, at(1))).json["id"]
	moved = approve(pmA, 200, moveReq).json["item_id"]
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/requests/%v", moveReq), "")
	a.must(200, "PUT", fmt.Sprintf("/api/v1/servers/%v", moved), fmt.Sprintf(
		`{"name":"moved","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","rail":"front","u_position":13,"project_id":%d}`, s.four, A))
	if got := tags(s.two); got != "[b::srv internal]" {
		t.Errorf("after moving the last item = %s, want only B's relation", got)
	}

	// Deleting the placed item also withdraws its approval in the same transaction.
	deletedReq := a.asUser(engA, 201, "POST", "/api/v1/requests", posReq(s.projA, s.two, at(1))).json["id"]
	deleted := approve(pmA, 200, deletedReq).json["item_id"]
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/servers/%v", deleted), "")
	a.must(404, "GET", fmt.Sprintf("/api/v1/requests/%v", deletedReq), "")
	if got := tags(s.two); got != "[b::srv internal]" {
		t.Errorf("after deleting the placed item and its approval = %s", got)
	}

	// Deleting a placed item after a move also checks the original rack.
	movedReq := a.asUser(engA, 201, "POST", "/api/v1/requests", posReq(s.projA, s.two, at(1))).json["id"]
	moved = approve(pmA, 200, movedReq).json["item_id"]
	a.must(200, "PUT", fmt.Sprintf("/api/v1/servers/%v", moved), fmt.Sprintf(
		`{"name":"moved","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","rail":"front","u_position":14,"project_id":%d}`, s.four, A))
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/servers/%v", moved), "")
	if got := tags(s.two); got != "[b::srv internal]" {
		t.Errorf("after deleting an item that moved out = %s, want only B's relation", got)
	}

	// The rack stopped being internal after filing: the approval is refused,
	// the request stays pending.
	room := int(a.must(200, "GET", fmt.Sprint("/api/v1/rack-spaces/", s.rs1), "").json["room_id"].(float64))
	three := a.newRackIn(room, 0, `"internal"`)
	id := a.asUser(engB, 201, "POST", "/api/v1/requests", posReq(s.projB, three, at(1))).json["id"]
	rs := a.must(200, "GET", fmt.Sprint("/api/v1/racks/", three), "").json["parent_id"]
	a.must(200, "PUT", fmt.Sprint("/api/v1/racks/", three), fmt.Sprintf(`{"name":"r","parent_type":"rack-space","parent_id":%v,"height":42,"shape":"4-posts","project_id":%d,"tags":[]}`, rs, A))
	if r := approve(pmB, 403, id); !strings.Contains(fmt.Sprint(r.json["error"]), `cannot be approved: forbidden: rack "r" is unavailable to project "B"`) {
		t.Errorf("approval after the rack turned A's = %s", r.body)
	}
	if got := a.asUser(pmB, 200, "GET", fmt.Sprintf("/api/v1/requests/%v", id), "").json; got["status"] != "pending" || got["item_id"] != nil {
		t.Errorf("after the refused approval = %v", got)
	}
}

// TestCreateDeleteGate: creating or deleting an object follows the move rule
// (authz.CanMove): a system-engineer or project-manager of its project, set or
// inherited from its rack, or an admin; an internal one needs an admin to be
// created (the tag) and anyone who may write to be deleted. A spatial
// container is created by anyone who may write, deleted by an admin only.
// Creating into a rack follows the move's landing rule too.
func TestCreateDeleteGate(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	A, B := uint(s.projA), uint(s.projB)
	room := int(a.must(200, "GET", fmt.Sprint("/api/v1/rack-spaces/", s.rs1), "").json["room_id"].(float64))
	bRack := a.create("racks", fmt.Sprintf(`{"name":"b","parent_type":"rack-space","parent_id":%d,"height":42,"shape":"4-posts","project_id":%d}`, s.rs1, B))
	u := 0
	srv := func(rack int, extra string) string {
		u = u%10 + 1 // every item mounted in passing is deleted again
		return fmt.Sprintf(`{"name":"s","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":%d,"rail":"front"%s}`, rack, u, extra)
	}
	of := func(p uint) string { return fmt.Sprintf(`,"project_id":%d`, p) }
	type kinds struct{ own, inh, other, free, container int }
	bodies := func() []struct{ path, body string } {
		return []struct{ path, body string }{
			{"servers", srv(s.four, of(A))},
			{"servers", srv(s.four, "")}, // A from its rack
			{"servers", srv(bRack, of(B))},
			{"servers", srv(s.four, `,"tags":["internal"]`)},
			{"rack-spaces", fmt.Sprintf(`{"name":"rs","room_id":%d}`, room)},
		}
	}
	for _, tt := range []struct {
		u              user
		create, delete kinds // delete: inh unused, judged as own
	}{
		{a.user("admin2@example.com", models.RoleAdmin, nil), kinds{201, 201, 201, 201, 201}, kinds{204, 0, 204, 204, 204}},
		{a.user("tech@example.com", models.RoleTech, nil), kinds{403, 403, 403, 403, 201}, kinds{403, 0, 403, 204, 403}},
		{a.user("viewer@example.com", models.RoleViewer, map[uint]string{A: models.RoleSystemEngineer}), kinds{403, 403, 403, 403, 403}, kinds{403, 0, 403, 403, 403}},
		{a.user("eng-a@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer}), kinds{403, 403, 403, 403, 201}, kinds{403, 0, 403, 204, 403}},
		{a.user("se-a@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer}), kinds{201, 201, 403, 403, 201}, kinds{204, 0, 403, 204, 403}},
		{a.user("pm-a@example.com", models.RoleTech, map[uint]string{A: models.RoleProjectManager}), kinds{201, 201, 403, 403, 201}, kinds{204, 0, 403, 204, 403}},
		{a.user("se-b@example.com", models.RoleTech, map[uint]string{B: models.RoleSystemEngineer}), kinds{403, 403, 201, 403, 201}, kinds{403, 0, 204, 204, 403}},
		{a.user("pm-b@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer, B: models.RoleProjectManager}), kinds{403, 403, 201, 403, 201}, kinds{403, 0, 204, 204, 403}},
	} {
		c, d := tt.create, tt.delete
		for i, want := range []int{c.own, c.inh, c.other, c.free, c.container} {
			b := bodies()[i]
			r := a.asUser(tt.u, want, "POST", "/api/v1/"+b.path, b.body)
			if want == 201 {
				a.must(204, "DELETE", fmt.Sprintf("/api/v1/%s/%v", b.path, r.json["id"]), "")
			}
		}
		for i, want := range []int{d.own, d.other, d.free, d.container} {
			b := bodies()[[]int{0, 2, 3, 4}[i]]
			path := fmt.Sprintf("/api/v1/%s/%d", b.path, a.create(b.path, b.body))
			a.asUser(tt.u, want, "DELETE", path, "")
			a.must(map[bool]int{true: 404, false: 200}[want == 204], "GET", path, "")
			if want != 204 {
				a.must(204, "DELETE", path, "")
			}
		}
	}

	tech := a.user("tech2@example.com", models.RoleTech, nil)
	se := a.user("se2@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	refused := func(u user, code int, method, path, body, msg string) {
		t.Helper()
		if r := a.asUser(u, code, method, path, body); !strings.Contains(r.body, msg) {
			t.Errorf("%s %s %s: %s, want %q", method, path, body, r.body, msg)
		}
	}
	// M11's open case: a role-less tech posting a server into another project's
	// rack, inheriting its project or naming its own.
	refused(tech, 403, "POST", "/api/v1/servers", srv(bRack, ""), `only a system-engineer or project-manager of project \"B\" may create a server`)
	refused(se, 403, "POST", "/api/v1/servers", srv(bRack, ""), `of project \"B\" may create a server`)
	// Every object kind alike; a container stays the generic write.
	table := a.create("tables", fmt.Sprintf(`{"name":"t","room_id":%d}`, room))
	stock := a.create("stock-areas", fmt.Sprintf(`{"name":"sa","parent_type":"room","parent_id":%d}`, room))
	for _, k := range []struct{ path, kind, name, body string }{
		{"racks", "rack", "r", fmt.Sprintf(`{"name":"r","parent_type":"rack-space","parent_id":%d,"height":42,"shape":"4-posts","project_id":%d}`, s.rs2, A)},
		{"equipment", "equipment", "e", fmt.Sprintf(`{"name":"e","parent_type":"rack","parent_id":%d,"size_u":1,"depth":"half","u_position":40,"rail":"front"}`, s.four)},
		{"power-supplies", "power-supply", "p", fmt.Sprintf(`{"name":"p","parent_type":"rack","parent_id":%d,"outlet_count":24,"socket_type":"IEC 60320 C19","size_u":1,"mount_mode":"0u"}`, s.four)},
		{"non-rack-equipment", "non-rack-equipment", "n", fmt.Sprintf(`{"name":"n","parent_type":"table","parent_id":%d,"project_id":%d}`, table, A)},
	} {
		refused(tech, 403, "POST", "/api/v1/"+k.path, k.body, fmt.Sprintf(`of project \"A\" may create a %s`, k.kind))
		id := a.asUser(se, 201, "POST", "/api/v1/"+k.path, k.body).json["id"]
		refused(tech, 403, "DELETE", fmt.Sprintf("/api/v1/%s/%v", k.path, id), "", fmt.Sprintf(`of project \"A\" may delete %s \"%s\"`, k.kind, k.name))
		a.asUser(se, 204, "DELETE", fmt.Sprintf("/api/v1/%s/%v", k.path, id), "")
	}
	// Validation comes first: no project at all is a 422 whoever asks.
	refused(tech, 422, "POST", "/api/v1/servers", fmt.Sprintf(`{"name":"s","parent_type":"stock-area","parent_id":%d,"size":1,"depth":"half"}`, stock), "a server needs a project_id")

	// Where it is created (SPEC §4-5): as a move would land it.
	newRack := func(p uint, tags string) int { return a.newRackIn(room, p, tags) }
	for _, tt := range []struct {
		name string
		rack int    // 0: the stock-area
		of   string // the destination's project, "" when allowed
	}{
		{"own project's rack", s.four, ""},
		{"internal rack with a::srv", newRack(0, `"internal","b::srv","a::srv"`), ""},
		{"a stock-area", 0, ""},
		{"internal rack, no relation", s.two, "has no project"},
		{"internal rack, b::srv only", newRack(0, `"internal","b::srv"`), "has no project"},
		{"other project's rack", bRack, `belongs to project \"B\"`},
	} {
		body := fmt.Sprintf(`{"name":"s","parent_type":"stock-area","parent_id":%d,"size":1,"depth":"half"%s}`, stock, of(A))
		if tt.rack != 0 {
			body = srv(tt.rack, of(A))
		}
		if tt.of == "" {
			a.must(204, "DELETE", fmt.Sprint("/api/v1/servers/", a.asUser(se, 201, "POST", "/api/v1/servers", body).json["id"]), "")
			continue
		}
		rackName := a.must(200, "GET", fmt.Sprintf("/api/v1/racks/%d", tt.rack), "").json["name"].(string)
		refused(se, 403, "POST", "/api/v1/servers", body, fmt.Sprintf(`rack \"%s\" %s and cannot hold server \"s\" from project \"A\". Choose a rack of project \"A\" or a rack tagged \"internal\" and \"a::srv\"`, rackName, tt.of))
		a.must(201, "POST", "/api/v1/servers", body) // an admin lands anywhere
	}
	a.asUser(se, 201, "POST", "/api/v1/rack-spaces", fmt.Sprintf(`{"name":"rs","room_id":%d}`, room)) // a container lands nowhere

	// Emptying a rack moves or deletes its contents: each is judged as such.
	aRack := newRack(A, "")
	path := fmt.Sprint("/api/v1/racks/", aRack)
	a.must(201, "POST", "/api/v1/servers", srv(aRack, of(A)))
	a.must(201, "POST", "/api/v1/servers", srv(aRack, `,"tags":["internal"]`)) // anyone's to move
	bSrv := a.create("servers", srv(aRack, of(B)))
	for _, q := range []string{"?cascade=true", fmt.Sprint("?to_stock_area=", stock)} {
		refused(se, 403, "DELETE", path+q, "", `of project \"B\" may empty rack \"r\" of its server`)
	}
	refused(se, 409, "DELETE", path, "", "still contains")
	a.must(204, "DELETE", fmt.Sprint("/api/v1/servers/", bSrv), "")
	a.asUser(se, 204, "DELETE", path+"?cascade=true", "")
	cRack := newRack(A, "")
	a.must(201, "POST", "/api/v1/servers", srv(cRack, of(A)))
	a.asUser(se, 204, "DELETE", fmt.Sprint("/api/v1/racks/", cRack, "?to_stock_area=", stock), "")

	// A broken store refuses (500), never lets through.
	x := fmt.Sprint("/api/v1/servers/", a.create("servers", srv(s.four, of(A))))
	a.gdb.Migrator().DropTable(&models.ProjectMembership{})
	a.asUser(se, 500, "POST", "/api/v1/servers", srv(s.four, of(A)))
	a.asUser(se, 500, "DELETE", x, "")
}

// TestVMRequest: a vm request (SPEC §6) targets an internal server and
// creates no item, its window kept on the request; approving it marks the server "<tag>::vm", overriding the
// last approval drops it again, and deleting the server forgets its requests.
func TestVMRequest(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	A := uint(s.projA)
	engA := a.user("eng-a@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer})
	seA := a.user("se-a@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	pmA := a.user("pm-a@example.com", models.RoleTech, map[uint]string{A: models.RoleProjectManager})
	server := func(rack int, extra string) int {
		return a.create("servers", fmt.Sprintf(`{"name":"host","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":1,"rail":"front"%s}`, rack, extra))
	}
	shared, own := server(s.two, `,"tags":["internal"]`), server(s.four, "")
	vm := func(srv int, extra string) string {
		return fmt.Sprintf(`{"type":"vm","project_id":%d,"server_id":%d%s}`, s.projA, srv, extra)
	}
	for body, msg := range map[string]string{
		vm(own, ""):                         `server \"host\" is unavailable for VM hosting requests. Choose a server tagged \"internal\"`,
		vm(99, ""):                          "the selected server no longer exists. Choose an internal server",
		vm(shared, `,"item_kind":"server"`): "a vm request creates no item",
		vm(shared, `,"reservation_from":"2000-01-01T00:00:00Z","reservation_to":"2099-02-01T00:00:00Z"`): "reservation_from must not be in the past",
		fmt.Sprintf(`{"type":"vm","project_id":%d,"rack_id":%d}`, s.projA, s.two):                        "a vm request needs server_id and no other target",
	} {
		if r := a.asUser(engA, 422, "POST", "/api/v1/requests", body); !strings.Contains(r.body, msg) {
			t.Errorf("%s = %s, want %q", body, r.body, msg)
		}
	}
	tags := func() string {
		return fmt.Sprint(a.must(200, "GET", fmt.Sprint("/api/v1/servers/", shared), "").json["tags"])
	}
	decide := func(u user, id any, what string) response {
		t.Helper()
		return a.asUser(u, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/%s", id, what), "")
	}

	first := a.asUser(engA, 201, "POST", "/api/v1/requests", vm(shared, "")).json["id"]
	if r := decide(pmA, first, "approve"); r.json["item_id"] != nil || r.json["item_kind"] != "" {
		t.Errorf("approved vm request = %s, want no item", r.body)
	}
	if got := tags(); got != "[a::vm internal]" {
		t.Errorf("server after approval = %s", got)
	}
	second := a.asUser(engA, 201, "POST", "/api/v1/requests", vm(shared, "")).json["id"]
	decide(seA, second, "approve")
	decide(pmA, second, "reject")
	if got := tags(); got != "[a::vm internal]" {
		t.Errorf("after overriding one of two approvals = %s, want a::vm kept", got)
	}
	if n := a.count(&models.Server{}, "1 = 1"); n != 2 {
		t.Errorf("%d servers, want the 2 created by hand: a vm request places nothing", n)
	}
	third := a.asUser(engA, 201, "POST", "/api/v1/requests", vm(shared, "")).json["id"]
	a.asUser(pmA, 204, "DELETE", fmt.Sprintf("/api/v1/requests/%v", first), "")
	decide(seA, third, "approve")
	thirdID := uint(third.(float64))
	a.alertRows(models.KindRequest, thirdID, 1, A) // its window alerted, as the scheduler would
	decide(pmA, third, "reject")
	if got := tags(); got != "[internal]" {
		t.Errorf("after overriding the last approval = %s, want a::vm dropped", got)
	}
	if n := a.alertsOn(models.KindRequest, thirdID); n != 0 {
		t.Errorf("%d alert rows left on the overridden vm request", n)
	}

	// A window, as on any request: kept on the request, which alerts on it (scheduler).
	if r := a.asUser(engA, 201, "POST", "/api/v1/requests", vm(shared, ","+window)).json; r["reservation_from"] != "2099-01-01T00:00:00Z" || r["reservation_to"] != "2099-02-01T00:00:00Z" {
		t.Errorf("vm request with a window = %v", r)
	}
	a.must(204, "DELETE", fmt.Sprint("/api/v1/servers/", shared), "")
	if n := a.count(&models.Request{}, "server_id = ?", shared); n != 0 {
		t.Errorf("%d requests still target the deleted server", n)
	}
}

func TestCalendarRequestListSkipsStoppedHosting(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	pm := a.user("pm-a@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleProjectManager})
	host := a.create("servers", fmt.Sprintf(`{"name":"host","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":1,"rail":"front","tags":["internal"]}`, s.two))
	body := fmt.Sprintf(`{"type":"vm","project_id":%d,"server_id":%d,%s}`, s.projA, host, window)
	id := a.asUser(pm, 201, "POST", "/api/v1/requests", body).json["id"]
	a.asUser(pm, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/approve", id), "")
	a.asUser(pm, 201, "POST", "/api/v1/requests", body)

	check := func(query string, count int) {
		t.Helper()
		var rows []models.Request
		result := a.must(200, "GET", "/api/v1/requests"+query, "")
		if err := json.Unmarshal([]byte(result.body), &rows); err != nil || len(rows) != count {
			t.Fatalf("list %s = %s, want %d requests (decode: %v)", query, result.body, count, err)
		}
		if count == 1 && rows[0].Status != models.StatusPending {
			t.Errorf("calendar should keep the pending request: %s", result.body)
		}
	}
	check("?active_hosting=true", 2)
	a.must(200, "PUT", fmt.Sprintf("/api/v1/servers/%d", host), fmt.Sprintf(
		`{"name":"host","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":1,"rail":"front","tags":["internal"]}`, s.two))
	check("?active_hosting=true", 1)
	check("", 2)
}

// TestItemReservationRequest: an item-reservation request names an existing
// item of its project and, once approved, sets its own window on that item,
// creating nothing; rejecting it leaves the item alone, overriding the approval
// clears the window again. An item's existing window holds through its
// last UTC day, and a later approval can replace it.
func TestItemReservationRequest(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	A := uint(s.projA)
	engA := a.user("eng-a@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer})
	seA := a.user("se-a@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	pmA := a.user("pm-a@example.com", models.RoleTech, map[uint]string{A: models.RoleProjectManager})
	pmB := a.user("pm-b@example.com", models.RoleTech, map[uint]string{uint(s.projB): models.RoleProjectManager})
	server := func(u int, extra string) int {
		return a.create("servers", fmt.Sprintf(`{"name":"s%d","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":%d,"rail":"front"%s}`, u, s.four, u, extra))
	}
	free, taken := server(1, ""), server(2, `,"reservation_to":"2099-03-01T00:00:00Z"`)
	ofB := server(3, fmt.Sprintf(`,"project_id":%d`, s.projB))
	shared := a.create("servers", fmt.Sprintf(`{"name":"shared","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":1,"rail":"front","tags":["internal"]}`, s.two))
	res := func(project int, kind string, id int) string {
		return fmt.Sprintf(`{"type":"item-reservation","project_id":%d,"item_kind":"%s","item_id":%d,%s}`, project, kind, id, window)
	}
	srvWindow := func(id int) string {
		j := a.must(200, "GET", fmt.Sprint("/api/v1/servers/", id), "").json
		return fmt.Sprint(j["reservation_from"], " ", j["reservation_to"])
	}
	decide := func(u user, code int, id any, what string) response {
		t.Helper()
		return a.asUser(u, code, "POST", fmt.Sprintf("/api/v1/requests/%v/%s", id, what), "")
	}

	for _, tt := range []struct {
		name, body string
		code       int
		err        string
	}{
		{"no such server", res(s.projA, "server", 999), 422, "the selected server no longer exists"},
		{"no such kind", res(s.projA, "room", free), 422, "reserves one of"},
		{"already reserved", res(s.projA, "server", taken), 409, `server \"s2\" already has a reservation window. Choose another object`},
		{"another project's item", res(s.projA, "server", ofB), 403, `server \"s3\" is unavailable to project \"A\"`},
		{"internal item", res(s.projA, "server", shared), 403, `server \"shared\" is unavailable to project \"A\"`},
		{"no window", strings.Replace(res(s.projA, "server", free), ","+window, "", 1), 422, "needs reservation_to"},
		{"with a rack", strings.Replace(res(s.projA, "server", free), "{", fmt.Sprintf(`{"rack_id":%d,`, s.four), 1), 422, "needs item_id and no other target"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if r := a.as(engA.token, "POST", "/api/v1/requests", tt.body); r.code != tt.code || !strings.Contains(r.body, tt.err) {
				t.Errorf("got %d %s, want %d %q", r.code, r.body, tt.code, tt.err)
			}
		})
	}
	a.asUser(pmB, 403, "POST", "/api/v1/requests", res(s.projA, "server", free)) // no role on A

	// Rejected: the item is unchanged and stays.
	r := a.asUser(engA, 201, "POST", "/api/v1/requests", res(s.projA, "server", free)).json
	if r["item_id"] != float64(free) || r["item_kind"] != "server" || r["status"] != "pending" {
		t.Errorf("filed = %v", r)
	}
	decide(pmB, 403, r["id"], "approve")
	decide(seA, 200, r["id"], "reject")
	if got := srvWindow(free); got != "<nil> <nil>" {
		t.Errorf("window after a rejection = %s, want none", got)
	}
	if n := a.count(&models.Server{}, "id = ?", free); n != 1 {
		t.Errorf("rejecting deleted the server")
	}

	// Approved: the window lands on the item itself; nothing is created.
	second := a.asUser(engA, 201, "POST", "/api/v1/requests", res(s.projA, "server", free)).json["id"]
	racedBy := a.asUser(engA, 201, "POST", "/api/v1/requests", res(s.projA, "server", free)).json["id"]
	if r := decide(seA, 200, second, "approve").json; r["item_id"] != float64(free) {
		t.Errorf("approved = %v, want item_id kept", r)
	}
	if got := srvWindow(free); got != "2099-01-01T00:00:00Z 2099-02-01T00:00:00Z" {
		t.Errorf("window after approval = %s", got)
	}
	if n := a.count(&models.Server{}, "1 = 1"); n != 4 {
		t.Errorf("%d servers, want the 4 made by hand", n)
	}
	// Reserved since it was filed: its approval is refused, it stays pending.
	if r := decide(seA, 409, racedBy, "approve"); !strings.Contains(r.body, fmt.Sprintf("Blocked by approved #%v", second)) {
		t.Errorf("second approval = %s", r.body)
	}
	// A project-manager overrides the approval: the window goes, the server stays.
	decide(pmA, 200, second, "reject")
	if got := srvWindow(free); got != "<nil> <nil>" {
		t.Errorf("window after overriding the approval = %s, want none", got)
	}
	if n := a.count(&models.Server{}, "id = ?", free); n != 1 {
		t.Errorf("overriding deleted the server")
	}
	// An approved reservation ending yesterday can be replaced even though
	// its approval is still recorded. A window ending today still holds.
	endingToday := time.Now().UTC().Truncate(24 * time.Hour)
	yesterday := endingToday.AddDate(0, 0, -1)
	if err := a.gdb.Model(&models.Server{}).Where("id = ?", free).Update("reservation_to", endingToday).Error; err != nil {
		t.Fatal(err)
	}
	a.asUser(engA, 409, "POST", "/api/v1/requests", res(s.projA, "server", free))
	if err := a.gdb.Model(&models.Server{}).Where("id = ?", free).Update("reservation_to", yesterday).Error; err != nil {
		t.Fatal(err)
	}
	freeID := uint(free)
	prior := models.Request{AccountID: engA.acc.ID, ProjectID: A, Type: models.RequestItemReservation,
		Status: models.StatusApproved, ItemKind: models.KindServer, ItemID: &freeID,
		Reservation: models.Reservation{ReservationTo: &yesterday}}
	if err := a.gdb.Create(&prior).Error; err != nil {
		t.Fatal(err)
	}
	renewal := a.asUser(engA, 201, "POST", "/api/v1/requests", res(s.projA, "server", free)).json
	if renewal["blocked_by"] != nil {
		t.Errorf("expired approval blocks renewal: %v", renewal)
	}
	decide(seA, 200, renewal["id"], "approve")
	if got := srvWindow(free); got != "2099-01-01T00:00:00Z 2099-02-01T00:00:00Z" {
		t.Errorf("window after renewal = %s", got)
	}

	// Deleting the item forgets the requests reserving it.
	a.must(204, "DELETE", fmt.Sprint("/api/v1/servers/", free), "")
	if n := a.count(&models.Request{}, "item_kind = ? AND item_id = ?", models.KindServer, free); n != 0 {
		t.Errorf("%d requests still reserve the deleted server", n)
	}
}

// GET /me/projects lists only the projects the caller may file against: a role
// on them, never as a viewer; an admin with no role gets none.
func TestMyProjects(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	ids := func(u user) []any {
		var out []any
		var list []map[string]any
		if err := json.Unmarshal([]byte(a.asUser(u, 200, "GET", "/api/v1/me/projects", "").body), &list); err != nil {
			t.Fatal(err)
		}
		for _, p := range list {
			out = append(out, p["id"])
		}
		return out
	}
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{uint(s.projB): models.RoleEngineer})
	viewer := a.user("viewer@example.com", models.RoleViewer, map[uint]string{uint(s.projA): models.RoleEngineer})
	admin := a.user("boss@example.com", models.RoleAdmin, nil)
	if got := fmt.Sprint(ids(eng)); got != fmt.Sprint([]any{float64(s.projB)}) {
		t.Errorf("eng = %s", got)
	}
	if got := ids(viewer); len(got) != 0 {
		t.Errorf("viewer = %v", got)
	}
	if r := a.asUser(admin, 200, "GET", "/api/v1/me/projects", ""); r.body != "[]\n" && r.body != "[]" {
		t.Errorf("admin = %q", r.body)
	}
}
