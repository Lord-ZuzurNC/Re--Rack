package models

import (
	"fmt"

	"gorm.io/gorm"
)

// KindBuildingTemplate names a saved building layout (DESIGN §15).
const KindBuildingTemplate Kind = "building-template"

// DefaultTemplateName is the template seeded on a fresh install.
const DefaultTemplateName = "Default test building"

// BuildingTemplate is a reusable building layout (DESIGN §15). It is no
// container and owns nothing: applying it creates a new building from Layout.
type BuildingTemplate struct {
	ID     uint           `gorm:"primaryKey" json:"id"`
	Name   string         `gorm:"not null;uniqueIndex" json:"name"`
	Layout TemplateLayout `gorm:"type:jsonb;serializer:json" json:"layout"`
}

func (*BuildingTemplate) Kind() Kind      { return KindBuildingTemplate }
func (t *BuildingTemplate) GetID() uint   { return t.ID }
func (t *BuildingTemplate) SetID(id uint) { t.ID = id }

// Validate requires a name. The layout is checked entity by entity when the
// template is applied, by the rules every created entity goes through.
func (t *BuildingTemplate) Validate() error { return required("name", t.Name) }

// TemplateLayout is what a template captures, in the coordinate frames of
// DESIGN §6: walls and room corners on the building plan, everything in a
// room relative to the room's origin. Racks carry no owner and power-supplies
// no project: both are set when the template is applied.
type TemplateLayout struct {
	Walls  []Point         `json:"walls"`
	Floors []TemplateFloor `json:"floors"`
}

type TemplateFloor struct {
	Name  string         `json:"name"`
	Rooms []TemplateRoom `json:"rooms"`
}

type TemplateRoom struct {
	Name       string              `json:"name"`
	Corners    []Point             `json:"corners"`
	StockAreas []TemplateShape     `json:"stock_areas"`
	Tables     []TemplateShape     `json:"tables"`
	RackSpaces []TemplateRackSpace `json:"rack_spaces"`
}

// TemplateShape is a table or a stock-area.
type TemplateShape struct {
	Name    string  `json:"name"`
	Corners []Point `json:"corners"`
}

// TemplateRackSpace.Rack is the rack in it, nil when it is empty.
type TemplateRackSpace struct {
	Name string `json:"name"`
	Position
	Orientation float64       `json:"orientation"`
	Rack        *TemplateRack `json:"rack"`
}

type TemplateRack struct {
	Name          string                `json:"name"`
	Height        int                   `json:"height"`
	Shape         string                `json:"shape"`
	PowerSupplies []TemplatePowerSupply `json:"power_supplies"`
}

// TemplatePowerSupply is a power-supply mounted in the rack (DESIGN §7), not
// a room's power-socket.
type TemplatePowerSupply struct {
	Name        string   `json:"name"`
	OutletCount int      `json:"outlet_count"`
	SocketType  string   `json:"socket_type"`
	SizeU       int      `json:"size_u"`
	MountMode   *string  `json:"mount_mode"`
	UPosition   *float64 `json:"u_position"`
	PowerMode   string   `json:"power_mode"`
}

// HasPowerSupplies reports whether applying l needs a project to own them.
func (l TemplateLayout) HasPowerSupplies() bool {
	for _, f := range l.Floors {
		for _, r := range f.Rooms {
			for _, s := range r.RackSpaces {
				if s.Rack != nil && len(s.Rack.PowerSupplies) > 0 {
					return true
				}
			}
		}
	}
	return false
}

// DefaultTemplate is the seeded layout: a rectangular building on 2 floors,
// on the first one room holding a stock-area, 2 tables and 4 rack-spaces in a
// line, each with a 42U 4-posts rack and a 0U power-supply on its frame.
func DefaultTemplate() BuildingTemplate {
	rect := func(x, y, w, h float64) []Point {
		return []Point{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
	}
	mm := func(v float64) *float64 { return &v }
	zeroU := Mount0U
	room := TemplateRoom{
		Name:       "Room 1",
		Corners:    rect(1000, 1000, 10000, 5000),
		StockAreas: []TemplateShape{{"Stock 1", rect(6000, 500, 2000, 1500)}},
		Tables:     []TemplateShape{{"Table 1", rect(500, 3000, 1600, 800)}, {"Table 2", rect(2500, 3000, 1600, 800)}},
	}
	for i := range 4 {
		n := fmt.Sprint(i + 1)
		room.RackSpaces = append(room.RackSpaces, TemplateRackSpace{
			Name:     "RS " + n,
			Position: Position{X: mm(1000 + 800*float64(i)), Y: mm(1200)},
			Rack: &TemplateRack{Name: "Rack " + n, Height: 42, Shape: "4-posts", PowerSupplies: []TemplatePowerSupply{{
				Name: "PDU " + n, OutletCount: 8, SocketType: SocketTypes[0], SizeU: 1, MountMode: &zeroU, PowerMode: PowerSingle,
			}}},
		})
	}
	return BuildingTemplate{Name: DefaultTemplateName, Layout: TemplateLayout{
		Walls:  append(rect(500, 500, 11000, 6000), Point{500, 500}),
		Floors: []TemplateFloor{{Name: "Floor 1", Rooms: []TemplateRoom{room}}, {Name: "Floor 2"}},
	}}
}

// SeedTemplates stores DefaultTemplate when there is no template at all, so
// a fresh install has one to start from (and again whenever every template
// has been deleted). It reports whether it seeded.
func SeedTemplates(tx *gorm.DB) (bool, error) {
	seeded := false
	err := tx.Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&BuildingTemplate{}).Count(&n).Error; err != nil || n > 0 {
			return err
		}
		t := DefaultTemplate()
		seeded = true
		return tx.Create(&t).Error
	})
	return seeded && err == nil, err
}
