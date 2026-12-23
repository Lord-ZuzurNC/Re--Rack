package models

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// parents lists the container kinds each kind may sit in (SPEC §3). A kind
// with a single allowed parent stores it as a plain <parent>_id column; a kind
// with several stores parent_type + parent_id.
var parents = map[Kind][]Kind{
	KindFloor:       {KindBuilding},
	KindRoom:        {KindFloor},
	KindRackSpace:   {KindRoom},
	KindTable:       {KindRoom},
	KindStockArea:   {KindRoom, KindFloor},
	KindPowerSocket: {KindRoom},

	KindRack:             {KindRackSpace, KindStockArea},
	KindServer:           {KindRack, KindStockArea},
	KindEquipment:        {KindRack, KindStockArea},
	KindNonRackEquipment: {KindTable, KindStockArea},
	KindPowerSupply:      {KindRack, KindPowerSocket, KindStockArea},
}

// CheckParent reports whether a child of kind child may sit in the container
// (parent, parentID). exists says whether that container row exists; it is
// only called for an allowed parent kind.
func CheckParent(child, parent Kind, parentID uint, exists func(Kind, uint) (bool, error)) error {
	allowed := parents[child]
	if !slices.Contains(allowed, parent) {
		return invalid("a %s cannot be placed in a %q, allowed: %q", child, parent, allowed)
	}
	ok, err := exists(parent, parentID)
	if err != nil {
		return err
	}
	if !ok {
		return invalid("the selected %s could not be found. Choose an existing %s", parent, parent)
	}
	return nil
}

// ValidateParent checks m's container against the database. A rack-space
// holds at most one rack (SPEC §2). Lock rack-space and rack parents before
// checking occupancy so concurrent writes validate against committed contents.
func ValidateParent(tx *gorm.DB, m Model) error {
	c, ok := m.(Child)
	if !ok {
		return nil
	}
	kind, id := c.ParentRef()
	err := CheckParent(m.Kind(), kind, id, func(k Kind, id uint) (bool, error) {
		if k == KindRack || k == KindRackSpace {
			if err := Lock(tx, k, id); err != nil {
				return false, err
			}
		}
		var n int64
		err := tx.Model(proto(k)).Where("id = ?", id).Count(&n).Error
		return n > 0, err
	})
	if err != nil || kind != KindRackSpace {
		return err
	}
	var rack Rack
	err = tx.Select("id", "name").
		Where("parent_type = ? AND parent_id = ? AND id <> ?", KindRackSpace, id, m.GetID()).
		Order("id").Limit(1).Find(&rack).Error
	if err != nil || rack.ID == 0 {
		return err
	}
	var space RackSpace
	if err := tx.Select("name").First(&space, id).Error; err != nil {
		return err
	}
	return fmt.Errorf("%w: %s already holds %s. Choose an empty rack-space", ErrConflict, Label(&space), Label(&rack))
}

func (b *Base) name() string { return b.Name }

// Label gives the kind and name of a named entity for a refusal message.
func Label(m Model) string {
	if named, ok := m.(interface{ name() string }); ok && named.name() != "" {
		return fmt.Sprintf("%s %q", m.Kind(), named.name())
	}
	return string(m.Kind())
}

// WithParent filters a child list by one of its supported container kinds.
func WithParent(tx *gorm.DB, child Model, kind Kind, id uint) (*gorm.DB, bool) {
	if !slices.Contains(parents[child.Kind()], kind) {
		return tx, false
	}
	return childrenOf(tx, kind, id, child), true
}

// childrenOf expects k already allowed for child (see parents).
func childrenOf(tx *gorm.DB, k Kind, id uint, child Model) *gorm.DB {
	if allowed := parents[child.Kind()]; len(allowed) == 1 {
		return tx.Model(child).Where(clause.Eq{Column: clause.Column{Name: parentColumn(allowed[0])}, Value: id})
	}
	return tx.Model(child).Where("parent_type = ? AND parent_id = ?", k, id)
}

// parentColumn names the fixed <parent>_id column of a single-parent kind.
func parentColumn(parent Kind) string {
	switch parent {
	case KindBuilding:
		return "building_id"
	case KindFloor:
		return "floor_id"
	case KindRoom:
		return "room_id"
	}
	panic("models: no parent column for kind " + string(parent))
}

// FirstChild returns the kind of one row contained in the container (k, id),
// or "" when it is empty.
func FirstChild(tx *gorm.DB, k Kind, id uint) (Kind, error) {
	for _, m := range All {
		child := m.(Model)
		if !slices.Contains(parents[child.Kind()], k) {
			continue
		}
		n, err := count(childrenOf(tx, k, id, child))
		if err != nil {
			return "", err
		}
		if n > 0 {
			return child.Kind(), nil
		}
	}
	return "", nil
}

// ContainerBlocker identifies a direct child the operator can move or delete.
type ContainerBlocker struct {
	Kind Kind   `json:"kind"`
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type ContainerDeleteConflict struct {
	Container Model
	Blockers  []ContainerBlocker
}

func (e *ContainerDeleteConflict) Error() string {
	names := make([]string, len(e.Blockers))
	for i, child := range e.Blockers {
		names[i] = fmt.Sprintf("%s %q", child.Kind, child.Name)
	}
	return fmt.Sprintf("%s: %s still contains %s. Move or delete its contents first", ErrConflict, Label(e.Container), strings.Join(names, ", "))
}

func (*ContainerDeleteConflict) Unwrap() error { return ErrConflict }

// RackOf is the direct rack parent of m, or zero when it has none.
func RackOf(m Model) uint {
	if child, ok := m.(Child); ok {
		if kind, id := child.ParentRef(); kind == KindRack {
			return id
		}
	}
	return 0
}

// PruneRackRelation drops a project's rack relation once neither its hardware
// nor an approved rack-position request uses it. The rack lock serializes
// this check with placements and approvals.
func PruneRackRelation(tx *gorm.DB, rackID, projectID uint) error {
	if rackID == 0 || projectID == 0 {
		return nil
	}
	if err := Lock(tx, KindRack, rackID); err != nil {
		return err
	}
	var p Project
	if err := tx.First(&p, projectID).Error; err != nil {
		return err
	}
	tag := RelationTag(KindRack, p.Tag)
	q := tx.Where("kind = ? AND item_id = ? AND tag = ?", KindRack, rackID, tag).
		Where("NOT EXISTS (?)", tx.Model(&Request{}).Select("1").
			Where("type = ? AND status = ? AND rack_id = ? AND project_id = ?", RequestRackPosition, StatusApproved, rackID, projectID))
	for _, item := range []Model{&Server{}, &Equipment{}, &PowerSupply{}} {
		q = q.Where("NOT EXISTS (?)", childrenOf(tx, KindRack, rackID, item).Select("1").Where("project_id = ?", projectID))
	}
	return q.Delete(&Tag{}).Error
}

// PruneRequestRackRelation checks the target of an approval that was removed.
func PruneRequestRackRelation(tx *gorm.DB, req *Request) error {
	if req.Type != RequestRackPosition {
		return nil
	}
	_, rackID := req.Target()
	return PruneRackRelation(tx, rackID, req.ProjectID)
}

// Delete deletes m, already loaded, its tags and its power cables, refusing
// while it still contains anything.
func Delete(tx *gorm.DB, m Model) error {
	_, err := DeleteWithEffects(tx, m)
	return err
}

type DeleteEffects struct {
	Cables  bool `json:"cables"`
	Related bool `json:"related"`
}

// DeleteWithEffects reports effects that a create cannot restore.
func DeleteWithEffects(tx *gorm.DB, m Model) (DeleteEffects, error) {
	var effects DeleteEffects
	conflict := &ContainerDeleteConflict{Container: m}
	for _, row := range All {
		child := row.(Model)
		if !slices.Contains(parents[child.Kind()], m.Kind()) {
			continue
		}
		var blockers []ContainerBlocker
		if err := childrenOf(tx, m.Kind(), m.GetID(), child).Select("id", "name").Order("id").Find(&blockers).Error; err != nil {
			return effects, err
		}
		for _, blocker := range blockers {
			blocker.Kind = child.Kind()
			conflict.Blockers = append(conflict.Blockers, blocker)
		}
	}
	if len(conflict.Blockers) > 0 {
		return effects, conflict
	}
	if err := tx.Delete(m).Error; err != nil {
		return effects, err
	}
	cables := removeCables(tx, m.Kind(), m.GetID())
	related, err := forgetRelated(tx, m.Kind(), m.GetID())
	effects.Cables = cables.RowsAffected > 0
	effects.Related = related
	return effects, errors.Join(DeleteTags(tx, m.Kind(), m.GetID()), cables.Error, err, PruneRackRelation(tx, RackOf(m), ProjectOf(m)))
}

// forget drops what still points at the deleted (k, id), id one id or a
// subquery of them (SPEC §1, no history): its alerts (in-app notifications,
// the alert log and history) and the requests that created it or target it.
func forget(tx *gorm.DB, k Kind, id any) error {
	_, err := forgetRelated(tx, k, id)
	return err
}

func forgetRelated(tx *gorm.DB, k Kind, id any) (bool, error) {
	requests := func() *gorm.DB {
		q := tx.Session(&gorm.Session{NewDB: true}).Where("item_kind = ? AND item_id IN (?)", k, id)
		switch k {
		case KindRack:
			q = q.Or("rack_id IN (?)", id)
		case KindRackSpace:
			q = q.Or("rack_space_id IN (?)", id)
		case KindServer:
			q = q.Or("server_id IN (?)", id)
		}
		return tx.Model(&Request{}).Where(q)
	}
	// A placed item may have moved since approval. Also check the original rack
	// when deleting the request that placed it.
	var approvals []Request
	if err := requests().Where("type = ? AND status = ?", RequestRackPosition, StatusApproved).
		Order("rack_id, id").Find(&approvals).Error; err != nil {
		return false, err
	}
	for i := range approvals {
		_, rackID := approvals[i].Target()
		if err := Lock(tx, KindRack, rackID); err != nil {
			return false, err
		}
	}
	// A vm request's own reservation alerts go with it (Request.AfterDelete
	// does not see the ids of a bulk delete).
	onObject, err := removeAlerts(tx, k, id)
	onRequest, alertErr := removeAlerts(tx, KindRequest, requests().Select("id"))
	removed := requests().Delete(&Request{})
	if err := errors.Join(err, alertErr, removed.Error); err != nil {
		return false, err
	}
	for i := range approvals {
		if err := PruneRequestRackRelation(tx, &approvals[i]); err != nil {
			return false, err
		}
	}
	return onObject || onRequest || removed.RowsAffected > 0, nil
}

// ForgetAlerts drops the alerts on (k, id), id one id or a subquery of them:
// in-app notifications, the alert log and history.
func ForgetAlerts(tx *gorm.DB, k Kind, id any) error {
	_, err := removeAlerts(tx, k, id)
	return err
}

func removeAlerts(tx *gorm.DB, k Kind, id any) (bool, error) {
	var errs []error
	var removed bool
	for _, m := range []any{&Notification{}, &AlertLog{}, &FiredAlert{}} {
		result := tx.Session(&gorm.Session{NewDB: true}).Where("object_kind = ? AND object_id IN (?)", k, id).Delete(m)
		removed = removed || result.RowsAffected > 0
		errs = append(errs, result.Error)
	}
	return removed, errors.Join(errs...)
}

// New returns an empty model of kind k.
func New(k Kind) Model {
	return reflect.New(reflect.TypeOf(proto(k)).Elem()).Interface().(Model)
}

// Lock takes a row lock on (k, id) until tx ends, so writers checking that
// container's contents run one after another. A missing row locks nothing.
// SQLite, which locks the whole database on write, ignores it.
func Lock(tx *gorm.DB, k Kind, id uint) error {
	var ids []uint
	return tx.Model(proto(k)).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Pluck("id", &ids).Error
}

// proto returns the model registered for k. Every allowed parent kind is in All.
func proto(k Kind) any {
	for _, m := range All {
		if m.(Model).Kind() == k {
			return m
		}
	}
	panic("models: no model for kind " + string(k))
}
