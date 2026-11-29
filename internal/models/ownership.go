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
// one owner it carries any number of free-form tags: a shared tag (no "::"),
// the special TagInternal, or a non-owning relation tag "<project tag>::vm"
// (server only) or "<project tag>::srv" (rack only), each allowed only on an
// item tagged TagInternal.

// TagInternal marks a rack or server as shared infrastructure that no project
// owns: it excludes a project set on the item itself.
const TagInternal = "internal"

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

// Relation splits a relation tag "<project tag>::<suffix>" into the project
// tag it names; ok is false for a tag with no "::".
func Relation(tag string) (project string, ok bool) {
	project, _, ok = strings.Cut(tag, "::")
	return project, ok
}

// ProjectByTag is the id of the project whose tag is tag, 0 when none is.
func ProjectByTag(tx *gorm.DB, tag string) (uint, error) {
	var ids []uint
	err := tx.Model(&Project{}).Where("tag = ?", tag).Limit(1).Pluck("id", &ids).Error
	if len(ids) == 0 {
		return 0, err
	}
	return ids[0], err
}

// CheckTags reports whether tags may sit together on an item of kind k whose
// own project is project (nil: none). TagInternal goes on a rack or a server
// with no project of its own; a relation tag needs a known suffix, a project
// with its prefix as tag (isProject, only asked for a relation), TagInternal
// on the same item, and the one kind its suffix goes on.
func CheckTags(k Kind, project *uint, tags []string, isProject func(string) (bool, error)) error {
	internal := slices.Contains(tags, TagInternal)
	var errs []error
	if internal && k != KindRack && k != KindServer {
		errs = append(errs, invalid("tag %q goes on a rack or a server, not a %s", TagInternal, k))
	}
	if internal && project != nil {
		errs = append(errs, invalid("an item tagged %q belongs to no project: clear project %d or the tag first", TagInternal, *project))
	}
	for _, tag := range tags {
		if err := checkTag(k, tag, internal, isProject); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func checkTag(k Kind, tag string, internal bool, isProject func(string) (bool, error)) error {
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
	found, err := isProject(prefix)
	if err != nil {
		return err
	}
	if !found {
		return invalid("tag %q: no project has the tag %q", tag, prefix)
	}
	if !internal {
		return invalid("tag %q: a relation goes only on an item tagged %q", tag, TagInternal)
	}
	if k != want {
		return invalid("tag %q: a ::%s relation goes on a %s, not a %s", tag, suffix, want, k)
	}
	return nil
}

// ValidateRefs checks m's references to projects: its explicit project must
// exist, and its tags must pass CheckTags: the new list, sorted and deduped in
// place, or, when the list is left out but a project is set, the stored tags.
func ValidateRefs(tx *gorm.DB, m Model) error {
	var errs []error
	var project *uint
	if o, ok := m.(owned); ok && o.base().ProjectID != nil {
		project = o.base().ProjectID
		n, err := count(tx.Model(&Project{}).Where("id = ?", *project))
		if err != nil {
			return err
		}
		if n == 0 {
			errs = append(errs, invalid("project %d does not exist", *project))
		}
	}
	t, ok := m.(tagged)
	if !ok {
		return errors.Join(errs...)
	}
	tags := *t.tagList()
	if tags != nil {
		slices.Sort(tags)
		tags = slices.Compact(tags) // stays non-nil: an empty list still clears
		*t.tagList() = tags
	} else if project != nil {
		if err := tx.Model(&Tag{}).Where("kind = ? AND item_id = ?", m.Kind(), m.GetID()).Pluck("tag", &tags).Error; err != nil {
			return err
		}
	}
	isProject := func(tag string) (bool, error) {
		id, err := ProjectByTag(tx, tag)
		return id != 0, err
	}
	return errors.Join(append(errs, CheckTags(m.Kind(), project, tags, isProject))...)
}

// ChangedTags lists the tags m's list adds or drops against those it carries:
// all of them for a new m, none when the list is nil (tags left as they are).
func ChangedTags(tx *gorm.DB, m Model) ([]string, error) {
	t, ok := m.(tagged)
	if !ok || *t.tagList() == nil {
		return nil, nil
	}
	var had []string
	err := tx.Model(&Tag{}).Where("kind = ? AND item_id = ?", m.Kind(), m.GetID()).Pluck("tag", &had).Error
	var changed []string
	for _, tag := range *t.tagList() {
		if !slices.Contains(had, tag) {
			changed = append(changed, tag)
		}
	}
	for _, tag := range had {
		if !slices.Contains(*t.tagList(), tag) {
			changed = append(changed, tag)
		}
	}
	return changed, err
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
