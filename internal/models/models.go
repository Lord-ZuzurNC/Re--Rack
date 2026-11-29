// Package models holds the GORM models and the containment rules between them.
package models

import (
	"errors"
	"fmt"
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

// Entity kinds, as listed in DESIGN §2.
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
}

// Base holds the fields shared by every named entity.
type Base struct {
	ID   uint   `gorm:"primaryKey" json:"id"`
	Name string `gorm:"not null" json:"name"`
}

func (b *Base) GetID() uint   { return b.ID }
func (b *Base) SetID(id uint) { b.ID = id }

// Validate requires a non-blank name.
func (b *Base) Validate() error { return required("name", b.Name) }

// SocketTypes are the power-socket and power-supply socket types (DESIGN §2).
var SocketTypes = []string{
	"IEC 60320 C13",
	"IEC 60320 C19",
	"CEE 7/5 Type E+F",
	"IEC 60309 32/30 3+E",
	"IEC 60309 32/30 4+E",
}

type Building struct{ Base }

func (*Building) Kind() Kind { return KindBuilding }

type Floor struct {
	Base
	BuildingID uint `gorm:"not null" json:"building_id"`
}

func (*Floor) Kind() Kind                { return KindFloor }
func (f *Floor) ParentRef() (Kind, uint) { return KindBuilding, f.BuildingID }

type Room struct {
	Base
	FloorID uint `gorm:"not null" json:"floor_id"`
}

func (*Room) Kind() Kind                { return KindRoom }
func (r *Room) ParentRef() (Kind, uint) { return KindFloor, r.FloorID }

// InRoom is the parent reference of the containers that sit in a room.
type InRoom struct {
	RoomID uint `gorm:"not null" json:"room_id"`
}

func (r *InRoom) ParentRef() (Kind, uint) { return KindRoom, r.RoomID }

type RackSpace struct {
	Base
	InRoom
}

func (*RackSpace) Kind() Kind { return KindRackSpace }

type Table struct {
	Base
	InRoom
}

func (*Table) Kind() Kind { return KindTable }

type StockArea struct {
	Base
	InRoom
}

func (*StockArea) Kind() Kind { return KindStockArea }

type PowerSocket struct {
	Base
	InRoom
	Type string `gorm:"not null" json:"type"`
}

func (*PowerSocket) Kind() Kind { return KindPowerSocket }

func (p *PowerSocket) Validate() error {
	return errors.Join(p.Base.Validate(), oneOf("type", p.Type, SocketTypes))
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
