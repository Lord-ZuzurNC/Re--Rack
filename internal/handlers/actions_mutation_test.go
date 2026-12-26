package handlers

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func (a *api) hasTag(k models.Kind, id int, tag string) bool {
	a.t.Helper()
	var n int64
	if err := a.gdb.Model(&models.Tag{}).Where("kind = ? AND item_id = ? AND tag = ?", k, id, tag).Count(&n).Error; err != nil {
		a.t.Fatal(err)
	}
	return n > 0
}

// q=1 is the inclusive upper bound of a quality value.
func TestAcceptsGzipQualityBounds(t *testing.T) {
	for header, want := range map[string]bool{
		"gzip;q=1": true, "gzip;q=1.0": true, "gzip;q=0.001": true,
		"gzip;q=0": false, "gzip;q=1.001": false, "gzip;q=-1": false,
	} {
		if got := acceptsGzip([]string{header}); got != want {
			t.Errorf("acceptsGzip(%q) = %v, want %v", header, got, want)
		}
	}
}

// Moving an item to another project within the same rack drops the old
// project's now unused relation and keeps the new one's.
func TestUpdateSameRackProjectChangePrunesRelation(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	a.relate(models.KindRack, s.two, "a::srv")
	a.relate(models.KindRack, s.two, "b::srv")
	body := `{"name":"s","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","rail":"front","u_position":3,"project_id":%d}`
	srv := a.create("servers", fmt.Sprintf(body, s.two, s.projA))
	a.must(200, "PUT", fmt.Sprintf("/api/v1/servers/%d", srv), fmt.Sprintf(body, s.two, s.projB))
	if a.hasTag(models.KindRack, s.two, "a::srv") {
		t.Error("a::srv kept after A's only server moved to B in the same rack")
	}
	if !a.hasTag(models.KindRack, s.two, "b::srv") {
		t.Error("b::srv dropped while B's server sits in the rack")
	}
	// Same rack, same project: the relation in use stays.
	a.must(200, "PUT", fmt.Sprintf("/api/v1/servers/%d", srv), strings.Replace(fmt.Sprintf(body, s.two, s.projB), `"s"`, `"t"`, 1))
	if !a.hasTag(models.KindRack, s.two, "b::srv") {
		t.Error("b::srv dropped by a rename")
	}
}

// Overriding an approved rack-position request with a rejection prunes the
// relation the approval added and returns the annotated request.
func TestRejectOverridePrunesRackRelation(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	project := uint(s.projA)
	filer := a.user("filer@example.com", models.RoleTech, map[uint]string{project: models.RoleEngineer})
	se := a.user("se@example.com", models.RoleTech, map[uint]string{project: models.RoleSystemEngineer})
	pm := a.user("pm@example.com", models.RoleTech, map[uint]string{project: models.RoleProjectManager})
	a.asUser(filer, 200, "PUT", "/api/v1/me", `{"display_name":"Filer"}`)

	// Rejecting a pending request (no prior decision) succeeds and relates nothing.
	pending := a.asUser(filer, 201, "POST", "/api/v1/requests", posReq(s.projA, s.two, srv5)).json
	r := a.asUser(se, 200, "POST", fmt.Sprintf("/api/v1/requests/%v/reject", pending["id"]), "").json
	if r["status"] != "rejected" || r["previous_decision"] != nil || r["requester"] != "Filer" {
		t.Errorf("pending rejection = %v", r)
	}

	req := a.asUser(filer, 201, "POST", "/api/v1/requests", posReq(s.projA, s.two, srv5)).json
	path := fmt.Sprintf("/api/v1/requests/%v", req["id"])
	a.asUser(se, 200, "POST", path+"/approve", "")
	if !a.hasTag(models.KindRack, s.two, "a::srv") {
		t.Fatal("approval did not relate the internal rack")
	}
	r = a.asUser(pm, 200, "POST", path+"/reject", "").json
	if a.hasTag(models.KindRack, s.two, "a::srv") {
		t.Error("a::srv kept after the only approval was overridden")
	}
	prior, _ := r["previous_decision"].(map[string]any)
	if r["status"] != "rejected" || prior["status"] != "approved" || r["requester"] != "Filer" || r["target_name"] != "two" {
		t.Errorf("override response = %v", r)
	}
}

// A request whose target row is gone keeps an empty target name.
func TestNameMissingTarget(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	missing, rack := uint(9999), uint(s.two)
	gone := &models.Request{Type: models.RequestRackPosition, RackID: &missing, Status: models.StatusPending}
	there := &models.Request{Type: models.RequestRackPosition, RackID: &rack, Status: models.StatusPending}
	if err := name(a.gdb, []*models.Request{gone, there}); err != nil {
		t.Fatal(err)
	}
	if gone.TargetName != "" || there.TargetName != "two" {
		t.Errorf("target names = %q, %q", gone.TargetName, there.TargetName)
	}
}

// A power cable is refused when either end belongs to a closed project.
func TestCheckOpenEntitiesPowerCableEnds(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	body := `{"name":"%s","parent_type":"rack","parent_id":%d,"size":1,"depth":"full","u_position":%d,"project_id":%d}`
	consumer := uint(a.create("servers", fmt.Sprintf(body, "c", s.four, 1, s.projA)))
	provider := uint(a.create("servers", fmt.Sprintf(body, "p", s.four, 3, s.projA)))
	cable := &models.PowerCable{ConsumerKind: models.KindServer, ConsumerID: consumer, ProviderKind: models.KindServer, ProviderID: provider}
	if err := checkOpenEntities(a.gdb, cable); err != nil {
		t.Fatalf("open project: %v", err)
	}
	a.must(200, "PATCH", fmt.Sprintf("/api/v1/projects/%d/closed", s.projA), `{"closed":true}`)
	if err := checkOpenEntities(a.gdb, cable); !errors.Is(err, models.ErrConflict) {
		t.Errorf("closed project: %v, want conflict", err)
	}
	cable.ConsumerID = 9999
	if err := checkOpenEntities(a.gdb, cable); !errors.Is(err, errNotFound) {
		t.Errorf("missing end: %v, want not found", err)
	}
}

// desc=1, and only it, reverses the device-list sort.
func TestViewExportDescOrder(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}
	a := newAPI(t)
	a.site()
	for q, first := range map[string]string{"": "four", "&desc=1": "two", "&desc=0": "four"} {
		rec := a.as(a.token, "GET", "/api/v1/views/device-list/export?format=pdf&kind=rack&sort=name"+q, "")
		if rec.code != 200 {
			t.Fatalf("%s: %d %s", q, rec.code, rec.body)
		}
		cmd := exec.Command("pdftotext", "-", "-")
		cmd.Stdin = strings.NewReader(rec.body)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		text := string(out)
		four, two := strings.Index(text, "four"), strings.Index(text, "two")
		if four < 0 || two < 0 || (first == "four") != (four < two) {
			t.Errorf("%q: four at %d, two at %d, want %s first:\n%s", q, four, two, first, text)
		}
	}
}
