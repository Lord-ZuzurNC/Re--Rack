package models

import (
	"fmt"
	"slices"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// checkWalls uses the same footprint as the plan editor (SPEC §6): the
// walls' bounding box, with clearing the walls or drawing a line of no area
// leaving the plan unbounded.
func (b *Building) checkWalls(tx *gorm.DB) error {
	if b.ID == 0 || len(b.Walls) == 0 {
		return nil
	}
	lower, upper := b.Walls[0], b.Walls[0]
	for _, point := range b.Walls[1:] {
		lower = Point{X: min(lower.X, point.X), Y: min(lower.Y, point.Y)}
		upper = Point{X: max(upper.X, point.X), Y: max(upper.Y, point.Y)}
	}
	if lower.X == upper.X || lower.Y == upper.Y {
		return nil
	}

	// Unrelated edits remain possible for existing plans with outside rooms.
	// Read the current walls under a lock so this exemption cannot overwrite a
	// concurrent wall change that repaired such a plan.
	var saved Building
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("walls").First(&saved, b.ID).Error; err != nil {
		return err
	}
	if slices.Equal(b.Walls, saved.Walls) {
		return nil
	}

	var rooms []struct {
		Name string
		Shape
		FloorName string
	}
	if err := tx.Model(&Room{}).
		Select("rooms.name", "rooms.corners", "floors.name AS floor_name").
		Joins("JOIN floors ON floors.id = rooms.floor_id").
		Where("floors.building_id = ? AND rooms.corners IS NOT NULL", b.ID).
		Order("rooms.id").Find(&rooms).Error; err != nil {
		return err
	}
	for _, room := range rooms {
		for _, corner := range room.Corners {
			if corner.X < lower.X || corner.X > upper.X || corner.Y < lower.Y || corner.Y > upper.Y {
				return fmt.Errorf("%w: the walls would leave room %q on floor %q outside their footprint. Extend the walls around the room, or move the room before saving.", ErrConflict, room.Name, room.FloorName)
			}
		}
	}
	return nil
}
