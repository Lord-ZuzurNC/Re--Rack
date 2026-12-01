package models

import "testing"

// TestDefaultTemplate: the seeded layout is the one DESIGN §15 describes.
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
	for i, rs := range r.RackSpaces {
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

func TestHasPowerSupplies(t *testing.T) {
	withRack := func(ps ...TemplatePowerSupply) TemplateLayout {
		return TemplateLayout{Floors: []TemplateFloor{{Rooms: []TemplateRoom{{RackSpaces: []TemplateRackSpace{{}, {Rack: &TemplateRack{PowerSupplies: ps}}}}}}}}
	}
	for name, tt := range map[string]struct {
		l    TemplateLayout
		want bool
	}{
		"empty":                {TemplateLayout{}, false},
		"racks, no supply":     {withRack(), false},
		"a supply on one rack": {withRack(TemplatePowerSupply{Name: "p"}), true},
		"the default template": {DefaultTemplate().Layout, true},
	} {
		if got := tt.l.HasPowerSupplies(); got != tt.want {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
}
