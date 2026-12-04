package models

import (
	"reflect"
	"testing"
)

// TestDefaultTemplate: the seeded layout is the one DESIGN §15 describes, down
// to a shape's corners and the numbering of its rack-spaces.
func TestDefaultTemplate(t *testing.T) {
	d := DefaultTemplate()
	if d.Name != DefaultTemplateName || d.Validate() != nil {
		t.Fatalf("default = %q, %v", d.Name, d.Validate())
	}
	l := d.Layout
	if len(l.Floors) != 2 || len(l.Floors[0].Rooms) != 1 || len(l.Floors[1].Rooms) != 0 {
		t.Fatalf("floors/rooms = %+v", l.Floors)
	}
	r := l.Floors[0].Rooms[0]
	if len(r.StockAreas) != 1 || len(r.Tables) != 2 || len(r.RackSpaces) != 4 {
		t.Fatalf("room = %+v", r)
	}
	want := []Point{{6000, 500}, {8000, 500}, {8000, 2000}, {6000, 2000}}
	if !reflect.DeepEqual(r.StockAreas[0].Corners, want) {
		t.Errorf("stock-area corners = %v, want %v", r.StockAreas[0].Corners, want)
	}
	for i, rs := range r.RackSpaces {
		if n := []string{"1", "2", "3", "4"}[i]; rs.Name != "RS "+n || rs.Rack != nil && rs.Rack.Name != "Rack "+n {
			t.Errorf("rack-space %d = %q holding %+v, want RS %s holding Rack %s", i, rs.Name, rs.Rack, n, n)
		}
		if *rs.Y != *r.RackSpaces[0].Y || i > 0 && *rs.X <= *r.RackSpaces[i-1].X {
			t.Errorf("rack-space %d at %v,%v: not in a line", i, *rs.X, *rs.Y)
		}
		if rs.Rack == nil || len(rs.Rack.PowerSupplies) != 1 || *rs.Rack.PowerSupplies[0].MountMode != Mount0U {
			t.Errorf("rack-space %d = %+v", i, rs.Rack)
		}
	}
	if err := (&Building{Base: Base{Name: "b"}, Walls: l.Walls}).Validate(); err != nil {
		t.Errorf("walls: %v", err)
	}
}
