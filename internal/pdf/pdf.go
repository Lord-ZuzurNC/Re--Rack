// Package pdf lays a report out as a PDF (SPEC §12, §14) with gpdf: native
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
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gpdf-dev/gpdf/document"
	gp "github.com/gpdf-dev/gpdf/pdf"
	"github.com/gpdf-dev/gpdf/template"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/render"
)

// Doc is a report or a view export: a title, a few lines under it, tables,
// one page per view, then chapters. Landscape turns the pages for a wide
// table; Layout places views on portrait pages, so a landscape Doc has none.
// Code, a project code, follows the title in the identifier face.
type Doc struct {
	Landscape bool
	Title     string
	Code      string
	Lines     []string
	Tables    []Table
	Views     []View
	Chapters  []Chapter
}

// Table is a titled table; Empty is written instead when it has no rows.
type Table struct {
	Title      string
	Header     []string
	Rows       [][]string
	Empty      string
	KeepHeader bool // Show the column names even in an empty export.
}

// Chapter starts on a new page: its title (and Code, as Doc's), its tables,
// then one page per view.
type Chapter struct {
	Title  string
	Code   string
	Tables []Table
	Views  []View
}

// View is one page of drawings side by side, under a title.
type View struct {
	Legend   string
	Title    string
	Drawings []render.Drawing
}

// A4 page and the layout constants, in points. The footer sits in the bottom
// margin, between footBottom and Margin, so the body ends at Margin as before.
var (
	PageW, PageH = document.A4.Width, document.A4.Height
	Margin       = 15 * 72 / 25.4
	footBottom   = 18.0
)

// The palette (IDENTITY §5): Catppuccin Latte, the light theme a printed page
// is, its Mauve the accent, kept to structure: the symbol, rules under the
// header and the headings, and the tint of a table's header row.
var (
	muted     = gp.RGBHex(0x6c6f85) // Subtext0
	mauve     = gp.RGBHex(0x8839ef) // the accent
	mauveText = gp.RGBHex(0x7042b9) // Mauve pulled toward Text for 4.5:1 on white, as tokens.css's --accent-text
	tint      = gp.RGBHex(0xf1e9fd) // a table's header row
	stripe    = gp.RGBHex(0xf3f4f7) // every other body row
	rule      = gp.RGBHex(0xdce0e8) // Crust: the hairline under each row, the footer's rule
)

// mono is the identifier face: the base-14 Courier, so nothing is embedded.
// ponytail: IDENTITY §6 asks for JetBrains Mono, and Inter for the rest; gpdf
// embeds TrueType only, the repo ships woff2, and the view labels' textNudge is
// measured on Helvetica. Embed both TTFs (WithFont) and re-measure if wanted.
const mono = "Courier"

// symbol is the Re::Rack symbol (frontend/src/lib/Logo.svelte's 100-unit
// geometry) in Mauve.
var symbol = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100" width="100" height="100" fill="#8839ef">` +
	`<path d="M4 10 H27 V19 H13 V81 H27 V90 H4Z M96 10 H73 V19 H87 V81 H73 V90 H96Z"/>` +
	`<rect x="27" y="27" width="19" height="19" rx="1"/><rect x="54" y="27" width="19" height="19" rx="1"/>` +
	`<rect x="27" y="54" width="19" height="19" rx="1"/>` +
	`<rect x="55.5" y="55.5" width="16" height="16" rx="1" fill="none" stroke="#8839ef" stroke-width="3"/></svg>`)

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
	// colPad is a table column's padding in Widths' characters.
	colPad = 4.0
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
	header := titleH
	if v.Legend != "" {
		header += 16
	}
	areaW, areaH := PageW-2*Margin, PageH-2*Margin-header
	colW := (areaW - gapW*(n-1)) / n
	out := make([]Placed, len(v.Drawings))
	for i, d := range v.Drawings {
		k := min(colW/d.W, areaH/d.H)
		x := Margin + float64(i)*(colW+gapW) + (colW-d.W*k)/2
		out[i] = Placed{x, Margin + header, k}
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

// Project fills use black or white ink. Ghost labels use --paper-ghost-ink.
func inkHex(ink string) uint32 {
	if ink == "#555" {
		return 0x555555
	}
	if ink == "#fff" {
		return 0xffffff
	}
	return 0
}

// LabelTop is the top of the text line that centres a glyph of font size fs
// on a box spanning y to y+h.
func LabelTop(y, h, fs float64) float64 { return y + h/2 - lineH/2*fs + textNudge*fs }

// heading is a title, then its code in the identifier face.
func heading(c *template.ColBuilder, title, code string, size float64) {
	c.RichText(func(rt *template.RichTextBuilder) {
		rt.Span(title, template.FontSize(size), template.Bold())
		if code != "" {
			rt.Span("  "+code, template.FontSize(size), template.Bold(), template.FontFamily(mono), template.TextColor(mauveText))
		}
	})
}

// sectionRule is the Mauve rule under a heading, w points thick, and the space after it.
func sectionRule(c *template.ColBuilder, w, after float64) {
	c.Spacer(document.Pt(3))
	c.Line(template.LineColor(mauve), template.LineThickness(document.Pt(w)))
	c.Spacer(document.Pt(after))
}

// Build renders d: its first page opens on the symbol and wordmark, every
// page closes on a footer naming the document and the page.
func Build(d Doc) ([]byte, error) {
	size := document.A4
	if d.Landscape {
		size = size.Landscape()
	}
	full := d.Title
	if d.Code != "" {
		full += " (" + d.Code + ")"
	}
	m := document.Pt(Margin)
	doc := template.New(template.WithPageSize(size), template.WithMargins(document.Edges{Top: m, Right: m, Bottom: document.Pt(footBottom), Left: m}),
		template.WithDefaultFont("Helvetica", 9), template.WithMetadata(document.DocumentMetadata{Title: full, Creator: "Re::Rack"}))
	doc.Footer(func(p *template.PageBuilder) {
		p.Row(document.Pt(Margin-footBottom), func(r *template.RowBuilder) {
			foot := func(text string, opts ...template.TextOption) func(*template.ColBuilder) {
				return func(c *template.ColBuilder) {
					c.Spacer(document.Pt(8))
					c.Line(template.LineColor(rule), template.LineThickness(document.Pt(0.5)))
					c.Spacer(document.Pt(4))
					c.Text(text, append(opts, template.FontSize(7.5), template.TextColor(muted))...)
				}
			}
			r.Col(9, foot("Re::Rack · "+full))
			r.Col(3, foot("Page "+document.PageNumberPlaceholder+" of "+document.TotalPagesPlaceholder, template.AlignRight()))
		})
	})
	page := doc.AddPage()
	// The symbol, 18 pt, left of the wordmark's line, which is indented past it.
	page.Absolute(m, m, func(c *template.ColBuilder) { c.Image(symbol, template.FitHeight(document.Pt(18))) }, template.AbsoluteOriginPage())
	page.AutoRow(func(r *template.RowBuilder) {
		r.Col(8, func(c *template.ColBuilder) {
			c.RichText(func(rt *template.RichTextBuilder) {
				wm := []template.TextOption{template.FontSize(15), template.Bold(), template.FontFamily(mono)}
				rt.Span("Re", wm...)
				rt.Span("::", append(wm, template.TextColor(mauve))...)
				rt.Span("Rack", wm...)
			}, template.TextIndent(document.Pt(24)))
		})
		r.Col(4, func(c *template.ColBuilder) {
			c.Spacer(document.Pt(5))
			c.Text("Plan. Reserve. Deploy.", template.FontSize(8), template.TextColor(muted), template.AlignRight())
		})
	})
	page.AutoRow(func(r *template.RowBuilder) {
		r.Col(12, func(c *template.ColBuilder) {
			sectionRule(c, 2, 16)
			heading(c, d.Title, d.Code, 20)
			c.Spacer(document.Pt(4))
			for _, l := range d.Lines {
				c.Text(l, template.FontSize(9.5), template.TextColor(muted))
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
			r.Col(12, func(c *template.ColBuilder) {
				heading(c, ch.Title, ch.Code, 18)
				sectionRule(c, 2, 0)
			})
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
				c.Spacer(document.Pt(16))
				c.Text(t.Title, template.FontSize(11.5), template.Bold())
				sectionRule(c, 0.75, 6)
				if len(t.Rows) == 0 && !t.KeepHeader {
					c.Text(t.Empty, template.Italic(), template.TextColor(muted))
					return
				}
				// gpdf pads no table cell: two spaces each side of a cell's text are its padding.
				right := Numeric(t)
				pad := func(row []string) []string {
					out := make([]string, len(row))
					for i, v := range row {
						out[i] = "  " + v + "  "
					}
					return out
				}
				body := make([][]string, len(t.Rows))
				for i, row := range t.Rows {
					body[i] = pad(row)
				}
				aligns := make([]document.TextAlign, len(t.Header))
				for i := range aligns {
					if right[i] {
						aligns[i] = document.AlignRight
					}
				}
				c.Table(pad(t.Header), body, template.ColumnWidths(Widths(t)...), template.ColumnAlign(aligns...), template.TableStripe(stripe),
					template.TableHeaderStyle(template.TextColor(mauveText), template.BgColor(tint)),
					template.WithTableCellBorder(template.Border(template.BorderWidths(document.Pt(0), document.Pt(0), document.Pt(0.5), document.Pt(0)), template.BorderColor(rule))))
				if len(t.Rows) == 0 {
					c.Text(t.Empty, template.Italic(), template.TextColor(muted))
				}
			})
		})
	}
}

// Numeric reports, per column of t, whether every one of its non-empty body
// cells is a number, possibly with a unit (42U, U5, 300 W): such a column is
// right-aligned. A column with no non-empty cell is not numeric.
func Numeric(t Table) []bool {
	out := make([]bool, len(t.Header))
	for i := range out {
		seen := false
		out[i] = true
		for _, r := range t.Rows {
			if i >= len(r) || r[i] == "" {
				continue
			}
			seen = true
			if _, err := strconv.ParseFloat(strings.TrimSpace(strings.Trim(r[i], "UW ")), 64); err != nil {
				out[i] = false
			}
		}
		out[i] = out[i] && seen
	}
	return out
}

// Widths are t's column widths in percent: each column's share of the
// longest texts, its header's included, so a long name wraps less, plus
// colPad for the cell padding, so a short column is not squeezed to its
// longest word.
func Widths(t Table) []float64 {
	n := make([]float64, len(t.Header))
	for _, r := range append([][]string{t.Header}, t.Rows...) {
		for i, c := range r[:min(len(r), len(n))] {
			n[i] = max(n[i], float64(utf8.RuneCountInString(c)))
		}
	}
	sum := 0.0
	for i := range n {
		n[i] += colPad
		sum += n[i]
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
		r.Col(12, func(c *template.ColBuilder) {
			c.Text(v.Title, template.FontSize(12), template.Bold())
			c.Spacer(document.Pt(2))
			c.Line(template.LineColor(mauve), template.LineThickness(document.Pt(0.75)))
			if v.Legend != "" {
				c.Spacer(document.Pt(3))
				c.Text(v.Legend, template.FontSize(9))
			}
		})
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
			text, style := l.Text, []template.TextOption{template.FontSize(fs), template.AlignCenter(), template.TextColor(gp.RGBHex(0x333333))}
			if l.Ink != "" {
				style = append(style, template.Bold(), template.TextColor(gp.RGBHex(inkHex(l.Ink))))
			}
			abs(x-w/2, LabelTop(y, h, fs), func(c *template.ColBuilder) { c.Text(text, style...) }, template.AbsoluteWidth(document.Pt(2*w)))
		}
	}
}
