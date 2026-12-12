// Package placement holds the rack mounting rules of SPEC §7 as pure
// functions: plain data in, a decision out. It knows nothing of storage or
// transport.
package placement

import (
	"errors"
	"fmt"
	"math"
)

// HalfU is a U position or a span, counted in half-U units: U12.5 is
// HalfU(25), a 2U span is HalfU(4). Integers keep position comparisons exact.
type HalfU int

// U is one rack unit. It is also the lowest position, U1.
const U HalfU = 2

// maxHalfU bounds ParseHalfU so no float can overflow the conversion. It is
// far above any real rack.
const maxHalfU = 1 << 20

// ParseHalfU converts a human U value (12.5) to half-U units (25). It serves
// positions and spans alike, so it accepts any positive multiple of 0.5;
// CanPlace is what holds a position to U1 and above.
func ParseHalfU(human float64) (HalfU, error) {
	h := human * 2
	// NaN fails the Trunc comparison, as NaN equals nothing.
	if h < 1 || h > maxHalfU || h != math.Trunc(h) {
		return 0, fmt.Errorf("%w: %v", ErrNotHalfU, human)
	}
	return HalfU(h), nil
}

// Float is the human U value of h: HalfU(25).Float() is 12.5.
func (h HalfU) Float() float64 { return float64(h) / 2 }

// Shape is a rack's rail layout.
type Shape int

const (
	TwoPosts  Shape = iota // front rail only
	FourPosts              // front and rear rails
)

// Depth is how deep an item reaches into the rack.
type Depth int

const (
	DepthHalf Depth = iota // bolted to a single rail
	DepthFull              // bolted to both rails
)

// Rail is one of a rack's two mounting rails.
type Rail int

const (
	RailFront Rail = iota
	RailRear
)

// Occupant is a placement in U-space: one already in the rack, or the one
// being proposed.
type Occupant struct {
	Start HalfU // bottom position; U1 is HalfU(2)
	Span  HalfU // half-U units covered, at least 1
	Depth Depth
	// Rail is the rail a DepthHalf occupant is bolted to. A DepthFull
	// occupant takes both rails and its Rail is never read; store RailFront,
	// the zero value, so equal placements compare equal.
	Rail Rail
}

// end is the first half-U above o.
func (o Occupant) end() HalfU { return o.Start + o.Span }

// RangeLabel gives the first position and the last occupied numbered U.
func (o Occupant) RangeLabel() string {
	last := (o.end() - 1) / U * U
	if last <= o.Start {
		return fmt.Sprintf("U%v", o.Start.Float())
	}
	return fmt.Sprintf("U%v–U%v", o.Start.Float(), last.Float())
}

// PowerSupplyAt is the U-mounted placement of a power-supply: a single-rail
// item on the rear rail. Its other mount, 0U, goes through CanPlaceZeroU.
func PowerSupplyAt(start, span HalfU) Occupant {
	return Occupant{Start: start, Span: span, Depth: DepthHalf, Rail: RailRear}
}

// Rejection reasons. Test for them with errors.Is; a rail conflict is a
// *ConflictError instead.
var (
	ErrNotHalfU       = errors.New("not a positive multiple of half a U")
	ErrUnknownShape   = errors.New("unknown rack shape")
	ErrUnknownDepth   = errors.New("unknown item depth")
	ErrUnknownRail    = errors.New("unknown rail")
	ErrFullOnTwoPosts = errors.New("a full-depth item needs a 4-posts rack")
	ErrNoRearRail     = errors.New("a 2-posts rack has no rear rail")
	ErrSpan           = errors.New("span must cover at least half a U")
	ErrOutOfBounds    = errors.New("placement is outside the rack")
)

// ConflictError reports that the candidate shares a rail and a U range with
// existing[Index].
type ConflictError struct {
	Index    int
	Occupant Occupant
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("conflicts with occupant %d at %s", e.Index, e.Occupant.RangeLabel())
}

// CanPlace reports whether candidate may be mounted in a rack of the given
// height (in half-U units: a 42U rack is 84) and shape, next to the existing
// occupants. A nil error means yes; otherwise the error says why not.
//
// existing is trusted as already placed and is only checked for conflicts. To
// move an item within its rack, leave its current placement out of existing.
func CanPlace(height HalfU, shape Shape, existing []Occupant, candidate Occupant) error {
	if err := checkShape(shape); err != nil {
		return err
	}
	switch candidate.Depth {
	case DepthFull:
		if shape == TwoPosts {
			return ErrFullOnTwoPosts
		}
	case DepthHalf:
		switch candidate.Rail {
		case RailFront:
		case RailRear:
			if shape == TwoPosts {
				return ErrNoRearRail
			}
		default:
			return fmt.Errorf("%w: %d", ErrUnknownRail, candidate.Rail)
		}
	default:
		return fmt.Errorf("%w: %d", ErrUnknownDepth, candidate.Depth)
	}
	if candidate.Span < 1 {
		return ErrSpan
	}
	// Positions are 1-based, so the top unit Un ends at height+U. Comparing the
	// span to the room left, rather than the end to the top, cannot overflow.
	if candidate.Start < U || candidate.Span > height+U-candidate.Start {
		return fmt.Errorf("%w: %s in a %vU rack", ErrOutOfBounds, candidate.RangeLabel(), height.Float())
	}
	for i, o := range existing {
		if sharesRail(o, candidate) && o.Start < candidate.end() && candidate.Start < o.end() {
			return &ConflictError{Index: i, Occupant: o}
		}
	}
	return nil
}

// CanPlaceZeroU reports whether a 0U item may be mounted on the frame of a
// rack of the given shape. 0U is off the U grid: it has no position, takes no
// rail and conflicts with nothing, so any number fit on any rack and none of
// them ever appears among CanPlace's occupants. Only a power-supply has this
// mount; holding other items to that is the caller's job, as this package
// does not know item kinds.
func CanPlaceZeroU(shape Shape) error { return checkShape(shape) }

func checkShape(shape Shape) error {
	if shape != TwoPosts && shape != FourPosts {
		return fmt.Errorf("%w: %d", ErrUnknownShape, shape)
	}
	return nil
}

// sharesRail reports whether a and b have a rail in common.
func sharesRail(a, b Occupant) bool {
	return a.Depth == DepthFull || b.Depth == DepthFull || a.Rail == b.Rail
}
