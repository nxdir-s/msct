package domain

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// Where the recorded filter probes and the stored bar are, from this
// package (tools/parity wrote the probes).
const (
	filterDir     string = "../../../testdata/synth/filter/"
	filterBarPath string = "../../../assets/filter_bar.bar.png"
)

// filterScenes is testdata/synth/filter/scenes.json: probe pictures cut
// from the status bar, with the recorded measure and vote of each, and
// where the probe looks at each window size.
type filterScenes struct {
	Scenes []struct {
		File     string  `json:"file"`
		Window   []int   `json:"window"`
		Box      []int   `json:"box"`
		Filtered bool    `json:"filtered"`
		Match    float64 `json:"match"`
		Bright   float64 `json:"bright"`
		Vote     string  `json:"vote"`
	} `json:"scenes"`
	Boxes []struct {
		Window []int   `json:"window"`
		Box    []int   `json:"box"`
		Scale  float64 `json:"scale"`
	} `json:"boxes"`
}

func loadFilterScenes(t testing.TB) filterScenes {
	t.Helper()

	data, err := os.ReadFile(filterDir + "scenes.json")
	require.NoError(t, err)

	var out filterScenes
	require.NoError(t, json.Unmarshal(data, &out))
	require.NotEmpty(t, out.Scenes)
	require.NotEmpty(t, out.Boxes)

	return out
}

func testFilterBar(t testing.TB) *entity.FilterBar {
	t.Helper()

	data, err := os.ReadFile(filterBarPath)
	require.NoError(t, err)

	bar, err := entity.ParseFilterBar(data)
	require.NoError(t, err)

	return bar
}

func testFilter(t testing.TB) *FilterWatch {
	t.Helper()

	return NewFilterWatch(DefaultRules(), testFilterBar(t))
}

// at is a moment so many seconds into a test.
func at(seconds float64) time.Time {
	return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).Add(time.Duration(seconds * float64(time.Second)))
}

// window is a black game window of the scene's size with the probe picture
// where the probe looks.
func window(t testing.TB, w *FilterWatch, width, height int, probe *valobj.Frame) *valobj.Frame {
	t.Helper()

	frame := pixel.NewFrame(width, height)
	fill(frame, valobj.Rect{W: width, H: height}, 0, 0, 0)

	if probe != nil {
		box := w.ProbeBox(width, height)
		paste(frame, probe, box.X, box.Y)
	}

	return frame
}

// feedTimes feeds frame n times, a probe interval apart, from t0, and
// returns the moment after the last.
func feedTimes(w *FilterWatch, frame *valobj.Frame, n int, t0 float64) float64 {
	for range n {
		w.Feed(at(t0), frame)
		t0 += DefaultRules().Filter.EverySeconds
	}

	return t0
}

// Where the probe looks, at every window size the recorded answers go
// through.
func TestFilterWatchProbeBox(t *testing.T) {
	scenes := loadFilterScenes(t)
	w := testFilter(t)
	layout := NewUILayout(DefaultRules())

	for i := range scenes.Boxes {
		c := scenes.Boxes[i]
		box := w.ProbeBox(c.Window[0], c.Window[1])

		assert.Equal(t, c.Box, []int{box.X, box.Y, box.W, box.H}, "%v", c.Window)
		assert.InDelta(t, c.Scale, layout.DefaultScale(c.Window[1]), 1e-12, "%v", c.Window)
	}

	assert.Len(t, scenes.Boxes, 12)
}

// One picture: the recorded Default bar votes off and the filtered bar
// votes on, with the match and the bright share the answers record.
func TestFilterWatchMeasuresTheRecordedProbes(t *testing.T) {
	scenes := loadFilterScenes(t)
	w := testFilter(t)

	for i := range scenes.Scenes {
		c := scenes.Scenes[i]
		probe := loadFrame(t, filterDir+c.File)

		require.Equal(t, c.Box[2:], []int{probe.Width, probe.Height}, c.File)

		got, ok := w.Measure(probe, whole(probe))
		require.True(t, ok, c.File)

		// The shrunk probe is OpenCV's to within one grey level a pixel;
		// the bright share is exact.
		assert.InDelta(t, c.Match, got.Match, 2e-4, c.File)
		assert.InDelta(t, c.Bright, got.Bright, 6e-6, c.File)

		vote, ok := w.Vote(got)
		require.True(t, ok, c.File)

		want := valobj.FilterOff
		if c.Vote == "on" {
			want = valobj.FilterOn
		}

		assert.Equal(t, want, vote, c.File)
		assert.Equal(t, c.Filtered, vote == valobj.FilterOn, c.File)
		t.Logf("%-30s match %.5f (recorded %.5f) bright %.5f (recorded %.5f)", c.File, got.Match, c.Match, got.Bright, c.Bright)
	}

	assert.Len(t, scenes.Scenes, 8)
}

// A picture that is not the bar casts no vote.
func TestFilterWatchIgnoresWhatIsNotTheBar(t *testing.T) {
	w := testFilter(t)
	good := loadFrame(t, filterDir+"probe_1920x1080_filtered.png")

	black := pixel.NewFrame(good.Width, good.Height)
	fill(black, whole(black), 0, 0, 0)

	white := pixel.NewFrame(good.Width, good.Height)
	fill(white, whole(white), 255, 255, 255)

	covered := pixel.Copy(good)
	fill(covered, valobj.Rect{W: good.Width / 2, H: good.Height}, 255, 255, 255)

	// The bar at another place: rolled down a third of its height.
	shifted := pixel.NewFrame(good.Width, good.Height)
	third := good.Height / 3
	paste(shifted, good, 0, third)
	paste(shifted, good, 0, third-good.Height)

	others := map[string]*valobj.Frame{
		"black": black, "white": white, "noise": grain(black, 90, 3), "half covered": covered, "shifted a third of its height": shifted,
	}

	for name, pic := range others {
		got, ok := w.Measure(pic, whole(pic))
		require.True(t, ok, name)

		_, votes := w.Vote(got)
		assert.False(t, votes, "%s: match %.3f", name, got.Match)
	}

	// A probe smaller than the bar, or none.
	_, ok := w.Measure(good, valobj.Rect{W: 400, H: 20})
	assert.False(t, ok)

	_, ok = w.Measure(nil, valobj.Rect{})
	assert.False(t, ok)
}

// The held state, scenario for scenario.
func TestFilterWatchHoldsItsState(t *testing.T) {
	rules := DefaultRules().Filter
	bar := testFilterBar(t)

	w := NewFilterWatch(DefaultRules(), bar)
	on := window(t, w, 1920, 1080, loadFrame(t, filterDir+"probe_1920x1080_filtered.png"))
	off := window(t, w, 1920, 1080, loadFrame(t, filterDir+"probe_1920x1080_default.png"))
	black := window(t, w, 1920, 1080, nil)

	// A new watch is unknown: not off, not on.
	assert.Equal(t, valobj.FilterUnknown, w.State())
	assert.False(t, w.Filtered())

	require.False(t, w.Settle(1920, 1080, valobj.UIModeUnknown))
	feedTimes(w, on, rules.Votes-1, 100)
	assert.Equal(t, valobj.FilterUnknown, w.State(), "two filtered looks are not enough")

	feedTimes(w, on, 1, 110)
	assert.Equal(t, valobj.FilterOn, w.State(), "three filtered looks in a row: on")
	assert.True(t, w.Filtered())

	now := feedTimes(w, off, rules.Votes-1, 120)
	assert.Equal(t, valobj.FilterOn, w.State(), "two Default looks after it do not flip it back")

	now = feedTimes(w, on, 1, now)
	now = feedTimes(w, off, rules.Votes-1, now)
	assert.Equal(t, valobj.FilterOn, w.State(), "a filtered look in between starts the count again")

	feedTimes(w, off, 1, now)
	assert.Equal(t, valobj.FilterOff, w.State(), "three Default looks in a row: off")
	assert.False(t, w.Filtered())

	now = feedTimes(w, off, 1, 500)
	for range 10 {
		now = feedTimes(w, black, 1, now)
	}

	assert.Equal(t, valobj.FilterOff, w.State(), "pictures that are not the bar change nothing, however many")

	// A picture without a vote between agreeing looks does not restart
	// the count.
	w2 := NewFilterWatch(DefaultRules(), bar)
	w2.Settle(1920, 1080, valobj.UIModeUnknown)
	now = feedTimes(w2, on, 2, 100)
	feedTimes(w2, black, 1, now)
	feedTimes(w2, on, 1, now+1)
	assert.Equal(t, valobj.FilterOn, w2.State())

	// Looks far apart in time do not add up.
	w3 := NewFilterWatch(DefaultRules(), bar)
	w3.Settle(1920, 1080, valobj.UIModeUnknown)
	feedTimes(w3, on, 2, 100)
	feedTimes(w3, on, 1, 100+2*rules.EverySeconds+rules.RunSeconds+1)
	assert.Equal(t, valobj.FilterUnknown, w3.State())

	// A window whose bottom is off the picture holds no whole probe: no
	// vote. Neither does no picture at all.
	w4 := NewFilterWatch(DefaultRules(), bar)
	w4.Settle(1920, 1080, valobj.UIModeUnknown)

	cut, ok := pixel.View(on, valobj.Rect{W: 1920, H: 1050})
	require.True(t, ok)

	// The cut frame still says it is 1920 x 1080 tall to the watch only
	// through Settle; Feed measures the frame it gets.
	feedTimes(w4, pixel.Copy(cut), 6, 100)
	feedTimes(w4, nil, 6, 200)
	assert.Equal(t, valobj.FilterUnknown, w4.State())

	// The probe is taken every EverySeconds, not more often.
	w5 := NewFilterWatch(DefaultRules(), bar)
	assert.True(t, w5.Due(at(0)), "the first probe is due at once")
	assert.True(t, NewFilterWatch(DefaultRules(), bar).Due(at(10)))

	w6 := NewFilterWatch(DefaultRules(), bar)
	require.True(t, w6.Due(at(10)))
	assert.False(t, w6.Due(at(10.5)))
	assert.True(t, w6.Due(at(10+rules.EverySeconds)))
}

// Sizes where the filter does nothing, Ideal, and no reference bar.
func TestFilterWatchSettlesWithoutAPicture(t *testing.T) {
	bar := testFilterBar(t)

	small := [][2]int{{1024, 768}, {1280, 720}, {1366, 768}, {800, 600}}

	for i := range small {
		size := small[i]
		w := NewFilterWatch(DefaultRules(), bar)

		assert.True(t, w.Settle(size[0], size[1], valobj.UIModeUnknown), "%v", size)
		assert.Equal(t, valobj.FilterNoEffect, w.State(), "%v: drawn 1:1", size)
		assert.False(t, w.Filtered())
	}

	large := [][2]int{{1600, 900}, {1920, 1080}, {1920, 1200}, {2560, 1440}, {2732, 1536}, {3840, 2160}, {5120, 2880}}

	for i := range large {
		size := large[i]
		w := NewFilterWatch(DefaultRules(), bar)

		assert.False(t, w.Settle(size[0], size[1], valobj.UIModeUnknown), "%v: an enlarged UI is probed", size)
		assert.Equal(t, valobj.FilterUnknown, w.State(), "%v", size)
	}

	// A known Ideal UI is off at once (the filter has no Ideal version).
	ideal := NewFilterWatch(DefaultRules(), bar)
	assert.True(t, ideal.Settle(1920, 1080, valobj.UIModeIdeal))
	assert.Equal(t, valobj.FilterOff, ideal.State())

	// A known Default UI is probed.
	assert.False(t, NewFilterWatch(DefaultRules(), bar).Settle(1920, 1080, valobj.UIModeDefault))

	// With no reference bar the state stays unknown at an enlarged size
	// and nothing is probed.
	none := NewFilterWatch(DefaultRules(), nil)
	assert.True(t, none.Settle(1920, 1080, valobj.UIModeUnknown))
	assert.Equal(t, valobj.FilterUnknown, none.State())

	// A new window size starts over; shrinking to a 1:1 size says no
	// effect, and growing again starts unknown.
	w := NewFilterWatch(DefaultRules(), bar)
	on := window(t, w, 1920, 1080, loadFrame(t, filterDir+"probe_1920x1080_filtered.png"))

	w.Settle(1920, 1080, valobj.UIModeUnknown)
	feedTimes(w, on, 3, 100)
	require.Equal(t, valobj.FilterOn, w.State())

	w.Settle(2560, 1440, valobj.UIModeUnknown)
	assert.Equal(t, valobj.FilterUnknown, w.State())

	w.Settle(1920, 1080, valobj.UIModeUnknown)
	feedTimes(w, on, 3, 200)
	require.Equal(t, valobj.FilterOn, w.State())

	w.Settle(1366, 768, valobj.UIModeUnknown)
	assert.Equal(t, valobj.FilterNoEffect, w.State())

	w.Settle(1920, 1080, valobj.UIModeUnknown)
	assert.Equal(t, valobj.FilterUnknown, w.State())
}

// Look is the three steps in one, as the screen uses it: three probes two
// seconds apart turn the state on, and looks in between take no probe.
func TestFilterWatchLook(t *testing.T) {
	w := testFilter(t)
	on := window(t, w, 1920, 1080, loadFrame(t, filterDir+"probe_1920x1080_filtered.png"))

	assert.Equal(t, valobj.FilterUnknown, w.Look(on, valobj.UIModeUnknown, at(0)))
	assert.Equal(t, valobj.FilterUnknown, w.Look(on, valobj.UIModeUnknown, at(0.5)))
	assert.Equal(t, valobj.FilterUnknown, w.Look(on, valobj.UIModeUnknown, at(1)))
	assert.Equal(t, valobj.FilterUnknown, w.Look(on, valobj.UIModeUnknown, at(2)))
	assert.Equal(t, valobj.FilterUnknown, w.Look(on, valobj.UIModeUnknown, at(3.9)))
	assert.Equal(t, valobj.FilterOn, w.Look(on, valobj.UIModeUnknown, at(4)))

	probe, ok := w.Last()
	require.True(t, ok)
	assert.Greater(t, probe.Match, 0.95)

	// A small window: no effect, whatever it shows.
	small := pixel.NewFrame(1024, 768)
	assert.Equal(t, valobj.FilterNoEffect, w.Look(small, valobj.UIModeUnknown, at(5)))

	// No frame at all forgets everything.
	assert.Equal(t, valobj.FilterUnknown, w.Look(nil, valobj.UIModeUnknown, at(6)))
	assert.Equal(t, valobj.FilterOff, w.Look(on, valobj.UIModeIdeal, at(7)), "Ideal has no filter")
}

// doubledBar is the stored status bar drawn block for block at twice
// its size, as a display with two pixels per point shows a game that draws
// its interface 1:1; its light greys are clipped to white, so that it has
// as much white as the filter leaves.
func doubledBar(t testing.TB) *valobj.Frame {
	t.Helper()

	bar := testFilterBar(t)
	out := pixel.NewFrame(2*entity.FilterBarWidth, 2*entity.FilterBarHeight)

	for y := range out.Height {
		for x := range out.Width {
			v := bar.Pix[(y/2)*entity.FilterBarWidth+x/2]
			if v >= 150 {
				v = 255
			}

			at := y*out.Stride + x*4
			out.Pix[at], out.Pix[at+1], out.Pix[at+2], out.Pix[at+3] = v, v, v, 0xff
		}
	}

	return out
}

// A bar drawn block for block at a whole scale is never the filtered one,
// whatever its share of white. The recorded filtered bar at the same size,
// a sharpened smooth enlargement, still is.
func TestFilterWatchABlockDoubledBarIsNotFiltered(t *testing.T) {
	t.Parallel()

	scenes := loadFilterScenes(t)

	// The doubled bar in the owner's window size: the match and the
	// bright share alone would say "on".
	w := testFilter(t)
	frame := window(t, w, 2732, 1536, doubledBar(t))
	box := w.ProbeBox(2732, 1536)

	probe, ok := w.Measure(frame, box)
	require.True(t, ok)

	vote, ok := w.Vote(probe)
	require.True(t, ok, "it is the bar (match %.3f)", probe.Match)
	require.Equal(t, valobj.FilterOn, vote, "bright share %.3f", probe.Bright)

	assert.True(t, w.Blocky(frame, box))

	feedTimes(w, frame, 5, 0)
	assert.Equal(t, valobj.FilterOff, w.State())
	assert.False(t, w.Filtered())

	// Moved by one pixel the blocks are still blocks: the grid's place
	// does not matter.
	shifted := pixel.NewFrame(2732, 1536)
	fill(shifted, valobj.Rect{W: 2732, H: 1536}, 0, 0, 0)
	paste(shifted, doubledBar(t), box.X+1, box.Y+1)
	assert.True(t, w.Blocky(shifted, valobj.Rect{X: box.X + 1, Y: box.Y + 1, W: box.W, H: box.H}))

	// The recorded probes are smooth enlargements: none is blocky, at
	// a whole scale or any other, and their votes stand.
	for i := range scenes.Scenes {
		s := &scenes.Scenes[i]

		fw := testFilter(t)
		pic := window(t, fw, s.Window[0], s.Window[1], loadFrame(t, filterDir+s.File))

		assert.False(t, fw.Blocky(pic, fw.ProbeBox(s.Window[0], s.Window[1])), s.File)

		feedTimes(fw, pic, 3, 0)

		want := valobj.FilterOff
		if s.Filtered {
			want = valobj.FilterOn
		}

		assert.Equal(t, want, fw.State(), s.File)
	}

	// A flat picture has no blocks to see, and a scale that is not whole
	// has none to look for.
	flat := pixel.NewFrame(2732, 1536)
	fill(flat, valobj.Rect{W: 2732, H: 1536}, 90, 90, 90)
	assert.False(t, w.Blocky(flat, box))
	assert.False(t, w.Blocky(nil, box))

	odd := window(t, w, 1920, 1080, doubledBar(t))
	assert.False(t, w.Blocky(odd, valobj.Rect{X: 0, Y: 900, W: 1920, H: 180}))
}
