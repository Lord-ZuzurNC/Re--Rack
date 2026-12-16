package render

import (
	"slices"
	"strings"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func quadAt(x, y, w, h float64) []models.Point {
	return []models.Point{{X: x, Y: y}, {X: x + w, Y: y}, {X: x + w, Y: y + h}, {X: x, Y: y + h}}
}

func room(_, in uint) models.InRoom { return models.InRoom{RoomID: in} }
func inRoom(in uint) models.Parent  { return models.Parent{ParentType: models.KindRoom, ParentID: in} }

func pos(x, y float64) models.Position { return models.Position{X: &x, Y: &y} }

func wantSVG(t *testing.T, svg string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(svg, p) {
			t.Errorf("SVG lacks %s", p)
		}
	}
}

// Worked by hand: everything spans 0,0 to 5000,3000 mm, so with the 300 mm
// margin floored to the grid the drawing starts at -300,-300 and is
// 5600 x 3600; every label is shifted by +300,+300.
func TestFloorPlan(t *testing.T) {
	r1 := models.Room{Base: models.Base{ID: 1, Name: "R1"}, Shape: models.Shape{Corners: quadAt(1000, 1000, 3000, 2000)}}
	unplaced := models.Room{Base: models.Base{ID: 2, Name: "nowhere"}}
	p := Plan{
		Floor:  5,
		Walls:  []models.Point{{X: 0, Y: 0}, {X: 5000, Y: 0}, {X: 5000, Y: 3000}},
		Rooms:  []models.Room{r1, unplaced},
		Tables: []models.Table{{Base: models.Base{ID: 1, Name: "T1"}, InRoom: room(1, 1), Shape: models.Shape{Corners: quadAt(100, 100, 800, 500)}}, {Base: models.Base{ID: 9, Name: "lost"}, InRoom: room(9, 2), Shape: models.Shape{Corners: quadAt(0, 0, 1, 1)}}},
		StockAreas: []models.StockArea{{Base: models.Base{ID: 2, Name: "S1"}, Parent: inRoom(1), Shape: models.Shape{Corners: quadAt(2000, 1200, 800, 600)}}, {Base: models.Base{ID: 8, Name: "unshaped"}, Parent: inRoom(1)},
			// On the floor itself, outside any room: on the floor plan as stored; another floor's is not drawn.
			{Base: models.Base{ID: 10, Name: "hall"}, Parent: models.Parent{ParentType: models.KindFloor, ParentID: 5}, Shape: models.Shape{Corners: quadAt(100, 100, 500, 500)}},
			{Base: models.Base{ID: 11, Name: "upstairs"}, Parent: models.Parent{ParentType: models.KindFloor, ParentID: 6}, Shape: models.Shape{Corners: quadAt(100, 100, 500, 500)}}},
		RackSpaces: []models.RackSpace{
			{Base: models.Base{ID: 3, Name: "RS1"}, InRoom: room(3, 1), Position: pos(1500, 800), Orientation: 30},
			{Base: models.Base{ID: 4, Name: "RS2"}, InRoom: room(4, 1), Position: pos(500, 1500)},
			{Base: models.Base{ID: 5, Name: "unplaced"}, InRoom: room(5, 1)},
			{Base: models.Base{ID: 6, Name: "far"}, InRoom: room(6, 99), Position: pos(0, 0)},
		},
		Sockets: []models.PowerSocket{
			{Base: models.Base{ID: 6}, InRoom: room(6, 1), Position: pos(100, 1900), SharedSocket: true},
			{Base: models.Base{ID: 7}, InRoom: room(7, 1), Position: pos(200, 1900)},
			{Base: models.Base{ID: 8}, InRoom: room(8, 1)},
		},
		Lit:       map[string]bool{"rack-space:3": true, "table:1": true},
		RackIn:    map[uint]string{3: "rack-a"},
		RackColor: map[uint]string{3: "#8e24aa"},
	}
	d := FloorPlan(p)
	if d.W != 5600 || d.H != 3600 {
		t.Fatalf("size %gx%g", d.W, d.H)
	}
	want := []Label{
		{"R1", 1350, 1350, 2900, 300, ""},
		{"T1", 1400, 1400, 800, 500, ""},
		{"S1", 3300, 2500, 800, 600, ""},
		{"hall", 400, 400, 500, 500, ""},
		{"rack-a", 2500, 1800, 600, 600, ""},
		{"RS2", 1500, 2500, 600, 600, ""},
	}
	if !slices.Equal(d.Labels, want) {
		t.Fatalf("labels\n%v\nwant\n%v", d.Labels, want)
	}
	svg := string(d.SVG)
	wantSVG(t, svg,
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 5600 3600"><rect width="5600" height="3600" fill="#fff"/>`,
		`<line x1="5600" y1="0" x2="5600" y2="3600" stroke="#e4e4e4" stroke-width="5"/>`,
		`<line x1="0" y1="3600" x2="5600" y2="3600" stroke="#e4e4e4" stroke-width="5"/>`,
		`<g transform="translate(300 300)">`,
		`<polyline points="0,0 5000,0 5000,3000" fill="none" stroke="#222" stroke-width="40"/>`,
		`<circle cx="5000" cy="3000" r="30" fill="#222"/>`,
		`<polygon points="1000,1000 4000,1000 4000,3000 1000,3000" fill="#3b6ea5" fill-opacity="0.2" stroke="#3b6ea5" stroke-width="20"/>`,
		`<polygon points="1100,1100 1900,1100 1900,1600 1100,1600" fill="#2e8b57" fill-opacity="0.2" stroke="#2e8b57" stroke-width="20" opacity="1"/>`,
		`<polygon points="3000,2200 3800,2200 3800,2800 3000,2800" fill="#b8860b" fill-opacity="0.2" stroke="#b8860b" stroke-width="20" opacity="0.25"/>`,
		`<g transform="translate(2500 1800) rotate(30)" opacity="1"><rect x="-300" y="-500" width="600" height="1000" fill="#c4c9cf" stroke="#555" stroke-width="20"/><line x1="-300" y1="-500" x2="300" y2="-500" stroke="#8e24aa" stroke-width="50"/></g>`, // its rack's project color
		`<line x1="-300" y1="-500" x2="300" y2="-500" stroke="#555" stroke-width="50"/></g>`,                                                                                                    // empty: neutral
		`<g transform="translate(1500 2500) rotate(0)" opacity="1"><rect x="-300" y="-500" width="600" height="1000" fill="#cde2d2" stroke="#555" stroke-width="20" stroke-dasharray="60 40"/>`, // empty: dashed, not dimmed
		`<circle cx="1100" cy="2900" r="60" fill="#000" stroke="#f33" stroke-width="40"/>`,
		`<circle cx="1200" cy="2900" r="60" fill="#000" stroke="#000" stroke-width="10"/>`,
		`<polygon transform="translate(1100 2900)" points="9,-45 -24,6 -1.2,6 -9,45 24,-6 1.2,-6" fill="#ffd400"/>`,
	)
	if n := strings.Count(svg, `stroke="#e4e4e4"`); n != 57+37 {
		t.Errorf("%d grid lines", n)
	}
	if n := strings.Count(svg, "<circle"); n != 3+2 {
		t.Errorf("%d circles", n)
	}
	if strings.Contains(svg, "<text") || !strings.HasPrefix(svg, `<svg xmlns="http://www.w3.org/2000/svg" viewBox=`) {
		t.Error("text or a root width in the SVG")
	}
	if n := strings.Count(svg, "<polygon points="); n != 4 {
		t.Errorf("%d polygons: the room without corners or the shapes without a room drawn", n)
	}
	if n := strings.Count(svg, `fill="#ffd400"`); n != 2 {
		t.Errorf("got %d socket bolts, want 2", n)
	}
}

func TestFloorPlanEmpty(t *testing.T) {
	d := FloorPlan(Plan{})
	if d.W != 600 || d.H != 600 || len(d.Labels) != 0 || strings.Contains(string(d.SVG), "polyline") {
		t.Fatal(d.W, d.H, d.Labels, string(d.SVG))
	}
}

// A rack-space reaches 500 mm around its centre whatever its rotation: near
// the room's edges, it is what bounds the plan.
func TestFloorPlanRackSpaceBounds(t *testing.T) {
	d := FloorPlan(Plan{
		Rooms:      []models.Room{{Base: models.Base{ID: 1}, Shape: models.Shape{Corners: quadAt(0, 0, 1000, 1000)}}},
		RackSpaces: []models.RackSpace{{InRoom: room(1, 1), Position: pos(100, 50)}, {InRoom: room(2, 1), Position: pos(950, 900)}},
	})
	// lo = (-400, -450) -> origin (-700, -800); hi = (1450, 1400) + 300.
	if d.W != 2450 || d.H != 2500 {
		t.Fatal(d.W, d.H)
	}
}

func TestBounds(t *testing.T) {
	lo, hi := bounds([]models.Point{{X: 5, Y: 1}, {X: 2, Y: 7}, {X: 9, Y: -3}})
	if lo != (models.Point{X: 2, Y: -3}) || hi != (models.Point{X: 9, Y: 7}) {
		t.Fatal(lo, hi)
	}
}

// Worked by hand: a 6U rack is 50 + 6·20 high, plus 10 below the faces, plus a
// 30 high 0U strip and 10 more when anything is 0U.
func TestRack(t *testing.T) {
	five, one := 5.0, 1.0
	rack := Obj{Kind: models.KindRack, ID: 9, Name: "r1", Height: 6, Shape: "4-posts"}
	a := Obj{Kind: models.KindServer, ID: 1, Name: "a", ProjectID: 1, UPosition: &five, SizeU: 2, Rails: []string{"front", "rear"}}
	b := Obj{Kind: models.KindEquipment, ID: 2, Name: "b", ProjectID: 2, UPosition: &one, SizeU: 1, Rails: []string{"rear"}}
	c := Obj{Kind: models.KindPowerSupply, ID: 3, Name: "c", SizeU: 1}
	e := Obj{Kind: models.KindPowerSupply, ID: 4, Name: "e", ProjectID: 1, SizeU: 1}
	s := Scope{Items: map[string]bool{"server:1": true, "power-supply:3": true}}
	d := Rack(rack, []Obj{a, b, c, e}, s, projects)
	if d.W != 350 || d.H != 220 {
		t.Fatalf("size %gx%g", d.W, d.H)
	}
	want := []Label{
		{"r1: 6U, 4-post, 3 U free", 0, 0, 350, 30, ""},
		{"Front", 0, 30, 160, 20, ""},
		{"Rear", 190, 30, 160, 20, ""},
		{"a", 0, 50, 160, 40, "#000"},
		{"b · rear", 0, 150, 160, 20, "#555"}, // the front face's ghost of b
		{"a", 190, 50, 160, 40, "#000"},
		{"b", 190, 150, 160, 20, "#000"},
		{"1", 160, 153, 30, 14, ""}, {"2", 160, 133, 30, 14, ""}, {"3", 160, 113, 30, 14, ""},
		{"4", 160, 93, 30, 14, ""}, {"5", 160, 73, 30, 14, ""}, {"6", 160, 53, 30, 14, ""},
		{"c", 0, 180, 175, 30, "#000"},
		{"e", 175, 180, 175, 30, "#000"},
	}
	if !slices.Equal(d.Labels, want) {
		t.Fatalf("labels\n%v\nwant\n%v", d.Labels, want)
	}
	svg := string(d.SVG)
	wantSVG(t, svg, `<rect x="1" y="151" width="158" height="18" fill="#ececec" stroke="#888" stroke-width="1" stroke-dasharray="4 3"/>`)
	wantSVG(t, svg,
		`viewBox="0 0 350 220"><rect width="350" height="220" fill="#fff"/>`,
		`<rect x="0" y="50" width="160" height="120" fill="#fff" stroke="#4a5063" stroke-width="2"/>`,
		`<rect x="190" y="50" width="160" height="120" fill="#fff" stroke="#4a5063" stroke-width="2"/>`,
		`<line x1="0" y1="70" x2="160" y2="70" stroke="#ddd" stroke-width="0.5"/>`,
		`<line x1="190" y1="150" x2="350" y2="150"`,
		`<rect x="0" y="50" width="160" height="40" fill="#e53935" stroke="#000" stroke-opacity="0.35" stroke-width="1" opacity="1"/>`,
		`<rect x="190" y="150" width="160" height="20" fill="#ec407a" stroke="#000" stroke-opacity="0.35" stroke-width="1" opacity="0.3"/>`,
		`<rect x="0" y="180" width="175" height="30" fill="#9e9e9e" stroke="#000" stroke-opacity="0.35" stroke-width="1" opacity="1"/>`,
		`<rect x="175" y="180" width="175" height="30" fill="#e53935"`,
	)
	if n := strings.Count(svg, `stroke="#ddd"`); n != 2*5 {
		t.Errorf("%d U lines", n)
	}
}

func TestRackTwoPosts(t *testing.T) {
	d := Rack(Obj{Name: "two", Height: 6, Shape: "2-posts"}, nil, Scope{}, nil)
	if d.H != 180 || len(d.Labels) != 3+6 || d.Labels[2] != (Label{"2-post: no rear rails", 190, 98, 160, 20, ""}) {
		t.Fatal(d.H, d.Labels)
	}
	if strings.Contains(string(d.SVG), `<rect x="190" y="50"`) {
		t.Fatal("rear grid on two-post rack")
	}
	wantSVG(t, string(d.SVG), `<rect x="0" y="50" width="160" height="120" fill="#fff"`)
}

// A room and a table grown past 4 corners (SPEC §6) are drawn with every point,
// the table's offset by its room's first corner.
func TestFloorPlanPolygons(t *testing.T) {
	pent := []models.Point{{X: 0, Y: 0}, {X: 2000, Y: 0}, {X: 3000, Y: 1000}, {X: 2000, Y: 2000}, {X: 0, Y: 2000}}
	hex := []models.Point{{X: 100, Y: 100}, {X: 500, Y: 100}, {X: 700, Y: 300}, {X: 500, Y: 500}, {X: 100, Y: 500}, {X: 0, Y: 300}}
	d := FloorPlan(Plan{
		Rooms:  []models.Room{{Base: models.Base{ID: 1, Name: "R"}, Shape: models.Shape{Corners: pent}}},
		Tables: []models.Table{{Base: models.Base{ID: 1, Name: "T"}, InRoom: room(1, 1), Shape: models.Shape{Corners: hex}}},
	})
	wantSVG(t, string(d.SVG),
		`<polygon points="0,0 2000,0 3000,1000 2000,2000 0,2000" fill="#3b6ea5"`,
		`<polygon points="100,100 500,100 700,300 500,500 100,500 0,300" fill="#2e8b57"`,
	)
}

func TestFaceToward(t *testing.T) {
	// 600 x 1000 off the origin, centre (400, 700); as containment.test.ts.
	lo, hi := models.Point{X: 100, Y: 200}, models.Point{X: 700, Y: 1200}
	for _, tt := range []struct {
		what     string
		at, face models.Point
	}{
		{"above: top", models.Point{X: 450, Y: -300}, models.Point{X: 400, Y: 200}},
		{"below: bottom", models.Point{X: 350, Y: 1900}, models.Point{X: 400, Y: 1200}},
		{"left: left", models.Point{X: -500, Y: 750}, models.Point{X: 100, Y: 700}},
		{"right: right", models.Point{X: 1200, Y: 650}, models.Point{X: 700, Y: 700}},
		{"off a corner, further across: right", models.Point{X: 850, Y: 1300}, models.Point{X: 700, Y: 700}},
		{"off a corner, further up: top", models.Point{X: 0, Y: -200}, models.Point{X: 400, Y: 200}},
		{"a tie: vertical", models.Point{X: 1000, Y: 1700}, models.Point{X: 400, Y: 1200}},
		{"inside, nearer a side", models.Point{X: 150, Y: 700}, models.Point{X: 100, Y: 700}},
		{"the dead centre: bottom", models.Point{X: 400, Y: 700}, models.Point{X: 400, Y: 1200}},
	} {
		if got := FaceToward(lo, hi, tt.at); got != tt.face {
			t.Errorf("%s: %v, want %v", tt.what, got, tt.face)
		}
	}
}

func TestPowerLinks(t *testing.T) {
	obj := func(k models.Kind, id uint, parent models.Kind, pid uint) Obj {
		return Obj{Kind: k, ID: id, ParentType: parent, ParentID: pid}
	}
	// Rack 5 in rack-space 10, rack 6 in rack-space 11, rack 7 in a stock-area;
	// supplies 1, 2 in rack 5, 3 in rack 6, 4 in a stock-area, 8 in rack 7; a
	// server 1 in rack 5.
	objs := []Obj{
		obj(models.KindRack, 7, models.KindStockArea, 10), obj(models.KindRack, 5, models.KindRackSpace, 10), obj(models.KindRack, 6, models.KindRackSpace, 11),
		obj(models.KindPowerSupply, 1, models.KindRack, 5), obj(models.KindPowerSupply, 2, models.KindRack, 5), obj(models.KindPowerSupply, 3, models.KindRack, 6),
		obj(models.KindPowerSupply, 4, models.KindStockArea, 5), obj(models.KindPowerSupply, 8, models.KindRack, 7), obj(models.KindServer, 9, models.KindRack, 5),
	}
	cable := func(ck models.Kind, cid uint, pk models.Kind, pid uint) models.PowerCable {
		return models.PowerCable{ConsumerKind: ck, ConsumerID: cid, ProviderKind: pk, ProviderID: pid}
	}
	got := PowerLinks(objs, []models.PowerCable{
		cable(models.KindPowerSupply, 1, models.KindPowerSocket, 20),
		cable(models.KindPowerSupply, 1, models.KindPowerSocket, 21),
		cable(models.KindPowerSupply, 2, models.KindPowerSocket, 20), // same pair as the first
		cable(models.KindPowerSupply, 3, models.KindPowerSocket, 20),
		cable(models.KindServer, 9, models.KindPowerSocket, 22),       // an object
		cable(models.KindPowerSupply, 1, models.KindPowerSupply, 3),   // not into a socket
		cable(models.KindPowerSupply, 4, models.KindPowerSocket, 23),  // out of any rack
		cable(models.KindPowerSupply, 8, models.KindPowerSocket, 24),  // its rack out of any rack-space
		cable(models.KindPowerSupply, 99, models.KindPowerSocket, 25), // no such supply
	})
	if want := []PowerLink{{10, 20}, {10, 21}, {11, 20}}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// TestFloorPlanPowerLine: a turned rack-space's line starts on its turned
// footprint's bounding box (90°: 1000 wide), dimmed with the rack-space; a
// socket of a room not on the plan draws none.
func TestFloorPlanPowerLine(t *testing.T) {
	p := Plan{
		Rooms: []models.Room{{Base: models.Base{ID: 1}, Shape: models.Shape{Corners: quadAt(0, 0, 4000, 3000)}}},
		RackSpaces: []models.RackSpace{
			{Base: models.Base{ID: 3}, InRoom: room(3, 1), Position: pos(1000, 1000), Orientation: 90},
		},
		Sockets: []models.PowerSocket{
			{Base: models.Base{ID: 6}, InRoom: room(6, 1), Position: pos(3000, 1200)},
			{Base: models.Base{ID: 7}, InRoom: room(7, 2), Position: pos(0, 0)},
		},
		Power: []PowerLink{{3, 6}, {3, 7}, {4, 6}},
	}
	svg := string(FloorPlan(p).SVG)
	wantSVG(t, svg, `<line x1="1500" y1="1000" x2="3000" y2="1200" stroke="#a17c00" stroke-width="30" stroke-linecap="round" opacity="0.25"/>`)
	if n := strings.Count(svg, `stroke="#a17c00"`); n != 1 {
		t.Errorf("%d power lines, want 1", n)
	}
	// Under the sockets: the line comes before the socket's disc.
	if strings.Index(svg, `stroke="#a17c00"`) > strings.Index(svg, `<circle cx="3000" cy="1200"`) {
		t.Error("the line is drawn over its socket")
	}
}
