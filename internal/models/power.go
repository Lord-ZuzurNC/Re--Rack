package models

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"gorm.io/gorm"
)

// Power model (SPEC §8). A PowerCable plugs a consumer into a provider: an
// object (server, equipment, non-rack-equipment) into a power-supply's outlet
// or straight into a power-socket, or a power-supply into a power-socket. A
// consumer's PowerMode caps its cables, whatever they land on: 1 when single,
// 2 when redundant. A power-supply's OutletCount caps the object cables into
// it, independently of its own PowerMode. Two warnings are computed on read,
// never stored and never a reason to refuse a write: a power-socket with 2+
// cables of any kind on it (SharedSocket) and a power-supply whose cabled
// loads exceed its maximum_draw (PowerLoad.PowerAlert).

const KindPowerCable Kind = "power-cable"

// Power input modes.
const (
	PowerSingle    = "single"
	PowerRedundant = "redundant"
)

// PowerModes are the values of power_mode.
var PowerModes = []string{PowerSingle, PowerRedundant}

// Mains is the fixed mains voltage of every A -> W conversion: 230 V,
// single-phase. It is a constant of the model, not a setting: the app always
// assumes it, whatever the site.
const Mains = 230

// toWatts is the factor turning a value in each convertible unit into watts.
// VA/kVA are taken as W/kW: apparent power counted as real power (power
// factor 1), the safe side for an overload check. V is absent: a voltage
// alone, with no current, is no power.
var toWatts = map[string]float64{"W": 1, "kW": 1000, "VA": 1, "kVA": 1000, "A": Mains}

// PowerUnits are the units of a power_usage or maximum_draw.
var PowerUnits = []string{"W", "kW", "VA", "kVA", "A", "V"}

// Power is a declared power_usage or maximum_draw: a positive value in one of
// PowerUnits.
type Power struct {
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
}

func (p *Power) validate(field string) error {
	if p == nil {
		return nil
	}
	if p.Value <= 0 {
		return invalid("%s.value must be positive, got %v", field, p.Value)
	}
	return oneOf(field+".unit", p.Unit, PowerUnits)
}

// milliwatts is p in whole milliwatts, rounded so that decimal inputs sum and
// compare exactly; ok is false for a unit that does not convert (V).
func (p *Power) milliwatts() (mw int64, ok bool) {
	f, ok := toWatts[p.Unit]
	return int64(math.Round(p.Value * f * 1000)), ok
}

// Watts is p in W (SPEC §8 conversion); ok is false in V.
func (p *Power) Watts() (w float64, ok bool) {
	mw, ok := p.milliwatts()
	return float64(mw) / 1000, ok
}

// Powered is the power input of an object or a power-supply. An
// empty PowerMode is taken as single.
type Powered struct {
	PowerMode string `gorm:"not null;default:single" json:"power_mode"`
}

func (p *Powered) powered() *Powered { return p }

func (p *Powered) validatePower() error {
	if p.PowerMode == "" {
		p.PowerMode = PowerSingle
	}
	return oneOf("power_mode", p.PowerMode, PowerModes)
}

// maxCables is how many cables the mode allows the item as a consumer.
func (p *Powered) maxCables() int {
	if p.PowerMode == PowerRedundant {
		return 2
	}
	return 1
}

type powered interface {
	Model
	powered() *Powered
}

// checkCables refuses a power_mode that the item's cables already exceed: a
// redundant item with 2 cables turned single.
func checkCables(tx *gorm.DB, m powered) error {
	n, err := count(tx.Model(&PowerCable{}).Where("consumer_kind = ? AND consumer_id = ?", m.Kind(), m.GetID()))
	if err == nil && n > int64(m.powered().maxCables()) {
		err = fmt.Errorf("%w: %s %d has %d power cables, more than power_mode %q allows: unplug one first", ErrConflict, m.Kind(), m.GetID(), n, m.powered().PowerMode)
	}
	return err
}

// checkOutlets refuses an outlet_count that the object cables into the
// power-supply already exceed.
func checkOutlets(tx *gorm.DB, p *PowerSupply) error {
	n, err := count(tx.Model(&PowerCable{}).Where("provider_kind = ? AND provider_id = ?", KindPowerSupply, p.ID))
	if err == nil && n > int64(p.OutletCount) {
		err = fmt.Errorf("%w: power-supply %d has %d object cables, more than outlet_count %d allows: unplug one first", ErrConflict, p.ID, n, p.OutletCount)
	}
	return err
}

// consumers are the kinds a cable may start from; feeds maps each to the
// provider kinds it may draw from.
var (
	consumers = []Kind{KindServer, KindEquipment, KindNonRackEquipment, KindPowerSupply}
	object    = []Kind{KindPowerSupply, KindPowerSocket}
	feeds     = map[Kind][]Kind{KindServer: object, KindEquipment: object, KindNonRackEquipment: object, KindPowerSupply: {KindPowerSocket}}
)

// PowerCable plugs consumer (ConsumerKind, ConsumerID) into provider
// (ProviderKind, ProviderID). It has no update to speak of: it is replaced,
// deleted along with either end (Delete, EmptyRack), and stays put when
// either end moves.
type PowerCable struct {
	ID           uint `gorm:"primaryKey" json:"id"`
	ConsumerKind Kind `gorm:"not null;index:power_cable_consumer" json:"consumer_kind"`
	ConsumerID   uint `gorm:"not null;index:power_cable_consumer" json:"consumer_id"`
	ProviderKind Kind `gorm:"not null;index:power_cable_provider" json:"provider_kind"`
	ProviderID   uint `gorm:"not null;index:power_cable_provider" json:"provider_id"`
}

func (*PowerCable) Kind() Kind      { return KindPowerCable }
func (c *PowerCable) GetID() uint   { return c.ID }
func (c *PowerCable) SetID(id uint) { c.ID = id }

// Validate checks the kinds only: an object draws from a power-supply or a
// power-socket, a power-supply from a power-socket, nothing else.
func (c *PowerCable) Validate() error {
	want, ok := feeds[c.ConsumerKind]
	if !ok {
		return invalid("consumer_kind must be one of %q, got %q", consumers, c.ConsumerKind)
	}
	if !slices.Contains(want, c.ProviderKind) {
		return invalid("a %s draws from %q, not %q", c.ConsumerKind, want, c.ProviderKind)
	}
	return nil
}

// Check refuses a cable to or from nothing, a second cable between the same
// two ends, one more cable than the consumer's power_mode allows, and one more
// object cable into a power-supply than its outlet_count. The consumer's row,
// then a power-supply provider's, is locked so concurrent cables are counted
// in turn; locks always go consumer first, and nothing feeds an object, so
// they cannot cross.
func (c *PowerCable) Check(tx *gorm.DB) error {
	consumer, provider := New(c.ConsumerKind), New(c.ProviderKind)
	for _, end := range []struct {
		m  Model
		id uint
	}{{consumer, c.ConsumerID}, {provider, c.ProviderID}} {
		if err := tx.First(end.m, end.id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return invalid("%s %d does not exist", end.m.Kind(), end.id)
		} else if err != nil {
			return err
		}
	}
	if err := Lock(tx, c.ConsumerKind, c.ConsumerID); err != nil {
		return err
	}
	var others []PowerCable
	if err := tx.Where("consumer_kind = ? AND consumer_id = ? AND id <> ?", c.ConsumerKind, c.ConsumerID, c.ID).Find(&others).Error; err != nil {
		return err
	}
	for _, o := range others {
		if o.ProviderKind == c.ProviderKind && o.ProviderID == c.ProviderID {
			return fmt.Errorf("%w: %s %d is already cabled to %s %d (cable %d)", ErrConflict, c.ConsumerKind, c.ConsumerID, c.ProviderKind, c.ProviderID, o.ID)
		}
	}
	p := consumer.(powered).powered()
	if len(others) >= p.maxCables() {
		return fmt.Errorf("%w: %s %d is %s: it takes at most %s and already has %d", ErrConflict, c.ConsumerKind, c.ConsumerID, p.PowerMode, Plural(int64(p.maxCables()), "power cable"), len(others))
	}
	psu, ok := provider.(*PowerSupply)
	if !ok {
		return nil
	}
	if err := Lock(tx, KindPowerSupply, psu.ID); err != nil {
		return err
	}
	n, err := count(tx.Model(&PowerCable{}).Where("provider_kind = ? AND provider_id = ? AND id <> ?", KindPowerSupply, psu.ID, c.ID))
	if err == nil && n >= int64(psu.OutletCount) {
		err = fmt.Errorf("%w: power-supply %d has %s, all taken", ErrConflict, psu.ID, Plural(int64(psu.OutletCount), "outlet"))
	}
	return err
}

// deleteCables drops every cable with (k, id) at either end, once it is deleted.
func deleteCables(tx *gorm.DB, k Kind, id any) error {
	return removeCables(tx, k, id).Error
}

func removeCables(tx *gorm.DB, k Kind, id any) *gorm.DB {
	return tx.Where("(consumer_kind = ? AND consumer_id IN (?)) OR (provider_kind = ? AND provider_id IN (?))", k, id, k, id).Delete(&PowerCable{})
}

// Ref names one item.
type Ref struct {
	Kind Kind   `json:"kind"`
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// Consumer is one load cabled to a power-supply, with its declared usage.
type Consumer struct {
	Ref
	Usage *Power
}

// Reasons no power alert is computed (PowerLoad.LoadUncomputed).
const (
	NoMaximumDraw = "no maximum_draw declared"
	MaximumDrawV  = "maximum_draw is in V, which does not convert to watts without a current: no alert computed"
)

// PowerLoad is a power-supply's computed load, read-only.
type PowerLoad struct {
	// PowerAlert: LoadWatts strictly exceeds MaximumWatts.
	PowerAlert bool `json:"power_alert"`
	// LoadWatts sums the power_usage of every object cabled to it, in watts (Mains for A). A redundant item counts in full on each of
	// its power-supplies: either may have to carry it alone.
	LoadWatts float64 `json:"load_watts"`
	// MaximumWatts is maximum_draw in watts, null when no alert is computed.
	MaximumWatts *float64 `json:"maximum_watts"`
	// LoadUncomputed says why no alert is computed, "" when one is.
	LoadUncomputed string `json:"load_uncomputed"`
	// IncomparableLoads are the loads left out of LoadWatts: a power_usage in
	// V. A load with no power_usage contributes nothing and is not listed.
	IncomparableLoads []Ref `json:"incomparable_loads"`
}

// Load computes the load of loads on a power-supply whose maximum_draw is max
// (nil: none declared).
func Load(max *Power, loads []Consumer) PowerLoad {
	l := PowerLoad{IncomparableLoads: []Ref{}}
	var sum int64
	for _, c := range loads {
		if c.Usage == nil {
			continue
		}
		mw, ok := c.Usage.milliwatts()
		if !ok {
			l.IncomparableLoads = append(l.IncomparableLoads, c.Ref)
			continue
		}
		sum += mw
	}
	l.LoadWatts = float64(sum) / 1000
	if max == nil {
		l.LoadUncomputed = NoMaximumDraw
		return l
	}
	mw, ok := max.milliwatts()
	if !ok {
		l.LoadUncomputed = MaximumDrawV
		return l
	}
	w := float64(mw) / 1000
	l.MaximumWatts, l.PowerAlert = &w, sum > mw
	return l
}

// annotatePower fills the read-only power fields of sockets and supplies.
func annotatePower(tx *gorm.DB, ms []Model) error {
	k := ms[0].Kind()
	if k != KindPowerSocket && k != KindPowerSupply {
		return nil
	}
	ids := make(map[uint]struct{}, len(ms))
	for _, m := range ms {
		ids[m.GetID()] = struct{}{}
	}
	to := map[uint][]PowerCable{}
	from := map[Kind]map[uint]Consumer{}
	for batch := range slices.Chunk(slices.Collect(maps.Keys(ids)), QueryBatchSize) {
		var cables []PowerCable
		if err := tx.Where("provider_kind = ? AND provider_id IN ?", k, batch).Order("id").Find(&cables).Error; err != nil {
			return err
		}
		for _, c := range cables {
			to[c.ProviderID] = append(to[c.ProviderID], c)
			if k == KindPowerSupply {
				if from[c.ConsumerKind] == nil {
					from[c.ConsumerKind] = map[uint]Consumer{}
				}
				from[c.ConsumerKind][c.ConsumerID] = Consumer{}
			}
		}
	}
	for kind, consumers := range from {
		for batch := range slices.Chunk(slices.Collect(maps.Keys(consumers)), QueryBatchSize) {
			var rows []struct {
				ID         uint
				Name       string
				PowerUsage *Power `gorm:"serializer:json"`
			}
			if err := tx.Model(New(kind)).Select("id", "name", "power_usage").Where("id IN ?", batch).Find(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				consumers[row.ID] = Consumer{Ref{kind, row.ID, row.Name}, row.PowerUsage}
			}
		}
	}
	for _, m := range ms {
		switch v := m.(type) {
		case *PowerSocket:
			v.SharedSocket = len(to[v.ID]) >= 2
		case *PowerSupply:
			var loads []Consumer
			for _, c := range to[v.ID] {
				consumer := from[c.ConsumerKind][c.ConsumerID]
				if consumer.Ref.ID == 0 {
					return gorm.ErrRecordNotFound
				}
				loads = append(loads, consumer)
			}
			v.PowerLoad = Load(v.MaximumDraw, loads)
		}
	}
	return nil
}
