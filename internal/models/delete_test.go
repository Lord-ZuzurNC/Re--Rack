package models

import (
	"strings"
	"testing"
	"time"
)

// TestAccountDeleteHooks: an account with history (a request filed or decided,
// a report, a schedule, a template) is kept, named; one without goes; the last
// active admin is never deleted, demoted or deactivated.
func TestAccountDeleteHooks(t *testing.T) {
	db := testDB(t)
	a := Account{Email: "a@x.io", GlobalRole: RoleTech}
	admin := Account{Email: "root@x.io", GlobalRole: RoleAdmin}
	for _, v := range []any{&a, &admin} {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, h := range []struct {
		row  any
		want string
	}{
		{&Request{AccountID: a.ID, ProjectID: 1, Type: RequestRackSpace, Status: StatusPending, ItemKind: KindRack}, "1 filed request"},
		{&Request{AccountID: admin.ID, ProjectID: 1, Type: RequestRackSpace, Status: StatusRejected, ItemKind: KindRack, DecidedBy: &a.ID, DecidedByRole: RoleSystemEngineer}, "1 decided request"},
		{&Report{Type: ReportGlobal, CreatedBy: a.Email, PDF: []byte("x")}, "1 report"},
		{&ScheduledReport{Cadence: "daily", LastAlerts: 1, CreatedBy: a.Email}, "1 scheduled report"},
		{&BuildingTemplate{Name: "t", CreatedBy: a.Email}, "1 template"},
	} {
		if err := db.Create(h.row).Error; err != nil {
			t.Fatal(err)
		}
		err := db.Delete(&a).Error
		if err == nil || !strings.Contains(err.Error(), h.want) || !strings.Contains(err.Error(), "deactivate it instead") {
			t.Errorf("with %s: delete = %v", h.want, err)
		}
		if err := db.Delete(h.row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(&a).Error; err != nil {
		t.Errorf("an account without history: %v", err)
	}

	if err := db.Delete(&admin).Error; err == nil || !strings.Contains(err.Error(), "root@x.io is the last active admin. Make another account an admin") {
		t.Errorf("last admin delete = %v", err)
	}
	for _, change := range []Account{{ID: admin.ID, GlobalRole: RoleTech}, {ID: admin.ID, GlobalRole: RoleAdmin, Deactivated: true}} {
		if err := change.Check(db); err == nil || !strings.Contains(err.Error(), "last active admin") {
			t.Errorf("last admin %+v = %v", change, err)
		}
	}
	other := Account{Email: "b@x.io", GlobalRole: RoleAdmin}
	db.Create(&other)
	if err := (&Account{ID: admin.ID, GlobalRole: RoleTech}).Check(db); err != nil {
		t.Errorf("an admin with another one left: %v", err)
	}
	db.Model(&other).Update("deactivated", true)
	if err := (&Account{ID: admin.ID, GlobalRole: RoleTech}).Check(db); err == nil {
		t.Error("a deactivated admin counted as one left")
	}
}

// TestProjectDeleteHooks: a project named by a request, report or schedule is
// kept; once free, deleting it drops the alert history naming it.
func TestProjectDeleteHooks(t *testing.T) {
	db := testDB(t)
	p := Project{ProjectCode: "P", ProjectName: "P", Color: "red"}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	for _, ref := range []any{
		&Request{ProjectID: p.ID, Type: RequestRackSpace, Status: StatusPending, ItemKind: KindRack},
		&Report{Type: ReportProject, ProjectID: &p.ID, CreatedBy: "x", PDF: []byte("x")},
		&ScheduledReport{ProjectID: &p.ID, Cadence: "daily", LastAlerts: 1, CreatedBy: "x"},
	} {
		if err := db.Create(ref).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Delete(&p).Error; err == nil {
			t.Fatalf("deleted a project named by a %T", ref)
		}
		db.Delete(ref)
	}
	for _, f := range []FiredAlert{{ProjectID: p.ID, Trigger: "t", ObjectKind: KindServer, ObjectID: 1, Message: "m", FiredAt: time.Now()}, {ProjectID: p.ID + 1, Trigger: "t", ObjectKind: KindServer, ObjectID: 2, Message: "m", FiredAt: time.Now()}} {
		db.Create(&f)
	}
	if err := db.Delete(&p).Error; err != nil {
		t.Fatal(err)
	}
	var left []FiredAlert
	db.Find(&left)
	if len(left) != 1 || left[0].ProjectID != p.ID+1 {
		t.Errorf("alert history left = %+v, want only the other project's", left)
	}
}

// TestRequestDeleteHook: deleting one request drops the alerts on it, not
// another's; a bulk delete, which names no request, leaves them to forget.
func TestRequestDeleteHook(t *testing.T) {
	db := testDB(t)
	a := Request{ProjectID: 1, Type: RequestVM, Status: StatusPending, ItemKind: KindServer}
	b := Request{ProjectID: 1, Type: RequestVM, Status: StatusPending, ItemKind: KindServer}
	for _, r := range []*Request{&a, &b} {
		if err := db.Create(r).Error; err != nil {
			t.Fatal(err)
		}
		db.Create(&FiredAlert{Trigger: "t", ObjectKind: KindRequest, ObjectID: r.ID, Message: "m", FiredAt: time.Now()})
	}
	alerts := func(id uint) (n int64) {
		db.Model(&FiredAlert{}).Where("object_kind = ? AND object_id = ?", KindRequest, id).Count(&n)
		return n
	}
	if err := db.Delete(&a).Error; err != nil {
		t.Fatal(err)
	}
	if alerts(a.ID) != 0 || alerts(b.ID) != 1 {
		t.Errorf("after deleting request %d: alerts %d on it, %d on %d", a.ID, alerts(a.ID), alerts(b.ID), b.ID)
	}
	if err := db.Where("id = ?", b.ID).Delete(&Request{}).Error; err != nil {
		t.Fatal(err)
	}
	if alerts(b.ID) != 1 {
		t.Errorf("a bulk delete dropped request %d's alerts", b.ID)
	}
}

func TestPlural(t *testing.T) {
	for _, c := range []struct {
		n          int64
		thing, out string
	}{
		{1, "day", "1 day"}, {0, "day", "0 days"}, {3, "day", "3 days"},
		{2, "power-supply", "2 power-supplies"}, {1, "power-supply", "1 power-supply"},
		{4, "equipment", "4 equipment"}, {2, "non-rack-equipment", "2 non-rack-equipment"},
	} {
		if got := Plural(c.n, c.thing); got != c.out {
			t.Errorf("Plural(%d, %q) = %q, want %q", c.n, c.thing, got, c.out)
		}
	}
}
