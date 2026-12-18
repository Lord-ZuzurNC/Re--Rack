package models

import (
	"errors"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/placement"
	"gorm.io/gorm"
)

// SharesTarget reports a physical clash, independently of the filed dates.
func (r *Request) SharesTarget(other *Request) bool {
	kind, id := r.Target()
	otherKind, otherID := other.Target()
	if r.Type != other.Type || id == 0 || kind != otherKind || id != otherID {
		return false
	}
	switch r.Type {
	case RequestRackSpace, RequestItemReservation:
		return true
	case RequestRackPosition:
		a, errA := r.Placeholder()
		b, errB := other.Placeholder()
		return errA == nil && errB == nil && overlaps(a.(mounted).occupant(), b.(mounted).occupant())
	default:
		return false
	}
}

func overlaps(a, b *placement.Occupant) bool {
	return a != nil && b != nil &&
		a.Start < b.Start+b.Span && b.Start < a.Start+a.Span &&
		(a.Depth == placement.DepthFull || b.Depth == placement.DepthFull || a.Rail == b.Rail)
}

func (r *Request) ConflictsWith(other *Request) bool {
	meets := func(start, end *time.Time) bool {
		return start == nil || end == nil || !start.After(*end)
	}
	return r.SharesTarget(other) && meets(r.ReservationFrom, other.ReservationTo) && meets(other.ReservationFrom, r.ReservationTo)
}

// Blocks checks the live result of an approval, since its item may have moved
// or its reservation may have been cleared.
func (r *Request) Blocks(tx *gorm.DB, pending *Request, now time.Time) (bool, error) {
	if r.Type != pending.Type || r.ItemID == nil {
		return false, nil
	}
	kind, id := pending.Target()
	item := New(r.ItemKind)
	if err := tx.First(item, *r.ItemID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	if r.Type == RequestItemReservation {
		if !r.SharesTarget(pending) {
			return false, nil
		}
		window := item.(interface{ Window() *Reservation }).Window()
		return window.BlocksRenewal(now) && window.ReservationTo != nil && r.ReservationTo != nil && window.ReservationTo.Equal(*r.ReservationTo), nil
	}
	if parent, ok := item.(interface{ ParentRef() (Kind, uint) }); ok {
		k, i := parent.ParentRef()
		if k != kind || i != id {
			return false, nil
		}
	}
	switch r.Type {
	case RequestRackSpace:
		return true, nil
	case RequestRackPosition:
		want, err := pending.Placeholder()
		return err == nil && overlaps(want.(mounted).occupant(), item.(mounted).occupant()), err
	default:
		return false, nil
	}
}
