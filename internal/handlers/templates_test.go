package handlers

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// TestSeedTemplates: the default template is seeded into an empty list once,
// and listed like any saved one.
func TestSeedTemplates(t *testing.T) {
	a := newAPI(t)
	for i, want := range []bool{true, false} {
		if seeded, err := models.SeedTemplates(a.gdb); seeded != want || err != nil {
			t.Fatalf("seed #%d = %v, %v; want %v", i+1, seeded, err, want)
		}
	}
	lab := a.create("building-templates", `{"name":"Lab","layout":{"walls":null,"floors":[]}}`)
	r := a.must(200, "GET", "/api/v1/building-templates", "")
	if !strings.Contains(r.body, `"name":"`+models.DefaultTemplateName+`"`) || !strings.Contains(r.body, `"name":"Lab"`) {
		t.Errorf("list = %s", r.body)
	}
	a.must(409, "POST", "/api/v1/building-templates", `{"name":"Lab","layout":{}}`)
	a.must(400, "POST", "/api/v1/building-templates", `{"name":"Typo","layout":{"florrs":[]}}`)
	a.must(422, "POST", "/api/v1/building-templates", `{"name":" ","layout":{}}`)
	a.must(204, "DELETE", fmt.Sprint("/api/v1/building-templates/", lab), "")
	a.must(404, "GET", fmt.Sprint("/api/v1/building-templates/", lab), "")

	// The seeded one is never deleted; the flag is the server's, both ways.
	def := "/api/v1/building-templates/1"
	if r := a.must(409, "DELETE", def, ""); !strings.Contains(r.body, "is the seeded default") {
		t.Errorf("delete seeded = %s", r.body)
	}
	if r := a.must(200, "PUT", def, `{"name":"Renamed default","layout":{},"seeded":false}`); r.json["seeded"] != true {
		t.Errorf("seeded flag cleared by a PUT: %s", r.body)
	}
	a.must(409, "DELETE", def, "")
	fake := a.create("building-templates", `{"name":"Fake","layout":{},"seeded":true}`)
	a.must(204, "DELETE", fmt.Sprint("/api/v1/building-templates/", fake), "")
	if seeded, err := models.SeedTemplates(a.gdb); seeded || err != nil { // renamed, still flagged: nothing to do
		t.Errorf("seed after a rename = %v, %v", seeded, err)
	}
}

// TestSeedTemplatesBackfill: an install from before the seeded flag gets its
// default flagged, or, when it deleted it since, a new one.
func TestSeedTemplatesBackfill(t *testing.T) {
	a := newAPI(t)
	old := models.DefaultTemplate() // as stored before the flag
	a.gdb.Create(&old)
	a.create("building-templates", `{"name":"Lab","layout":{}}`)
	if seeded, err := models.SeedTemplates(a.gdb); seeded || err != nil {
		t.Fatalf("backfill = %v, %v; want the old default flagged, nothing seeded", seeded, err)
	}
	a.must(409, "DELETE", fmt.Sprint("/api/v1/building-templates/", old.ID), "")

	b := newAPI(t)
	b.create("building-templates", `{"name":"Lab","layout":{}}`) // the old default deleted long ago
	if seeded, err := models.SeedTemplates(b.gdb); !seeded || err != nil {
		t.Fatalf("no default left = %v, %v; want one seeded", seeded, err)
	}
	if n := b.count(&models.BuildingTemplate{}, "seeded"); n != 1 {
		t.Errorf("%d seeded templates, want 1", n)
	}
}

// TestApplyDefaultTemplate: the default template builds its whole subtree in
// one go, racks and power-supplies internal, with no project to pick
// (SPEC §15); a refusal anywhere creates nothing.
func TestApplyDefaultTemplate(t *testing.T) {
	a := newAPI(t)
	if _, err := models.SeedTemplates(a.gdb); err != nil {
		t.Fatal(err)
	}
	p := a.create("projects", `{"project_code":"P","project_name":"Lab","color":"red"}`)
	apply := "/api/v1/building-templates/1/apply"

	a.must(400, "POST", apply, fmt.Sprintf(`{"name":"B1","project_id":%d}`, p)) // no project to pick any more
	se := a.user("se@example.com", models.RoleTech, map[uint]string{uint(p): models.RoleSystemEngineer})
	if r := a.asUser(se, 403, "POST", apply, `{"name":"B1"}`); !strings.Contains(r.body, `building: forbidden: only an admin may create a building`) {
		t.Errorf("non-admin = %s", r.body)
	}
	if n := a.count(&models.Building{}, "1 = 1"); n != 0 {
		t.Fatalf("refused applies left %d buildings behind", n)
	}
	a.must(404, "POST", "/api/v1/building-templates/9/apply", `{"name":"B1"}`)

	r := a.must(201, "POST", apply, `{"name":"B1"}`)
	walls := r.json["walls"].([]any)
	first := walls[0].(map[string]any)
	if r.json["name"] != "B1" || len(walls) != 5 || first["x"] != float64(0) || first["y"] != float64(0) {
		t.Errorf("building = %s", r.body)
	}
	for m, want := range map[any]int64{&models.Floor{}: 2, &models.Room{}: 1, &models.StockArea{}: 1, &models.Table{}: 2,
		&models.RackSpace{}: 4, &models.Rack{}: 4, &models.PowerSupply{}: 4, &models.PowerSocket{}: 0} {
		if n := a.count(m, "1 = 1"); n != want {
			t.Errorf("%T: %d rows, want %d", m, n, want)
		}
	}
	var racks []models.Rack
	a.gdb.Find(&racks)
	for _, rk := range racks {
		if rk.ProjectID != nil || rk.ParentType != models.KindRackSpace || rk.Height != 42 || rk.Shape != "4-posts" {
			t.Errorf("rack = %+v", rk)
		}
	}
	for _, k := range []models.Kind{models.KindRack, models.KindPowerSupply} {
		if n := a.count(&models.Tag{}, "kind = ? AND tag = ?", k, models.TagInternal); n != 4 {
			t.Errorf("%d %ss tagged internal, want 4", n, k)
		}
	}
	var pdus []models.PowerSupply
	a.gdb.Find(&pdus)
	for _, s := range pdus {
		if s.ProjectID != nil || s.ParentType != models.KindRack || *s.MountMode != models.Mount0U {
			t.Errorf("power-supply = %+v", s)
		}
	}
	a.must(201, "POST", apply, `{"name":"B2"}`) // applies again, a second copy

	// A rack name prefix tells the copies' racks apart.
	r = a.must(201, "POST", apply, `{"name":"B3","rack_prefix":"PAR-"}`)
	var names []string
	a.gdb.Model(&models.Rack{}).Where("name LIKE ?", "PAR-%").Order("id").Pluck("name", &names)
	if len(names) != 4 || names[0] != "PAR-"+racks[0].Name {
		t.Errorf("prefixed racks = %q", names)
	}
}

// TestApplyTemplateChecks: applying creates a building, so it takes an admin even with no rack; an empty
// rack-space stays empty; an entity the plain POST would refuse fails the whole apply, named.
func TestApplyTemplateChecks(t *testing.T) {
	a := newAPI(t)
	tech := a.user("tech@example.com", models.RoleTech, nil)
	room := func(rackSpaces string) string {
		return `{"name":"R","corners":[{"x":0,"y":0},{"x":1000,"y":0},{"x":1000,"y":1000},{"x":0,"y":1000}],"rack_spaces":[` + rackSpaces + `]}`
	}
	plain := a.create("building-templates", `{"name":"plain","layout":{"floors":[{"name":"F","stock_areas":[{"name":"hall","corners":null}],"rooms":[`+room(`{"name":"RS","x":100,"y":100,"orientation":90}`)+`]}]}}`)
	a.asUser(tech, 403, "POST", fmt.Sprintf("/api/v1/building-templates/%d/apply", plain), `{"name":"Annex"}`)
	r := a.must(201, "POST", fmt.Sprintf("/api/v1/building-templates/%d/apply", plain), `{"name":"Annex"}`)
	a.must(409, "POST", fmt.Sprintf("/api/v1/building-templates/%d/apply", plain), `{"name":" annex "}`) // names are unique
	var rs models.RackSpace
	a.gdb.First(&rs)
	if r.json["walls"] != nil || rs.Orientation != 90 || *rs.X != 100 || a.count(&models.Rack{}, "1 = 1") != 0 {
		t.Errorf("plain apply: %s, %+v", r.body, rs)
	}
	if n := a.count(&models.StockArea{}, "parent_type = ? AND name = ?", models.KindFloor, "hall"); n != 1 {
		t.Errorf("%d stock-areas on the floor, want 1", n)
	}

	bad := `{"name":"bad","layout":{"floors":[{"name":"F","rooms":[` + room(`{"name":"RS","rack":{"name":"Huge","height":99,"shape":"4-posts"}}`) + `]}]}}`
	before := a.count(&models.Building{}, "1 = 1")
	if r := a.must(422, "POST", "/api/v1/building-templates", bad); !strings.Contains(r.body, "rack Huge: invalid: height must be between 6 and 48") {
		t.Errorf("bad rack = %s", r.body)
	}
	a.asUser(tech, 422, "POST", "/api/v1/building-templates", bad)
	a.asUser(tech, 422, "PUT", fmt.Sprintf("/api/v1/building-templates/%d", plain), bad)
	if n := a.count(&models.BuildingTemplate{}, "1 = 1"); n != 1 {
		t.Errorf("checks left %d templates, want 1", n)
	}
	if n := a.count(&models.Building{}, "1 = 1"); n != before {
		t.Errorf("validation changed the building count: got %d, want %d", n, before)
	}
	if n := a.count(&models.RackSpace{}, "1 = 1"); n != 1 {
		t.Errorf("validation left %d rack-spaces, want 1", n)
	}
	path := fmt.Sprintf("/api/v1/building-templates/%d/apply", plain)
	a.must(422, "POST", path, `{"name":""}`)
	a.must(400, "POST", path, `{"name":"X","owner":1}`)
}

// TestApplyTemplatePolygons: a room and a table grown past 4 corners come out of an apply
// with every point, in order.
func TestApplyTemplatePolygons(t *testing.T) {
	a := newAPI(t)
	pent := `[{"x":0,"y":0},{"x":2000,"y":0},{"x":3000,"y":1000},{"x":2000,"y":2000},{"x":0,"y":2000}]`
	hex := `[{"x":100,"y":100},{"x":500,"y":100},{"x":700,"y":300},{"x":500,"y":500},{"x":100,"y":500},{"x":0,"y":300}]`
	id := a.create("building-templates", `{"name":"poly","layout":{"floors":[{"name":"F","rooms":[{"name":"R","corners":`+pent+`,"tables":[{"name":"T","corners":`+hex+`}]}]}]}}`)
	a.must(201, "POST", fmt.Sprintf("/api/v1/building-templates/%d/apply", id), `{"name":"B"}`)
	var room models.Room
	var table models.Table
	a.gdb.First(&room)
	a.gdb.First(&table)
	if len(room.Corners) != 5 || room.Corners[2] != (models.Point{X: 3000, Y: 1000}) || len(table.Corners) != 6 || table.Corners[5] != (models.Point{X: 0, Y: 300}) {
		t.Errorf("room %v, table %v", room.Corners, table.Corners)
	}
}

// TestTemplateCreator: a new template is stamped with its creator's email and
// a creation time, whatever the body says, kept by a PUT, and named by the
// creator's label (display name, else email); the seeded one has no creator.
func TestTemplateCreator(t *testing.T) {
	a := newAPI(t)
	if _, err := models.SeedTemplates(a.gdb); err != nil {
		t.Fatal(err)
	}
	tech := a.session("tech@example.com", models.RoleTech)
	r := a.as(tech, "POST", "/api/v1/building-templates", `{"name":"Lab","layout":{},"created_by":"forged@example.com","created_at":"2001-01-01T00:00:00Z"}`)
	if r.code != 201 || r.json["created_by"] != "tech@example.com" || r.json["created_by_name"] != "tech@example.com" {
		t.Fatalf("create = %d %s", r.code, r.body)
	}
	id, at := int(r.json["id"].(float64)), r.json["created_at"].(string)
	if strings.HasPrefix(at, "2001") || strings.HasPrefix(at, "0001") {
		t.Errorf("created_at = %s, want now", at)
	}
	path := fmt.Sprint("/api/v1/building-templates/", id)
	if r := a.must(200, "PUT", path, `{"name":"Lab 2","layout":{},"created_by":"x@example.com","created_at":"2001-01-01T00:00:00Z"}`); r.json["created_by"] != "tech@example.com" || r.json["created_at"] != at {
		t.Errorf("PUT changed the creator: %s", r.body)
	}
	a.gdb.Model(&models.Account{}).Where("email = ?", "tech@example.com").Update("display_name", "Tech One")
	if r := a.must(200, "GET", path, ""); r.json["created_by_name"] != "Tech One" {
		t.Errorf("named %v, want the display name", r.json["created_by_name"])
	}
	if r := a.must(200, "GET", "/api/v1/building-templates/1", ""); r.json["created_by"] != "" || r.json["created_by_name"] != "" {
		t.Errorf("seeded creator = %s", r.body)
	}
	a.gdb.Exec("DELETE FROM accounts WHERE email = ?", "tech@example.com") // as before an account with history was kept
	if r := a.must(200, "GET", path, ""); r.json["created_by_name"] != "tech@example.com" {
		t.Errorf("creator gone: named %v, want the stored email", r.json["created_by_name"])
	}
}

// TestTemplateCreatorUpgrade: AutoMigrate adds the creator columns to a table
// from before them that already holds a template, which then lists.
func TestTemplateCreatorUpgrade(t *testing.T) {
	a := newAPI(t)
	m := a.gdb.Migrator()
	for _, col := range []string{"CreatedBy", "CreatedAt"} {
		if err := m.DropColumn(&models.BuildingTemplate{}, col); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.gdb.Exec(`INSERT INTO building_templates (name, layout, seeded) VALUES ('Old', '{}', false)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.gdb.AutoMigrate(&models.BuildingTemplate{}); err != nil {
		t.Fatal(err)
	}
	if r := a.must(200, "GET", "/api/v1/building-templates", ""); !strings.Contains(r.body, `"name":"Old"`) || !strings.Contains(r.body, `"created_by":""`) {
		t.Errorf("list = %s", r.body)
	}
}

func TestTemplateRejectsOverlappingPowerSupplies(t *testing.T) {
	a := newAPI(t)
	layout := models.DefaultTemplate().Layout
	rack := layout.Floors[0].Rooms[0].RackSpaces[0].Rack
	pdu := rack.PowerSupplies[0]
	mode, u := models.MountRackU, 2.0
	pdu.MountMode, pdu.UPosition = &mode, &u
	twin := pdu
	twin.Name = "Clashing PDU"
	rack.PowerSupplies = []models.TemplatePowerSupply{pdu, twin}
	body, err := json.Marshal(models.BuildingTemplate{Name: "Conflict", Layout: layout})
	if err != nil {
		t.Fatal(err)
	}
	if r := a.must(409, "POST", "/api/v1/building-templates", string(body)); !strings.Contains(r.body, "power-supply Clashing PDU") || !strings.Contains(r.body, "overlap") {
		t.Errorf("overlap = %s", r.body)
	}
	if n := a.count(&models.BuildingTemplate{}, "1 = 1"); n != 0 {
		t.Errorf("invalid import saved %d templates", n)
	}
	if n := a.count(&models.PowerSupply{}, "1 = 1"); n != 0 {
		t.Errorf("invalid import left %d power-supplies", n)
	}
}

func TestTemplateNameValidation(t *testing.T) {
	a := newAPI(t)
	body := func(name string) string {
		return fmt.Sprintf(`{"name":%q,"layout":{}}`, name)
	}
	template := a.must(201, "POST", "/api/v1/building-templates", body("  Example plan  "))
	if template.json["name"] != "Example plan" {
		t.Fatalf("name = %v", template.json["name"])
	}
	path := fmt.Sprintf("/api/v1/building-templates/%v", template.json["id"])
	boundary := strings.Repeat("é", 80)
	a.must(422, "PUT", path, body(boundary+"x"))
	if updated := a.must(200, "PUT", path, body(" "+boundary+" ")); updated.json["name"] != boundary {
		t.Fatalf("name = %v", updated.json["name"])
	}
	a.must(422, "POST", "/api/v1/building-templates", body("   "))
}

func TestTemplateLayoutRoundTrip(t *testing.T) {
	a := newAPI(t)
	if _, err := models.SeedTemplates(a.gdb); err != nil {
		t.Fatal(err)
	}
	read := func(id int) string {
		var row struct{ Layout json.RawMessage }
		if err := json.Unmarshal([]byte(a.must(200, "GET", fmt.Sprint("/api/v1/building-templates/", id), "").body), &row); err != nil {
			t.Fatal(err)
		}
		return string(row.Layout)
	}
	seed := read(1)
	layout := seed
	// Save, Duplicate and Import all POST a name and a layout.
	for _, name := range []string{"Saved", "Duplicate", "Imported"} {
		id := a.create("building-templates", fmt.Sprintf(`{"name":%q,"layout":%s}`, name, layout))
		layout = read(id)
		if layout != seed {
			t.Fatalf("%s changed layout: %s", name, layout)
		}
	}
	for _, name := range []string{"First", "Second"} {
		r := a.must(201, "POST", "/api/v1/building-templates/2/apply", fmt.Sprintf(`{"name":%q}`, name))
		var room models.Room
		if err := a.gdb.Joins("JOIN floors ON floors.id = rooms.floor_id").Where("floors.building_id = ?", r.json["id"]).First(&room).Error; err != nil {
			t.Fatal(err)
		}
		if room.Corners[0] != (models.Point{X: 500, Y: 500}) || read(2) != seed || read(1) != seed {
			t.Fatal("apply changed wall-to-room offset or source")
		}
	}
}
