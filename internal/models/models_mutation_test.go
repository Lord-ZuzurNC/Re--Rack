package models

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/placement"
)

var errBoom = errors.New("boom")

// failQueries makes every SELECT on table fail ("" fails them all).
func failQueries(t *testing.T, tx *gorm.DB, table string) {
	t.Helper()
	if err := tx.Callback().Query().Before("gorm:query").Register("test:fail-"+table, func(db *gorm.DB) {
		if table == "" || db.Statement.Table == table {
			db.AddError(errBoom)
		}
	}); err != nil {
		t.Fatal(err)
	}
}

func mustCreate(t *testing.T, tx *gorm.DB, rows ...any) {
	t.Helper()
	for _, r := range rows {
		if err := tx.Create(r).Error; err != nil {
			t.Fatal(err)
		}
	}
}

// A failing DROP COLUMN is reported, and the column stays.
func TestMigrateAccountsDropError(t *testing.T) {
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := gdb.AutoMigrate(Tables()...); err != nil {
		t.Fatal(err)
	}
	if err := gdb.Exec("ALTER TABLE accounts ADD COLUMN webhook_url text NOT NULL DEFAULT ''").Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Callback().Raw().Before("gorm:raw").Register("test:fail-drop", func(db *gorm.DB) {
		if strings.Contains(db.Statement.SQL.String(), "DROP COLUMN") {
			db.AddError(errBoom)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := MigrateAccounts(gdb); !errors.Is(err, errBoom) {
		t.Errorf("failing drop = %v, want boom", err)
	}
	if !gdb.Migrator().HasColumn("accounts", "webhook_url") {
		t.Error("webhook_url dropped despite the error")
	}
}

// BeforeDelete names the projects an account holds a role on, and reports a
// failing project lookup instead of allowing the delete.
func TestAccountBeforeDeleteProjectRoles(t *testing.T) {
	tx := testDB(t)
	a := Account{Email: "a@x.io", GlobalRole: RoleTech}
	p := Project{ProjectCode: "P", ProjectName: "Apollo", Color: "red"}
	mustCreate(t, tx, &a, &p)
	mustCreate(t, tx, &ProjectMembership{AccountID: a.ID, ProjectID: p.ID, Role: ProjectRoles[0]})
	err := a.BeforeDelete(tx)
	if !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), `holds a project role on "Apollo"`) {
		t.Errorf("delete with a project role = %v", err)
	}
	failQueries(t, tx, "projects")
	if err := a.BeforeDelete(tx); !errors.Is(err, errBoom) {
		t.Errorf("failing project lookup = %v, want boom", err)
	}
}

// Check refuses a second membership of the same account on the same project
// and reports a failing lookup of the held one.
func TestProjectMembershipCheckDuplicate(t *testing.T) {
	tx := testDB(t)
	a := Account{Email: "a@x.io", GlobalRole: RoleTech}
	p := Project{ProjectCode: "P", ProjectName: "Apollo", Color: "red"}
	mustCreate(t, tx, &a, &p)
	held := ProjectMembership{AccountID: a.ID, ProjectID: p.ID, Role: ProjectRoles[0]}
	mustCreate(t, tx, &held)
	if err := held.Check(tx); err != nil {
		t.Errorf("the held membership itself = %v", err)
	}
	dup := ProjectMembership{AccountID: a.ID, ProjectID: p.ID, Role: ProjectRoles[0]}
	if err := dup.Check(tx); !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), "is already") {
		t.Errorf("duplicate membership = %v", err)
	}
	failQueries(t, tx, "project_memberships")
	if err := dup.Check(tx); !errors.Is(err, errBoom) {
		t.Errorf("failing membership lookup = %v, want boom", err)
	}
}

func TestRackOf(t *testing.T) {
	for _, c := range []struct {
		m    Model
		want uint
	}{
		{&Server{Parent: Parent{KindRack, 3}}, 3},
		{&Server{Parent: Parent{KindStockArea, 3}}, 0},
		{&Building{}, 0},
	} {
		if got := RackOf(c.m); got != c.want {
			t.Errorf("RackOf(%T %+v) = %d, want %d", c.m, c.m, got, c.want)
		}
	}
}

// RelationTag picks the suffix of the kind given, not the other one.
func TestRelationTagLiterals(t *testing.T) {
	if got := RelationTag(KindRack, "alpha"); got != "alpha::srv" {
		t.Fatalf("rack = %q, want alpha::srv", got)
	}
	if got := RelationTag(KindServer, "alpha"); got != "alpha::vm" {
		t.Fatalf("server = %q, want alpha::vm", got)
	}
}

// PruneRackRelation drops an unused relation tag, and does nothing at all
// (not even a query) when the rack or the project is zero.
func TestPruneRackRelation(t *testing.T) {
	tx := testDB(t)
	p := Project{ProjectCode: "P", ProjectName: "P", Tag: "p", Color: "red"}
	mustCreate(t, tx, &p)
	tag := Tag{Kind: KindRack, ItemID: 1, Tag: RelationTag(KindRack, "p")}
	mustCreate(t, tx, &tag)
	if err := PruneRackRelation(tx, 1, p.ID); err != nil {
		t.Fatal(err)
	}
	var n int64
	tx.Model(&Tag{}).Count(&n)
	if n != 0 {
		t.Errorf("unused relation kept: %d tags", n)
	}
	failQueries(t, tx, "")
	for _, ids := range [][2]uint{{0, p.ID}, {1, 0}} {
		if err := PruneRackRelation(tx, ids[0], ids[1]); err != nil {
			t.Errorf("PruneRackRelation(%d, %d) = %v, want nil without a query", ids[0], ids[1], err)
		}
	}
}

// Cables reports whether the delete removed at least one cable.
func TestDeleteWithEffectsCables(t *testing.T) {
	tx := powerDB(t)
	if err := plug(tx, cable(KindServer, 1, KindPowerSupply, 1)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id   uint
		want bool
	}{{1, true}, {4, false}} {
		var s Server
		tx.First(&s, c.id)
		effects, err := DeleteWithEffects(tx, &s)
		if err != nil || effects.Cables != c.want {
			t.Errorf("delete server %d: cables %v, %v; want %v", c.id, effects.Cables, err, c.want)
		}
	}
}

// forgetRelated is true when it removed a request, even without alerts, and
// false when nothing pointed at the item.
func TestForgetRelated(t *testing.T) {
	tx := testDB(t)
	related, err := forgetRelated(tx, KindServer, 7)
	if err != nil || related {
		t.Errorf("nothing related = %v, %v; want false", related, err)
	}
	id := uint(7)
	mustCreate(t, tx, &Request{ProjectID: 1, Type: RequestVM, Status: StatusPending, ItemKind: KindServer, ItemID: &id})
	related, err = forgetRelated(tx, KindServer, 7)
	var n int64
	tx.Model(&Request{}).Count(&n)
	if err != nil || !related || n != 0 {
		t.Errorf("one request = %v, %v, %d left; want true, none left", related, err, n)
	}
	failQueries(t, tx, "requests")
	if _, err := forgetRelated(tx, KindServer, 7); !errors.Is(err, errBoom) {
		t.Errorf("failing approvals lookup = %v, want boom", err)
	}
}

func TestRemoveAlertsReportsRemoval(t *testing.T) {
	tx := testDB(t)
	if removed, err := removeAlerts(tx, KindServer, 7); err != nil || removed {
		t.Errorf("no alerts = %v, %v; want false", removed, err)
	}
	mustCreate(t, tx, &FiredAlert{Trigger: "t", ObjectKind: KindServer, ObjectID: 7, Message: "m", FiredAt: time.Now()})
	if removed, err := removeAlerts(tx, KindServer, 7); err != nil || !removed {
		t.Errorf("one alert = %v, %v; want true", removed, err)
	}
}

func TestSlotRecoveryLimits(t *testing.T) {
	rack := Rack{Height: 10, Shape: "4-posts"} // U1..U10: half-U 2..21
	full := func(start, span placement.HalfU) placement.Occupant {
		return placement.Occupant{Start: start, Span: span, Depth: placement.DepthFull, Rail: placement.RailFront}
	}
	for _, c := range []struct {
		name      string
		existing  []placement.Occupant
		candidate placement.Occupant
		want      string
	}{
		// Far above the top: the initial distance must exceed start-top.
		{"above the top", nil, full(30, 2), "Try U10 on both rails"},
		// Only the topmost half slot is free, at distance height from U0.5.
		{"farthest slot", []placement.Occupant{full(2, 19)}, full(1, 1), "Try U10.5 on both rails"},
		// U4 and U6 are both 1U away: the lower one wins.
		{"tie keeps the lower", []placement.Occupant{full(10, 2)}, full(10, 2), "Try U4 on both rails"},
		{"rack full", []placement.Occupant{full(2, 20)}, full(2, 2), "Choose another rack"},
		// Only the last 2U slot (U9..U10) is free: the scan reaches it past conflicts.
		{"last 2U slot", []placement.Occupant{full(2, 16)}, full(2, 4), "Try U9 on both rails"},
		// Invalid forms stop the scan at once instead of looping forever.
		{"zero span", nil, full(2, 0), "Choose another rack"},
		{"unknown depth", nil, placement.Occupant{Start: 2, Span: 2, Depth: 99}, "Choose another rack"},
	} {
		if got := slotRecovery(rack, c.existing, c.candidate); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestBuildingTemplateNameLimit(t *testing.T) {
	for _, c := range []struct {
		runes int
		ok    bool
	}{{80, true}, {81, false}} {
		tmpl := BuildingTemplate{Name: strings.Repeat("é", c.runes)}
		if err := tmpl.Validate(); (err == nil) != c.ok {
			t.Errorf("%d-rune name: %v, want ok=%v", c.runes, err, c.ok)
		}
	}
}
