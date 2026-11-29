package models

import (
	"errors"
	"strings"

	"gorm.io/gorm"
)

const KindProject Kind = "project"

// Colors are the colors a project may pick (DESIGN §10), exact lowercase names. Black,
// white and grey are not among them: grey marks an object with no project.
var Colors = []string{"red", "yellow", "orange", "light-blue", "dark-blue", "light-green", "dark-green", "purple", "pink", "brown"}

// Project is the owning entity (DESIGN §2). Tag is derived from ProjectName on
// every save; a client-supplied tag is ignored.
type Project struct {
	ID          uint   `gorm:"primaryKey" json:"id"`
	ProjectCode string `gorm:"not null" json:"project_code"`
	ProjectName string `gorm:"not null" json:"project_name"`
	Tag         string `gorm:"not null" json:"tag"`
	// The default only fills rows that predate the column; Validate requires a color.
	Color string `gorm:"not null;default:red" json:"color"`
	Tagged
}

func (*Project) Kind() Kind      { return KindProject }
func (p *Project) GetID() uint   { return p.ID }
func (p *Project) SetID(id uint) { p.ID = id }

func (p *Project) Validate() error {
	return errors.Join(required("project_code", p.ProjectCode), required("project_name", p.ProjectName),
		oneOf("color", p.Color, Colors))
}

// BeforeSave keeps Tag in sync with ProjectName on create and update.
func (p *Project) BeforeSave(*gorm.DB) error {
	p.Tag = TagOf(p.ProjectName)
	return nil
}

// TagOf derives a project tag: the lowercase name with spaces turned into "_".
func TagOf(projectName string) string {
	return strings.ReplaceAll(strings.ToLower(projectName), " ", "_")
}
