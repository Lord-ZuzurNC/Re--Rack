package models

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"gorm.io/gorm"
)

// Ownership and tags (DESIGN §3-4). An item is owned by the project set on it,
// else by the first one set up its container chain, else by none. Besides that
// one owner it carries any number of free-form tags: a shared tag (no "::",
// e.g. "internal") or a non-owning relation tag "<project tag>::vm" (server
// only) or "<project tag>::srv" (rack only).

// Owner is an item's effective project. Inherited is false when the project is
// set on the item itself, true when it comes from container From/FromID.
type Owner struct {
	ProjectID uint `json:"project_id"`
	Inherited bool `json:"inherited"`
	From      Kind `json:"from_kind"`
	FromID    uint `json:"from_id"`
}

// link is one row of a containment chain: its explicit project and its
// container, parent "" at the top (a building).
type link struct {
	project  *uint
	parent   Kind
	parentID uint
}

// resolveOwner walks up from (k, id) to the first row with a project set. nil
// means the whole chain is unowned. A kind never sits in a container of its
// own kind, so the owner is inherited exactly when it was found on another kind.
func resolveOwner(k Kind, id uint, load func(Kind, uint) (link, error)) (*Owner, error) {
	at, atID := k, id
	for {
		l, err := load(at, atID)
		if err != nil {
			return nil, err
		}
		if l.project != nil {
			return &Owner{ProjectID: *l.project, Inherited: at != k, From: at, FromID: atID}, nil
		}
		if l.parent == "" {
			return nil, nil
		}
		at, atID = l.parent, l.parentID
	}
}

// owned is an entity that can carry a project: every one embedding Base.
type owned interface {
	Model
	base() *Base
}

func (b *Base) base() *Base { return b }

func linkOf(m owned) link {
	l := link{project: m.base().ProjectID}
	if c, ok := m.(Child); ok {
		l.parent, l.parentID = c.ParentRef()
	}
	return l
}

// Tagged holds an entity's tags. On write, nil leaves the stored tags as they
// are and a list (empty included) replaces them; on read it is always a list.
type Tagged struct {
	Tags []string `gorm:"-" json:"tags"`
}

func (t *Tagged) tagList() *[]string { return &t.Tags }

type tagged interface {
	Model
	tagList() *[]string
}

// Tag is one tag on one item. The primary key makes adding a tag twice a no-op.
type Tag struct {
	Kind   Kind   `gorm:"primaryKey" json:"kind"`
	ItemID uint   `gorm:"primaryKey" json:"item_id"`
	Tag    string `gorm:"primaryKey;index" json:"tag"`
}

// relations maps each relation suffix to the one kind it may sit on.
var relations = map[string]Kind{"vm": KindServer, "srv": KindRack}

// CheckTag reports whether tag may sit on an item of kind k. isProject says
// whether a project has the given tag; it is only called for a relation tag.
func CheckTag(k Kind, tag string, isProject func(string) (bool, error)) error {
	if strings.TrimSpace(tag) == "" {
		return invalid("a tag cannot be blank")
	}
	prefix, suffix, ok := strings.Cut(tag, "::")
	if !ok {
		return nil
	}
	want, known := relations[suffix]
	if !known {
		return invalid("tag %q: unknown relation %q, allowed: \"vm\" (server), \"srv\" (rack)", tag, suffix)
	}
	if k != want {
		return invalid("tag %q: a ::%s relation goes on a %s, not a %s", tag, suffix, want, k)
	}
	found, err := isProject(prefix)
	if err != nil {
		return err
	}
	if !found {
		return invalid("tag %q: no project has the tag %q", tag, prefix)
	}
	return nil
}

// ValidateRefs checks m's references to projects: its explicit project must
// exist, and its tags (when being replaced) must pass CheckTag. It sorts and
// dedupes the tags in place.
func ValidateRefs(tx *gorm.DB, m Model) error {
	var errs []error
	if o, ok := m.(owned); ok && o.base().ProjectID != nil {
		id := *o.base().ProjectID
		n, err := count(tx.Model(&Project{}).Where("id = ?", id))
		if err != nil {
			return err
		}
		if n == 0 {
			errs = append(errs, invalid("project %d does not exist", id))
		}
	}
	if t, ok := m.(tagged); ok && *t.tagList() != nil {
		tags := *t.tagList()
		slices.Sort(tags)
		tags = slices.Compact(tags) // stays non-nil: an empty list still clears
		*t.tagList() = tags
		isProject := func(tag string) (bool, error) {
			n, err := count(tx.Model(&Project{}).Where("tag = ?", tag))
			return n > 0, err
		}
		for _, tag := range tags {
			errs = append(errs, CheckTag(m.Kind(), tag, isProject))
		}
	}
	return errors.Join(errs...)
}

// AddedTags lists the tags in m's list that it does not carry yet: all of them
// for a new m, none when the list is nil (tags left as they are).
func AddedTags(tx *gorm.DB, m Model) ([]string, error) {
	t, ok := m.(tagged)
	if !ok || *t.tagList() == nil {
		return nil, nil
	}
	var had []string
	err := tx.Model(&Tag{}).Where("kind = ? AND item_id = ?", m.Kind(), m.GetID()).Pluck("tag", &had).Error
	var added []string
	for _, tag := range *t.tagList() {
		if !slices.Contains(had, tag) {
			added = append(added, tag)
		}
	}
	return added, err
}

// WriteTags replaces m's stored tags with its list, already validated by
// ValidateRefs. A nil list leaves them as they are.
func WriteTags(tx *gorm.DB, m Model) error {
	t, ok := m.(tagged)
	if !ok || *t.tagList() == nil {
		return nil
	}
	if err := DeleteTags(tx, m.Kind(), m.GetID()); err != nil {
		return err
	}
	rows := make([]Tag, len(*t.tagList()))
	for i, tag := range *t.tagList() {
		rows[i] = Tag{m.Kind(), m.GetID(), tag}
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.Create(&rows).Error
}

// DeleteTags drops every tag of item (k, id), once the item is deleted.
func DeleteTags(tx *gorm.DB, k Kind, id uint) error {
	return tx.Where("kind = ? AND item_id = ?", k, id).Delete(&Tag{}).Error
}

// Annotate fills the read-only fields of ms, all of one kind: their stored
// tags and, for an owned kind, their effective project. Containers shared by
// several of ms are loaded once.
func Annotate(tx *gorm.DB, ms ...Model) error {
	if len(ms) == 0 {
		return nil
	}
	if _, ok := ms[0].(tagged); ok {
		if err := loadTags(tx, ms); err != nil {
			return err
		}
	}
	if _, ok := ms[0].(owned); !ok {
		return nil
	}
	type ref struct {
		k  Kind
		id uint
	}
	seen := map[ref]link{}
	load := func(k Kind, id uint) (link, error) {
		if l, ok := seen[ref{k, id}]; ok {
			return l, nil
		}
		m := reflect.New(reflect.TypeOf(proto(k)).Elem()).Interface().(owned)
		if err := tx.First(m, id).Error; err != nil {
			return link{}, err
		}
		seen[ref{k, id}] = linkOf(m)
		return seen[ref{k, id}], nil
	}
	for _, m := range ms {
		o := m.(owned)
		seen[ref{m.Kind(), m.GetID()}] = linkOf(o)
		owner, err := resolveOwner(m.Kind(), m.GetID(), load)
		if err != nil {
			return err
		}
		o.base().EffectiveProject = owner
	}
	return nil
}

// ProjectOf is m's effective project, 0 when it has none or cannot have one.
func ProjectOf(tx *gorm.DB, m Model) (uint, error) {
	o, ok := m.(owned)
	if !ok {
		return 0, nil
	}
	if err := Annotate(tx, m); err != nil {
		return 0, err
	}
	if p := o.base().EffectiveProject; p != nil {
		return p.ProjectID, nil
	}
	return 0, nil
}

func loadTags(tx *gorm.DB, ms []Model) error {
	byID := map[uint]*[]string{}
	for _, m := range ms {
		list := m.(tagged).tagList()
		*list = []string{}
		byID[m.GetID()] = list
	}
	var rows []Tag
	err := tx.Where("kind = ? AND item_id IN ?", ms[0].Kind(), slices.Collect(maps.Keys(byID))).Order("tag").Find(&rows).Error
	for _, r := range rows {
		*byID[r.ItemID] = append(*byID[r.ItemID], r.Tag)
	}
	return err
}

// Check refuses a rename that changes the tag of a project that relation tags
// still point to: they would silently point to nothing.
func (p *Project) Check(tx *gorm.DB) error {
	if p.ID == 0 {
		return nil
	}
	var old Project
	if err := tx.First(&old, p.ID).Error; err != nil {
		return err
	}
	if TagOf(p.ProjectName) == old.Tag {
		return nil
	}
	return relationsTo(tx, p.ID, old.Tag)
}

// BeforeDelete refuses deleting a project still explicitly referenced: set as
// the project of any item, or named by a relation tag. Items that only inherit
// it do not count: they simply resolve to the next owner up, or none.
func (p *Project) BeforeDelete(tx *gorm.DB) error {
	for _, m := range All {
		if _, ok := m.(owned); !ok {
			continue
		}
		n, err := count(tx.Model(m).Where("project_id = ?", p.ID))
		if err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("%w: project %d is still set on %d %s(s)", ErrConflict, p.ID, n, m.(Model).Kind())
		}
	}
	return relationsTo(tx, p.ID, p.Tag)
}

func relationsTo(tx *gorm.DB, id uint, tag string) error {
	n, err := count(tx.Model(&Tag{}).Where("tag IN ?", []string{tag + "::vm", tag + "::srv"}))
	if err == nil && n > 0 {
		err = fmt.Errorf("%w: project %d is still named by %d relation tag(s) %s::vm/::srv", ErrConflict, id, n, tag)
	}
	return err
}

func count(q *gorm.DB) (int64, error) {
	var n int64
	err := q.Count(&n).Error
	return n, err
}
