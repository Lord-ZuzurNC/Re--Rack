package placement

import (
	"errors"
	"math"
	"testing"
)

// u converts a human U value known to be valid.
func u(human float64) HalfU {
	h, err := ParseHalfU(human)
	if err != nil {
		panic(err)
	}
	return h
}

func front(start, span float64) Occupant {
	return Occupant{Start: u(start), Span: u(span), Depth: DepthHalf, Rail: RailFront}
}

func rear(start, span float64) Occupant {
	return Occupant{Start: u(start), Span: u(span), Depth: DepthHalf, Rail: RailRear}
}

func through(start, span float64) Occupant {
	return Occupant{Start: u(start), Span: u(span), Depth: DepthFull}
}

func TestParseHalfU(t *testing.T) {
	ok := []struct {
		human float64
		want  HalfU
	}{
		{0.5, 1},
		{1, 2},
		{1.5, 3},
		{12, 24},
		{12.5, 25},
		{48, 96},
		{maxHalfU / 2, maxHalfU},
	}
	for _, c := range ok {
		got, err := ParseHalfU(c.human)
		if err != nil || got != c.want {
			t.Errorf("ParseHalfU(%v) = %d, %v; want %d", c.human, got, err, c.want)
		}
		if back := got.Float(); back != c.human {
			t.Errorf("HalfU(%d).Float() = %v; want %v", got, back, c.human)
		}
	}

	bad := []float64{
		12.25, 12.75, 0.25, 0.49, 1.0000001,
		0, -0.5, -1, -12.5,
		maxHalfU/2 + 0.5, 1e300,
		math.NaN(), math.Inf(1), math.Inf(-1),
	}
	for _, human := range bad {
		got, err := ParseHalfU(human)
		if !errors.Is(err, ErrNotHalfU) || got != 0 {
			t.Errorf("ParseHalfU(%v) = %d, %v; want 0, ErrNotHalfU", human, got, err)
		}
	}
}

func TestPowerSupplyAt(t *testing.T) {
	if got, want := PowerSupplyAt(u(3), u(1)), rear(3, 1); got != want {
		t.Errorf("PowerSupplyAt = %+v; want %+v", got, want)
	}
}

func TestCanPlace(t *testing.T) {
	const rackU = 12 // every case uses a 12U rack
	cases := []struct {
		name      string
		shape     Shape
		existing  []Occupant
		candidate Occupant
		want      error // nil: legal; matched with errors.Is
		conflict  int   // index expected in the ConflictError, or -1
	}{
		// Empty rack, bounds.
		{"1U at U1, empty 4-posts", FourPosts, nil, front(1, 1), nil, -1},
		{"1U at U1, empty 2-posts", TwoPosts, nil, front(1, 1), nil, -1},
		{"half-U item at U1", FourPosts, nil, front(1, 0.5), nil, -1},
		{"1U at the top unit", FourPosts, nil, front(rackU, 1), nil, -1},
		{"half-U item in the top half-U", FourPosts, nil, front(rackU+0.5, 0.5), nil, -1},
		{"item filling the whole rack", FourPosts, nil, through(1, rackU), nil, -1},
		{"below U1", FourPosts, nil, front(0.5, 1), ErrOutOfBounds, -1},
		{"1U at top half-U sticks out", FourPosts, nil, front(rackU+0.5, 1), ErrOutOfBounds, -1},
		{"2U at the top unit sticks out", FourPosts, nil, front(rackU, 2), ErrOutOfBounds, -1},
		{"starts above the rack", FourPosts, nil, front(rackU+1, 1), ErrOutOfBounds, -1},
		{"taller than the rack", FourPosts, nil, front(1, rackU+0.5), ErrOutOfBounds, -1},
		{"absurd start does not overflow", FourPosts, nil,
			Occupant{Start: math.MaxInt, Span: 2}, ErrOutOfBounds, -1},
		{"absurd span does not overflow", FourPosts, nil,
			Occupant{Start: U, Span: math.MaxInt}, ErrOutOfBounds, -1},
		{"zero start", FourPosts, nil, Occupant{Start: 0, Span: 2}, ErrOutOfBounds, -1},
		{"negative start", FourPosts, nil, Occupant{Start: -2, Span: 2}, ErrOutOfBounds, -1},
		{"zero span", FourPosts, nil, Occupant{Start: U, Span: 0}, ErrSpan, -1},
		{"negative span", FourPosts, nil, Occupant{Start: 4, Span: -2}, ErrSpan, -1},

		// Malformed enums.
		{"unknown shape", Shape(2), nil, front(1, 1), ErrUnknownShape, -1},
		{"negative shape", Shape(-1), nil, front(1, 1), ErrUnknownShape, -1},
		{"unknown depth", FourPosts, nil,
			Occupant{Start: U, Span: 2, Depth: Depth(2)}, ErrUnknownDepth, -1},
		{"unknown rail", FourPosts, nil,
			Occupant{Start: U, Span: 2, Rail: Rail(2)}, ErrUnknownRail, -1},
		{"unknown rail, 2-posts", TwoPosts, nil,
			Occupant{Start: U, Span: 2, Rail: Rail(2)}, ErrUnknownRail, -1},
		{"full ignores its rail", FourPosts, nil,
			Occupant{Start: U, Span: 2, Depth: DepthFull, Rail: Rail(9)}, nil, -1},

		// Shape rules.
		{"full on empty 2-posts", TwoPosts, nil, through(1, 1), ErrFullOnTwoPosts, -1},
		{"full on occupied 2-posts", TwoPosts, []Occupant{front(5, 1)}, through(1, 1),
			ErrFullOnTwoPosts, -1},
		{"full on 2-posts, rail set to rear", TwoPosts, nil,
			Occupant{Start: U, Span: 2, Depth: DepthFull, Rail: RailRear},
			ErrFullOnTwoPosts, -1},
		{"full on 4-posts", FourPosts, nil, through(1, 2), nil, -1},
		{"rear rail on 2-posts", TwoPosts, nil, rear(1, 1), ErrNoRearRail, -1},
		{"rear rail on 4-posts", FourPosts, nil, rear(1, 1), nil, -1},
		{"U-mounted power-supply on 4-posts", FourPosts, nil, PowerSupplyAt(u(1), u(1)), nil, -1},
		{"U-mounted power-supply on 2-posts", TwoPosts, nil, PowerSupplyAt(u(1), u(1)), ErrNoRearRail, -1},

		// Same rail.
		{"apart on the same rail", FourPosts, []Occupant{front(1, 1)}, front(5, 2), nil, -1},
		{"directly above, same rail", FourPosts, []Occupant{front(2, 1)}, front(3, 1), nil, -1},
		{"directly below, same rail", FourPosts, []Occupant{front(2, 1)}, front(1, 1), nil, -1},
		{"same slot, same rail", FourPosts, []Occupant{front(2, 1)}, front(2, 1), nil, 0},
		{"same slot, 2-posts", TwoPosts, []Occupant{front(2, 1)}, front(2, 1), nil, 0},
		{"same slot, rear rail", FourPosts, []Occupant{rear(2, 1)}, rear(2, 1), nil, 0},
		{"overlaps from below", FourPosts, []Occupant{front(3, 2)}, front(2, 2), nil, 0},
		{"overlaps from above", FourPosts, []Occupant{front(3, 2)}, front(4, 2), nil, 0},
		{"contains the occupant", FourPosts, []Occupant{front(3, 1)}, front(2, 4), nil, 0},
		{"inside the occupant", FourPosts, []Occupant{front(2, 4)}, front(3, 1), nil, 0},
		{"reports the first conflicting occupant", FourPosts,
			[]Occupant{front(1, 1), rear(4, 1), front(4, 1), front(5, 1)}, front(4, 2), nil, 2},
		{"gap exactly its size", FourPosts, []Occupant{front(1, 2), front(5, 2)}, front(3, 2), nil, -1},
		{"gap half a U too small", FourPosts, []Occupant{front(1, 2), front(4.5, 2)}, front(3, 2), nil, 1},

		// Opposite rails.
		{"same slot, opposite rails", FourPosts, []Occupant{front(2, 1)}, rear(2, 1), nil, -1},
		{"same slot, opposite rails, swapped", FourPosts, []Occupant{rear(2, 1)}, front(2, 1), nil, -1},

		// Front-to-rear takes both rails.
		{"full over a front item", FourPosts, []Occupant{front(2, 1)}, through(2, 1), nil, 0},
		{"full over a rear item", FourPosts, []Occupant{rear(2, 1)}, through(1, 2), nil, 0},
		{"front item over a full", FourPosts, []Occupant{through(2, 1)}, front(2, 1), nil, 0},
		{"rear item over a full", FourPosts, []Occupant{through(2, 1)}, rear(2, 1), nil, 0},
		{"full over a full", FourPosts, []Occupant{through(2, 2)}, through(3, 2), nil, 0},
		{"full above a front item", FourPosts, []Occupant{front(2, 1)}, through(3, 1), nil, -1},
		{"full below a rear item", FourPosts, []Occupant{rear(2, 1)}, through(1, 1), nil, -1},
		{"existing full with a stray rear rail still blocks the front", FourPosts,
			[]Occupant{{Start: 4, Span: 2, Depth: DepthFull, Rail: RailRear}}, front(2, 1), nil, 0},

		// Half-U offsets: a 1U item at U1.5 covers U1.5-U2.5.
		{"U1.5-U2.5 against U2-U3", FourPosts, []Occupant{front(2, 1)}, front(1.5, 1), nil, 0},
		{"U2-U3 against U1.5-U2.5", FourPosts, []Occupant{front(1.5, 1)}, front(2, 1), nil, 0},
		{"U2.5-U3.5 against U2-U3", FourPosts, []Occupant{front(2, 1)}, front(2.5, 1), nil, 0},
		{"U1.5-U2.5 below U2.5-U3.5", FourPosts, []Occupant{front(2.5, 1)}, front(1.5, 1), nil, -1},
		{"U2.5-U3.5 above U1.5-U2.5", FourPosts, []Occupant{front(1.5, 1)}, front(2.5, 1), nil, -1},
		{"U1-U1.5 below U1.5-U2.5", FourPosts, []Occupant{front(1.5, 1)}, front(1, 0.5), nil, -1},
		{"U1-U2 against U1.5-U2.5", FourPosts, []Occupant{front(1.5, 1)}, front(1, 1), nil, 0},
		{"half-U item in a half-U gap", FourPosts,
			[]Occupant{front(1, 1), front(2.5, 1)}, front(2, 0.5), nil, -1},
		{"1U item in a half-U gap", FourPosts,
			[]Occupant{front(1, 1), front(2.5, 1)}, front(2, 1), nil, 1},
		{"U1.5-U2.5 against U2-U3, opposite rail", FourPosts, []Occupant{front(2, 1)}, rear(1.5, 1), nil, -1},
		{"full U1.5-U2.5 against rear U2-U3", FourPosts, []Occupant{rear(2, 1)}, through(1.5, 1), nil, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CanPlace(u(rackU), c.shape, c.existing, c.candidate)
			var conflict *ConflictError
			switch {
			case c.conflict >= 0:
				if !errors.As(err, &conflict) {
					t.Fatalf("got %v; want a conflict with occupant %d", err, c.conflict)
				}
				if conflict.Index != c.conflict || conflict.Occupant != c.existing[c.conflict] {
					t.Errorf("conflict with %d (%+v); want %d", conflict.Index, conflict.Occupant, c.conflict)
				}
			case c.want == nil:
				if err != nil {
					t.Errorf("got %v; want legal", err)
				}
			case !errors.Is(err, c.want) || errors.As(err, &conflict):
				t.Errorf("got %v; want %v", err, c.want)
			}
		})
	}
}

// The checks run in a fixed order, so the reason reported is stable when
// several apply.
func TestCanPlaceReasonOrder(t *testing.T) {
	blocked := []Occupant{through(1, 12)}
	cases := []struct {
		name      string
		shape     Shape
		candidate Occupant
		want      error
	}{
		{"shape before depth", Shape(5), Occupant{Depth: Depth(5)}, ErrUnknownShape},
		{"2-posts before span", TwoPosts, Occupant{Depth: DepthFull}, ErrFullOnTwoPosts},
		{"no rear rail before bounds", TwoPosts, Occupant{Start: 99, Span: 2, Rail: RailRear}, ErrNoRearRail},
		{"span before bounds", FourPosts, Occupant{Start: 99}, ErrSpan},
		{"bounds before conflict", FourPosts, front(12, 2), ErrOutOfBounds},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := CanPlace(u(12), c.shape, blocked, c.candidate); !errors.Is(err, c.want) {
				t.Errorf("got %v; want %v", err, c.want)
			}
		})
	}
}

func TestErrorMessages(t *testing.T) {
	err := CanPlace(u(12), FourPosts, []Occupant{front(1, 1), front(2.5, 1.5)}, front(3, 1))
	if got, want := err.Error(), "conflicts with occupant 1 at U2.5–U3"; got != want {
		t.Errorf("conflict message %q; want %q", got, want)
	}
	err = CanPlace(u(12), FourPosts, nil, front(11.5, 2))
	if got, want := err.Error(), "placement is outside the rack: U11.5–U13 in a 12U rack"; got != want {
		t.Errorf("bounds message %q; want %q", got, want)
	}
}

// A rack filled front and rear, the M4 "done when": every slot taken, nothing
// more fits on either rail, and 0U mounts are unaffected.
func TestFullRack(t *testing.T) {
	const rackU = 6
	var placed []Occupant
	for pos := 1.0; pos <= rackU; pos++ {
		for _, o := range []Occupant{front(pos, 1), rear(pos, 1)} {
			if err := CanPlace(u(rackU), FourPosts, placed, o); err != nil {
				t.Fatalf("filling %+v: %v", o, err)
			}
			placed = append(placed, o)
		}
	}
	for pos := 1.0; pos <= rackU+0.5; pos += 0.5 {
		for _, o := range []Occupant{front(pos, 0.5), rear(pos, 0.5), through(pos, 0.5)} {
			var conflict *ConflictError
			if err := CanPlace(u(rackU), FourPosts, placed, o); !errors.As(err, &conflict) {
				t.Errorf("%+v in a full rack: got %v; want a conflict", o, err)
			}
		}
	}
	for i := 0; i < 3; i++ {
		if err := CanPlaceZeroU(FourPosts); err != nil {
			t.Errorf("0U mount %d on a full rack: %v", i, err)
		}
	}
}

func TestCanPlaceZeroU(t *testing.T) {
	for _, shape := range []Shape{TwoPosts, FourPosts} {
		// Stateless: any number coexist.
		for i := 0; i < 3; i++ {
			if err := CanPlaceZeroU(shape); err != nil {
				t.Errorf("0U mount %d on shape %d: %v", i, shape, err)
			}
		}
	}
	for _, shape := range []Shape{-1, 2} {
		if err := CanPlaceZeroU(shape); !errors.Is(err, ErrUnknownShape) {
			t.Errorf("0U on shape %d: got %v; want ErrUnknownShape", shape, err)
		}
	}
}

func TestRangeLabel(t *testing.T) {
	for _, tc := range []struct {
		start, span HalfU
		want        string
	}{
		{10, 4, "U5–U6"},
		{42, 2, "U21"},
		{11, 1, "U5.5"},
		{11, 2, "U5.5–U6"},
	} {
		if got := (Occupant{Start: tc.start, Span: tc.span}).RangeLabel(); got != tc.want {
			t.Errorf("RangeLabel(%v, %v) = %q, want %q", tc.start, tc.span, got, tc.want)
		}
	}
}
