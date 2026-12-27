package handlers

import (
	"fmt"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// TestRackPowerRead: GET /api/v1/racks/{id}/power reads like the rack
// itself, and shows only a measurement of the rack's current project.
func TestRackPowerRead(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	path := fmt.Sprint("/api/v1/racks/", s.four, "/power")
	if r := a.must(200, "GET", path, ""); r.body != "null\n" {
		t.Errorf("no measurement = %q, want null", r.body)
	}
	noumea := time.FixedZone("UTC+11", 11*3600)
	m := models.RackPower{RackID: uint(s.four), ProjectID: uint(s.projA), Watts: 900.5, Source: "pdu-a",
		MeasuredAt: time.Date(2026, 12, 27, 22, 30, 0, 123456000, noumea)}
	if err := a.gdb.Create(&m).Error; err != nil {
		t.Fatal(err)
	}
	const want = `{"watts":900.5,"source":"pdu-a","measured_at":"2026-12-27T11:30:00.123456Z"}` + "\n"
	viewer := a.session("viewer@example.com", models.RoleViewer)
	for _, token := range []string{a.token, viewer} {
		if r := a.as(token, "GET", path, ""); r.code != 200 || r.body != want {
			t.Errorf("read: %d %s, want 200 %s", r.code, r.body, want)
		}
	}
	if r := a.as("", "GET", path, ""); r.code != 401 {
		t.Errorf("no session: %d, want 401", r.code)
	}
	// Missing or malformed ids answer as reading the rack does.
	for _, id := range []string{"99", "x"} {
		rack, power := a.do("GET", "/api/v1/racks/"+id, ""), a.do("GET", "/api/v1/racks/"+id+"/power", "")
		if power.code != rack.code || power.body != rack.body {
			t.Errorf("rack %s: power %d %s, rack %d %s", id, power.code, power.body, rack.code, rack.body)
		}
	}
	if r := a.do("GET", "/api/v1/racks/99/power", ""); r.code != 404 {
		t.Errorf("missing rack: %d, want 404", r.code)
	}

	// Moved to another project, or made internal, the rack shows no inherited measurement.
	for _, p := range []any{s.projB, nil} {
		if err := a.gdb.Model(&models.Rack{}).Where("id = ?", s.four).UpdateColumn("project_id", p).Error; err != nil {
			t.Fatal(err)
		}
		if r := a.must(200, "GET", path, ""); r.body != "null\n" {
			t.Errorf("project %v: %q, want null", p, r.body)
		}
	}
	// An internal rack matches no row, even one recorded without a project.
	if err := a.gdb.Create(&models.RackPower{RackID: uint(s.two), Watts: 1, Source: "x", MeasuredAt: m.MeasuredAt}).Error; err != nil {
		t.Fatal(err)
	}
	if r := a.must(200, "GET", fmt.Sprint("/api/v1/racks/", s.two, "/power"), ""); r.body != "null\n" {
		t.Errorf("internal rack: %q, want null", r.body)
	}

	// The measurement goes with its rack.
	a.must(204, "DELETE", fmt.Sprint("/api/v1/racks/", s.four), "")
	var n int64
	a.gdb.Model(&models.RackPower{}).Where("rack_id = ?", s.four).Count(&n)
	if n != 0 {
		t.Errorf("measurement survived its rack")
	}
	a.must(404, "GET", path, "")

	if err := a.gdb.Migrator().DropTable(&models.RackPower{}); err != nil {
		t.Fatal(err)
	}
	if r := a.do("GET", fmt.Sprint("/api/v1/racks/", s.two, "/power"), ""); r.code != 500 || r.body != `{"error":"internal error"}`+"\n" {
		t.Errorf("table gone: %d %s, want 500", r.code, r.body)
	}
}
