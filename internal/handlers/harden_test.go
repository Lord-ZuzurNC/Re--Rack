package handlers

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// TestTwinRackSpace: a rack-space whose centre is within 600 mm of another in
// its room is refused, as the double-click twin was; one placed clear passes,
// as does an unplaced one.
func TestTwinRackSpace(t *testing.T) {
	a := newAPI(t)
	b := a.create("buildings", `{"name":"HQ"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"F","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"R","floor_id":%d}`, f))
	at := func(x, y int) string {
		return fmt.Sprintf(`{"name":"RS","room_id":%d,"x":%d,"y":%d,"orientation":0}`, room, x, y)
	}
	first := a.create("rack-spaces", at(1000, 1000))
	if r := a.must(409, "POST", "/api/v1/rack-spaces", at(1000, 1000)); !strings.Contains(r.body, `overlaps rack-space \"RS\"`) {
		t.Errorf("twin = %s", r.body)
	}
	a.must(409, "POST", "/api/v1/rack-spaces", at(1300, 1400)) // 500 mm off
	second := a.create("rack-spaces", at(1600, 1000))          // 600 mm off: side by side
	a.create("rack-spaces", fmt.Sprintf(`{"name":"later","room_id":%d}`, room))
	a.must(409, "PUT", fmt.Sprintf("/api/v1/rack-spaces/%d", second), at(1100, 1000)) // moved onto the first
	a.must(200, "PUT", fmt.Sprintf("/api/v1/rack-spaces/%d", first), at(1000, 1000))  // itself is no twin
}

// TestBuildingNameUnique: a building name is unique, ignoring case and
// surrounding spaces, on create and rename; keeping one's own name passes.
func TestBuildingNameUnique(t *testing.T) {
	a := newAPI(t)
	hq := a.create("buildings", `{"name":"Paris DC1"}`)
	if r := a.must(409, "POST", "/api/v1/buildings", `{"name":"  paris dc1 "}`); !strings.Contains(r.body, `a building named \"Paris DC1\" already exists`) {
		t.Errorf("duplicate = %s", r.body)
	}
	other := a.create("buildings", `{"name":"Lyon"}`)
	a.must(409, "PUT", fmt.Sprintf("/api/v1/buildings/%d", other), `{"name":"PARIS DC1"}`)
	a.must(200, "PUT", fmt.Sprintf("/api/v1/buildings/%d", hq), `{"name":"Paris DC1"}`)
}

// TestManageProject: renaming, recolouring and deleting a project, and its
// roles, take an admin or its project-manager; a duplicate role is refused
// readably.
func TestManageProject(t *testing.T) {
	a := newAPI(t)
	p := a.create("projects", `{"project_code":"OR","project_name":"Orion","color":"dark-blue"}`)
	q := a.create("projects", `{"project_code":"VE","project_name":"Vega","color":"light-green"}`)
	pm := a.user("pm@example.com", models.RoleTech, map[uint]string{uint(p): models.RoleProjectManager})
	se := a.user("se@example.com", models.RoleTech, map[uint]string{uint(p): models.RoleSystemEngineer})
	eng := a.user("eng@example.com", models.RoleTech, nil)
	url := fmt.Sprintf("/api/v1/projects/%d", p)

	if r := a.asUser(se, 403, "PUT", url, `{"project_code":"OR","project_name":"Orion 2","color":"red"}`); !strings.Contains(r.body, `only an admin or the project-manager of \"Orion\" may rename, recolour or delete it`) {
		t.Errorf("system-engineer rename = %s", r.body)
	}
	a.asUser(pm, 200, "PUT", url, `{"project_code":"OR","project_name":"Orion 2","color":"red"}`)
	a.asUser(pm, 403, "PUT", fmt.Sprintf("/api/v1/projects/%d", q), `{"project_code":"VE","project_name":"Mine","color":"red"}`)
	a.asUser(se, 403, "DELETE", url, "")

	grant := func(account uint, project int, role string) string {
		return fmt.Sprintf(`{"account_id":%d,"project_id":%d,"role":%q}`, account, project, role)
	}
	a.asUser(se, 403, "POST", "/api/v1/project-memberships", grant(eng.acc.ID, p, models.RoleEngineer))
	m := a.asUser(pm, 201, "POST", "/api/v1/project-memberships", grant(eng.acc.ID, p, models.RoleEngineer)).json["id"]
	if r := a.asUser(pm, 409, "POST", "/api/v1/project-memberships", grant(eng.acc.ID, p, models.RoleSystemEngineer)); !strings.Contains(r.body, "eng@example.com is already engineer on Orion 2: change that role instead") {
		t.Errorf("duplicate role = %s", r.body)
	}
	a.asUser(pm, 403, "POST", "/api/v1/project-memberships", grant(eng.acc.ID, q, models.RoleEngineer))
	mURL := fmt.Sprintf("/api/v1/project-memberships/%v", m)
	a.asUser(pm, 403, "PUT", mURL, grant(eng.acc.ID, q, models.RoleEngineer)) // moved onto a project it does not manage
	a.asUser(pm, 200, "PUT", mURL, grant(eng.acc.ID, p, models.RoleSystemEngineer))
	a.asUser(se, 403, "DELETE", mURL, "")
	a.asUser(pm, 204, "DELETE", mURL, "")

	// Anyone logged in sees who is on a team, and who could join, without
	// anyone's settings.
	people := a.asUser(eng, 200, "GET", "/api/v1/people", "").body
	if !strings.Contains(people, `"email":"pm@example.com"`) || strings.Contains(people, "mute_mail") || strings.Contains(people, "last_login_at") {
		t.Errorf("people = %s", people)
	}
	a.asUser(eng, 200, "GET", "/api/v1/project-memberships", "")
	a.asUser(eng, 403, "GET", "/api/v1/accounts", "")
}

// TestDeactivatedLogin: a deactivated account gets no login link, cannot use
// one mailed before, and its sessions stop working; the last active admin is
// never demoted or deactivated.
func TestDeactivatedLogin(t *testing.T) {
	a := newAPI(t)
	resetLinkLimit()
	u := a.user("gone@example.com", models.RoleTech, nil)
	a.as("", "POST", "/api/v1/auth/request-link", `{"email":"gone@example.com"}`)
	tok := a.lastToken("gone@example.com")
	a.must(200, "PUT", fmt.Sprintf("/api/v1/accounts/%d", u.acc.ID), `{"email":"gone@example.com","global_role":"tech","deactivated":true}`)
	if r := a.as("", "POST", "/api/v1/auth/verify", fmt.Sprintf(`{"token":%q}`, tok)); r.code != 401 || !strings.Contains(r.body, "deactivated") {
		t.Errorf("verify while deactivated = %d %s", r.code, r.body)
	}
	if r := a.as(u.token, "GET", "/api/v1/me", ""); r.code != 401 {
		t.Errorf("session while deactivated = %d", r.code)
	}
	resetLinkLimit()
	sent := len(a.mail.to)
	a.as("", "POST", "/api/v1/auth/request-link", `{"email":"gone@example.com"}`)
	links.Wait()
	if len(a.mail.to) != sent {
		t.Error("a deactivated account was mailed a login link")
	}

	var admin models.Account
	a.gdb.Where("email = ?", "admin@example.com").First(&admin)
	adminURL := fmt.Sprintf("/api/v1/accounts/%d", admin.ID)
	for _, body := range []string{
		`{"email":"admin@example.com","global_role":"tech"}`,
		`{"email":"admin@example.com","global_role":"admin","deactivated":true}`,
	} {
		if r := a.must(409, "PUT", adminURL, body); !strings.Contains(r.body, "last active admin") {
			t.Errorf("last admin %s = %s", body, r.body)
		}
	}
	a.must(409, "DELETE", adminURL, "")
}

// TestSlidingSession: using a session pushes its end back to a week from now,
// at most once an hour; an expired one stays expired.
func TestSlidingSession(t *testing.T) {
	a := newAPI(t)
	u := a.user("tech@example.com", models.RoleTech, nil)
	end := func() time.Time {
		var s models.Session
		a.gdb.Where("account_id = ?", u.acc.ID).First(&s)
		return s.ExpiresAt
	}
	a.asUser(u, 200, "GET", "/api/v1/me", "") // made with an hour left
	if left := time.Until(end()); left < sessionTTL-time.Minute {
		t.Errorf("after use, %v left, want about %v", left, sessionTTL)
	}
	renewed := end()
	a.asUser(u, 200, "GET", "/api/v1/me", "")
	if !end().Equal(renewed) {
		t.Error("renewed again within the hour")
	}
	a.gdb.Model(&models.Session{}).Where("account_id = ?", u.acc.ID).Update("expires_at", time.Now().Add(-time.Second))
	a.asUser(u, 401, "GET", "/api/v1/me", "")
}

// TestLoginMail: the mail names how long the token works, keeps the previous one, and links to the app only when PublicURL is set.
func TestLoginMail(t *testing.T) {
	a := newAPI(t)
	resetLinkLimit()
	u := a.user("tech@example.com", models.RoleTech, nil)
	a.as("", "POST", "/api/v1/auth/request-link", `{"email":"tech@example.com"}`)
	first := a.lastToken("tech@example.com")
	if body := a.mail.bodies[len(a.mail.bodies)-1]; strings.Contains(body, "http") || strings.Contains(body, "/api/v1") || !strings.Contains(body, "15 minutes") {
		t.Errorf("mail without PublicURL = %q", body)
	}
	PublicURL = "https://rerack.example.com"
	defer func() { PublicURL = "" }()
	resetLinkLimit()
	a.as("", "POST", "/api/v1/auth/request-link", `{"email":"tech@example.com"}`)
	second := a.lastToken("tech@example.com")
	expired := models.LoginToken{TokenHash: hashToken("expired"), AccountID: u.acc.ID, ExpiresAt: time.Now().Add(-time.Minute)}
	if err := a.gdb.Create(&expired).Error; err != nil {
		t.Fatal(err)
	}
	if body := a.mail.bodies[len(a.mail.bodies)-1]; !strings.Contains(body, "https://rerack.example.com/login/?token="+second) {
		t.Errorf("mail with PublicURL = %q", body)
	}
	resetLinkLimit()
	a.must(200, "POST", "/api/v1/auth/request-link", `{"email":"tech@example.com"}`)
	third := a.lastToken("tech@example.com")
	verify := func(token string, code int) response {
		return a.must(code, "POST", "/api/v1/auth/verify", fmt.Sprintf(`{"token":%q,"client":"api"}`, token))
	}
	if r := verify(first, 401); r.json["error"] != "unauthorized: invalid or expired token" {
		t.Fatalf("oldest token: %s", r.body)
	}
	verify(second, 200)
	verify(third, 200)
	verify(third, 401)
}

// TestRenameTag: an admin previews then renames a free tag everywhere,
// merging into a tag an item already carries; relation, internal and project
// tags are refused; others may only list.
func TestRenameTag(t *testing.T) {
	a := newAPI(t)
	tech := a.user("tech@example.com", models.RoleTech, nil)
	b := a.create("buildings", `{"name":"HQ","tags":["lab","Lab"]}`)
	a.create("buildings", `{"name":"Annex","tags":["Lab"]}`)
	a.create("projects", `{"project_code":"OR","project_name":"Orion","color":"red","tags":["lab"]}`)

	list := a.asUser(tech, 200, "GET", "/api/v1/tags", "").body
	if !strings.Contains(list, `{"tag":"Lab","kind":"building","count":2}`) {
		t.Errorf("tags = %s", list)
	}
	a.asUser(tech, 403, "POST", "/api/v1/tags/rename", `{"from":"lab","to":"Lab"}`)
	a.asUser(tech, 403, "POST", "/api/v1/tags/merge", `{"from":"lab","to":"Lab"}`)
	a.must(409, "POST", "/api/v1/tags/rename", `{"from":"lab","to":"Lab"}`)
	a.must(409, "POST", "/api/v1/tags/rename", `{"from":"lab","to":"Lab","apply":true}`)
	a.must(422, "POST", "/api/v1/tags/merge", `{"from":"lab","to":"absent","apply":true}`)
	preview := a.must(200, "POST", "/api/v1/tags/merge", `{"from":"lab","to":"Lab"}`)
	if preview.json["renamed"] != 1.0 || preview.json["merged"] != 1.0 || a.count(&models.Tag{}, "tag = ?", "lab") != 2 ||
		!strings.Contains(preview.body, `"building":{"renamed":0,"merged":1}`) ||
		!strings.Contains(preview.body, `"project":{"renamed":1,"merged":0}`) ||
		!strings.Contains(preview.body, `"name":"HQ"`) || !strings.Contains(preview.body, `"name":"Orion"`) {
		t.Errorf("preview = %s, and it wrote", preview.body)
	}
	a.must(200, "POST", "/api/v1/tags/merge", `{"from":"lab","to":"Lab","apply":true}`)
	if a.count(&models.Tag{}, "tag = ?", "lab") != 0 || a.count(&models.Tag{}, "tag = ? AND kind = ? AND item_id = ?", "Lab", models.KindBuilding, b) != 1 {
		t.Error("merge left the old tag, or doubled the new one")
	}
	if r := a.must(200, "POST", "/api/v1/tags/rename", `{"from":"Lab","to":"lab-2","apply":true}`); r.json["renamed"] != 3.0 {
		t.Errorf("rename = %s", r.body)
	}
	for body, want := range map[string]string{
		`{"from":"lab-2","to":"orion"}`:     "rename the project instead",
		`{"from":"lab-2","to":"orion::vm"}`: "relation tag",
		`{"from":"internal","to":"x"}`:      "not renamed",
		`{"from":"lab-2","to":"two words"}`: "holds no space",
		`{"from":"nothing","to":"x"}`:       `no item carries the tag \"nothing\"`,
		`{"from":"lab-2","to":"lab-2"}`:     "the same tag",
	} {
		if r := a.must(422, "POST", "/api/v1/tags/rename", body); !strings.Contains(r.body, want) {
			t.Errorf("%s = %s, want %q", body, r.body, want)
		}
	}
}

// TestTagNames: a rename target folds case against internal, project tags and
// stored tags, holds no comma and 64 characters at most; a tag may change its
// own case.
func TestTagNames(t *testing.T) {
	a := newAPI(t)
	a.create("buildings", `{"name":"HQ","tags":["lab","noc"]}`)
	a.create("projects", `{"project_code":"OR","project_name":"Orion","color":"red"}`)
	for body, want := range map[string]string{
		`{"from":"lab","to":"Internal"}`:                        "marks items of no project",
		`{"from":"lab","to":"ORION"}`:                           `\"orion\" is the project tag of Orion`,
		`{"from":"lab","to":"a,b"}`:                             "a comma separates tags",
		`{"from":"lab","to":"` + strings.Repeat("é", 65) + `"}`: "65 characters long: a tag holds 64 at most",
	} {
		if r := a.must(422, "POST", "/api/v1/tags/rename", body); !strings.Contains(r.body, want) {
			t.Errorf("%s = %s, want %q", body, r.body, want)
		}
	}
	if r := a.must(409, "POST", "/api/v1/tags/rename", `{"from":"lab","to":"NOC","apply":true}`); !strings.Contains(r.body, `target tag \"noc\" already exists`) {
		t.Errorf("case clash = %s", r.body)
	}
	a.must(200, "POST", "/api/v1/tags/rename", `{"from":"lab","to":"`+strings.Repeat("é", 64)+`"}`)
	a.must(200, "POST", "/api/v1/tags/rename", `{"from":"lab","to":"LAB","apply":true}`)
	if a.count(&models.Tag{}, "tag = ?", "LAB") != 1 || a.count(&models.Tag{}, "tag = ?", "lab") != 0 {
		t.Error("a tag could not change its own case")
	}
}

// TestRemoveTag: an admin previews then removes a free tag from every item
// carrying it; reserved names and other roles are refused, and an apply whose
// preview is stale changes nothing.
func TestRemoveTag(t *testing.T) {
	a := newAPI(t)
	tech := a.user("tech@example.com", models.RoleTech, nil)
	a.create("buildings", `{"name":"HQ","tags":["lab","keep"]}`)
	a.create("projects", `{"project_code":"OR","project_name":"Orion","color":"red","tags":["lab"]}`)

	a.asUser(tech, 403, "POST", "/api/v1/tags/remove", `{"tag":"lab"}`)
	for body, want := range map[string]string{
		`{"tag":"orion"}`:     "rename the project instead",
		`{"tag":"orion::vm"}`: "relation tag",
		`{"tag":"internal"}`:  "marks items of no project",
		`{"tag":""}`:          "Tag is required",
		`{"tag":"nothing"}`:   `no item carries the tag \"nothing\"`,
	} {
		if r := a.must(422, "POST", "/api/v1/tags/remove", body); !strings.Contains(r.body, want) {
			t.Errorf("%s = %s, want %q", body, r.body, want)
		}
	}
	preview := a.must(200, "POST", "/api/v1/tags/remove", `{"tag":"lab"}`)
	if preview.json["removed"] != 2.0 || !strings.Contains(preview.body, `"by_kind":{"building":1,"project":1}`) ||
		!strings.Contains(preview.body, `"name":"HQ"`) || !strings.Contains(preview.body, `"name":"Orion"`) || a.count(&models.Tag{}, "tag = ?", "lab") != 2 {
		t.Errorf("preview = %s, and it wrote", preview.body)
	}
	// Another item gets the tag after the preview: the stale apply is refused whole.
	a.create("buildings", `{"name":"Annex","tags":["lab"]}`)
	if r := a.must(409, "POST", "/api/v1/tags/remove", `{"tag":"lab","apply":true,"expected":2}`); !strings.Contains(r.body, "now on 3 items, not 2") {
		t.Errorf("stale apply = %s", r.body)
	}
	if a.count(&models.Tag{}, "tag = ?", "lab") != 3 {
		t.Error("a refused removal wrote")
	}
	if r := a.must(200, "POST", "/api/v1/tags/remove", `{"tag":"lab","apply":true,"expected":3}`); r.json["removed"] != 3.0 {
		t.Errorf("apply = %s", r.body)
	}
	if a.count(&models.Tag{}, "tag = ?", "lab") != 0 || a.count(&models.Tag{}, "tag = ?", "keep") != 1 {
		t.Error("removal left the tag, or took another")
	}
}

// TestLogout: logging out ends the session on the server.
func TestLogout(t *testing.T) {
	a := newAPI(t)
	u := a.user("tech@example.com", models.RoleTech, nil)
	a.asUser(u, 204, "POST", "/api/v1/auth/logout", "")
	a.asUser(u, 401, "GET", "/api/v1/me", "")
	if r := a.as("", "POST", "/api/v1/auth/logout", ""); r.code != 204 {
		t.Errorf("logout without a session = %d", r.code)
	}
}

// Simulate the name being taken after the preflight query, so the response has
// to use the database constraint path on create, rename and template apply.
func TestBuildingNameWriteConflict(t *testing.T) {
	a := newAPI(t)
	id := a.create("buildings", `{"name":"HQ"}`)
	template := a.create("building-templates", `{"name":"Lab","layout":{}}`)
	takeName := func(tx *gorm.DB) {
		b, ok := tx.Statement.Dest.(*models.Building)
		if ok && b.Name == "Annex" {
			q := tx.Session(&gorm.Session{NewDB: true})
			tx.AddError(q.Exec("INSERT INTO buildings (name) VALUES (?)", " annex ").Error)
		}
	}
	if err := a.gdb.Callback().Create().Before("gorm:create").Register("test:take_name", takeName); err != nil {
		t.Fatal(err)
	}
	if err := a.gdb.Callback().Update().Before("gorm:update").Register("test:take_name", takeName); err != nil {
		t.Fatal(err)
	}
	for _, req := range []struct{ method, path string }{
		{"POST", "/api/v1/buildings"},
		{"PUT", fmt.Sprintf("/api/v1/buildings/%d", id)},
		{"POST", fmt.Sprintf("/api/v1/building-templates/%d/apply", template)},
	} {
		r := a.must(409, req.method, req.path, `{"name":"Annex"}`)
		if msg := r.json["error"].(string); !strings.Contains(msg, `a building named "Annex" already exists`) {
			t.Errorf("%s %s: %s", req.method, req.path, msg)
		}
	}
}

func TestLastAdminAfterDeactivation(t *testing.T) {
	a := newAPI(t)
	other := a.user("another@example.com", models.RoleAdmin, nil)
	a.must(200, "PUT", fmt.Sprintf("/api/v1/accounts/%d", other.acc.ID), `{"email":"another@example.com","global_role":"admin","deactivated":true}`)
	var admin models.Account
	if err := a.gdb.Where("email = ?", "admin@example.com").First(&admin).Error; err != nil {
		t.Fatal(err)
	}
	r := a.must(409, "DELETE", fmt.Sprintf("/api/v1/accounts/%d", admin.ID), "")
	if !strings.Contains(r.body, "last active admin") {
		t.Errorf("last admin delete = %s", r.body)
	}
}

func TestTagDiscoveryCounts(t *testing.T) {
	a := newAPI(t)
	tech := a.user("tech@example.com", models.RoleTech, nil)
	project := a.create("projects", `{"project_code":"OR","project_name":"Orion","color":"red","tags":["lab","project-only"]}`)
	b := a.create("buildings", `{"name":"HQ","tags":["container-only","lab"]}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"F","building_id":%d}`, b))
	stock := a.create("stock-areas", fmt.Sprintf(`{"name":"Stock","parent_type":"floor","parent_id":%d}`, f))
	a.create("servers", fmt.Sprintf(`{"name":"Owned","parent_type":"stock-area","parent_id":%d,"project_id":%d,"size":1,"depth":"half","tags":["lab"]}`, stock, project))
	host := a.create("servers", fmt.Sprintf(`{"name":"Host","parent_type":"stock-area","parent_id":%d,"size":1,"depth":"half","tags":["internal","orion"]}`, stock))
	related := a.create("servers", fmt.Sprintf(`{"name":"Relation only","parent_type":"stock-area","parent_id":%d,"size":1,"depth":"half","tags":["internal"]}`, stock))
	for _, id := range []int{host, related} {
		if err := models.AddRelation(a.gdb, models.KindServer, uint(id), "orion::vm"); err != nil {
			t.Fatal(err)
		}
	}
	var catalog struct {
		Uses    []models.TagUse
		Matches []models.TagUse
	}
	body := a.asUser(tech, 200, "GET", "/api/v1/tags?matches=1", "").body
	if err := json.Unmarshal([]byte(body), &catalog); err != nil {
		t.Fatal(err)
	}
	contains := func(rows []models.TagUse, tag string, kind models.Kind, count int64) {
		t.Helper()
		for _, row := range rows {
			if row.Tag == tag && row.Kind == kind && row.Count == count {
				return
			}
		}
		t.Errorf("missing %s / %s / %d in %+v", tag, kind, count, rows)
	}
	contains(catalog.Uses, "lab", models.KindProject, 1)
	contains(catalog.Uses, "container-only", models.KindBuilding, 1)
	contains(catalog.Matches, "lab", models.KindServer, 1)
	contains(catalog.Matches, "project-only", models.KindServer, 1)
	contains(catalog.Matches, "orion", models.KindServer, 3)
	contains(catalog.Matches, "orion::vm", models.KindServer, 2)
	for _, row := range catalog.Matches {
		if row.Tag == "container-only" {
			t.Errorf("container tags should not be inherited: %+v", row)
		}
	}
}

func TestTagChangesBlockedByClosedProjects(t *testing.T) {
	a := newAPI(t)
	p := a.create("projects", `{"project_code":"A","project_name":"Alpha","color":"red","tags":["source","target"]}`)
	q := a.create("projects", `{"project_code":"B","project_name":"Beta","color":"red"}`)
	b := a.create("buildings", `{"name":"HQ","tags":["source","target"]}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"F1","building_id":%d}`, b))
	stock := a.create("stock-areas", fmt.Sprintf(`{"name":"Shelf","parent_type":"floor","parent_id":%d}`, f))
	item := a.create("racks", fmt.Sprintf(`{"name":"Rack","parent_type":"stock-area","parent_id":%d,"project_id":%d,"height":12,"shape":"4-posts","tags":["source"]}`, stock, q))
	for _, id := range []int{p, q} {
		a.must(200, "PATCH", fmt.Sprintf("/api/v1/projects/%d/closed", id), `{"closed":true}`)
	}
	for _, tt := range []struct{ action, fields string }{
		{"rename", `"from":"source","to":"renamed"`},
		{"merge", `"from":"source","to":"target"`},
		{"remove", `"tag":"source","expected":3`},
	} {
		t.Run(tt.action, func(t *testing.T) {
			path := "/api/v1/tags/" + tt.action
			if r := a.must(200, "POST", path, "{"+tt.fields+"}"); fmt.Sprint(r.json["closed_projects"]) != "[Alpha Beta]" {
				t.Fatalf("preview = %s", r.body)
			}
			const blocked = `conflict: project "Alpha" is closed, project "Beta" is closed. Reopen before making changes`
			if r := a.must(409, "POST", path, "{"+tt.fields+`,"apply":true}`); r.json["error"] != blocked {
				t.Fatalf("apply = %s", r.body)
			}
		})
	}
	for path, tags := range map[string]string{
		fmt.Sprintf("/api/v1/buildings/%d", b): "[source target]",
		fmt.Sprintf("/api/v1/projects/%d", p):  "[source target]",
		fmt.Sprintf("/api/v1/racks/%d", item):  "[source]",
	} {
		if r := a.must(200, "GET", path, ""); fmt.Sprint(r.json["tags"]) != tags {
			t.Fatalf("%s = %s, want tags %s", path, r.body, tags)
		}
	}
}
