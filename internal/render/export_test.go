package render

import (
	"math"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestReadFilter(t *testing.T) {
	two, half := 2.0, 0.5
	for _, tt := range []struct {
		q    string
		want Filter
		err  string
	}{
		{"", Filter{}, ""},
		{"project=3&tag=+a::srv+&name=+db+&free_u=2&power=0.5&reservation=active&building=1", Filter{Project: 3, Tag: "a::srv", Name: "db", FreeU: &two, Power: &half, Reservation: ResActive}, ""},
		{"reservation=none", Filter{Reservation: ResNone}, ""},
		{"reservation=upcoming", Filter{Reservation: ResUpcoming}, ""},
		{"reservation=expired", Filter{Reservation: ResExpired}, ""},
		{"reservation=bogus", Filter{}, ""},
		{"project=x", Filter{}, `project "x" is not a project id`},
		{"project=-1", Filter{}, `project "-1" is not a project id`},
		{"free_u=x", Filter{}, ""},
		{"power=-5", Filter{}, ""},
		{"power=NaN", Filter{}, ""},
		{"power=x", Filter{}, `power "x" is not a number`},
	} {
		q, _ := url.ParseQuery(tt.q)
		got, err := ReadFilter(q)
		if tt.err != "" {
			if err == nil || err.Error() != tt.err {
				t.Errorf("%s: err %v, want %s", tt.q, err, tt.err)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v %v, want %+v", tt.q, got, err, tt.want)
		}
	}
}

func TestRowAndStandalone(t *testing.T) {
	a := drawing(100, 50, `<rect id="a"/>`, []Label{{"A&<b>", 10, 0, 60, 20, ""}})
	b := drawing(30, 80, `<rect id="b"/>`, []Label{{"bb", 0, 10, 30, 40, "#fff"}})
	r := Row([]Drawing{a, b})
	if r.W != 100+RowGap+30 || r.H != 80 {
		t.Fatalf("size %gx%g", r.W, r.H)
	}
	if want := []Label{{"A&<b>", 10, 0, 60, 20, ""}, {"bb", 140, 10, 30, 40, "#fff"}}; !reflect.DeepEqual(r.Labels, want) {
		t.Errorf("labels %+v", r.Labels)
	}
	if want := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 170 80"><g transform="translate(0 0)"><rect id="a"/></g><g transform="translate(140 0)"><rect id="b"/></g></svg>`; string(r.SVG) != want {
		t.Errorf("svg %s", r.SVG)
	}
	// A&<b>: 5 runes in 60 wide, 0.7·20 = 14 high: 14 < 60/3 = 20. bb, an item's name, bold in its
	// Ink: ItemFont(40) ≈ 18.33 < 30/1.2 = 25.
	got := string(Standalone(r))
	want := `<svg xmlns="http://www.w3.org/2000/svg" width="170" height="80" viewBox="0 0 170 80">` +
		`<g transform="translate(0 0)"><rect id="a"/></g><g transform="translate(140 0)"><rect id="b"/></g>` +
		`<text x="40" y="14.9" font-size="14" font-family="sans-serif" text-anchor="middle" fill="#333">A&amp;&lt;b&gt;</text>` +
		`<text x="155" y="36.42" font-size="18.33" font-family="sans-serif" font-weight="bold" text-anchor="middle" fill="#fff">bb</text></svg>`
	if got != want {
		t.Errorf("standalone\n got %s\nwant %s", got, want)
	}
	if e := Row(nil); e.W != 0 || e.H != 0 || len(e.Labels) != 0 {
		t.Errorf("empty row %+v", e)
	}
	// A drawing keeps its body: FloorPlan's SVG is the standalone one, less the text.
	p := FloorPlan(Plan{})
	if s := string(Standalone(p)); !strings.Contains(s, strings.TrimSuffix(strings.SplitN(string(p.SVG), ">", 2)[1], "</svg>")) {
		t.Errorf("plan body lost: %s", s)
	}
}

// ItemFont is rack-view's clamp(11px, 45cqh, 22px) at 12px a U, in drawing units.
func TestItemFont(t *testing.T) {
	for h, want := range map[float64]float64{U / 2: 10, U: 11.0 / 12 * U, 1.5 * U: 11.0 / 12 * U, 2 * U: 11.0 / 12 * U, 4 * U: 36, 10 * U: 22.0 / 12 * U} {
		if got := ItemFont(h); math.Abs(got-want) > 1e-9 {
			t.Errorf("ItemFont(%g) = %g, want %g", h, got, want)
		}
	}
}
