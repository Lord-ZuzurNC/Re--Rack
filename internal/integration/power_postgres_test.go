package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func TestPostgresRackPower(t *testing.T) {
	gdb := postgresTestDB(t)
	fixPowerClock(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	gdb = gdb.WithContext(ctx)
	raw := gdb.Session(&gorm.Session{SkipHooks: true})
	p := models.Project{ProjectName: "one", Tag: "one"}
	if err := raw.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	rack := models.Rack{Base: models.Base{Name: "r"}, Owned: models.Owned{ProjectID: &p.ID},
		Parent: models.Parent{ParentType: models.KindRackSpace, ParentID: 1}, Height: 42, Shape: "4-posts"}
	if err := raw.Omit("Project").Create(&rack).Error; err != nil {
		t.Fatal(err)
	}
	// The cascade is a real constraint, not a GORM behaviour.
	var fks int64
	if err := gdb.Raw(`SELECT count(*) FROM pg_constraint WHERE contype = 'f' AND confdeltype = 'c'
		AND conrelid = 'rack_powers'::regclass AND confrelid = 'racks'::regclass`).Scan(&fks).Error; err != nil || fks != 1 {
		t.Fatalf("%d cascading foreign keys from rack_powers to racks (%v), want 1", fks, err)
	}
	s, err := FromEnv(env(`[{"name":"mon","token":"` + tokA + `","project_id":` + strconv.FormatUint(uint64(p.ID), 10) + `,"scopes":["power:write"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler(gdb)
	path := "/integrations/v1/racks/" + strconv.FormatUint(uint64(rack.ID), 10) + "/power"
	put := func(body string) int {
		r := httptest.NewRequest("PUT", path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Authorization", "Bearer "+tokA)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	stored := func() models.RackPower {
		t.Helper()
		var rows []models.RackPower
		if err := gdb.Where("rack_id = ?", rack.ID).Find(&rows).Error; err != nil || len(rows) != 1 {
			t.Fatalf("%d rows (%v), want 1", len(rows), err)
		}
		return rows[0]
	}

	// Conflicting writes of one instant: hold the rack row so both queue on its lock.
	hold := gdb.Begin()
	defer hold.Rollback()
	if err := hold.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.Rack{}, rack.ID).Error; err != nil {
		t.Fatal(err)
	}
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() { codes[i] = put(powerBody(strconv.Itoa(100+i), "pdu", "2026-12-27T11:00:00.1234567Z")) })
	}
	for {
		var waiting int64
		if err := hold.Raw(`SELECT count(*) FROM pg_locks l JOIN pg_class c ON c.oid = l.relation
			WHERE NOT l.granted AND l.locktype = 'tuple' AND c.relname = 'racks'
			AND c.relnamespace = current_schema()::regnamespace`).Scan(&waiting).Error; err != nil {
			t.Fatal(err)
		}
		if waiting >= 1 {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("PUTs never queued on the rack lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := hold.Commit().Error; err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	winner := slices.Index(codes, http.StatusOK)
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) {
		t.Fatalf("codes = %v, want one 200 and one 409", codes)
	}
	at := time.Date(2026, 12, 27, 11, 0, 0, 123456000, time.UTC)
	if got := stored(); got.Watts != float64(100+winner) || !got.MeasuredAt.Equal(at) || got.ProjectID != p.ID {
		t.Fatalf("stored = %+v, want the accepted write %d", got, 100+winner)
	}
	// Truncated to microseconds in storage: the shorter form replays.
	if code := put(powerBody(strconv.Itoa(100+winner), "pdu", "2026-12-27T11:00:00.123456Z")); code != http.StatusOK {
		t.Errorf("replay: %d", code)
	}

	// Racing newer writes leave one row, the newest, which nothing can refuse.
	codes = make([]int, 8)
	for i := range codes {
		wg.Go(func() {
			codes[i] = put(powerBody(strconv.Itoa(i), "pdu", powerNow.Add(-time.Duration(i)*time.Minute).Format(time.RFC3339)))
		})
	}
	wg.Wait()
	if codes[0] != http.StatusOK {
		t.Errorf("newest write: %d", codes[0])
	}
	for i, c := range codes {
		if c != http.StatusOK && c != http.StatusConflict {
			t.Errorf("write %d: %d", i, c)
		}
	}
	if got := stored(); got.Watts != 0 || !got.MeasuredAt.Equal(powerNow) {
		t.Errorf("stored = %+v, want the newest", got)
	}

	if err := gdb.Exec("DELETE FROM racks WHERE id = ?", rack.ID).Error; err != nil {
		t.Fatal(err)
	}
	var n int64
	if err := gdb.Model(&models.RackPower{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("%d measurements after deleting the rack (%v), want 0", n, err)
	}
}
