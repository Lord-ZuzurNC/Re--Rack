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

// parents lists the container kinds each kind may sit in (DESIGN §3). A kind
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
		return invalid("%s %d does not exist", parent, parentID)
	}
	return nil
}

// ValidateParent checks m's container against the database. A rack-space
// holds at most one rack (DESIGN §2): placing a second one is a conflict.
func ValidateParent(tx *gorm.DB, m Model) error {
	c, ok := m.(Child)
	if !ok {
		return nil
	}
	kind, id := c.ParentRef()
	err := CheckParent(m.Kind(), kind, id, func(k Kind, id uint) (bool, error) {
		var n int64
		err := tx.Model(proto(k)).Where("id = ?", id).Count(&n).Error
		return n > 0, err
	})
	if err != nil || kind != KindRackSpace {
		return err
	}
	var n int64
	err = tx.Model(&Rack{}).
		Where("parent_type = ? AND parent_id = ? AND id <> ?", KindRackSpace, id, m.GetID()).
		Count(&n).Error
	if err == nil && n > 0 {
		err = fmt.Errorf("%w: rack-space %d already holds a rack", ErrConflict, id)
	}
	return err
}

// FirstChild returns the kind of one row contained in the container (k, id),
// or "" when it is empty.
func FirstChild(tx *gorm.DB, k Kind, id uint) (Kind, error) {
	for _, m := range All {
		child := m.(Model).Kind()
		allowed := parents[child]
		if !slices.Contains(allowed, k) {
			continue
		}
		q := tx.Model(m)
		if len(allowed) == 1 {
			q = q.Where(strings.ReplaceAll(string(k), "-", "_")+"_id = ?", id)
		} else {
			q = q.Where("parent_type = ? AND parent_id = ?", k, id)
		}
		var n int64
		if err := q.Count(&n).Error; err != nil {
			return "", err
		}
		if n > 0 {
			return child, nil
		}
	}
	return "", nil
}

// Delete deletes m, already loaded, its tags and its power cables, refusing
// while it still contains anything.
func Delete(tx *gorm.DB, m Model) error {
	child, err := FirstChild(tx, m.Kind(), m.GetID())
	if err != nil {
		return err
	}
	if child != "" {
		return fmt.Errorf("%w: %s %d still contains a %s", ErrConflict, m.Kind(), m.GetID(), child)
	}
	if err := tx.Delete(m).Error; err != nil {
		return err
	}
	return errors.Join(DeleteTags(tx, m.Kind(), m.GetID()), deleteCables(tx, m.Kind(), m.GetID()), forget(tx, m.Kind(), m.GetID()))
}

// forget drops what still points at the deleted (k, id), id one id or a
// subquery of them (DESIGN §1, no history): its alerts (in-app notifications,
// the alert log and history) and the requests that created it or target it.
func forget(tx *gorm.DB, k Kind, id any) error {
	requests := func() *gorm.DB {
		q := tx.Session(&gorm.Session{NewDB: true}).Model(&Request{}).Where("item_kind = ? AND item_id IN (?)", k, id)
		switch k {
		case KindRack:
			q = q.Or("rack_id IN (?)", id)
		case KindRackSpace:
			q = q.Or("rack_space_id IN (?)", id)
		case KindServer:
			q = q.Or("server_id IN (?)", id)
		}
		return q
	}
	// A vm request's own reservation alerts go with it (Request.AfterDelete
	// does not see the ids of a bulk delete).
	return errors.Join(ForgetAlerts(tx, k, id), ForgetAlerts(tx, KindRequest, requests().Select("id")), requests().Delete(&Request{}).Error)
}

// ForgetAlerts drops the alerts on (k, id), id one id or a subquery of them:
// in-app notifications, the alert log and history.
func ForgetAlerts(tx *gorm.DB, k Kind, id any) error {
	var errs []error
	for _, m := range []any{&Notification{}, &AlertLog{}, &FiredAlert{}} {
		errs = append(errs, tx.Session(&gorm.Session{NewDB: true}).Where("object_kind = ? AND object_id IN (?)", k, id).Delete(m).Error)
	}
	return errors.Join(errs...)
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
