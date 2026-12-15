package report

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/pdf"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/render"
)

var now = time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

type world struct {
	t          *testing.T
	db         *gorm.DB
	a, b, c, d models.Project
	ra, ri, rc models.Rack
	stock      models.StockArea
	f1, f2     models.Floor
}

func (w *world) create(vs ...any) {
	w.t.Helper()
	for _, v := range vs {
		if m, ok := v.(models.Model); ok {
			if err := m.Validate(); err != nil {
				w.t.Fatal(err)
			}
		}
		if err := w.db.Create(v).Error; err != nil {
			w.t.Fatal(err)
		}
		if m, ok := v.(models.Model); ok {
			if err := models.WriteTags(w.db, m); err != nil {
				w.t.Fatal(err)
			}
		}
	}
}

func quad(x, y, w, h float64) []models.Point {
	return []models.Point{{X: x, Y: y}, {X: x + w, Y: y}, {X: x + w, Y: y + h}, {X: x, Y: y + h}}
}

func inRack(r models.Rack) models.Parent {
	return models.Parent{ParentType: models.KindRack, ParentID: r.ID}
}

// newWorld: projects A, B, C, D. A owns rack ra (in rs1) and a server in it,
// and a ::vm relation on the internal server vm-host in the internal rack ri
// (rs2), which also holds B's server through b::srv. C's rack rc and its
// server sit in the stock-area, as does C's workstation: C is inventory only.
// D has nothing. Floor f2 holds only an empty rack-space.
func newWorld(t *testing.T) *world {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open("file::memory:?_pragma=foreign_keys(1)"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := gdb.AutoMigrate(models.Tables()...); err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, db: gdb}
	w.a = models.Project{ProjectCode: "PA", ProjectName: "A", Color: "red"}
	w.b = models.Project{ProjectCode: "PB", ProjectName: "B", Color: "pink"}
	w.c = models.Project{ProjectCode: "PC", ProjectName: "C", Color: "orange"}
	w.d = models.Project{ProjectCode: "PD", ProjectName: "D", Color: "brown"}
	w.create(&w.a, &w.b, &w.c, &w.d)
	bld := models.Building{Base: models.Base{Name: "HQ"}, Walls: []models.Point{{X: 0, Y: 0}, {X: 8000, Y: 0}}}
	w.create(&bld)
	w.f1 = models.Floor{Base: models.Base{Name: "F1"}, BuildingID: bld.ID}
	w.f2 = models.Floor{Base: models.Base{Name: "F2"}, BuildingID: bld.ID}
	w.create(&w.f1, &w.f2)
	r1 := models.Room{Base: models.Base{Name: "R1"}, FloorID: w.f1.ID, Shape: models.Shape{Corners: quad(0, 0, 6000, 4000)}}
	r2 := models.Room{Base: models.Base{Name: "R2"}, FloorID: w.f2.ID, Shape: models.Shape{Corners: quad(0, 0, 3000, 3000)}}
	w.create(&r1, &r2)
	rs1 := models.RackSpace{Base: models.Base{Name: "rs1"}, InRoom: models.InRoom{RoomID: r1.ID}, Position: models.Position{X: ptr(1000.0), Y: ptr(1000.0)}}
	rs2 := models.RackSpace{Base: models.Base{Name: "rs2"}, InRoom: models.InRoom{RoomID: r1.ID}, Position: models.Position{X: ptr(2000.0), Y: ptr(1000.0)}}
	rs3 := models.RackSpace{Base: models.Base{Name: "rs3"}, InRoom: models.InRoom{RoomID: r2.ID}, Position: models.Position{X: ptr(1000.0), Y: ptr(1000.0)}}
	w.create(&rs1, &rs2, &rs3)
	w.stock = models.StockArea{Base: models.Base{Name: "dock"}, Parent: models.Parent{ParentType: models.KindRoom, ParentID: r1.ID}, Shape: models.Shape{Corners: quad(3000, 2000, 2000, 1000)}}
	w.create(&w.stock, &models.PowerSocket{Base: models.Base{Name: "s"}, InRoom: models.InRoom{RoomID: r1.ID}, Type: models.SocketTypes[0]})
	stock := models.Parent{ParentType: models.KindStockArea, ParentID: w.stock.ID}

	w.ra = models.Rack{Base: models.Base{Name: "ra"}, Owned: models.Owned{ProjectID: &w.a.ID}, Parent: models.Parent{ParentType: models.KindRackSpace, ParentID: rs1.ID}, Height: 12, Shape: "4-posts"}
	w.ri = models.Rack{Base: models.Base{Name: "ri", Tagged: models.Tagged{Tags: []string{"b::srv", "internal"}}}, Parent: models.Parent{ParentType: models.KindRackSpace, ParentID: rs2.ID}, Height: 12, Shape: "4-posts"}
	w.rc = models.Rack{Base: models.Base{Name: "rc"}, Owned: models.Owned{ProjectID: &w.c.ID}, Parent: stock, Height: 6, Shape: "2-posts"}
	w.create(&w.ra, &w.ri, &w.rc)
	srv := func(name string, project *uint, at models.Parent, u float64, tags ...string) *models.Server {
		return &models.Server{Base: models.Base{Name: name, Tagged: models.Tagged{Tags: tags}}, Owned: models.Owned{ProjectID: project}, Parent: at,
			Size: 1, Depth: "full", Mount: models.Mount{UPosition: &u}}
	}
	w.create(
		srv("a-db", &w.a.ID, inRack(w.ra), 1),
		srv("vm-host", nil, inRack(w.ri), 5, "a::vm", "internal"),
		srv("b-app", &w.b.ID, inRack(w.ri), 1),
		srv("c-box", &w.c.ID, inRack(w.rc), 1),
		&models.NonRackEquipment{Base: models.Base{Name: "c-ws"}, Owned: models.Owned{ProjectID: &w.c.ID}, Parent: stock},
	)
	// Milestones of A: past, ongoing (today), future; and one of B.
	day := func(n int) time.Time { return now.Truncate(24*time.Hour).AddDate(0, 0, n) }
	w.create(
		&models.MilestoneEvent{ProjectID: w.a.ID, Name: "kickoff", From: day(-10), To: day(-1)},
		&models.MilestoneEvent{ProjectID: w.a.ID, Name: "install", From: day(0), To: day(0)},
		&models.MilestoneEvent{ProjectID: w.a.ID, Name: "handover", From: day(1), To: day(5)},
		&models.MilestoneEvent{ProjectID: w.b.ID, Name: "b-only", From: day(1), To: day(2)},
	)
	return w
}

func rows(t pdf.Table) []string {
	var out []string
	for _, r := range t.Rows {
		out = append(out, strings.Join(r, "|"))
	}
	return out
}

func want(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

func TestGlobal(t *testing.T) {
	w := newWorld(t)
	// An ongoing alert on each of A and the internal rack (none).
	w.db.Model(&models.Server{}).Where("name = ?", "a-db").Update("reservation_to", now.AddDate(0, 0, -1))
	w.db.Model(&models.Rack{}).Where("id = ?", w.ri.ID).Update("reservation_to", now.AddDate(0, 0, -2))
	d, err := Build(w.db, now, 0, nil, "admin@x.io")
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Global report" {
		t.Error(d.Title)
	}
	want(t, "lines", d.Lines, []string{"Generated 30 Nov 2026 10:00 UTC by admin@x.io.", "2 projects in use (items placed), 2 in inventory only.",
		"3 racks in scope: 26U free of 30U.", "0 reservations under way, 0 ahead; 5 dates in the next 14 days."})
	var titles []string
	for _, tb := range d.Tables {
		titles = append(titles, tb.Title)
	}
	want(t, "tables: no alert history unscheduled", titles, []string{"Projects in use", "Ongoing alerts", "Next 14 days", "Reservations", "Free capacity"})
	want(t, "usage", rows(d.Tables[0]), []string{"A|PA|in use", "B|PB|in use", "C|PC|inventory only", "D|PD|inventory only"})
	want(t, "ongoing", rows(d.Tables[1]), []string{
		`Reservation expired|Rack "ri": reservation expired on 28 Nov 2026|Internal`,
		`Reservation expired|Server "a-db": reservation expired on 29 Nov 2026|A`,
		`Milestone reminder|milestone "install": 30 Nov 2026 to 30 Nov 2026, under way|A`,
	})
	if len(d.Chapters) != 4 {
		t.Fatalf("%d chapters", len(d.Chapters))
	}
	a := d.Chapters[0]
	if a.Title != "A" || a.Code != "PA" {
		t.Error(a.Title, a.Code)
	}
	// A's own rack and server, the internal server carrying a::vm, and the rack holding it.
	want(t, "A items", rows(a.Tables[0]), []string{"ra|Rack|ra|A", "ri|Rack|ri|Internal", "a-db|Server|ra|A", "vm-host|Server|ri|Internal"})
	want(t, "A milestones", rows(a.Tables[1]), []string{"kickoff|20 Nov 2026|29 Nov 2026|past", "install|30 Nov 2026|30 Nov 2026|ongoing", "handover|1 Dec 2026|5 Dec 2026|future"})
	var views []string
	if len(a.Views) == 0 || a.Views[0].Legend != render.PlanLegend {
		t.Fatal("the report's floor plan needs its legend")
	}
	for _, v := range a.Views {
		views = append(views, fmt.Sprintf("%s (%d)", v.Title, len(v.Drawings)))
	}
	want(t, "A views: F1 only (F2 holds nothing in scope), one page for its two racks", views, []string{"HQ / F1 (1)", "Racks: ra, ri (2)"})
	plan := a.Views[0].Drawings[0]
	var labels []string
	for _, l := range plan.Labels {
		labels = append(labels, l.Text)
	}
	want(t, "plan labels: racks named in their rack-spaces", labels, []string{"R1", "dock", "ra", "ri"})
	if !strings.Contains(string(plan.SVG), `fill="#c4c9cf"`) || !strings.Contains(string(plan.SVG), `opacity="0.25"`) {
		t.Error("plan: rs1/rs2 lit, the dock dimmed")
	}
	// In ri, b-app is out of A's scope: dimmed, in B's pink.
	ri := string(a.Views[1].Drawings[1].SVG)
	if !strings.Contains(ri, `<rect x="0" y="270" width="160" height="20" fill="#ec407a" stroke="#000" stroke-opacity="0.35" stroke-width="1" opacity="0.3"/>`) {
		t.Errorf("ri: b-app not dimmed in pink: %s", ri)
	}

	b := d.Chapters[1]
	want(t, "B items: its server and the rack it uses through b::srv", rows(b.Tables[0]), []string{"ri|Rack|ri|Internal", "b-app|Server|ri|B"})
	want(t, "B milestones", rows(b.Tables[1]), []string{"b-only|1 Dec 2026|2 Dec 2026|future"})
	c := d.Chapters[2]
	want(t, "C items, in stock", rows(c.Tables[0]), []string{"rc|Rack|rc|C", "c-box|Server|rc|C", "c-ws|Non-rack equipment||C"})
	if len(c.Views) != 2 || c.Views[1].Title != "Racks: rc" {
		t.Errorf("C views: %+v", c.Views)
	}
	dd := d.Chapters[3]
	if len(dd.Tables[0].Rows) != 0 || len(dd.Tables[1].Rows) != 0 || len(dd.Views) != 0 {
		t.Errorf("D: %+v", dd)
	}
}

func TestProject(t *testing.T) {
	w := newWorld(t)
	w.db.Model(&models.Server{}).Where("name = ?", "a-db").Update("reservation_to", now.AddDate(0, 0, -1))
	w.db.Model(&models.Server{}).Where("name = ?", "b-app").Update("reservation_to", now.AddDate(0, 0, -1))
	d, err := Build(w.db, now, w.b.ID, nil, "pm@x.io")
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Project report: B" || d.Code != "PB" || len(d.Chapters) != 1 || d.Chapters[0].Title != "B" || d.Chapters[0].Code != "PB" {
		t.Fatal(d.Title, d.Code, len(d.Chapters))
	}
	want(t, "lines", d.Lines[1:3], []string{"1 project in use (items placed), 0 in inventory only.", "1 rack in scope: 10U free of 12U."})
	want(t, "usage", rows(d.Tables[0]), []string{"B|PB|in use"})
	want(t, "ongoing: B's only", rows(d.Tables[1]), []string{`Reservation expired|Server "b-app": reservation expired on 29 Nov 2026|B`})

	if _, err := Build(w.db, now, 99, nil, "x"); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("unknown project: %v", err)
	}
	b, err := Generate(w.db, now, w.b.ID, nil, "pm@x.io")
	if err != nil || !strings.HasPrefix(string(b), "%PDF-") {
		t.Fatalf("generate: %v", err)
	}
	if _, err := Generate(w.db, now, 99, nil, "x"); err == nil {
		t.Error("generate: unknown project")
	}
}

// The summary (Q17/Q18): the next 14 days, the reservations on or ahead, each rack's free U.
func TestSummary(t *testing.T) {
	w := newWorld(t)
	set := func(name string, f map[string]any) { w.db.Model(&models.Server{}).Where("name = ?", name).Updates(f) }
	set("a-db", map[string]any{"reservation_to": now.AddDate(0, 0, 3)})                                             // under way
	set("b-app", map[string]any{"reservation_from": now.AddDate(0, 0, 2), "reservation_to": now.AddDate(0, 0, 20)}) // ahead, released past the horizon
	set("c-box", map[string]any{"reservation_to": now.AddDate(0, 0, -1)})                                           // over
	d, err := Build(w.db, now, 0, nil, "x")
	if err != nil {
		t.Fatal(err)
	}
	want(t, "lines", d.Lines[2:], []string{"3 racks in scope: 26U free of 30U.", "1 reservation under way, 1 ahead; 7 dates in the next 14 days."})
	want(t, "next 14 days, by date, a one-day milestone once", rows(d.Tables[2]), []string{
		"30 Nov 2026|Milestone starts|install|A",
		"1 Dec 2026|Milestone starts|handover|A",
		"1 Dec 2026|Milestone starts|b-only|B",
		"2 Dec 2026|Reserved from|b-app|B",
		"2 Dec 2026|Milestone ends|b-only|B",
		"3 Dec 2026|Released|a-db|A",
		"5 Dec 2026|Milestone ends|handover|A",
	})
	want(t, "reservations", rows(d.Tables[3]), []string{"a-db|Server|ra|now|3 Dec 2026|A", "b-app|Server|ri|2 Dec 2026|20 Dec 2026|B"})
	want(t, "free capacity", rows(d.Tables[4]), []string{"ra|rs1|R1|HQ|12U|11", "ri|rs2|R1|HQ|12U|10", "rc|dock|R1|HQ|6U|5"})

	d, _ = Build(w.db, now, w.b.ID, nil, "x")
	want(t, "B lines", d.Lines[2:], []string{"1 rack in scope: 10U free of 12U.", "0 reservations under way, 1 ahead; 3 dates in the next 14 days."})
	want(t, "B next 14 days", rows(d.Tables[2]), []string{"1 Dec 2026|Milestone starts|b-only|B", "2 Dec 2026|Reserved from|b-app|B", "2 Dec 2026|Milestone ends|b-only|B"})
	want(t, "B free capacity", rows(d.Tables[4]), []string{"ri|rs2|R1|HQ|12U|10"})
}

func TestInUse(t *testing.T) {
	w := newWorld(t)
	// D's workstation on a table is placed; C's rack moving into a rack-space places it and its server.
	tbl := models.Table{Base: models.Base{Name: "bench"}, InRoom: models.InRoom{RoomID: 1}}
	w.create(&tbl, &models.NonRackEquipment{Base: models.Base{Name: "d-ws"}, Owned: models.Owned{ProjectID: &w.d.ID}, Parent: models.Parent{ParentType: models.KindTable, ParentID: tbl.ID}})
	d, _ := Build(w.db, now, 0, nil, "x")
	want(t, "usage", rows(d.Tables[0]), []string{"A|PA|in use", "B|PB|in use", "C|PC|inventory only", "D|PD|in use"})
	w.db.Model(&models.NonRackEquipment{}).Where("name = ?", "c-ws").Update("project_id", w.d.ID)
	w.db.Model(&models.Rack{}).Where("id = ?", w.rc.ID).Updates(map[string]any{"parent_type": models.KindRackSpace, "parent_id": 3})
	d, _ = Build(w.db, now, 0, nil, "x")
	want(t, "usage after", rows(d.Tables[0]), []string{"A|PA|in use", "B|PB|in use", "C|PC|in use", "D|PD|in use"})
}

func TestHistory(t *testing.T) {
	w := newWorld(t)
	at := func(d, h int) time.Time { return time.Date(2026, 11, d, h, 0, 0, 0, time.UTC) }
	w.create(
		&models.FiredAlert{Trigger: "t1", ObjectKind: "server", ObjectID: 1, ProjectID: w.a.ID, Message: "m1", FiredAt: at(10, 0)},
		&models.FiredAlert{Trigger: "t2", ObjectKind: "server", ObjectID: 2, ProjectID: w.b.ID, Message: "m2", FiredAt: at(11, 23)},
		&models.FiredAlert{Trigger: "t3", ObjectKind: "rack", ObjectID: 2, ProjectID: 0, Message: "m3", FiredAt: at(12, 0)},
		&models.FiredAlert{Trigger: "t4", ObjectKind: "server", ObjectID: 1, ProjectID: w.a.ID, Message: "m4", FiredAt: at(13, 5)},
		&models.FiredAlert{Trigger: "t5", ObjectKind: "server", ObjectID: 1, ProjectID: w.a.ID, Message: "m5", FiredAt: at(14, 0)},
	)
	for _, c := range []struct {
		name    string
		project uint
		w       Window
		title   string
		rows    []string
	}{
		{"last 2, all", 0, Window{Last: 2}, "Last 2 alerts", []string{"14 Nov 2026 00:00|t5|m5|A", "13 Nov 2026 05:00|t4|m4|A"}},
		{"last 9 of A", w.a.ID, Window{Last: 9}, "Last 9 alerts", []string{"14 Nov 2026 00:00|t5|m5|A", "13 Nov 2026 05:00|t4|m4|A", "10 Nov 2026 00:00|t1|m1|A"}},
		{"days 11 to 13, whole days, all", 0, Window{From: at(11, 12), To: at(13, 1)}, "Alerts from 11 Nov 2026 to 13 Nov 2026",
			[]string{"13 Nov 2026 05:00|t4|m4|A", "12 Nov 2026 00:00|t3|m3|Internal", "11 Nov 2026 23:00|t2|m2|B"}},
		{"days 10 to 13 of A", w.a.ID, Window{From: at(10, 0), To: at(13, 0)}, "Alerts from 10 Nov 2026 to 13 Nov 2026", []string{"13 Nov 2026 05:00|t4|m4|A", "10 Nov 2026 00:00|t1|m1|A"}},
		{"nothing", w.d.ID, Window{Last: 5}, "Last 5 alerts", nil},
	} {
		d, err := Build(w.db, now, c.project, &c.w, "x")
		if err != nil {
			t.Fatal(err)
		}
		h := d.Tables[len(d.Tables)-1] // the history comes last
		if h.Title != c.title || h.Empty != "No alert." || !slices.Equal(h.Header, []string{"Fired", "Alert", "Description", "Project"}) {
			t.Errorf("%s: %+v", c.name, h)
		}
		want(t, c.name, rows(h), c.rows)
	}
}

func TestSpecs(t *testing.T) {
	s := Specs(func(string) string { return "" })
	if len(s) != 3 || s["daily"] != "@daily" || s["weekly"] != "@weekly" || s["monthly"] != "@monthly" {
		t.Fatal(s)
	}
	if s := Specs(func(k string) string { return map[string]string{"REPORT_DAILY_SPEC": "@every 2s"}[k] }); s["daily"] != "@every 2s" || s["weekly"] != "@weekly" {
		t.Fatal(s)
	}
	env := map[string]string{"REPORT_WEEKLY_SPEC": "0 6 * * 1", "REPORT_MONTHLY_SPEC": "0 6 2 * *"}
	if s := Specs(func(k string) string { return env[k] }); s["daily"] != "@daily" || s["weekly"] != "0 6 * * 1" || s["monthly"] != "0 6 2 * *" {
		t.Fatal(s)
	}
	// The cadences' meaning, in UTC: from a Wednesday mid-month.
	from := time.Date(2026, 12, 16, 15, 4, 0, 0, time.UTC)
	for cadence, next := range map[string]time.Time{
		"daily":   time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC),
		"weekly":  time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), // Sunday
		"monthly": time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
	} {
		sched, err := cron.ParseStandard(s[cadence])
		if err != nil {
			t.Fatal(err)
		}
		if got := sched.Next(from); !got.Equal(next) {
			t.Errorf("%s: next %v, want %v", cadence, got, next)
		}
	}
}

// accounts: 1 admin logged in, 2 admin never, 3 engineer of A logged in, 4
// system-engineer of A never, 5 project-manager of B logged in, 6 viewer
// logged in with a role on A slipped in, 7 tech with no role logged in.
func (w *world) accounts() {
	for _, a := range []models.Account{
		{Email: "admin@x.io", GlobalRole: models.RoleAdmin}, {Email: "admin-new@x.io", GlobalRole: models.RoleAdmin},
		{Email: "eng-a@x.io", GlobalRole: models.RoleTech}, {Email: "se-a@x.io", GlobalRole: models.RoleTech},
		{Email: "pm-b@x.io", GlobalRole: models.RoleTech}, {Email: "viewer@x.io", GlobalRole: models.RoleViewer},
		{Email: "tech@x.io", GlobalRole: models.RoleTech},
	} {
		w.create(&a)
	}
	w.create(&models.ProjectMembership{AccountID: 3, ProjectID: w.a.ID, Role: models.RoleEngineer},
		&models.ProjectMembership{AccountID: 4, ProjectID: w.a.ID, Role: models.RoleSystemEngineer},
		&models.ProjectMembership{AccountID: 5, ProjectID: w.b.ID, Role: models.RoleProjectManager},
		&models.ProjectMembership{AccountID: 6, ProjectID: w.a.ID, Role: models.RoleEngineer})
	w.db.Exec("UPDATE accounts SET last_login_at = ? WHERE id IN (1, 3, 5, 6, 7)", now)
}

func emails(as []models.Account) []string {
	var out []string
	for _, a := range as {
		out = append(out, a.Email)
	}
	return out
}

func TestRecipients(t *testing.T) {
	w := newWorld(t)
	w.accounts()
	for project, wantTo := range map[uint][]string{
		0:      {"admin@x.io"},
		w.a.ID: {"admin@x.io", "eng-a@x.io"},
		w.b.ID: {"admin@x.io", "pm-b@x.io"},
		w.d.ID: {"admin@x.io"},
	} {
		to, err := Recipients(w.db, project)
		if err != nil {
			t.Fatal(err)
		}
		want(t, fmt.Sprintf("project %d", project), emails(to), wantTo)
	}
}

type sent struct{ to, subject, body string }

type fakeMailer struct {
	mu   sync.Mutex
	sent []sent
	err  error
}

func (f *fakeMailer) Send(_ context.Context, to, subject, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sent{to, subject, body})
	return f.err
}

func (f *fakeMailer) list() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, s := range f.sent {
		out = append(out, s.to+" "+s.subject+": "+s.body)
	}
	return out
}

// A since-previous run keeps the moment of the previous run, not its day.
func TestRunSincePrevious(t *testing.T) {
	w := newWorld(t)
	w.accounts()
	last := now.Add(-90 * time.Minute)
	since := models.ScheduledReport{Cadence: "monthly", SincePrevious: true, CreatedBy: "admin@x.io", LastRunAt: &last}
	w.create(&since)
	r := Runner{DB: w.db, Mailer: &fakeMailer{}, Now: func() time.Time { return now }}
	if err := r.RunOne(context.Background(), &since); err != nil {
		t.Fatal(err)
	}
	var kept models.Report
	w.db.First(&kept)
	if !kept.SincePrevious || kept.AlertsFrom == nil || !kept.AlertsFrom.Equal(last) || !kept.AlertsTo.Equal(now) {
		t.Fatalf("since-previous report window = %v to %v (since %v)", kept.AlertsFrom, kept.AlertsTo, kept.SincePrevious)
	}
}

func TestRun(t *testing.T) {
	w := newWorld(t)
	w.accounts()
	from, to := now.AddDate(0, 0, -7), now
	w.create(
		&models.ScheduledReport{ProjectID: &w.a.ID, Cadence: "daily", LastAlerts: 2, CreatedBy: "se-a@x.io"},
		&models.ScheduledReport{Cadence: "weekly", AlertsFrom: &from, AlertsTo: &to, CreatedBy: "admin@x.io"},
		&models.ScheduledReport{Cadence: "daily", AlertsFrom: &from, AlertsTo: &to, CreatedBy: "admin@x.io"},
	)
	w.db.Exec("UPDATE accounts SET display_name = 'SE of A' WHERE email = 'se-a@x.io'")
	m := &fakeMailer{}
	r := Runner{DB: w.db, Mailer: m, Now: func() time.Time { return now }, PublicURL: "https://rr.example"}
	if err := r.Run(context.Background(), "daily"); err != nil {
		t.Fatal(err)
	}
	var reps []models.Report
	w.db.Order("id").Find(&reps)
	if len(reps) != 2 || reps[0].LastAlerts != 2 || reps[0].AlertsFrom != nil ||
		reps[1].LastAlerts != 0 || reps[1].AlertsFrom == nil || reps[1].AlertsTo == nil ||
		!reps[1].AlertsFrom.Equal(from.UTC().Truncate(day)) || !reps[1].AlertsTo.Equal(to.UTC().Truncate(day)) || reps[1].SincePrevious {
		t.Fatal("scheduled reports did not retain their generated alert windows")
	}
	// The PDF identifies the scheduler by account email even when a display name is set.
	if _, err := exec.LookPath("pdftotext"); err == nil {
		for i, by := range []string{"by se-a@x.io (daily schedule).", "by admin@x.io (daily schedule)."} {
			path := filepath.Join(t.TempDir(), "r.pdf")
			os.WriteFile(path, reps[i].PDF, 0o644)
			out, _ := exec.Command("pdftotext", path, "-").Output()
			if !strings.Contains(strings.Join(strings.Fields(string(out)), " "), by) {
				t.Errorf("report %d does not say %q", i+1, by)
			}
		}
	}
	var got []string
	for _, x := range reps {
		got = append(got, fmt.Sprintf("%s p%v s%d %s pdf:%v", x.Type, deref(x.ProjectID), *x.ScheduleID, x.CreatedBy, strings.HasPrefix(string(x.PDF), "%PDF-")))
	}
	want(t, "daily reports", got, []string{"scheduled p1 s1 se-a@x.io pdf:true", "scheduled p0 s3 admin@x.io pdf:true"})
	want(t, "daily mails: logged-in viewers of each scope only", m.list(), []string{
		"admin@x.io Re::Rack report: Your daily scheduled report (schedule 1) is ready: https://rr.example/reports/?report=1",
		"eng-a@x.io Re::Rack report: Your daily scheduled report (schedule 1) is ready: https://rr.example/reports/?report=1",
		"admin@x.io Re::Rack report: Your daily scheduled report (schedule 3) is ready: https://rr.example/reports/?report=2",
	})
	d, _ := Build(w.db, now, w.a.ID, &Window{Last: 2}, "se-a@x.io (daily schedule)")
	if d.Lines[0] != "Generated 30 Nov 2026 10:00 UTC by se-a@x.io (daily schedule)." || d.Tables[len(d.Tables)-1].Title != "Last 2 alerts" {
		t.Error(d.Lines, d.Tables[len(d.Tables)-1].Title)
	}

	want(t, "run state: the daily ones ran, the weekly one never", runState(w), []string{
		"1 true sent: report 1 mailed to 2 recipients", "2 false : ", "3 true sent: report 2 mailed to 1 recipient"})

	m.sent, m.err = nil, errors.New("smtp down")
	if err := r.Run(context.Background(), "weekly"); err == nil || !strings.Contains(err.Error(), "smtp down") {
		t.Errorf("weekly with mail down: %v", err)
	}
	if n := w.db.Find(&[]models.Report{}).RowsAffected; n != 3 || len(m.sent) != 1 {
		t.Errorf("weekly: %d reports, %d mails: the report stays, the mail was tried", n, len(m.sent))
	}
	if got := runState(w)[1]; got != "2 true failed: report 3 stored, but not mailed to everyone: smtp down" {
		t.Errorf("failed mail recorded as %q", got)
	}
	if err := r.Run(context.Background(), "monthly"); err != nil {
		t.Error(err)
	}
	// A schedule whose project went away fails alone.
	m.err = nil
	w.db.Exec("UPDATE scheduled_reports SET project_id = 99 WHERE id = 1")
	if err := r.Run(context.Background(), "daily"); err == nil || !strings.Contains(err.Error(), "schedule 1:") {
		t.Errorf("gone project: %v", err)
	}
	if n := w.db.Find(&[]models.Report{}).RowsAffected; n != 4 {
		t.Errorf("%d reports: schedule 3 still ran", n)
	}
}

// runState is each schedule's id, whether it ever ran, and how its last run went.
func runState(w *world) []string {
	var list []models.ScheduledReport
	w.db.Order("id").Find(&list)
	var out []string
	for _, s := range list {
		out = append(out, fmt.Sprintf("%d %v %s: %s", s.ID, s.LastRunAt != nil && s.LastRunAt.Equal(now), s.LastRunStatus, s.LastRunDetail))
	}
	return out
}

// TestRunOne: a paused schedule is skipped by its cadence yet runs when asked;
// a run that mails nobody says why; without a PublicURL the mail names the page.
func TestRunOne(t *testing.T) {
	w := newWorld(t)
	w.create(&models.ScheduledReport{Cadence: "daily", LastAlerts: 1, Paused: true, CreatedBy: "admin@x.io"})
	m := &fakeMailer{}
	r := Runner{DB: w.db, Mailer: m, Now: func() time.Time { return now }}
	if err := r.Run(context.Background(), "daily"); err != nil {
		t.Fatal(err)
	}
	want(t, "paused: not run by its cadence", runState(w), []string{"1 false : "})
	var s models.ScheduledReport
	w.db.First(&s)
	if err := r.RunOne(context.Background(), &s); err != nil {
		t.Fatal(err)
	}
	if s.LastRunStatus != models.RunNotMailed || !s.LastRunAt.Equal(now) {
		t.Errorf("the schedule given is not updated: %+v", s)
	}
	want(t, "nobody to mail", runState(w), []string{"1 true not-mailed: report 1 stored; no recipient has logged in yet"})

	w.accounts()
	r.Mailer = mail.LogMailer{}
	log.SetOutput(io.Discard)
	err := r.RunOne(context.Background(), &s)
	log.SetOutput(os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	want(t, "mail off", runState(w), []string{"1 true not-mailed: report 2 stored; mail is off (SMTP_HOST unset), nobody was mailed"})

	r.Mailer = m
	if err := r.RunOne(context.Background(), &s); err != nil {
		t.Fatal(err)
	}
	want(t, "no PublicURL: the page is named", m.list(), []string{"admin@x.io Re::Rack report: Your daily scheduled report (schedule 1) is ready: report 3 on the Reports page"})
	// An edit made while it ran stays: only the run state is written.
	w.db.Exec("UPDATE scheduled_reports SET cadence = 'weekly' WHERE id = 1")
	if err := r.RunOne(context.Background(), &s); err != nil {
		t.Fatal(err)
	}
	if w.db.First(&s); s.Cadence != "weekly" {
		t.Errorf("the run overwrote the cadence: %q", s.Cadence)
	}
}

func TestWindow(t *testing.T) {
	created, ran := now.AddDate(0, 0, -9), now.AddDate(0, 0, -2)
	from, to := now.AddDate(0, 0, -30), now.AddDate(0, 0, -20)
	for _, tt := range []struct {
		name string
		s    models.ScheduledReport
		want Window
	}{
		{"last n", models.ScheduledReport{LastAlerts: 4, CreatedAt: created}, Window{Last: 4}},
		{"fixed range", models.ScheduledReport{AlertsFrom: &from, AlertsTo: &to, CreatedAt: created}, Window{From: from, To: to}},
		{"first run: since its creation", models.ScheduledReport{SincePrevious: true, CreatedAt: created}, Window{From: created, To: now}},
		{"since the previous run", models.ScheduledReport{SincePrevious: true, CreatedAt: created, LastRunAt: &ran}, Window{From: ran, To: now}},
	} {
		if got := window(tt.s, now); got != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestNext(t *testing.T) {
	r := Runner{Now: func() time.Time { return now.In(time.FixedZone("x", 3600)) }, Specs: Specs(func(string) string { return "" })}
	for _, tt := range []struct {
		s    models.ScheduledReport
		want string // "" none
	}{
		{models.ScheduledReport{Cadence: "daily"}, "2026-12-01T00:00:00Z"},
		{models.ScheduledReport{Cadence: "weekly"}, "2026-12-06T00:00:00Z"},
		{models.ScheduledReport{Cadence: "monthly"}, "2026-12-01T00:00:00Z"},
		{models.ScheduledReport{Cadence: "daily", Paused: true}, ""},
		{models.ScheduledReport{Cadence: "hourly"}, ""},
	} {
		got := ""
		if n := r.Next(tt.s); n != nil {
			got = n.Format(time.RFC3339)
		}
		if got != tt.want {
			t.Errorf("%s paused %v: next %q, want %q", tt.s.Cadence, tt.s.Paused, got, tt.want)
		}
	}
}

func TestStart(t *testing.T) {
	w := newWorld(t)
	w.accounts()
	w.create(&models.ScheduledReport{Cadence: "daily", LastAlerts: 1, CreatedBy: "admin@x.io"})
	m := &fakeMailer{}
	r := Runner{DB: w.db, Mailer: m, Now: func() time.Time { return now }}
	if _, err := Start(context.Background(), r, map[string]string{"daily": "not a spec"}); err == nil || !strings.Contains(err.Error(), `daily spec "not a spec"`) {
		t.Fatalf("bad spec: %v", err)
	}
	logs := &syncBuf{}
	log.SetOutput(logs)
	defer log.SetOutput(os.Stderr)
	ctx, cancel := context.WithCancel(context.Background())
	c, err := Start(ctx, r, map[string]string{"daily": "@every 1s", "weekly": "@weekly"})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(c.Entries()); n != 2 {
		t.Fatalf("%d entries", n)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(m.list()) == 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	if l := m.list(); len(l) == 0 || !strings.HasPrefix(l[0], "admin@x.io Re::Rack report: Your daily scheduled report (schedule 1)") {
		t.Fatalf("the cron did not fire the daily run: %v", l)
	}
	// Once ctx ends the cron stops: no run after it.
	time.Sleep(100 * time.Millisecond)
	n := len(m.list())
	time.Sleep(1500 * time.Millisecond)
	if len(m.list()) != n {
		t.Error("ran after ctx ended")
	}
	if l := logs.String(); l != "" {
		t.Errorf("a good run logged %q", l)
	}
	// A failing run is logged, and the cron keeps going.
	w.db.Migrator().DropTable(&models.ScheduledReport{})
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	if _, err := Start(ctx, r, map[string]string{"daily": "@every 1s"}); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for !strings.Contains(logs.String(), "report: daily: ") && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(logs.String(), "report: daily: ") {
		t.Errorf("failure not logged: %q", logs.String())
	}
}

type syncBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// TestDBErrors: a report fails, and says so, when any table it reads is gone.
func TestDBErrors(t *testing.T) {
	win := &Window{Last: 1}
	for _, table := range []any{&models.Rack{}, &models.Server{}, &models.Equipment{}, &models.NonRackEquipment{}, &models.PowerSupply{},
		&models.Tag{}, &models.PowerCable{}, &models.Project{}, &models.Building{}, &models.Floor{}, &models.Room{}, &models.RackSpace{},
		&models.Table{}, &models.StockArea{}, &models.PowerSocket{}, &models.MilestoneEvent{}, &models.FiredAlert{}} {
		w := newWorld(t)
		if err := w.db.Migrator().DropTable(table); err != nil {
			t.Fatal(err)
		}
		if _, err := Build(w.db, now, 0, win, "x"); err == nil {
			t.Errorf("no error without %T", table)
		}
	}
	for _, table := range []any{&models.ScheduledReport{}, &models.Report{}, &models.ProjectMembership{}} {
		w := newWorld(t)
		w.create(&models.ScheduledReport{Cadence: "daily", LastAlerts: 1, CreatedBy: "x"})
		if err := w.db.Migrator().DropTable(table); err != nil {
			t.Fatal(err)
		}
		r := Runner{DB: w.db, Mailer: &fakeMailer{}, Now: func() time.Time { return now }}
		if err := r.Run(context.Background(), "daily"); err == nil {
			t.Errorf("run: no error without %T", table)
		}
	}
}
