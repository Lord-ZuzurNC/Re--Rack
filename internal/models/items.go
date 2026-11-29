package models

import "errors"

// Item kinds: entities that may sit in more than one kind of container.
const (
	KindRack             Kind = "rack"
	KindServer           Kind = "server"
	KindEquipment        Kind = "equipment"
	KindNonRackEquipment Kind = "non-rack-equipment"
	KindPowerSupply      Kind = "power-supply"
)

var (
	// Depths are the server/equipment mounting depths (DESIGN §2).
	Depths = []string{"front", "front-to-rear"}
	// Shapes are the rack shapes (DESIGN §2).
	Shapes = []string{"2-posts", "4-posts"}
)

// Parent is the polymorphic container reference of an item. The allowed
// parent_type values per item kind are listed in parents.
type Parent struct {
	ParentType Kind `gorm:"not null" json:"parent_type"`
	ParentID   uint `gorm:"not null" json:"parent_id"`
}

func (p *Parent) ParentRef() (Kind, uint) { return p.ParentType, p.ParentID }

type Rack struct {
	Base
	Parent
	Height int    `gorm:"not null" json:"height"`
	Shape  string `gorm:"not null" json:"shape"`
}

func (*Rack) Kind() Kind { return KindRack }

func (r *Rack) Validate() error {
	return errors.Join(r.Base.Validate(), inRange("height", r.Height, 6, 48), oneOf("shape", r.Shape, Shapes))
}

type Server struct {
	Base
	Parent
	Size  int    `gorm:"not null" json:"size"`
	Depth string `gorm:"not null" json:"depth"`
}

func (*Server) Kind() Kind { return KindServer }

func (s *Server) Validate() error {
	return errors.Join(s.Base.Validate(), inRange("size", s.Size, 1, 5), oneOf("depth", s.Depth, Depths))
}

type Equipment struct {
	Base
	Parent
	Depth string `gorm:"not null" json:"depth"`
}

func (*Equipment) Kind() Kind { return KindEquipment }

func (e *Equipment) Validate() error {
	return errors.Join(e.Base.Validate(), oneOf("depth", e.Depth, Depths))
}

type NonRackEquipment struct {
	Base
	Parent
}

func (*NonRackEquipment) Kind() Kind { return KindNonRackEquipment }

type PowerSupply struct {
	Base
	Parent
	OutletCount int    `gorm:"not null" json:"outlet_count"`
	SocketType  string `gorm:"not null" json:"socket_type"`
}

func (*PowerSupply) Kind() Kind { return KindPowerSupply }

func (p *PowerSupply) Validate() error {
	return errors.Join(p.Base.Validate(), atLeast("outlet_count", p.OutletCount, 1), oneOf("socket_type", p.SocketType, SocketTypes))
}

func inRange(field string, v, lo, hi int) error {
	if v < lo || v > hi {
		return invalid("%s must be between %d and %d, got %d", field, lo, hi, v)
	}
	return nil
}

func atLeast(field string, v, lo int) error {
	if v < lo {
		return invalid("%s must be at least %d, got %d", field, lo, v)
	}
	return nil
}
