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
// live table's columns, sorted as sortRows does: numbers in numeric order, blanks
// last in both directions and ties by name.
func TestDeviceList(t *testing.T) {
	w := newWorld(t)
	row := map[string]string{
		"ra":      "ra|Rack|||12U|11U|rs1|R1|HQ|A",
		"ri":      "ri|Rack|||12U|7U|rs2|R1|HQ|Internal",
		"rc":      "rc|Rack|||6U|5U||R1|HQ|C",
		"a-db":    "a-db|Server|ra|U1|1U||rs1|R1|HQ|A",
		"vm-host": "vm-host|Server|ri|U5|1U||rs2|R1|HQ|Internal",
		"b-app":   "b-app|Server|ri|U1|1U||rs2|R1|HQ|B",
		"c-box":   "c-box|Server|rc|U1|1U|||R1|HQ|C",
		"c-ws":    "c-ws|Non-rack equipment||||||R1|HQ|C",
	}
	rowsOf := func(names ...string) []string {
		var out []string
		for _, n := range names {
			out = append(out, row[n])
		}
		return out
	}
	two := 2.0
	full := "Name|Kind|Rack|Position|Size|Free U|Rack space|Room|Building|Project"
	for _, tt := range []struct {
		what   string
		q      ViewQuery
		title  string
		header string
		rows   []string
	}{
		{"everything, by name", ViewQuery{}, "8 rows", full,
			rowsOf("a-db", "b-app", "c-box", "c-ws", "ra", "rc", "ri", "vm-host")},
		{"A's scope, by name descending", ViewQuery{Filter: render.Filter{Project: w.a.ID}, Sort: "name", Desc: true}, "4 rows", full,
			rowsOf("vm-host", "ri", "ra", "a-db")},
		{"by size: empty last, ties by name", ViewQuery{Sort: "size"}, "8 rows", full,
			rowsOf("a-db", "b-app", "c-box", "vm-host", "rc", "ra", "ri", "c-ws")},
		{"by size descending: empty last, ties by name", ViewQuery{Sort: "size", Desc: true}, "8 rows", full,
			rowsOf("ra", "ri", "rc", "a-db", "b-app", "c-box", "vm-host", "c-ws")},
		{"by free U: 5U, 7U and 11U", ViewQuery{Sort: "free", Desc: true}, "8 rows", full,
			rowsOf("ra", "ri", "rc", "a-db", "b-app", "c-box", "c-ws", "vm-host")},
		{"by project: All only matches the object name", ViewQuery{Filter: render.Filter{Name: "c-"}, Sort: "project"}, "2 rows", "Name|Kind|Rack|Position|Size|Room|Building|Project", []string{"c-box|Server|rc|U1|1U|R1|HQ|C", "c-ws|Non-rack equipment||||R1|HQ|C"}},
		{"free U: racks with a contiguous run of at least 2U", ViewQuery{Filter: render.Filter{FreeU: &two, Tag: "internal"}, Sort: "kind"}, "1 row", "Name|Kind|Size|Free U|Rack space|Room|Building|Project",
			[]string{"ri|Rack|12U|7U|rs2|R1|HQ|Internal"}},
		{"nothing", ViewQuery{Filter: render.Filter{Name: "zzz"}}, "0 rows", "Name|Kind|Rack|Position|Size|Free U|Rack space|Room|Building|Reservation|Power|Project", nil},
		{"only the kinds asked for: no rack holding them", ViewQuery{Filter: render.Filter{Project: w.a.ID}, Kinds: []models.Kind{models.KindServer, models.KindNonRackEquipment}}, "2 rows", "Name|Kind|Rack|Position|Size|Rack space|Room|Building|Project",
			[]string{"a-db|Server|ra|U1|1U|rs1|R1|HQ|A", "vm-host|Server|ri|U5|1U|rs2|R1|HQ|Internal"}},
	} {
		d, dr := export(t, w.db, DeviceList, tt.q)
		if d.Title != "Device list" || !d.Landscape || dr.SVG != nil || len(d.Tables) != 1 || len(d.Views) != 0 {
			t.Fatalf("%s: %+v", tt.what, d)
		}
		tb := d.Tables[0]
		if tb.Title != tt.title || tb.Empty != "Nothing to export." || strings.Join(tb.Header, "|") != tt.header {
			t.Errorf("%s: %q %q %q", tt.what, tb.Title, tb.Empty, tb.Header)
		}
		want(t, tt.what, rows(tb), tt.rows)
	}
	// Not-Rackable only: Location (its stock-area or table) instead of the rack columns, sortable.
	d, _ := export(t, w.db, DeviceList, ViewQuery{Kinds: []models.Kind{models.KindNonRackEquipment}, Sort: "location", Desc: true})
	if tb := d.Tables[0]; strings.Join(tb.Header, "|") != "Name|Location|Room|Building|Project" || tb.Title != "1 row" {
		t.Errorf("not-rackable: %q %q", tb.Title, tb.Header)
	}
	want(t, "not-rackable", rows(d.Tables[0]), []string{"c-ws|dock|R1|HQ|C"})
	// Racks only: no Rack (its own name) nor Kind; Rackable only: no Rack space; and a
	// list sorted on a column it dropped is refused, as any unknown column.
	for _, tt := range []struct {
		kinds  []models.Kind
		header string
	}{
		{[]models.Kind{models.KindRack}, "Name|Size|Free U|Rack space|Room|Building|Project"},
		{[]models.Kind{models.KindServer, models.KindEquipment, models.KindPowerSupply}, "Name|Kind|Rack|Position|Size|Room|Building|Project"},
	} {
		d, _ := export(t, w.db, DeviceList, ViewQuery{Kinds: tt.kinds})
		if h := strings.Join(d.Tables[0].Header, "|"); h != tt.header {
			t.Errorf("%v: %q", tt.kinds, h)
		}
	}
	if _, _, err := ExportView(w.db, time.Now(), DeviceList, ViewQuery{Kinds: []models.Kind{models.KindRack}, Sort: "kind"}); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("racks sorted on kind: %v", err)
	}
	// A reservation shows its end as a date and sorts on the date, not its text: 9 Dec before 11 Dec before 6 Jan.
	for name, day := range map[string]string{"a-db": "2026-12-11", "b-app": "2027-01-06", "c-box": "2026-12-09"} {
		at, _ := time.Parse(time.DateOnly, day)
		w.db.Model(&models.Server{}).Where("name = ?", name).Update("reservation_to", at)
	}
	d, _ = export(t, w.db, DeviceList, ViewQuery{Filter: render.Filter{Reservation: render.ResActive}, Kinds: []models.Kind{models.KindServer}, Sort: "reservation"})
	want(t, "by reservation", rows(d.Tables[0]), []string{"c-box|Server|rc|U1|1U||R1|HQ|until 9 Dec 2026|C", "a-db|Server|ra|U1|1U|rs1|R1|HQ|until 11 Dec 2026|A", "b-app|Server|ri|U1|1U|rs2|R1|HQ|until 6 Jan 2027|B"})
	// On the rack's frame, no U position: 0U.
	w.create(&models.PowerSupply{Base: models.Base{Name: "pdu"}, Parent: inRack(w.ra), OutletCount: 4, SocketType: models.SocketTypes[0], SizeU: 1, MountMode: ptr(models.Mount0U)})
	d, _ = export(t, w.db, DeviceList, ViewQuery{Filter: render.Filter{Name: "pdu"}})
	want(t, "0U", rows(d.Tables[0]), []string{"pdu|Power supply|ra|frame|0U|rs1|R1|HQ|Internal"})
}

func TestDeviceListSelection(t *testing.T) {
	w := newWorld(t)
	q := ViewQuery{
		Filter:   render.Filter{Project: w.a.ID},
		Selected: []string{fmt.Sprintf("rack:%d", w.ra.ID), fmt.Sprintf("rack:%d", w.rc.ID)},
	}
	d, _ := export(t, w.db, DeviceList, q)
	table := d.Tables[0]
	if table.Title != "1 of 4 rows selected" {
		t.Errorf("selection count: %q", table.Title)
	}
	q.Selected = q.Selected[1:]
	all, _ := export(t, w.db, DeviceList, q)
	if got := all.Tables[0]; got.Title != "4 rows" || len(got.Rows) != 4 {
		t.Errorf("hidden-only selection: %+v", got)
	}
	q.Filter.Name = "does-not-exist"
	empty, _ := export(t, w.db, DeviceList, q)
	if got := empty.Tables[0]; len(got.Rows) != 0 || !got.KeepHeader || got.Header[0] != "Name" {
		t.Errorf("no matches with hidden ticks: %+v", got)
	}
	if _, err := pdf.Build(empty); err != nil {
		t.Fatal(err)
	}
	want(t, "visible selected rack only", rows(table), []string{"ra|Rack|12U|11U|rs1|R1|HQ|A"})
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
			[]string{"Rack|ra|rs1|R1", "Rack|ri|rs2|R1", "Rack|rc|dock|R1", "Non-rack equipment|c-ws|dock|R1"}, 2, []string{"R1", "dock", "ra", "ri"}},
		{"B's scope: ri only", ViewQuery{Filter: render.Filter{Project: w.b.ID}, Floor: w.f1.ID}, "Global visual: HQ / F1", []string{"Rack|ri|rs2|R1"}, 1, []string{"R1", "dock", "ra", "ri"}},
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
		{"everything: two racks to a page", render.Filter{}, []string{"Racks: ra, ri", "Racks: rc"}, []string{"Non-rack equipment|c-ws|Stock area"}, 3*render.RackW + 2*render.RowGap},
		{"C's scope", render.Filter{Project: w.c.ID}, []string{"Racks: rc"}, []string{"Non-rack equipment|c-ws|Stock area"}, render.RackW},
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
	want(t, "ra labels", labels(dr), append([]string{"ra: 12U, 4-post, 11 U free", "Front", "Rear", "a-db", "a-db"}, "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "0U asked for · 11U largest unclaimed", "Pending request"))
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

func TestRackViewClaims(t *testing.T) {
	w := newWorld(t)
	for i, start := range []float64{2.5, 3, 5} {
		status := models.StatusPending
		if i == 2 {
			status = models.StatusRejected
		}
		w.create(&models.Request{ID: uint(42 + i), Type: models.RequestRackPosition, RackID: &w.ra.ID, ProjectID: w.b.ID, Status: status, ItemKind: models.KindServer, Item: []byte(fmt.Sprintf(`{"name":"new","u_position":%g,"size":1,"depth":"half","rail":"rear"}`, start))})
	}
	doc, svg := export(t, w.db, RackView, ViewQuery{Filter: render.Filter{Project: w.a.ID}})
	for _, drawing := range []render.Drawing{doc.Views[0].Drawings[0], svg} {
		body := string(render.Standalone(drawing))
		for _, expected := range []string{"#8839ef", "#eee3fd", "#42, #43", "11 U free", "1.5U asked for", "9U largest unclaimed", "Pending request"} {
			if !strings.Contains(body, expected) {
				t.Errorf("missing %q in %v", expected, labels(drawing))
			}
		}
		if strings.Contains(body, "#44") {
			t.Error("rejected claim shown")
		}
	}
	if _, err := pdf.Build(doc); err != nil {
		t.Fatal(err)
	}
}
