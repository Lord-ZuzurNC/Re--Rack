package report

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/pdf"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/render"
)

func export(t *testing.T, db *gorm.DB, view string, q ViewQuery) (pdf.Doc, render.Drawing) {
	t.Helper()
	d, dr, err := ExportView(db, now, view, q)
	if err != nil {
		t.Fatal(err)
	}
	return d, dr
}

func labels(d render.Drawing) []string {
	var out []string
	for _, l := range d.Labels {
		out = append(out, l.Text)
	}
	return out
}

// TestDeviceList: device-list's rows are the filter's in-scope set, in the
// live table's columns, sorted as sortRows does: numbers in numeric order, a
// tie kept in inventory order, descending the ascending order reversed.
func TestDeviceList(t *testing.T) {
	w := newWorld(t)
	row := map[string]string{
		"ra":      "ra|rack|ra|12U|rs1|R1|HQ|A",
		"ri":      "ri|rack|ri|12U|rs2|R1|HQ|none (internal)",
		"rc":      "rc|rack|rc|6U||R1|HQ|C",
		"a-db":    "a-db|server|ra|U1|rs1|R1|HQ|A",
		"vm-host": "vm-host|server|ri|U5|rs2|R1|HQ|none (internal)",
		"b-app":   "b-app|server|ri|U1|rs2|R1|HQ|B",
		"c-box":   "c-box|server|rc|U1||R1|HQ|C",
		"c-ws":    "c-ws|non-rack-equipment||||R1|HQ|C",
	}
	rowsOf := func(names ...string) []string {
		var out []string
		for _, n := range names {
			out = append(out, row[n])
		}
		return out
	}
	two := 2.0
	for _, tt := range []struct {
		what  string
		q     ViewQuery
		title string
		rows  []string
	}{
		{"everything, by name", ViewQuery{}, "8 objects in scope, by name ascending",
			rowsOf("a-db", "b-app", "c-box", "c-ws", "ra", "rc", "ri", "vm-host")},
		{"A's scope, by name descending", ViewQuery{Filter: render.Filter{Project: w.a.ID}, Sort: "name", Desc: true}, "4 objects in scope, by name descending",
			rowsOf("vm-host", "ri", "ra", "a-db")},
		{"by rack height: empty first, 6U before 12U, U1 ties in inventory order", ViewQuery{Sort: "height"}, "8 objects in scope, by rack height ascending",
			rowsOf("c-ws", "rc", "ra", "ri", "a-db", "b-app", "c-box", "vm-host")},
		{"by rack height descending: the ascending order reversed", ViewQuery{Sort: "height", Desc: true}, "8 objects in scope, by rack height descending",
			rowsOf("vm-host", "c-box", "b-app", "a-db", "ri", "ra", "rc", "c-ws")},
		{"by project: c-box's rack in scope too, ties in inventory order", ViewQuery{Filter: render.Filter{Name: "c-"}, Sort: "project"}, "3 objects in scope, by project ascending", rowsOf("rc", "c-box", "c-ws")},
		{"free U: racks with 2 free and what is in them", ViewQuery{Filter: render.Filter{FreeU: &two, Tag: "internal"}, Sort: "kind"}, "2 objects in scope, by kind ascending",
			rowsOf("ri", "vm-host")},
		{"nothing", ViewQuery{Filter: render.Filter{Name: "zzz"}}, "0 objects in scope, by name ascending", nil},
		{"only the kinds asked for: no rack holding them", ViewQuery{Filter: render.Filter{Project: w.a.ID}, Kinds: []models.Kind{models.KindServer, models.KindNonRackEquipment}}, "2 objects in scope, by name ascending",
			rowsOf("a-db", "vm-host")},
	} {
		d, dr := export(t, w.db, DeviceList, tt.q)
		if d.Title != "Device list" || !d.Landscape || dr.SVG != nil || len(d.Tables) != 1 || len(d.Views) != 0 {
			t.Fatalf("%s: %+v", tt.what, d)
		}
		tb := d.Tables[0]
		if tb.Title != tt.title || tb.Empty != "Nothing in scope." || strings.Join(tb.Header, "|") != "Name|Kind|Rack|Rack height|Rack-space|Room|Building|Project" {
			t.Errorf("%s: %q %q %q", tt.what, tb.Title, tb.Empty, tb.Header)
		}
		want(t, tt.what, rows(tb), tt.rows)
	}
	// Not-Rackable only: Location (its stock-area or table) instead of the rack columns, sortable.
	d, _ := export(t, w.db, DeviceList, ViewQuery{Kinds: []models.Kind{models.KindNonRackEquipment}, Sort: "location", Desc: true})
	if tb := d.Tables[0]; strings.Join(tb.Header, "|") != "Name|Location|Room|Building|Project" || tb.Title != "1 object in scope, by location descending" {
		t.Errorf("not-rackable: %q %q", tb.Title, tb.Header)
	}
	want(t, "not-rackable", rows(d.Tables[0]), []string{"c-ws|dock|R1|HQ|C"})
	// Racks only: no Rack (its own name) nor Kind; Rackable only: no Rack-space; and a
	// list sorted on a column it dropped is refused, as any unknown column.
	for _, tt := range []struct {
		kinds  []models.Kind
		header string
	}{
		{[]models.Kind{models.KindRack}, "Name|Rack height|Rack-space|Room|Building|Project"},
		{[]models.Kind{models.KindServer, models.KindEquipment, models.KindPowerSupply}, "Name|Kind|Rack|Rack height|Room|Building|Project"},
	} {
		d, _ := export(t, w.db, DeviceList, ViewQuery{Kinds: tt.kinds})
		if h := strings.Join(d.Tables[0].Header, "|"); h != tt.header {
			t.Errorf("%v: %q", tt.kinds, h)
		}
	}
	if _, _, err := ExportView(w.db, time.Now(), DeviceList, ViewQuery{Kinds: []models.Kind{models.KindRack}, Sort: "kind"}); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("racks sorted on kind: %v", err)
	}
	// On the rack's frame, no U position: 0U.
	w.create(&models.PowerSupply{Base: models.Base{Name: "pdu"}, Parent: inRack(w.ra), OutletCount: 4, SocketType: models.SocketTypes[0], SizeU: 1, MountMode: ptr(models.Mount0U)})
	d, _ = export(t, w.db, DeviceList, ViewQuery{Filter: render.Filter{Name: "pdu"}})
	want(t, "0U", rows(d.Tables[0]), []string{"pdu|power-supply|ra|0U|rs1|R1|HQ|none (internal)", "ra|rack|ra|12U|rs1|R1|HQ|A"})
}

func TestGlobalVisual(t *testing.T) {
	w := newWorld(t)
	annex := models.Building{Base: models.Base{Name: "Annex"}}
	w.create(&annex)
	for _, tt := range []struct {
		what   string
		q      ViewQuery
		title  string
		rows   []string
		lit    int // rack-spaces lit
		labels []string
	}{
		{"no state: the first building's first floor", ViewQuery{}, "Global visual: HQ / F1",
			[]string{"rack|ra|rs1|R1", "rack|ri|rs2|R1", "rack|rc|dock|R1", "non-rack-equipment|c-ws|dock|R1"}, 2, []string{"R1", "dock", "ra", "ri"}},
		{"B's scope: ri only", ViewQuery{Filter: render.Filter{Project: w.b.ID}, Floor: w.f1.ID}, "Global visual: HQ / F1", []string{"rack|ri|rs2|R1"}, 1, []string{"R1", "dock", "ra", "ri"}},
		{"floor F2", ViewQuery{Floor: w.f2.ID}, "Global visual: HQ / F2", nil, 0, []string{"R2", "rs3"}},
		{"an unknown building: the first, with its floor", ViewQuery{Building: 99, Floor: w.f2.ID}, "Global visual: HQ / F2", nil, 0, []string{"R2", "rs3"}},
		{"a floor not in the building: its first", ViewQuery{Building: w.f1.BuildingID, Floor: 99}, "Global visual: HQ / F1", nil, 0, nil},
	} {
		d, dr := export(t, w.db, GlobalVisual, tt.q)
		if d.Title != tt.title {
			t.Errorf("%s: title %q", tt.what, d.Title)
		}
		if tt.labels == nil {
			continue
		}
		where := strings.TrimPrefix(tt.title, "Global visual: ")
		if len(d.Views) != 1 || d.Views[0].Title != where || len(d.Views[0].Drawings) != 1 || string(d.Views[0].Drawings[0].SVG) != string(dr.SVG) {
			t.Fatalf("%s: views %+v", tt.what, d.Views)
		}
		floor := where[strings.Index(where, "/ ")+2:]
		if len(d.Tables) != 1 || d.Tables[0].Title != "In scope on "+floor || d.Tables[0].Empty != "Nothing in scope on this floor." ||
			strings.Join(d.Tables[0].Header, "|") != "Kind|Name|Holder|Room" {
			t.Errorf("%s: table %+v", tt.what, d.Tables)
		}
		want(t, tt.what+": in scope", rows(d.Tables[0]), tt.rows)
		want(t, tt.what+": labels", labels(dr), tt.labels)
		if n := strings.Count(string(dr.SVG), `fill="#c4c9cf"`); n != tt.lit {
			t.Errorf("%s: %d rack-space(s) lit, want %d", tt.what, n, tt.lit)
		}
	}
	// A rack-space's front edge is its rack's project color (SPEC §10), as in
	// every other view: A's ra red, the internal ri grey; an empty one neutral.
	_, dr := export(t, w.db, GlobalVisual, ViewQuery{})
	for _, edge := range []string{render.Colors["red"], render.NoProject} {
		if !strings.Contains(string(dr.SVG), fmt.Sprintf(`stroke="%s" stroke-width="50"`, edge)) {
			t.Errorf("no rack-space edge in %s", edge)
		}
	}
	if _, dr := export(t, w.db, GlobalVisual, ViewQuery{Floor: w.f2.ID}); !strings.Contains(string(dr.SVG), `stroke="#555" stroke-width="50"`) {
		t.Error("empty rs3: no neutral edge")
	}
	if _, _, err := ExportView(w.db, now, GlobalVisual, ViewQuery{Building: annex.ID}); err == nil || err.Error() != "invalid: no floor to draw" {
		t.Errorf("a building without floors: %v", err)
	}
	empty, err := gorm.Open(sqlite.Open("file::memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := empty.AutoMigrate(models.Tables()...); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ExportView(empty, now, GlobalVisual, ViewQuery{}); err == nil || err.Error() != "invalid: no floor to draw" {
		t.Errorf("no building: %v", err)
	}
}

func TestRackView(t *testing.T) {
	w := newWorld(t)
	for _, tt := range []struct {
		what    string
		f       render.Filter
		views   []string
		outside []string
		width   float64
	}{
		{"everything: two racks to a page", render.Filter{}, []string{"Racks: ra, ri", "Racks: rc"}, []string{"non-rack-equipment|c-ws|stock-area"}, 3*render.RackW + 2*render.RowGap},
		{"C's scope", render.Filter{Project: w.c.ID}, []string{"Racks: rc"}, []string{"non-rack-equipment|c-ws|stock-area"}, render.RackW},
		{"a's server: its rack, nothing outside", render.Filter{Name: "a-db"}, []string{"Racks: ra"}, nil, render.RackW},
	} {
		d, dr := export(t, w.db, RackView, ViewQuery{Filter: tt.f})
		var views []string
		for _, v := range d.Views {
			views = append(views, v.Title)
		}
		want(t, tt.what+": views", views, tt.views)
		if d.Title != "Rack view" || len(d.Tables) != 1 || d.Tables[0].Title != "In scope outside any rack" || d.Tables[0].Empty != "Nothing." ||
			strings.Join(d.Tables[0].Header, "|") != "Kind|Name|In" {
			t.Errorf("%s: %+v", tt.what, d)
		}
		want(t, tt.what+": outside", rows(d.Tables[0]), tt.outside)
		if dr.W != tt.width {
			t.Errorf("%s: width %g, want %g", tt.what, dr.W, tt.width)
		}
		if l := d.Lines[2]; l != models.Plural(int64(len(strings.Split(strings.Join(views, ","), ","))), "rack")+" in scope." {
			t.Errorf("%s: %q", tt.what, l)
		}
	}
	// a-db's rack: its header, a-db lit, nothing else in it.
	_, dr := export(t, w.db, RackView, ViewQuery{Filter: render.Filter{Name: "a-db"}})
	want(t, "ra labels", labels(dr), append([]string{"ra: 12U, 4-posts, 11 U free", "Front", "Rear", "a-db", "a-db"}, "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"))
	d, dr := export(t, w.db, RackView, ViewQuery{Filter: render.Filter{Name: "zzz"}})
	if len(d.Views) != 0 || d.Lines[2] != "0 racks in scope." || dr.W != render.RackW || dr.H != render.Header ||
		len(dr.Labels) != 1 || dr.Labels[0] != (render.Label{Text: "No rack in scope.", W: render.RackW, H: render.Header}) {
		t.Errorf("no rack: %+v %+v", d, dr)
	}
}

func TestExportViewLines(t *testing.T) {
	w := newWorld(t)
	d, _ := export(t, w.db, DeviceList, ViewQuery{Filter: render.Filter{Project: w.a.ID}})
	want(t, "lines", d.Lines, []string{"Generated 30 Nov 2026 10:00 UTC.", "Filter: project A (" + w.a.Tag + ")."})
	for _, tt := range []struct {
		view, sort, err string
	}{
		{"bogus", "", `invalid: no view "bogus"`},
		{DeviceList, "bogus", `invalid: no column "bogus" to sort on`},
	} {
		if _, _, err := ExportView(w.db, now, tt.view, ViewQuery{Sort: tt.sort}); err == nil || err.Error() != tt.err {
			t.Errorf("%s %s: %v", tt.view, tt.sort, err)
		}
	}
}

func TestDescribe(t *testing.T) {
	one, half := 1.0, 0.5
	ps := []models.Project{{ProjectName: "A", Tag: "a"}, {ProjectName: "B", Tag: "b"}}
	ps[0].ID, ps[1].ID = 1, 2
	for _, tt := range []struct {
		f    render.Filter
		want string
	}{
		{render.Filter{}, "Filter: none."},
		{render.Filter{Project: 2}, "Filter: project B (b)."},
		{render.Filter{Project: 9}, "Filter: project #9."},
		{render.Filter{Project: 1, Tag: "t", Name: "x", FreeU: &one, Power: &half, Reservation: "active"},
			`Filter: project A (a), tag t, name contains "x", free U at least 1, power at least 0.5 W, reservation active.`},
	} {
		if got := describe(tt.f, ps); got != tt.want {
			t.Errorf("%+v: %q, want %q", tt.f, got, tt.want)
		}
	}
}

// TestGlobalVisualPowerLine: ra's power-supply (0U) cabled to a placed socket
// draws one yellow line from rs1's face toward the socket (its bottom: the
// socket is below) to the socket; an unplaced socket, or a power-supply out of
// any rack, draws none.
func TestGlobalVisualPowerLine(t *testing.T) {
	w := newWorld(t)
	line := `stroke="` + render.PowerInk + `"`
	count := func() int {
		_, dr := export(t, w.db, GlobalVisual, ViewQuery{})
		return strings.Count(string(dr.SVG), line)
	}
	var r1 models.Room
	w.db.Where("name = ?", "R1").First(&r1)
	placed := models.PowerSocket{Base: models.Base{Name: "wall"}, InRoom: models.InRoom{RoomID: r1.ID}, Position: models.Position{X: ptr(1000.0), Y: ptr(3000.0)}, Type: models.SocketTypes[0]}
	unplaced := models.PowerSocket{Base: models.Base{Name: "loose"}, InRoom: models.InRoom{RoomID: r1.ID}, Type: models.SocketTypes[0]}
	zero := models.Mount0U
	pdu := models.PowerSupply{Base: models.Base{Name: "pdu"}, Parent: inRack(w.ra), OutletCount: 4, SocketType: models.SocketTypes[0], SizeU: 1, MountMode: &zero}
	spare := models.PowerSupply{Base: models.Base{Name: "spare"}, Parent: models.Parent{ParentType: models.KindStockArea, ParentID: w.stock.ID}, OutletCount: 4, SocketType: models.SocketTypes[0], SizeU: 1}
	w.create(&placed, &unplaced, &pdu, &spare)
	w.create(&models.PowerCable{ConsumerKind: models.KindPowerSupply, ConsumerID: spare.ID, ProviderKind: models.KindPowerSocket, ProviderID: placed.ID})
	if n := count(); n != 0 {
		t.Fatalf("%d line(s) before the rack's power-supply is cabled", n)
	}
	w.create(&models.PowerCable{ConsumerKind: models.KindPowerSupply, ConsumerID: pdu.ID, ProviderKind: models.KindPowerSocket, ProviderID: unplaced.ID})
	if n := count(); n != 0 {
		t.Fatalf("%d line(s) to an unplaced socket", n)
	}
	w.create(&models.PowerCable{ConsumerKind: models.KindPowerSupply, ConsumerID: pdu.ID, ProviderKind: models.KindPowerSocket, ProviderID: placed.ID})
	_, dr := export(t, w.db, GlobalVisual, ViewQuery{})
	// rs1 is at (1000, 1000) in R1, whose origin is (0, 0): its footprint ends at y 1500.
	wantLine := `<line x1="1000" y1="1500" x2="1000" y2="3000" ` + line + ` stroke-width="30" stroke-linecap="round" opacity="1"/>`
	if !strings.Contains(string(dr.SVG), wantLine) || strings.Count(string(dr.SVG), line) != 1 {
		t.Errorf("want one %s in\n%s", wantLine, dr.SVG)
	}
}
