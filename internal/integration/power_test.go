package integration

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

var powerNow = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

// fixPowerClock pins the measured_at bound to powerNow for the test.
func fixPowerClock(t *testing.T) {
	prev := now
	now = func() time.Time { return powerNow }
	t.Cleanup(func() { now = prev })
}

// newPowerFixture adds racks 1 and 4 of project 1, 2 of project 2 and 3
// internal (no project) to newFixture.
func newPowerFixture(t *testing.T) *fixture {
	t.Helper()
	fixPowerClock(t)
	f := newFixture(t)
	if err := f.db.AutoMigrate(&models.Rack{}, &models.RackPower{}); err != nil {
		t.Fatal(err)
	}
	one, two := uint(1), uint(2)
	raw := f.db.Session(&gorm.Session{SkipHooks: true})
	for id, p := range map[uint]*uint{1: &one, 2: &two, 3: nil, 4: &one} {
		r := models.Rack{Base: models.Base{ID: id, Name: "r"}, Owned: models.Owned{ProjectID: p},
			Parent: models.Parent{ParentType: models.KindRackSpace, ParentID: 1}, Height: 42, Shape: "4-posts"}
		if err := raw.Omit("Project").Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func powerBody(watts, source, at string) string {
	return `{"watts":` + watts + `,"source":"` + source + `","measured_at":"` + at + `"}`
}

// stored is rack's measurement row, if any.
func (f *fixture) stored(rack uint) (models.RackPower, bool) {
	f.t.Helper()
	var p models.RackPower
	err := f.db.Where("rack_id = ?", rack).Limit(1).Find(&p).Error
	if err != nil {
		f.t.Fatal(err)
	}
	return p, p.RackID == rack
}

func (f *fixture) powerRows() int64 {
	f.t.Helper()
	var n int64
	if err := f.db.Model(&models.RackPower{}).Count(&n).Error; err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestPutPower(t *testing.T) {
	f := newPowerFixture(t)
	const path = "/integrations/v1/racks/1/power"
	first := powerBody("1234.5", "pdu-a", "2026-12-27T22:30:00.1234567+11:00")
	const want = `{"watts":1234.5,"source":"pdu-a","measured_at":"2026-12-27T11:30:00.123456Z"}` + "\n"
	if code, _, raw := f.do("PUT", path, tokA, first); code != http.StatusOK || raw != want {
		t.Fatalf("first: %d %s, want 200 %s", code, raw, want)
	}
	at := time.Date(2026, 12, 27, 11, 30, 0, 123456000, time.UTC)
	if p, ok := f.stored(1); !ok || p.ProjectID != 1 || p.Watts != 1234.5 || p.Source != "pdu-a" || !p.MeasuredAt.Equal(at) {
		t.Fatalf("stored = %+v, %v", p, ok)
	}
	// The same instant, however written, with the same watts and source replays.
	for _, b := range []string{first, powerBody("1234.5", "pdu-a", "2026-12-27T11:30:00.123456Z"), powerBody("1234.50", "pdu-a", "2026-12-27T11:30:00.123456999Z")} {
		if code, _, raw := f.do("PUT", path, tokA, b); code != http.StatusOK || raw != want {
			t.Errorf("replay %s: %d %s", b, code, raw)
		}
	}
	for _, tc := range []struct{ body, msg string }{
		{powerBody("1", "pdu-a", "2026-12-27T11:30:00.123456Z"), "a different measurement is already stored for this measured_at"},
		{powerBody("1234.5", "pdu-b", "2026-12-27T11:30:00.123456Z"), "a different measurement is already stored for this measured_at"},
		{powerBody("1234.5", "pdu-a", "2026-12-27T11:30:00.123455Z"), "a newer measurement is already stored"},
		{powerBody("9", "pdu-z", "2026-12-26T11:30:00Z"), "a newer measurement is already stored"},
	} {
		if code, out, _ := f.do("PUT", path, tokA, tc.body); code != http.StatusConflict || out["error"] != tc.msg {
			t.Errorf("%s: %d %v, want 409 %q", tc.body, code, out, tc.msg)
		}
	}
	if p, _ := f.stored(1); p.Watts != 1234.5 || p.Source != "pdu-a" || !p.MeasuredAt.Equal(at) {
		t.Errorf("a refused write changed the row: %+v", p)
	}
	// One microsecond later replaces it.
	newer := powerBody("0", "pdu-b", "2026-12-27T11:30:00.123457Z")
	if code, _, raw := f.do("PUT", path, tokA, newer); code != http.StatusOK || raw != `{"watts":0,"source":"pdu-b","measured_at":"2026-12-27T11:30:00.123457Z"}`+"\n" {
		t.Fatalf("newer: %d %s", code, raw)
	}
	if p, _ := f.stored(1); p.Watts != 0 || p.Source != "pdu-b" || !p.MeasuredAt.Equal(at.Add(time.Microsecond)) {
		t.Errorf("newer not stored: %+v", p)
	}
	// Another rack keeps its own row.
	if code, _, raw := f.do("PUT", "/integrations/v1/racks/4/power", tokA, first); code != http.StatusOK {
		t.Fatalf("rack 4: %d %s", code, raw)
	}
	if n := f.powerRows(); n != 2 {
		t.Errorf("%d rows, want one per rack (2)", n)
	}
}

// Racks outside the account's project answer exactly like missing ones.
func TestPutPowerTargets(t *testing.T) {
	f := newPowerFixture(t)
	body := powerBody("10", "pdu", "2026-12-27T11:00:00Z")
	_, _, missing := f.do("PUT", "/integrations/v1/racks/99/power", tokA, body)
	if missing != `{"error":"rack not found"}`+"\n" {
		t.Fatalf("missing rack: %s", missing)
	}
	f.db.Model(&models.Project{}).Where("id = 2").UpdateColumn("closed", true)
	for _, tc := range []struct{ path, token string }{
		{"/integrations/v1/racks/2/power", tokA}, // project 2's, closed
		{"/integrations/v1/racks/3/power", tokA}, // internal
		{"/integrations/v1/racks/3/power", tokC},
		{"/integrations/v1/racks/1/power", tokC},
		{"/integrations/v1/racks/0/power", tokA},
		{"/integrations/v1/racks/x/power", tokA},
		{"/integrations/v1/racks/-1/power", tokA},
		{"/integrations/v1/racks/4294967297/power", tokA}, // rack 1 on a 32-bit uint
		{"/integrations/v1/racks/9223372036854775807/power", tokA},
		{"/integrations/v1/racks/9223372036854775808/power", tokA},
		{"/integrations/v1/racks/18446744073709551617/power", tokA},
	} {
		if code, _, raw := f.do("PUT", tc.path, tc.token, body); code != http.StatusNotFound || raw != missing {
			t.Errorf("%s: %d %s, want the missing-rack 404", tc.path, code, raw)
		}
	}
	if code, _, _ := f.do("PUT", "/integrations/v1/racks/1/power", tokB, body); code != http.StatusForbidden {
		t.Errorf("without power:write: %d, want 403", code)
	}
	if code, _, _ := f.do("PUT", "/integrations/v1/racks/1/power", tokA[:42]+"x", body); code != http.StatusUnauthorized {
		t.Errorf("bad token: %d, want 401", code)
	}
	if code, _, _ := f.do("PUT", "/integrations/v1/racks/1/power", "", body); code != http.StatusUnauthorized {
		t.Errorf("no token: %d, want 401", code)
	}
	if code, out, _ := f.do("PUT", "/integrations/v1/racks/2/power", tokC, body); code != http.StatusConflict || out["error"] != "the rack's project is closed" {
		t.Errorf("closed project: %d %v, want 409", code, out)
	}
	if n := f.powerRows(); n != 0 {
		t.Fatalf("%d rows stored by refused writes", n)
	}
	if code, _, _ := f.do("PUT", "/integrations/v1/racks/1/power", tokA, body); code != http.StatusOK {
		t.Errorf("own open project: %d", code)
	}
}

func TestPutPowerValidation(t *testing.T) {
	f := newPowerFixture(t)
	const at = "2026-12-27T11:00:00Z"
	for _, b := range []string{
		``, `[]`, `null`, `{}`, `1`,
		`{"source":"pdu","measured_at":"` + at + `"}`,
		`{"watts":1,"measured_at":"` + at + `"}`,
		`{"watts":1,"source":"pdu"}`,
		`{"watts":null,"source":"pdu","measured_at":"` + at + `"}`,
		`{"watts":1,"source":null,"measured_at":"` + at + `"}`,
		`{"watts":1,"source":"pdu","measured_at":null}`,
		`{"watts":"1","source":"pdu","measured_at":"` + at + `"}`,
		`{"watts":1e400,"source":"pdu","measured_at":"` + at + `"}`,
		`{"watts":1,"source":1,"measured_at":"` + at + `"}`,
		`{"watts":1,"source":"pdu","measured_at":1}`,
		`{"watts":1,"source":"pdu","measured_at":"` + at + `","rack_id":2}`,
		powerBody("1", "pdu", at) + ` {}`,
		powerBody("1", "pdu", at) + `x`,
		`{"watts":1,"source":"pdu","measured_at":"` + at + `","pad":"` + strings.Repeat("p", 5000) + `"}`,
		powerBody("-1", "pdu", at),
		powerBody("-0.001", "pdu", at),
		powerBody("10000001", "pdu", at),
		powerBody("10000000.5", "pdu", at),
		powerBody("1", "", at),
		powerBody("1", strings.Repeat("s", 65), at),
		powerBody("1", "pdü", at),
		powerBody("1", "pdu 1", at),
		powerBody("1", "pdu/1", at),
		powerBody("1", `pdu\n`, at),
		powerBody("1", "pdu", "2026-12-27 11:00:00Z"),
		powerBody("1", "pdu", "2026-12-27T11:00:00"),
		powerBody("1", "pdu", "2026-12-27"),
		powerBody("1", "pdu", "2026-12-27T25:00:00Z"),
		powerBody("1", "pdu", "yesterday"),
		powerBody("1", "pdu", ""),
		powerBody("1", "pdu", "2026-12-27T12:05:00.000001Z"),
		powerBody("1", "pdu", "2026-12-27T23:05:01+11:00"),
		// Accepted by time.Parse: year 0 and zone offsets past ±14:00 or with minute 60.
		powerBody("1", "pdu", "0000-01-01T00:00:00Z"),
		powerBody("1", "pdu", "2026-12-28T11:00:00+24:00"),
		powerBody("1", "pdu", "2026-12-28T01:00:00+14:60"),
		powerBody("1", "pdu", "2026-12-28T01:00:00+13:60"),
		powerBody("1", "pdu", "2026-12-28T01:00:00+14:01"),
	} {
		if code, _, raw := f.do("PUT", "/integrations/v1/racks/1/power", tokA, b); code != http.StatusBadRequest {
			t.Errorf("%.80s: %d %s, want 400", b, code, raw)
		}
	}
	if _, out, _ := f.do("PUT", "/integrations/v1/racks/1/power", tokA, powerBody("-1", "pdu", at)); out["error"] != "watts must be 0 to 10000000" {
		t.Errorf("watts error = %v", out["error"])
	}
	if _, out, _ := f.do("PUT", "/integrations/v1/racks/1/power", tokA, powerBody("1", "pdu", "nope")); out["error"] != "measured_at must be an RFC 3339 time with Z or an offset" {
		t.Errorf("time error = %v", out["error"])
	}
	if n := f.powerRows(); n != 0 {
		t.Fatalf("%d rows stored by invalid bodies", n)
	}
	// Boundaries, each newer than the last.
	for _, b := range []string{
		powerBody("0", "pdu", "2026-12-27T08:00:00Z"),
		powerBody("10000000", "pdu", "2026-12-27T09:00:00Z"),
		powerBody("1", "a", "2026-12-27T10:00:00Z"),
		powerBody("1", strings.Repeat("s", 64), "2026-12-27T10:30:00Z"),
		powerBody("1", "Az09._:-", "2026-12-27T11:00:00-01:00"),
		powerBody("2", "pdu", "2026-12-27T12:05:00Z"),
		powerBody("2", "pdu", "2026-12-27T23:05:00.0000009+11:00"), // the same instant once truncated: a replay
	} {
		if code, _, raw := f.do("PUT", "/integrations/v1/racks/1/power", tokA, b); code != http.StatusOK {
			t.Errorf("%.80s: %d %s, want 200", b, code, raw)
		}
	}
	if p, _ := f.stored(1); p.Watts != 2 || !p.MeasuredAt.Equal(powerNow.Add(5*time.Minute)) {
		t.Errorf("last stored = %+v", p)
	}
}

// A row left by the rack's former project is never shown to, nor blocks, its new one.
func TestPutPowerProjectChange(t *testing.T) {
	f := newPowerFixture(t)
	const path = "/integrations/v1/racks/1/power"
	if code, _, raw := f.do("PUT", path, tokA, powerBody("100", "a", "2026-12-27T11:00:00Z")); code != http.StatusOK {
		t.Fatalf("%d %s", code, raw)
	}
	move := func(p uint) {
		if err := f.db.Model(&models.Rack{}).Where("id = 1").UpdateColumn("project_id", p).Error; err != nil {
			t.Fatal(err)
		}
	}
	move(2)
	if code, _, _ := f.do("PUT", path, tokA, powerBody("100", "a", "2026-12-27T11:30:00Z")); code != http.StatusNotFound {
		t.Errorf("former project still writes: %d", code)
	}
	// An older and a same-instant-but-different write would be refused against the stale row.
	if code, _, raw := f.do("PUT", path, tokC, powerBody("7", "c", "2026-12-27T11:00:00Z")); code != http.StatusOK {
		t.Fatalf("new project, same instant: %d %s", code, raw)
	}
	if p, _ := f.stored(1); p.ProjectID != 2 || p.Watts != 7 || p.Source != "c" {
		t.Errorf("stored = %+v, want project 2's", p)
	}
	move(1)
	if code, _, raw := f.do("PUT", path, tokA, powerBody("5", "a", "2026-12-27T10:00:00Z")); code != http.StatusOK {
		t.Fatalf("back to project 1, older: %d %s", code, raw)
	}
	if p, _ := f.stored(1); p.ProjectID != 1 || p.Watts != 5 || f.powerRows() != 1 {
		t.Errorf("stored = %+v, want project 1's only", p)
	}
	// The measurement goes with its rack.
	if err := f.db.Session(&gorm.Session{SkipHooks: true}).Delete(&models.Rack{}, 1).Error; err != nil {
		t.Fatal(err)
	}
	if n := f.powerRows(); n != 0 {
		t.Errorf("measurement survived its rack")
	}
}

// A failed query answers 500 with a fixed body and logs neither the token nor the body.
func TestPutPowerDatabaseError(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	body := powerBody("10", "secret-pdu", "2026-12-27T11:00:00Z")
	for _, tc := range []struct {
		name string
		drop []any
	}{
		{"measurement table gone", []any{&models.RackPower{}}},
		{"project table gone", []any{&models.Project{}}},
		{"rack table gone", []any{&models.Rack{}}},
	} {
		f := newPowerFixture(t)
		// Foreign keys off so a referenced table can go (one connection: the pragma holds).
		if err := f.db.Exec("PRAGMA foreign_keys = OFF").Error; err != nil {
			t.Fatal(err)
		}
		if err := f.db.Migrator().DropTable(tc.drop...); err != nil {
			t.Fatal(err)
		}
		if code, _, raw := f.do("PUT", "/integrations/v1/racks/1/power", tokA, body); code != http.StatusInternalServerError || raw != `{"error":"internal error"}`+"\n" {
			t.Errorf("%s: %d %s, want 500 internal error", tc.name, code, raw)
		}
	}
	if !strings.Contains(logs.String(), "integration request failed") {
		t.Errorf("no error logged: %s", logs.String())
	}
	if l := logs.String(); strings.Contains(l, tokA[:20]) || strings.Contains(l, "secret-pdu") {
		t.Errorf("log leaks input: %s", l)
	}
}
