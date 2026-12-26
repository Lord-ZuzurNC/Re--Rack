package db

import (
	"log/slog"
	"reflect"
	"slices"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// RepairTemplateWalls restores only verified offsets. Buildings have no source link.
func RepairTemplateWalls(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var templates []models.BuildingTemplate
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Find(&templates).Error; err != nil {
			return err
		}
		sources := []models.TemplateLayout{models.DefaultTemplate().Layout}
		for _, t := range templates {
			if w := t.Layout.Walls; len(w) > 0 && w[0] != (models.Point{}) {
				sources = append(sources, t.Layout)
			}
		}
		for _, t := range templates {
			w := t.Layout.Walls
			if len(w) == 0 || w[0] != (models.Point{}) {
				continue
			}
			if original := originalWalls(t.Layout, sources); original != nil {
				t.Layout.Walls = slices.Clone(original)
				if err := tx.Model(&t).Select("Layout").Updates(&t).Error; err != nil {
					return err
				}
			} else if slices.ContainsFunc(t.Layout.Floors, func(f models.TemplateFloor) bool {
				return slices.ContainsFunc(f.Rooms, func(r models.TemplateRoom) bool { return roomOutside(w, r.Corners) })
			}) {
				slog.Warn("template walls may be offset from rooms, check it", "template_id", t.ID)
			}
		}
		var buildings []models.Building
		if err := tx.Where("walls IS NOT NULL").Find(&buildings).Error; err != nil {
			return err
		}
		for _, b := range buildings {
			if len(b.Walls) < 3 {
				continue
			}
			var rooms []models.Room
			floors := tx.Model(&models.Floor{}).Select("id").Where("building_id = ?", b.ID)
			if err := tx.Select("corners").Where("floor_id IN (?) AND corners IS NOT NULL", floors).Find(&rooms).Error; err != nil {
				return err
			}
			if slices.ContainsFunc(rooms, func(r models.Room) bool { return roomOutside(b.Walls, r.Corners) }) {
				slog.Warn("building rooms outside walls, possibly created from a damaged template", "building_id", b.ID)
			}
		}
		return nil
	})
}

func originalWalls(layout models.TemplateLayout, sources []models.TemplateLayout) []models.Point {
	var match []models.Point
next:
	for _, s := range sources {
		if len(s.Walls) != len(layout.Walls) || len(s.Floors) != len(layout.Floors) {
			continue
		}
		offset := s.Walls[0]
		for i, p := range s.Walls {
			if layout.Walls[i] != (models.Point{X: p.X - offset.X, Y: p.Y - offset.Y}) {
				continue next
			}
		}
		for i, f := range s.Floors {
			if !reflect.DeepEqual(f.Rooms, layout.Floors[i].Rooms) {
				continue next
			}
		}
		// Two sources with different offsets are ambiguous. Never guess.
		if match != nil && !slices.Equal(match, s.Walls) {
			return nil
		}
		match = s.Walls
	}
	return match
}

func roomOutside(walls, corners []models.Point) bool {
	return len(walls) >= 3 && !models.ContainsShape(walls, corners)
}
