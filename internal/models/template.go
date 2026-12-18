package models

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
)

// KindBuildingTemplate names a saved building layout (SPEC §15).
const KindBuildingTemplate Kind = "building-template"

// DefaultTemplateName is the template seeded on a fresh install.
const DefaultTemplateName = "Default test building"

// BuildingTemplate is a reusable building layout (SPEC §15). It is no
// container and owns nothing: applying it creates a new building from Layout.
// Seeded marks the one SeedTemplates stores, which can never be deleted, so
// there is always a template to fall back to. It is the server's: see Check.
// CreatedBy is the email of the account that saved it, kept as text so the
// template outlives the account (as Report's); "" on the seeded one, which no
// account created. CreatedBy and CreatedAt are the server's too.
type BuildingTemplate struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	Name      string         `gorm:"not null;uniqueIndex" json:"name"`
	Layout    TemplateLayout `gorm:"type:jsonb;serializer:json" json:"layout"`
	Seeded    bool           `gorm:"not null;default:false" json:"seeded"`
	CreatedBy string         `gorm:"not null;default:''" json:"created_by"`
	CreatedAt time.Time      `json:"created_at"`
	// CreatedByName is read-only: the creator's display name, or its email
	// when it has none or no longer exists (see Annotate).
	CreatedByName string `gorm:"-" json:"created_by_name"`
}

func (*BuildingTemplate) Kind() Kind      { return KindBuildingTemplate }
func (t *BuildingTemplate) GetID() uint   { return t.ID }
func (t *BuildingTemplate) SetID(id uint) { t.ID = id }

// Validate requires a name. The handler checks the layout with the same
// rules when saving and applying the template.
func (t *BuildingTemplate) Validate() error {
	t.Name = strings.TrimSpace(t.Name)
	if utf8.RuneCountInString(t.Name) > 80 {
		return invalid("template name must be at most 80 characters")
	}
	return required("name", t.Name)
}

// Check keeps Seeded, CreatedBy and CreatedAt the server's whatever a client
// sends: a new template is never the seeded one and is stamped on creation (the
// handler sets CreatedBy), an update keeps the stored values.
func (t *BuildingTemplate) Check(tx *gorm.DB) error {
	if t.ID == 0 {
		t.Seeded, t.CreatedBy, t.CreatedAt = false, "", time.Time{}
		return nil
	}
	var old BuildingTemplate
	err := tx.Select("seeded", "created_by", "created_at").First(&old, t.ID).Error
	t.Seeded, t.CreatedBy, t.CreatedAt = old.Seeded, old.CreatedBy, old.CreatedAt
	return err
}

// nameCreators sets each template's CreatedByName: its creator's Label, or
// the stored email when the account is gone.
func nameCreators(tx *gorm.DB, ms []Model) error {
	emails := make([]string, len(ms))
	for i, m := range ms {
		emails[i] = m.(*BuildingTemplate).CreatedBy
	}
	names, err := Labels(tx, emails...)
	for _, m := range ms {
		t := m.(*BuildingTemplate)
		t.CreatedByName = names[t.CreatedBy]
	}
	return err
}

// Labels names each of emails as the app does: its account's Label, or the
// email itself when no account has it (any more).
func Labels(tx *gorm.DB, emails ...string) (map[string]string, error) {
	names := make(map[string]string, len(emails))
	for _, e := range emails {
		names[e] = e
	}
	for batch := range slices.Chunk(slices.Collect(maps.Keys(names)), QueryBatchSize) {
		var accounts []Account
		if err := tx.Where("email IN ?", batch).Find(&accounts).Error; err != nil {
			return names, err
		}
		for _, a := range accounts {
			names[a.Email] = a.Label()
		}
	}
	return names, nil
}

// BeforeDelete refuses deleting the seeded template.
func (t *BuildingTemplate) BeforeDelete(*gorm.DB) error {
	if t.Seeded {
		return fmt.Errorf("%w: building-template %d is the seeded default, kept so there is always one to fall back to", ErrConflict, t.ID)
	}
	return nil
}

// TemplateLayout is what a template captures, in the coordinate frames of
// SPEC §6: walls and room corners on the building plan, everything in a
// room relative to the room's origin. Racks and power-supplies carry no owner:
// both are tagged internal when the template is applied.
type TemplateLayout struct {
	Walls  []Point         `json:"walls"`
	Floors []TemplateFloor `json:"floors"`
}

// TemplateFloor.StockAreas are those on the floor outside any room, their
// corners on the building plan.
type TemplateFloor struct {
	Name       string          `json:"name"`
	StockAreas []TemplateShape `json:"stock_areas"`
	Rooms      []TemplateRoom  `json:"rooms"`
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

// TemplatePowerSupply is a power-supply mounted in the rack (SPEC §7), not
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

// SeedTemplates stores DefaultTemplate, flagged Seeded, when no template is
// flagged so: on a fresh install, and on one from before the flag whose
// default was deleted since. It reports whether it seeded. On an install from
// before the flag that still has its default, it flags that one instead, the
// one time the name is trusted to find it.
func SeedTemplates(tx *gorm.DB) (bool, error) {
	seeded := false
	err := tx.Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&BuildingTemplate{}).Where("seeded").Count(&n).Error; err != nil || n > 0 {
			return err
		}
		flag := tx.Model(&BuildingTemplate{}).Where("name = ?", DefaultTemplateName).Update("seeded", true)
		if flag.Error != nil || flag.RowsAffected > 0 {
			return flag.Error
		}
		t := DefaultTemplate()
		t.Seeded, seeded = true, true
		return tx.Create(&t).Error
	})
	return seeded && err == nil, err
}
