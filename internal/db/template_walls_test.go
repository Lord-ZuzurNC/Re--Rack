package db

import (
	"bytes"
	"fmt"
	"log"
	"reflect"
	"strings"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestRepairTemplateWalls(t *testing.T) {
	tx, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(tx, models.Tables()...); err != nil {
		t.Fatal(err)
	}
	create := func(row any) {
		t.Helper()
		if err := tx.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	damaged := func(name string) models.BuildingTemplate {
		d := models.DefaultTemplate()
		d.Name = name
		for i := range d.Layout.Walls {
			d.Layout.Walls[i].X -= 500
			d.Layout.Walls[i].Y -= 500
		}
		return d
	}
	good := models.DefaultTemplate()
	good.Name = "Custom"
	good.Layout.Floors[0].Rooms[0].Name = "Custom room"
	copy := damaged("Copy")
	copy.Layout.Floors = good.Layout.Floors
	seedCopy := damaged("Seed copy")
	unknown := damaged("Unknown")
	unknown.Layout.Floors[0].Rooms[0].Corners[0].X = -1
	for _, row := range []*models.BuildingTemplate{&copy, &good, &seedCopy, &unknown} {
		create(row)
	}
	b := models.Building{Base: models.Base{Name: "Derived"}, Walls: unknown.Layout.Walls}
	create(&b)
	f := models.Floor{Base: models.Base{Name: "F"}, BuildingID: b.ID}
	create(&f)
	r := models.Room{Base: models.Base{Name: "R"}, FloorID: f.ID, Shape: models.Shape{Corners: unknown.Layout.Floors[0].Rooms[0].Corners}}
	create(&r)
	var buf bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&buf)
	for range 2 {
		buf.Reset()
		if err := RepairTemplateWalls(tx); err != nil {
			t.Fatal(err)
		}
		for id, want := range map[uint]models.TemplateLayout{good.ID: good.Layout, copy.ID: good.Layout, seedCopy.ID: models.DefaultTemplate().Layout, unknown.ID: unknown.Layout} {
			var got models.BuildingTemplate
			if err := tx.First(&got, id).Error; err != nil || !reflect.DeepEqual(got.Layout, want) {
				t.Fatalf("template %d: %+v, %v", id, got.Layout, err)
			}
		}
		var got models.Building
		if err := tx.First(&got, b.ID).Error; err != nil || !reflect.DeepEqual(got.Walls, b.Walls) {
			t.Fatal("building changed", err)
		}
		out := buf.String()
		if strings.Count(out, "\n") != 2 || !strings.Contains(out, fmt.Sprintf("walls may be offset from rooms, check it template_id=%d", unknown.ID)) ||
			!strings.Contains(out, fmt.Sprintf("rooms outside walls, possibly created from a damaged template building_id=%d", b.ID)) ||
			strings.Contains(out, "Unknown") || strings.Contains(out, "Derived") {
			t.Fatal(out)
		}
	}
}

func TestRoomOutsideConcaveWalls(t *testing.T) {
	walls := []models.Point{{}, {X: 10}, {X: 10, Y: 10}, {X: 8, Y: 10}, {X: 8, Y: 4}, {X: 7, Y: 4}, {X: 7, Y: 10}, {Y: 10}, {}}
	room := []models.Point{{}, {X: 9}, {X: 9, Y: 4}, {Y: 4}}
	if roomOutside(walls, room) {
		t.Fatal("touching the boundary is allowed")
	}
	room[2].Y, room[3].Y = 6, 6
	if !roomOutside(walls, room) {
		t.Fatal("edge crosses the recess between inside corners")
	}
}

func TestOriginalWallsRequiresUniqueOffsetAndMatchingRackSpaces(t *testing.T) {
	source := models.DefaultTemplate().Layout
	target := models.DefaultTemplate().Layout
	for i := range target.Walls {
		target.Walls[i].X -= source.Walls[0].X
		target.Walls[i].Y -= source.Walls[0].Y
	}
	other := models.DefaultTemplate().Layout
	for i := range other.Walls {
		other.Walls[i].X += 100
	}
	if originalWalls(target, []models.TemplateLayout{source, other}) != nil {
		t.Fatal("ambiguous offset")
	}
	target.Floors[0].Rooms[0].RackSpaces[0].Orientation += 90
	if originalWalls(target, []models.TemplateLayout{source}) != nil {
		t.Fatal("mismatched rack-space")
	}
}
