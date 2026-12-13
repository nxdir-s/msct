package domain

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/entity"
)

// glyphSheet is one character of a GlyphFont at design size, as the game
// has it before it scales the picture: how much of each pixel of its cell
// is ink (fill and outline, 0 or 1), and the ink's colour times that. The
// cell is the bitmap with one pixel round it, so the outline is on it.
type glyphSheet struct {
	width  int
	height int
	// cover holds height rows of width values.
	cover []float32
	// colour holds the same for blue, green and red.
	colour [3][]float32
	// ink is how many pixels of the cell are ink.
	ink float64
}

// glyphTap says which two design pixels one screen pixel shows, and how
// much of each. A share of zero means "none".
type glyphTap struct {
	first       int
	second      int
	firstShare  float32
	secondShare float32
}

// glyphPen draws the characters of a GlyphFont as the game shows them at a
// UI scale and a sub-pixel position: copied block for block, or smoothed
// between pixel centres.
//
// It keeps the sheets it has made, so one glyphPen belongs to one goroutine.
type glyphPen struct {
	font   *entity.GlyphFont
	sheets map[rune]*glyphSheet
	// rows is the picture of the last draw before its columns are mixed.
	rows []float32
}

// newGlyphPen is a pen for font.
func newGlyphPen(font *entity.GlyphFont) *glyphPen {
	return &glyphPen{font: font, sheets: make(map[rune]*glyphSheet, len(font.Glyphs))}
}

// sheet is the character at design size. It is false for a character the
// font does not have.
func (p *glyphPen) sheet(ch rune) (*glyphSheet, bool) {
	if got, ok := p.sheets[ch]; ok {
		return got, true
	}

	g, ok := p.font.Glyphs[ch]
	if !ok {
		return nil, false
	}

	w, h := g.Width+2, p.font.Height()
	s := &glyphSheet{width: w, height: h, cover: make([]float32, w*h)}

	for c := range s.colour {
		s.colour[c] = make([]float32, w*h)
	}

	fill := make([]bool, w*h)

	for y := range g.Rows {
		for x := range g.Rows[y] {
			fill[(y+1)*w+x+1] = g.Rows[y][x] != 0
		}
	}

	for y := range h {
		for x := range w {
			i := y*w + x

			switch {
			case fill[i]:
				s.cover[i] = 1

				for c := range s.colour {
					s.colour[c][i] = p.font.Fill[y-1][c]
				}
			case p.font.Rule == entity.OutlineCross && p.beside(fill, w, h, x, y):
				s.cover[i] = 1

				for c := range s.colour {
					s.colour[c][i] = p.font.Outline[c]
				}
			}

			s.ink += float64(s.cover[i])
		}
	}

	p.sheets[ch] = s

	return s, true
}

// beside is true when the pixel left of, right of, above or below (x, y) is
// fill.
func (p *glyphPen) beside(fill []bool, w, h, x, y int) bool {
	return (x > 0 && fill[y*w+x-1]) || (x+1 < w && fill[y*w+x+1]) || (y > 0 && fill[(y-1)*w+x]) || (y+1 < h && fill[(y+1)*w+x])
}

// taps fills taps, one for each of its screen pixels, for a row of count
// design pixels drawn at scale with the first one starting start screen
// pixels in. block: every screen pixel takes the design pixel its centre
// lies in; otherwise it is mixed from the two design pixels whose centres it
// lies between, as the game's filter does.
//
// single says the positions are worked out in single precision, as they are
// for the cells drawn ahead of time; the mesos reader's positions are worked
// out in double. It matters where a pixel's coverage falls exactly on a
// threshold.
func (p *glyphPen) taps(taps []glyphTap, scale, start float64, count int, block, single bool) {
	for i := range taps {
		var c, half float64

		if single {
			c32 := (float32(i) + 0.5 - float32(start)) / float32(scale)
			c, half = float64(c32), float64(c32-0.5)
		} else {
			c = (float64(i) + 0.5 - start) / scale
			half = c - 0.5
		}

		tap := glyphTap{}

		if block {
			if at := int(math.Floor(c)); at >= 0 && at < count {
				tap.first, tap.firstShare = at, 1
			}

			taps[i] = tap

			continue
		}

		at := int(math.Floor(half))
		share := float32(half - float64(at))

		if at >= 0 && at < count {
			tap.first, tap.firstShare = at, 1-share
		}

		if at+1 >= 0 && at+1 < count {
			tap.second, tap.secondShare = at+1, share
		}

		taps[i] = tap
	}
}

// draw writes one plane of a sheet (its cover, or one colour times its
// cover) as the game shows it into out, which holds len(down) rows of
// len(across) values: the sheet's rows mixed first, then its columns.
//
// This is two matrix products in single precision, whose sums are fused
// multiply-adds, one design pixel after the other. They are done through
// double precision, so that the same pixels are "entirely ink" on every
// machine.
func (p *glyphPen) draw(out, plane []float32, s *glyphSheet, across, down []glyphTap) {
	if cap(p.rows) < s.width {
		p.rows = make([]float32, s.width)
	}

	mixed := p.rows[:s.width]

	for y := range down {
		tap := down[y]
		dst := out[y*len(across) : (y+1)*len(across)]

		if tap.firstShare == 0 && tap.secondShare == 0 {
			clear(dst)

			continue
		}

		first := plane[tap.first*s.width : (tap.first+1)*s.width]
		second := plane[tap.second*s.width : (tap.second+1)*s.width]

		for i := range mixed {
			mixed[i] = glyphMix(tap.firstShare, first[i], tap.secondShare, second[i])
		}

		for x := range dst {
			dst[x] = glyphMix(across[x].firstShare, mixed[across[x].first], across[x].secondShare, mixed[across[x].second])
		}
	}
}

// glyphMix is a x + b y as a matrix product in single precision sums it: a
// x rounded, then b y added to it and rounded once.
func glyphMix(a, x, b, y float32) float32 {
	return float32(float64(b)*float64(y) + float64(float32(float64(a)*float64(x))))
}

// glyphDrawings says how the game may have scaled by scale, the most likely
// way first: true for "block for block", false for "smoothed". A whole step
// is copied block for block with UI Size "Ideal" but may be smoothed with
// "Default"; 1x is the same either way; any other scale is smoothed.
func glyphDrawings(scale, whole float64) []bool {
	if math.Abs(scale-1.0) < whole {
		return []bool{true}
	}

	if math.Abs(scale-math.RoundToEven(scale)) < whole {
		return []bool{true, false}
	}

	return []bool{false}
}
