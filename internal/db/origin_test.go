package db

import (
	"slices"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestMigrateBuildingOrigins(t *testing.T) {
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(gdb, &models.Building{}, &models.Floor{}, &models.Room{}, &models.RackSpace{}, &models.PowerSocket{}, &models.StockArea{}); err != nil {
		t.Fatal(err)
	}
	create := func(row any) {
		t.Helper()
		if err := gdb.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	base := func(name string) models.Base { return models.Base{Name: name} }
	shape := models.Shape{Corners: []models.Point{{X: 1200, Y: 2300}, {X: 2200, Y: 2300}, {X: 2200, Y: 3300}, {X: 1200, Y: 3300}}}
	b := models.Building{Base: base("Building"), Walls: []models.Point{{X: 1000, Y: 2000}, {X: 5000, Y: 2000}}}
	empty := models.Building{Base: base("Without walls")}
	create(&b)
	create(&empty)
	f := models.Floor{Base: base("Floor"), BuildingID: b.ID}
	ef := models.Floor{Base: base("Floor"), BuildingID: empty.ID}
	create(&f)
	create(&ef)
	room := models.Room{Base: base("Room"), FloorID: f.ID, Shape: shape}
	untouched := models.Room{Base: base("Room"), FloorID: ef.ID, Shape: shape}
	create(&room)
	create(&untouched)
	stock := models.StockArea{Base: base("Stock"), Parent: models.Parent{ParentType: models.KindFloor, ParentID: f.ID}, Shape: shape}
	create(&stock)
	x, y := 500.0, 600.0
	position := models.Position{X: &x, Y: &y}
	rack := models.RackSpace{Base: base("Rack-space"), InRoom: models.InRoom{RoomID: room.ID}, Position: position}
	socket := models.PowerSocket{Base: base("Socket"), InRoom: models.InRoom{RoomID: room.ID}, Position: position, Type: models.SocketTypes[0]}
	create(&rack)
	create(&socket)

	for range 2 {
		if err := MigrateBuildingOrigins(gdb); err != nil {
			t.Fatal(err)
		}
		for _, row := range []any{&b, &empty, &room, &untouched, &stock, &rack, &socket} {
			if err := gdb.First(row).Error; err != nil {
				t.Fatal(err)
			}
		}
		if want := []models.Point{{}, {X: 4000}}; !slices.Equal(b.Walls, want) {
			t.Fatalf("walls = %v, want %v", b.Walls, want)
		}
		want := []models.Point{{X: 200, Y: 300}, {X: 1200, Y: 300}, {X: 1200, Y: 1300}, {X: 200, Y: 1300}}
		if !slices.Equal(room.Corners, want) || !slices.Equal(stock.Corners, want) {
			t.Fatalf("room = %v, stock = %v, want %v", room.Corners, stock.Corners, want)
		}
		if empty.Walls != nil || !slices.Equal(untouched.Corners, shape.Corners) {
			t.Fatal("building without walls changed")
		}
		if *rack.X != 500 || *rack.Y != 600 || *socket.X != 500 || *socket.Y != 600 {
			t.Fatal("room-relative geometry shifted twice")
		}
		if world := (models.Point{X: room.Corners[0].X + *rack.X, Y: room.Corners[0].Y + *rack.Y}); world != (models.Point{X: 700, Y: 900}) {
			t.Fatalf("translated rack-space world position = %v", world)
		}
	}
}

func TestTranslateOriginPreservesInput(t *testing.T) {
	tx, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(tx, models.Tables()...); err != nil {
		t.Fatal(err)
	}
	b := models.Building{Base: models.Base{Name: "B"}, Walls: models.DefaultTemplate().Layout.Walls}
	if err := tx.Create(&b).Error; err != nil {
		t.Fatal(err)
	}
	before := slices.Clone(b.Walls)
	out, err := TranslateOrigin(tx, b, b.Walls[0])
	if err != nil || !slices.Equal(before, b.Walls) || out.Walls[0] != (models.Point{}) {
		t.Fatalf("input %v, output %v, error %v", b.Walls, out.Walls, err)
	}
}
