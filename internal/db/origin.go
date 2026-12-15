package db

import (
	"slices"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OriginGeometry returns the building-relative geometry changed by a translation.
// Room-relative geometry follows its room and retains its stored coordinates.
type OriginGeometry struct {
	Walls      []models.Point     `json:"walls"`
	Rooms      []models.Room      `json:"rooms"`
	StockAreas []models.StockArea `json:"stock_areas"`
}

func TranslateOrigin(tx *gorm.DB, b models.Building, at models.Point) (OriginGeometry, error) {
	out := OriginGeometry{Walls: slices.Clone(b.Walls), Rooms: []models.Room{}, StockAreas: []models.StockArea{}}
	floors := tx.Model(&models.Floor{}).Select("id").Where("building_id = ?", b.ID)
	lock := clause.Locking{Strength: "UPDATE"}
	if err := tx.Clauses(lock).Where("floor_id IN (?) AND corners IS NOT NULL", floors).Find(&out.Rooms).Error; err != nil {
		return out, err
	}
	if err := tx.Clauses(lock).Where("parent_type = ? AND parent_id IN (?) AND corners IS NOT NULL", models.KindFloor, floors).Find(&out.StockAreas).Error; err != nil {
		return out, err
	}
	translate := func(points []models.Point) {
		for i := range points {
			points[i].X -= at.X
			points[i].Y -= at.Y
		}
	}
	translate(out.Walls)
	b.Walls = out.Walls
	if err := tx.Model(&b).Select("Walls").Updates(&b).Error; err != nil {
		return out, err
	}
	for i := range out.Rooms {
		r := &out.Rooms[i]
		translate(r.Corners)
		if err := tx.Model(r).Select("Corners").Updates(r).Error; err != nil {
			return out, err
		}
	}
	for i := range out.StockAreas {
		s := &out.StockAreas[i]
		translate(s.Corners)
		if err := tx.Model(s).Select("Corners").Updates(s).Error; err != nil {
			return out, err
		}
	}
	return out, nil
}

func MigrateBuildingOrigins(gdb *gorm.DB) error {
	return gdb.Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == "postgres" {
			if err := tx.Exec("LOCK TABLE buildings IN SHARE ROW EXCLUSIVE MODE").Error; err != nil {
				return err
			}
		}
		if err := tx.Exec("CREATE TABLE IF NOT EXISTS data_migrations (name text PRIMARY KEY)").Error; err != nil {
			return err
		}
		marker := tx.Exec("INSERT INTO data_migrations (name) VALUES (?) ON CONFLICT DO NOTHING", "building-origins")
		if marker.Error != nil || marker.RowsAffected == 0 {
			return marker.Error
		}
		var buildings []models.Building
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("walls IS NOT NULL").Find(&buildings).Error; err != nil {
			return err
		}
		for _, b := range buildings {
			if len(b.Walls) > 0 && b.Walls[0] != (models.Point{}) {
				if _, err := TranslateOrigin(tx, b, b.Walls[0]); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
