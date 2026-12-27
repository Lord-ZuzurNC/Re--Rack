package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/placement"
)

// Rack mounting (SPEC §7). An item's mount fields only mean something while
// its parent is a rack: Validate clears them anywhere else, so a stock item, or
// a power-supply on a power-socket, is never mounted anywhere. The occupancy
// rules themselves live in package placement.

var (
	// Rails are the values of a server's or equipment's rail.
	Rails = []string{"front", "rear"}
	// MountModes are a power-supply's mounts: at a U position on the rear rail,
	// or 0U on the rack's frame.
	MountModes = []string{MountRackU, Mount0U}
)

const (
	MountRackU = "rack-u"
	Mount0U    = "0u"
)

// Mount is where a server or equipment sits in its rack, null until it is in
// one. UPosition is the human U value of its bottom unit (12.5 is U12.5). Rail
// is the rail a half-depth item is bolted to; a full-depth item takes both
// rails, so Validate clears its rail and it is stored null.
type Mount struct {
	UPosition *float64 `json:"u_position"`
	Rail      *string  `json:"rail"`
}

// normalize clears what means nothing where the item sits, then checks what
// is left. A rack-mounted item needs a U position, and a rail when half-depth.
func (m *Mount) normalize(p Parent, depth string) error {
	if p.ParentType != KindRack {
		*m = Mount{}
		return nil
	}
	if depth == "full" {
		m.Rail = nil
	} else if m.Rail == nil {
		return invalid("rail is required for a half-depth item in a rack")
	} else if err := oneOf("rail", *m.Rail, Rails); err != nil {
		return err
	}
	return checkUPosition(m.UPosition)
}

// MigrateDepths renames the depth values stored before SPEC §7 called them
// half and full (front, front-to-rear), on servers, equipment and the item a
// request still carries. It runs after AutoMigrate; a second run finds nothing.
func MigrateDepths(tx *gorm.DB) error {
	renamed := map[string]string{"front": "half", "front-to-rear": "full"}
	return tx.Transaction(func(tx *gorm.DB) error {
		for old, depth := range renamed {
			for _, m := range []any{&Server{}, &Equipment{}} {
				if err := tx.Model(m).Where("depth = ?", old).Update("depth", depth).Error; err != nil {
					return err
				}
			}
		}
		// The item is free-form JSON, rewritten here rather than in SQL to stay
		// portable; requests are few.
		var reqs []Request
		if err := tx.Where("item_kind IN ?", []Kind{KindServer, KindEquipment}).Find(&reqs).Error; err != nil {
			return err
		}
		for _, r := range reqs {
			var item map[string]any
			if json.Unmarshal(r.Item, &item) != nil {
				continue
			}
			old, _ := item["depth"].(string)
			if renamed[old] == "" {
				continue
			}
			item["depth"] = renamed[old]
			raw, _ := json.Marshal(item)
			if err := tx.Model(&Request{}).Where("id = ?", r.ID).Update("item", json.RawMessage(raw)).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func checkUPosition(u *float64) error {
	if u == nil {
		return invalid("u_position is required in a rack")
	}
	if _, err := placement.ParseHalfU(*u); err != nil {
		return invalid("u_position: %v", err)
	}
	return nil
}

// occupant is the U-space a rack-mounted item of size units takes, nil when it
// has no U position: a 0U power-supply, or a row stored in a rack before
// mounting existed and never placed since. Neither takes any U.
func (m *Mount) occupant(size int, depth string) *placement.Occupant {
	if m.UPosition == nil {
		return nil
	}
	o := placement.Occupant{Start: halfU(*m.UPosition), Span: placement.HalfU(size) * placement.U}
	if depth == "full" {
		o.Depth = placement.DepthFull
	} else if m.Rail != nil && *m.Rail == "rear" {
		o.Rail = placement.RailRear
	}
	return &o
}

func (s *Server) occupant() *placement.Occupant    { return s.Mount.occupant(s.Size, s.Depth) }
func (e *Equipment) occupant() *placement.Occupant { return e.Mount.occupant(e.SizeU, e.Depth) }

func (p *PowerSupply) occupant() *placement.Occupant {
	if p.UPosition == nil {
		return nil
	}
	o := placement.PowerSupplyAt(halfU(*p.UPosition), placement.HalfU(p.SizeU)*placement.U)
	return &o
}

// Moved reports whether b, a new version of the stored item a, sits elsewhere
// than a or belongs elsewhere: another container, another mount in its rack,
// or another explicit project. A change to any other field is no move, nor is
// re-parenting or reassigning a non-item (a floor, a room...). Both are
// already normalized by Validate.
func Moved(a, b Model) bool { return !reflect.DeepEqual(place(a), place(b)) }

// place is where m sits and whose it is: its container, its explicit project
// and its mount fields. nil for a non-item. Every item embeds Owned.
func place(m Model) []any {
	p, ok := m.(interface{ at() Parent })
	if _, object := m.(owned); !ok || !object { // a stock-area has a Parent but is no item
		return nil
	}
	out := []any{p.at(), m.(owned).owner().ProjectID}
	switch v := m.(type) {
	case *Server:
		out = append(out, v.Mount)
	case *Equipment:
		out = append(out, v.Mount)
	case *PowerSupply:
		out = append(out, v.MountMode, v.UPosition)
	}
	return out
}

// halfU converts a U position that checkUPosition accepted when it was written.
func halfU(u float64) placement.HalfU {
	h, _ := placement.ParseHalfU(u)
	return h
}

// normalizeMount is Mount.normalize for a power-supply, whose rail is always
// the rear one and whose 0U mount has no U position.
func (p *PowerSupply) normalizeMount() error {
	if p.ParentType != KindRack {
		p.MountMode, p.UPosition = nil, nil
		return nil
	}
	if p.MountMode == nil {
		return invalid("mount_mode is required in a rack")
	}
	if err := oneOf("mount_mode", *p.MountMode, MountModes); err != nil {
		return err
	}
	if *p.MountMode == Mount0U {
		p.UPosition = nil
		return nil
	}
	return checkUPosition(p.UPosition)
}

// mounted is an item that may be mounted in a rack, already normalized.
type mounted interface {
	Model
	Child
	occupant() *placement.Occupant
}

func (s *Server) Check(tx *gorm.DB) error { return errors.Join(checkMount(tx, s), checkCables(tx, s)) }
func (e *Equipment) Check(tx *gorm.DB) error {
	return errors.Join(checkMount(tx, e), checkCables(tx, e))
}
func (p *PowerSupply) Check(tx *gorm.DB) error {
	return errors.Join(checkMount(tx, p), checkCables(tx, p), checkOutlets(tx, p))
}

// NonRackEquipment is never mounted: only its cables are checked.
func (n *NonRackEquipment) Check(tx *gorm.DB) error { return checkCables(tx, n) }

// checkMount holds an item in a rack to the rack's shape and height and to the
// rack's other occupants. It runs after ValidateParent, so the rack exists.
func checkMount(tx *gorm.DB, m mounted) error {
	kind, rackID := m.ParentRef()
	if kind != KindRack {
		return nil
	}
	var rack Rack
	if err := tx.First(&rack, rackID).Error; err != nil {
		return err
	}
	o := m.occupant()
	if o == nil {
		return rejected(placement.CanPlaceZeroU(rack.shape()))
	}
	others, err := rackContents(tx, rackID, m)
	if err != nil {
		return err
	}
	var existing []placement.Occupant
	for _, c := range others {
		existing = append(existing, *c.occupant())
	}
	err = placement.CanPlace(rack.halfUHeight(), rack.shape(), existing, *o)
	if ce, ok := errors.AsType[*placement.ConflictError](err); ok {
		return fmt.Errorf("%w: %s overlaps %s in %s. %s", ErrConflict, o.RangeLabel(),
			Label(others[ce.Index]), Label(&rack), slotRecovery(rack, existing, *o))
	}
	if errors.Is(err, placement.ErrOutOfBounds) {
		return fmt.Errorf("%w: %v. %s", ErrInvalid, err, slotRecovery(rack, existing, *o))
	}
	return rejected(err)
}

// slotRecovery finds the nearest open position on the proposed rails.
func slotRecovery(rack Rack, existing []placement.Occupant, candidate placement.Occupant) string {
	height, shape := rack.halfUHeight(), rack.shape()
	nearest, distance := placement.HalfU(0), height+candidate.Start+placement.U
	// CanPlace alone decides the limit: a conflict skips the slot, any other error
	// (past the top, bad span or shape) ends the scan, so it always terminates.
	test := candidate
	for test.Start = placement.U; ; test.Start++ {
		err := placement.CanPlace(height, shape, existing, test)
		if _, conflict := errors.AsType[*placement.ConflictError](err); conflict {
			continue
		}
		if err != nil {
			break
		}
		if d := max(test.Start-candidate.Start, candidate.Start-test.Start); d < distance {
			nearest, distance = test.Start, d
		}
	}
	if nearest == 0 {
		return "Choose another rack"
	}
	rail := "the front rail"
	if candidate.Depth == placement.DepthFull {
		rail = "both rails"
	} else if candidate.Rail == placement.RailRear {
		rail = "the rear rail"
	}
	return fmt.Sprintf("Try U%v on %s", nearest.Float(), rail)
}

// Check refuses a rack change (height, shape) that would leave any of its
// current contents misplaced. Contents never conflict with each other here:
// a rack change moves no item.
func (r *Rack) Check(tx *gorm.DB) error {
	contents, err := rackContents(tx, r.ID, nil)
	if err != nil {
		return err
	}
	for _, c := range contents {
		if err := placement.CanPlace(r.halfUHeight(), r.shape(), nil, *c.occupant()); err != nil {
			return fmt.Errorf("%w: %s still holds %s: %v. Move it before changing the rack", ErrConflict, Label(r), Label(c), err)
		}
	}
	return nil
}

// rackContents loads the U-grid occupants of rack id: every server, equipment
// and power-supply in it except skip (the item being written, nil for none).
// 0U power-supplies are left out, as they occupy nothing.
func rackContents(tx *gorm.DB, id uint, skip mounted) ([]mounted, error) {
	var out []mounted
	for _, load := range []func() ([]mounted, error){
		func() ([]mounted, error) { return contentsOf[Server](tx, id) },
		func() ([]mounted, error) { return contentsOf[Equipment](tx, id) },
		func() ([]mounted, error) { return contentsOf[PowerSupply](tx, id) },
	} {
		list, err := load()
		if err != nil {
			return nil, err
		}
		for _, m := range list {
			if m.occupant() == nil || (skip != nil && m.Kind() == skip.Kind() && m.GetID() == skip.GetID()) {
				continue
			}
			out = append(out, m)
		}
	}
	return out, nil
}

func contentsOf[T any, P interface {
	*T
	mounted
}](tx *gorm.DB, rackID uint) ([]mounted, error) {
	var rows []T
	err := tx.Where("parent_type = ? AND parent_id = ?", KindRack, rackID).Order("id").Find(&rows).Error
	out := make([]mounted, len(rows))
	for i := range rows {
		out[i] = P(&rows[i])
	}
	return out, err
}

// rejected wraps a placement rejection as an invalid request.
func rejected(err error) error {
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return nil
}

func (r *Rack) shape() placement.Shape {
	if r.Shape == "2-posts" {
		return placement.TwoPosts
	}
	return placement.FourPosts
}

func (r *Rack) halfUHeight() placement.HalfU { return placement.HalfU(r.Height) * placement.U }

// EmptyRack clears rack id before its deletion (SPEC §7). With a stock-area
// it moves every item in the rack there and unmounts it; without one it
// deletes every item in the rack, and their tags and power cables. A rack only holds servers, equipment and
// power-supplies, none of which contain anything.
func EmptyRack(tx *gorm.DB, id uint, toStockArea *uint) error {
	if toStockArea != nil {
		var n int64
		if err := tx.Model(&StockArea{}).Where("id = ?", *toStockArea).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return invalid("stock-area %d does not exist", *toStockArea)
		}
	}
	for m, unmount := range map[any]map[string]any{
		&Server{}:      {"u_position": nil, "rail": nil},
		&Equipment{}:   {"u_position": nil, "rail": nil},
		&PowerSupply{}: {"u_position": nil, "mount_mode": nil},
	} {
		q := tx.Model(m).Where("parent_type = ? AND parent_id = ?", KindRack, id)
		var err error
		if toStockArea == nil {
			in := tx.Model(m).Select("id").Where("parent_type = ? AND parent_id = ?", KindRack, id)
			err = errors.Join(tx.Where("kind = ? AND item_id IN (?)", m.(Model).Kind(), in).Delete(&Tag{}).Error,
				deleteCables(tx, m.(Model).Kind(), in), forget(tx, m.(Model).Kind(), in))
			if err == nil {
				err = q.Delete(m).Error
			}
		} else {
			unmount["parent_type"], unmount["parent_id"] = KindStockArea, *toStockArea
			err = q.Updates(unmount).Error
		}
		if err != nil {
			return err
		}
	}
	return nil
}
