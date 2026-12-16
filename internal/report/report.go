// Package report generates the reports of SPEC §12 from the database: the
// global-report, a project-report, and the scheduled ones bundling either with
// the alert history, on a daily/weekly/monthly cadence.
package report

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/pdf"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/render"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/scheduler"
)

// Window is the alert history a scheduled report bundles: the Last n alerts,
// or with Last 0 those fired within a date range or an exact run window.
type Window struct {
	Last          int
	From, To      time.Time
	SincePrevious bool
}

// inventory is everything a report reads.
type inventory struct {
	objs       []render.Obj
	projects   []models.Project
	scope      []render.Project
	buildings  []models.Building
	floors     []models.Floor
	rooms      []models.Room
	rackSpaces []models.RackSpace
	tables     []models.Table
	stockAreas []models.StockArea
	sockets    []models.PowerSocket
	cables     []models.PowerCable
}

func deref(p *uint) uint {
	if p == nil {
		return 0
	}
	return *p
}

// objects loads every row of kind T as a render.Obj, through conv.
func objects[T any, P interface {
	*T
	models.Model
}](tx *gorm.DB, conv func(P) render.Obj) ([]render.Obj, error) {
	var rows []T
	if err := tx.Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	ms := make([]models.Model, len(rows))
	for i := range rows {
		ms[i] = P(&rows[i])
	}
	if err := models.Annotate(tx, ms...); err != nil {
		return nil, err
	}
	out := make([]render.Obj, len(rows))
	for i := range rows {
		out[i] = conv(P(&rows[i]))
	}
	return out, nil
}

func base(k models.Kind, b models.Base, o models.Owned, p models.Parent, r models.Reservation) render.Obj {
	return render.Obj{Kind: k, ID: b.ID, Name: b.Name, Tags: b.Tags, ParentType: p.ParentType, ParentID: p.ParentID,
		ProjectID: deref(o.ProjectID), ReservationFrom: r.ReservationFrom, ReservationTo: r.ReservationTo}
}

func load(tx *gorm.DB) (inventory, error) {
	var inv inventory
	racks, err := objects(tx, func(r *models.Rack) render.Obj {
		o := base(models.KindRack, r.Base, r.Owned, r.Parent, r.Reservation)
		o.Height, o.Shape = r.Height, r.Shape
		return o
	})
	if err != nil {
		return inv, err
	}
	servers, err := objects(tx, func(s *models.Server) render.Obj {
		o := base(models.KindServer, s.Base, s.Owned, s.Parent, s.Reservation)
		o.UPosition, o.SizeU = s.UPosition, s.Size
		o.Rails, o.Watts = render.RailsOf(o.Kind, s.UPosition, s.Depth, s.Rail), render.WattsOf(o.Kind, 0, s.PowerUsage)
		return o
	})
	if err != nil {
		return inv, err
	}
	equipment, err := objects(tx, func(e *models.Equipment) render.Obj {
		o := base(models.KindEquipment, e.Base, e.Owned, e.Parent, e.Reservation)
		o.UPosition, o.SizeU = e.UPosition, e.SizeU
		o.Rails, o.Watts = render.RailsOf(o.Kind, e.UPosition, e.Depth, e.Rail), render.WattsOf(o.Kind, 0, e.PowerUsage)
		return o
	})
	if err != nil {
		return inv, err
	}
	nre, err := objects(tx, func(n *models.NonRackEquipment) render.Obj {
		o := base(models.KindNonRackEquipment, n.Base, n.Owned, n.Parent, n.Reservation)
		o.Watts = render.WattsOf(o.Kind, 0, n.PowerUsage)
		return o
	})
	if err != nil {
		return inv, err
	}
	psus, err := objects(tx, func(p *models.PowerSupply) render.Obj {
		o := base(models.KindPowerSupply, p.Base, p.Owned, p.Parent, p.Reservation)
		o.UPosition, o.SizeU = p.UPosition, p.SizeU
		o.Rails, o.Watts = render.RailsOf(o.Kind, p.UPosition, "", nil), render.WattsOf(o.Kind, p.LoadWatts, nil)
		return o
	})
	if err != nil {
		return inv, err
	}
	inv.objs = slices.Concat(racks, servers, equipment, nre, psus)

	for _, q := range []any{&inv.projects, &inv.buildings, &inv.floors, &inv.rooms, &inv.rackSpaces, &inv.tables, &inv.stockAreas, &inv.sockets, &inv.cables} {
		if err := tx.Order("id").Find(q).Error; err != nil {
			return inv, err
		}
	}
	ps := make([]models.Model, len(inv.projects))
	for i := range inv.projects {
		ps[i] = &inv.projects[i]
	}
	sk := make([]models.Model, len(inv.sockets))
	for i := range inv.sockets {
		sk[i] = &inv.sockets[i]
	}
	if err := errors.Join(models.Annotate(tx, ps...), models.Annotate(tx, sk...)); err != nil {
		return inv, err
	}
	for _, p := range inv.projects {
		inv.scope = append(inv.scope, render.Project{ID: p.ID, Tag: p.Tag, Tags: p.Tags, Color: p.Color})
	}
	return inv, nil
}

// placed reports whether o is in use (SPEC §12): it, or the rack it is
// mounted in, sits anywhere but a stock-area.
func placed(o render.Obj, objs []render.Obj) bool {
	at := o.ParentType
	if at == models.KindRack {
		for _, r := range objs {
			if r.Kind == models.KindRack && r.ID == o.ParentID {
				at = r.ParentType
			}
		}
	}
	return at != models.KindStockArea
}

// inUse is the projects with an object of their own in use, by id.
func inUse(objs []render.Obj) map[uint]bool {
	use := map[uint]bool{}
	for _, o := range objs {
		if o.ProjectID != 0 && placed(o, objs) {
			use[o.ProjectID] = true
		}
	}
	return use
}

const day = 24 * time.Hour

func date(t time.Time) string { return t.UTC().Format(time.DateOnly) }

// Build is the document of the report of project (0: global) at now, by the
// account identified by its email. A window adds the alert history a scheduled report bundles.
func Build(tx *gorm.DB, now time.Time, project uint, w *Window, by string) (pdf.Doc, error) {
	inv, err := load(tx)
	if err != nil {
		return pdf.Doc{}, err
	}
	name := func(id uint) string {
		for _, p := range inv.projects {
			if p.ID == id {
				return p.ProjectName
			}
		}
		return "Internal"
	}
	projects := inv.projects
	d := pdf.Doc{Title: "Global report"}
	if project != 0 {
		projects = slices.DeleteFunc(slices.Clone(projects), func(p models.Project) bool { return p.ID != project })
		if len(projects) == 0 {
			return d, fmt.Errorf("%w: project %d does not exist", models.ErrInvalid, project)
		}
		d.Title, d.Code = "Project report: "+projects[0].ProjectName, projects[0].ProjectCode
	}
	d.Lines = []string{fmt.Sprintf("Generated %s UTC by %s.", now.UTC().Format(models.DateTimeLayout), by)}

	use := inUse(inv.objs)
	usage := pdf.Table{Title: "Projects in use", Header: []string{"Project", "Code", "Status"}, Empty: "No project."}
	n := 0
	for _, p := range projects {
		status := "inventory only"
		if use[p.ID] {
			status = "in use"
			n++
		}
		usage.Rows = append(usage.Rows, []string{p.ProjectName, p.ProjectCode, status})
	}
	d.Lines = append(d.Lines, fmt.Sprintf("%s in use (items placed), %d in inventory only.", models.Plural(int64(n), "project"), len(projects)-n))

	alerts, err := scheduler.Current(tx, now)
	if err != nil {
		return d, err
	}
	ongoing := pdf.Table{Title: "Ongoing alerts", Header: []string{"Alert", "Description", "Project"}, Empty: "No ongoing alert."}
	for _, a := range alerts {
		if project == 0 || a.ProjectID == project {
			ongoing.Rows = append(ongoing.Rows, []string{alertTitle(a.Trigger), alertDescription(a.ObjectKind, a.Message), name(a.ProjectID)})
		}
	}
	var events []models.MilestoneEvent
	if err := tx.Order("starts_at, id").Find(&events).Error; err != nil {
		return d, err
	}
	lines, more := summary(inv, project, events, now, name)
	d.Lines = append(d.Lines, lines...)
	d.Tables = append([]pdf.Table{usage, ongoing}, more...)
	if w != nil {
		h, err := history(tx, project, *w, name)
		if err != nil {
			return d, err
		}
		d.Tables = append(d.Tables, h)
	}

	for _, p := range projects {
		d.Chapters = append(d.Chapters, chapter(inv, p, events, now, name))
	}
	return d, nil
}

// soonDays is how far ahead the summary's "Next 14 days" looks.
const soonDays = 14

// summary is the report's first page past its usage and alerts (SPEC §12), over
// project's scope (0: everything): its racks' free U and its reservations in two
// lines, then what starts or ends in the next 14 days, the reservations on or
// ahead, and each rack's free capacity.
func summary(inv inventory, project uint, events []models.MilestoneEvent, now time.Time, name func(uint) string) ([]string, []pdf.Table) {
	today, horizon := date(now), date(now.AddDate(0, 0, soonDays))
	s := render.ScopeOf(inv.objs, inv.scope, render.Filter{Project: project}, today)
	where := locator(inv)
	day := func(t time.Time) string { return t.UTC().Format(models.DateLayout) }
	type soon struct {
		at         time.Time
		what, name string
		project    uint
	}
	var next []soon
	add := func(t *time.Time, what, n string, p uint) {
		if t != nil && date(*t) >= today && date(*t) <= horizon {
			next = append(next, soon{*t, what, n, p})
		}
	}
	res := pdf.Table{Title: "Reservations", Header: []string{"Name", "Kind", "Rack", "From", "To", "Project"}, Empty: "Nothing reserved now or ahead."}
	free := pdf.Table{Title: "Free capacity", Header: []string{"Rack", "In", "Room", "Building", "Height", "Free U"}, Empty: "No rack."}
	var racks, active, ahead, height int
	var freeU float64
	for _, o := range inv.objs {
		if !s.In(o) {
			continue
		}
		if o.Kind == models.KindRack {
			l := where(o)
			free.Rows = append(free.Rows, []string{o.Name, l.holder, l.roomName, l.buildingName, fmt.Sprintf("%dU", o.Height), fmt.Sprintf("%g", s.Free[o.ID])})
			racks, height, freeU = racks+1, height+o.Height, freeU+s.Free[o.ID]
		}
		if o.ReservationTo == nil || date(*o.ReservationTo) < today {
			continue
		}
		from := "now"
		if o.ReservationFrom != nil && date(*o.ReservationFrom) > today {
			from, ahead = day(*o.ReservationFrom), ahead+1
		} else {
			active++
		}
		res.Rows = append(res.Rows, []string{o.Name, render.KindLabel(o.Kind), where(o).rackName, from, day(*o.ReservationTo), name(o.ProjectID)})
		add(o.ReservationFrom, "Reserved from", o.Name, o.ProjectID)
		add(o.ReservationTo, "Released", o.Name, o.ProjectID)
	}
	for _, ev := range events {
		if project != 0 && ev.ProjectID != project {
			continue
		}
		add(&ev.From, "Milestone starts", ev.Name, ev.ProjectID)
		if date(ev.To) != date(ev.From) {
			add(&ev.To, "Milestone ends", ev.Name, ev.ProjectID)
		}
	}
	slices.SortStableFunc(next, func(a, b soon) int { return strings.Compare(date(a.at), date(b.at)) })
	soonT := pdf.Table{Title: fmt.Sprintf("Next %d days", soonDays), Header: []string{"Date", "What", "Name", "Project"}, Empty: fmt.Sprintf("Nothing starts or ends in the next %d days.", soonDays)}
	for _, n := range next {
		soonT.Rows = append(soonT.Rows, []string{day(n.at), n.what, n.name, name(n.project)})
	}
	lines := []string{
		fmt.Sprintf("%s in scope: %gU free of %dU.", models.Plural(int64(racks), "rack"), freeU, height),
		fmt.Sprintf("%s under way, %d ahead; %s in the next %d days.", models.Plural(int64(active), "reservation"), ahead, models.Plural(int64(len(next)), "date"), soonDays),
	}
	return lines, []pdf.Table{soonT, res, free}
}

func alertTitle(trigger string) string {
	switch trigger {
	case scheduler.PowerAlert:
		return "Power overload"
	case scheduler.Expired:
		return "Reservation expired"
	case scheduler.NearExpiration:
		return "Reservation ending soon"
	case scheduler.MilestoneDue:
		return "Milestone reminder"
	default:
		return trigger
	}
}

// Alert messages are stored as fired. Present the inventory kind in their
// generated prefix without touching the quoted name or any historic detail.
func alertDescription(kind models.Kind, message string) string {
	if rest, ok := strings.CutPrefix(message, string(kind)+` "`); ok {
		return render.KindLabel(kind) + ` "` + rest
	}
	return message
}

// history is the alert window w of project (0: all).
func history(tx *gorm.DB, project uint, w Window, name func(uint) string) (pdf.Table, error) {
	q := tx.Order("fired_at DESC, id DESC")
	if project != 0 {
		q = q.Where("project_id = ?", project)
	}
	t := pdf.Table{Title: "Last " + models.Plural(int64(w.Last), "alert"), Header: []string{"Fired", "Alert", "Description", "Project"}, Empty: "No alert."}
	if w.Last > 0 {
		q = q.Limit(w.Last)
	} else if w.SincePrevious {
		from, to := w.From.UTC(), w.To.UTC()
		q = q.Where("fired_at > ? AND fired_at <= ?", from, to)
		t.Title = fmt.Sprintf("Alerts from %s to %s", from.Format(time.RFC3339Nano), to.Format(time.RFC3339Nano))
	} else {
		from, to := w.From.UTC().Truncate(day), w.To.UTC().Truncate(day).Add(day)
		q = q.Where("fired_at >= ? AND fired_at < ?", from, to)
		t.Title = fmt.Sprintf("Alerts from %s to %s", from.Format(models.DateLayout), w.To.UTC().Format(models.DateLayout))
	}
	var fired []models.FiredAlert
	if err := q.Find(&fired).Error; err != nil {
		return t, err
	}
	for _, f := range fired {
		t.Rows = append(t.Rows, []string{f.FiredAt.UTC().Format(models.DateTimeLayout), alertTitle(f.Trigger), alertDescription(f.ObjectKind, f.Message), name(f.ProjectID)})
	}
	return t, nil
}

// chapter is project p's: what is in its scope (owned, or carrying its
// relation tag, and the racks holding those), its milestones, then a page per
// floor holding anything in scope and per pair of racks in scope.
func chapter(inv inventory, p models.Project, events []models.MilestoneEvent, now time.Time, name func(uint) string) pdf.Chapter {
	today := date(now)
	s := render.ScopeOf(inv.objs, inv.scope, render.Filter{Project: p.ID}, today)
	ch := pdf.Chapter{Title: p.ProjectName, Code: p.ProjectCode}
	rackName := map[uint]string{}
	for _, o := range inv.objs {
		if o.Kind == models.KindRack {
			rackName[o.ID] = o.Name
		}
	}
	items := pdf.Table{Title: "Items in scope", Header: []string{"Name", "Kind", "Rack", "Project"}, Empty: "Nothing in scope."}
	var racks []render.Obj
	for _, o := range inv.objs {
		if !s.In(o) {
			continue
		}
		items.Rows = append(items.Rows, []string{o.Name, render.KindLabel(o.Kind), rackName[render.RackOf(o)], name(o.ProjectID)})
		if o.Kind == models.KindRack {
			racks = append(racks, o)
		}
	}
	ms := pdf.Table{Title: "Milestones", Header: []string{"Name", "From", "To", "Status"}, Empty: "No milestone."}
	for _, ev := range events {
		if ev.ProjectID != p.ID {
			continue
		}
		status := "ongoing"
		if date(ev.To) < today {
			status = "past"
		} else if date(ev.From) > today {
			status = "future"
		}
		ms.Rows = append(ms.Rows, []string{ev.Name, ev.From.UTC().Format(models.DateLayout), ev.To.UTC().Format(models.DateLayout), status})
	}
	ch.Tables = []pdf.Table{items, ms}

	lit := s.Lit(inv.objs)
	for _, f := range inv.floors {
		plan, building := floorPlan(inv, s, f)
		if litOn(inv, lit, plan) {
			ch.Views = append(ch.Views, pdf.View{Title: fmt.Sprintf("%s / %s", building, f.Name), Legend: render.PlanLegend, Drawings: []render.Drawing{render.FloorPlan(plan)}})
		}
	}
	ch.Views = append(ch.Views, rackViews(inv, racks, s, nil)...)
	return ch
}

// floorPlan is floor f's plan under s, and its building's name.
func floorPlan(inv inventory, s render.Scope, f models.Floor) (render.Plan, string) {
	rackIn, rackColor := map[uint]string{}, map[uint]string{}
	for _, o := range inv.objs {
		if o.Kind == models.KindRack && o.ParentType == models.KindRackSpace {
			rackIn[o.ParentID] = o.Name
			rackColor[o.ParentID] = render.ColorOf(o.ProjectID, inv.scope)
		}
	}
	plan := render.Plan{Floor: f.ID, Lit: s.Lit(inv.objs), RackIn: rackIn, RackColor: rackColor, Tables: inv.tables, StockAreas: inv.stockAreas, RackSpaces: inv.rackSpaces, Sockets: inv.sockets,
		Power: render.PowerLinks(inv.objs, inv.cables)}
	for _, r := range inv.rooms {
		if r.FloorID == f.ID {
			plan.Rooms = append(plan.Rooms, r)
		}
	}
	building := ""
	for _, b := range inv.buildings {
		if b.ID == f.BuildingID {
			plan.Walls, building = b.Walls, b.Name
		}
	}
	return plan, building
}

// rackViews are racks under s, two to a page.
func rackViews(inv inventory, racks []render.Obj, s render.Scope, claims map[uint][]render.Obj) []pdf.View {
	var views []pdf.View
	for pair := range slices.Chunk(racks, 2) {
		v := pdf.View{}
		var names []string
		for _, r := range pair {
			contents := render.ContentsOf(inv.objs, r.ID)
			drawing := render.Rack(r, contents, s, inv.scope)
			if claims != nil {
				drawing = render.WithClaims(drawing, r, contents, claims[r.ID])
			}
			v.Drawings = append(v.Drawings, drawing)
			names = append(names, r.Name)
		}
		v.Title = "Racks: " + strings.Join(names, ", ")
		views = append(views, v)
	}
	return views
}

// litOn reports whether a place on plan's floor, in one of its rooms or on the
// floor itself, is lit.
func litOn(inv inventory, lit map[string]bool, plan render.Plan) bool {
	on := map[string]bool{fmt.Sprintf("%s:%d", models.KindFloor, plan.Floor): true}
	for _, r := range plan.Rooms {
		on[fmt.Sprintf("%s:%d", models.KindRoom, r.ID)] = true
	}
	type place struct {
		kind  string
		id    uint
		where string
	}
	var places []place
	room := func(id uint) string { return fmt.Sprintf("%s:%d", models.KindRoom, id) }
	for _, x := range inv.rackSpaces {
		places = append(places, place{"rack-space", x.ID, room(x.RoomID)})
	}
	for _, x := range inv.tables {
		places = append(places, place{"table", x.ID, room(x.RoomID)})
	}
	for _, x := range inv.stockAreas {
		places = append(places, place{"stock-area", x.ID, fmt.Sprintf("%s:%d", x.ParentType, x.ParentID)})
	}
	for _, x := range inv.sockets {
		places = append(places, place{"power-socket", x.ID, room(x.RoomID)})
	}
	return slices.ContainsFunc(places, func(p place) bool { return on[p.where] && lit[fmt.Sprintf("%s:%d", p.kind, p.id)] })
}

// Generate is the PDF of Build.
func Generate(tx *gorm.DB, now time.Time, project uint, w *Window, by string) ([]byte, error) {
	d, err := Build(tx, now, project, w, by)
	if err != nil {
		return nil, err
	}
	return pdf.Build(d)
}
