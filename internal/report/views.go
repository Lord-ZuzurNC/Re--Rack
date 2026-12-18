package report

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/pdf"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/render"
)

// The views (SPEC §10) that export (SPEC §14).
const (
	GlobalVisual = "global-visual"
	RackView     = "rack-view"
	DeviceList   = "device-list"
)

// ViewQuery is a view's state as the UI holds it: the shared filter, the
// building and floor global-visual shows (0, or one that does not exist: the
// first), device-list's sort column (Columns; "": name) and direction, and the
// object kinds it lists (none: all; the sidebar's Racks, Rackable, Not-Rackable).
// Selected keys intersect the visible device list, falling back to all visible rows when none match.
type ViewQuery struct {
	Filter          render.Filter
	Building, Floor uint
	Sort            string
	Desc            bool
	Kinds           []models.Kind
	Selected        []string
}

type column struct{ Key, Title string }

// Columns are device-list's columns, by their scope.ts name, and their titles.
var Columns = []column{
	{"name", "Name"}, {"kind", "Kind"}, {"rack", "Rack"}, {"position", "Position"}, {"size", "Size"}, {"free", "Free U"},
	{"rackSpace", "Rack space"}, {"room", "Room"}, {"building", "Building"}, {"reservation", "Reservation"}, {"power", "Power"}, {"project", "Project"},
}

// RackColumns are the Racks list's (scope.ts columnsFor): a rack's Rack is its Name and
// every row is a rack, so no Rack, Kind, Position nor Power (a rack has none).
var RackColumns = []column{
	{"name", "Name"}, {"size", "Size"}, {"free", "Free U"}, {"rackSpace", "Rack space"},
	{"room", "Room"}, {"building", "Building"}, {"reservation", "Reservation"}, {"project", "Project"},
}

// RackableColumns are the Rackable list's: Rack already names where each sits, so no Rack-space; no rack, no Free U.
var RackableColumns = []column{
	{"name", "Name"}, {"kind", "Kind"}, {"rack", "Rack"}, {"position", "Position"}, {"size", "Size"},
	{"room", "Room"}, {"building", "Building"}, {"reservation", "Reservation"}, {"power", "Power"}, {"project", "Project"},
}

// NotRackableColumns are the Not-Rackable list's: its objects sit on a stock-area or a
// table, never in a rack, so Location replaces the rack columns; one kind, so no Kind.
var NotRackableColumns = []column{
	{"name", "Name"}, {"location", "Location"},
	{"room", "Room"}, {"building", "Building"}, {"reservation", "Reservation"}, {"power", "Power"}, {"project", "Project"},
}

// columnsFor is device-list's columns when it lists only kinds: the sidebar's
// three lists (nav.ts OBJECT_KINDS) trim theirs, anything else shows them all.
func columnsFor(kinds []models.Kind) []column {
	switch {
	case slices.Equal(kinds, []models.Kind{models.KindRack}):
		return RackColumns
	case slices.Equal(kinds, []models.Kind{models.KindServer, models.KindEquipment, models.KindPowerSupply}):
		return RackableColumns
	case slices.Equal(kinds, []models.Kind{models.KindNonRackEquipment}):
		return NotRackableColumns
	}
	return Columns
}

// ExportView is view under q at now, as the live view shows it: the PDF
// document and, for the two views that draw, the drawing a standalone SVG is
// made of (device-list's is zero). Only the filter's in-scope set, the same
// as scope.ts's, is lit or listed.
func ExportView(tx *gorm.DB, now time.Time, view string, q ViewQuery) (pdf.Doc, render.Drawing, error) {
	cols := columnsFor(q.Kinds)
	col := slices.IndexFunc(cols, func(c column) bool { return c.Key == q.Sort })
	switch {
	case view != GlobalVisual && view != RackView && view != DeviceList:
		return pdf.Doc{}, render.Drawing{}, fmt.Errorf("%w: no view %q", models.ErrInvalid, view)
	case q.Sort != "" && col < 0:
		return pdf.Doc{}, render.Drawing{}, fmt.Errorf("%w: no column %q to sort on", models.ErrInvalid, q.Sort)
	}
	inv, err := load(tx)
	if err != nil {
		return pdf.Doc{}, render.Drawing{}, err
	}
	s := render.ScopeWithContents(inv.objs, inv.contentsByRack, inv.scope, q.Filter, date(now))
	at := locator(inv)
	d := pdf.Doc{Lines: []string{fmt.Sprintf("Generated %s UTC.", now.UTC().Format(models.DateTimeLayout)), describe(q.Filter, inv.projects)}}
	var shown []render.Obj
	for _, o := range inv.objs {
		if s.In(o) {
			shown = append(shown, o)
		}
	}

	switch view {
	case GlobalVisual:
		f, ok := pickFloor(inv, q)
		if !ok {
			return d, render.Drawing{}, fmt.Errorf("%w: no floor to draw", models.ErrInvalid)
		}
		plan, building := floorPlan(inv, s.Lit(inv.objs), f)
		where := fmt.Sprintf("%s / %s", building, f.Name)
		d.Title = "Global visual: " + where
		here := pdf.Table{Title: "In scope on " + f.Name, Header: []string{"Kind", "Name", "Holder", "Room"}, Empty: "Nothing in scope on this floor."}
		for _, o := range shown {
			if l := at(o); o.ParentType != models.KindRack && l.floor == f.ID {
				here.Rows = append(here.Rows, []string{render.KindLabel(o.Kind), o.Name, l.holder, l.roomName})
			}
		}
		drawing := render.FloorPlan(plan)
		d.Tables = []pdf.Table{here}
		d.Views = []pdf.View{{Title: where, Legend: render.PlanLegend, Drawings: []render.Drawing{drawing}}}
		return d, drawing, nil
	case RackView:
		d.Title = "Rack view"
		outside := pdf.Table{Title: "In scope outside any rack", Header: []string{"Kind", "Name", "In"}, Empty: "Nothing."}
		var racks []render.Obj
		for _, o := range shown {
			switch {
			case o.Kind == models.KindRack:
				racks = append(racks, o)
			case o.ParentType != models.KindRack:
				outside.Rows = append(outside.Rows, []string{render.KindLabel(o.Kind), o.Name, render.KindLabel(o.ParentType)})
			}
		}
		d.Lines = append(d.Lines, models.Plural(int64(len(racks)), "rack")+" in scope.")
		d.Tables = []pdf.Table{outside}
		claims, err := pendingClaims(tx, racks)
		if err != nil {
			return d, render.Drawing{}, err
		}
		d.Views = rackViews(inv, racks, s, claims)
		var all []render.Drawing
		for _, v := range d.Views {
			all = append(all, v.Drawings...)
		}
		if len(all) == 0 {
			return d, render.Drawing{W: render.RackW, H: render.Header, Labels: []render.Label{{Text: "No rack in scope.", W: render.RackW, H: render.Header}}}, nil
		}
		return d, render.Row(all), nil
	}
	d.Title, d.Landscape = "Device list", true
	t := pdf.Table{Empty: "Nothing to export.", KeepHeader: true}
	var rows []map[string]string
	selected := make(map[string]bool, len(q.Selected))
	for _, key := range q.Selected {
		selected[key] = true
	}
	var visible, checked []render.Obj
	for _, o := range shown {
		if len(q.Kinds) == 0 && q.Filter.Name != "" && !s.Items[o.Key()] {
			continue
		}
		if len(q.Kinds) != 0 && !slices.Contains(q.Kinds, o.Kind) {
			continue
		}
		visible = append(visible, o)
		if selected[o.Key()] {
			checked = append(checked, o)
		}
	}
	exported := visible
	if len(checked) > 0 {
		exported = checked
	}
	for _, o := range exported {
		rows = append(rows, row(o, at(o), inv))
	}
	col = max(col, 0)
	by := cols[col]
	key := func(r map[string]string) string { // a reservation sorts on its ISO end, not its text
		if k, ok := r["order:"+by.Key]; ok {
			return k
		}
		return r[by.Key]
	}
	cl := collate.New(language.Und, collate.Numeric)
	slices.SortStableFunc(rows, func(a, b map[string]string) int {
		x, y := key(a), key(b)
		switch {
		case x == "" && y != "":
			return 1
		case x != "" && y == "":
			return -1
		}
		if cmp := cl.CompareString(x, y); cmp != 0 {
			if q.Desc {
				return -cmp
			}
			return cmp
		}
		return cl.CompareString(a["name"], b["name"])
	})
	cols = exportColumns(rows, cols)
	for _, c := range cols {
		t.Header = append(t.Header, c.Title)
	}
	for _, r := range rows {
		cells := make([]string, len(cols))
		for i, c := range cols {
			cells[i] = r[c.Key]
		}
		t.Rows = append(t.Rows, cells)
	}
	t.Title = models.Plural(int64(len(t.Rows)), "row")
	if len(checked) > 0 {
		t.Title = fmt.Sprintf("%d of %s selected", len(t.Rows), models.Plural(int64(len(visible)), "row"))
	}
	d.Tables = []pdf.Table{t}
	return d, render.Drawing{}, nil
}

// describe is the filter f in words, projects naming its project.
func describe(f render.Filter, projects []models.Project) string {
	var parts []string
	if f.Project != 0 {
		name := fmt.Sprintf("#%d", f.Project)
		for _, p := range projects {
			if p.ID == f.Project {
				name = fmt.Sprintf("%s (%s)", p.ProjectName, p.Tag)
			}
		}
		parts = append(parts, "project "+name)
	}
	if f.Tag != "" {
		parts = append(parts, "tag "+f.Tag)
	}
	if f.Name != "" {
		parts = append(parts, fmt.Sprintf("name contains %q", f.Name))
	}
	if f.FreeU != nil {
		parts = append(parts, fmt.Sprintf("free U at least %g", *f.FreeU))
	}
	if f.Power != nil {
		parts = append(parts, fmt.Sprintf("power at least %g W", *f.Power))
	}
	if f.Reservation != "" {
		parts = append(parts, "reservation "+f.Reservation)
	}
	if len(parts) == 0 {
		return "Filter: none."
	}
	return "Filter: " + strings.Join(parts, ", ") + "."
}

// pickFloor is the floor global-visual shows under q: q's building, else the
// first; q's floor in it, else its first.
func pickFloor(inv inventory, q ViewQuery) (models.Floor, bool) {
	if len(inv.buildings) == 0 {
		return models.Floor{}, false
	}
	b := inv.buildings[0].ID
	if slices.ContainsFunc(inv.buildings, func(x models.Building) bool { return x.ID == q.Building }) {
		b = q.Building
	}
	floors := slices.DeleteFunc(slices.Clone(inv.floors), func(f models.Floor) bool { return f.BuildingID != b })
	if len(floors) == 0 {
		return models.Floor{}, false
	}
	if i := slices.IndexFunc(floors, func(f models.Floor) bool { return f.ID == q.Floor }); i >= 0 {
		return floors[i], true
	}
	return floors[0], true
}

// loc is where an object is (scope.ts locate): its rack, the rack-space and
// holder it or its rack sits in, and that holder's room, floor, building.
// Names are "" and ids 0 where there is none.
type loc struct {
	rack                        uint
	rackName, rackSpace, holder string
	roomName, buildingName      string
	floor                       uint
}

// locator is the loc of each object of inv, up its container chain.
func locator(inv inventory) func(render.Obj) loc {
	type up struct {
		name        string
		room, floor uint // floor: only for a stock-area on a floor, outside any room
	}
	holders := map[string]up{}
	add := func(k models.Kind, id uint, name string, room uint) {
		holders[fmt.Sprintf("%s:%d", k, id)] = up{name, room, 0}
	}
	for _, x := range inv.rackSpaces {
		add(models.KindRackSpace, x.ID, x.Name, x.RoomID)
	}
	for _, x := range inv.tables {
		add(models.KindTable, x.ID, x.Name, x.RoomID)
	}
	for _, x := range inv.stockAreas {
		if x.ParentType == models.KindFloor {
			holders[fmt.Sprintf("%s:%d", models.KindStockArea, x.ID)] = up{x.Name, 0, x.ParentID}
		} else {
			add(models.KindStockArea, x.ID, x.Name, x.ParentID)
		}
	}
	for _, x := range inv.sockets {
		add(models.KindPowerSocket, x.ID, x.Name, x.RoomID)
	}
	rooms := make(map[uint]models.Room, len(inv.rooms))
	for _, r := range inv.rooms {
		rooms[r.ID] = r
	}
	floors := make(map[uint]models.Floor, len(inv.floors))
	for _, f := range inv.floors {
		floors[f.ID] = f
	}
	buildings := make(map[uint]string, len(inv.buildings))
	for _, b := range inv.buildings {
		buildings[b.ID] = b.Name
	}
	return func(o render.Obj) loc {
		var l loc
		at := o
		if r, ok := inv.rackByID[render.RackOf(o)]; ok {
			at, l.rack, l.rackName = r, r.ID, r.Name
		}
		h, ok := holders[fmt.Sprintf("%s:%d", at.ParentType, at.ParentID)]
		if !ok {
			return l
		}
		l.holder = h.name
		if at.ParentType == models.KindRackSpace {
			l.rackSpace = h.name
		}
		floor := h.floor
		if room, ok := rooms[h.room]; ok {
			l.roomName, floor = room.Name, room.FloorID
		}
		if f, ok := floors[floor]; ok {
			l.floor, l.buildingName = f.ID, buildings[f.BuildingID]
		}
		return l
	}
}

// exportColumns mirrors device-export.ts and keeps location on every export.
func exportColumns(rows []map[string]string, cols []column) []column {
	if len(rows) == 0 {
		return cols
	}
	var kept []column
	for _, c := range cols {
		if c.Key == "name" || c.Key == "room" || c.Key == "building" || slices.ContainsFunc(rows, func(r map[string]string) bool {
			return r[c.Key] != ""
		}) {
			kept = append(kept, c)
		}
	}
	return kept
}

// row is o's device-list row (scope.ts rowOf), by column key. Size: a rack's
// height, a mounted object's U count. Position: its U (frame for 0U),
// nothing outside a rack. Free U: a rack's. Reservation: its end, sorting on
// "order:reservation". Power: its W.
func row(o render.Obj, l loc, inv inventory) map[string]string {
	position, size, free := "", "", ""
	switch {
	case o.Kind == models.KindRack:
		size = fmt.Sprintf("%dU", o.Height)
		free = fmt.Sprintf("%gU", render.LargestFreeRun(o.Height, inv.contentsByRack[o.ID]))
		l.rackName = ""
	case l.rack != 0 && o.UPosition == nil:
		position, size = "frame", fmt.Sprintf("%dU", o.SizeU)
		if o.Kind == models.KindPowerSupply {
			size = "0U"
		}
	case l.rack != 0:
		position, size = fmt.Sprintf("U%g", *o.UPosition), fmt.Sprintf("%dU", o.SizeU)
	}
	reservation, until := "", ""
	if o.ReservationTo != nil {
		prefix := "until "
		if o.ReservationFrom != nil {
			prefix = o.ReservationFrom.UTC().Format(models.DateLayout) + " – "
		}
		reservation, until = prefix+o.ReservationTo.UTC().Format(models.DateLayout), o.ReservationTo.UTC().Format(time.RFC3339)
	}
	power := ""
	if o.Watts != nil && (o.Kind != models.KindPowerSupply || *o.Watts != 0) {
		power = fmt.Sprintf("%g W", *o.Watts)
	}
	project := "Internal"
	for _, p := range inv.projects {
		if p.ID == o.ProjectID {
			project = p.ProjectName
		}
	}
	return map[string]string{"name": o.Name, "kind": render.KindLabel(o.Kind), "rack": l.rackName, "position": position, "size": size, "free": free,
		"rackSpace": l.rackSpace, "location": l.holder, "room": l.roomName, "building": l.buildingName,
		"reservation": reservation, "order:reservation": until, "power": power, "project": project}
}

// pendingClaims follows pendingSlots in requests.ts. The project filter selects
// racks, but every pending position on each of those racks matters for planning.
func pendingClaims(tx *gorm.DB, racks []render.Obj) (map[uint][]render.Obj, error) {
	claims := map[uint][]render.Obj{}
	if len(racks) == 0 {
		return claims, nil
	}
	ids := make([]uint, len(racks))
	for i, rack := range racks {
		ids[i] = rack.ID
	}
	for batch := range slices.Chunk(ids, models.QueryBatchSize) {
		var requests []models.Request
		if err := tx.Where("type = ? AND status = ? AND rack_id IN ?", models.RequestRackPosition, models.StatusPending, batch).Order("id").Find(&requests).Error; err != nil {
			return nil, err
		}
		for _, req := range requests {
			item, err := req.Placeholder()
			if err != nil {
				return nil, fmt.Errorf("pending request #%d: %w", req.ID, err)
			}
			o := render.Obj{ID: req.ID, Kind: req.ItemKind}
			var depth string
			var rail *string
			switch v := item.(type) {
			case *models.Server:
				o.UPosition, o.SizeU, depth, rail = v.UPosition, v.Size, v.Depth, v.Rail
			case *models.Equipment:
				o.UPosition, o.SizeU, depth, rail = v.UPosition, v.SizeU, v.Depth, v.Rail
			case *models.PowerSupply:
				o.UPosition, o.SizeU = v.UPosition, v.SizeU
			}
			if o.UPosition == nil {
				continue
			}
			o.Rails = render.RailsOf(o.Kind, o.UPosition, depth, rail)
			claims[*req.RackID] = append(claims[*req.RackID], o)
		}
	}
	return claims, nil
}
