package models

import (
	"testing"
	"time"
)

// TestAccountDeleteHooks: an account that filed a request is kept; one that did
// not takes its reports along and leaves no email or id behind.
func TestAccountDeleteHooks(t *testing.T) {
	db := testDB(t)
	a := Account{Email: "a@x.io", GlobalRole: RoleTech}
	b := Account{Email: "b@x.io", GlobalRole: RoleTech}
	for _, v := range []any{&a, &b} {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	filed := Request{AccountID: a.ID, ProjectID: 1, Type: RequestRackSpace, Status: StatusPending, ItemKind: KindRack}
	decided := Request{AccountID: b.ID, ProjectID: 1, Type: RequestRackSpace, Status: StatusRejected, ItemKind: KindRack, DecidedBy: &a.ID, DecidedByRole: RoleSystemEngineer}
	for _, v := range []any{&filed, &decided,
		&Report{Type: ReportGlobal, CreatedBy: a.Email, PDF: []byte("x")}, &Report{Type: ReportGlobal, CreatedBy: b.Email, PDF: []byte("x")},
		&ScheduledReport{Cadence: "daily", LastAlerts: 1, CreatedBy: a.Email}, &ScheduledReport{Cadence: "daily", LastAlerts: 1, CreatedBy: b.Email},
	} {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(&a).Error; err == nil {
		t.Fatal("deleted an account that filed a request")
	}
	db.Delete(&filed)
	if err := db.Delete(&a).Error; err != nil {
		t.Fatal(err)
	}
	var reports []Report
	db.Order("id").Find(&reports)
	var schedules []ScheduledReport
	db.Order("id").Find(&schedules)
	var got Request
	db.First(&got, decided.ID)
	if len(reports) != 1 || reports[0].CreatedBy != b.Email ||
		len(schedules) != 2 || schedules[0].CreatedBy != DeletedAccount || schedules[1].CreatedBy != b.Email ||
		got.DecidedBy != nil || got.DecidedByRole != RoleSystemEngineer {
		t.Errorf("after delete: reports %+v, schedules %+v, decided request %+v", reports, schedules, got)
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
