package handlers

import (
	"fmt"
	"slices"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// rowLock is one SELECT ... FOR UPDATE: the table and the row id it targets.
type rowLock struct {
	table string
	id    uint
}

// recordLocks returns, in order, every row a query locks FOR UPDATE from now
// on. The clause is inspected before gorm:query, so it works under sqlite,
// whose dialect drops it from the SQL.
func (a *api) recordLocks() *[]rowLock {
	a.t.Helper()
	locks := &[]rowLock{}
	err := a.gdb.Callback().Query().Before("gorm:query").Register("record-locks-"+a.t.Name(), func(d *gorm.DB) {
		c, ok := d.Statement.Clauses["FOR"]
		if l, isLock := c.Expression.(clause.Locking); !ok || !isLock || l.Strength != clause.LockingStrengthUpdate {
			return
		}
		*locks = append(*locks, rowLock{d.Statement.Table, whereID(d.Statement)})
	})
	if err != nil {
		a.t.Fatal(err)
	}
	return locks
}

// whereID is the id a locking query selects by: id = ? or a primary key.
func whereID(s *gorm.Statement) uint {
	w, _ := s.Clauses["WHERE"].Expression.(clause.Where)
	for _, e := range w.Exprs {
		var v any
		switch e := e.(type) {
		case clause.Expr:
			if len(e.Vars) > 0 {
				v = e.Vars[0]
			}
		case clause.Eq:
			v = e.Value
		case clause.IN:
			if len(e.Values) > 0 {
				v = e.Values[0]
			}
		}
		switch n := v.(type) {
		case uint:
			return n
		case int:
			return uint(n)
		}
	}
	return 0
}

// lockedBefore fails unless first is locked, and locked before second.
func lockedBefore(t *testing.T, locks []rowLock, first, second rowLock) {
	t.Helper()
	i, j := slices.Index(locks, first), slices.Index(locks, second)
	if i < 0 || j < 0 || i > j {
		t.Errorf("locks %v: want %v locked before %v", locks, first, second)
	}
}

// rackLocks is the order in which racks are locked.
func rackLocks(locks []rowLock) []uint {
	var ids []uint
	for _, l := range locks {
		if l.table == "racks" {
			ids = append(ids, l.id)
		}
	}
	return ids
}

// Moving hardware between two racks locks both, lower id first, whichever
// way it moves: two moves in opposite directions cannot deadlock.
func TestMoveLocksBothRacksInIDOrder(t *testing.T) {
	a := newAPI(t)
	b := a.create("buildings", `{"name":"b"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"f","building_id":%d}`, b))
	r := a.create("rooms", fmt.Sprintf(`{"name":"r","floor_id":%d}`, f))
	rack := func() int {
		rs := a.create("rack-spaces", fmt.Sprintf(`{"name":"rs","room_id":%d}`, r))
		return a.create("racks", fmt.Sprintf(`{"name":"k","parent_type":"rack-space","parent_id":%d,"height":42,"shape":"4-posts","tags":["internal"]}`, rs))
	}
	low, high := rack(), rack()
	srv := func(parent int) string {
		return fmt.Sprintf(`{"name":"s","parent_type":"rack","parent_id":%d,"size":1,"depth":"full","u_position":10,"rail":"front","tags":["internal"]}`, parent)
	}
	id := a.create("servers", srv(high))
	locks := a.recordLocks()
	for _, to := range []int{low, high} {
		*locks = nil
		a.must(200, "PUT", fmt.Sprintf("/api/v1/servers/%d", id), srv(to))
		if got := rackLocks(*locks); len(got) < 2 || got[0] != uint(low) || got[1] != uint(high) {
			t.Errorf("move to rack %d locked racks %v, want %d then %d first", to, got, low, high)
		}
	}
}

// Deleting hardware locks its rack before the hardware row (parent then child).
func TestDeleteLocksRackBeforeItem(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	id := a.create("servers", fmt.Sprintf(`{"name":"s","parent_type":"rack","parent_id":%d,"size":1,"depth":"half","u_position":10,"rail":"front","tags":["internal"]}`, s.two))
	locks := a.recordLocks()
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/servers/%d", id), "")
	lockedBefore(t, *locks, rowLock{"racks", uint(s.two)}, rowLock{"servers", uint(id)})
}

// fileRequest files body as an engineer of project A and returns its id and
// a project manager of A, who may decide or withdraw it.
func (a *api) fileRequest(s site, body string) (int, user) {
	a.t.Helper()
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleEngineer})
	pm := a.user("pm@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleProjectManager})
	return int(a.asUser(eng, 201, "POST", "/api/v1/requests", body).json["id"].(float64)), pm
}

// Approving any request locks its target before the request row.
func TestApproveLocksTargetBeforeRequest(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	id, pm := a.fileRequest(s, spaceReq(s.projA, s.rs1))
	locks := a.recordLocks()
	a.asUser(pm, 200, "POST", fmt.Sprintf("/api/v1/requests/%d/approve", id), "")
	lockedBefore(t, *locks, rowLock{"rack_spaces", uint(s.rs1)}, rowLock{"requests", uint(id)})
}

// Rejecting or withdrawing a rack-position request locks the rack before the
// request row, as removing its relation is serialized on the rack.
func TestRackPositionDecisionsLockRackBeforeRequest(t *testing.T) {
	for _, tc := range []struct {
		name, method, suffix string
		code                 int
	}{
		{"reject", "POST", "/reject", 200},
		{"withdraw", "DELETE", "", 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			s := a.site()
			id, pm := a.fileRequest(s, posReq(s.projA, s.four, srv5))
			locks := a.recordLocks()
			a.asUser(pm, tc.code, tc.method, fmt.Sprintf("/api/v1/requests/%d%s", id, tc.suffix), "")
			lockedBefore(t, *locks, rowLock{"racks", uint(s.four)}, rowLock{"requests", uint(id)})
		})
	}
}
