package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

type api struct {
	t   *testing.T
	h   http.Handler
	gdb *gorm.DB
}

func newAPI(t *testing.T) *api {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.SetMaxOpenConns(1) // every connection to :memory: is a separate database
	if err := gdb.AutoMigrate(models.All...); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	API(mux, gdb)
	return &api{t, mux, gdb}
}

type response struct {
	code int
	body string
	json map[string]any
}

func (a *api) do(method, path, body string) response {
	a.t.Helper()
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	r := response{code: rec.Code, body: rec.Body.String()}
	_ = json.Unmarshal(rec.Body.Bytes(), &r.json)
	return r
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
	if r.body != `{"id":1,"name":"HQ"}`+"\n" {
		t.Errorf("create body = %q (client id must be ignored)", r.body)
	}
	if ct := a.do("GET", "/api/v1/buildings/1", "").code; ct != 200 {
		t.Errorf("get = %d", ct)
	}
	a.create("buildings", `{"name":"Annex"}`)
	if r := a.must(200, "GET", "/api/v1/buildings", ""); r.body != `[{"id":1,"name":"HQ"},{"id":2,"name":"Annex"}]`+"\n" {
		t.Errorf("list = %q", r.body)
	}

	r = a.must(200, "PUT", "/api/v1/buildings/1", `{"id":99,"name":"Head office"}`)
	if r.body != `{"id":1,"name":"Head office"}`+"\n" {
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
	for _, p := range []string{"rack-spaces", "tables", "stock-areas"} {
		a.create(p, fmt.Sprintf(`{"name":"x","room_id":%d}`, room))
	}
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
		{"power-sockets", fmt.Sprintf(`{"name":"S","room_id":%d,"type":"USB-C"}`, room)},
	} {
		if r := a.do("POST", "/api/v1/"+tt.path, tt.body); r.code != 422 {
			t.Errorf("POST %s %s = %d %s, want 422", tt.path, tt.body, r.code, r.body)
		}
	}
	// Moving a floor under a missing building is rejected too.
	a.must(422, "PUT", fmt.Sprintf("/api/v1/floors/%d", f), `{"name":"F1","building_id":99}`)

	// Containers with content cannot be deleted; empty ones can.
	a.must(409, "DELETE", fmt.Sprintf("/api/v1/buildings/%d", b), "")
	a.must(409, "DELETE", fmt.Sprintf("/api/v1/floors/%d", f), "")
	r = a.must(409, "DELETE", fmt.Sprintf("/api/v1/rooms/%d", room), "")
	if !strings.Contains(r.json["error"].(string), "still contains") {
		t.Errorf("conflict body = %s", r.body)
	}
	for _, p := range []string{"rack-spaces/1", "tables/1", "stock-areas/1", "power-sockets/1"} {
		a.must(204, "DELETE", "/api/v1/"+p, "")
	}
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/rooms/%d", room), "")
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/floors/%d", f), "")
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/buildings/%d", b), "")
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
		errors.New("boom"): 500,
	} {
		if got := errorStatus(fmt.Errorf("wrapped: %w", err)); got != want {
			t.Errorf("errorStatus(%v) = %d, want %d", err, got, want)
		}
	}
}

func TestResponseContentType(t *testing.T) {
	a := newAPI(t)
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/buildings", nil))
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
}
