package handlers

import (
	"fmt"
	"strings"
	"testing"
)

func TestWallSaveProtectsRoomsOnEveryFloor(t *testing.T) {
	a := newAPI(t)
	const original = `[{"x":0,"y":0},{"x":4000,"y":0},{"x":4000,"y":4000},{"x":0,"y":4000},{"x":0,"y":0}]`
	b := a.create("buildings", `{"name":"HQ","walls":`+original+`}`)
	f1 := a.create("floors", fmt.Sprintf(`{"name":"Ground","building_id":%d}`, b))
	f2 := a.create("floors", fmt.Sprintf(`{"name":"Mezzanine","building_id":%d}`, b))
	otherBuilding := a.create("buildings", `{"name":"Annex"}`)
	otherFloor := a.create("floors", fmt.Sprintf(`{"name":"Ground","building_id":%d}`, otherBuilding))
	a.create("rooms", fmt.Sprintf(`{"name":"Storage","floor_id":%d}`, f1))
	a.create("rooms", fmt.Sprintf(`{"name":"Lobby","floor_id":%d,"corners":[{"x":0,"y":0},{"x":1000,"y":0},{"x":1000,"y":1000},{"x":0,"y":1000}]}`, f1))
	a.create("rooms", fmt.Sprintf(`{"name":"Compute","floor_id":%d,"corners":[{"x":2000,"y":1000},{"x":3000,"y":1000},{"x":3000,"y":3000},{"x":2000,"y":3000}]}`, f2))
	a.create("rooms", fmt.Sprintf(`{"name":"Outside HQ","floor_id":%d,"corners":[{"x":4000,"y":4000},{"x":5000,"y":4000},{"x":5000,"y":5000},{"x":4000,"y":5000}]}`, otherFloor))
	path := fmt.Sprintf("/api/v1/buildings/%d", b)
	before := a.must(200, "GET", path, "").body

	for _, tt := range []struct{ name, walls string }{
		{"closed", `[{"x":0,"y":0},{"x":2000,"y":0},{"x":2000,"y":4000},{"x":0,"y":4000},{"x":0,"y":0}]`},
		{"open", `[{"x":0,"y":0},{"x":2000,"y":4000}]`},
	} {
		r := a.must(409, "PUT", path, `{"name":"Changed","walls":`+tt.walls+`}`)
		if msg, _ := r.json["error"].(string); !strings.Contains(msg, `room "Compute" on floor "Mezzanine"`) || !strings.Contains(msg, "Extend the walls") {
			t.Errorf("%s walls: refusal lacks the room, floor or recovery action: %s", tt.name, r.body)
		}
		if after := a.must(200, "GET", path, "").body; after != before {
			t.Errorf("building changed after refusing %s walls: %s", tt.name, after)
		}
	}

	// Clearing even a closed plan leaves room placement unbounded.
	if r := a.must(200, "PUT", path, `{"name":"HQ","walls":null}`); r.json["walls"] != nil {
		t.Errorf("clear stored walls: %s", r.body)
	}
	// An open diagonal defines the same bounding box as a closed rectangle.
	// Rooms touching its bounding box and rooms in other buildings do not block it.
	a.must(200, "PUT", path, `{"name":"HQ","walls":[{"x":0,"y":0},{"x":3000,"y":3000}]}`)
	// A line with no area also leaves room placement unbounded.
	a.must(200, "PUT", path, `{"name":"HQ","walls":[{"x":0,"y":0},{"x":3000,"y":0}]}`)
}

func TestUnchangedWallsPermitLegacyBuildingEdits(t *testing.T) {
	a := newAPI(t)
	const walls = `[{"x":0,"y":0},{"x":1000,"y":1000}]`
	b := a.create("buildings", `{"name":"HQ","walls":`+walls+`}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"Upper","building_id":%d}`, b))
	a.create("rooms", fmt.Sprintf(`{"name":"Legacy","floor_id":%d,"corners":[{"x":0,"y":0},{"x":2000,"y":0},{"x":2000,"y":1000},{"x":0,"y":1000}]}`, f))
	path := fmt.Sprintf("/api/v1/buildings/%d", b)
	a.must(200, "PUT", path, `{"name":"Renamed","walls":`+walls+`}`)
	a.must(409, "PUT", path, `{"name":"Renamed","walls":[{"x":0,"y":0},{"x":1500,"y":1500}]}`)
	a.must(200, "PUT", path, `{"name":"Renamed","walls":[{"x":0,"y":0},{"x":2000,"y":1500}]}`)
}
