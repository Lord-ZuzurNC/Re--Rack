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
	// Depths are the server/equipment mounting depths (SPEC §2).
	Depths = []string{"half", "full"}
	// Shapes are the rack shapes (SPEC §2).
	Shapes = []string{"2-posts", "4-posts"}
)

// Parent is the polymorphic container reference of an item. The allowed
// parent_type values per item kind are listed in parents.
type Parent struct {
	ParentType Kind `gorm:"not null;index:,composite:parent,priority:1" json:"parent_type"`
	ParentID   uint `gorm:"not null;index:,composite:parent,priority:2" json:"parent_id"`
}

func (p *Parent) ParentRef() (Kind, uint) { return p.ParentType, p.ParentID }
func (p *Parent) at() Parent              { return *p }

type Rack struct {
	Base
	Owned
	Parent
	Height int    `gorm:"not null" json:"height"`
	Shape  string `gorm:"not null" json:"shape"`
	Reservation
}

func (*Rack) Kind() Kind { return KindRack }

func (r *Rack) Validate() error {
	return errors.Join(r.Base.Validate(), inRange("height", r.Height, 6, 48), oneOf("shape", r.Shape, Shapes),
		r.validateReservation())
}

// Validate also normalizes the mount fields to the parent: see Mount.
type Server struct {
	Base
	Owned
	Parent
	Size  int    `gorm:"not null" json:"size"`
	Depth string `gorm:"not null" json:"depth"`
	Mount
	Reservation
	Powered
	PowerUsage *Power `gorm:"type:jsonb;serializer:json" json:"power_usage"`
}

func (*Server) Kind() Kind { return KindServer }

func (s *Server) Validate() error {
	return errors.Join(s.Base.Validate(), inRange("size", s.Size, 1, 5), oneOf("depth", s.Depth, Depths),
		s.Mount.normalize(s.Parent, s.Depth), s.validateReservation(), s.validatePower(), s.PowerUsage.validate("power_usage"))
}

// Equipment.SizeU is its height in U. The default only serves rows created
// before the column existed.
type Equipment struct {
	Base
	Owned
	Parent
	SizeU int    `gorm:"not null;default:1" json:"size_u"`
	Depth string `gorm:"not null" json:"depth"`
	Mount
	Reservation
	Powered
	PowerUsage *Power `gorm:"type:jsonb;serializer:json" json:"power_usage"`
}

func (*Equipment) Kind() Kind { return KindEquipment }

func (e *Equipment) Validate() error {
	return errors.Join(e.Base.Validate(), atLeast("size_u", e.SizeU, 1), oneOf("depth", e.Depth, Depths),
		e.Mount.normalize(e.Parent, e.Depth), e.validateReservation(), e.validatePower(), e.PowerUsage.validate("power_usage"))
}

// NonRackEquipment's reservation window is a plain field: no request type
// creates one (SPEC §5 requests rack room only).
type NonRackEquipment struct {
	Base
	Owned
	Parent
	Reservation
	Powered
	PowerUsage *Power `gorm:"type:jsonb;serializer:json" json:"power_usage"`
}

func (*NonRackEquipment) Kind() Kind { return KindNonRackEquipment }

func (n *NonRackEquipment) Validate() error {
	return errors.Join(n.Base.Validate(), n.validateReservation(), n.validatePower(), n.PowerUsage.validate("power_usage"))
}

// PowerSupply.SizeU is its height in U, only read when it is mounted rack-u.
// In a rack, MountMode is rack-u (at UPosition, on the rear rail, which is
// implied: it has no rail field) or 0u (on the frame, no UPosition). Outside a
// rack both are null; Validate clears them. PowerLoad is read-only, computed
// on every read from the cables plugged into it.
type PowerSupply struct {
	Base
	Owned
	Parent
	OutletCount int      `gorm:"not null" json:"outlet_count"`
	SocketType  string   `gorm:"not null" json:"socket_type"`
	SizeU       int      `gorm:"not null;default:1" json:"size_u"`
	MountMode   *string  `json:"mount_mode"`
	UPosition   *float64 `json:"u_position"`
	Reservation
	Powered
	MaximumDraw *Power `gorm:"type:jsonb;serializer:json" json:"maximum_draw"`
	PowerLoad   `gorm:"-"`
}

func (*PowerSupply) Kind() Kind { return KindPowerSupply }

func (p *PowerSupply) Validate() error {
	return errors.Join(p.Base.Validate(), atLeast("outlet_count", p.OutletCount, 1), oneOf("socket_type", p.SocketType, SocketTypes),
		atLeast("size_u", p.SizeU, 1), p.normalizeMount(), p.validateReservation(), p.validatePower(), p.MaximumDraw.validate("maximum_draw"))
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
