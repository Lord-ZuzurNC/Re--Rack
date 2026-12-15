package models

import (
	"fmt"
	"math"
	"slices"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// checkWalls protects rooms on every floor when the wall outline changes.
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

	if len(b.Walls) > 2 {
		direction := subtract(b.Walls[1], b.Walls[0])
		if !slices.ContainsFunc(b.Walls[2:], func(p Point) bool {
			return math.Abs(crossProduct(subtract(p, b.Walls[0]), direction)) > 1e-7
		}) {
			return nil
		}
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
	outline := b.Walls
	if len(outline) == 2 {
		outline = []Point{lower, {X: upper.X, Y: lower.Y}, upper, {X: lower.X, Y: upper.Y}}
	}
	for _, room := range rooms {
		if !ContainsShape(outline, room.Corners) {
			return fmt.Errorf("%w: Room %s crosses a wall. Extend the walls around room %q on floor %q, or move the room before saving.", ErrConflict, room.Name, room.Name, room.FloorName)
		}
	}
	return nil
}

func subtract(a, b Point) Point       { return Point{X: a.X - b.X, Y: a.Y - b.Y} }
func crossProduct(a, b Point) float64 { return a.X*b.Y - a.Y*b.X }

func between(value, a, b float64) bool {
	const epsilon = 1e-7
	return value >= min(a, b)-epsilon && value <= max(a, b)+epsilon
}

func containsPlanPoint(outline []Point, p Point) bool {
	inside := false
	for i, a := range outline {
		b := outline[(i+1)%len(outline)]
		if math.Abs(crossProduct(subtract(p, a), subtract(b, a))) <= 1e-7 && between(p.X, a.X, b.X) && between(p.Y, a.Y, b.Y) {
			return true
		}
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < a.X+(b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y) {
			inside = !inside
		}
	}
	return inside
}

func ContainsShape(outline, shape []Point) bool {
	for i, a := range shape {
		if !containsPlanPoint(outline, a) {
			return false
		}
		d := subtract(shape[(i+1)%len(shape)], a)
		stops := []float64{0, 1}
		for j, c := range outline {
			side := subtract(outline[(j+1)%len(outline)], c)
			det := crossProduct(d, side)
			if det == 0 {
				continue
			}
			v := subtract(c, a)
			t, u := crossProduct(v, side)/det, crossProduct(v, d)/det
			if t > 0 && t < 1 && between(u, 0, 1) {
				stops = append(stops, t)
			}
		}
		slices.Sort(stops)
		for j, end := range stops[1:] {
			mid := (stops[j] + end) / 2
			if !containsPlanPoint(outline, Point{X: a.X + mid*d.X, Y: a.Y + mid*d.Y}) {
				return false
			}
		}
	}
	return true
}
