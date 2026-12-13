package domain

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/internal/ports"
)

// realBar is what every exp_* fixture shows: "EXP. 68,601 [71.68%]".
func realBar() answer {
	return answer{ok: true, exp: 68601, pct: 71.68}
}

// realBarCut is the same bar with its number cut out: "EXP. [71.68%]".
func realBarCut() answer {
	return answer{ok: true, pct: 71.68, percentOnly: true}
}

func TestExpReaderIsThePort(t *testing.T) {
	var reader ports.ExpReader = testReader(t)

	assert.NotNil(t, reader)

	var levels ports.Levels = NewLevels(DefaultRules(), nil)

	assert.NotNil(t, levels)
}

// Every exp_* frame reads as (68601, 71.68) from the colour finder's
// layout, through the digit reader.
func TestExpReaderReadsEveryRealBar(t *testing.T) {
	reader := testReader(t)
	levels := NewLevels(DefaultRules(), entity.DefaultLevels())
	names := expFixtures()

	for i := range names {
		frame := loadFrame(t, framesDir+names[i])

		lay, ok := reader.Find(frame, valobj.Rect{})
		require.True(t, ok, names[i])

		got, ok := reader.Read(frame, lay)
		require.True(t, ok, names[i])

		assert.Equal(t, int64(68601), got.Exp, names[i])
		assert.InDelta(t, 71.68, got.Percent, 1e-9, names[i])
		assert.False(t, got.PercentOnly, names[i])
		assert.Equal(t, "686017168", got.Digits, names[i])
		assert.Equal(t, []int{30}, levels.ForReading(got.Exp, got.Percent), names[i])

		// Read from the game's own pixels: no extra smoothing, and every
		// check passed with room.
		assert.InDelta(t, 0.0, got.Blur, 0, names[i])
		assert.GreaterOrEqual(t, got.Score, DefaultRules().Digits.MinLine, names[i])

		t.Logf("%-24s %d [%.2f%%] scale %.4f line %.3f digit %.3f lead %.3f label %.3f blur %.1f",
			names[i], got.Exp, got.Percent, got.Scale, got.Score, got.DigitScore, got.Lead, got.LabelScore, got.Blur)
	}
}

// With the number cut out, every exp_* frame reads as a percentage-only
// 71.68. (In the running program it is the screen reader that is asked;
// the reader under it is the same pair.)
func TestExpReaderReadsABarWithoutItsNumber(t *testing.T) {
	reader := testReader(t)
	names := expFixtures()

	for i := range names {
		cut := percentOnly(t, reader.finder, loadFrame(t, framesDir+names[i]))

		lay, ok := reader.Find(cut, valobj.Rect{})
		require.True(t, ok, names[i])

		got, ok := reader.Read(cut, lay)
		require.True(t, ok, names[i])

		assert.True(t, got.PercentOnly, names[i])
		assert.Zero(t, got.Exp, names[i])
		assert.InDelta(t, 71.68, got.Percent, 1e-9, names[i])
		assert.Equal(t, "7168", got.Digits, names[i])
		assert.InDelta(t, 0.0, got.Blur, 0, names[i])

		t.Logf("%-24s [%.2f%%] scale %.4f line %.3f digit %.3f lead %.3f bracket %.3f",
			names[i], got.Percent, got.Scale, got.Score, got.DigitScore, got.Lead, got.LabelScore)
	}
}

// variant is one damaged copy of a real bar and what it truly says.
type variant struct {
	name  string
	kind  string
	frame *valobj.Frame
	truth answer
}

// variants makes the damaged copies of every real bar, with
// internal/pixel standing in for OpenCV (it matches OpenCV's output: see
// internal/pixel's tests):
//
//   - shrunk with cv2.INTER_AREA to 0.75, 0.55, 0.4 and 0.3, the sizes the
//     templates are built at,
//   - enlarged with cv2.INTER_LINEAR by 1.25, 1.5, 1.875, 2.8125 and 3.75,
//     the game's UI scales,
//   - blurred with cv2.GaussianBlur, sigma 0.5 to 2.0, the last being a
//     heavy blur,
//   - noised with normal noise of sigma 14, 30 and 60 (a heavy grain),
//
// and the same again with the number cut out first.
func variants(t testing.TB, finder *ExpFinder) []variant {
	t.Helper()

	var out []variant

	names := expFixtures()
	shrinks := []float64{0.75, 0.55, 0.4, 0.3}
	grows := []float64{1.25, 1.5, 1.875, 2.8125, 3.75}
	blurs := []float64{0.5, 0.8, 1.2, 2.0}
	grains := []float64{14, 30, 60}

	for i := range names {
		whole := loadFrame(t, framesDir+names[i])
		bases := []variant{
			{name: names[i], frame: whole, truth: realBar()},
			{name: names[i] + " without its number", kind: ", no number", frame: percentOnly(t, finder, whole), truth: realBarCut()},
		}

		for b := range bases {
			base := bases[b]

			for j := range shrinks {
				small, ok := pixel.ResizeArea(base.frame, shrinks[j], shrinks[j])
				require.True(t, ok)

				out = append(out, variant{fmt.Sprintf("%s shrunk to %g", base.name, shrinks[j]), "shrunk" + base.kind, small, base.truth})
			}

			for j := range grows {
				big, ok := pixel.ResizeLinear(base.frame, grows[j], grows[j])
				require.True(t, ok)

				out = append(out, variant{fmt.Sprintf("%s enlarged by %g", base.name, grows[j]), "enlarged" + base.kind, big, base.truth})
			}

			for j := range blurs {
				out = append(out, variant{fmt.Sprintf("%s blurred by %g", base.name, blurs[j]), "blurred" + base.kind, pixel.GaussianBlurFrame(base.frame, blurs[j]), base.truth})
			}

			for j := range grains {
				out = append(out, variant{fmt.Sprintf("%s with grain %g", base.name, grains[j]), "noised" + base.kind, grain(base.frame, grains[j], int64(3+j)), base.truth})
			}
		}
	}

	return out
}

func TestExpReaderNeverReadsADamagedBarWrong(t *testing.T) {
	t.Parallel()

	reader := testReader(t)
	all := variants(t, reader.finder)

	counts := make(map[string]*tally)
	total := &tally{}

	for i := range all {
		got := lookAt(reader, all[i].frame)

		if counts[all[i].kind] == nil {
			counts[all[i].kind] = &tally{}
		}

		counts[all[i].kind].add(all[i].name, got, all[i].truth)
		total.add(all[i].name, got, all[i].truth)
	}

	kinds := []string{"shrunk", "enlarged", "blurred", "noised", "shrunk, no number", "enlarged, no number", "blurred, no number", "noised, no number"}

	for i := range kinds {
		c := counts[kinds[i]]
		require.NotNil(t, c, kinds[i])
		t.Logf("%-20s %3d variants: %3d read right, %3d declined, %d wrong", kinds[i], c.read+c.declined+len(c.wrong), c.read, c.declined, len(c.wrong))
	}

	t.Logf("%-20s %3d variants: %3d read right, %3d declined, %d wrong", "all", len(all), total.read, total.declined, len(total.wrong))

	assert.Len(t, all, 192)
	assert.Empty(t, total.wrong, "a damaged bar is read right or not at all")

	// Enlarging is what the game itself does to its interface: every
	// enlarged bar with its number must read. The others may decline, but
	// not all of them: the floors are a little under what the reader gave
	// when this test was written, so a change that loses reads is noticed.
	assert.Equal(t, 30, counts["enlarged"].read, "every enlarged bar reads")
	assert.GreaterOrEqual(t, counts["enlarged, no number"].read, 28)
	assert.GreaterOrEqual(t, counts["shrunk"].read+counts["shrunk, no number"].read, 16)
	assert.GreaterOrEqual(t, counts["blurred"].read+counts["blurred, no number"].read, 26)
	assert.GreaterOrEqual(t, counts["noised"].read+counts["noised, no number"].read, 10)
}

// Hostile pictures: the answer is the truth or nothing, and nothing panics.
// Grey and four-channel copies are left out: a Frame is always colour.
func TestExpReaderOnHostilePictures(t *testing.T) {
	reader := testReader(t)
	bar := loadFrame(t, framesDir+"exp_win-1280x720.png")
	rng := rand.New(rand.NewSource(5))

	random := func(w, h int) *valobj.Frame {
		f := pixel.NewFrame(w, h)
		for i := range f.Pix {
			f.Pix[i] = uint8(rng.Intn(256))
		}

		return f
	}

	white := pixel.NewFrame(400, 60)
	fill(white, whole(white), 255, 255, 255)

	cases := []variant{
		{name: "1x1", frame: pixel.NewFrame(1, 1)},
		{name: "10 rows, 10000 columns of noise", frame: random(10000, 10)},
		{name: "20000 rows, 10 columns of noise", frame: random(10, 20000)},
		{name: "all white", frame: white},
		{name: "noise", frame: random(600, 120)},
		{name: "mirrored", frame: mirrored(bar)},
		{name: "two bars", frame: stacked(bar, bar)},
	}

	for cut := 0; cut < 40; cut += 3 {
		left, ok := pixel.View(bar, valobj.Rect{X: cut, Y: 0, W: bar.Width - cut, H: bar.Height})
		require.True(t, ok)

		right, ok := pixel.View(bar, valobj.Rect{X: 0, Y: 0, W: bar.Width - cut, H: bar.Height})
		require.True(t, ok)

		cases = append(cases,
			variant{name: fmt.Sprintf("cut left %d", cut), frame: left},
			variant{name: fmt.Sprintf("cut right %d", cut), frame: right})

		// The bar is 28 rows tall: the deepest cuts leave nothing.
		if cut < bar.Height {
			top, ok := pixel.View(bar, valobj.Rect{X: 0, Y: cut, W: bar.Width, H: bar.Height - cut})
			require.True(t, ok)

			bottom, ok := pixel.View(bar, valobj.Rect{X: 0, Y: 0, W: bar.Width, H: bar.Height - cut})
			require.True(t, ok)

			cases = append(cases,
				variant{name: fmt.Sprintf("cut top %d", cut), frame: top},
				variant{name: fmt.Sprintf("cut bottom %d", cut), frame: bottom})
		}
	}

	for x := 0; x < bar.Width; x += 7 {
		masked := pixel.Copy(bar)
		fill(masked, valobj.Rect{X: x, Y: 0, W: 5, H: bar.Height}, 0, 0, 0)
		cases = append(cases, variant{name: fmt.Sprintf("strip at %d", x), frame: masked})
	}

	count := &tally{}

	for i := range cases {
		count.add(cases[i].name, lookAt(reader, cases[i].frame), realBar())
	}

	t.Logf("%d hostile pictures: %d read right, %d declined, %d wrong", len(cases), count.read, count.declined, len(count.wrong))
	assert.Empty(t, count.wrong)
	assert.Positive(t, count.read, "the untouched bar is among them")
}

// Bars drawn with OpenCV from the font, at every size the game draws its
// interface at (testdata/synth/exp, written by tools/parity/exp_scenes.py):
// each reads back exactly, with or without its number.
func TestExpReaderReadsBarsDrawnByOpenCV(t *testing.T) {
	t.Parallel()

	reader := testReader(t)
	all := scenes(t, "bar")
	count := &tally{}
	smoothed := 0

	for i := range all {
		frame := loadFrame(t, synthDir+all[i].File)

		lay, ok := reader.Find(frame, valobj.Rect{})
		if !ok {
			count.add(all[i].File, answer{}, all[i].truth(t))

			continue
		}

		got, ok := reader.Read(frame, lay)
		if !ok {
			count.add(all[i].File, answer{}, all[i].truth(t))

			continue
		}

		count.add(all[i].File, answer{ok: true, exp: got.Exp, pct: got.Percent, percentOnly: got.PercentOnly}, all[i].truth(t))

		if got.Blur > 0 {
			smoothed++
		}

		// The fitted scale is the scale the bar was drawn at.
		assert.InEpsilon(t, all[i].Scale, got.Scale, 0.02, all[i].File)
	}

	t.Logf("%d drawn bars: %d read right, %d declined, %d wrong, %d needed extra smoothing", len(all), count.read, count.declined, len(count.wrong), smoothed)
	assert.Empty(t, count.wrong)
	assert.Equal(t, len(all), count.read, "every drawn bar reads")
	assert.Zero(t, smoothed, "none needs the smoothing fallback")
}

// A strip over part of a percentage-only bar must not turn 36.62 into 6.62
// or any other number.
func TestExpReaderNeverLosesADigitUnderAStrip(t *testing.T) {
	t.Parallel()

	reader := testReader(t)
	all := scenes(t, "bar")
	count := &tally{}
	looked := 0

	for i := range all {
		// Three sizes are enough: the game's own pixels, a smoothed
		// in-between size and the owner's 2x.
		if all[i].Exp != nil || all[i].Pct != "36.62" || (all[i].Scale != 1 && all[i].Scale != 1.875 && !(all[i].Scale == 2 && all[i].Block)) {
			continue
		}

		bar := loadFrame(t, synthDir+all[i].File)
		widths := []int{1, 2, 4}

		for x := 0; x < bar.Width; x += max(1, int(all[i].Scale)) {
			for w := range widths {
				cut := pixel.Copy(bar)
				fill(cut, valobj.Rect{X: x, Y: 0, W: int(float64(widths[w]) * all[i].Scale), H: bar.Height}, 0, 0, 0)

				count.add(fmt.Sprintf("%s strip at %d, %d wide", all[i].File, x, widths[w]), lookAt(reader, cut), all[i].truth(t))
				looked++
			}
		}
	}

	t.Logf("%d strips over percentage-only bars: %d read right, %d declined, %d wrong", looked, count.read, count.declined, len(count.wrong))
	require.Positive(t, looked)
	assert.Empty(t, count.wrong)
	assert.Positive(t, count.read)
	assert.Positive(t, count.declined)
}

// Wide strips: the design-size bar, enlarged as the game would, on a grey
// strip as wide as a big screen, is found and read.
func TestExpReaderFindsASmallBarOnAWideStrip(t *testing.T) {
	t.Parallel()

	reader := testReader(t)
	bar := loadFrame(t, framesDir+"exp_win-1024x768.png")

	cases := []struct {
		scale float64
		width int
		grey  uint8
	}{
		{1.875, 2560, 30}, {1.875, 2500, 30}, {1.875, 1920, 30}, {2.8125, 3840, 30}, {3.75, 5120, 30},
		{1.0, 2560, 30}, {1.0, 3840, 30}, {1.0, 5120, 30}, {1.25, 3840, 30}, {1.25, 5120, 30},
		{1.5, 5120, 30}, {1.0, 3840, 60}, {1.25, 3840, 60},
	}

	for i := range cases {
		scaled := bar
		if cases[i].scale != 1 {
			var ok bool

			scaled, ok = pixel.ResizeLinear(bar, cases[i].scale, cases[i].scale)
			require.True(t, ok)
		}

		wide := pixel.NewFrame(cases[i].width, 317)
		fill(wide, whole(wide), cases[i].grey, cases[i].grey, cases[i].grey)
		paste(wide, scaled, 12, 15)

		assert.Equal(t, realBar(), lookAt(reader, wide), "a %gx bar on a %d grey strip %d px wide", cases[i].scale, cases[i].grey, cases[i].width)
	}
}

func TestExpReaderGivesTheSameAnswerEveryTime(t *testing.T) {
	reader := testReader(t)
	frame := loadFrame(t, framesDir+"exp_win-1920x1200.png")

	lay, ok := reader.Find(frame, valobj.Rect{})
	require.True(t, ok)

	first, ok := reader.Read(frame, lay)
	require.True(t, ok)

	// The digits drawn for the first read are kept and used again; a fresh
	// reader that has drawn nothing agrees to the last bit.
	for range 3 {
		again, ok := reader.Read(frame, lay)
		require.True(t, ok)
		assert.Equal(t, first, again)
	}

	fresh, ok := testReader(t).Read(frame, lay)
	require.True(t, ok)
	assert.Equal(t, first, fresh)
}

// ownersWindow is a picture the size of the owner's game (2732 x 1536, the
// interface at 2x) with a bar drawn by OpenCV where the game puts it, on a
// background busy enough to give the finder work.
func ownersWindow(t testing.TB) *valobj.Frame {
	t.Helper()

	all := scenes(t, "bar")
	window := pixel.NewFrame(2732, 1536)
	rng := rand.New(rand.NewSource(11))

	// A dim scene with bright and green specks all over it.
	for y := range window.Height {
		row := window.Pix[y*window.Stride:]

		for x := range window.Width {
			v := uint8(40 + rng.Intn(50))
			row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = v, v, v, 0xff
		}
	}

	for range 4000 {
		x, y := rng.Intn(window.Width), rng.Intn(window.Height-80)
		if rng.Intn(2) == 0 {
			fill(window, valobj.Rect{X: x, Y: y, W: 2 + rng.Intn(12), H: 2 + rng.Intn(14)}, 255, 255, 255)
		} else {
			fill(window, valobj.Rect{X: x, Y: y, W: 2 + rng.Intn(4), H: 6 + rng.Intn(14)}, 51, 203, 153)
		}
	}

	for i := range all {
		if all[i].Scale == 2 && all[i].Block && all[i].Exp != nil && *all[i].Exp == 32813 {
			bar := loadFrame(t, synthDir+all[i].File)
			paste(window, bar, 1420, window.Height-bar.Height-4)

			return window
		}
	}

	t.Fatal("no 2x bar among the scenes")

	return nil
}

func TestExpReaderOnAWindowTheSizeOfTheOwnersGame(t *testing.T) {
	reader := testReader(t)
	window := ownersWindow(t)
	strip := NewUILayout(DefaultRules()).SearchStrip(window.Width, window.Height)

	lay, ok := reader.Find(window, strip)
	require.True(t, ok)

	got, ok := reader.Read(window, lay)
	require.True(t, ok)
	assert.Equal(t, int64(32813), got.Exp)
	assert.InDelta(t, 3.02, got.Percent, 1e-9)
	assert.InDelta(t, 2.0, got.Scale, 0.01)
	assert.InDelta(t, 0.0, got.Blur, 0)
}

// BenchmarkExpReaderLook is one look at a 2732 x 1536 frame: the search of
// the bottom strip and the read of the digits.
func BenchmarkExpReaderLook(b *testing.B) {
	reader := testReader(b)
	window := ownersWindow(b)
	strip := NewUILayout(DefaultRules()).SearchStrip(window.Width, window.Height)

	b.ResetTimer()

	for range b.N {
		lay, ok := reader.Find(window, strip)
		if !ok {
			b.Fatal("not found")
		}

		if _, ok := reader.Read(window, lay); !ok {
			b.Fatal("not read")
		}
	}
}

// BenchmarkExpReaderRead is the read alone, once the line is known.
func BenchmarkExpReaderRead(b *testing.B) {
	reader := testReader(b)
	window := ownersWindow(b)

	lay, ok := reader.Find(window, NewUILayout(DefaultRules()).SearchStrip(window.Width, window.Height))
	if !ok {
		b.Fatal("not found")
	}

	b.ResetTimer()

	for range b.N {
		if _, ok := reader.Read(window, lay); !ok {
			b.Fatal("not read")
		}
	}
}
