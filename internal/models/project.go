package models

import (
	"errors"
	"strings"
	"unicode"

	"gorm.io/gorm"
)

const KindProject Kind = "project"

// Colors are the colors a project may pick (DESIGN §10), exact lowercase names. Black,
// white and grey are not among them: grey marks an object with no project.
var Colors = []string{"red", "yellow", "orange", "light-blue", "dark-blue", "light-green", "dark-green", "purple", "pink", "brown"}

// Project is the owning entity (DESIGN §2). Its Tag is the client's when it sends
// one, else derived from ProjectName, on every save: either way normalized by TagOf, so a
// project tag never holds whitespace.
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
		oneOf("color", p.Color, Colors), p.checkTag())
}

// checkTag refuses a tag that would read as a relation tag "<project tag>::<suffix>".
func (p *Project) checkTag() error {
	if strings.Contains(p.tag(), "::") {
		return invalid("project tag %q cannot contain \"::\"", p.tag())
	}
	return nil
}

// tag is the tag p saves with: its own when set, else its name's, through TagOf.
func (p *Project) tag() string {
	if strings.TrimSpace(p.Tag) != "" {
		return TagOf(p.Tag)
	}
	return TagOf(p.ProjectName)
}

// BeforeSave writes the tag p saves with, on create and update.
func (p *Project) BeforeSave(*gorm.DB) error {
	p.Tag = p.tag()
	return nil
}

// TagOf derives a project tag: the trimmed, lowercase name with every whitespace
// character (space, tab, no-break space...) turned into "_".
func TagOf(projectName string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return '_'
		}
		return r
	}, strings.ToLower(strings.TrimSpace(projectName)))
}
