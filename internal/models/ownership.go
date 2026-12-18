package models

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Ownership and tags (SPEC §3-4). Only an object (rack, server, equipment,
// non-rack-equipment, power-supply) embeds Owned: its project, mandatory except
// on an object tagged TagInternal, and the only inheritance there is,
// set once at creation: an object created in a rack, left without a project
// and not internal, gets the rack's; an update leaving it out keeps it. Besides that one owner an entity carries any
// number of free-form tags: a shared tag (no "::"), the special TagInternal,
// or a non-owning relation tag "<project tag>::vm" (server only) or
// "<project tag>::srv" (rack only), each allowed only on an item tagged
// TagInternal.

// TagInternal marks an object as shared infrastructure that no project
// owns: it excludes a project set on the item itself.
const TagInternal = "internal"

// Owned is the owning project of an object. Containers do not embed it: they
// have no project_id at all.
type Owned struct {
	ProjectID *uint    `gorm:"index" json:"project_id"`
	Project   *Project `json:"-"` // foreign key: refuses deleting a project still set here
}

func (o *Owned) owner() *Owned { return o }

// owned is an object: an entity that has a project.
type owned interface {
	Model
	owner() *Owned
}

// HasProjectColumn reports whether the model supports a project_id list filter.
func HasProjectColumn(m Model) bool {
	switch m.(type) {
	case owned, *ProjectMembership, *MilestoneEvent:
		return true
	default:
		return false
	}
}

// ProjectOf is m's project, 0 when it has none (an internal object)
// or cannot have one (a container).
func ProjectOf(m Model) uint {
	if o, ok := m.(owned); ok && o.owner().ProjectID != nil {
		return *o.owner().ProjectID
	}
	return 0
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

// RelationTag is the relation tag marking an item of kind k (a rack or a
// server) as used by the project tagged project: "<project>::srv" on a rack,
// "<project>::vm" on a server.
func RelationTag(k Kind, project string) string {
	for suffix, kind := range relations {
		if kind == k {
			return project + "::" + suffix
		}
	}
	panic("models: no relation goes on a " + string(k))
}

// AddRelation tags (k, id) with tag unless it already carries it. It is the
// only writer of a relation tag (SPEC §6: approving a request); the item is
// internal, which the caller has checked.
func AddRelation(tx *gorm.DB, k Kind, id uint, tag string) error {
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&Tag{k, id, tag}).Error
}

// DropRelation removes tag from (k, id), if there.
func DropRelation(tx *gorm.DB, k Kind, id uint, tag string) error {
	return tx.Where("kind = ? AND item_id = ? AND tag = ?", k, id, tag).Delete(&Tag{}).Error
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

// CheckTags reports whether tags may sit together on an entity of kind k
// whose own project is project (nil: none), and whether that project may be
// missing. TagInternal goes on any object with no project; any other object
// needs a project. A relation tag needs a known suffix, a project with
// its prefix as tag (isProject, only asked for a relation), TagInternal on the
// same item, and the one kind its suffix goes on.
func CheckTags(k Kind, project *uint, tags []string, isProject func(string) (bool, error)) error {
	internal := slices.Contains(tags, TagInternal)
	_, object := proto(k).(owned)
	var errs []error
	if internal && !object {
		errs = append(errs, invalid("tag %q goes on a rack, server, equipment, non-rack-equipment or power-supply, not a %s", TagInternal, k))
	}
	if internal && project != nil {
		errs = append(errs, invalid("an item tagged %q belongs to no project: clear project %d or the tag first", TagInternal, *project))
	}
	if object && project == nil && !internal {
		errs = append(errs, invalid("a %s needs a project_id, or the tag %q", k, TagInternal))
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
	if strings.ContainsFunc(tag, unicode.IsSpace) {
		return invalid("tag %q: a space separates tags, it cannot sit inside one", tag)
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

// ValidateRefs checks m's references to projects. Its tag list is sorted and
// deduped in place; left out on an object, the stored tags stand in for it.
// A new object mounted in a rack with no project and not internal gets the
// rack's first (SPEC §3), then its project must exist and its tags pass
// CheckTags.
func ValidateRefs(tx *gorm.DB, m Model) error {
	t, ok := m.(tagged)
	if !ok {
		return nil
	}
	tags := *t.tagList()
	o, object := m.(owned)
	if tags != nil {
		slices.Sort(tags)
		tags = slices.Compact(tags) // stays non-nil: an empty list still clears
		*t.tagList() = tags
	} else if object {
		if err := tx.Model(&Tag{}).Where("kind = ? AND item_id = ?", m.Kind(), m.GetID()).Pluck("tag", &tags).Error; err != nil {
			return err
		}
	}
	var errs []error
	var project *uint
	if object {
		if err := inheritRack(tx, m, o.owner(), tags); err != nil {
			return err
		}
		if project = o.owner().ProjectID; project != nil {
			n, err := count(tx.Model(&Project{}).Where("id = ?", *project))
			if err != nil {
				return err
			}
			if n == 0 {
				errs = append(errs, invalid("project %d does not exist", *project))
			}
		}
	}
	isProject := func(tag string) (bool, error) {
		id, err := ProjectByTag(tx, tag)
		return id != 0, err
	}
	return errors.Join(append(errs, CheckTags(m.Kind(), project, tags, isProject))...)
}

// inheritRack sets o, the project of m, to that of the rack m is mounted in,
// when m is new (no id yet), has none and is not tagged internal: an update
// never inherits (see KeepProject). The rack exists: ValidateParent ran first.
func inheritRack(tx *gorm.DB, m Model, o *Owned, tags []string) error {
	k, id := m.(Child).ParentRef()
	if m.GetID() != 0 || o.ProjectID != nil || k != KindRack || slices.Contains(tags, TagInternal) {
		return nil
	}
	var rack Rack
	err := tx.First(&rack, id).Error
	o.ProjectID = rack.ProjectID
	return err
}

// KeepProject gives m, an update of old whose body left project_id out, old's
// project back, as for any field an update leaves alone. A move to another
// container left without one is no omission but a clear, validated as such.
func KeepProject(old, m Model) {
	o, ok := m.(owned)
	if !ok {
		return
	}
	k, id := m.(Child).ParentRef()
	if ok, oid := old.(Child).ParentRef(); ok == k && oid == id {
		o.owner().ProjectID = old.(owned).owner().ProjectID
	}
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
	return tx.CreateInBatches(&rows, QueryBatchSize).Error
}

// DeleteTags drops every tag of item (k, id), once the item is deleted.
func DeleteTags(tx *gorm.DB, k Kind, id uint) error {
	return tx.Where("kind = ? AND item_id = ?", k, id).Delete(&Tag{}).Error
}

// Annotate fills the read-only fields of ms, all of one kind: tags and, on a
// power-socket or power-supply, the power warnings; on a building-template, its
// creator's name.
func Annotate(tx *gorm.DB, ms ...Model) error {
	if len(ms) == 0 {
		return nil
	}
	if _, ok := ms[0].(*BuildingTemplate); ok {
		return nameCreators(tx, ms)
	}
	if _, ok := ms[0].(tagged); !ok {
		return nil
	}
	return errors.Join(loadTags(tx, ms), annotatePower(tx, ms))
}

func loadTags(tx *gorm.DB, ms []Model) error {
	byID := map[uint]*[]string{}
	for _, m := range ms {
		list := m.(tagged).tagList()
		*list = []string{}
		byID[m.GetID()] = list
	}
	for ids := range slices.Chunk(slices.Collect(maps.Keys(byID)), QueryBatchSize) {
		var rows []Tag
		if err := tx.Where("kind = ? AND item_id IN ?", ms[0].Kind(), ids).Order("tag").Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			*byID[row.ItemID] = append(*byID[row.ItemID], row.Tag)
		}
	}
	return nil
}

// BeforeUpdate renames the relation tags naming p when its tag (resolved by
// BeforeSave, which runs first) changed: they are written by the system, never by
// hand (SPEC §4), so nothing else would keep them pointing at it.
func (p *Project) BeforeUpdate(tx *gorm.DB) error {
	var old Project
	if err := tx.Select("tag").First(&old, p.ID).Error; err != nil {
		return err
	}
	tag := p.Tag
	if tag == old.Tag {
		return nil
	}
	for suffix := range relations {
		if err := tx.Model(&Tag{}).Where("tag = ?", old.Tag+"::"+suffix).Update("tag", tag+"::"+suffix).Error; err != nil {
			return err
		}
	}
	return nil
}

type ProjectDeleteBlocker struct {
	Kind  Kind  `json:"kind"`
	Count int64 `json:"count"`
}

// LoadProjectDeleteBlockers batches each reference type across the project list.
// The delete hook uses the same queries as preflight.
func LoadProjectDeleteBlockers(tx *gorm.DB, projects ...*Project) error {
	if len(projects) == 0 {
		return nil
	}
	byID := make(map[uint]*Project, len(projects))
	for _, p := range projects {
		p.DeleteBlockers = []ProjectDeleteBlocker{}
		byID[p.ID] = p
	}
	ids := slices.Collect(maps.Keys(byID))
	type reference struct {
		kind  Kind
		model any
	}
	var refs []reference
	for _, m := range All {
		if object, ok := m.(owned); ok {
			refs = append(refs, reference{object.Kind(), object})
		}
	}
	refs = append(refs, reference{KindProjectMembership, &ProjectMembership{}}, reference{KindMilestoneEvent, &MilestoneEvent{}},
		reference{KindRequest, &Request{}}, reference{"report", &Report{}}, reference{KindScheduledReport, &ScheduledReport{}})
	for _, ref := range refs {
		for ids := range slices.Chunk(ids, QueryBatchSize) {
			var rows []struct {
				ProjectID uint
				Count     int64
			}
			if err := tx.Model(ref.model).Where("project_id IN ?", ids).
				Select("project_id, COUNT(*) AS count").Group("project_id").Scan(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				p := byID[row.ProjectID]
				p.DeleteBlockers = append(p.DeleteBlockers, ProjectDeleteBlocker{Kind: ref.kind, Count: row.Count})
			}
		}
	}
	return nil
}

type ProjectDeleteConflict struct {
	Project *Project
}

func (e *ProjectDeleteConflict) Error() string {
	names := make([]string, len(e.Project.DeleteBlockers))
	for i, b := range e.Project.DeleteBlockers {
		kind := string(b.Kind)
		switch b.Kind {
		case KindProjectMembership, KindMilestoneEvent, KindScheduledReport:
			kind = strings.ReplaceAll(kind, "-", " ")
		}
		names[i] = Plural(b.Count, kind)
	}
	return fmt.Sprintf("%s: project %q is still set on %s. Remove or reassign these references first", ErrConflict, e.Project.ProjectName, strings.Join(names, ", "))
}

func (*ProjectDeleteConflict) Unwrap() error { return ErrConflict }

// BeforeDelete refuses deleting a project with blockers. Relation tags naming
// it are removed by AfterDelete.
func (p *Project) BeforeDelete(tx *gorm.DB) error {
	if err := LoadProjectDeleteBlockers(tx, p); err != nil {
		return err
	}
	if len(p.DeleteBlockers) > 0 {
		return &ProjectDeleteConflict{Project: p}
	}
	return nil
}

// AfterDelete drops the alert history still naming the project, alerts of an
// object or event since moved to another project (SPEC §1), and the
// relation tags naming it.
func (p *Project) AfterDelete(tx *gorm.DB) error {
	return errors.Join(tx.Where("project_id = ?", p.ID).Delete(&FiredAlert{}).Error,
		tx.Where("tag IN ?", []string{p.Tag + "::vm", p.Tag + "::srv"}).Delete(&Tag{}).Error)
}

func count(q *gorm.DB) (int64, error) {
	var n int64
	err := q.Count(&n).Error
	return n, err
}

// TagUse is how many items of one kind carry a tag.
type TagUse struct {
	Tag   string `json:"tag"`
	Kind  Kind   `json:"kind"`
	Count int64  `json:"count"`
}

// TagUses lists every stored tag, per kind of item carrying it, by tag.
func TagUses(tx *gorm.DB) ([]TagUse, error) {
	uses := []TagUse{}
	return uses, tx.Model(&Tag{}).Select("tag, kind, COUNT(*) AS count").Group("tag, kind").Order("tag, kind").Scan(&uses).Error
}

// TagMatches counts objects that pass the tag filter. UNION deduplicates
// direct, project and relation matches for the same object and tag.
func TagMatches(tx *gorm.DB) ([]TagUse, error) {
	var queries []string
	var objects []any
	for _, model := range All {
		if object, ok := model.(owned); ok {
			queries = append(queries, "?")
			objects = append(objects, tx.Model(object).Select("CAST(? AS text) AS kind, id, project_id", string(object.Kind())))
		}
	}
	matches := []TagUse{}
	err := tx.Raw(`
		WITH objects AS (`+strings.Join(queries, " UNION ALL ")+`),
		object_tags AS (
			SELECT t.tag, o.kind, o.id
			FROM objects o JOIN tags t ON t.kind = o.kind AND t.item_id = o.id
			UNION
			SELECT p.tag, o.kind, o.id
			FROM objects o JOIN projects p ON p.id = o.project_id
			UNION
			SELECT t.tag, o.kind, o.id
			FROM objects o JOIN tags t ON t.kind = 'project' AND t.item_id = o.project_id
			UNION
			SELECT p.tag, o.kind, o.id
			FROM objects o JOIN tags t ON t.kind = o.kind AND t.item_id = o.id
			JOIN projects p ON t.tag = p.tag ||
				CASE o.kind WHEN 'rack' THEN '::srv' WHEN 'server' THEN '::vm' END
		)
		SELECT tag, kind, COUNT(*) AS count FROM object_tags GROUP BY tag, kind ORDER BY tag, kind
	`, objects...).Scan(&matches).Error
	return matches, err
}

// TagChanges counts replacements and duplicate removals.
type TagChanges struct {
	Renamed int64 `json:"renamed"`
	Merged  int64 `json:"merged"`
}

// TagRename is what renaming tag From to To does: Renamed items get To in
// its place, Merged ones already carry To and just lose From.
type TagRename struct {
	From string `json:"from"`
	To   string `json:"to"`
	TagChanges
	ByKind         map[Kind]TagChanges `json:"by_kind"`
	Items          []TagChangeItem     `json:"items"`
	ClosedProjects []string            `json:"closed_projects,omitempty"`
}

// TagChangeItem identifies an item carrying the source tag.
type TagChangeItem struct {
	Kind      Kind   `json:"kind"`
	ID        uint   `json:"item_id"`
	Name      string `json:"name"`
	projectID uint
}

func tagChangeItems(tx *gorm.DB, tag string) ([]TagChangeItem, error) {
	var tags []Tag
	if err := tx.Where("tag = ?", tag).Order("kind, item_id").Find(&tags).Error; err != nil {
		return nil, err
	}
	items := make([]TagChangeItem, 0, len(tags))
	for batch := range slices.Chunk(tags, 500) {
		idsByKind := make(map[Kind][]uint)
		for _, row := range batch {
			idsByKind[row.Kind] = append(idsByKind[row.Kind], row.ItemID)
		}
		details := make(map[Tag]TagChangeItem)
		for kind, ids := range idsByKind {
			column := "name"
			model := New(kind)
			projectColumn := "NULL"
			if kind == KindProject {
				column, projectColumn = "project_name", "id"
			} else if _, ok := model.(owned); ok {
				projectColumn = "project_id"
			}
			var rows []struct {
				ID        uint
				Name      string
				ProjectID uint
			}
			if err := tx.Model(model).Select("id", column+" AS name", projectColumn+" AS project_id").Where("id IN ?", ids).Scan(&rows).Error; err != nil {
				return nil, err
			}
			for _, row := range rows {
				details[Tag{Kind: kind, ItemID: row.ID, Tag: tag}] = TagChangeItem{Name: row.Name, projectID: row.ProjectID}
			}
		}
		for _, row := range batch {
			item := details[row]
			item.Kind, item.ID = row.Kind, row.ItemID
			items = append(items, item)
		}
	}
	return items, nil
}

// tagChangeBlocks names affected closed projects. On apply the project locks
// keep a concurrent close from finishing before the tag change commits.
func tagChangeBlocks(tx *gorm.DB, items []TagChangeItem, apply bool) ([]string, error) {
	var ids []uint
	for _, item := range items {
		if item.projectID != 0 {
			ids = append(ids, item.projectID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	q := tx.Select("id", "project_name", "closed").Order("id")
	if apply {
		q = q.Clauses(clause.Locking{Strength: "SHARE"})
	}
	var closed []string
	for ids := range slices.Chunk(slices.Compact(slices.Sorted(slices.Values(ids))), QueryBatchSize) {
		var projects []Project
		if err := q.Find(&projects, ids).Error; err != nil {
			return nil, err
		}
		for _, p := range projects {
			if p.Closed {
				closed = append(closed, p.ProjectName)
			}
		}
	}
	if apply && len(closed) > 0 {
		var messages []string
		for _, name := range closed {
			messages = append(messages, fmt.Sprintf("project %q is closed", name))
		}
		return closed, fmt.Errorf("%w: %s. Reopen before making changes", ErrConflict, strings.Join(messages, ", "))
	}
	return closed, nil
}

// freeTag refuses a tag that is not a free word: blank, holding a space or
// "::" (a relation, written by approval), TagInternal (an admin's flag), or
// a project's tag (renamed with its project).
func freeTag(tx *gorm.DB, field, tag string) error {
	switch {
	case strings.TrimSpace(tag) == "":
		return invalid("%s is required", field)
	case strings.ContainsFunc(tag, unicode.IsSpace):
		return invalid("%s %q: a tag holds no space", field, tag)
	case strings.Contains(tag, "::"):
		return invalid("%s %q is a relation tag: approving a request writes those", field, tag)
	case tag == TagInternal:
		return invalid("%s %q marks items of no project: it is not renamed", field, tag)
	}
	p, err := ProjectByTag(tx, tag)
	if err != nil {
		return err
	}
	if p != 0 {
		return invalid("%s %q is a project's tag: rename the project instead", field, tag)
	}
	return nil
}

// MaxTagLength bounds a tag name written by a rename (SPEC §4).
const MaxTagLength = 64

// newTagName refuses a rename target that an existing name already takes
// whatever its case: TagInternal, a project's tag, or another stored tag
// (from itself may change case). A comma separates tags in a tag field, so
// none sits inside one, and the name holds MaxTagLength characters at most.
func newTagName(tx *gorm.DB, from, to string) error {
	if strings.Contains(to, ",") {
		return invalid("Target name %q: a comma separates tags, it cannot sit inside one", to)
	}
	if n := utf8.RuneCountInString(to); n > MaxTagLength {
		return invalid("Target name is %d characters long: a tag holds %d at most", n, MaxTagLength)
	}
	lower := strings.ToLower(to)
	if lower == TagInternal {
		return invalid("Target name %q: %q marks items of no project, whatever its case", to, TagInternal)
	}
	var owner []string
	if err := tx.Model(&Project{}).Where("tag = ?", lower).Limit(1).Pluck("project_name", &owner).Error; err != nil {
		return err
	}
	if len(owner) > 0 {
		return invalid("Target name %q: %q is the project tag of %s", to, lower, owner[0])
	}
	var taken []string
	if err := tx.Model(&Tag{}).Where("LOWER(tag) = ? AND tag <> ?", lower, from).Limit(1).Pluck("tag", &taken).Error; err != nil {
		return err
	}
	if len(taken) > 0 {
		return fmt.Errorf("%w: target tag %q already exists; choose Merge into", ErrConflict, taken[0])
	}
	return nil
}

// TagRemoval is what removing a free tag does: Removed items lose it.
type TagRemoval struct {
	Tag            string          `json:"tag"`
	Removed        int64           `json:"removed"`
	ByKind         map[Kind]int64  `json:"by_kind"`
	Items          []TagChangeItem `json:"items"`
	ClosedProjects []string        `json:"closed_projects,omitempty"`
}

// RemoveTag drops the free tag from every item carrying it, or, with apply
// false, only lists them. An apply states how many items its preview showed
// (expected): eligibility and the affected set are read again here, in the
// caller's transaction, and a set that changed since is refused, untouched.
func RemoveTag(tx *gorm.DB, tag string, apply bool, expected int64) (TagRemoval, error) {
	r := TagRemoval{Tag: tag, ByKind: map[Kind]int64{}}
	if apply && tx.Dialector.Name() == "postgres" {
		if err := tx.Exec("LOCK TABLE tags IN SHARE ROW EXCLUSIVE MODE").Error; err != nil {
			return r, err
		}
	}
	if err := freeTag(tx, "Tag", tag); err != nil {
		return r, err
	}
	var err error
	if r.Items, err = tagChangeItems(tx, tag); err != nil {
		return r, err
	}
	if len(r.Items) == 0 {
		return r, invalid("no item carries the tag %q", tag)
	}
	for _, item := range r.Items {
		r.ByKind[item.Kind]++
	}
	r.Removed = int64(len(r.Items))
	if r.ClosedProjects, err = tagChangeBlocks(tx, r.Items, apply); err != nil {
		return r, err
	}
	if !apply {
		return r, nil
	}
	if r.Removed != expected {
		return r, fmt.Errorf("%w: the tag %q is now on %s, not %d: check the list again", ErrConflict, tag, Plural(r.Removed, "item"), expected)
	}
	return r, tx.Where("tag = ?", tag).Delete(&Tag{}).Error
}

// RenameTag renames the free tag from to to on every item carrying it, or,
// with apply false, only counts what that would do. An item that already
// carries to keeps one when merging.
func RenameTag(tx *gorm.DB, from, to string, apply, merge bool) (TagRename, error) {
	r := TagRename{From: from, To: to}
	// Serialize the existence check against writes to tags until apply commits.
	if apply && tx.Dialector.Name() == "postgres" {
		if err := tx.Exec("LOCK TABLE tags IN SHARE ROW EXCLUSIVE MODE").Error; err != nil {
			return r, err
		}
	}
	if err := errors.Join(freeTag(tx, "Source tag", from), freeTag(tx, "Target name", to)); err != nil {
		return r, err
	}
	if from == to {
		return r, invalid("source and target are the same tag")
	}
	var targetCount int64
	if err := tx.Model(&Tag{}).Where("tag = ?", to).Count(&targetCount).Error; err != nil {
		return r, err
	}
	if merge && targetCount == 0 {
		return r, invalid("no item carries the target tag %q", to)
	}
	if !merge {
		if err := newTagName(tx, from, to); err != nil {
			return r, err
		}
	}
	both := "tag = ? AND EXISTS (SELECT 1 FROM tags t2 WHERE t2.kind = tags.kind AND t2.item_id = tags.item_id AND t2.tag = ?)"
	var changes []struct {
		Kind   Kind
		Total  int64
		Merged int64
	}
	err := tx.Model(&Tag{}).Where("tag = ?", from).
		Select(`kind, COUNT(*) AS total, SUM(CASE WHEN EXISTS (
			SELECT 1 FROM tags t2 WHERE t2.kind = tags.kind AND t2.item_id = tags.item_id AND t2.tag = ?
		) THEN 1 ELSE 0 END) AS merged`, to).
		Group("kind").Scan(&changes).Error
	if err != nil {
		return r, err
	}
	if len(changes) == 0 {
		return r, fmt.Errorf("%w: no item carries the tag %q", ErrInvalid, from)
	}
	r.ByKind = make(map[Kind]TagChanges, len(changes))
	for _, c := range changes {
		renamed := c.Total - c.Merged
		r.ByKind[c.Kind] = TagChanges{Renamed: renamed, Merged: c.Merged}
		r.Renamed += renamed
		r.Merged += c.Merged
	}
	items, err := tagChangeItems(tx, from)
	if err != nil {
		return r, err
	}
	if r.ClosedProjects, err = tagChangeBlocks(tx, items, apply); err != nil {
		return r, err
	}
	if !apply {
		r.Items = items
		return r, nil
	}
	return r, errors.Join(
		tx.Where(both, from, to).Delete(&Tag{}).Error,
		tx.Model(&Tag{}).Where("tag = ?", from).Update("tag", to).Error,
	)
}
