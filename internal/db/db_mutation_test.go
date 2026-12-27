package db

import (
	"bytes"
	"fmt"
	"log"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func memDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(gdb, models.Tables()...); err != nil {
		t.Fatal(err)
	}
	return gdb
}

func mustCreate(t *testing.T, gdb *gorm.DB, rows ...any) {
	t.Helper()
	for _, row := range rows {
		if err := gdb.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &buf
}

// The pool keeps a connection up to 30 minutes, then recycles it. The bubble
// fakes the clock database/sql reads, so the real expiry path runs.
func TestConfigurePoolLifetime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
		if err != nil {
			t.Fatal(err)
		}
		pool, err := gdb.DB()
		if err != nil {
			t.Fatal(err)
		}
		// The pool's goroutines belong to the bubble and must end inside it.
		defer pool.Close()
		configurePool(pool)
		ping := func(at string, want int64) {
			t.Helper()
			if err := pool.Ping(); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
			if got := pool.Stats().MaxLifetimeClosed; got != want {
				t.Fatalf("closed by lifetime at %s = %d, want %d", at, got, want)
			}
		}
		ping("0", 0)
		time.Sleep(29 * time.Minute)
		ping("29m", 0)
		time.Sleep(2 * time.Minute)
		ping("31m", 1)
	})
}

// Every stock area and every building is moved, not only the first one.
func TestMigrateBuildingOriginsTranslatesEveryRow(t *testing.T) {
	gdb := memDB(t)
	shape := func(x float64) models.Shape {
		return models.Shape{Corners: []models.Point{{X: x, Y: 100}, {X: x + 10, Y: 100}, {X: x + 10, Y: 110}}}
	}
	a := models.Building{Base: models.Base{Name: "A"}, Walls: []models.Point{{X: 100, Y: 100}, {X: 900, Y: 100}}}
	b := models.Building{Base: models.Base{Name: "B"}, Walls: []models.Point{{X: 50, Y: 20}, {X: 950, Y: 20}}}
	mustCreate(t, gdb, &a, &b)
	f := models.Floor{Base: models.Base{Name: "F"}, BuildingID: a.ID}
	mustCreate(t, gdb, &f)
	parent := models.Parent{ParentType: models.KindFloor, ParentID: f.ID}
	s1 := models.StockArea{Base: models.Base{Name: "S1"}, Parent: parent, Shape: shape(200)}
	s2 := models.StockArea{Base: models.Base{Name: "S2"}, Parent: parent, Shape: shape(400)}
	mustCreate(t, gdb, &s1, &s2)

	if err := MigrateBuildingOrigins(gdb); err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{&a, &b, &s1, &s2} {
		if err := gdb.First(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(a.Walls, []models.Point{{}, {X: 800}}) || !slices.Equal(b.Walls, []models.Point{{}, {X: 900}}) {
		t.Fatalf("walls = %v, %v", a.Walls, b.Walls)
	}
	for i, s := range []models.StockArea{s1, s2} {
		x := float64(100 + 200*i)
		if want := []models.Point{{X: x}, {X: x + 10}, {X: x + 10, Y: 10}}; !slices.Equal(s.Corners, want) {
			t.Fatalf("stock %s = %v, want %v", s.Name, s.Corners, want)
		}
	}
}

func TestTranslateOriginReturnsEveryStockArea(t *testing.T) {
	gdb := memDB(t)
	b := models.Building{Base: models.Base{Name: "B"}, Walls: []models.Point{{X: 10, Y: 10}, {X: 90, Y: 10}}}
	mustCreate(t, gdb, &b)
	f := models.Floor{Base: models.Base{Name: "F"}, BuildingID: b.ID}
	mustCreate(t, gdb, &f)
	parent := models.Parent{ParentType: models.KindFloor, ParentID: f.ID}
	for _, n := range []string{"S1", "S2"} {
		mustCreate(t, gdb, &models.StockArea{Base: models.Base{Name: n}, Parent: parent, Shape: models.Shape{Corners: []models.Point{{X: 20, Y: 20}, {X: 30, Y: 20}, {X: 30, Y: 30}}}})
	}
	out, err := TranslateOrigin(gdb, b, b.Walls[0])
	if err != nil || len(out.StockAreas) != 2 {
		t.Fatalf("stock areas = %v, %v", out.StockAreas, err)
	}
	for _, s := range out.StockAreas {
		if s.Corners[0] != (models.Point{X: 10, Y: 10}) {
			t.Fatalf("stock %s not translated: %v", s.Name, s.Corners)
		}
	}
}

// A stored empty outline is not NULL but has no first point to move to.
func TestMigrateBuildingOriginsSkipsEmptyWalls(t *testing.T) {
	gdb := memDB(t)
	b := models.Building{Base: models.Base{Name: "Empty"}}
	mustCreate(t, gdb, &b)
	if err := gdb.Exec("UPDATE buildings SET walls = '[]' WHERE id = ?", b.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := MigrateBuildingOrigins(gdb); err != nil {
		t.Fatal(err)
	}
	if err := gdb.First(&b).Error; err != nil || b.Walls == nil || len(b.Walls) != 0 {
		t.Fatalf("walls = %#v, %v", b.Walls, err)
	}
}

func TestRepairTemplateWallsSkipsEmptyTemplateWalls(t *testing.T) {
	gdb := memDB(t)
	empty := models.DefaultTemplate()
	empty.Name = "No walls"
	empty.Layout.Walls = []models.Point{}
	mustCreate(t, gdb, &empty)
	if err := RepairTemplateWalls(gdb); err != nil {
		t.Fatal(err)
	}
	var got models.BuildingTemplate
	if err := gdb.First(&got, empty.ID).Error; err != nil || len(got.Layout.Walls) != 0 {
		t.Fatalf("walls = %v, %v", got.Layout.Walls, err)
	}
}

// Three points are the smallest outline that can enclose a room.
func TestRepairTemplateWallsWarnsForTriangleBuilding(t *testing.T) {
	gdb := memDB(t)
	b := models.Building{Base: models.Base{Name: "Triangle"}}
	mustCreate(t, gdb, &b)
	f := models.Floor{Base: models.Base{Name: "F"}, BuildingID: b.ID}
	mustCreate(t, gdb, &f)
	mustCreate(t, gdb, &models.Room{Base: models.Base{Name: "R"}, FloorID: f.ID, Shape: models.Shape{Corners: []models.Point{{X: 200, Y: 200}, {X: 300, Y: 200}, {X: 300, Y: 300}}}})
	if err := gdb.Exec(`UPDATE buildings SET walls = '[{"x":0,"y":0},{"x":100,"y":0},{"x":0,"y":100}]' WHERE id = ?`, b.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.First(&b).Error; err != nil || len(b.Walls) != 3 {
		t.Fatalf("walls = %v, %v", b.Walls, err)
	}
	buf := captureLog(t)
	if err := RepairTemplateWalls(gdb); err != nil {
		t.Fatal(err)
	}
	if out := buf.String(); !strings.Contains(out, fmt.Sprintf("rooms outside walls, possibly created from a damaged template building_id=%d", b.ID)) {
		t.Fatalf("no warning for a 3-point outline: %q", out)
	}
}

func TestRoomOutsideNeedsThreeWallPoints(t *testing.T) {
	room := []models.Point{{X: 200, Y: 200}, {X: 300, Y: 200}, {X: 300, Y: 300}}
	triangle := []models.Point{{}, {X: 100}, {Y: 100}}
	if !roomOutside(triangle, room) {
		t.Fatal("room outside a 3-point outline")
	}
	if roomOutside(triangle[:2], room) {
		t.Fatal("2 points enclose nothing to compare with")
	}
	if roomOutside(triangle, []models.Point{{X: 10, Y: 10}, {X: 20, Y: 10}, {X: 10, Y: 20}}) {
		t.Fatal("room inside a 3-point outline")
	}
}
