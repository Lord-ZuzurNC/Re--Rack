package pdf

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/render"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-3 }

func TestLayout(t *testing.T) {
	for _, c := range []struct {
		name string
		ds   []render.Drawing
		want []Placed
	}{
		{"wide: fills the width", []render.Drawing{{W: 1000, H: 500}}, []Placed{{42.519685, 66.519685, 0.510241}}},
		{"tall: fills the height, centred", []render.Drawing{{W: 100, H: 1000}}, []Placed{{260.997469, 66.519685, 0.732851}}},
		{"two racks, one column each", []render.Drawing{{W: 350, H: 930}, {W: 350, H: 930}}, []Placed{{42.519685, 66.519685, 0.711772}, {303.64, 66.519685, 0.711772}}},
	} {
		got := Layout(View{Drawings: c.ds})
		for i, p := range got {
			if !near(p.X0, c.want[i].X0) || !near(p.Y0, c.want[i].Y0) || !near(p.K, c.want[i].K) {
				t.Errorf("%s: %d: %+v, want %+v", c.name, i, p, c.want[i])
			}
		}
	}
	if x, y := (Placed{10, 20, 2}).At(3, 4); x != 16 || y != 28 {
		t.Fatal(x, y)
	}
}

func TestFontSize(t *testing.T) {
	for _, c := range []struct {
		text       string
		w, h, want float64
	}{
		{"ab", 100, 100, 9},        // capped
		{"ab", 100, 10, 7},         // 70% of the height
		{"abcdefghij", 30, 100, 5}, // 30 / (0.6 * 10)
		{"abcdefghij", 18, 100, 3}, // exactly the minimum
		{"abcdefghij", 17.9, 100, 0},
		{"éé", 6, 100, 5}, // runes, not bytes
	} {
		if got := FontSize(c.text, c.w, c.h); !near(got, c.want) {
			t.Errorf("%q in %gx%g: %g, want %g", c.text, c.w, c.h, got, c.want)
		}
	}
}

func TestLabelTop(t *testing.T) {
	// The spike's formula: centre - 0.6·fs - 0.145·fs.
	if got := LabelTop(100, 40, 10); !near(got, 100+20-6-1.45) {
		t.Fatal(got)
	}
}

// testDoc is a report with a rack page (two racks) and a floor page whose
// labels are all single words, so pdftotext finds each one whole.
func testDoc() (Doc, []View) {
	five, one, thirty := 5.0, 1.0, 30.0
	projects := []render.Project{{ID: 1, Color: "dark-blue"}, {ID: 2, Color: "pink"}}
	srv := func(id uint, name string, project uint, u *float64, size int, rails ...string) render.Obj {
		return render.Obj{Kind: models.KindServer, ID: id, Name: name, ProjectID: project, UPosition: u, SizeU: size, Rails: rails}
	}
	contents := []render.Obj{srv(1, "alpha", 1, &five, 2, "front", "rear"), srv(2, "beta", 2, &one, 1, "front"), srv(3, "gamma", 1, &thirty, 4, "rear"),
		{Kind: models.KindPowerSupply, ID: 4, Name: "delta", SizeU: 1}} // no project, 0U
	in := render.Scope{Items: map[string]bool{"server:1": true, "server:2": true, "server:3": true, "power-supply:4": true}}
	r1 := render.Rack(render.Obj{Kind: models.KindRack, ID: 1, Name: "r1", Height: 42, Shape: "4-posts"}, contents, in, projects)
	twoPost := render.Obj{Kind: models.KindRack, ID: 2, Name: "r2", Height: 12, Shape: "2-posts"}
	r2 := render.Rack(twoPost, nil, in, projects)
	r2 = render.WithClaims(r2, twoPost, nil, []render.Obj{srv(42, "proposal", 1, &five, 1, "front")})
	x, y := 1500.0, 1200.0
	plan := render.FloorPlan(render.Plan{
		Rooms:      []models.Room{{Base: models.Base{ID: 1, Name: "Lab"}, Shape: models.Shape{Corners: []models.Point{{X: 0, Y: 0}, {X: 6000, Y: 0}, {X: 6000, Y: 3000}, {X: 0, Y: 3000}}}}},
		RackSpaces: []models.RackSpace{{Base: models.Base{ID: 1, Name: "rs1"}, InRoom: models.InRoom{RoomID: 1}, Position: models.Position{X: &x, Y: &y}}},
		Lit:        map[string]bool{"rack-space:1": true},
		RackIn:     map[uint]string{1: "rackone"},
	})
	plan.Labels = append(plan.Labels, render.Label{Text: "skipped", W: 10, H: 10}) // under minFS: left out
	views := []View{{Title: "Racks", Drawings: []render.Drawing{r1, r2}}, {Title: "Floor", Drawings: []render.Drawing{plan}}}
	return Doc{
		Title: "Test report",
		Lines: []string{"Generated somewhere"},
		Tables: []Table{
			{Title: "Things", Header: []string{"Name", "Kind"}, Rows: [][]string{{"thingone", "server"}}},
			{Title: "Nothing", Header: []string{"x"}, Empty: "nonehere"},
		},
		Chapters: []Chapter{{Title: "Chapterone", Tables: []Table{{Title: "Items", Header: []string{"Name"}, Rows: [][]string{{"itemrow"}}}}, Views: views}},
	}, views
}

type word struct {
	text           string
	page           int
	x1, y1, x2, y2 float64
}

func words(t *testing.T, path string) []word {
	out, err := exec.Command("pdftotext", "-bbox", path, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`xMin="([\d.]+)" yMin="([\d.]+)" xMax="([\d.]+)" yMax="([\d.]+)">([^<]+)<`)
	var ws []word
	for i, page := range strings.Split(string(out), "<page ")[1:] {
		for _, m := range re.FindAllStringSubmatch(page, -1) {
			f := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
			ws = append(ws, word{m[5], i + 1, f(m[1]), f(m[2]), f(m[3]), f(m[4])})
		}
	}
	return ws
}

func raster(t *testing.T, path string, page int) image.Image {
	prefix := filepath.Join(t.TempDir(), "p")
	n := strconv.Itoa(page)
	if err := exec.Command("pdftoppm", "-r", "144", "-png", "-singlefile", "-f", n, "-l", n, path, prefix).Run(); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(prefix + ".png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// TestBuildRendered renders the PDF and measures it, as the spike did: every
// label is real text whose glyph box sits inside its box, centred within 1 pt,
// and every rack item's color stripe is where the formula puts it: its color
// 1.5 pt inside each corner, not 1.5 pt outside each edge.
func TestBuildRendered(t *testing.T) {
	for _, tool := range []string{"pdftotext", "pdftoppm"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed (poppler-utils)", tool)
		}
	}
	doc, views := testDoc()
	b, err := Build(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatal("not a PDF")
	}
	path := filepath.Join(t.TempDir(), "r.pdf")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	ws := words(t, path)
	// find is the word text on page nearest to (x, y): a label such as
	// "Front" repeats, once per rack.
	find := func(text string, page int, x, y float64) (word, bool) {
		var best word
		d := math.Inf(1)
		for _, w := range ws {
			if dd := math.Hypot((w.x1+w.x2)/2-x, (w.y1+w.y2)/2-y); w.text == text && w.page == page && dd < d {
				best, d = w, dd
			}
		}
		return best, !math.IsInf(d, 1)
	}
	for text, page := range map[string]int{"Test": 1, "thingone": 1, "nonehere": 1, "Chapterone": 2, "itemrow": 2, "Racks": 3, "Floor": 4} {
		if _, ok := find(text, page, 0, 0); !ok {
			t.Errorf("%q not on page %d", text, page)
		}
	}

	checked := 0
	for vi, v := range views {
		page := 3 + vi
		img := raster(t, path, page)
		const dpi = 144.0 / 72
		at := func(x, y float64) [3]int {
			r, g, b, _ := img.At(int(x*dpi), int(y*dpi)).RGBA()
			return [3]int{int(r >> 8), int(g >> 8), int(b >> 8)}
		}
		like := func(c [3]int, hex string) bool {
			v, _ := strconv.ParseUint(hex[1:], 16, 32)
			want := [3]int{int(v >> 16 & 0xff), int(v >> 8 & 0xff), int(v & 0xff)}
			for i := range c {
				if math.Abs(float64(c[i]-want[i])) >= 12 {
					return false
				}
			}
			return true
		}
		for di, p := range Layout(v) {
			for _, l := range v.Drawings[di].Labels {
				if strings.Contains(l.Text, " ") {
					continue // pdftotext splits it into words
				}
				x1, y1 := p.At(l.X, l.Y)
				x2, y2 := p.At(l.X+l.W, l.Y+l.H)
				w, ok := find(l.Text, page, (x1+x2)/2, (y1+y2)/2)
				if l.Text == "skipped" {
					if ok {
						t.Error("a label too small to read was drawn")
					}
					continue
				}
				if !ok {
					t.Errorf("page %d: label %q not found", page, l.Text)
					continue
				}
				dx, dy := (w.x1+w.x2)/2-(x1+x2)/2, (w.y1+w.y2)/2-(y1+y2)/2
				inside := w.x1 >= x1 && w.x2 <= x2 && w.y1 >= y1 && w.y2 <= y2
				t.Logf("page %d %-8s box [%.2f,%.2f]-[%.2f,%.2f] glyphs [%.2f,%.2f]-[%.2f,%.2f] centre off (%.2f,%.2f)", page, l.Text, x1, y1, x2, y2, w.x1, w.y1, w.x2, w.y2, dx, dy)
				if !inside || math.Abs(dx) >= 1 || math.Abs(dy) >= 1 {
					t.Errorf("page %d: %q glyphs off their box", page, l.Text)
				}
				checked++
			}
		}
		// Each rack item's fill: its whole label box, its project's color or the no-project grey.
		fills := map[string]string{"alpha": "#1565c0", "beta": "#ec407a", "gamma": "#1565c0", "delta": render.NoProject}
		for di, p := range Layout(v) {
			for _, l := range v.Drawings[di].Labels {
				hex, ok := fills[l.Text]
				if !ok {
					continue
				}
				x1, y1 := p.At(l.X, l.Y)
				x2, y2 := p.At(l.X+l.W, l.Y+l.H)
				const in, out = 1.5, 1.5
				for _, q := range [][2]float64{{x1 + in, y1 + in}, {x2 - in, y1 + in}, {x1 + in, y2 - in}, {x2 - in, y2 - in}} {
					if !like(at(q[0], q[1]), hex) {
						t.Errorf("%s: %v inside its fill is %v", l.Text, q, at(q[0], q[1]))
					}
				}
				mx, my := (x1+x2)/2, (y1+y2)/2
				for _, q := range [][2]float64{{x1 - out, my}, {x2 + out, my}, {mx, y1 - out}, {mx, y2 + out}} {
					if like(at(q[0], q[1]), hex) {
						t.Errorf("%s: %v outside its fill is its color", l.Text, q)
					}
				}
				checked++
			}
		}
		if vi == 1 { // the lit rack-space: its fill inside its corners, not outside
			p := Layout(v)[0]
			l := v.Drawings[0].Labels[1] // the rack-space's 600 mm square, centred on it
			cx, cy := p.At(l.X+l.W/2, l.Y+l.H/2)
			hw, hh := 300*p.K, 500*p.K
			for _, q := range [][2]float64{{cx - hw + 1.5, cy - hh + 3}, {cx + hw - 1.5, cy + hh - 1.5}} {
				if !like(at(q[0], q[1]), "#c4c9cf") {
					t.Errorf("rack-space fill missing at %v: %v", q, at(q[0], q[1]))
				}
			}
			if like(at(cx, cy+hh+1.5), "#c4c9cf") || like(at(cx+hw+1.5, cy), "#c4c9cf") {
				t.Error("rack-space fill outside it")
			}
			checked++
		}
	}
	if checked != 7+1+2+4+1+2+54 { // +1 for #42 on the single-face rack
		// +2: delta's label and fill; +54: the U rulers' numbers
		t.Errorf("checked %d", checked)
	}
}

// TestDocViews: a document's own views get a page each, after its tables and
// before its chapters.
func TestDocViews(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed (poppler-utils)")
	}
	_, views := testDoc()
	b, err := Build(Doc{Title: "Export", Tables: []Table{{Title: "Listed", Empty: "nothing"}}, Views: views, Chapters: []Chapter{{Title: "Afterwards"}}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "v.pdf")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	got := map[string]int{} // the first page a word is on: the footer repeats the title on every page
	for _, w := range words(t, path) {
		if got[w.text] == 0 {
			got[w.text] = w.page
		}
	}
	for text, page := range map[string]int{"Export": 1, "Listed": 1, "Racks": 2, "rackone": 3, "Afterwards": 4} {
		if got[text] != page {
			t.Errorf("%q on page %d, want %d", text, got[text], page)
		}
	}
}

func TestWidths(t *testing.T) {
	// Longest texts 4, 2 (a longer cell beyond the header ignored), 2, each
	// plus colPad 4: 8, 6, 6, so 40%, 30%, 30%.
	got := Widths(Table{Header: []string{"Name", "K", "é1"}, Rows: [][]string{{"ab", "kk", "x", "ignored"}, {"abc"}}})
	if len(got) != 3 || !near(got[0], 40) || !near(got[1], 30) || !near(got[2], 30) {
		t.Errorf("widths %v", got)
	}
}

// TestLandscape: a landscape document's pages are A4 turned.
func TestLandscape(t *testing.T) {
	if _, err := exec.LookPath("pdfinfo"); err != nil {
		t.Skip("pdfinfo not installed (poppler-utils)")
	}
	for landscape, want := range map[bool]string{true: "841.89 x 595.28", false: "595.28 x 841.89"} {
		b, err := Build(Doc{Title: "t", Landscape: landscape})
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "l.pdf")
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		if out, _ := exec.Command("pdfinfo", path).Output(); !strings.Contains(string(out), "Page size:       "+want) {
			t.Errorf("landscape %v: %s", landscape, out)
		}
	}
}

func TestNumeric(t *testing.T) {
	got := Numeric(Table{Header: []string{"Name", "Height", "Watts", "Empty", "Date", "Short"},
		Rows: [][]string{{"r1", "42U", "300 W", "", "2026-11-30", "1"}, {"5", "U7", "12.5", "", "2026-12-01"}, {"x", "", "0", ""}}})
	if want := []bool{false, true, true, false, false, true}; !slices.Equal(got, want) {
		t.Errorf("numeric %v, want %v", got, want)
	}
}

// TestFrame: the first page opens on the wordmark, a code is set in Courier,
// and every page's footer names the document and numbers the page, below the
// body (which ends at the bottom margin, where Layout puts it).
func TestFrame(t *testing.T) {
	for _, tool := range []string{"pdftotext", "pdffonts"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed (poppler-utils)", tool)
		}
	}
	doc, _ := testDoc()
	doc.Code = "TCODE"
	b, err := Build(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "f.pdf")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	ws := words(t, path)
	pages := map[int]bool{}
	for _, w := range ws {
		if w.text == "Page" && w.y1 > PageH-Margin {
			pages[w.page] = true
		}
	}
	if len(pages) != 4 {
		t.Errorf("footers on pages %v, want 1-4", pages)
	}
	for _, want := range []struct {
		text string
		page int
	}{{"Re::Rack", 1}, {"TCODE", 1}, {"1", 1}, {"4", 4}} {
		if !slices.ContainsFunc(ws, func(w word) bool { return w.text == want.text && w.page == want.page }) {
			t.Errorf("%q not on page %d", want.text, want.page)
		}
	}
	out, err := exec.Command("pdffonts", path).Output()
	if err != nil || !strings.Contains(string(out), "Courier-Bold") {
		t.Errorf("no Courier-Bold: %s %v", out, err)
	}
	if info, _ := exec.Command("pdfinfo", path).Output(); !strings.Contains(string(info), "Test report (TCODE)") {
		t.Errorf("metadata title: %s", info)
	}
}

func TestInkHex(t *testing.T) {
	for ink, want := range map[string]uint32{"#fff": 0xffffff, "#000": 0, "#555": 0x555555} {
		if got := inkHex(ink); got != want {
			t.Errorf("inkHex(%q) = %06x, want %06x", ink, got, want)
		}
	}
}
