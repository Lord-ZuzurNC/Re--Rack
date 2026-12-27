package render

import (
	"math"
	"strings"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// A name too long for its box shrinks to the box: 4 runes at 0.6 em in 12
// wide is 12/2.4 = 5, under the 0.7·20 = 14 a short name would get.
func TestStandaloneWidthCapsFont(t *testing.T) {
	got := string(Standalone(drawing(12, 20, "", []Label{{"abcd", 0, 0, 12, 20, ""}})))
	if want := `<text x="6" y="11.75" font-size="5" `; !strings.Contains(got, want) {
		t.Errorf("got %s, want %s", got, want)
	}
}

// At 30° every corner of the 600 x 1000 footprint is the extreme of one axis,
// so the box is the rotated rectangle's: half-sizes 300cos+500sin, 300sin+500cos.
func TestRackBoxTurned(t *testing.T) {
	cos, sin := math.Sqrt(3)/2, 0.5
	hx, hy := 300*cos+500*sin, 300*sin+500*cos
	lo, hi := rackBox(models.Point{X: 1000, Y: 2000}, 30)
	for _, c := range []struct{ got, want float64 }{
		{lo.X, 1000 - hx}, {lo.Y, 2000 - hy}, {hi.X, 1000 + hx}, {hi.Y, 2000 + hy},
	} {
		if math.Abs(c.got-c.want) > 1e-9 {
			t.Fatalf("rackBox 30° = %v %v, want half-sizes %g %g", lo, hi, hx, hy)
		}
	}
}

// A 2U rear-only item's ghost on the front face is one U high, centred on
// the item's slot: U3-4 of 6 spans y 90-130, so the label sits at 100.
func TestRackGhostLabelCentred(t *testing.T) {
	three := 3.0
	rack := Obj{Kind: models.KindRack, ID: 9, Name: "r", Height: 6, Shape: "4-posts"}
	g := Obj{Kind: models.KindServer, ID: 1, Name: "g", UPosition: &three, SizeU: 2, Rails: []string{"rear"}}
	for _, l := range Rack(rack, []Obj{g}, Scope{}, nil).Labels {
		if l.Text == "g · rear" {
			if want := (Label{"g · rear", 0, 100, FaceW, U, "#555"}); l != want {
				t.Errorf("ghost %+v, want %+v", l, want)
			}
			return
		}
	}
	t.Error("no ghost label")
}

// free_u is a minimum: a rack with exactly that many free U passes.
func TestMatchesFreeUInclusive(t *testing.T) {
	two := 2.0
	r := Obj{Kind: models.KindRack, ID: 7}
	if !Matches(r, Filter{FreeU: &two}, nil, map[uint]float64{7: 2}, "2026-06-15") {
		t.Error("2 U free should pass free_u=2")
	}
}

// A relation tag counts only for a project that exists under that tag.
func TestMatchesRelationTagNeedsProject(t *testing.T) {
	r := Obj{Kind: models.KindRack, ID: 7, Tags: []string{models.RelationTag(models.KindRack, "alpha")}}
	f := Filter{Tag: "alpha"}
	if !Matches(r, f, []Project{{ID: 1, Tag: "alpha"}}, nil, "2026-06-15") {
		t.Error("relation tag of an existing project should match")
	}
	if Matches(r, f, []Project{{ID: 1, Tag: "beta"}}, nil, "2026-06-15") {
		t.Error("relation tag without its project should not match")
	}
}
