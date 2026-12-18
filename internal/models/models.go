// Package models holds the GORM models and the containment rules between them.
package models

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"gorm.io/gorm"
)

var (
	// ErrInvalid marks a request that breaks a field or containment rule.
	ErrInvalid = errors.New("invalid")
	// ErrConflict marks a request that clashes with the current state.
	ErrConflict = errors.New("conflict")
)

// Kind names an entity type. It is the value stored in parent_type.
type Kind string

// QueryBatchSize bounds the number of IDs expanded into one SQL statement.
const QueryBatchSize = 10_000

// Entity kinds, as listed in SPEC §2.
const (
	KindBuilding    Kind = "building"
	KindFloor       Kind = "floor"
	KindRoom        Kind = "room"
	KindRackSpace   Kind = "rack-space"
	KindTable       Kind = "table"
	KindStockArea   Kind = "stock-area"
	KindPowerSocket Kind = "power-socket"
)

// Model is implemented by every entity.
type Model interface {
	Kind() Kind
	// Validate checks the entity's own fields. Containment is checked by ValidateParent.
	Validate() error
	GetID() uint
	SetID(uint)
}

// Checker is implemented by an entity with rules that need the database
// beyond its container, checked after ValidateParent.
type Checker interface {
	Check(tx *gorm.DB) error
}

// Child is implemented by every entity that sits in a container.
type Child interface {
	ParentRef() (Kind, uint)
}

// All lists every model passed to AutoMigrate at startup. The values are also
// used read-only as query prototypes, one per kind.
var All = []any{
	&Building{}, &Floor{}, &Room{},
	&RackSpace{}, &Table{}, &StockArea{}, &PowerSocket{},
	&Rack{}, &Server{}, &Equipment{}, &NonRackEquipment{}, &PowerSupply{},
	&Project{},
	&Account{}, &ProjectMembership{},
	&PowerCable{},
}

// Base holds the fields shared by every named entity, container or object.
// Only an object also embeds Owned (SPEC §3).
type Base struct {
	ID   uint   `gorm:"primaryKey" json:"id"`
	Name string `gorm:"not null" json:"name"`
	Tagged
}

func (b *Base) GetID() uint   { return b.ID }
func (b *Base) SetID(id uint) { b.ID = id }

// Validate requires a non-blank name.
func (b *Base) Validate() error { return required("name", b.Name) }

// SocketTypes are the power-socket and power-supply socket types (SPEC §2).
var SocketTypes = []string{
	"IEC 60320 C13",
	"IEC 60320 C19",
	"CEE 7/5 Type E+F",
	"IEC 60309 32/30 3+E",
	"IEC 60309 32/30 4+E",
}

// GridMM is the side of one plan grid cell in millimetres (SPEC §6).
const GridMM = 100

// Point is a plan position in millimetres.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Building.Walls is an ordered polyline in millimetres, null until drawn.
type Building struct {
	Base
	Walls []Point `gorm:"type:jsonb;serializer:json" json:"walls"`
}

func (*Building) Kind() Kind { return KindBuilding }

// Validate also checks a drawn plan the way the frontend's validatePlan does:
// at least 2 finite points, no two consecutive points equal.
func (b *Building) Validate() error {
	if b.Walls == nil {
		return b.Base.Validate()
	}
	errs := []error{b.Base.Validate()}
	if len(b.Walls) < 2 {
		errs = append(errs, invalid("walls need at least 2 points"))
	}
	for i, p := range b.Walls {
		if math.IsNaN(p.X) || math.IsNaN(p.Y) || math.IsInf(p.X, 0) || math.IsInf(p.Y, 0) {
			errs = append(errs, invalid("wall point %d must be finite", i))
		}
		if i > 0 && p == b.Walls[i-1] {
			errs = append(errs, invalid("wall point %d repeats the previous one", i))
		}
	}
	return errors.Join(errs...)
}

// Check enforces unique building names, ignoring case and surrounding spaces.
// A wall change also has to keep drawn rooms inside the footprint.
func (b *Building) Check(tx *gorm.DB) error {
	var other Building
	err := tx.Select("id", "name").Where("lower(trim(name)) = lower(trim(?)) AND id <> ?", b.Name, b.ID).Limit(1).Find(&other).Error
	if err != nil {
		return err
	}
	if other.ID != 0 {
		return fmt.Errorf("%w: a building named %q already exists", ErrConflict, other.Name)
	}
	return b.checkWalls(tx)
}

// Shape holds the corners of a deformable polygon (4 or more: drawn as a rectangle,
// grown by adding a point on a face), null until placed. A room's corners,
// and those of a stock-area sitting on a floor, are on the floor plan; a table's or a
// stock-area's in a room are relative to its room's origin, the room's first corner
// (Room.Corners[0]).
type Shape struct {
	Corners []Point `gorm:"type:jsonb;serializer:json" json:"corners"`
}

func (s *Shape) validateCorners() error {
	if s.Corners != nil && len(s.Corners) < 4 {
		return invalid("corners must be at least 4 points, got %d", len(s.Corners))
	}
	return nil
}

// Position is an optional x/y in millimetres relative to the room's origin, the room's
// first corner (Room.Corners[0]): both set or both null.
type Position struct {
	X *float64 `json:"x"`
	Y *float64 `json:"y"`
}

func (p *Position) validatePosition() error {
	if (p.X == nil) != (p.Y == nil) {
		return invalid("x and y must be set together")
	}
	return nil
}

type Floor struct {
	Base
	BuildingID uint `gorm:"not null;index" json:"building_id"`
}

func (*Floor) Kind() Kind                { return KindFloor }
func (f *Floor) ParentRef() (Kind, uint) { return KindBuilding, f.BuildingID }

type Room struct {
	Base
	Shape
	FloorID uint `gorm:"not null;index" json:"floor_id"`
}

func (*Room) Kind() Kind                { return KindRoom }
func (r *Room) Validate() error         { return errors.Join(r.Base.Validate(), r.validateCorners()) }
func (r *Room) ParentRef() (Kind, uint) { return KindFloor, r.FloorID }

// InRoom is the parent reference of the containers that sit in a room.
type InRoom struct {
	RoomID uint `gorm:"not null;index" json:"room_id"`
}

func (r *InRoom) ParentRef() (Kind, uint) { return KindRoom, r.RoomID }

// RackSpace.Orientation is in degrees, in [0, 360).
type RackSpace struct {
	Base
	InRoom
	Position
	Orientation float64 `gorm:"not null;default:0" json:"orientation"`
}

func (*RackSpace) Kind() Kind { return KindRackSpace }

func (r *RackSpace) Validate() error {
	var bad error
	if r.Orientation < 0 || r.Orientation >= 360 {
		bad = invalid("orientation must be in [0, 360), got %v", r.Orientation)
	}
	return errors.Join(r.Base.Validate(), r.validatePosition(), bad)
}

// rackSpaceMinGap is the narrow side of a rack-space footprint (600 x 1000 mm,
// SPEC §6). Two centres closer than it overlap whatever their orientations:
// each footprint holds a 300 mm circle around its centre.
const rackSpaceMinGap = 600

// Check refuses a placed rack-space whose centre is closer than rackSpaceMinGap
// to another one in its room: a certain overlap, such as the twin a
// double-click used to create. The finer clearance rules stay in the plan
// editor (frontend/src/lib/plan.ts).
func (r *RackSpace) Check(tx *gorm.DB) error {
	if r.X == nil || r.Y == nil {
		return nil
	}
	var others []RackSpace
	if err := tx.Where("room_id = ? AND id <> ? AND x IS NOT NULL", r.RoomID, r.ID).Find(&others).Error; err != nil {
		return err
	}
	for _, o := range others {
		if math.Hypot(*o.X-*r.X, *o.Y-*r.Y) < rackSpaceMinGap {
			return fmt.Errorf("%w: overlaps rack-space %q in the same room", ErrConflict, o.Name)
		}
	}
	return nil
}

type Table struct {
	Base
	InRoom
	Shape
}

func (*Table) Kind() Kind        { return KindTable }
func (t *Table) Validate() error { return errors.Join(t.Base.Validate(), t.validateCorners()) }

// StockArea sits in a room, or directly on a floor outside any room (SPEC §3).
type StockArea struct {
	Base
	Parent
	Shape
}

// MigrateStockAreas moves the room_id of a stock-area table from before a
// stock-area could sit on a floor to parent_type/parent_id, before AutoMigrate
// (which cannot fill the new NOT NULL columns nor drop the old one). A table
// already migrated, or none yet, is left alone.
func MigrateStockAreas(tx *gorm.DB) error {
	if !tx.Migrator().HasColumn("stock_areas", "room_id") {
		return nil
	}
	return tx.Transaction(func(tx *gorm.DB) error {
		for _, q := range []string{
			// NOT NULL as on a fresh install; the defaults only fill the rows the next line rewrites.
			"ALTER TABLE stock_areas ADD COLUMN parent_type text NOT NULL DEFAULT ''",
			"ALTER TABLE stock_areas ADD COLUMN parent_id bigint NOT NULL DEFAULT 0",
			"UPDATE stock_areas SET parent_type = 'room', parent_id = room_id",
			"ALTER TABLE stock_areas DROP COLUMN room_id",
		} {
			if err := tx.Exec(q).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (*StockArea) Kind() Kind        { return KindStockArea }
func (s *StockArea) Validate() error { return errors.Join(s.Base.Validate(), s.validateCorners()) }

// PowerSocket.SharedSocket is read-only: 2+ cables of any kind are on it
// (SPEC §8), a warning that never blocks a cable.
type PowerSocket struct {
	Base
	InRoom
	Position
	Type         string `gorm:"not null" json:"type"`
	SharedSocket bool   `gorm:"-" json:"shared_socket"`
}

func (*PowerSocket) Kind() Kind { return KindPowerSocket }

func (p *PowerSocket) Validate() error {
	return errors.Join(p.Base.Validate(), oneOf("type", p.Type, SocketTypes), p.validatePosition())
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

func required(field, v string) error {
	if strings.TrimSpace(v) == "" {
		return invalid("%s is required", field)
	}
	return nil
}

func oneOf(field, v string, allowed []string) error {
	if !slices.Contains(allowed, v) {
		return invalid("%s must be one of %q, got %q", field, allowed, v)
	}
	return nil
}

// The one way a date is shown as text (alerts, notifications, PDF reports): "6 Dec 2026"
// in UTC, as frontend/src/lib/dates.ts formatDate; DateTimeLayout adds HH:MM.
const (
	DateLayout     = "2 Jan 2006"
	DateTimeLayout = DateLayout + " 15:04"
)
