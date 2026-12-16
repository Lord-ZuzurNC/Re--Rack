package models

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"gorm.io/gorm"
)

const KindProject Kind = "project"

// Colors are the colors a project may pick (SPEC §10), exact lowercase names. Black,
// white and grey are not among them: grey marks an object with no project.
var Colors = []string{"red", "yellow", "orange", "light-blue", "dark-blue", "light-green", "dark-green", "purple", "pink", "brown"}

// Project is the owning entity (SPEC §2). Its Tag is the client's when it sends
// one, else derived from ProjectName, on every save: either way normalized by TagOf, so a
// project tag never holds whitespace.
type Project struct {
	ID          uint   `gorm:"primaryKey" json:"id"`
	ProjectCode string `gorm:"not null" json:"project_code"`
	ProjectName string `gorm:"not null" json:"project_name"`
	Tag         string `gorm:"not null" json:"tag"`
	// The default only fills rows that predate the column; Validate requires a color.
	Color  string `gorm:"not null;default:red" json:"color"`
	Closed bool   `gorm:"not null;default:false" json:"closed"`
	Tagged
	DeleteBlockers []ProjectDeleteBlocker `gorm:"-" json:"delete_blockers"`
}

func (*Project) Kind() Kind      { return KindProject }
func (p *Project) GetID() uint   { return p.ID }
func (p *Project) SetID(id uint) { p.ID = id }

func (p *Project) Validate() error {
	return errors.Join(required("project_code", p.ProjectCode), required("project_name", p.ProjectName),
		oneOf("color", p.Color, Colors), checkProjectTag(p.tag()))
}

func checkProjectTag(tag string) error {
	if tag == TagInternal {
		return invalid("project tag %q is reserved for items with no project", tag)
	}
	if strings.Contains(tag, "::") {
		return invalid("project tag %q cannot contain \"::\"", tag)
	}
	return nil
}

// tag is the tag p saves with on create: its own when set, else its name's,
// through TagOf. An update has its own rule, see BeforeSave.
func (p *Project) tag() string {
	if strings.TrimSpace(p.Tag) != "" {
		return TagOf(p.Tag)
	}
	return TagOf(p.ProjectName)
}

// BeforeSave writes the tag p saves with. On create: the client's when sent, else
// derived from the name. On update: a tag that still reads as the OLD name's own
// derivation (i.e. nothing ever overrode it) keeps tracking the name, so a rename
// alone still renames it (and the relation tags following it, see BeforeUpdate);
// anything else sent as `tag` is an explicit override and stays put across a later
// rename, same as a tag that was already a sticky override before this save.
func (p *Project) BeforeSave(tx *gorm.DB) error {
	if p.ID == 0 {
		p.Tag = p.tag()
	} else {
		var old Project
		if err := tx.Select("tag", "project_name").First(&old, p.ID).Error; err != nil {
			return err
		}
		switch {
		case strings.TrimSpace(p.Tag) == "":
			p.Tag = TagOf(p.ProjectName) // cleared, or not sent at all: (re)derive from the name
		case TagOf(p.Tag) != old.Tag:
			p.Tag = TagOf(p.Tag) // explicitly changed to something new: override, sticks from here on
		case old.Tag == TagOf(old.ProjectName):
			p.Tag = TagOf(p.ProjectName) // unchanged, and was already tracking the name: keep tracking it
		default:
			p.Tag = old.Tag // unchanged sticky override: a rename alone doesn't touch it
		}
	}
	if err := checkProjectTag(p.Tag); err != nil {
		return err
	}
	return p.checkUnique(tx)
}

// checkUnique refuses a project_code or tag already used by another project: either one
// merging into another's relation tags (BeforeUpdate) silently, or two projects sharing the
// code a report/UI treats as their identifier.
func (p *Project) checkUnique(tx *gorm.DB) error {
	var other Project
	err := tx.Select("project_code", "project_name", "tag").Where("(project_code = ? OR tag = ?) AND id != ?", p.ProjectCode, p.Tag, p.ID).First(&other).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if other.ProjectCode == p.ProjectCode {
		return fmt.Errorf("%w: project code %q is already used by project %q. Choose another code.", ErrConflict, p.ProjectCode, other.ProjectName)
	}
	return fmt.Errorf("%w: tag %q is already used by project %q. Choose another tag.", ErrConflict, p.Tag, other.ProjectName)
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
