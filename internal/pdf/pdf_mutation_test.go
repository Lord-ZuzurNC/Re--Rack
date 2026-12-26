package pdf

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/render"
)

func needPoppler(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed (poppler-utils)", tool)
		}
	}
}

func builtFile(t *testing.T, d Doc) string {
	t.Helper()
	b, err := Build(d)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "m.pdf")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// onPage is the words of ws on page, by text.
func onPage(ws []word, page int) map[string]word {
	out := map[string]word{}
	for _, w := range ws {
		if w.page == page {
			out[w.text] = w
		}
	}
	return out
}

// TestTableEmptyText: an empty table that keeps its header prints the header
// and then its Empty text; one with rows never prints Empty; an empty one
// without KeepHeader prints only Empty.
func TestTableEmptyText(t *testing.T) {
	needPoppler(t, "pdftotext")
	path := builtFile(t, Doc{Title: "Tabledoc", Tables: []Table{
		{Title: "Kept", Header: []string{"Colkept"}, Empty: "emptykept", KeepHeader: true},
		{Title: "Full", Header: []string{"Colfull"}, Rows: [][]string{{"rowfull"}}, Empty: "neverfull", KeepHeader: true},
		{Title: "Bare", Header: []string{"Colbare"}, Empty: "emptybare"},
	}})
	got := onPage(words(t, path), 1)
	for _, w := range []string{"Colkept", "emptykept", "Colfull", "rowfull", "emptybare"} {
		if _, ok := got[w]; !ok {
			t.Errorf("%q missing", w)
		}
	}
	for _, w := range []string{"neverfull", "Colbare"} {
		if _, ok := got[w]; ok {
			t.Errorf("%q printed", w)
		}
	}
	if got["Colkept"].y1 >= got["emptykept"].y1 {
		t.Error("the empty text is not under the kept header")
	}
}

// TestViewLegend: a view's legend is printed under its title; a view without
// one prints only its title (and the footer).
func TestViewLegend(t *testing.T) {
	needPoppler(t, "pdftotext")
	path := builtFile(t, Doc{Title: "Legenddoc", Views: []View{{Title: "Withlegend", Legend: "legendword"}, {Title: "Nolegend"}}})
	ws := words(t, path)
	with := onPage(ws, 2)
	if _, ok := with["Withlegend"]; !ok {
		t.Fatal("view title missing")
	}
	if l, ok := with["legendword"]; !ok || l.y1 <= with["Withlegend"].y1 {
		t.Errorf("legend missing or above the title: %+v", l)
	}
	allowed := map[string]bool{"Nolegend": true, "Re::Rack": true, "·": true, "•": true, "Legenddoc": true, "Page": true, "3": true, "of": true}
	for text := range onPage(ws, 3) {
		if !allowed[text] {
			t.Errorf("view without legend prints %q", text)
		}
	}
}

// TestViewLabelStyle: an item label (Ink set) is sized from the item font
// scaled to the page (ItemFont(h)·k, here under maxFS) and drawn bold in its
// ink; a plain label from 70% of its box, in #333.
func TestViewLabelStyle(t *testing.T) {
	needPoppler(t, "pdftotext", "pdftoppm")
	d := render.Drawing{
		SVG: []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1000 500" width="1000" height="500"><rect x="0" y="0" width="1000" height="500" fill="#fff"/></svg>`),
		W:   1000, H: 500,
		Labels: []render.Label{
			{Text: "inkbig", X: 0, Y: 0, W: 300, H: 40, Ink: "#000"}, // fs 9 (capped)
			{Text: "greybig", X: 0, Y: 100, W: 300, H: 40},           // fs 9 (capped)
			// ItemFont(10) = 10, so fs = 0.7 · (10·k/0.7) = 10k ≈ 5.1: a plain
			// label 100/7 high gets the same size.
			{Text: "sizeink", X: 500, Y: 0, W: 300, H: 10, Ink: "#000"},
			{Text: "sizectl", X: 500, Y: 100, W: 300, H: 100.0 / 7},
		},
	}
	v := View{Title: "Labels", Drawings: []render.Drawing{d}}
	k := Layout(v)[0].K
	if fs := FontSize("sizeink", 300*k, render.ItemFont(10)*k/0.7); !near(fs, 10*k) || fs >= maxFS {
		t.Fatalf("fixture: item font size %g, want %g under the cap", fs, 10*k)
	}
	path := builtFile(t, Doc{Title: "Labeldoc", Views: []View{v}})
	got := onPage(words(t, path), 2)
	for _, w := range []string{"inkbig", "greybig", "sizeink", "sizectl"} {
		if _, ok := got[w]; !ok {
			t.Fatalf("label %q not drawn", w)
		}
	}
	// Same font size: same glyph-box height, whatever the weight.
	hi, hc := got["sizeink"].y2-got["sizeink"].y1, got["sizectl"].y2-got["sizectl"].y1
	if r := hi / hc; r < 0.85 || r > 1.15 {
		t.Errorf("item label height %.2f, plain label of the same size %.2f", hi, hc)
	}
	// Centred on its box, as LabelTop places it for that size.
	p := Layout(v)[0]
	_, y1 := p.At(0, 0)
	_, y2 := p.At(0, 10)
	if c := (got["sizeink"].y1 + got["sizeink"].y2) / 2; c < y1-1 || c > y2+1 || got["sizeink"].y2-got["sizeink"].y1 > y2-y1+1 {
		t.Errorf("item label glyphs [%.2f, %.2f] off its box [%.2f, %.2f]", got["sizeink"].y1, got["sizeink"].y2, y1, y2)
	}

	img := raster(t, path, 2)
	const dpi = 144.0 / 72
	darkest := func(w word) int {
		m := 255
		for y := int(w.y1 * dpi); y <= int(w.y2*dpi); y++ {
			for x := int(w.x1 * dpi); x <= int(w.x2*dpi); x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				m = min(m, int(r>>8), int(g>>8), int(b>>8))
			}
		}
		return m
	}
	if m := darkest(got["inkbig"]); m >= 30 {
		t.Errorf("item label in #000 ink: darkest %d", m)
	}
	if m := darkest(got["greybig"]); m < 0x33-6 {
		t.Errorf("plain label in #333: darkest %d", m)
	}
}
