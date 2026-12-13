package domain

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// expGlyphAt is one glyph of a text laid out at design size: where its cell
// starts (pen) and where its ink starts (ink), in design pixels from the
// start of the text.
type expGlyphAt struct {
	char  rune
	pen   int
	ink   int
	glyph entity.ExpGlyph
}

// expPainter draws text in the game's EXP bar font the way the game shows
// it. The game paints the bar text in a 5 x 7 pixel font on its design area
// and smooths the whole picture up to the window with plain bilinear
// filtering, so the text on screen can be drawn exactly: paint the glyphs at
// design size, then sample them at the window's scale.
type expPainter struct {
	font *entity.ExpFont
}

// positions is where each glyph of text starts at design size. Spaces are
// skipped: the gap before '[' is part of that glyph. A character the font
// does not have is skipped too.
func (p expPainter) positions(text string) []expGlyphAt {
	items := make([]expGlyphAt, 0, len(text))
	pen := 0

	for _, ch := range text {
		g, ok := p.font.Glyphs[ch]
		if !ok {
			continue
		}

		items = append(items, expGlyphAt{char: ch, pen: pen, ink: pen + g.X0, glyph: g})
		pen += g.Adv
	}

	return items
}

// canvas is text at design size as a picture of coverage, 0 to 1, as tall as
// a digit. It is empty when text has no glyph.
func (p expPainter) canvas(text string) valobj.Plane {
	items := p.positions(text)
	width := 0

	for i := range items {
		width = max(width, items[i].ink+items[i].glyph.W)
	}

	pic := pixel.NewPlane(width, p.font.DigitHeight)

	for i := range items {
		g := items[i].glyph
		p.paint(pic, g, items[i].ink, g.Y0+p.font.DigitHeight-1)
	}

	return pic
}

// digitCell is one digit alone in its cell, as the digit bank draws it: the
// glyph at the top of a picture digitCellWidth wide.
func (p expPainter) digitCell(digit rune) valobj.Plane {
	pic := pixel.NewPlane(digitCellWidth, p.font.DigitHeight)
	g := p.font.Glyphs[digit]

	p.paint(pic, g, g.X0, 0)

	return pic
}

// label is the picture of "EXP." in 0 to 1 (the font's label rows over 255).
func (p expPainter) label() valobj.Plane {
	lab := p.font.Label
	pic := pixel.NewPlane(lab.W, lab.H)

	for y := range lab.Rows {
		for x := range lab.Rows[y] {
			pic.Pix[y*pic.Stride+x] = float32(lab.Rows[y][x]) / 255
		}
	}

	return pic
}

// paint copies glyph g into pic with its top left corner at (x0, y0),
// leaving out what falls outside.
func (p expPainter) paint(pic valobj.Plane, g entity.ExpGlyph, x0, y0 int) {
	for y := range g.Rows {
		for x := range g.Rows[y] {
			px, py := x0+x, y0+y
			if px < 0 || py < 0 || px >= pic.Width || py >= pic.Height {
				continue
			}

			pic.Pix[py*pic.Stride+px] = float32(g.Rows[y][x]) / 255
		}
	}
}

// sampleDesign is a design-size picture as the game shows it: bilinear, at
// pixel centres, its top left corner at (tx, ty) on a frame crop w wide and
// h tall, at scale frame pixels per design pixel. Frame pixel i reads the
// design position (i + 0.5 - t) / scale - 0.5.
func sampleDesign(pic valobj.Plane, scale, tx, ty float64, w, h int) valobj.Plane {
	xs := make([]float32, max(w, 0))
	ys := make([]float32, max(h, 0))

	for i := range xs {
		xs[i] = float32((float64(i)+0.5-tx)/scale - 0.5)
	}

	for i := range ys {
		ys[i] = float32((float64(i)+0.5-ty)/scale - 0.5)
	}

	return pixel.SampleGrid(pic, xs, ys)
}

// blockDesign is a design-size picture drawn block for block: every design
// pixel a square of n x n frame pixels, with nothing smoothed, its top left
// corner at (tx, ty) on a frame crop w wide and h tall. Frame pixel i shows
// the design pixel under its centre, floor((i + 0.5 - t) / n), and nothing
// where that lies outside the picture.
//
// The game copies its interface this way at a whole scale (UI Size "Ideal"
// at 2x), where a bilinear drawing only comes close.
func blockDesign(pic valobj.Plane, n int, tx, ty float64, w, h int) valobj.Plane {
	out := pixel.NewPlane(w, h)

	if n <= 0 {
		return out
	}

	cols := make([]int, out.Width)

	for i := range cols {
		cols[i] = int(math.Floor((float64(i) + 0.5 - tx) / float64(n)))
	}

	for y := range out.Height {
		sy := int(math.Floor((float64(y) + 0.5 - ty) / float64(n)))
		if sy < 0 || sy >= pic.Height {
			continue
		}

		src := pic.Pix[sy*pic.Stride : sy*pic.Stride+pic.Width]
		dst := out.Pix[y*out.Stride : y*out.Stride+out.Width]

		for x := range dst {
			if sx := cols[x]; sx >= 0 && sx < len(src) {
				dst[x] = src[sx]
			}
		}
	}

	return out
}
