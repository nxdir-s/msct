package kit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/assets"
)

// testFonts parses the embedded typeface.
func testFonts(t *testing.T) *Fonts {
	t.Helper()

	read := func(name string) []byte {
		data, err := assets.FS.ReadFile("fonts/" + name)
		require.NoError(t, err)

		return data
	}

	fonts, err := NewFonts(Typeface{
		Regular:   read("Manrope.ttf"),
		SemiBold:  read("ManropeSemiBold.ttf"),
		Bold:      read("ManropeBold.ttf"),
		ExtraBold: read("ManropeExtraBold.ttf"),
	})
	require.NoError(t, err)

	return fonts
}

func TestRect(t *testing.T) {
	r := Rect{X: 10, Y: 20, W: 30, H: 40}

	assert.Equal(t, 40.0, r.Right())
	assert.Equal(t, 60.0, r.Bottom())
	assert.True(t, r.Contains(Point{X: 10, Y: 20}))
	assert.False(t, r.Contains(Point{X: 40, Y: 20}), "the right edge is outside")
	assert.True(t, Rect{}.Empty())

	assert.True(t, r.Overlaps(Rect{X: 39, Y: 59, W: 5, H: 5}))
	assert.False(t, r.Overlaps(Rect{X: 40, Y: 20, W: 5, H: 5}), "sharing an edge is not overlapping")
	assert.False(t, r.Overlaps(Rect{X: 15, Y: 25}), "an empty rectangle overlaps nothing")

	assert.True(t, r.Inset(5).Within(r))
	assert.False(t, r.Within(r.Inset(5)))
	assert.Equal(t, Rect{X: 20, Y: 40, W: 60, H: 80}, r.Scaled(2))
	assert.Equal(t, Rect{X: 11, Y: 18, W: 30, H: 40}, r.Moved(1, -2))
	assert.Equal(t, Rect{X: 2, Y: 3, W: 5, H: 4}, Spanning(Point{X: 7, Y: 3}, Point{X: 2, Y: 7}))
	assert.Equal(t, Rect{X: 10, Y: 20, W: 5, H: 5}, Rect{X: 0, Y: 0, W: 15, H: 25}.Clamped(r))
	assert.True(t, Rect{X: 100, Y: 100, W: 5, H: 5}.Clamped(r).Empty())
}

func TestFontsMeasure(t *testing.T) {
	fonts := testFonts(t)
	small, big := Font{Weight: Bold, Size: 12}, Font{Weight: Bold, Size: 24}

	assert.Zero(t, fonts.Width(small, ""))
	assert.Greater(t, fonts.Width(small, "15,429"), 20.0)
	// No hinting: twice the size is twice the width.
	assert.InDelta(t, 2*fonts.Width(small, "15,429"), fonts.Width(big, "15,429"), 0.2)
	assert.Greater(t, fonts.Width(Font{Weight: ExtraBold, Size: 12}, "Start"), fonts.Width(Font{Weight: Regular, Size: 12}, "Start"))

	assert.Greater(t, fonts.Height(small), fonts.Ascent(small))
	assert.Greater(t, fonts.Ascent(small), fonts.CapHeight(small))
	assert.InDelta(t, 12*1.366, fonts.Height(small), 0.3)

	// The same face is handed out again.
	assert.Same(t, fonts.Face(small), fonts.Face(Font{Weight: Bold, Size: 12.01}))

	// Text never gets smaller than MinTextSize.
	assert.Equal(t, Font{Weight: Bold, Size: 18}, small.Scaled(1.5))
	assert.Equal(t, Font{Weight: Bold, Size: MinTextSize}, small.Scaled(0.5))
}

func TestFontsHaveTheGlyphsTheOverlayUses(t *testing.T) {
	fonts := testFonts(t)

	for _, r := range "0123456789,.%+-/[]()' abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ—≈…·×:?!" {
		assert.True(t, fonts.Has(r), "no glyph for %q", r)
	}

	// The pill's arrows and dot are not in Manrope, which is why a
	// pill draws its mark instead of writing it.
	assert.False(t, fonts.Has('▲'))
	assert.False(t, fonts.Has('●'))
}

func TestNewFontsRefusesWhatIsNotAFont(t *testing.T) {
	var bad *ErrFont

	_, err := NewFonts(Typeface{Regular: []byte("not a font")})
	require.ErrorAs(t, err, &bad)
	assert.Equal(t, "regular", bad.Weight)
	assert.Contains(t, bad.Error(), "font regular")
}

func TestElideFitAndWrap(t *testing.T) {
	fonts := testFonts(t)
	fnt := Font{Weight: Regular, Size: 11}
	text := "Looking for the game window on this screen"

	assert.Equal(t, text, fonts.Elide(fnt, text, 1000))

	cut := fonts.Elide(fnt, text, 120)
	assert.LessOrEqual(t, fonts.Width(fnt, cut), 120.0)
	assert.Contains(t, cut, Ellipsis)
	assert.NotContains(t, cut, " "+Ellipsis, "no space before the ellipsis")
	assert.Equal(t, "", fonts.Elide(fnt, text, 1))

	sizes := []float64{17, 15, 13, 11}
	assert.Equal(t, 17.0, fonts.Fit(Bold, sizes, "1,234", 100).Size)

	// The first size at which it fits, not a smaller one.
	mid := fonts.Fit(Bold, sizes, "123,456,789,0", 100)
	assert.Less(t, mid.Size, 17.0)
	assert.Greater(t, mid.Size, 11.0)
	assert.LessOrEqual(t, fonts.Width(mid, "123,456,789,0"), 100.0)
	assert.Greater(t, fonts.Width(Font{Weight: Bold, Size: mid.Size + 2}, "123,456,789,0"), 100.0)

	assert.Equal(t, 11.0, fonts.Fit(Bold, sizes, "123,456,789,012,345,678,901", 100).Size, "the smallest when none fits")

	lines := fonts.Wrap(fnt, text, 120)
	require.Greater(t, len(lines), 1)

	joined := ""
	for i := range lines {
		assert.LessOrEqual(t, fonts.Width(fnt, lines[i]), 120.0)

		if i > 0 {
			joined += " "
		}

		joined += lines[i]
	}

	assert.Equal(t, text, joined)
	assert.Empty(t, fonts.Wrap(fnt, "   ", 120))
	assert.Equal(t, []string{"Supercalifragilistic", "word"}, fonts.Wrap(fnt, "Supercalifragilistic word", 20))
}

func TestLabels(t *testing.T) {
	fonts := testFonts(t)
	fnt := Font{Weight: Bold, Size: 20}

	l := NewLabel(fonts, 10, 20, "Tracking", fnt, DefaultTheme().Text)
	assert.Equal(t, 10.0, l.Rect.X)
	assert.InDelta(t, fonts.Width(fnt, "Tracking"), l.Rect.W, 0.001)
	assert.InDelta(t, fonts.Height(fnt), l.Rect.H, 0.001)

	assert.InDelta(t, 100, l.RightAligned(100).Rect.Right(), 0.001)
	assert.InDelta(t, 50, l.Centered(50).Rect.Y+l.Rect.H/2, 0.001)
	assert.InDelta(t, 80-fonts.Ascent(fnt), l.Based(fonts, 80).Rect.Y, 0.001)

	n := NewNumber(fonts, 10, 20, "15,429", fnt, DefaultTheme().Accent)
	assert.True(t, n.Tight)
	assert.InDelta(t, fonts.CapHeight(fnt), n.Rect.H, 0.001)
	assert.InDelta(t, 80, n.Based(fonts, 80).Rect.Bottom(), 0.001, "a number stands on its baseline")

	// Scaling measures again: small text stops shrinking at MinTextSize.
	tiny := NewLabel(fonts, 10, 20, "EXP PER HOUR", Font{Weight: SemiBold, Size: 10}, DefaultTheme().Dim).Scaled(fonts, 0.6)
	assert.Equal(t, MinTextSize, tiny.Font.Size)
	assert.Equal(t, 6.0, tiny.Rect.X)
	assert.InDelta(t, fonts.Width(tiny.Font, "EXP PER HOUR"), tiny.Rect.W, 0.001)

	assert.InDelta(t, 2*n.Rect.H, n.Scaled(fonts, 2).Rect.H, 0.1)
}

func TestProgressFilled(t *testing.T) {
	bar := Progress{Rect: Rect{X: 10, Y: 5, W: 200, H: 8}}

	assert.True(t, bar.Filled().Empty())

	bar.Fraction = 0.5
	assert.Equal(t, Rect{X: 10, Y: 5, W: 100, H: 8}, bar.Filled())

	bar.Fraction = 0.001
	assert.Equal(t, 8.0, bar.Filled().W, "a sliver is drawn as a dot")

	bar.Fraction = 7
	assert.Equal(t, 200.0, bar.Filled().W)

	bar.Fraction = -1
	assert.True(t, bar.Filled().Empty())

	assert.Equal(t, Rect{X: 20, Y: 10, W: 400, H: 16}, bar.Scaled(2).Rect)
}

func TestPill(t *testing.T) {
	fonts := testFonts(t)
	fnt := Font{Weight: SemiBold, Size: 12}

	plain := NewPill(fonts, 16, 12, 30, 300, "Tracking", fnt, MarkNone)
	dotted := NewPill(fonts, 16, 12, 30, 300, "Tracking", fnt, MarkDot)

	assert.Greater(t, dotted.Rect.W, plain.Rect.W, "the mark takes room")
	assert.Greater(t, dotted.TextX(), plain.TextX())
	assert.True(t, dotted.Rect.Contains(dotted.MarkCenter()))
	assert.InDelta(t, dotted.Rect.Right(), dotted.TextX()+fonts.Width(fnt, "Tracking")+30*pillPad, 0.001)

	// Too long for its room: the text is cut and the pill stays inside.
	long := NewPill(fonts, 16, 12, 30, 120, "Looking for the game window", fnt, MarkDot)
	assert.LessOrEqual(t, long.Rect.W, 120.0)
	assert.Contains(t, long.Text, Ellipsis)

	small := dotted.Scaled(fonts, 0.6)
	assert.InDelta(t, dotted.Rect.W*0.6, small.Rect.W, 0.001)
	assert.LessOrEqual(t, small.TextX()+fonts.Width(small.Font, small.Text), small.Rect.Right())
}

func TestList(t *testing.T) {
	rows := make([]Row, 10)
	for i := range rows {
		rows[i] = Row{Title: "Window", Note: "800 x 600"}
	}

	list := List{Rect: Rect{X: 16, Y: 60, W: 328, H: 144}, Rows: rows, RowHeight: 36, Hover: -1}

	assert.Equal(t, 216.0, list.MaxOffset())
	assert.Equal(t, Rect{X: 16, Y: 96, W: 328, H: 36}, list.RowRect(1))

	i, ok := list.RowAt(Point{X: 20, Y: 61})
	require.True(t, ok)
	assert.Equal(t, 0, i)

	_, ok = list.RowAt(Point{X: 20, Y: 59})
	assert.False(t, ok, "above the list")

	list.Scroll(50)
	assert.Equal(t, 50.0, list.Offset)

	i, ok = list.RowAt(Point{X: 20, Y: 61})
	require.True(t, ok)
	assert.Equal(t, 1, i, "the rows moved up")

	list.Scroll(1000)
	assert.Equal(t, 216.0, list.Offset, "no further than the last row")

	i, ok = list.RowAt(Point{X: 20, Y: 203})
	require.True(t, ok)
	assert.Equal(t, 9, i)

	list.Scroll(-5000)
	assert.Zero(t, list.Offset)

	// A list with room for all its rows does not scroll, and the room
	// under the last row is no row.
	short := List{Rect: Rect{X: 0, Y: 0, W: 100, H: 144}, Rows: rows[:2], RowHeight: 36}
	short.Scroll(30)
	assert.Zero(t, short.Offset)

	_, ok = short.RowAt(Point{X: 5, Y: 100})
	assert.False(t, ok)

	assert.Equal(t, 72.0, list.Scaled(2).RowHeight)
}

func TestScaledWidgets(t *testing.T) {
	b := Button{Rect: Rect{X: 1, Y: 2, W: 30, H: 40}, Font: Font{Weight: Bold, Size: 14}, Radius: 14}.Scaled(0.5)
	assert.Equal(t, Rect{X: 0.5, Y: 1, W: 15, H: 20}, b.Rect)
	assert.Equal(t, 8.0, b.Font.Size)
	assert.Equal(t, 7.0, b.Radius)

	assert.Equal(t, Rect{X: 2, Y: 4, W: 60, H: 80}, Toggle{Rect: Rect{X: 1, Y: 2, W: 30, H: 40}}.Scaled(2).Rect)
	assert.Equal(t, 20.0, Panel{Radius: 10}.Scaled(2).Radius)

	line := Line{From: Point{X: 1, Y: 2}, To: Point{X: 3, Y: 4}, Width: 1}.Scaled(0.5)
	assert.Equal(t, Point{X: 1.5, Y: 2}, line.To)
	assert.Equal(t, 1.0, line.Width, "a hairline stays a pixel")

	assert.Equal(t, uint8(128), Alpha(DefaultTheme().Text, 0.5).A)
}

// A list with columns is a table: a cell for each column, the columns
// scaled with the rest.
func TestListColumns(t *testing.T) {
	list := List{
		Rect:      Rect{X: 16, Y: 60, W: 300, H: 56},
		RowHeight: 28,
		Columns:   []Column{{X: 10, W: 40}, {X: 60, W: 150, Align: AlignCenter}, {X: 220, W: 70, Align: AlignRight}},
		Rows:      []Row{{Cells: []string{"a", "b", "c"}}, {Cells: []string{"d", "e", "f"}, Selected: true}, {Cells: []string{"g"}, Quiet: true}},
		Hover:     -1,
	}

	assert.Equal(t, Rect{X: 26, Y: 60, W: 40, H: 28}, list.CellRect(0, 0))
	assert.Equal(t, Rect{X: 236, Y: 88, W: 70, H: 28}, list.CellRect(1, 2))
	assert.Equal(t, 28.0, list.MaxOffset())

	list.Scroll(28)
	assert.Equal(t, Rect{X: 76, Y: 88, W: 150, H: 28}, list.CellRect(2, 1), "the cells move with their rows")

	big := list.Scaled(2)
	assert.Equal(t, []Column{{X: 20, W: 80}, {X: 120, W: 300, Align: AlignCenter}, {X: 440, W: 140, Align: AlignRight}}, big.Columns)
	assert.Equal(t, Column{X: 60, W: 150, Align: AlignCenter}, list.Columns[1], "the list it was scaled from keeps its columns")
	assert.Equal(t, Rect{X: 52, Y: 120, W: 80, H: 56}, big.CellRect(1, 0))
	assert.True(t, big.Rows[1].Selected)
}

// The signs the typeface has no glyph for are drawn by the canvas, and
// measured as the room it draws them in.
func TestSignsAreMeasured(t *testing.T) {
	fonts := testFonts(t)
	fnt := Font{Weight: SemiBold, Size: 11}

	signs := [5]rune{SignClosed, SignOpen, SignNote, SignUp, SignDown}
	for i := range signs {
		assert.False(t, fonts.Has(signs[i]), "%c is in the typeface now: it need not be drawn by hand", signs[i])
		assert.InDelta(t, 11*signEm, fonts.Width(fnt, string(signs[i])), 0.001)
		assert.True(t, isSign(signs[i]))
	}

	assert.False(t, isSign('a'))

	plain := fonts.Width(fnt, "4–5ppl ")
	assert.InDelta(t, plain+11*signEm, fonts.Width(fnt, "4–5ppl ▸"), 0.001)
	assert.InDelta(t, fonts.Width(fnt, "a")+11*signEm+fonts.Width(fnt, "b")+11*signEm, fonts.Width(fnt, "a▾b✎"), 0.001)

	// The card's arrows, in front of a percentage.
	pct := fonts.Width(fnt, " 12%")
	assert.InDelta(t, 11*signEm+pct, fonts.Width(fnt, "▲ 12%"), 0.001)
	assert.InDelta(t, 11*signEm+pct, fonts.Width(fnt, "▼ 12%"), 0.001)

	// Text without a sign is measured as it always was.
	assert.Greater(t, fonts.Width(fnt, "Mushroom Meadow II"), fonts.Width(fnt, "Mushroom Meadow I"))

	// A text that ends in a sign is cut like any other.
	cut := fonts.Elide(fnt, "4–5ppl ▸", plain)
	assert.LessOrEqual(t, fonts.Width(fnt, cut), plain)
	assert.Contains(t, cut, Ellipsis)
}

// Kerning grows with the size like everything else, so that text measured
// in points is as wide as the same text drawn at two pixels per point.
func TestKerningGrowsWithTheSize(t *testing.T) {
	fonts := testFonts(t)
	small, big := Font{Weight: Regular, Size: 12}, Font{Weight: Regular, Size: 24}

	pairs := [4]string{"AV", "To", "r.", "y,"}
	for i := range pairs {
		pair := []rune(pairs[i])
		apart := fonts.Width(small, string(pair[0])) + fonts.Width(small, string(pair[1]))

		assert.Less(t, fonts.Width(small, pairs[i]), apart, "%s is kerned", pairs[i])
		assert.Greater(t, fonts.Width(small, pairs[i]), apart*0.8, "%s is kerned by a little", pairs[i])
		assert.InDelta(t, 2*fonts.Width(small, pairs[i]), fonts.Width(big, pairs[i]), 0.05, pairs[i])
	}

	long := "Quiet in the morning. Worth another try on a weekday, early, before everybody comes over from the Harbor Steps."
	assert.InDelta(t, 2*fonts.Width(small, long), fonts.Width(big, long), 0.6)

	// A character the typeface does not have kerns with nothing.
	face := fonts.Face(small)
	assert.Zero(t, face.Kern('A', '▲'))
	assert.Zero(t, face.Kern('▲', 'A'))
}
