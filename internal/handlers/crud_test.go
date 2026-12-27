package handlers

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/db"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

type api struct {
	t     *testing.T
	h     http.Handler
	gdb   *gorm.DB
	mail  *fakeMailer
	token string // session of the default admin, sent by do and must
}

// newAPI serves the full API, session middleware included, on an in-memory
// database holding one admin account whose session do and must use.
func newAPI(t *testing.T) *api {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open("file::memory:?_pragma=foreign_keys(1)"),
		&gorm.Config{Logger: logger.Discard, TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.SetMaxOpenConns(1) // every connection to :memory: is a separate database
	if err := gdb.AutoMigrate(models.Tables()...); err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateBuildingNames(gdb); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	m := &fakeMailer{}
	API(mux, gdb, m)
	a := &api{t: t, h: RequireSession(gdb, mux), gdb: gdb, mail: m}
	a.token = a.session("admin@example.com", models.RoleAdmin)
	return a
}

// session creates an account with role and returns a live session token for it.
func (a *api) session(email, role string) string {
	a.t.Helper()
	acc := &models.Account{Email: email, GlobalRole: role}
	if err := a.gdb.Create(acc).Error; err != nil {
		a.t.Fatal(err)
	}
	raw, hash := newToken()
	s := &models.Session{TokenHash: hash, AccountID: acc.ID, ExpiresAt: time.Now().Add(time.Hour)}
	if err := a.gdb.Create(s).Error; err != nil {
		a.t.Fatal(err)
	}
	return raw
}

type fakeMailer struct {
	to, bodies []string
	err        error
}

func (f *fakeMailer) Send(_ context.Context, to, _, body string) error {
	if f.err != nil {
		return f.err
	}
	f.to, f.bodies = append(f.to, to), append(f.bodies, body)
	return nil
}

type response struct {
	code   int
	body   string
	json   map[string]any
	header http.Header
}

func (a *api) do(method, path, body string) response {
	a.t.Helper()
	return a.as(a.token, method, path, body)
}

// as performs the request with the session token (none when empty).
func (a *api) as(token, method, path, body string) response {
	a.t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Origin", "http://example.com")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	a.h.ServeHTTP(rec, req)
	r := response{code: rec.Code, body: rec.Body.String(), header: rec.Header()}
	_ = json.Unmarshal(rec.Body.Bytes(), &r.json)
	return r
}

// relate writes relation tag on (k, id) as approving a request does: the only
// writer there is (SPEC §6).
func (a *api) relate(k models.Kind, id int, tag string) {
	a.t.Helper()
	if err := models.AddRelation(a.gdb, k, uint(id), tag); err != nil {
		a.t.Fatal(err)
	}
}

// must performs the request and fails the test unless it returns code.
func (a *api) must(code int, method, path, body string) response {
	a.t.Helper()
	r := a.do(method, path, body)
	if r.code != code {
		a.t.Fatalf("%s %s %s: got %d %s, want %d", method, path, body, r.code, r.body, code)
	}
	return r
}

// create POSTs body and returns the new id.
func (a *api) create(path, body string) int {
	a.t.Helper()
	return int(a.must(http.StatusCreated, "POST", "/api/v1/"+path, body).json["id"].(float64))
}

func TestCRUDLifecycle(t *testing.T) {
	a := newAPI(t)
	if r := a.must(200, "GET", "/api/v1/buildings", ""); r.body != "[]\n" {
		t.Errorf("empty list = %q, want []", r.body)
	}

	r := a.must(201, "POST", "/api/v1/buildings", `{"id":42,"name":"HQ"}`)
	if r.body != `{"id":1,"name":"HQ","tags":[],"walls":null}`+"\n" {
		t.Errorf("create body = %q (client id must be ignored)", r.body)
	}
	if ct := a.do("GET", "/api/v1/buildings/1", "").code; ct != 200 {
		t.Errorf("get = %d", ct)
	}
	a.create("buildings", `{"name":"Annex"}`)
	if r := a.must(200, "GET", "/api/v1/buildings", ""); r.body != `[{"id":1,"name":"HQ","tags":[],"walls":null},{"id":2,"name":"Annex","tags":[],"walls":null}]`+"\n" {
		t.Errorf("list = %q", r.body)
	}

	r = a.must(200, "PUT", "/api/v1/buildings/1", `{"id":99,"name":"Head office"}`)
	if r.body != `{"id":1,"name":"Head office","tags":[],"walls":null}`+"\n" {
		t.Errorf("update body = %q (path id must win)", r.body)
	}
	if r := a.must(200, "GET", "/api/v1/buildings/1", ""); r.json["name"] != "Head office" {
		t.Errorf("update not persisted: %s", r.body)
	}

	del := a.must(204, "DELETE", "/api/v1/buildings/1", "")
	if del.body != "" {
		t.Errorf("delete body = %q, want empty", del.body)
	}
	a.must(404, "GET", "/api/v1/buildings/1", "")
	a.must(404, "PUT", "/api/v1/buildings/1", `{"name":"x"}`)
	a.must(404, "DELETE", "/api/v1/buildings/1", "")
	if n := len(a.must(200, "GET", "/api/v1/buildings", "").body); n == 0 {
		t.Error("list after delete is empty body")
	}
}

func TestRequestErrors(t *testing.T) {
	a := newAPI(t)
	a.create("buildings", `{"name":"HQ"}`)
	tests := []struct {
		method, path, body string
		code               int
	}{
		{"POST", "/api/v1/buildings", `{"name":`, 400},
		{"POST", "/api/v1/buildings", `{"name":"x","colour":"red"}`, 400},
		{"POST", "/api/v1/buildings", `{"name":" "}`, 422},
		{"POST", "/api/v1/buildings", `{"name":"x","project_id":null}`, 422}, // a container has no project, not even a null one
		{"PUT", "/api/v1/buildings/1", `{"name":"x","project_id":1}`, 422},
		{"GET", "/api/v1/buildings/abc", "", 400},
		{"GET", "/api/v1/buildings/-1", "", 400},
		{"PUT", "/api/v1/buildings/abc", `{"name":"x"}`, 400},
		{"PUT", "/api/v1/buildings/1", `not json`, 400},
		{"PUT", "/api/v1/buildings/1", `{"name":""}`, 422},
		{"DELETE", "/api/v1/buildings/abc", "", 400},
		{"GET", "/api/v1/buildings/2", "", 404},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.method, " ", tt.path, " ", tt.body), func(t *testing.T) {
			r := a.do(tt.method, tt.path, tt.body)
			if r.code != tt.code {
				t.Errorf("code = %d %s, want %d", r.code, r.body, tt.code)
			}
			if msg, _ := r.json["error"].(string); msg == "" {
				t.Errorf("body = %q, want an error message", r.body)
			}
		})
	}
	if r := a.must(200, "GET", "/api/v1/buildings/1", ""); r.json["name"] != "HQ" {
		t.Errorf("failed updates changed the row: %s", r.body)
	}
}

func TestContainerChain(t *testing.T) {
	a := newAPI(t)
	b := a.create("buildings", `{"name":"HQ"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"F1","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"R1","floor_id":%d}`, f))
	for _, p := range []string{"rack-spaces", "tables"} {
		a.create(p, fmt.Sprintf(`{"name":"x","room_id":%d}`, room))
	}
	// A stock-area sits in a room, or directly on a floor (SPEC §3), nowhere else.
	a.create("stock-areas", fmt.Sprintf(`{"name":"x","parent_type":"room","parent_id":%d}`, room))
	hall := a.create("stock-areas", fmt.Sprintf(`{"name":"hallway","parent_type":"floor","parent_id":%d}`, f))
	a.create("power-sockets", fmt.Sprintf(`{"name":"S1","room_id":%d,"type":"IEC 60320 C13"}`, room))

	r := a.must(200, "GET", fmt.Sprintf("/api/v1/rooms/%d", room), "")
	if r.json["floor_id"] != float64(f) {
		t.Errorf("room = %s, want floor_id %d", r.body, f)
	}

	for _, tt := range []struct{ path, body string }{
		{"floors", `{"name":"F2","building_id":99}`},
		{"floors", `{"name":"F2"}`},
		{"rooms", `{"name":"R2","floor_id":99}`},
		{"rack-spaces", `{"name":"x","room_id":99}`},
		{"stock-areas", `{"name":"x","parent_type":"floor","parent_id":99}`},
		{"stock-areas", fmt.Sprintf(`{"name":"x","parent_type":"building","parent_id":%d}`, b)},
		{"power-sockets", fmt.Sprintf(`{"name":"S","room_id":%d,"type":"USB-C"}`, room)},
	} {
		if r := a.do("POST", "/api/v1/"+tt.path, tt.body); r.code != 422 {
			t.Errorf("POST %s %s = %d %s, want 422", tt.path, tt.body, r.code, r.body)
		}
	}
	a.must(400, "POST", "/api/v1/stock-areas", fmt.Sprintf(`{"name":"x","room_id":%d}`, room)) // the old field is gone
	// Moving a floor under a missing building is rejected too.
	a.must(422, "PUT", fmt.Sprintf("/api/v1/floors/%d", f), `{"name":"F1","building_id":99}`)

	// Containers with content cannot be deleted; empty ones can.
	tech := a.user("tech@example.com", models.RoleTech, nil)
	if r := a.asUser(tech, 403, "DELETE", fmt.Sprintf("/api/v1/buildings/%d", b), ""); r.json["error"] != `forbidden: ask an admin to delete building "HQ"` {
		t.Errorf("container delete permission refusal = %s", r.body)
	}
	a.must(409, "DELETE", fmt.Sprintf("/api/v1/buildings/%d", b), "")
	a.must(409, "DELETE", fmt.Sprintf("/api/v1/floors/%d", f), "")
	r = a.must(409, "DELETE", fmt.Sprintf("/api/v1/rooms/%d", room), "")
	if !strings.Contains(r.json["error"].(string), `room "R1" still contains`) ||
		!strings.Contains(r.json["error"].(string), "Move or delete its contents first") {
		t.Errorf("conflict body = %s", r.body)
	}
	if got, _ := json.Marshal(r.json["blockers"]); string(got) != `[{"id":1,"kind":"rack-space","name":"x"},{"id":1,"kind":"table","name":"x"},{"id":1,"kind":"stock-area","name":"x"},{"id":1,"kind":"power-socket","name":"S1"}]` {
		t.Errorf("room blockers = %s, want only its direct contents with names and IDs", got)
	}
	for _, p := range []string{"rack-spaces/1", "tables/1", "stock-areas/1", "power-sockets/1"} {
		a.must(204, "DELETE", "/api/v1/"+p, "")
	}
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/rooms/%d", room), "")
	// The hallway's stock-area still holds the floor.
	if r := a.must(409, "DELETE", fmt.Sprintf("/api/v1/floors/%d", f), ""); !strings.Contains(r.json["error"].(string), `floor "F1" still contains stock-area "hallway"`) {
		t.Errorf("floor with a stock-area on it = %s", r.body)
	}
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/stock-areas/%d", hall), "")
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/floors/%d", f), "")
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/buildings/%d", b), "")
}

// parentOf returns the API path of the container holding the entity whose
// JSON is j, or "" for a top-level entity.
func parentOf(j map[string]any) string {
	plural := map[string]string{
		"building": "buildings", "floor": "floors", "room": "rooms", "rack-space": "rack-spaces",
		"table": "tables", "stock-area": "stock-areas", "power-socket": "power-sockets", "rack": "racks",
	}
	if pt, ok := j["parent_type"].(string); ok {
		return fmt.Sprintf("/api/v1/%s/%v", plural[pt], j["parent_id"])
	}
	for _, k := range []string{"room", "floor", "building"} {
		if id, ok := j[k+"_id"]; ok {
			return fmt.Sprintf("/api/v1/%s/%v", plural[k], id)
		}
	}
	return ""
}

// TestFullChain is the M1 done-when: build building → floor → room →
// rack-space → rack → server over HTTP, then walk the server back up to its
// building by repeated GETs.
func TestFullChain(t *testing.T) {
	a := newAPI(t)
	p := a.create("projects", `{"project_code":"P","project_name":"P","color":"red"}`)
	b := a.create("buildings", `{"name":"HQ"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"F1","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"Lab","floor_id":%d}`, f))
	rs := a.create("rack-spaces", fmt.Sprintf(`{"name":"A1","room_id":%d}`, room))
	rack := a.create("racks", fmt.Sprintf(`{"name":"R1","parent_type":"rack-space","parent_id":%d,"height":42,"shape":"4-posts","project_id":%d}`, rs, p))
	srv := a.create("servers", fmt.Sprintf(`{"name":"web-01","parent_type":"rack","parent_id":%d,"size":2,"depth":"full","u_position":1}`, rack))
	eq := a.create("equipment", fmt.Sprintf(`{"name":"sw-01","parent_type":"rack","parent_id":%d,"size_u":1,"depth":"half","u_position":3,"rail":"front"}`, rack))

	var chain []string
	for path := fmt.Sprintf("/api/v1/servers/%d", srv); path != ""; {
		j := a.must(200, "GET", path, "").json
		chain = append(chain, fmt.Sprint(j["name"]))
		path = parentOf(j)
	}
	if got := strings.Join(chain, " < "); got != "web-01 < R1 < A1 < Lab < F1 < HQ" {
		t.Errorf("chain = %s", got)
	}

	// The other genealogies of SPEC §3.
	table := a.create("tables", fmt.Sprintf(`{"name":"bench","room_id":%d}`, room))
	stock := a.create("stock-areas", fmt.Sprintf(`{"name":"dock","parent_type":"room","parent_id":%d}`, room))
	sock := a.create("power-sockets", fmt.Sprintf(`{"name":"wall-1","room_id":%d,"type":"IEC 60309 32/30 3+E"}`, room))
	a.create("non-rack-equipment", fmt.Sprintf(`{"name":"monitor","parent_type":"table","parent_id":%d,"project_id":%d}`, table, p))
	a.create("power-supplies", fmt.Sprintf(`{"name":"ups","parent_type":"power-socket","parent_id":%d,"size_u":2,"outlet_count":8,"socket_type":"IEC 60320 C13","project_id":%d}`, sock, p))
	a.create("power-supplies", fmt.Sprintf(`{"name":"pdu","parent_type":"rack","parent_id":%d,"outlet_count":24,"socket_type":"IEC 60320 C19","size_u":1,"mount_mode":"0u"}`, rack))
	for path, extra := range map[string]string{
		"racks":              `,"height":12,"shape":"2-posts"`,
		"servers":            `,"size":1,"depth":"half"`,
		"equipment":          `,"size_u":1,"depth":"half"`,
		"non-rack-equipment": ``,
		"power-supplies":     `,"size_u":1,"outlet_count":8,"socket_type":"IEC 60320 C13"`,
	} {
		a.create(path, fmt.Sprintf(`{"name":"boxed","parent_type":"stock-area","parent_id":%d,"project_id":%d%s}`, stock, p, extra))
	}

	// The server inherited the rack's project; it keeps it moved to the stock-area.
	a.must(200, "PUT", fmt.Sprintf("/api/v1/servers/%d", srv), fmt.Sprintf(`{"name":"web-01","parent_type":"stock-area","parent_id":%d,"size":2,"depth":"half","project_id":%d}`, stock, p))
	r := a.must(200, "GET", fmt.Sprintf("/api/v1/servers/%d", srv), "")
	if r.json["parent_type"] != "stock-area" || r.json["depth"] != "half" || r.json["project_id"] != float64(p) {
		t.Errorf("server after move = %s", r.body)
	}

	// Containers with content refuse deletion, whatever kind the content is.
	for _, p := range []string{
		fmt.Sprintf("rack-spaces/%d", rs), fmt.Sprintf("racks/%d", rack), fmt.Sprintf("tables/%d", table),
		fmt.Sprintf("stock-areas/%d", stock), fmt.Sprintf("power-sockets/%d", sock),
	} {
		a.must(409, "DELETE", "/api/v1/"+p, "")
	}
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/equipment/%d", eq), "")
}

func TestInvalidChains(t *testing.T) {
	a := newAPI(t)
	b := a.create("buildings", `{"name":"HQ"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"F1","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"Lab","floor_id":%d}`, f))
	rs := a.create("rack-spaces", fmt.Sprintf(`{"name":"A1","room_id":%d}`, room))
	p := a.create("projects", `{"project_code":"P","project_name":"P","color":"red"}`)
	rack := a.create("racks", fmt.Sprintf(`{"name":"R1","parent_type":"rack-space","parent_id":%d,"height":42,"shape":"2-posts","project_id":%d}`, rs, p))

	srv := func(pt string, id int) string {
		return fmt.Sprintf(`{"name":"s","parent_type":%q,"parent_id":%d,"size":1,"depth":"half","u_position":1,"rail":"front"}`, pt, id)
	}
	for _, tt := range []struct {
		name, path, body string
		code             int
	}{
		{"server in building", "servers", srv("building", b), 422},
		{"server in room", "servers", srv("room", room), 422},
		{"server in rack-space", "servers", srv("rack-space", rs), 422},
		{"server in missing rack", "servers", srv("rack", 99), 422},
		{"server with unknown parent type", "servers", srv("shelf", 1), 422},
		{"server without parent", "servers", `{"name":"s","size":1,"depth":"half"}`, 422},
		{"server 6U", "servers", fmt.Sprintf(`{"name":"s","parent_type":"rack","parent_id":%d,"size":6,"depth":"half","u_position":1,"rail":"front"}`, rack), 422},
		{"rack in room", "racks", fmt.Sprintf(`{"name":"r","parent_type":"room","parent_id":%d,"height":42,"shape":"2-posts"}`, room), 422},
		{"rack 50U", "racks", fmt.Sprintf(`{"name":"r","parent_type":"rack-space","parent_id":%d,"height":50,"shape":"2-posts"}`, rs), 422},
		{"second rack in rack-space", "racks", fmt.Sprintf(`{"name":"r","parent_type":"rack-space","parent_id":%d,"height":42,"shape":"2-posts","project_id":%d}`, rs, p), 409},
		{"non-rack-equipment in rack", "non-rack-equipment", fmt.Sprintf(`{"name":"m","parent_type":"rack","parent_id":%d}`, rack), 422},
		{"power-supply in room", "power-supplies", fmt.Sprintf(`{"name":"p","parent_type":"room","parent_id":%d,"size_u":1,"outlet_count":8,"socket_type":"IEC 60320 C13"}`, room), 422},
		{"equipment in table", "equipment", `{"name":"e","parent_type":"table","parent_id":1,"size_u":1,"depth":"half"}`, 422},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if r := a.do("POST", "/api/v1/"+tt.path, tt.body); r.code != tt.code {
				t.Errorf("code = %d %s, want %d", r.code, r.body, tt.code)
			}
		})
	}
	// Updating a rack in place keeps its own rack-space.
	a.must(200, "PUT", fmt.Sprintf("/api/v1/racks/%d", rack), fmt.Sprintf(`{"name":"R1","parent_type":"rack-space","parent_id":%d,"height":24,"shape":"4-posts","project_id":%d}`, rs, p))
	if r := a.must(200, "GET", "/api/v1/racks", ""); !strings.Contains(r.body, `"height":24`) || strings.Count(r.body, `"id"`) != 1 {
		t.Errorf("racks = %s, want only R1, updated", r.body)
	}
}

func TestProjectTag(t *testing.T) {
	a := newAPI(t)
	r := a.must(201, "POST", "/api/v1/projects", `{"project_code":"P-001","project_name":"Network Ops","color":"red"}`)
	if r.body != `{"id":1,"project_code":"P-001","project_name":"Network Ops","tag":"network_ops","color":"red","closed":false,"tags":[],"delete_blockers":[]}`+"\n" {
		t.Errorf("create = %s", r.body)
	}
	// A tag sent is kept (SPEC §2: the user may override the derived one), normalized.
	if r := a.must(201, "POST", "/api/v1/projects", `{"project_code":"P-002","project_name":"Other","color":"red","tag":"My Own"}`); r.json["tag"] != "my_own" {
		t.Errorf("override = %s", r.body)
	}
	a.must(422, "POST", "/api/v1/projects", `{"project_code":"P-003","project_name":"Bad","color":"red","tag":"a::srv"}`)
	a.must(200, "PUT", "/api/v1/projects/2", `{"project_code":"P-002","project_name":"Other renamed","color":"red","tag":"my_own"}`)
	if r := a.must(200, "GET", "/api/v1/projects/2", ""); r.json["tag"] != "my_own" {
		t.Errorf("override after rename = %s", r.body)
	}
	// Left out, it is derived from the name again.
	r = a.must(200, "PUT", "/api/v1/projects/1", `{"project_code":"P-001","project_name":"Client Rack","color":"red"}`)
	if r.json["tag"] != "client_rack" {
		t.Errorf("update = %s", r.body)
	}
	if r := a.must(200, "GET", "/api/v1/projects/1", ""); r.json["tag"] != "client_rack" {
		t.Errorf("stored tag = %s", r.body)
	}
	a.must(422, "POST", "/api/v1/projects", `{"project_name":"No code","color":"red"}`)
	// A color is required on create, from the fixed set only; it may change afterwards.
	for _, c := range []string{``, `,"color":""`, `,"color":"grey"`, `,"color":"Red"`} {
		a.must(422, "POST", "/api/v1/projects", `{"project_code":"P-2","project_name":"X"`+c+`}`)
	}
	if r := a.must(200, "PUT", "/api/v1/projects/1", `{"project_code":"P-001","project_name":"Client Rack","color":"dark-green"}`); r.json["color"] != "dark-green" {
		t.Errorf("recolor = %s", r.body)
	}
	a.must(422, "PUT", "/api/v1/projects/1", `{"project_code":"P-001","project_name":"Client Rack","color":"black"}`)
	a.must(422, "PUT", "/api/v1/projects/1", `{"project_code":"P-001"}`)
	a.must(204, "DELETE", "/api/v1/projects/1", "")
}

// TestProjectEditCascade: editing a project's code and tag by hand (the Edit
// form) renames the relation tags naming it, ::vm and ::srv alike, and only
// those: they are the only copies of a project tag stored elsewhere. Code and
// name are copied nowhere (everything else holds project_id).
func TestProjectEditCascade(t *testing.T) {
	a := newAPI(t)
	acme := a.create("projects", `{"project_code":"P-1","project_name":"Acme","color":"red"}`)
	a.create("projects", `{"project_code":"P-2","project_name":"Other","color":"pink"}`)
	b := a.create("buildings", `{"name":"HQ"}`)
	fl := a.create("floors", fmt.Sprintf(`{"name":"F1","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"R1","floor_id":%d}`, fl))
	rs := a.create("rack-spaces", fmt.Sprintf(`{"name":"A1","room_id":%d}`, room))
	rack := a.create("racks", fmt.Sprintf(`{"name":"R","parent_type":"rack-space","parent_id":%d,"height":42,"shape":"4-posts","tags":["internal"]}`, rs))
	srv := a.create("servers", fmt.Sprintf(`{"name":"S","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":1,"rail":"front","tags":["internal"]}`, rack))
	a.relate(models.KindRack, rack, "acme::srv")
	a.relate(models.KindRack, rack, "other::srv")
	a.relate(models.KindServer, srv, "acme::vm")

	// Same rules as create: code and name required, no "::" in the tag.
	for _, body := range []string{
		`{"project_code":"","project_name":"Acme","color":"red"}`,
		`{"project_code":"P-1","project_name":" ","color":"red"}`,
		`{"project_code":"P-1","project_name":"Acme","color":"red","tag":"x::srv"}`,
	} {
		a.must(422, "PUT", fmt.Sprint("/api/v1/projects/", acme), body)
	}
	r := a.must(200, "PUT", fmt.Sprint("/api/v1/projects/", acme), `{"project_code":"P-9","project_name":"Acme Corp","color":"red","tag":"Ac Me"}`)
	if r.json["project_code"] != "P-9" || r.json["project_name"] != "Acme Corp" || r.json["tag"] != "ac_me" {
		t.Errorf("edit = %s", r.body)
	}
	get := func(path string) string { return fmt.Sprint(a.must(200, "GET", "/api/v1/"+path, "").json["tags"]) }
	if got := get(fmt.Sprint("racks/", rack)); got != "[ac_me::srv internal other::srv]" {
		t.Errorf("rack tags = %s, want acme's renamed, other's kept", got)
	}
	if got := get(fmt.Sprint("servers/", srv)); got != "[ac_me::vm internal]" {
		t.Errorf("server tags = %s, want acme's renamed", got)
	}
	var n int64
	a.gdb.Model(&models.Tag{}).Where("tag LIKE ?", "acme%").Count(&n)
	if n != 0 {
		t.Errorf("%d tag row(s) still name the old tag acme", n)
	}
	// The tag, now an override, stays put across a later rename.
	r = a.must(200, "PUT", fmt.Sprint("/api/v1/projects/", acme), `{"project_code":"P-9","project_name":"Renamed","color":"red","tag":"ac_me"}`)
	if r.json["tag"] != "ac_me" || get(fmt.Sprint("servers/", srv)) != "[ac_me::vm internal]" {
		t.Errorf("rename after override = %s, server tags %s", r.body, get(fmt.Sprint("servers/", srv)))
	}
}

func TestInternalError(t *testing.T) {
	a := newAPI(t)
	sqlDB, _ := a.gdb.DB()
	sqlDB.Close()
	for _, tt := range []struct{ method, path, body string }{
		{"GET", "/api/v1/buildings", ""},
		{"GET", "/api/v1/buildings/1", ""},
		{"POST", "/api/v1/buildings", `{"name":"HQ"}`},
		{"PUT", "/api/v1/buildings/1", `{"name":"HQ"}`},
		{"DELETE", "/api/v1/buildings/1", ""},
	} {
		r := a.do(tt.method, tt.path, tt.body)
		if r.code != 500 || r.body != `{"error":"internal error"}`+"\n" {
			t.Errorf("%s %s = %d %q, want 500 internal error", tt.method, tt.path, r.code, r.body)
		}
	}
}

func TestErrorStatus(t *testing.T) {
	for err, want := range map[error]int{
		errBadRequest:      400,
		errNotFound:        404,
		models.ErrInvalid:  422,
		models.ErrConflict: 409,
		errUnauthorized:    401,
		errForbidden:       403,

		gorm.ErrDuplicatedKey:      409,
		gorm.ErrForeignKeyViolated: 409,
		errors.New("boom"):         500,
	} {
		if got := errorStatus(fmt.Errorf("wrapped: %w", err)); got != want {
			t.Errorf("errorStatus(%v) = %d, want %d", err, got, want)
		}
	}
}

func TestResponseContentType(t *testing.T) {
	a := newAPI(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/buildings", nil)
	req.Header.Set("Authorization", "Bearer "+a.token)
	a.h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Errorf("code = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
}

// TestSpatialRoundTrip proves the M3 plan fields survive a write and a read
// back, and that clearing them stores null again.
func TestSpatialRoundTrip(t *testing.T) {
	a := newAPI(t)
	walls := `[{"x":0,"y":0},{"x":1000,"y":0},{"x":1500,"y":700}]`
	b := a.create("buildings", `{"name":"HQ","walls":`+walls+`}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"F1","building_id":%d}`, b))
	corners := `[{"x":0,"y":0},{"x":400,"y":0},{"x":450,"y":300},{"x":-20.5,"y":310}]`
	room := a.create("rooms", fmt.Sprintf(`{"name":"R1","floor_id":%d,"corners":%s}`, f, corners))
	tests := []struct{ path, body, want string }{
		{fmt.Sprint("buildings/", b), "", `{"id":1,"name":"HQ","tags":[],"walls":` + walls + `}`},
		{fmt.Sprint("rooms/", room), "", `{"id":1,"name":"R1","tags":[],"corners":` + corners + `,"floor_id":1}`},
		{"tables", `{"name":"T","room_id":1,"corners":` + corners + `}`,
			`{"id":1,"name":"T","tags":[],"room_id":1,"corners":` + corners + `}`},
		{"stock-areas", `{"name":"S","parent_type":"room","parent_id":1}`, `{"id":1,"name":"S","tags":[],"parent_type":"room","parent_id":1,"corners":null}`},
		{"rack-spaces", `{"name":"RS","room_id":1,"x":1200.5,"y":300,"orientation":90}`,
			`{"id":1,"name":"RS","tags":[],"room_id":1,"x":1200.5,"y":300,"orientation":90}`},
		{"rack-spaces", `{"name":"empty","room_id":1}`,
			`{"id":2,"name":"empty","tags":[],"room_id":1,"x":null,"y":null,"orientation":0}`},
		{"power-sockets", `{"name":"P","room_id":1,"type":"IEC 60320 C13","x":0,"y":50}`,
			`{"id":1,"name":"P","tags":[],"room_id":1,"x":0,"y":50,"type":"IEC 60320 C13","shared_socket":false}`},
	}
	for _, tt := range tests {
		path := tt.path
		if tt.body != "" {
			path = fmt.Sprint(tt.path, "/", a.create(tt.path, tt.body))
		}
		if r := a.must(200, "GET", "/api/v1/"+path, ""); r.body != tt.want+"\n" {
			t.Errorf("GET %s = %s, want %s", path, r.body, tt.want)
		}
	}
	r := a.must(200, "PUT", fmt.Sprint("/api/v1/buildings/", b), `{"name":"HQ","walls":null}`)
	if got := a.must(200, "GET", fmt.Sprint("/api/v1/buildings/", b), "").body; got != r.body {
		t.Errorf("cleared walls: got %s, want %s", got, r.body)
	}
	a.must(422, "POST", "/api/v1/rooms", `{"name":"R2","floor_id":1,"corners":[{"x":0,"y":0}]}`)
	a.must(200, "PUT", "/api/v1/buildings/1", `{"name":"HQ","walls":[{"x":0,"y":0},{"x":150,"y":0}]}`)
}

// TestRackMounting is the M4 flow over HTTP: placement rules on create and
// update, the SPEC §7 moves as plain PUTs, and the rack DELETE modes.
func TestRackMounting(t *testing.T) {
	a := newAPI(t)
	b := a.create("buildings", `{"name":"HQ"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"F1","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"Lab","floor_id":%d}`, f))
	rs1 := a.create("rack-spaces", fmt.Sprintf(`{"name":"A1","room_id":%d}`, room))
	rs2 := a.create("rack-spaces", fmt.Sprintf(`{"name":"A2","room_id":%d}`, room))
	rs3 := a.create("rack-spaces", fmt.Sprintf(`{"name":"A3","room_id":%d}`, room))
	stock := a.create("stock-areas", fmt.Sprintf(`{"name":"dock","parent_type":"room","parent_id":%d}`, room))
	sock := a.create("power-sockets", fmt.Sprintf(`{"name":"S1","room_id":%d,"type":"IEC 60320 C13"}`, room))
	p := a.create("projects", `{"project_code":"P","project_name":"P","color":"red"}`)
	rack := func(rs int, shape string) int {
		return a.create("racks", fmt.Sprintf(`{"name":"R","parent_type":"rack-space","parent_id":%d,"height":12,"shape":%q,"project_id":%d}`, rs, shape, p))
	}
	two, four := rack(rs1, "2-posts"), rack(rs2, "4-posts")
	srv := func(rack int, depth, mount string) string {
		return fmt.Sprintf(`{"name":"s","parent_type":"rack","parent_id":%d,"size":2,"depth":%q%s}`, rack, depth, mount)
	}
	psu := func(pt string, id int, mount string) string {
		return fmt.Sprintf(`{"name":"p","parent_type":%q,"parent_id":%d,"size_u":1,"outlet_count":8,"socket_type":"IEC 60320 C13"%s}`, pt, id, mount)
	}

	for _, tt := range []struct {
		name, path, body string
		code             int
		msg              string
	}{
		{"full on 2-posts", "servers", srv(two, "full", `,"u_position":1`), 422, "invalid: a full-depth item needs a 4-posts rack"},
		{"rear on 2-posts", "servers", srv(two, "half", `,"u_position":1,"rail":"rear"`), 422, "no rear rail"},
		{"no u_position", "servers", srv(four, "half", `,"rail":"front"`), 422, "u_position is required"},
		{"above the top", "servers", srv(four, "half", `,"u_position":11.5,"rail":"front"`), 422, "outside the rack"},
		{"full on 4-posts", "servers", srv(four, "full", `,"u_position":1,"rail":"rear"`), 201, ""},
		{"front at U3", "servers", srv(four, "half", `,"u_position":3,"rail":"front"`), 201, ""},
		{"rear at U3, same range", "servers", srv(four, "half", `,"u_position":3,"rail":"rear"`), 201, ""},
		{"front overlapping U3", "servers", srv(four, "half", `,"u_position":4.5,"rail":"front"`), 409, `conflict: U4.5–U6 overlaps server "s" in rack "R". Try U5 on the front rail`},
		{"rack-u psu", "power-supplies", psu("rack", four, `,"mount_mode":"rack-u","u_position":5`), 201, ""},
		{"rack-u psu over it", "power-supplies", psu("rack", four, `,"mount_mode":"rack-u","u_position":5.5`), 409, "overlaps power-supply"},
		{"0u psu on 2-posts", "power-supplies", psu("rack", two, `,"mount_mode":"0u","u_position":5`), 201, ""},
		{"psu without mount_mode", "power-supplies", psu("rack", two, ""), 422, "mount_mode is required"},
		{"equipment needs size_u", "equipment", fmt.Sprintf(`{"name":"e","parent_type":"rack","parent_id":%d,"depth":"half","u_position":9,"rail":"front"}`, four), 422, "size_u"},
		{"equipment 3U", "equipment", fmt.Sprintf(`{"name":"e","parent_type":"rack","parent_id":%d,"size_u":3,"depth":"half","u_position":9,"rail":"front"}`, four), 201, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := a.do("POST", "/api/v1/"+tt.path, tt.body)
			if msg, _ := r.json["error"].(string); r.code != tt.code || !strings.Contains(msg, tt.msg) {
				t.Errorf("code = %d %s, want %d %q", r.code, r.body, tt.code, tt.msg)
			}
		})
	}
	get := func(path string) string { return a.must(200, "GET", "/api/v1/"+path, "").body }
	if got := get("power-supplies/2"); !strings.Contains(got, `"mount_mode":"0u","u_position":null`) {
		t.Errorf("0u psu = %s, want its u_position dropped", got)
	}
	if got := get("servers/1"); !strings.Contains(got, `"u_position":1,"rail":null`) {
		t.Errorf("full server = %s, want its rail dropped", got)
	}

	// Moves are PUTs. Within the rack: a server may move over its own old range.
	a.must(200, "PUT", "/api/v1/servers/2", srv(four, "half", `,"u_position":3.5,"rail":"front"`))
	a.must(409, "PUT", "/api/v1/servers/2", srv(four, "half", `,"u_position":1,"rail":"front"`))
	// Item to another rack, then to a stock-area: the mount is dropped.
	// Left out on a move to another rack, the project is cleared, not inherited.
	a.must(422, "PUT", "/api/v1/servers/2", srv(two, "half", `,"u_position":1,"rail":"front"`))
	a.must(200, "PUT", "/api/v1/servers/2", srv(two, "half", fmt.Sprintf(`,"u_position":1,"rail":"front","project_id":%d`, p)))
	r := a.must(200, "PUT", "/api/v1/servers/2", fmt.Sprintf(`{"name":"s","parent_type":"stock-area","parent_id":%d,"size":2,"depth":"half","u_position":1,"rail":"front","project_id":%d}`, stock, p))
	if !strings.Contains(r.body, `"u_position":null,"rail":null`) || get("servers/2") != r.body {
		t.Errorf("server in stock = %s, want unmounted", r.body)
	}
	// Power-supply to a power-socket: also unmounted.
	r = a.must(200, "PUT", "/api/v1/power-supplies/1", psu("power-socket", sock, fmt.Sprintf(`,"mount_mode":"rack-u","u_position":5,"project_id":%d`, p)))
	if !strings.Contains(r.body, `"mount_mode":null,"u_position":null`) {
		t.Errorf("psu on socket = %s, want unmounted", r.body)
	}
	// Rack to another rack-space, with its contents.
	a.must(409, "PUT", fmt.Sprintf("/api/v1/racks/%d", four), fmt.Sprintf(`{"name":"R","parent_type":"rack-space","parent_id":%d,"height":12,"shape":"4-posts","project_id":%d}`, rs1, p))
	a.must(200, "PUT", fmt.Sprintf("/api/v1/racks/%d", four), fmt.Sprintf(`{"name":"R","parent_type":"rack-space","parent_id":%d,"height":12,"shape":"4-posts","project_id":%d}`, rs3, p))
	// A rack change must still fit its contents (equipment at U9-U11).
	a.must(409, "PUT", fmt.Sprintf("/api/v1/racks/%d", four), fmt.Sprintf(`{"name":"R","parent_type":"rack-space","parent_id":%d,"height":10,"shape":"4-posts","project_id":%d}`, rs3, p))

	// Rack DELETE modes.
	del := func(code int, rack int, query string) response {
		return a.must(code, "DELETE", fmt.Sprintf("/api/v1/racks/%d%s", rack, query), "")
	}
	del(409, four, "")
	del(400, four, "?cascade=yes")
	del(400, four, "?to_stock_area=x")
	del(400, four, "?to_stock_area=9223372036854775808")
	del(400, four, fmt.Sprintf("?to_stock_area=%d&cascade=true", stock))
	del(422, four, "?to_stock_area=99")
	// MaxInt64 is a well-formed id on 64-bit (stock-area absent), out of range on 32-bit.
	maxCode, maxInvalid := 422, false
	if strconv.IntSize == 32 {
		maxCode, maxInvalid = 400, true
	}
	if msg, _ := del(maxCode, four, "?to_stock_area=9223372036854775807").json["error"].(string); strings.Contains(msg, "invalid to_stock_area") != maxInvalid {
		t.Errorf("MaxInt64 to_stock_area error = %q, want invalid=%v", msg, maxInvalid)
	}
	if got := get(fmt.Sprintf("racks/%d", four)); !strings.Contains(got, `"id":2`) {
		t.Errorf("rejected deletes must keep the rack: %s", got)
	}
	del(204, four, fmt.Sprintf("?to_stock_area=%d", stock))
	a.must(404, "GET", fmt.Sprintf("/api/v1/racks/%d", four), "")
	for _, path := range []string{"servers/1", "servers/3", "equipment/1"} {
		if got := get(path); !strings.Contains(got, fmt.Sprintf(`"parent_type":"stock-area","parent_id":%d`, stock)) || !strings.Contains(got, `"u_position":null`) {
			t.Errorf("%s after stock-area delete = %s", path, got)
		}
	}
	del(204, two, "?cascade=true")
	a.must(404, "GET", "/api/v1/power-supplies/2", "")
	// An empty rack deletes plainly; the params are ignored by other kinds.
	empty := rack(rs1, "2-posts")
	del(204, empty, "")
	a.must(409, "DELETE", fmt.Sprintf("/api/v1/stock-areas/%d?cascade=true", stock), "")
}

func TestProjectDeletePreflight(t *testing.T) {
	a := newAPI(t)
	makeProject := func(code, name string) int {
		return a.create("projects", fmt.Sprintf(`{"project_code":%q,"project_name":%q,"color":"red"}`, code, name))
	}
	p := makeProject("OR", "Orion")
	free := makeProject("EM", "Empty")
	path := fmt.Sprintf("/api/v1/projects/%d", p)
	duplicate := a.must(409, "POST", "/api/v1/projects", `{"project_code":"OR","project_name":"Lyra","color":"red"}`)
	if got := duplicate.json["error"]; got != `conflict: project code "OR" is already used by project "Orion". Choose another code.` {
		t.Errorf("duplicate code refusal = %q", got)
	}
	duplicate = a.must(409, "PUT", fmt.Sprintf("/api/v1/projects/%d", free), `{"project_code":"EM","project_name":"Orion","color":"red"}`)
	if got := duplicate.json["error"]; got != `conflict: tag "orion" is already used by project "Orion". Choose another tag.` {
		t.Errorf("duplicate tag refusal = %q", got)
	}
	projectID := uint(p)
	pm := a.user("manager@example.com", models.RoleTech, nil)
	stored := []any{
		&models.Rack{Base: models.Base{Name: "North"}, Owned: models.Owned{ProjectID: &projectID}},
		&models.ProjectMembership{AccountID: pm.acc.ID, ProjectID: projectID, Role: models.RoleProjectManager},
		&models.MilestoneEvent{ProjectID: projectID, Name: "Switch-over"},
		&models.Request{ProjectID: projectID, Type: models.RequestRackSpace, Status: models.StatusPending, ItemKind: models.KindRack},
		&models.Report{ProjectID: &projectID, Type: models.ReportProject, CreatedBy: "manager@example.com", PDF: []byte("x")},
		&models.ScheduledReport{ProjectID: &projectID, Cadence: "daily", LastAlerts: 1, CreatedBy: "manager@example.com"},
	}
	for _, row := range stored {
		if err := a.gdb.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	const want = `[{"count":1,"kind":"rack"},{"count":1,"kind":"project-membership"},{"count":1,"kind":"milestone-event"},{"count":1,"kind":"request"},{"count":1,"kind":"report"},{"count":1,"kind":"scheduled-report"}]`
	viewer := a.user("viewer@example.com", models.RoleViewer, nil)
	r := a.asUser(viewer, 200, "GET", path, "")
	if r.json["delete_blockers"] != nil {
		t.Errorf("viewer sees blockers for a project they cannot delete: %s", r.body)
	}
	r = a.asUser(pm, 200, "GET", path, "")
	if got, _ := json.Marshal(r.json["delete_blockers"]); string(got) != want {
		t.Errorf("project manager's GET blockers = %s, want %s", got, want)
	}
	r = a.asUser(pm, 200, "GET", "/api/v1/projects", "")
	if !strings.Contains(r.body, `"project_name":"Empty","tag":"empty","color":"red","closed":false,"tags":[],"delete_blockers":null`) ||
		!strings.Contains(r.body, `{"kind":"scheduled-report","count":1}`) {
		t.Errorf("project manager should see blockers only for their own project: %s", r.body)
	}
	r = a.must(200, "GET", "/api/v1/projects", "")
	if !strings.Contains(r.body, `"project_name":"Empty"`) || !strings.Contains(r.body, `"delete_blockers":[]`) ||
		!strings.Contains(r.body, `{"kind":"milestone-event","count":1}`) {
		t.Errorf("list should report blockers individually for both projects: %s", r.body)
	}
	r = a.must(409, "DELETE", path, "")
	if got, _ := json.Marshal(r.json["delete_blockers"]); string(got) != want {
		t.Errorf("DELETE blockers = %s, want %s", got, want)
	}
	for _, phrase := range []string{"Orion", "1 rack", "1 project membership", "1 milestone event", "1 request", "1 report", "1 scheduled report"} {
		if !strings.Contains(r.json["error"].(string), phrase) {
			t.Errorf("refusal %s should mention %q", r.body, phrase)
		}
	}
	for _, row := range stored {
		if err := a.gdb.Delete(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	a.must(204, "DELETE", path, "")
}

// TestOwnershipAndTags (SPEC §3-4): a project only on an object, mandatory
// but for an internal one; a server mounted with none gets its
// rack's, once, on write.
func TestOwnershipAndTags(t *testing.T) {
	a := newAPI(t)
	acme := a.create("projects", `{"project_code":"P-1","project_name":"Acme","color":"red"}`)
	it := a.create("projects", `{"project_code":"P-2","project_name":"Internal IT","color":"red"}`)
	b := a.create("buildings", `{"name":"HQ"}`)
	fl := a.create("floors", fmt.Sprintf(`{"name":"F1","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"R1","floor_id":%d}`, fl))
	rs := a.create("rack-spaces", fmt.Sprintf(`{"name":"A1","room_id":%d}`, room))
	rackBody := func(extra string) string {
		return fmt.Sprintf(`{"name":"R","parent_type":"rack-space","parent_id":%d,"height":42,"shape":"4-posts"%s}`, rs, extra)
	}
	a.must(422, "POST", "/api/v1/racks", rackBody(""))
	rack := a.create("racks", rackBody(fmt.Sprintf(`,"project_id":%d`, acme)))
	server := func(extra string) string {
		return fmt.Sprintf(`{"name":"S","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":1,"rail":"front"%s}`, rack, extra)
	}
	get := func(path string) response { return a.must(200, "GET", "/api/v1/"+path, "") }

	r := a.must(201, "POST", "/api/v1/servers", server(""))
	srv := int(r.json["id"].(float64))
	if r.json["project_id"] != float64(acme) || get(fmt.Sprint("servers/", srv)).json["project_id"] != float64(acme) {
		t.Errorf("server mounted with no project = %s, want the rack's, stored", r.body)
	}
	if _, ok := r.json["effective_project"]; ok {
		t.Errorf("effective_project still served: %s", r.body)
	}
	r = a.must(200, "PUT", fmt.Sprint("/api/v1/servers/", srv), server(fmt.Sprintf(`,"project_id":%d`, it)))
	if r.json["project_id"] != float64(it) {
		t.Errorf("own project = %s, want %d over the rack's", r.body, it)
	}
	a.must(422, "PUT", fmt.Sprint("/api/v1/servers/", srv), server(`,"project_id":99`))
	a.must(400, "PUT", fmt.Sprint("/api/v1/servers/", srv), server(`,"effective_project":null`))

	// Tags: PUT and POST, with dedupe; left out on PUT = kept. internal and a
	// project of the item's own exclude each other, whichever comes second.
	a.must(422, "PUT", fmt.Sprint("/api/v1/servers/", srv), server(fmt.Sprintf(`,"project_id":%d,"tags":["internal"]`, it)))
	r = a.must(200, "PUT", fmt.Sprint("/api/v1/servers/", srv), server(`,"project_id":null,"tags":["internal","internal"]`))
	if fmt.Sprint(r.json["tags"]) != "[internal]" || r.json["project_id"] != nil {
		t.Errorf("internal server in an owned rack = %s, want no project inherited", r.body)
	}
	a.relate(models.KindServer, srv, "acme::vm")
	if r := a.must(422, "PUT", fmt.Sprint("/api/v1/servers/", srv), server(fmt.Sprintf(`,"project_id":%d`, it))); !strings.Contains(r.body, fmt.Sprintf(`an item tagged \"internal\" belongs to no project: clear project %d or the tag first`, it)) {
		t.Errorf("project on a stored internal server = %s", r.body)
	}
	a.must(200, "PUT", fmt.Sprint("/api/v1/servers/", srv), server(""))
	if got := get(fmt.Sprint("servers/", srv)).json; fmt.Sprint(got["tags"]) != "[acme::vm internal]" || got["project_id"] != nil {
		t.Errorf("after PUT without tags = %v, want internal kept, no project", got)
	}
	for _, tt := range []struct{ path, body string }{
		{fmt.Sprint("racks/", rack), rackBody(`,"project_id":null,"tags":["internal","acme::vm"]`)},
		{fmt.Sprint("racks/", rack), rackBody(`,"project_id":null,"tags":["acme::srv"]`)},
		{fmt.Sprint("racks/", rack), rackBody(`,"project_id":null,"tags":[]`)}, // neither a project nor internal
		{fmt.Sprint("servers/", srv), server(`,"tags":["internal","doesnotexist::vm"]`)},
		{fmt.Sprint("servers/", srv), server(`,"tags":["internal","acme::srv"]`)},
		{fmt.Sprint("servers/", srv), server(`,"tags":["acme::vm"]`)}, // a relation outlives no internal
		{fmt.Sprint("servers/", srv), server(`,"tags":[""]`)},
		{fmt.Sprint("rooms/", room), fmt.Sprintf(`{"name":"R1","floor_id":%d,"tags":["internal"]}`, fl)},
		{fmt.Sprint("rooms/", room), fmt.Sprintf(`{"name":"R1","floor_id":%d,"project_id":%d}`, fl, acme)},
		{fmt.Sprint("projects/", it), `{"project_code":"P-2","project_name":"Internal IT","color":"red","tags":["internal"]}`},
	} {
		if r := a.do("PUT", "/api/v1/"+tt.path, tt.body); r.code != 422 {
			t.Errorf("PUT %s %s = %d %s, want 422", tt.path, tt.body, r.code, r.body)
		}
	}
	if r := a.do("POST", "/api/v1/servers", server(`,"tags":["x::vm"]`)); r.code != 422 {
		t.Errorf("POST bad tag = %d %s, want 422", r.code, r.body)
	}
	srv2 := a.create("servers", strings.Replace(server(fmt.Sprintf(`,"project_id":%d,"tags":["noc"]`, it)), `"u_position":1`, `"u_position":2`, 1))
	a.must(200, "PUT", fmt.Sprint("/api/v1/racks/", rack), rackBody(`,"project_id":null,"tags":["internal"]`))
	a.relate(models.KindRack, rack, "internal_it::srv")
	a.relate(models.KindRack, rack, "acme::srv")
	a.must(200, "PUT", fmt.Sprint("/api/v1/projects/", it), `{"project_code":"P-2","project_name":"Internal IT","color":"red","tags":["noc"]}`)
	a.must(201, "POST", "/api/v1/rooms", fmt.Sprintf(`{"name":"R2","floor_id":%d,"tags":["noc"]}`, fl))

	ids := func(path string) string {
		var list []struct{ ID int }
		json.Unmarshal([]byte(get(path).body), &list)
		return fmt.Sprint(list)
	}
	for path, want := range map[string]string{
		"servers?tag=internal": fmt.Sprintf("[{%d}]", srv),
		"servers?tag=acme::vm": fmt.Sprintf("[{%d}]", srv),
		"servers?tag=noc":      fmt.Sprintf("[{%d}]", srv2),
		"servers?tag=nope":     "[]",
		"racks?tag=internal":   fmt.Sprintf("[{%d}]", rack),
		"racks?tag=acme::srv":  fmt.Sprintf("[{%d}]", rack),
		"rooms?tag=noc":        "[{2}]",
		"projects?tag=noc":     fmt.Sprintf("[{%d}]", it),
		"servers":              fmt.Sprintf("[{%d} {%d}]", srv, srv2),
	} {
		if got := ids(path); got != want {
			t.Errorf("GET %s = %s, want %s", path, got, want)
		}
	}

	// References block a project's deletion; relation tags do not, they follow
	// it: renamed with its tag, dropped with it.
	if err := a.gdb.Exec("DELETE FROM projects WHERE id = ?", it).Error; !errors.Is(err, gorm.ErrForeignKeyViolated) {
		t.Errorf("raw delete of a project set on a server = %v, want the foreign key to refuse it", err)
	}
	a.must(409, "DELETE", fmt.Sprint("/api/v1/projects/", it), "") // set on srv2
	a.must(200, "PUT", fmt.Sprint("/api/v1/projects/", it), `{"project_code":"P-2","project_name":"IT","color":"red"}`)
	if got := fmt.Sprint(get(fmt.Sprint("racks/", rack)).json["tags"]); got != "[acme::srv internal it::srv]" {
		t.Errorf("rack tags after renaming Internal IT to IT = %s", got)
	}
	a.must(204, "DELETE", fmt.Sprint("/api/v1/projects/", acme), "")
	if got := fmt.Sprint(get(fmt.Sprint("racks/", rack)).json["tags"], get(fmt.Sprint("servers/", srv)).json["tags"]); got != "[internal it::srv] [internal]" {
		t.Errorf("rack, server tags after deleting acme = %s", got)
	}

	// Deleting an item drops its tags.
	a.must(204, "DELETE", fmt.Sprint("/api/v1/servers/", srv2), "")
	var n int64
	a.gdb.Model(&models.Tag{}).Where("kind = ? AND item_id = ?", models.KindServer, srv2).Count(&n)
	if n != 0 {
		t.Errorf("deleted server still has %d tag(s)", n)
	}
}

// TestContainersHaveNoProject: a project_id sent to any container is refused
// (422) and nothing is written; GORM has no such column to store it in.
func TestContainersHaveNoProject(t *testing.T) {
	a := newAPI(t)
	p := a.create("projects", `{"project_code":"P","project_name":"P","color":"red"}`)
	b := a.create("buildings", `{"name":"b"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"f","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"r","floor_id":%d}`, f))
	for _, tt := range []struct{ path, body string }{
		{"buildings", `{"name":"x"`},
		{"floors", fmt.Sprintf(`{"name":"x","building_id":%d`, b)},
		{"rooms", fmt.Sprintf(`{"name":"x","floor_id":%d`, f)},
		{"rack-spaces", fmt.Sprintf(`{"name":"x","room_id":%d`, room)},
		{"tables", fmt.Sprintf(`{"name":"x","room_id":%d`, room)},
		{"stock-areas", fmt.Sprintf(`{"name":"x","parent_type":"room","parent_id":%d`, room)},
		{"power-sockets", fmt.Sprintf(`{"name":"x","room_id":%d,"type":"IEC 60320 C13"`, room)},
	} {
		r := a.do("POST", "/api/v1/"+tt.path, fmt.Sprintf(`%s,"project_id":%d}`, tt.body, p))
		kind := strings.TrimSuffix(tt.path, "s")
		if want := fmt.Sprintf(`invalid: a %s never has a project_id`, kind); r.code != 422 || !strings.Contains(r.body, want) {
			t.Errorf("POST %s with a project_id = %d %s, want 422 %q", tt.path, r.code, r.body, want)
		}
		if n := strings.Count(a.must(200, "GET", "/api/v1/"+tt.path, "").body, `"id"`); n != map[string]int{"buildings": 1, "floors": 1, "rooms": 1}[tt.path] {
			t.Errorf("%s: %d rows after the refused POST", tt.path, n)
		}
	}
	a.must(422, "PUT", fmt.Sprint("/api/v1/rooms/", room), fmt.Sprintf(`{"name":"r","floor_id":%d,"project_id":%d}`, f, p))
	if got := a.must(200, "GET", fmt.Sprint("/api/v1/rooms/", room), "").body; strings.Contains(got, "project") {
		t.Errorf("room = %s, want no project field at all", got)
	}
	// Other unknown fields stay a plain 400, on containers and objects alike.
	a.must(400, "POST", "/api/v1/rooms", fmt.Sprintf(`{"name":"x","floor_id":%d,"owner":1}`, f))
	a.must(400, "POST", "/api/v1/requests", `{"project":1}`)
}

// TestInternalAndRelationTags (SPEC §4): only an admin sets or clears
// internal, on an object only; a relation tag goes on internal material
// only, written by approving a request, never by hand, save dropping a
// server's "<p>::vm" (p's leads or an admin); other tags stay open to a tech.
func TestInternalAndRelationTags(t *testing.T) {
	a := newAPI(t)
	A := uint(a.create("projects", `{"project_code":"A","project_name":"A","color":"red"}`))
	B := uint(a.create("projects", `{"project_code":"B","project_name":"B","color":"red"}`))
	b := a.create("buildings", `{"name":"b"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"f","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"r","floor_id":%d}`, f))
	rs1 := a.create("rack-spaces", fmt.Sprintf(`{"name":"rs","room_id":%d}`, room))
	rs2 := a.create("rack-spaces", fmt.Sprintf(`{"name":"rs","room_id":%d}`, room))
	tech := a.user("tech@example.com", models.RoleTech, nil)
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{A: models.RoleEngineer})
	se := a.user("se@example.com", models.RoleTech, map[uint]string{A: models.RoleSystemEngineer})
	pm := a.user("pm@example.com", models.RoleTech, map[uint]string{A: models.RoleProjectManager, B: models.RoleEngineer})
	admin := a.user("admin2@example.com", models.RoleAdmin, nil)
	rack := func(rs int, extra string) string {
		return fmt.Sprintf(`{"name":"R","parent_type":"rack-space","parent_id":%d,"height":42,"shape":"4-posts"%s}`, rs, extra)
	}
	tags := func(t string) string { return `,"tags":` + t }
	expect := func(u user, code int, method, path, body, msg string) response {
		t.Helper()
		r := a.asUser(u, code, method, path, body)
		if !strings.Contains(r.body, msg) {
			t.Fatalf("%s %s %s = %d %s, want %q", method, path, body, r.code, r.body, msg)
		}
		return r
	}
	const onlyAdmin = `only an admin may add or remove the tag \"internal\"`

	// internal: admin only, set and clear; a tech may still save it unchanged.
	expect(tech, 403, "POST", "/api/v1/racks", rack(rs1, tags(`["noc","internal"]`)), onlyAdmin)
	ownA := func(t string) string { return fmt.Sprintf(`,"project_id":%d,"tags":%s`, A, t) }
	expect(tech, 422, "POST", "/api/v1/racks", rack(rs1, tags(`["noc"]`)), `a rack needs a project_id, or the tag \"internal\"`)
	expect(tech, 403, "POST", "/api/v1/racks", rack(rs1, ownA(`["noc"]`)), `of project \"A\" may create a rack`) // A's: a lead's to create
	id := int(expect(se, 201, "POST", "/api/v1/racks", rack(rs1, ownA(`["noc"]`)), "").json["id"].(float64))
	path := fmt.Sprint("/api/v1/racks/", id)
	expect(se, 403, "PUT", path, rack(rs1, `,"project_id":null`+tags(`["noc","internal"]`)), onlyAdmin)
	if got := fmt.Sprint(a.must(200, "GET", path, "").json["tags"]); got != "[noc]" {
		t.Errorf("tags after a refused PUT = %s", got)
	}
	expect(tech, 422, "PUT", path, rack(rs1, tags(`["internal"]`)), fmt.Sprintf("clear project %d or the tag first", A)) // left out: kept
	a.must(200, "PUT", path, rack(rs1, `,"project_id":null`+tags(`["internal"]`)))
	expect(tech, 200, "PUT", path, rack(rs1, tags(`["internal","noc"]`)), "")
	expect(tech, 200, "PUT", path, strings.Replace(rack(rs1, ""), `"name":"R"`, `"name":"R2"`, 1), "")
	expect(tech, 403, "PUT", path, rack(rs1, ownA(`["noc"]`)), onlyAdmin)
	expect(tech, 403, "PUT", path, rack(rs1, ownA(`[]`)), onlyAdmin)
	expect(tech, 422, "PUT", path, rack(rs1, tags(`[]`)), "a rack needs a project_id") // dropping internal needs a project
	// ... and never alongside a project of the rack's own, admin included.
	expect(admin, 422, "PUT", path, rack(rs1, fmt.Sprintf(`,"project_id":%d`, A)), fmt.Sprintf("clear project %d or the tag first", A))
	expect(admin, 422, "POST", "/api/v1/racks", rack(rs2, fmt.Sprintf(`,"project_id":%d,"tags":["internal"]`, A)), "belongs to no project")
	srv := a.create("servers", fmt.Sprintf(`{"name":"s","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":1,"rail":"front","tags":["internal"]}`, id))
	equipment := func(t string) string {
		return fmt.Sprintf(`{"name":"e","parent_type":"rack","parent_id":%d,"size_u":1,"depth":"half","u_position":2,"rail":"front","tags":%s}`, id, t)
	}
	expect(admin, 422, "POST", "/api/v1/equipment", equipment(`[]`), `a equipment needs a project_id, or the tag \"internal\"`) // the internal rack hands down nothing
	expect(tech, 403, "POST", "/api/v1/equipment", equipment(`["internal"]`), onlyAdmin)
	expect(admin, 201, "POST", "/api/v1/equipment", equipment(`["internal"]`), "") // any object may be internal
	expect(admin, 201, "POST", "/api/v1/power-supplies", fmt.Sprintf(`{"name":"p","parent_type":"rack","parent_id":%d,"outlet_count":8,"socket_type":"IEC 60320 C13","size_u":1,"mount_mode":"0u","tags":["internal"]}`, id), "")
	expect(admin, 422, "POST", "/api/v1/rooms", fmt.Sprintf(`{"name":"R2","floor_id":%d,"tags":["internal"]}`, f), "not a room")
	expect(admin, 422, "POST", "/api/v1/projects", `{"project_code":"I","project_name":"IT","color":"red","tags":["internal"]}`, "not a project")

	// Relation tags: judged on the project they name, which must exist, on an
	// item already internal, of the right kind; never on the item's own anything.
	plain := a.create("racks", rack(rs2, fmt.Sprintf(`,"project_id":%d`, A)))
	plainPath := fmt.Sprint("/api/v1/racks/", plain)
	srvPath := fmt.Sprint("/api/v1/servers/", srv)
	server := func(t string) string {
		return fmt.Sprintf(`{"name":"s","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":1,"rail":"front","tags":%s}`, id, t)
	}
	byApproval := func(tag string) string {
		return fmt.Sprintf(`the relation tag \"%s\" is written by approving a request, never by hand`, tag)
	}
	stored := func(path, want string) {
		t.Helper()
		if got := fmt.Sprint(a.must(200, "GET", path, "").json["tags"]); got != want {
			t.Errorf("%s tags = %s, want %s", path, got, want)
		}
	}
	for _, tt := range []struct {
		u          user
		code       int
		path, body string
		msg        string
	}{
		// validity first, whoever asks: the named project, internal, the kind.
		{se, 422, path, rack(rs1, tags(`["internal","nope::srv"]`)), `no project has the tag \"nope\"`},
		{se, 422, plainPath, rack(rs2, fmt.Sprintf(`,"project_id":%d,"tags":["a::srv"]`, A)), `a relation goes only on an item tagged \"internal\"`},
		{admin, 422, plainPath, rack(rs2, tags(`["a::srv"]`)), `a relation goes only on an item tagged \"internal\"`},
		{se, 422, path, rack(rs1, tags(`["internal","a::vm"]`)), "goes on a server, not a rack"},
		{se, 422, srvPath, server(`["internal","a::srv"]`), "goes on a rack, not a server"},
		// then who: no one by hand, the named project's leads and an admin included.
		{tech, 403, path, rack(rs1, tags(`["internal","a::srv"]`)), byApproval("a::srv")},
		{se, 403, path, rack(rs1, tags(`["internal","a::srv"]`)), byApproval("a::srv")},
		{eng, 403, path, rack(rs1, tags(`["internal","a::srv"]`)), byApproval("a::srv")},
		{pm, 403, srvPath, server(`["internal","a::vm"]`), byApproval("a::vm")},
		{admin, 403, path, rack(rs1, tags(`["internal","b::srv"]`)), byApproval("b::srv")},
	} {
		expect(tt.u, tt.code, "PUT", tt.path, tt.body, tt.msg)
	}
	stored(path, "[internal noc]")
	stored(plainPath, "[]")
	stored(srvPath, "[internal]")

	// Written by the system, relations coexist; a write keeping them passes.
	a.relate(models.KindRack, id, "a::srv")
	a.relate(models.KindRack, id, "b::srv")
	a.relate(models.KindServer, srv, "a::vm")
	stored(path, "[a::srv b::srv internal noc]")
	expect(admin, 403, "PUT", path, rack(rs1, tags(`["internal","a::srv"]`)), byApproval("b::srv"))             // removing is refused too
	expect(admin, 403, "PUT", path, rack(rs1, tags(`["internal","noc"]`)), "is written by approving a request") // so is dropping the lot
	expect(tech, 200, "PUT", path, rack(rs1, tags(`["internal","a::srv","b::srv","x"]`)), "")                   // the rest stays open
	expect(tech, 200, "PUT", path, strings.Replace(rack(rs1, ""), `"name":"R"`, `"name":"R3"`, 1), "")          // tags left out: kept
	a.must(422, "PUT", path, rack(rs1, tags(`["a::srv","b::srv","x"]`)))                                        // clearing internal leaves them dangling
	stored(path, "[a::srv b::srv internal x]")
	stored(srvPath, "[a::vm internal]")

	// The one exception: dropping a server's "<p>::vm", by p's leads or an admin.
	a.relate(models.KindServer, srv, "b::vm")
	expect(eng, 403, "PUT", srvPath, server(`["internal","b::vm"]`), byApproval("a::vm"))        // an engineer of a leads nothing
	expect(tech, 403, "PUT", srvPath, server(`["internal","b::vm"]`), byApproval("a::vm"))       // nor a plain tech
	expect(se, 403, "PUT", srvPath, server(`["internal"]`), byApproval("b::vm"))                 // not another project's
	expect(se, 200, "PUT", srvPath, server(`["internal","b::vm"]`), "")                          // its own, only that
	expect(se, 403, "PUT", srvPath, server(`["internal","a::vm","b::vm"]`), byApproval("a::vm")) // adding back stays refused
	expect(pm, 403, "PUT", srvPath, server(`["internal"]`), byApproval("b::vm"))                 // an engineer of b
	expect(admin, 200, "PUT", srvPath, server(`["internal"]`), "")
	stored(srvPath, "[internal]")
}

// TestCheckTagsErrors: a failed lookup while judging changed tags is a 500,
// and nothing is written.
func TestCheckTagsErrors(t *testing.T) {
	a := newAPI(t)
	a.create("projects", `{"project_code":"A","project_name":"A","color":"red"}`)
	b := a.create("buildings", `{"name":"b"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"f","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"r","floor_id":%d}`, f))
	rs := a.create("rack-spaces", fmt.Sprintf(`{"name":"rs","room_id":%d}`, room))
	rack := func(tags string) string {
		return fmt.Sprintf(`{"name":"R","parent_type":"rack-space","parent_id":%d,"height":42,"shape":"4-posts","tags":%s}`, rs, tags)
	}
	path := fmt.Sprint("/api/v1/racks/", a.create("racks", rack(`["internal"]`)))
	a.gdb.Migrator().DropTable(&models.Tag{})
	a.must(500, "PUT", path, rack(`["internal","x"]`))
}

// TestPutKeepsProject: rack inheritance runs only at creation. A PUT leaving
// project_id out keeps the stored one, whether inherited or reassigned since;
// an explicit null clears it, refused unless the item turns internal.
func TestPutKeepsProject(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	body := func(name, extra string) string {
		return fmt.Sprintf(`{"name":%q,"parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":3,"rail":"front"%s}`, name, s.four, extra)
	}
	path := fmt.Sprint("/api/v1/servers/", a.create("servers", body("s", "")))
	project := func() any { return a.must(200, "GET", path, "").json["project_id"] }
	if got := project(); got != float64(s.projA) {
		t.Fatalf("created in A's rack: project %v, want %d", got, s.projA)
	}
	a.must(200, "PUT", path, body("renamed", ""))
	if got := project(); got != float64(s.projA) {
		t.Errorf("after a rename: project %v, want the inherited %d", got, s.projA)
	}
	a.must(200, "PUT", path, body("renamed", fmt.Sprintf(`,"project_id":%d`, s.projB)))
	a.must(200, "PUT", path, body("again", ""))
	if got := project(); got != float64(s.projB) {
		t.Errorf("reassigned to B, then renamed: project %v, want %d, not the rack's %d", got, s.projB, s.projA)
	}
	a.must(422, "PUT", path, body("again", `,"project_id":null`))
	a.must(200, "PUT", path, body("again", `,"project_id":null,"tags":["internal"]`))
	if got := project(); got != nil {
		t.Errorf("cleared as internal: project %v, want none", got)
	}
	a.must(400, "PUT", path, body("big", `,"tags":["`+strings.Repeat("x", 1<<20)+`"]`))
}

// The object page's Edit form (SPEC §10): a PUT with the same parent changes
// the create-time fields in place, power_usage included, with no move.
func TestPutEditsInPlace(t *testing.T) {
	a := newAPI(t)
	b := a.create("buildings", `{"name":"HQ"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"F1","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"Lab","floor_id":%d}`, f))
	rs := a.create("rack-spaces", fmt.Sprintf(`{"name":"A1","room_id":%d}`, room))
	p := a.create("projects", `{"project_code":"P","project_name":"P","color":"red"}`)
	rack := a.create("racks", fmt.Sprintf(`{"name":"R","parent_type":"rack-space","parent_id":%d,"height":12,"shape":"4-posts","project_id":%d}`, rs, p))
	srv := a.create("servers", fmt.Sprintf(`{"name":"s","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","rail":"front","u_position":1}`, rack))
	path := fmt.Sprint("/api/v1/servers/", srv)
	a.must(200, "PUT", path, fmt.Sprintf(`{"name":"s2","parent_type":"rack","parent_id":%d,"size":2,"depth":"half","rail":"rear","u_position":4,"power_usage":{"value":350,"unit":"W"}}`, rack))
	got := a.must(200, "GET", path, "").json
	if got["name"] != "s2" || got["size"] != 2.0 || got["rail"] != "rear" || got["u_position"] != 4.0 || got["parent_id"] != float64(rack) {
		t.Errorf("edited server = %v", got)
	}
	if pu, _ := got["power_usage"].(map[string]any); pu["value"] != 350.0 || pu["unit"] != "W" {
		t.Errorf("power_usage = %v, want 350 W", got["power_usage"])
	}
}

func TestProjectReservedInternalTag(t *testing.T) {
	a := newAPI(t)
	const path = "/api/v1/projects"
	const message = `invalid: project tag "internal" is reserved for items with no project`
	for _, body := range []string{
		`{"project_code":"A","project_name":" InTeRnAl ","color":"red"}`,
		`{"project_code":"A","project_name":"A","tag":"INTERNAL","color":"red"}`,
	} {
		if r := a.must(422, "POST", path, body); r.json["error"] != message {
			t.Fatalf("reserved tag = %s", r.body)
		}
	}
	p := a.create("projects", `{"project_code":"A","project_name":"A","color":"red"}`)
	if r := a.must(422, "PUT", fmt.Sprintf("%s/%d", path, p), `{"project_code":"A","project_name":"Internal","tag":"a","color":"red"}`); r.json["error"] != message {
		t.Fatalf("rename to reserved tag = %s", r.body)
	}
	if r := a.must(201, "POST", path, `{"project_code":"B","project_name":"Internal","tag":"internal-lab","color":"red"}`); r.json["tag"] != "internal-lab" {
		t.Fatalf("nonreserved override = %s", r.body)
	}
}

func TestGenericListFilters(t *testing.T) {
	a := newAPI(t)
	p1 := models.Project{ProjectName: "A", ProjectCode: "A", Color: "red"}
	p2 := models.Project{ProjectName: "B", ProjectCode: "B", Color: "blue"}
	for _, p := range []*models.Project{&p1, &p2} {
		if err := a.gdb.Create(p).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i, setup := range []struct {
		parent  models.Kind
		id      uint
		project uint
		tag     string
	}{
		{models.KindRack, 1, p1.ID, "chosen"},
		{models.KindStockArea, 1, p1.ID, "chosen"},
		{models.KindRack, 1, p2.ID, "chosen"},
		{models.KindRack, 2, p1.ID, "chosen"},
		{models.KindRack, 1, p1.ID, "other"},
	} {
		s := models.Server{Base: models.Base{Name: fmt.Sprint(i + 1)}, Owned: models.Owned{ProjectID: &setup.project},
			Parent: models.Parent{ParentType: setup.parent, ParentID: setup.id}, Size: 1, Depth: "full"}
		if err := a.gdb.Create(&s).Error; err != nil {
			t.Fatal(err)
		}
		if err := a.gdb.Create(&models.Tag{Kind: models.KindServer, ItemID: s.ID, Tag: setup.tag}).Error; err != nil {
			t.Fatal(err)
		}
	}
	base := "/api/v1/servers"
	query := fmt.Sprintf("?parent_type=rack&parent_id=1&project_id=%d&tag=chosen", p1.ID)
	viewer := a.session("viewer@example.com", models.RoleViewer)
	r := a.as(viewer, "GET", base+query, "")
	rows := r.jsonList()
	if r.code != 200 || len(rows) != 1 || rows[0]["name"] != "1" {
		t.Fatalf("viewer got %d %s", r.code, r.body)
	}
	if r := a.as("", "GET", base+query, ""); r.code != 401 {
		t.Fatalf("anonymous got %d", r.code)
	}
	if r := a.must(200, "GET", base+"?parent_type=rack&parent_id=999", ""); r.body != "[]\n" {
		t.Fatalf("nonexistent parent got %q", r.body)
	}
	for _, path := range []string{
		base + "?parent_type=rack", base + "?parent_id=1", base + "?parent_id=1&parent_type=",
		base + "?parent_type=table&parent_id=1", base + "?parent_type=rack&parent_id=0",
		base + "?parent_type=rack&parent_id=-1", base + "?parent_type=rack&parent_id=1&parent_id=2",
		base + "?project_id=", base + "?project_id=%zz", base + "?project_id=0", base + "?project_id=9223372036854775808",
		"/api/v1/buildings?project_id=1", "/api/v1/accounts?parent_type=room&parent_id=1",
	} {
		a.must(400, "GET", path, "")
	}
	building := a.create("buildings", `{"name":"HQ"}`)
	a.create("buildings", `{"name":"DC"}`)
	a.create("floors", fmt.Sprintf(`{"name":"Floor","building_id":%d}`, building))
	a.create("floors", fmt.Sprintf(`{"name":"Other","building_id":%d}`, building+1))
	r = a.must(200, "GET", fmt.Sprintf("/api/v1/floors?parent_type=building&parent_id=%d", building), "")
	rows = r.jsonList()
	if len(rows) != 1 || rows[0]["name"] != "Floor" {
		t.Fatalf("building filter got %s", r.body)
	}
}

func TestJSONGzipNegotiation(t *testing.T) {
	a := newAPI(t)
	a.create("buildings", `{"name":"HQ"}`)
	path := "/api/v1/buildings"
	want := a.must(200, "GET", path, "").body
	for _, tc := range []struct {
		encoding string
		gzip     bool
	}{
		{"", false}, {"br", false}, {"*", false}, {"gzip;q=0,*;q=1", false},
		{"gzip;q=2", false}, {"gzip;q=broken", false}, {"gzip", true}, {"br, GZip; q=0.5", true},
	} {
		t.Run(tc.encoding, func(t *testing.T) {
			req := httptest.NewRequest("GET", path, nil)
			req.Header.Set("Authorization", "Bearer "+a.token)
			req.Header.Set("Accept-Encoding", tc.encoding)
			resp := httptest.NewRecorder()
			a.h.ServeHTTP(resp, req)
			h := resp.Header()
			if resp.Code != 200 || h.Get("Content-Type") != "application/json" || h.Get("Vary") != "Accept-Encoding" || (h.Get("Content-Encoding") == "gzip") != tc.gzip {
				t.Fatalf("status %d, headers %v", resp.Code, h)
			}
			var body io.Reader = resp.Body
			if tc.gzip {
				reader, err := gzip.NewReader(body)
				if err != nil {
					t.Fatal(err)
				}
				defer reader.Close()
				body = reader
			}
			got, err := io.ReadAll(body)
			if err != nil || string(got) != want {
				t.Fatalf("got %q, %v, want %q", got, err, want)
			}
		})
	}
}

func TestPathIDBounds(t *testing.T) {
	is64 := strconv.IntSize == 64
	for _, tt := range []struct {
		raw  string
		want uint64
		ok   bool
	}{
		{"0", 0, true},
		{"1", 1, true},
		{"4294967295", 4294967295, true},
		{"4294967296", 4294967296, is64},
		{"9223372036854775807", 9223372036854775807, is64},
		{"9223372036854775808", 0, false},
		{"18446744073709551615", 0, false},
		{"18446744073709551616", 0, false},
		{"-1", 0, false},
		{"+1", 0, false},
		{"", 0, false},
		{"x", 0, false},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.SetPathValue("id", tt.raw)
		got, err := pathID(r)
		if tt.ok && (err != nil || uint64(got) != tt.want) {
			t.Errorf("pathID(%q) = %d, %v; want %d", tt.raw, got, err, tt.want)
		}
		if !tt.ok && (err == nil || !errors.Is(err, errBadRequest) || got != 0 ||
			err.Error() != fmt.Sprintf("bad request: invalid id %q", tt.raw)) {
			t.Errorf("pathID(%q) = %d, %v; want bad request invalid id", tt.raw, got, err)
		}
	}
}

func TestListIDBounds(t *testing.T) {
	is64 := strconv.IntSize == 64
	for _, tt := range []struct {
		raw  []string
		want uint64
		ok   bool
	}{
		{[]string{"1"}, 1, true},
		{[]string{"4294967295"}, 4294967295, true},
		{[]string{"4294967296"}, 4294967296, is64},
		{[]string{"9223372036854775807"}, 9223372036854775807, is64},
		{[]string{"9223372036854775808"}, 0, false},
		{[]string{"18446744073709551615"}, 0, false},
		{[]string{"0"}, 0, false},
		{[]string{"-1"}, 0, false},
		{[]string{"+1"}, 0, false},
		{[]string{""}, 0, false},
		{[]string{"x"}, 0, false},
		{nil, 0, false},
		{[]string{"1", "2"}, 0, false},
	} {
		got, err := listID(url.Values{"id": tt.raw}, "id")
		if tt.ok && (err != nil || uint64(got) != tt.want) {
			t.Errorf("listID(%q) = %d, %v; want %d", tt.raw, got, err, tt.want)
		}
		if !tt.ok && (err == nil || !errors.Is(err, errBadRequest) || got != 0) {
			t.Errorf("listID(%q) = %d, %v; want bad request", tt.raw, got, err)
		}
	}
}
