package render

import (
	"encoding/xml"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// A Drawing is an SVG with no text in it (gpdf drops SVG text, SPEC §14) and
// the labels to draw over it as native text. Its viewBox is "0 0 W H" and it
// has no width/height, so its intrinsic size is the viewBox: a label at user
// units (u, v) lands at x0 + u·k, y0 + v·k on a page where it is drawn
// k points per unit from (x0, y0).
type Drawing struct {
	SVG    []byte
	W, H   float64
	Labels []Label
	body   string // the SVG's content, for Row and Standalone
}

// Label is a text to centre in the box X, Y, W, H, in the drawing's units:
// plain dark text, or bold in Ink when set (a rack item's name on its fill).
type Label struct {
	Text       string
	X, Y, W, H float64
	Ink        string
}

type svg struct {
	b strings.Builder
}

func (s *svg) f(format string, args ...any) { fmt.Fprintf(&s.b, format, args...) }

func (s *svg) done(w, h float64, labels []Label) Drawing {
	return drawing(w, h, s.b.String(), labels)
}

func drawing(w, h float64, body string, labels []Label) Drawing {
	return Drawing{SVG: fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g %g">%s</svg>`, w, h, body), W: w, H: h, Labels: labels, body: body}
}

// RowGap separates the drawings of a Row, in drawing units.
const RowGap = 40.0

// Row lays ds side by side, top-aligned, RowGap apart, as one drawing: the
// rack-view's racks in one standalone SVG.
func Row(ds []Drawing) Drawing {
	var b strings.Builder
	var labels []Label
	x, h := 0.0, 0.0
	for i, d := range ds {
		if i > 0 {
			x += RowGap
		}
		fmt.Fprintf(&b, `<g transform="translate(%g 0)">%s</g>`, x, d.body)
		for _, l := range d.Labels {
			l.X += x
			labels = append(labels, l)
		}
		x += d.W
		h = max(h, d.H)
	}
	return drawing(x, h, b.String(), labels)
}

// Standalone is d as a self-contained SVG file: its drawing with its labels
// written in as SVG text, each centred in its box at the size pdf.FontSize
// would give it uncapped (70% of the box height, a rack item's ItemFont,
// narrow enough by the same 0.6 glyph-width estimate), so it reads the same
// as the PDF.
func Standalone(d Drawing) []byte {
	var b strings.Builder
	b.WriteString(d.body)
	for _, l := range d.Labels {
		fs, fill, weight := 0.7*l.H, "#333", ""
		if l.Ink != "" {
			fs, fill, weight = ItemFont(l.H), l.Ink, ` font-weight="bold"`
		}
		fs = min(fs, l.W/(0.6*float64(utf8.RuneCountInString(l.Text))))
		fmt.Fprintf(&b, `<text x="%g" y="%g" font-size="%g" font-family="sans-serif"%s text-anchor="middle" fill="%s">`, cents(l.X+l.W/2), cents(l.Y+l.H/2+0.35*fs), cents(fs), weight, fill)
		_ = xml.EscapeText(&b, []byte(l.Text))
		b.WriteString(`</text>`)
	}
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" width="%g" height="%g" viewBox="0 0 %g %g">%s</svg>`, d.W, d.H, d.W, d.H, b.String())
}

// ItemFont is a rack item's name size in a box h high, rack-view's
// clamp(11px, 45cqh, 22px) at 12px a U, capped to fit short slots.
func ItemFont(h float64) float64 { return min(h, max(11.0/12*U, 0.45*h), 22.0/12*U) }

// Plan is what one floor's plan draws (global-visual, SPEC §6, §10), in
// millimetres: room corners on the floor plan, anything in a room relative to
// the room's first corner. A stock-area on Floor itself is on the floor plan.
type Plan struct {
	Floor      uint
	Walls      []models.Point
	Rooms      []models.Room
	Tables     []models.Table
	StockAreas []models.StockArea
	RackSpaces []models.RackSpace
	Sockets    []models.PowerSocket
	// Lit is "<kind>:<id>" of the tables, stock-areas and rack-spaces holding
	// something in scope (Scope.Lit); the others are dimmed.
	Lit map[string]bool
	// RackIn names the rack in a rack-space, by rack-space id: its label.
	RackIn map[uint]string
	// RackColor is the project color (ColorOf) of the rack in a rack-space, by
	// rack-space id: the rack-space's front edge is drawn in it (SPEC §10),
	// in neutral grey when the rack-space is empty.
	RackColor map[uint]string
	// Power are the rack-spaces whose rack's power-supply is cabled to a
	// socket (PowerLinks): a yellow line each, from the rack-space to it.
	Power []PowerLink
}

// PowerLink is one complete rack-space -> rack -> power-supply -> power-socket
// chain (SPEC §8), as frontend/src/lib/power.ts powerLinks.
type PowerLink struct{ RackSpace, Socket uint }

// PowerLinks are the chains of objs and cables, once per pair: a power-supply
// in a rack (0U or rack-u), that rack in a rack-space, the power-supply's own
// cable landing on a socket. A link missing anywhere gives nothing.
func PowerLinks(objs []Obj, cables []models.PowerCable) []PowerLink {
	supplies, racks := map[uint]uint{}, map[uint]uint{}
	for _, o := range objs {
		switch {
		case o.Kind == models.KindPowerSupply && o.ParentType == models.KindRack:
			if _, found := supplies[o.ID]; !found {
				supplies[o.ID] = o.ParentID
			}
		case o.Kind == models.KindRack && o.ParentType == models.KindRackSpace:
			if _, found := racks[o.ID]; !found {
				racks[o.ID] = o.ParentID
			}
		}
	}
	var out []PowerLink
	seen := map[PowerLink]bool{}
	for _, c := range cables {
		if c.ConsumerKind != models.KindPowerSupply || c.ProviderKind != models.KindPowerSocket {
			continue
		}
		rack, ok := supplies[c.ConsumerID]
		if !ok {
			continue
		}
		if space, ok := racks[rack]; ok {
			link := PowerLink{space, c.ProviderID}
			if !seen[link] {
				seen[link] = true
				out = append(out, link)
			}
		}
	}
	return out
}

// FaceToward is the midpoint of the box lo-hi's side facing p: top or bottom
// when p lies further off the centre vertically than horizontally, each axis
// in the box's half-sizes, else left or right; a tie goes vertical, the dead
// centre down (frontend/src/lib/geometry/containment.ts faceToward).
func FaceToward(lo, hi, p models.Point) models.Point {
	hw, hh := (hi.X-lo.X)/2, (hi.Y-lo.Y)/2
	cx, cy := lo.X+hw, lo.Y+hh
	u, v := (p.X-cx)/hw, (p.Y-cy)/hh
	if math.Abs(v) >= math.Abs(u) {
		if v < 0 {
			return models.Point{X: cx, Y: lo.Y}
		}
		return models.Point{X: cx, Y: hi.Y}
	}
	if u < 0 {
		return models.Point{X: lo.X, Y: cy}
	}
	return models.Point{X: hi.X, Y: cy}
}

// rackBox is the bounding box of a rack-space footprint centred on c, turned
// deg clockwise (y down), as Plan.svelte draws it.
func rackBox(c models.Point, deg float64) (lo, hi models.Point) {
	sin, cos := math.Sincos(deg * math.Pi / 180)
	var pts []models.Point
	for _, k := range []models.Point{{X: -rsW / 2, Y: -rsH / 2}, {X: rsW / 2, Y: -rsH / 2}, {X: rsW / 2, Y: rsH / 2}, {X: -rsW / 2, Y: rsH / 2}} {
		pts = append(pts, models.Point{X: c.X + k.X*cos - k.Y*sin, Y: c.Y + k.X*sin + k.Y*cos})
	}
	return bounds(pts)
}

// The plan's colors and sizes, those of Plan.svelte.
const (
	planMargin = 300.0
	rsW, rsH   = 600.0, 1000.0
	dimmed     = 0.25
	// PowerInk is the power line's yellow on paper, the Latte flavor's
	// --power-line (tokens.css): 3.9:1 on white, where a pale yellow vanishes.
	PowerInk = "#a17c00"
)

// KindLabel names inventory kinds the same way as the device list.
func KindLabel(kind models.Kind) string {
	switch kind {
	case models.KindRack:
		return "Rack"
	case models.KindServer:
		return "Server"
	case models.KindEquipment:
		return "Equipment"
	case models.KindPowerSupply:
		return "Power supply"
	case models.KindNonRackEquipment:
		return "Non-rack equipment"
	case models.KindRackSpace:
		return "Rack space"
	case models.KindStockArea:
		return "Stock area"
	case models.KindTable:
		return "Table"
	case models.KindPowerSocket:
		return "Power socket"
	default:
		return string(kind)
	}
}

// PlanLegend explains the plan's marks independently of their colors.
const PlanLegend = "Dashed outline: empty rack space. Dot: power socket. Line to a rack: power feed. Faded: outside scope."

// FloorPlan draws p: grid, walls, rooms, and in each room its tables,
// stock-areas, rack-spaces (front edge red), the power lines of p.Power and
// power-sockets. Labels name
// the rooms (top of the room), tables and stock-areas (centred) and the
// rack-spaces (their rack's name, else their own, in a centred 600 mm square
// that stays inside whatever the rotation).
func FloorPlan(p Plan) Drawing {
	origin := map[uint]models.Point{}
	var pts []models.Point
	pts = append(pts, p.Walls...)
	for _, r := range p.Rooms {
		if len(r.Corners) >= 4 {
			origin[r.ID] = r.Corners[0]
			pts = append(pts, r.Corners...)
		}
	}
	shapes := func(corners []models.Point, room uint) []models.Point {
		o, ok := origin[room]
		if !ok || len(corners) < 4 {
			return nil
		}
		out := make([]models.Point, len(corners))
		for i, c := range corners {
			out[i] = models.Point{X: c.X + o.X, Y: c.Y + o.Y}
		}
		return out
	}
	type quad struct {
		kind    string
		id      uint
		name    string
		corners []models.Point
		color   string
	}
	var quads []quad
	for _, t := range p.Tables {
		if c := shapes(t.Corners, t.RoomID); c != nil {
			quads = append(quads, quad{"table", t.ID, t.Name, c, "#2e8b57"})
			pts = append(pts, c...)
		}
	}
	for _, s := range p.StockAreas {
		c := shapes(s.Corners, s.ParentID)
		if s.ParentType == models.KindFloor {
			c = nil
			if s.ParentID == p.Floor && len(s.Corners) >= 4 {
				c = s.Corners
			}
		}
		if c != nil {
			quads = append(quads, quad{"stock-area", s.ID, s.Name, c, "#b8860b"})
			pts = append(pts, c...)
		}
	}
	at := func(room uint, x, y *float64) (models.Point, bool) {
		o, ok := origin[room]
		if !ok || x == nil || y == nil {
			return models.Point{}, false
		}
		return models.Point{X: o.X + *x, Y: o.Y + *y}, true
	}
	for _, r := range p.RackSpaces {
		if c, ok := at(r.RoomID, r.X, r.Y); ok {
			pts = append(pts, models.Point{X: c.X - rsH/2, Y: c.Y - rsH/2}, models.Point{X: c.X + rsH/2, Y: c.Y + rsH/2})
		}
	}
	if len(pts) == 0 {
		pts = []models.Point{{}}
	}
	lo, hi := bounds(pts)
	// The grid stays on the plan's 100 mm grid: the origin is a multiple of it.
	x0 := math.Floor((lo.X-planMargin)/models.GridMM) * models.GridMM
	y0 := math.Floor((lo.Y-planMargin)/models.GridMM) * models.GridMM
	w, h := hi.X+planMargin-x0, hi.Y+planMargin-y0
	opacity := func(key string) float64 {
		if p.Lit[key] {
			return 1
		}
		return dimmed
	}

	var s svg
	var labels []Label
	s.f(`<rect width="%g" height="%g" fill="#fff"/>`, w, h)
	for x := 0.0; x <= w; x += models.GridMM {
		s.f(`<line x1="%g" y1="0" x2="%g" y2="%g" stroke="#e4e4e4" stroke-width="5"/>`, x, x, h)
	}
	for y := 0.0; y <= h; y += models.GridMM {
		s.f(`<line x1="0" y1="%g" x2="%g" y2="%g" stroke="#e4e4e4" stroke-width="5"/>`, y, w, y)
	}
	s.f(`<g transform="translate(%g %g)">`, -x0, -y0)
	if len(p.Walls) > 0 {
		s.f(`<polyline points="%s" fill="none" stroke="#222" stroke-width="40"/>`, points(p.Walls))
		for _, pt := range p.Walls {
			s.f(`<circle cx="%g" cy="%g" r="30" fill="#222"/>`, pt.X, pt.Y)
		}
	}
	for _, r := range p.Rooms {
		if len(r.Corners) < 4 {
			continue
		}
		s.f(`<polygon points="%s" fill="#3b6ea5" fill-opacity="0.2" stroke="#3b6ea5" stroke-width="20"/>`, points(r.Corners))
		a, b := bounds(r.Corners)
		labels = append(labels, Label{r.Name, a.X + 50 - x0, a.Y + 50 - y0, b.X - a.X - 100, 300, ""})
	}
	for _, q := range quads {
		key := fmt.Sprintf("%s:%d", q.kind, q.id)
		s.f(`<polygon points="%s" fill="%s" fill-opacity="0.2" stroke="%s" stroke-width="20" opacity="%g"/>`, points(q.corners), q.color, q.color, opacity(key))
		a, b := bounds(q.corners)
		labels = append(labels, Label{q.name, a.X - x0, a.Y - y0, b.X - a.X, b.Y - a.Y, ""})
	}
	for _, r := range p.RackSpaces {
		c, ok := at(r.RoomID, r.X, r.Y)
		if !ok {
			continue
		}
		key := fmt.Sprintf("rack-space:%d", r.ID)
		fill := "#eee"
		if p.Lit[key] {
			fill = "#c4c9cf" // neutral: yellow is the power lines'
		}
		dash, op := "", opacity(key)
		if _, ok := p.RackIn[r.ID]; !ok { // empty, free to hold a rack: dashed, never dimmed (free space is in every scope)
			fill = "#cde2d2" // --plan-free-fill in the read-only plan
			dash, op = ` stroke-dasharray="60 40"`, 1
		}
		s.f(`<g transform="translate(%g %g) rotate(%g)" opacity="%g">`, c.X, c.Y, r.Orientation, op)
		s.f(`<rect x="%g" y="%g" width="%g" height="%g" fill="%s" stroke="#555" stroke-width="20"%s/>`, -rsW/2, -rsH/2, rsW, rsH, fill, dash)
		edge, ok := p.RackColor[r.ID]
		if !ok {
			edge = "#555"
		}
		s.f(`<line x1="%g" y1="%g" x2="%g" y2="%g" stroke="%s" stroke-width="50"/></g>`, -rsW/2, -rsH/2, rsW/2, -rsH/2, edge)
		name := r.Name
		if rack, ok := p.RackIn[r.ID]; ok {
			name = rack
		}
		labels = append(labels, Label{name, c.X - rsW/2 - x0, c.Y - rsW/2 - y0, rsW, rsW, ""})
	}
	// Power lines over the rack-spaces, under the sockets they end on.
	spaces := make(map[uint]models.RackSpace, len(p.RackSpaces))
	for _, space := range p.RackSpaces {
		if _, found := spaces[space.ID]; !found {
			spaces[space.ID] = space
		}
	}
	sockets := make(map[uint]models.PowerSocket, len(p.Sockets))
	for _, socket := range p.Sockets {
		if _, found := sockets[socket.ID]; !found {
			sockets[socket.ID] = socket
		}
	}
	for _, l := range p.Power {
		rs, rackFound := spaces[l.RackSpace]
		sk, socketFound := sockets[l.Socket]
		if !rackFound || !socketFound {
			continue
		}
		c, ok := at(rs.RoomID, rs.X, rs.Y)
		to, ok2 := at(sk.RoomID, sk.X, sk.Y)
		if !ok || !ok2 {
			continue
		}
		lo, hi := rackBox(c, rs.Orientation)
		from := FaceToward(lo, hi, to)
		s.f(`<line x1="%g" y1="%g" x2="%g" y2="%g" stroke="%s" stroke-width="30" stroke-linecap="round" opacity="%g"/>`,
			cents(from.X), cents(from.Y), to.X, to.Y, PowerInk, opacity(fmt.Sprintf("rack-space:%d", rs.ID)))
	}
	for _, k := range p.Sockets {
		c, ok := at(k.RoomID, k.X, k.Y)
		if !ok {
			continue
		}
		stroke, sw := "#000", 10
		if k.SharedSocket {
			stroke, sw = "#f33", 40
		}
		s.f(`<circle cx="%g" cy="%g" r="60" fill="#000" stroke="%s" stroke-width="%d"/>`, c.X, c.Y, stroke, sw)
		// Plan.svelte BOLT scaled to the exported socket radius of 60.
		s.f(`<polygon transform="translate(%g %g)" points="9,-45 -24,6 -1.2,6 -9,45 24,-6 1.2,-6" fill="#ffd400"/>`, c.X, c.Y)
	}
	s.f(`</g>`)
	return s.done(w, h, labels)
}

// cents rounds v to 0.01, so a coordinate prints without float noise.
func cents(v float64) float64 { return math.Round(v*100) / 100 }

func bounds(pts []models.Point) (lo, hi models.Point) {
	lo, hi = pts[0], pts[0]
	for _, p := range pts[1:] {
		lo.X, lo.Y = min(lo.X, p.X), min(lo.Y, p.Y)
		hi.X, hi.Y = max(hi.X, p.X), max(hi.Y, p.Y)
	}
	return lo, hi
}

func points(pts []models.Point) string {
	s := make([]string, len(pts))
	for i, p := range pts {
		s[i] = fmt.Sprintf("%g,%g", p.X, p.Y)
	}
	return strings.Join(s, " ")
}

// A rack elevation's geometry, in drawing units: U is one rack unit high, a
// face FaceW wide, the rear face Gap right of the front one, below a header
// and the face titles.
const (
	U       = 20.0
	FaceW   = 160.0
	Gap     = 30.0
	Header  = 30.0
	Titles  = 20.0
	ZeroU   = 30.0
	outside = 0.3
)

// RackW is a rack elevation's width: two faces and the gap.
const RackW = 2*FaceW + Gap

// Rack draws rack's front and rear faces (rack-view, SPEC §7, §10): every
// content at its U position on the rails it takes, filled with its project's
// color (NoProject with none), dimmed when out of scope s; 0U contents in a
// strip below. A half-depth item also shows on the face it does not take, as a
// dashed grey ghost naming its rail: that slot is not free there either. The U
// numbers run down the gap between the faces. Labels: the header, the face
// titles, the U numbers, every content's name in bold in its box, in its fill's
// Ink, each ghost's "name · rail", the 2-post note on the rear face.
func Rack(rack Obj, contents []Obj, s Scope, projects []Project) Drawing {
	top := Header + Titles
	faceH := float64(rack.Height) * U
	var off []Obj
	for _, c := range contents {
		if len(c.Rails) == 0 {
			off = append(off, c)
		}
	}
	h := top + faceH + 10
	if len(off) > 0 {
		h += ZeroU + 10
	}
	var d svg
	labels := []Label{
		{fmt.Sprintf("%s: %dU, %s, %g U free", rack.Name, rack.Height, strings.TrimSuffix(rack.Shape, "s"), FreeU(rack.Height, contents)), 0, 0, RackW, Header, ""},
		{"Front", 0, Header, FaceW, Titles, ""},
	}
	if rack.Shape != "2-posts" {
		labels = append(labels, Label{"Rear", FaceW + Gap, Header, FaceW, Titles, ""})
	}
	d.f(`<rect width="%g" height="%g" fill="#fff"/>`, RackW, h)
	item := func(c Obj, x, y, w, ih float64) {
		op := 1.0
		if !s.In(c) {
			op = outside
		}
		fill, ink := FillOf(c.ProjectID, projects)
		d.f(`<rect x="%g" y="%g" width="%g" height="%g" fill="%s" stroke="#000" stroke-opacity="0.35" stroke-width="1" opacity="%g"/>`, x, y, w, ih, fill, op)
		labels = append(labels, Label{c.Name, x, y, w, ih, ink})
	}
	for i, face := range []string{"front", "rear"} {
		x := float64(i) * (FaceW + Gap)
		if face == "rear" && rack.Shape == "2-posts" {
			labels = append(labels, Label{"2-post: no rear rails", x, top + faceH*0.4, FaceW, Titles, ""})
			continue
		}
		d.f(`<rect x="%g" y="%g" width="%g" height="%g" fill="#fff" stroke="#4a5063" stroke-width="2"/>`, x, top, FaceW, faceH)
		for u := 1; u < rack.Height; u++ {
			y := top + float64(u)*U
			d.f(`<line x1="%g" y1="%g" x2="%g" y2="%g" stroke="#ddd" stroke-width="0.5"/>`, x, y, x+FaceW, y)
		}
		for _, c := range contents {
			if len(c.Rails) == 0 {
				continue
			}
			y := top + (float64(rack.Height)+1-*c.UPosition-float64(c.SizeU))*U
			ih := float64(c.SizeU) * U
			if has(c.Rails, face) {
				item(c, x, y, FaceW, ih)
				continue
			}
			if rack.Shape == "2-posts" {
				continue // no rear rails: nothing to keep free there
			}
			d.f(`<rect x="%g" y="%g" width="%g" height="%g" fill="#ececec" stroke="#888" stroke-width="1" stroke-dasharray="4 3"/>`, x+1, y+1, FaceW-2, ih-2)
			labels = append(labels, Label{c.Name + " · " + c.Rails[0], x, y + (ih-min(ih, U))/2, FaceW, min(ih, U), "#555"})
		}
	}
	for u := 1; u <= rack.Height; u++ {
		y := top + float64(rack.Height-u)*U
		labels = append(labels, Label{fmt.Sprint(u), FaceW, y + U*0.15, Gap, U * 0.7, ""})
	}
	for i, c := range off {
		w := RackW / float64(len(off))
		item(c, float64(i)*w, top+faceH+10, w, ZeroU)
	}
	return d.done(RackW, h, labels)
}

// PendingInk mirrors --paper-pending, independent of the screen flavour.
const PendingInk = "#8839ef"

// WithClaims adds the planning layer to an exported rack view. A separate
// strip keeps the request numbers readable even over a mounted item.
func WithClaims(base Drawing, rack Obj, contents, claims []Obj) Drawing {
	var d svg
	d.b.WriteString(base.body)
	labels := slices.Clone(base.Labels)
	box := func(x, y, w, h float64) {
		d.f(`<rect x="%g" y="%g" width="%g" height="%g" fill="#eee3fd" stroke="%s" stroke-width="1.5" stroke-dasharray="4 2"/>`, x+1, y+1, w-2, h-2, PendingInk)
	}
	for i, face := range []string{"front", "rear"} {
		if i == 1 && rack.Shape == "2-posts" {
			break
		}
		// Adjacent half-U slots with the same set of requests share one label.
		slots := make([]string, 2*rack.Height)
		for _, c := range claims {
			if !has(c.Rails, face) {
				continue
			}
			start := int((*c.UPosition - 1) * 2)
			for j := max(0, start); j < min(len(slots), start+2*c.SizeU); j++ {
				if slots[j] != "" {
					slots[j] += ", "
				}
				slots[j] += fmt.Sprintf("#%d", c.ID)
			}
		}
		x := float64(i) * (FaceW + Gap)
		const strip = FaceW * 0.45
		for j := 0; j < len(slots); {
			end := j + 1
			for end < len(slots) && slots[end] == slots[j] {
				end++
			}
			if slots[j] != "" {
				y := Header + Titles + float64(len(slots)-end)*U/2
				h := float64(end-j) * U / 2
				for k, l := range labels {
					if l.X == x && l.Ink != "" && l.Y < y+h && l.Y+l.H > y {
						labels[k].W = FaceW - strip
					}
				}
				box(x+FaceW-strip, y, strip, h)
				labels = append(labels, Label{slots[j], x + FaceW - strip + 2, y, strip - 4, h, ""})
			}
			j = end
		}
	}
	combined := slices.Concat(contents, claims)
	asked := FreeU(rack.Height, contents) - FreeU(rack.Height, combined)
	run := LargestFreeRun(rack.Height, combined)
	box(90, base.H+Titles, 32, Titles)
	labels = append(labels, Label{fmt.Sprintf("%gU asked for · %gU largest unclaimed", asked, run), 0, base.H, RackW, Titles, ""}, Label{"Pending request", 125, base.H + Titles, 135, Titles, ""})
	return d.done(base.W, base.H+2*Titles, labels)
}
