package render

import (
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// The cases mirror frontend/src/lib/scope.test.ts, so the port is held to the
// same answers as the live views.

func ptr[T any](v T) *T { return &v }

func ts(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t, err = time.Parse(time.DateOnly, s)
	}
	if err != nil {
		panic(err)
	}
	return &t
}

func obj(k models.Kind, id uint, f func(*Obj)) Obj {
	o := Obj{Kind: k, ID: id, Name: fmt.Sprintf("o%d", id), ParentType: models.KindStockArea, ParentID: 1}
	if f != nil {
		f(&o)
	}
	return o
}

var (
	acme     = Project{ID: 1, Tag: "acme", Color: "red", Tags: []string{"noc"}}
	vega     = Project{ID: 2, Tag: "vega", Color: "pink"}
	projects = []Project{acme, vega}
)

func TestKey(t *testing.T) {
	if k := obj(models.KindServer, 3, nil).Key(); k != "server:3" {
		t.Fatal(k)
	}
}

func TestRailsOf(t *testing.T) {
	front := "front"
	for _, c := range []struct {
		name  string
		k     models.Kind
		u     *float64
		depth string
		rail  *string
		want  []string
	}{
		{"no position", models.KindServer, nil, "half", &front, nil},
		{"power-supply", models.KindPowerSupply, ptr(1.0), "", nil, []string{"rear"}},
		{"full", models.KindServer, ptr(1.0), "full", nil, []string{"front", "rear"}},
		{"own rail", models.KindEquipment, ptr(1.0), "half", &front, []string{"front"}},
	} {
		if got := RailsOf(c.k, c.u, c.depth, c.rail); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestReservationStatus(t *testing.T) {
	const today = "2026-06-15"
	for _, c := range []struct {
		name     string
		from, to *time.Time
		want     string
	}{
		{"no window", nil, nil, ResNone},
		{"from alone is no window", ts("2026-01-01T00:00:00Z"), nil, ResNone},
		{"to alone, ahead", nil, ts("2026-06-15T00:00:00Z"), ResActive},
		{"to alone, passed", nil, ts("2026-06-14T23:59:59Z"), ResExpired},
		{"from tomorrow", ts("2026-06-16T00:00:00Z"), ts("2026-07-01T00:00:00Z"), ResUpcoming},
		{"from today", ts("2026-06-15T23:00:00Z"), ts("2026-07-01T00:00:00Z"), ResActive},
		{"to yesterday", ts("2026-01-01T00:00:00Z"), ts("2026-06-14T00:00:00Z"), ResExpired},
	} {
		o := obj(models.KindServer, 1, func(o *Obj) { o.ReservationFrom, o.ReservationTo = c.from, c.to })
		if got := ReservationStatus(o, today); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestWattsOf(t *testing.T) {
	for _, c := range []struct {
		name  string
		k     models.Kind
		load  float64
		usage *models.Power
		want  *float64
	}{
		{"power-supply: its load", models.KindPowerSupply, 120, &models.Power{Value: 1, Unit: "W"}, ptr(120.0)},
		{"power-supply without a load", models.KindPowerSupply, 0, nil, ptr(0.0)},
		{"server: its usage in W", models.KindServer, 5, &models.Power{Value: 2, Unit: "A"}, ptr(460.0)},
		{"usage in V", models.KindEquipment, 0, &models.Power{Value: 230, Unit: "V"}, nil},
		{"no usage", models.KindNonRackEquipment, 0, nil, nil},
		{"rack", models.KindRack, 0, nil, nil},
	} {
		got := WattsOf(c.k, c.load, c.usage)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRackOf(t *testing.T) {
	for _, c := range []struct {
		name string
		o    Obj
		want uint
	}{
		{"a rack is its own", obj(models.KindRack, 7, func(o *Obj) { o.ParentType, o.ParentID = models.KindRackSpace, 3 }), 7},
		{"mounted", obj(models.KindServer, 1, func(o *Obj) { o.ParentType, o.ParentID = models.KindRack, 9 }), 9},
		{"in stock", obj(models.KindServer, 1, nil), 0},
	} {
		if got := RackOf(c.o); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

func inRack(rack uint) func(*Obj) {
	return func(o *Obj) { o.ParentType, o.ParentID = models.KindRack, rack }
}

func TestContentsOf(t *testing.T) {
	a := obj(models.KindServer, 1, inRack(9))
	b := obj(models.KindEquipment, 2, inRack(8))
	c := obj(models.KindServer, 3, func(o *Obj) { o.ParentID = 9 })
	r := obj(models.KindRack, 9, func(o *Obj) { o.ParentType = models.KindRackSpace })
	weird := obj(models.KindRack, 4, inRack(9)) // a rack is never contents
	got := ContentsOf([]Obj{a, b, c, r, weird}, 9)
	if len(got) != 1 || got[0].Key() != "server:1" {
		t.Fatal(got)
	}
}

func placed(u float64, size int, rails ...string) Obj {
	return obj(models.KindServer, 1, func(o *Obj) { o.UPosition, o.SizeU, o.Rails = &u, size, rails })
}

func TestFreeU(t *testing.T) {
	if f := FreeU(12, nil); f != 12 {
		t.Fatal(f)
	}
	contents := []Obj{
		placed(1, 2, "front"),            // U1-2
		placed(2, 1, "rear"),             // U2, overlaps on the other rail
		placed(5.5, 1, "rear"),           // U5.5-6.5
		{SizeU: 3, Kind: "power-supply"}, // 0U: no rails, no U
	}
	if f := FreeU(12, contents); f != 12-2-1 {
		t.Fatal(f)
	}
}

var ctxFree = map[uint]float64{10: 4}

func m(o Obj, f Filter) bool { return Matches(o, f, projects, ctxFree, "2026-06-15") }

var mine = obj(models.KindServer, 1, func(o *Obj) { o.Name, o.ProjectID, o.ParentType, o.ParentID = "DB-01", 1, models.KindRack, 10 })

func TestMatchesProject(t *testing.T) {
	tagged := func(k models.Kind, tags ...string) Obj {
		return obj(k, 2, func(o *Obj) { o.Tags = tags })
	}
	if !m(mine, Filter{}) || !m(tagged(models.KindRack, "internal"), Filter{}) {
		t.Fatal("no filter passes anything")
	}
	for _, c := range []struct {
		name    string
		o       Obj
		project uint
		want    bool
	}{
		{"owned", mine, 1, true},
		{"owned by another", mine, 2, false},
		{"unknown project", tagged(models.KindRack), 99, false},
		{"unknown project, no owner either", obj(models.KindRack, 2, func(o *Obj) { o.ProjectID = 99 }), 99, false},
		{"internal, with a relation to it", tagged(models.KindRack, "internal", "acme::srv"), 1, true},
		{"internal, a relation to another", tagged(models.KindRack, "internal", "vega::srv"), 1, false},
		{"a tag only starting with its tag", tagged(models.KindServer, "acme"), 1, false},
		{"internal, nothing to it", tagged(models.KindServer, "internal"), 1, false},
		{"::vm relation", tagged(models.KindServer, "internal", "vega::vm"), 2, true},
	} {
		if got := m(c.o, Filter{Project: c.project}); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestMatchesTag(t *testing.T) {
	for _, c := range []struct {
		name string
		o    Obj
		tag  string
		want bool
	}{
		{"own tag", obj(models.KindServer, 2, func(o *Obj) { o.ProjectID, o.Tags = 2, []string{"noc"} }), "noc", true},
		{"its project's tag", mine, "acme", true},
		{"a tag of its project", mine, "noc", true},
		{"by relation", obj(models.KindServer, 2, func(o *Obj) { o.Tags = []string{"internal", "acme::vm"} }), "acme", true},
		{"shared rack by relation", obj(models.KindRack, 2, func(o *Obj) { o.Tags = []string{"internal", "acme::srv"} }), "acme", true},
		{"exact relation tag", obj(models.KindServer, 2, func(o *Obj) { o.Tags = []string{"internal", "acme::vm"} }), "acme::vm", true},
		{"wrong relation kind", obj(models.KindServer, 2, func(o *Obj) { o.Tags = []string{"internal", "acme::srv"} }), "acme", false},
		{"neither", mine, "vega", false},
		{"project without tags", obj(models.KindServer, 2, func(o *Obj) { o.ProjectID = 2 }), "noc", false},
		{"no project", obj(models.KindServer, 2, func(o *Obj) { o.Tags = []string{"internal"} }), "noc", false},
	} {
		if got := m(c.o, Filter{Tag: c.tag}); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestMatchesName(t *testing.T) {
	for name, want := range map[string]bool{"db": true, "B-0": true, "DB-02": false} {
		if got := m(mine, Filter{Name: name}); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestMatchesFreeU(t *testing.T) {
	for _, c := range []struct {
		name  string
		o     Obj
		freeU float64
		want  bool
	}{
		{"mounted, enough", mine, 4, false},
		{"mounted, not enough", mine, 4.5, false},
		{"the rack itself", obj(models.KindRack, 10, nil), 0, true},
		{"outside any rack", obj(models.KindServer, 3, nil), 0, false},
	} {
		if got := m(c.o, Filter{FreeU: &c.freeU}); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestMatchesPower(t *testing.T) {
	w := func(v float64) func(*Obj) { return func(o *Obj) { o.Watts = &v } }
	for _, c := range []struct {
		name  string
		o     Obj
		power float64
		want  bool
	}{
		{"at the bound", obj(models.KindServer, 3, w(100)), 100, true},
		{"under", obj(models.KindServer, 3, w(99)), 100, false},
		{"none declared, bound 0", obj(models.KindServer, 3, nil), 0, false},
		{"power-supply load", obj(models.KindPowerSupply, 3, w(0)), 0, true},
	} {
		if got := m(c.o, Filter{Power: &c.power}); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestMatchesReservation(t *testing.T) {
	o := obj(models.KindServer, 3, func(o *Obj) { o.ReservationFrom, o.ReservationTo = ts("2027-01-01"), ts("2027-02-01") })
	if m(o, Filter{Reservation: ResNone}) || !m(o, Filter{Reservation: ResUpcoming}) {
		t.Fatal("reservation")
	}
}

func TestMatchesAll(t *testing.T) {
	negative, ninetyNine, zero := -1.0, 99.0, 0.0
	for _, c := range []struct {
		f    Filter
		want bool
	}{
		{Filter{Project: 1, Name: "db", Tag: "noc", FreeU: &negative}, true},
		{Filter{Project: 1, Name: "zz"}, false},
		{Filter{Project: 2, Name: "db"}, false},
		{Filter{Name: "db", Tag: "x"}, false},
		{Filter{Name: "db", FreeU: &ninetyNine}, false},
		{Filter{Name: "db", Power: &zero}, false},
		{Filter{Name: "db", Reservation: ResActive}, false},
	} {
		if got := m(mine, c.f); got != c.want {
			t.Errorf("%+v: %v", c.f, got)
		}
	}
}

func scopeEntries() []Obj {
	rack := func(id, project uint, height int) Obj {
		return obj(models.KindRack, id, func(o *Obj) {
			o.ProjectID, o.Height, o.ParentType, o.ParentID = project, height, models.KindRackSpace, id
		})
	}
	srv := func(id, rackID, project uint, u float64) Obj {
		return obj(models.KindServer, id, func(o *Obj) {
			o.ProjectID, o.ParentType, o.ParentID, o.UPosition, o.SizeU, o.Rails = project, models.KindRack, rackID, &u, 2, []string{"front", "rear"}
		})
	}
	return []Obj{rack(1, 1, 10), rack(2, 2, 10), rack(3, 2, 6), srv(11, 2, 1, 1), srv(12, 1, 2, 1), obj(models.KindNonRackEquipment, 20, func(o *Obj) { o.ProjectID = 1 })}
}

func keys[K comparable](m map[K]bool) []K {
	var out []K
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	return out
}

func TestScope(t *testing.T) {
	objs := scopeEntries()
	s := ScopeOf(objs, projects, Filter{Project: 1}, "2026-01-01")
	items := keys(s.Items)
	slices.Sort(items)
	racks := keys(s.Racks)
	slices.Sort(racks)
	if !slices.Equal(items, []string{"non-rack-equipment:20", "rack:1", "server:11"}) || !slices.Equal(racks, []uint{1, 2}) {
		t.Fatal(items, racks)
	}
	var in []string
	for _, o := range objs {
		if s.In(o) {
			in = append(in, o.Key())
		}
	}
	if !slices.Equal(in, []string{"rack:1", "rack:2", "server:11", "non-rack-equipment:20"}) {
		t.Fatal(in)
	}
	lit := keys(s.Lit(objs))
	slices.Sort(lit)
	if !slices.Equal(lit, []string{"rack-space:1", "rack-space:2", "rack:2", "stock-area:1"}) {
		t.Fatal(lit)
	}
}

func TestScopeFreeU(t *testing.T) {
	seven := 7.0
	s := ScopeOf(scopeEntries(), projects, Filter{FreeU: &seven}, "2026-01-01")
	if !maps.Equal(s.Free, map[uint]float64{1: 8, 2: 8, 3: 6}) {
		t.Fatal(s.Free)
	}
	racks := keys(s.Racks)
	slices.Sort(racks)
	items := keys(s.Items)
	slices.Sort(items)
	if !slices.Equal(racks, []uint{1, 2}) || !slices.Equal(items, []string{"rack:1", "rack:2"}) {
		t.Fatal(racks, items)
	}
}

func TestScopeDate(t *testing.T) {
	dated := []Obj{obj(models.KindServer, 1, func(o *Obj) { o.ReservationTo = ts("2026-03-01") })}
	if n := len(ScopeOf(dated, projects, Filter{Reservation: ResExpired}, "2026-03-02").Items); n != 1 {
		t.Fatal(n)
	}
	if n := len(ScopeOf(dated, projects, Filter{Reservation: ResExpired}, "2026-03-01").Items); n != 0 {
		t.Fatal(n)
	}
}

func TestColorOf(t *testing.T) {
	var ps []Project
	names := []string{"red", "yellow", "orange", "light-blue", "dark-blue", "light-green", "dark-green", "purple", "pink", "brown"}
	for i, c := range names {
		ps = append(ps, Project{ID: uint(i + 1), Color: c})
	}
	want := []string{"#e53935", "#fbc02d", "#fb8c00", "#29b6f6", "#1565c0", "#7cb342", "#2e7d32", "#8e24aa", "#ec407a", "#8d5524"}
	for i := range names {
		if got := ColorOf(uint(i+1), ps); got != want[i] {
			t.Errorf("%s: %s", names[i], got)
		}
	}
	if ColorOf(0, ps) != NoProject || ColorOf(99, ps) != NoProject || ColorOf(1, []Project{{ID: 1, Color: "black"}}) != NoProject {
		t.Fatal("grey")
	}
	if !slices.Equal(slices.Sorted(maps.Keys(Colors)), slices.Sorted(slices.Values(models.Colors))) {
		t.Fatal("color names differ from models.Colors")
	}
}

func TestFillOf(t *testing.T) {
	ps := []Project{{ID: 1, Color: "dark-blue"}, {ID: 2, Color: "yellow"}, {ID: 3, Color: "black"}}
	for _, tt := range []struct {
		id        uint
		fill, ink string
	}{{1, "#1565c0", "#fff"}, {2, "#fbc02d", "#000"}, {3, NoProject, "#000"}, {0, NoProject, "#000"}, {99, NoProject, "#000"}} {
		if f, i := FillOf(tt.id, ps); f != tt.fill || i != tt.ink {
			t.Errorf("%d: %s %s", tt.id, f, i)
		}
	}
}

// Ink duplicates the frontend's INK_ON (Go cannot import it, nor embed a file
// outside its package): read the TypeScript table and require the same pairs.
func TestInkMatchesFrontend(t *testing.T) {
	src, err := os.ReadFile("../../frontend/src/lib/scope.ts")
	if err != nil {
		t.Fatal(err)
	}
	body := regexp.MustCompile(`(?s)export const INK_ON[^{]*\{(.*?)\n\};`).FindSubmatch(src)
	if body == nil {
		t.Fatal("INK_ON not found in scope.ts")
	}
	ts := map[string]string{}
	for _, m := range regexp.MustCompile(`'?([a-z-]+)'?: '(#[0-9a-f]+)'`).FindAllSubmatch(body[1], -1) {
		ts[string(m[1])] = string(m[2])
	}
	neutral := regexp.MustCompile(`NEUTRAL = \{ fill: '(#[0-9a-f]+)', ink: '(#[0-9a-f]+)' \}`).FindSubmatch(src)
	if neutral == nil {
		t.Fatal("NEUTRAL not found in scope.ts")
	}
	ts[string(neutral[1])] = string(neutral[2])
	if !maps.Equal(ts, Ink) {
		t.Fatalf("frontend %v\n      go %v", ts, Ink)
	}
}

func TestLargestFreeRun(t *testing.T) {
	position := 3.5
	contents := []Obj{{UPosition: &position, SizeU: 2, Rails: []string{"rear"}}}
	if got := LargestFreeRun(7, contents); got != 2.5 {
		t.Errorf("LargestFreeRun = %v, want 2.5", got)
	}
	if got := FreeU(7, contents); got != 5 {
		t.Errorf("FreeU = %v, want 5", got)
	}
}

func TestContentsByRackPreservesInventoryOrder(t *testing.T) {
	rack := Obj{ID: 8, Kind: models.KindRack}
	rear := Obj{ID: 21, Kind: models.KindPowerSupply, ParentType: models.KindRack, ParentID: rack.ID}
	front := Obj{ID: 3, Kind: models.KindServer, ParentType: models.KindRack, ParentID: rack.ID}
	inStock := Obj{ID: 5, Kind: models.KindServer, ParentType: models.KindStockArea, ParentID: rack.ID}
	elsewhere := Obj{ID: 6, Kind: models.KindEquipment, ParentType: models.KindRack, ParentID: 9}
	got := ContentsByRack([]Obj{rear, rack, inStock, elsewhere, front})
	if len(got) != 2 || len(got[rack.ID]) != 2 || got[rack.ID][0].ID != rear.ID || got[rack.ID][1].ID != front.ID ||
		len(got[9]) != 1 || got[9][0].ID != elsewhere.ID {
		t.Fatalf("unexpected contents: %+v", got)
	}
}
