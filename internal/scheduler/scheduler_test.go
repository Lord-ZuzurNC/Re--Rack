package scheduler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// now is the fixed clock of every test: mid-morning UTC.
var now = time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

func days(n int) time.Time { return now.AddDate(0, 0, n) }

func TestReservationTrigger(t *testing.T) {
	est := time.FixedZone("EST", -5*3600)
	for _, tt := range []struct {
		name string
		to   time.Time
		want string
	}{
		{"8 days out", days(8), ""},
		{"7 days out: the lead time", days(7), NearExpiration},
		{"6 days out", days(6), NearExpiration},
		{"7 days out, late that day", day(days(7)).Add(23 * time.Hour), NearExpiration},
		{"today, earlier hour", now.Add(-9 * time.Hour), NearExpiration},
		{"today, last minute", day(now).Add(24*time.Hour - time.Minute), NearExpiration},
		{"yesterday, last minute", day(now).Add(-time.Minute), Expired},
		{"long ago", days(-40), Expired},
		// 23:30 EST on Dec 7 is Dec 8 in UTC, the app's day: 8 days out.
		{"zone: Dec 7 local, Dec 8 UTC", time.Date(2026, 12, 7, 23, 30, 0, 0, est), ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := ReservationTrigger(now, tt.to); got != tt.want {
				t.Errorf("ReservationTrigger(%v) = %q, want %q", tt.to, got, tt.want)
			}
		})
	}
}

func TestDue(t *testing.T) {
	for _, tt := range []struct {
		name     string
		from, to int // days from now
		advance  int
		want     bool
	}{
		{"4 days before, advance 3", 4, 6, 3, false},
		{"3 days before, advance 3", 3, 6, 3, true},
		{"2 days before, advance 3", 2, 6, 3, true},
		{"advance 0, the day before", 1, 2, 0, false},
		{"advance 0, from today", 0, 2, 0, true},
		{"ongoing", -2, 1, 3, true},
		{"last day", -2, 0, 3, true},
		{"over", -3, -1, 3, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ev := models.MilestoneEvent{From: days(tt.from), To: days(tt.to), AdvanceDays: tt.advance}
			if got := Due(now, ev); got != tt.want {
				t.Errorf("Due = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestInterval(t *testing.T) {
	for _, tt := range []struct {
		env  string
		want time.Duration
		err  string
	}{
		{"", DefaultInterval, ""},
		{"2s", 2 * time.Second, ""},
		{"1ns", time.Nanosecond, ""},
		{"0s", 0, `ALERT_INTERVAL "0s": must be positive`},
		{"-1m", 0, "must be positive"},
		{"soon", 0, `ALERT_INTERVAL "soon": time: invalid duration`},
	} {
		got, err := Interval(func(k string) string {
			if k != "ALERT_INTERVAL" {
				t.Errorf("read %s", k)
			}
			return tt.env
		})
		if got != tt.want || (err == nil) != (tt.err == "") || err != nil && !strings.Contains(err.Error(), tt.err) {
			t.Errorf("Interval(%q) = %v, %v; want %v, %q", tt.env, got, err, tt.want, tt.err)
		}
	}
	if DefaultInterval != 5*time.Minute {
		t.Errorf("DefaultInterval = %v", DefaultInterval)
	}
}

// TestRun ticks at once, then on every interval, logs a failed tick by its
// kind only, and stops with ctx.
func TestRun(t *testing.T) {
	buf := captureSlog(t)
	ctx, cancel := context.WithCancel(context.Background())
	n := 0
	done := make(chan struct{})
	go func() {
		Run(ctx, time.Millisecond, func(context.Context) error {
			n++
			if n == 3 {
				cancel()
			}
			if n == 1 {
				return errors.New("boom SELECT * FROM accounts WHERE email = 'admin@x.io'")
			}
			return nil
		})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
	if n != 3 {
		t.Errorf("ticks = %d, want 3", n)
	}
	if got := buf.String(); strings.Count(got, "scheduler: tick failed") != 1 || strings.Count(got, "scheduler:") != 1 ||
		!strings.Contains(got, "level=ERROR") || !strings.Contains(got, "error_kind=internal") ||
		strings.Contains(got, "boom") || strings.Contains(got, "@x.io") {
		t.Errorf("log = %q, want the one failure, by kind only", got)
	}
	// The first tick runs before any interval: a long one still ticks once.
	ctx, cancel = context.WithCancel(context.Background())
	first := make(chan struct{})
	go Run(ctx, time.Hour, func(context.Context) error { close(first); return nil })
	select {
	case <-first:
	case <-time.After(5 * time.Second):
		t.Error("no tick at start")
	}
	cancel()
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

type world struct {
	t     *testing.T
	db    *gorm.DB
	mail  *fakeMailer
	al    Alerter
	pa    uint
	stock uint
}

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
	w := &world{t: t, db: gdb, mail: &fakeMailer{}}
	w.al = Alerter{DB: gdb, Mailer: w.mail, Now: func() time.Time { return now }}
	pa := models.Project{ProjectCode: "A", ProjectName: "A", Color: "red"}
	pb := models.Project{ProjectCode: "B", ProjectName: "B", Color: "pink"}
	w.mustCreate(&pa, &pb)
	w.pa = pa.ID
	b := models.Building{Base: models.Base{Name: "b"}}
	w.mustCreate(&b)
	f := models.Floor{Base: models.Base{Name: "f"}, BuildingID: b.ID}
	w.mustCreate(&f)
	room := models.Room{Base: models.Base{Name: "r"}, FloorID: f.ID}
	w.mustCreate(&room)
	sa := models.StockArea{Base: models.Base{Name: "s"}, Parent: models.Parent{ParentType: models.KindRoom, ParentID: room.ID}}
	w.mustCreate(&sa)
	w.stock = sa.ID
	// Accounts: 1 admin, 2 engineer of A, 3 PM of B, 4 tech with no role,
	// 5 admin, 6 viewer.
	for _, a := range []models.Account{
		{Email: "admin@x.io", GlobalRole: models.RoleAdmin},
		{Email: "eng-a@x.io", GlobalRole: models.RoleTech},
		{Email: "pm-b@x.io", GlobalRole: models.RoleTech},
		{Email: "tech@x.io", GlobalRole: models.RoleTech},
		{Email: "admin2@x.io", GlobalRole: models.RoleAdmin},
		{Email: "viewer@x.io", GlobalRole: models.RoleViewer},
	} {
		w.mustCreate(&a)
	}
	w.mustCreate(&models.ProjectMembership{AccountID: 2, ProjectID: pa.ID, Role: models.RoleEngineer},
		&models.ProjectMembership{AccountID: 3, ProjectID: pb.ID, Role: models.RoleProjectManager})
	// A viewer cannot hold a project role (the API refuses it); a row slipped in is
	// still no recipient.
	w.mustCreate(&models.ProjectMembership{AccountID: 6, ProjectID: pa.ID, Role: models.RoleEngineer})
	return w
}

func (w *world) mustCreate(vs ...any) {
	w.t.Helper()
	for _, v := range vs {
		if err := w.db.Create(v).Error; err != nil {
			w.t.Fatal(err)
		}
	}
}

func (w *world) tick() error {
	w.t.Helper()
	return w.al.Tick(context.Background())
}

func (w *world) mustTick() {
	w.t.Helper()
	if err := w.tick(); err != nil {
		w.t.Fatal(err)
	}
}

func pid(id uint) *uint { return &id }

// server creates a server of project (nil: internal) in the stock-area.
func (w *world) server(name string, project *uint, to *time.Time, usage *models.Power) *models.Server {
	s := &models.Server{Base: models.Base{Name: name}, Owned: models.Owned{ProjectID: project},
		Parent: models.Parent{ParentType: models.KindStockArea, ParentID: w.stock}, Size: 1, Depth: "half",
		Reservation: models.Reservation{ReservationTo: to}, PowerUsage: usage}
	w.mustCreate(s)
	return s
}

// inbox is what each account got in-app, as "trigger kind:id" sorted.
func (w *world) inbox() map[uint][]string {
	var ns []models.Notification
	w.db.Order("id").Find(&ns)
	out := map[uint][]string{}
	for _, n := range ns {
		out[n.AccountID] = append(out[n.AccountID], n.Trigger+" "+string(n.ObjectKind)+":"+fmt.Sprint(n.ObjectID))
	}
	for _, l := range out {
		slices.Sort(l)
	}
	return out
}

func same(a, b map[uint][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !slices.Equal(v, b[k]) {
			return false
		}
	}
	return true
}

func ptime(t time.Time) *time.Time { return &t }

// TestTick is the whole SPEC §11 loop on reservations: who gets what, by
// which channel, once, and again after the condition clears and comes back.
func TestTick(t *testing.T) {
	w := newWorld(t)
	w.server("far", pid(w.pa), ptime(days(8)), nil)                                            // 1: nothing yet
	w.server("near", pid(w.pa), ptime(days(7)), nil)                                           // 2: near-expiration
	w.server("gone", pid(w.pa), ptime(days(-1)), nil)                                          // 3: expired
	w.server("shared", nil, ptime(days(-2)), nil)                                              // 4: internal, expired: admins only
	w.server("unreserved", pid(w.pa), nil, nil)                                                // 5: no window
	rack := &models.Rack{Base: models.Base{Name: "r"}, Owned: models.Owned{ProjectID: pid(2)}, // project B
		Parent: models.Parent{ParentType: models.KindStockArea, ParentID: w.stock}, Height: 42, Shape: "4-posts",
		Reservation: models.Reservation{ReservationTo: ptime(days(3))}}
	w.mustCreate(rack)
	w.mustTick()

	adminGets := []string{"reservation-expired server:3", "reservation-expired server:4", "reservation-near-expiration rack:1", "reservation-near-expiration server:2"}
	want := map[uint][]string{
		1: adminGets,
		2: {"reservation-expired server:3", "reservation-near-expiration server:2"},
		3: {"reservation-near-expiration rack:1"},
		5: adminGets,
	}
	if got := w.inbox(); !same(got, want) {
		t.Errorf("in-app after tick 1 = %v, want %v", got, want)
	}
	var mailed []string
	for _, m := range w.mail.sent {
		mailed = append(mailed, m.to+" "+m.subject)
	}
	slices.Sort(mailed)
	wantMail := []string{
		"admin2@x.io Re::Rack alert: reservation-expired", "admin2@x.io Re::Rack alert: reservation-expired",
		"admin2@x.io Re::Rack alert: reservation-near-expiration", "admin2@x.io Re::Rack alert: reservation-near-expiration",
		"admin@x.io Re::Rack alert: reservation-expired", "admin@x.io Re::Rack alert: reservation-expired",
		"admin@x.io Re::Rack alert: reservation-near-expiration", "admin@x.io Re::Rack alert: reservation-near-expiration",
		"eng-a@x.io Re::Rack alert: reservation-expired", "eng-a@x.io Re::Rack alert: reservation-near-expiration",
		"pm-b@x.io Re::Rack alert: reservation-near-expiration",
	}
	if !slices.Equal(mailed, wantMail) {
		t.Errorf("mail = %q, want %q", mailed, wantMail)
	}
	var n models.Notification
	w.db.Where("account_id = 2 AND object_id = 3").First(&n)
	if n.Message != `server "gone": reservation expired on 29 Nov 2026` || n.Read {
		t.Errorf("notification = %+v", n)
	}
	if !slices.ContainsFunc(w.mail.sent, func(s sent) bool { return s.body == `rack "r": reservation ends 3 Dec 2026, in 3 days` }) {
		t.Errorf("no mail body for the rack: %+v", w.mail.sent)
	}

	// Tick again at once: nothing new on any channel.
	before := w.inbox()
	mails := len(w.mail.sent)
	w.mustTick()
	if !same(w.inbox(), before) || len(w.mail.sent) != mails {
		t.Errorf("second tick re-sent: in-app %v, mail %d->%d", w.inbox(), mails, len(w.mail.sent))
	}

	// "gone" is extended past expiry (the trigger stops), then expires again: it alerts again.
	w.db.Model(&models.Server{}).Where("id = 3").Update("reservation_to", days(30))
	w.mustTick()
	var logs int64
	w.db.Model(&models.AlertLog{}).Where("object_kind = ? AND object_id = 3", models.KindServer).Count(&logs)
	if logs != 0 {
		t.Errorf("log rows of the cleared trigger = %d, want 0", logs)
	}
	if !same(w.inbox(), before) {
		t.Errorf("extension alerted: %v", w.inbox())
	}
	w.db.Model(&models.Server{}).Where("id = 3").Update("reservation_to", days(-1))
	w.mustTick()
	count := func(acc uint, what string) int {
		return len(slices.DeleteFunc(slices.Clone(w.inbox()[acc]), func(s string) bool { return s != what }))
	}
	if count(2, "reservation-expired server:3") != 2 || count(1, "reservation-expired server:3") != 2 || count(3, "reservation-expired server:3") != 0 {
		t.Errorf("re-trigger: %v", w.inbox())
	}
	// Other alerts still on kept their log: no repeat of server 2's.
	if count(2, "reservation-near-expiration server:2") != 1 {
		t.Errorf("server 2 repeated: %v", w.inbox())
	}

	// Near-expiration turning into expired is a new trigger: one more alert, the old log row goes.
	w.db.Model(&models.Server{}).Where("id = 2").Update("reservation_to", days(-1))
	w.mustTick()
	if count(2, "reservation-expired server:2") != 1 || count(2, "reservation-near-expiration server:2") != 1 {
		t.Errorf("near -> expired: %v", w.inbox())
	}
	w.db.Model(&models.AlertLog{}).Where("trigger = ? AND object_id = 2", NearExpiration).Count(&logs)
	if logs != 0 {
		t.Errorf("stale near-expiration log rows = %d", logs)
	}
	// A new member of A, while the conditions hold, is alerted once on the next tick.
	w.mustCreate(&models.ProjectMembership{AccountID: 4, ProjectID: w.pa, Role: models.RoleSystemEngineer})
	w.mustTick()
	w.mustTick()
	if got := w.inbox()[4]; !slices.Equal(got, []string{"reservation-expired server:2", "reservation-expired server:3"}) {
		t.Errorf("new member got %v", got)
	}

	// The history has one row per time a trigger became true: 4 on the first
	// tick, server 3 expiring again, server 2 turning expired; a new recipient
	// of a still-true alert is no new firing.
	var fired []models.FiredAlert
	w.db.Order("id").Find(&fired)
	var got []string
	for _, f := range fired {
		got = append(got, fmt.Sprintf("%s %s:%d p%d", f.Trigger, f.ObjectKind, f.ObjectID, f.ProjectID))
	}
	wantFired := []string{"reservation-near-expiration rack:1 p2", "reservation-near-expiration server:2 p1", "reservation-expired server:3 p1",
		"reservation-expired server:4 p0", "reservation-expired server:3 p1", "reservation-expired server:2 p1"}
	if !slices.Equal(got, wantFired) {
		t.Errorf("history = %q, want %q", got, wantFired)
	}
	if f := fired[2]; f.Message != `server "gone": reservation expired on 29 Nov 2026` || !f.FiredAt.Equal(now) {
		t.Errorf("fired = %+v", f)
	}
}

// TestPowerAndMilestone: power-alert fires when a power-supply's load newly
// goes over its maximum (M7's computation as is), once; a milestone's advance
// alert fires advance_days before from, not before, once.
func TestPowerAndMilestone(t *testing.T) {
	w := newWorld(t)
	psu := &models.PowerSupply{Base: models.Base{Name: "pdu"}, Owned: models.Owned{ProjectID: pid(w.pa)},
		Parent: models.Parent{ParentType: models.KindStockArea, ParentID: w.stock}, OutletCount: 4, SocketType: models.SocketTypes[0], SizeU: 1,
		MaximumDraw: &models.Power{Value: 1000, Unit: "W"}}
	w.mustCreate(psu)
	plug := func(s *models.Server) {
		w.mustCreate(&models.PowerCable{ConsumerKind: models.KindServer, ConsumerID: s.ID, ProviderKind: models.KindPowerSupply, ProviderID: psu.ID})
	}
	plug(w.server("s1", pid(w.pa), nil, &models.Power{Value: 600, Unit: "W"}))
	ev := &models.MilestoneEvent{ProjectID: w.pa, Name: "go-live", From: days(4), To: days(5), AdvanceDays: 3}
	w.mustCreate(ev)
	w.mustTick()
	if got := w.inbox(); len(got) != 0 {
		t.Errorf("600 of 1000 W, milestone 4 days out = %v, want nothing", got)
	}
	s2 := w.server("s2", pid(w.pa), nil, &models.Power{Value: 400, Unit: "W"})
	plug(s2)
	w.mustTick()
	if got := w.inbox(); len(got) != 0 {
		t.Errorf("exactly 1000 of 1000 W = %v, want nothing", got)
	}
	s2.PowerUsage = &models.Power{Value: 401, Unit: "W"}
	w.db.Save(s2)
	w.al.Now = func() time.Time { return days(1) } // the milestone is now 3 days out
	w.mustTick()
	w.mustTick()
	want := []string{"milestone-advance milestone-event:1", "power-alert power-supply:1"}
	if got := w.inbox(); !slices.Equal(got[1], want) || !slices.Equal(got[2], want) || len(got[3]) != 0 || len(got[4]) != 0 || len(got[6]) != 0 {
		t.Errorf("in-app = %v, want %v for accounts 1, 2, 5 only", got, want)
	}
	var n models.Notification
	w.db.Where("trigger = ?", PowerAlert).First(&n)
	if n.Message != `power-supply "pdu": load 1001 W over its maximum 1000 W` {
		t.Errorf("power message = %q", n.Message)
	}
	n = models.Notification{}
	w.db.Where("trigger = ?", MilestoneDue).First(&n)
	if n.Message != `milestone "go-live": 4 Dec 2026 to 5 Dec 2026, starts in 3 days` {
		t.Errorf("milestone message = %q", n.Message)
	}
	// Back under the maximum, then over again: alerts again. The milestone, still due, does not.
	s2.PowerUsage = &models.Power{Value: 100, Unit: "W"}
	w.db.Save(s2)
	w.mustTick()
	s2.PowerUsage = &models.Power{Value: 900, Unit: "W"}
	w.db.Save(s2)
	w.mustTick()
	if got := w.inbox()[2]; !slices.Equal(got, []string{"milestone-advance milestone-event:1", "power-alert power-supply:1", "power-alert power-supply:1"}) {
		t.Errorf("power re-trigger: %v", got)
	}
	// Once the milestone has started the message says so with 0 days, never negative.
	w.al.Now = func() time.Time { return days(4) } // first day: under way, not "starts today"
	if a, _ := Current(w.al.DB, w.al.Now()); !slices.ContainsFunc(a, func(a Alert) bool { return strings.HasSuffix(a.Message, ", under way") }) {
		t.Errorf("alerts on the first day = %+v", a)
	}
	w.al.Now = func() time.Time { return days(5) }
	if a, _ := Current(w.al.DB, w.al.Now()); !slices.ContainsFunc(a, func(a Alert) bool { return strings.HasSuffix(a.Message, "under way") }) {
		t.Errorf("alerts on the last day = %+v", a)
	}
}

// TestVMReservation: an approved vm request's window alerts like an item's
// reservation, on the request (it has no item), to the project's role holders
// and the admins; a pending one never does. Overriding the approval or
// deleting the request drops its alerts, as deleting an item drops its own.
func TestVMReservation(t *testing.T) {
	w := newWorld(t)
	host := w.server("host", nil, nil, nil)
	if err := models.AddRelation(w.db, models.KindServer, host.ID, "a::vm"); err != nil {
		t.Fatal(err)
	}
	if err := models.AddRelation(w.db, models.KindServer, host.ID, "b::vm"); err != nil {
		t.Fatal(err)
	}
	vm := func(status string, to time.Time) *models.Request {
		r := &models.Request{AccountID: 2, ProjectID: w.pa, Type: models.RequestVM, Status: status, ServerID: &host.ID,
			Reservation: models.Reservation{ReservationTo: &to}}
		w.mustCreate(r)
		return r
	}
	approved := vm(models.StatusApproved, days(3))
	vm(models.StatusPending, days(3))
	vm(models.StatusApproved, days(30))
	w.mustTick()
	want := []string{fmt.Sprintf("reservation-near-expiration request:%d", approved.ID)}
	if got := w.inbox(); !slices.Equal(got[1], want) || !slices.Equal(got[2], want) || len(got[3]) != 0 || len(got[4]) != 0 {
		t.Errorf("in-app = %v, want %v for accounts 1, 2 and 5 only", got, want)
	}
	var n models.Notification
	w.db.First(&n)
	if want := fmt.Sprintf("request %d (vm hosting on server %d): reservation ends 3 Dec 2026, in 3 days", approved.ID, host.ID); n.Message != want {
		t.Errorf("message = %q, want %q", n.Message, want)
	}
	w.al.Now = func() time.Time { return days(4) }
	w.mustTick()
	if got := w.inbox()[2]; !slices.Contains(got, fmt.Sprintf("reservation-expired request:%d", approved.ID)) {
		t.Errorf("after its end = %v, want it expired", got)
	}
	if err := models.DropRelation(w.db, models.KindServer, host.ID, "a::vm"); err != nil {
		t.Fatal(err)
	}
	if got, err := Current(w.db, days(4)); err != nil || len(got) != 0 {
		t.Errorf("after stopping A's hosting: alerts = %v, error = %v", got, err)
	}
	if err := models.AddRelation(w.db, models.KindServer, host.ID, "a::vm"); err != nil {
		t.Fatal(err)
	}
	if err := w.db.Delete(approved).Error; err != nil {
		t.Fatal(err)
	}
	if got := w.inbox(); len(got) != 0 {
		t.Errorf("after deleting the request = %v, want its alerts gone", got)
	}
	// Deleting the server deletes its vm requests, their alerts with them.
	vm(models.StatusApproved, days(6))
	w.mustTick()
	if got := w.inbox(); len(got[1]) != 1 {
		t.Errorf("before deleting the server = %v, want one alert", got)
	}
	if err := models.Delete(w.db, host); err != nil {
		t.Fatal(err)
	}
	var left int64
	w.db.Model(&models.Request{}).Count(&left)
	if got := w.inbox(); len(got) != 0 || left != 0 {
		t.Errorf("after deleting the server = %v, %d request(s), want nothing left", got, left)
	}
}

// captureSlog sends slog to a buffer for the test.
func captureSlog(t *testing.T) *bytes.Buffer {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func (w *world) outbox() int64 {
	w.t.Helper()
	var n int64
	if err := w.db.Model(&models.AlertMail{}).Count(&n).Error; err != nil {
		w.t.Fatal(err)
	}
	return n
}

func mailedTo(f *fakeMailer) []string {
	var to []string
	for _, s := range f.sent {
		to = append(to, s.to)
	}
	slices.Sort(to)
	return to
}

func TestRetryDelay(t *testing.T) {
	for n, want := range map[int]time.Duration{1: 5 * time.Minute, 2: 10 * time.Minute, 3: 20 * time.Minute, 7: 320 * time.Minute, 8: 6 * time.Hour, 30: 6 * time.Hour} {
		if got := retryDelay(n); got != want {
			t.Errorf("retryDelay(%d) = %v, want %v", n, got, want)
		}
	}
}

// TestChannelFailures: a failed mail stays in the outbox and is retried once
// due, by a fresh Alerter as after a restart, without a second notification;
// the log names ids, never the address or the raw error.
func TestChannelFailures(t *testing.T) {
	logs := captureSlog(t)
	w := newWorld(t)
	w.server("gone", pid(w.pa), ptime(days(-1)), nil)
	w.mail.err = errors.New("smtp down to admin@x.io")
	w.mustCreate(&models.ProjectMembership{AccountID: 3, ProjectID: w.pa, Role: models.RoleEngineer})
	w.mustTick()
	if got := w.inbox(); len(got[1]) != 1 || len(got[2]) != 1 || len(got[3]) != 1 || len(got[5]) != 1 {
		t.Errorf("in-app = %v, want one each", got)
	}
	// The first failure ends the tick's delivery: one try, four queued.
	if len(w.mail.sent) != 1 || w.outbox() != 4 {
		t.Errorf("tries %d, outbox %d, want 1 and 4", len(w.mail.sent), w.outbox())
	}
	var first models.AlertMail
	w.db.Order("id").First(&first)
	if first.Attempts != 1 || !first.NextAttemptAt.Equal(now.Add(5*time.Minute)) {
		t.Errorf("first row = %d attempts, next %v", first.Attempts, first.NextAttemptAt)
	}
	got := logs.String()
	if !strings.Contains(got, "will retry") || !strings.Contains(got, fmt.Sprint("outbox_id=", first.ID)) || strings.Contains(got, "@x.io") || strings.Contains(got, "smtp down") {
		t.Errorf("log = %q", got)
	}
	// Restart once the relay is back: everything due goes, once.
	w.mail = &fakeMailer{}
	w.al = Alerter{DB: w.db, Mailer: w.mail, Now: func() time.Time { return now.Add(5 * time.Minute) }}
	w.mustTick()
	if got := mailedTo(w.mail); !slices.Equal(got, []string{"admin2@x.io", "admin@x.io", "eng-a@x.io", "pm-b@x.io"}) || w.outbox() != 0 {
		t.Errorf("after restart mailed %v, outbox %d", got, w.outbox())
	}
	if m := w.mail.sent[0]; m.subject != "Re::Rack alert: reservation-expired" || !strings.Contains(m.body, `"gone"`) {
		t.Errorf("mail = %+v", m)
	}
	w.mustTick()
	var fired int64
	w.db.Model(&models.FiredAlert{}).Count(&fired)
	if got := w.inbox(); len(w.mail.sent) != 4 || len(got[1]) != 1 || fired != 1 {
		t.Errorf("replayed: %d mails, in-app %v, %d fired", len(w.mail.sent), got, fired)
	}
	// A database that is gone fails the tick.
	sqlDB, _ := w.db.DB()
	sqlDB.Close()
	if err := w.tick(); err == nil {
		t.Error("closed db: no error")
	}
}

// TestMailAbandoned: a mail failing MaxMailAttempts times, at growing
// intervals, is dropped and reported once.
func TestMailAbandoned(t *testing.T) {
	logs := captureSlog(t)
	w := newWorld(t)
	clock := now
	w.al.Now = func() time.Time { return clock }
	w.server("internal", nil, ptime(days(-1)), nil) // admins 1 and 5
	w.mail.err = errors.New("smtp down")
	for range 60 {
		w.mustTick()
		clock = clock.Add(30 * time.Minute)
	}
	if len(w.mail.sent) != 2*MaxMailAttempts || w.outbox() != 0 {
		t.Errorf("tries %d, outbox %d, want %d and 0", len(w.mail.sent), w.outbox(), 2*MaxMailAttempts)
	}
	if got := strings.Count(logs.String(), "alert mail abandoned"); got != 2 {
		t.Errorf("abandoned logged %d times, want 2", got)
	}
	// Abandoned stays sent: no replay while the alert lasts.
	w.mail.err = nil
	w.mustTick()
	if len(w.mail.sent) != 2*MaxMailAttempts {
		t.Errorf("abandoned mail replayed")
	}
}

// queue puts one due mail to admin 1 on a live internal alert, at attempts.
func (w *world) queue(attempts int) models.AlertMail {
	w.t.Helper()
	l := models.AlertLog{Trigger: Expired, ObjectKind: models.KindServer, ObjectID: 1, AccountID: 1}
	if err := w.db.Where(&l).FirstOrCreate(&l).Error; err != nil {
		w.t.Fatal(err)
	}
	m := models.AlertMail{Trigger: Expired, ObjectKind: models.KindServer, ObjectID: 1, AccountID: 1,
		Subject: "s", Body: "b", Attempts: attempts, NextAttemptAt: now}
	w.mustCreate(&m)
	return m
}

// TestDeliverLeaseFreshClock: the next attempt is counted from the claim's own
// clock, not the tick's start, so a claim late in a long queue still holds its
// full lease against a second instance.
func TestDeliverLeaseFreshClock(t *testing.T) {
	captureSlog(t)
	w := newWorld(t)
	claimed := now.Add(time.Hour) // the tick started an hour ago
	w.al.Now = func() time.Time { return claimed }
	w.mail.err = errors.New("smtp down")
	w.queue(0)
	if err := w.al.deliver(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	var m models.AlertMail
	w.db.First(&m)
	if want := claimed.Add(retryDelay(1)); m.Attempts != 1 || !m.NextAttemptAt.Equal(want) {
		t.Errorf("row = %d attempts, next %v; want 1, %v", m.Attempts, m.NextAttemptAt, want)
	}
}

// TestDeliverExhaustedClaim: a row whose last attempt was claimed but never
// settled (crash or DB error after the claim) is dropped and reported, never
// sent again; one attempt short it still goes.
func TestDeliverExhaustedClaim(t *testing.T) {
	logs := captureSlog(t)
	w := newWorld(t)
	w.queue(MaxMailAttempts)
	if err := w.al.deliver(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if len(w.mail.sent) != 0 || w.outbox() != 0 || strings.Count(logs.String(), "alert mail abandoned") != 1 {
		t.Errorf("exhausted: %d sent, outbox %d, log %q", len(w.mail.sent), w.outbox(), logs.String())
	}
	w.queue(MaxMailAttempts - 1)
	if err := w.al.deliver(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if len(w.mail.sent) != 1 || w.outbox() != 0 {
		t.Errorf("last attempt: %d sent, outbox %d", len(w.mail.sent), w.outbox())
	}
}

// TestDeliverLastFailureAbandons: the final allowed send failing drops the row
// at once, in the same delivery, without waiting for a later claim.
func TestDeliverLastFailureAbandons(t *testing.T) {
	logs := captureSlog(t)
	w := newWorld(t)
	w.mail.err = errors.New("smtp down")
	w.queue(MaxMailAttempts - 1)
	if err := w.al.deliver(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	got := logs.String()
	if len(w.mail.sent) != 1 || w.outbox() != 0 || strings.Count(got, "alert mail abandoned") != 1 || strings.Contains(got, "will retry") {
		t.Errorf("last failure: %d sent, outbox %d, log %q", len(w.mail.sent), w.outbox(), got)
	}
}

// TestQueuedMailDropped: a queued mail is dropped unsent when its account is
// muted, deactivated or loses its role, and with its alert when it ends.
func TestQueuedMailDropped(t *testing.T) {
	w := newWorld(t)
	clock := now
	w.al.Now = func() time.Time { return clock }
	w.server("gone", pid(w.pa), ptime(days(-1)), nil)
	w.mustCreate(&models.ProjectMembership{AccountID: 3, ProjectID: w.pa, Role: models.RoleEngineer})
	w.mail.err = errors.New("smtp down")
	w.mustTick() // queues 1, 2, 3, 5; tries 1
	w.db.Model(&models.Account{}).Where("id = 2").Update("mute_mail", true)
	w.db.Model(&models.Account{}).Where("id = 5").Update("deactivated", true)
	w.db.Where("account_id = 3").Delete(&models.ProjectMembership{})
	w.mail = &fakeMailer{}
	w.al.Mailer = w.mail
	clock = clock.Add(time.Hour)
	w.mustTick()
	if got := mailedTo(w.mail); !slices.Equal(got, []string{"admin@x.io"}) || w.outbox() != 0 {
		t.Errorf("mailed %v, outbox %d", got, w.outbox())
	}

	// The alert ends while its mails wait: they go with it.
	w.server("gone2", nil, ptime(days(-1)), nil) // admins: 1 only, 5 is deactivated
	w.mail.err = errors.New("smtp down")
	w.mustTick()
	if w.outbox() != 1 {
		t.Fatalf("outbox %d, want 1", w.outbox())
	}
	w.db.Model(&models.Server{}).Where("name = ?", "gone2").Update("reservation_to", nil)
	w.mail.err = nil
	clock = clock.Add(time.Hour)
	before := len(w.mail.sent)
	w.mustTick()
	if w.outbox() != 0 || len(w.mail.sent) != before {
		t.Errorf("ended alert: outbox %d, %d new mails", w.outbox(), len(w.mail.sent)-before)
	}
}

// TestMutedChannels: an account that muted a channel gets nothing on it, the
// others as usual, and the alert still counts as sent: unmuting replays
// nothing, a new alert comes through.
func TestMutedChannels(t *testing.T) {
	w := newWorld(t)
	// 1: admin, mutes in-app and mail.
	w.db.Model(&models.Account{}).Where("id = 1").Updates(map[string]any{"mute_in_app": true, "mute_mail": true})
	w.server("gone", pid(w.pa), ptime(days(-1)), nil)
	w.mustTick()
	mailed := func() []string {
		var to []string
		for _, s := range w.mail.sent {
			to = append(to, s.to)
		}
		slices.Sort(to)
		return to
	}
	if got := w.inbox(); len(got[1]) != 0 || len(got[2]) != 1 || len(got[5]) != 1 {
		t.Errorf("in-app = %v, want none for 1, one for 2 and 5", got)
	}
	if got := mailed(); !slices.Equal(got, []string{"admin2@x.io", "eng-a@x.io"}) {
		t.Errorf("mailed = %v", got)
	}
	var logged int64
	w.db.Model(&models.AlertLog{}).Where("account_id = 1").Count(&logged)
	if logged != 1 {
		t.Errorf("account 1's alert log = %d row(s), want 1 though muted", logged)
	}

	w.db.Model(&models.Account{}).Where("id = 1").Updates(map[string]any{"mute_in_app": false, "mute_mail": false})
	w.mustTick()
	if got := w.inbox(); len(got[1]) != 0 || len(w.mail.sent) != 2 {
		t.Errorf("unmuting replayed: in-app %v, %d mails", got, len(w.mail.sent))
	}
	w.server("gone2", pid(w.pa), ptime(days(-1)), nil)
	w.mustTick()
	if got := w.inbox(); len(got[1]) != 1 || len(w.mail.sent) != 5 {
		t.Errorf("after unmuting, a new alert: in-app %v, %d mails", got, len(w.mail.sent))
	}
}

func TestTickSkipsDeactivatedRecipients(t *testing.T) {
	w := newWorld(t)
	if err := w.db.Model(&models.Account{}).Where("id IN (2, 5)").Update("deactivated", true).Error; err != nil {
		t.Fatal(err)
	}
	w.server("expired", pid(w.pa), ptime(days(-1)), nil)
	w.mustTick()
	expected := map[uint][]string{1: {"reservation-expired server:1"}}
	if got := w.inbox(); !same(got, expected) {
		t.Errorf("notifications = %v, want %v", got, expected)
	}
	if m := w.mail.sent; len(m) != 1 || m[0].to != "admin@x.io" || m[0].subject != "Re::Rack alert: reservation-expired" {
		t.Errorf("mail = %+v", m)
	}
}

func TestTickBatchesAndAlertsNewRecipients(t *testing.T) {
	w := newWorld(t)
	const events = 510
	servers := make([]models.Server, events)
	for i := range servers {
		servers[i] = models.Server{Base: models.Base{Name: fmt.Sprint(i)}, Owned: models.Owned{ProjectID: &w.pa},
			Parent: models.Parent{ParentType: models.KindStockArea, ParentID: w.stock}, Size: 1, Depth: "half",
			Reservation: models.Reservation{ReservationTo: ptime(days(-1))}}
	}
	if err := w.db.CreateInBatches(&servers, 500).Error; err != nil {
		t.Fatal(err)
	}
	assertCounts := func(recipients int) {
		t.Helper()
		for _, model := range []any{&models.AlertLog{}, &models.Notification{}, &models.FiredAlert{}} {
			want := int64(events * recipients)
			if _, history := model.(*models.FiredAlert); history {
				want = events
			}
			var got int64
			if err := w.db.Model(model).Count(&got).Error; err != nil || got != want {
				t.Fatalf("%T count = %d, %v, want %d", model, got, err, want)
			}
		}
		if got := len(w.mail.sent); got != events*recipients {
			t.Fatalf("sent %d individual mails, want %d", got, events*recipients)
		}
	}
	w.mustTick()
	assertCounts(3)
	w.mustTick()
	assertCounts(3)
	w.mustCreate(&models.ProjectMembership{AccountID: 4, ProjectID: w.pa, Role: models.RoleEngineer})
	w.mustTick()
	assertCounts(4)
	if err := w.db.Model(&models.Server{}).Where("project_id = ?", w.pa).Update("reservation_to", nil).Error; err != nil {
		t.Fatal(err)
	}
	w.mustTick()
	var left int64
	if err := w.db.Model(&models.AlertLog{}).Count(&left).Error; err != nil || left != 0 {
		t.Fatalf("stale logs = %d, %v", left, err)
	}
}

// TestTickPurgesExpiredAuth: a tick deletes the sessions and login tokens
// expired at now (expiry included) and keeps live ones, invitations, accounts,
// reports and assets.
func TestTickPurgesExpiredAuth(t *testing.T) {
	w := newWorld(t)
	for i, at := range []time.Time{now.Add(-time.Hour), now, now.Add(time.Second)} {
		w.mustCreate(&models.Session{TokenHash: fmt.Sprint("s", i), AccountID: 1, ExpiresAt: at},
			&models.LoginToken{TokenHash: fmt.Sprint("l", i), AccountID: 2, ExpiresAt: at})
	}
	w.mustCreate(&models.PendingAccount{Email: "old@x.io", GlobalRole: models.RoleTech, CodeHash: "c", ExpiresAt: now.Add(-time.Hour)},
		&models.Report{Type: "full", CreatedBy: "admin@x.io", PDF: []byte("%PDF")})
	w.server("kept", pid(w.pa), nil, nil)
	w.mustTick()
	for _, c := range []struct {
		m    any
		want int64
	}{{&models.Session{}, 1}, {&models.LoginToken{}, 1}, {&models.PendingAccount{}, 1},
		{&models.Account{}, 6}, {&models.Report{}, 1}, {&models.Server{}, 1}} {
		var n int64
		if err := w.db.Model(c.m).Count(&n).Error; err != nil || n != c.want {
			t.Errorf("%T: %d rows (%v), want %d", c.m, n, err, c.want)
		}
	}
	var s models.Session
	if w.db.First(&s); s.TokenHash != "s2" {
		t.Errorf("kept session %q, want the live s2", s.TokenHash)
	}
	var l models.LoginToken
	if w.db.First(&l); l.TokenHash != "l2" {
		t.Errorf("kept login token %q, want the live l2", l.TokenHash)
	}
}

// TestPurgeExpiredAuthErrors: a failed purge is reported, even when the alerts pass.
func TestPurgeExpiredAuthErrors(t *testing.T) {
	w := newWorld(t)
	if err := w.db.Migrator().DropTable(&models.LoginToken{}); err != nil {
		t.Fatal(err)
	}
	if err := w.tick(); err == nil || !strings.Contains(err.Error(), "login_tokens") {
		t.Errorf("Tick error = %v, want the login_tokens failure", err)
	}
	if err := w.db.Migrator().DropTable(&models.Session{}); err != nil {
		t.Fatal(err)
	}
	if err := PurgeExpiredAuth(w.db, now); err == nil || !strings.Contains(err.Error(), "sessions") {
		t.Errorf("purge error = %v, want the sessions failure", err)
	}
}
