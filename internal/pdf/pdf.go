// Package pdf lays a report out as a PDF (DESIGN §12, §14) with gpdf: native
// tables for the lists, and for each view page its drawings embedded as
// vector SVG with their labels overlaid as native, selectable text.
//
// The overlay follows the M10 spike, measured against gpdf v1.0.20: every
// image and label is placed with Absolute(..., AbsoluteOriginPage()), so its
// position is known; an image gets one Fit option only, sized from a single
// scale, so it is never stretched; a drawing has no width/height, so a user
// unit (u, v) lands at (x0 + u·k, y0 + v·k).
package pdf

import (
	"unicode/utf8"

	"github.com/gpdf-dev/gpdf/document"
	gp "github.com/gpdf-dev/gpdf/pdf"
	"github.com/gpdf-dev/gpdf/template"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/render"
)

// Doc is a report or a view export: a title, a few lines under it, tables,
// one page per view, then chapters. Landscape turns the pages for a wide
// table; Layout places views on portrait pages, so a landscape Doc has none.
type Doc struct {
	Landscape bool
	Title     string
	Lines     []string
	Tables    []Table
	Views     []View
	Chapters  []Chapter
}

// Table is a titled table; Empty is written instead when it has no rows.
type Table struct {
	Title  string
	Header []string
	Rows   [][]string
	Empty  string
}

// Chapter starts on a new page: its title, its tables, then one page per view.
type Chapter struct {
	Title  string
	Tables []Table
	Views  []View
}

// View is one page of drawings side by side, under a title.
type View struct {
	Title    string
	Drawings []render.Drawing
}

// A4 page and the layout constants, in points.
var (
	PageW, PageH = document.A4.Width, document.A4.Height
	Margin       = 15 * 72 / 25.4
)

const (
	titleH = 24.0 // a view's title band
	gapW   = 12.0 // between two drawings of a view
	maxFS  = 9.0  // largest label font size
	minFS  = 3.0  // a label that would need less is left out
	// charW is a conservative average glyph width of the default font, in
	// font sizes, to fit a label's font size to its box.
	charW = 0.6
	// lineH is gpdf's line box, in font sizes; textNudge the spike's measured
	// correction from line box to glyph box for the default font (re-measure
	// it for any other font).
	lineH     = 1.2
	textNudge = -0.145
)

// Placed is where a drawing lands on its page: top-left x0, y0 and k points
// per drawing unit.
type Placed struct{ X0, Y0, K float64 }

// At is the page point of drawing point (u, v).
func (p Placed) At(u, v float64) (float64, float64) { return p.X0 + u*p.K, p.Y0 + v*p.K }

// Layout places v's drawings side by side in equal columns under its title,
// each scaled to fit its column (one scale for both axes) and centred in it.
func Layout(v View) []Placed {
	n := float64(len(v.Drawings))
	areaW, areaH := PageW-2*Margin, PageH-2*Margin-titleH
	colW := (areaW - gapW*(n-1)) / n
	out := make([]Placed, len(v.Drawings))
	for i, d := range v.Drawings {
		k := min(colW/d.W, areaH/d.H)
		x := Margin + float64(i)*(colW+gapW) + (colW-d.W*k)/2
		out[i] = Placed{x, Margin + titleH, k}
	}
	return out
}

// FontSize fits text in a w x h point box: at most maxFS, at most 70% of the
// box height, narrow enough by the charW estimate. 0 when under minFS.
func FontSize(text string, w, h float64) float64 {
	fs := min(maxFS, 0.7*h, w/(charW*float64(utf8.RuneCountInString(text))))
	if fs < minFS {
		return 0
	}
	return fs
}

// inkHex is a label's Ink as 0xrrggbb: DESIGN §10 only ever puts black or white text on a fill.
func inkHex(ink string) uint32 {
	if ink == "#fff" {
		return 0xffffff
	}
	return 0
}

// LabelTop is the top of the text line that centres a glyph of font size fs
// on a box spanning y to y+h.
func LabelTop(y, h, fs float64) float64 { return y + h/2 - lineH/2*fs + textNudge*fs }

// Build renders d.
func Build(d Doc) ([]byte, error) {
	size := document.A4
	if d.Landscape {
		size = size.Landscape()
	}
	doc := template.New(template.WithPageSize(size), template.WithMargins(document.UniformEdges(document.Pt(Margin))),
		template.WithMetadata(document.DocumentMetadata{Title: d.Title, Creator: "Re::Rack"}))
	page := doc.AddPage()
	page.AutoRow(func(r *template.RowBuilder) {
		r.Col(12, func(c *template.ColBuilder) {
			c.Text(d.Title, template.FontSize(18), template.Bold())
			for _, l := range d.Lines {
				c.Text(l, template.FontSize(10))
			}
		})
	})
	tables(page, d.Tables)
	for _, v := range d.Views {
		view(doc.AddPage(), v)
	}
	for _, ch := range d.Chapters {
		page = doc.AddPage()
		page.AutoRow(func(r *template.RowBuilder) {
			r.Col(12, func(c *template.ColBuilder) { c.Text(ch.Title, template.FontSize(16), template.Bold()) })
		})
		tables(page, ch.Tables)
		for _, v := range ch.Views {
			view(doc.AddPage(), v)
		}
	}
	return doc.Generate()
}

func tables(page *template.PageBuilder, ts []Table) {
	for _, t := range ts {
		page.AutoRow(func(r *template.RowBuilder) {
			r.Col(12, func(c *template.ColBuilder) {
				c.Spacer(document.Pt(8))
				c.Text(t.Title, template.FontSize(12), template.Bold())
				if len(t.Rows) == 0 {
					c.Text(t.Empty, template.FontSize(10), template.Italic())
					return
				}
				c.Table(t.Header, t.Rows, template.TableHeaderStyle(template.Bold()), template.TableStripe(gp.RGBHex(0xf2f2f2)), template.ColumnWidths(Widths(t)...))
			})
		})
	}
}

// Widths are t's column widths in percent: each column's share of the
// longest texts, its header's included, so a long name wraps less.
func Widths(t Table) []float64 {
	n := make([]float64, len(t.Header))
	for _, r := range append([][]string{t.Header}, t.Rows...) {
		for i, c := range r[:min(len(r), len(n))] {
			n[i] = max(n[i], float64(utf8.RuneCountInString(c)))
		}
	}
	sum := 0.0
	for _, v := range n {
		sum += v
	}
	for i := range n {
		n[i] = 100 * n[i] / sum
	}
	return n
}

func view(page *template.PageBuilder, v View) {
	abs := func(x, y float64, fn func(c *template.ColBuilder), opts ...template.AbsoluteOption) {
		page.Absolute(document.Pt(x), document.Pt(y), fn, append(opts, template.AbsoluteOriginPage())...)
	}
	// The title flows at the top margin; titleH keeps the drawings below it.
	page.AutoRow(func(r *template.RowBuilder) {
		r.Col(12, func(c *template.ColBuilder) { c.Text(v.Title, template.FontSize(12), template.Bold()) })
	})
	for i, p := range Layout(v) {
		d := v.Drawings[i]
		svg := d.SVG
		abs(p.X0, p.Y0, func(c *template.ColBuilder) { c.Image(svg, template.FitWidth(document.Pt(d.W*p.K))) })
		for _, l := range d.Labels {
			x, y := p.At(l.X, l.Y)
			w, h := l.W*p.K, l.H*p.K
			fh := h // FontSize's 70% of fh: the box's, or an item name's ItemFont
			if l.Ink != "" {
				fh = render.ItemFont(l.H) * p.K / 0.7
			}
			fs := FontSize(l.Text, w, fh)
			if fs == 0 {
				continue
			}
			// ponytail: the text box is twice the label's width, centred on it,
			// so a name the charW estimate gets wrong spills a little instead of
			// wrapping onto a second line. Measure with the font's real metrics
			// if names start overflowing visibly.
			text, style := l.Text, []template.TextOption{template.FontSize(fs), template.AlignCenter(), template.TextColor(gp.RGBHex(0x111111))}
			if l.Ink != "" {
				style = append(style, template.Bold(), template.TextColor(gp.RGBHex(inkHex(l.Ink))))
			}
			abs(x-w/2, LabelTop(y, h, fs), func(c *template.ColBuilder) { c.Text(text, style...) }, template.AbsoluteWidth(document.Pt(2*w)))
		}
	}
}
