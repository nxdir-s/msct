package domain

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// gameSizes is the window sizes the game offers and three more.
func gameSizes() []valobj.Point {
	return []valobj.Point{
		{X: 800, Y: 600}, {X: 1024, Y: 768}, {X: 1280, Y: 720}, {X: 1366, Y: 768}, {X: 1920, Y: 1080},
		{X: 1920, Y: 1200}, {X: 2560, Y: 1440}, {X: 2560, Y: 1600}, {X: 2732, Y: 1536}, {X: 3840, Y: 2160},
		{X: 5120, Y: 2880}, {X: 4096, Y: 2160}, {X: 3440, Y: 1440},
	}
}

func TestUILayoutCandidates(t *testing.T) {
	ui := NewUILayout(DefaultRules())
	sizes := gameSizes()

	for i := range sizes {
		h := sizes[i].Y
		pairs := ui.Candidates(h)
		require.NotEmpty(t, pairs, "height %d", h)

		// Default is tried first, at window height / 768, never below 1x.
		assert.NotEqual(t, valobj.UIModeIdeal, pairs[0].Mode, "height %d", h)
		assert.InDelta(t, math.Max(1, float64(h)/768), pairs[0].Scale, 1e-6, "height %d", h)

		// No scale is tried twice.
		for a := range pairs {
			for b := a + 1; b < len(pairs); b++ {
				assert.Greater(t, math.Abs(pairs[a].Scale-pairs[b].Scale), 0.01*pairs[a].Scale, "height %d", h)
			}
		}

		// Ideal's own step comes right after Default, when it differs.
		step := float64(ui.IdealStep(h))
		if math.Abs(ui.DefaultScale(h)-step) > 1e-6 {
			require.Greater(t, len(pairs), 1, "height %d", h)
			assert.Equal(t, valobj.UIScale{Mode: valobj.UIModeIdeal, Scale: step}, pairs[1], "height %d", h)
		}

		// Every whole step up to the highest is tried.
		for k := 1; k <= DefaultRules().Layout.MaxStep; k++ {
			found := false

			for a := range pairs {
				found = found || math.Abs(pairs[a].Scale-float64(k)) <= 1e-6
			}

			assert.True(t, found, "height %d has no %dx", h, k)
		}
	}
}

func TestUILayoutSteps(t *testing.T) {
	ui := NewUILayout(DefaultRules())

	// Ideal is 1x at 720, 1080 and 1200; 2x from 1440 up; never below 1x.
	assert.Equal(t, 1, ui.IdealStep(720))
	assert.Equal(t, 1, ui.IdealStep(1080))
	assert.Equal(t, 1, ui.IdealStep(1200))
	assert.Equal(t, 2, ui.IdealStep(1440))
	assert.Equal(t, 2, ui.IdealStep(1600))
	assert.Equal(t, 2, ui.IdealStep(2160))
	assert.Equal(t, 2, ui.IdealStep(2880))
	assert.Equal(t, 1, ui.IdealStep(600))

	// Default is 1x below 768.
	assert.InDelta(t, 1.0, ui.DefaultScale(600), 0)
	assert.InDelta(t, 1.0, ui.DefaultScale(720), 0)
	assert.InDelta(t, 2.0, ui.DefaultScale(1536), 0, "the owner's game: 2732 x 1536")

	// Below 768 both modes draw 1x: one candidate of unknown mode, then 2x.
	below := []valobj.UIScale{{Mode: valobj.UIModeUnknown, Scale: 1}, {Mode: valobj.UIModeIdeal, Scale: 2}}
	assert.Equal(t, below, ui.Candidates(720))
	assert.Equal(t, below, ui.Candidates(600))

	// At 1440 Default (1.875) and Ideal 2x are both tried, then 1x.
	assert.Equal(t, []valobj.UIScale{
		{Mode: valobj.UIModeDefault, Scale: 1.875},
		{Mode: valobj.UIModeIdeal, Scale: 2},
		{Mode: valobj.UIModeIdeal, Scale: 1},
	}, ui.Candidates(1440))

	// At 768 both modes draw the same.
	at768 := ui.Candidates(768)
	assert.Equal(t, valobj.UIScale{Mode: valobj.UIModeUnknown, Scale: 1}, at768[0])

	ones := 0

	for i := range at768 {
		if math.Abs(at768[i].Scale-1) <= 1e-6 {
			ones++
		}
	}

	assert.Equal(t, 1, ones)
}

func TestUILayoutModeFromGlyphHeight(t *testing.T) {
	ui := NewUILayout(DefaultRules())

	cases := []struct {
		name   string
		gh     float64
		height int
		want   valobj.UIScale
		ok     bool
	}{
		{"gh 11 at 1080p: Default", 11, 1080, valobj.UIScale{Mode: valobj.UIModeDefault, Scale: 1080.0 / 768}, true},
		{"gh 7 at 1080p: Ideal 1x", 7, 1080, valobj.UIScale{Mode: valobj.UIModeIdeal, Scale: 1}, true},
		{"gh 14 at 1440p: both Default 1.875 and Ideal 2x give 14", 14, 1440, valobj.UIScale{}, false},
		{"gh 7 at 1440p: Ideal 1x, the other step", 7, 1440, valobj.UIScale{Mode: valobj.UIModeIdeal, Scale: 1}, true},
		{"gh 7 at 800x600: both modes are 1x", 7, 600, valobj.UIScale{}, false},
		{"gh 20 at 4K: Default", 20, 2160, valobj.UIScale{Mode: valobj.UIModeDefault, Scale: 2160.0 / 768}, true},
		{"gh 14 at 4K: Ideal 2x", 14, 2160, valobj.UIScale{Mode: valobj.UIModeIdeal, Scale: 2}, true},
		{"gh 14 at 5K: Ideal 2x", 14, 2880, valobj.UIScale{Mode: valobj.UIModeIdeal, Scale: 2}, true},
		{"at 768 it cannot tell", 7, 768, valobj.UIScale{}, false},
		{"at 1280x720 it cannot tell", 7, 720, valobj.UIScale{}, false},
		{"no gh", 0, 1080, valobj.UIScale{}, false},
		{"a NaN gh", math.NaN(), 1080, valobj.UIScale{}, false},
		{"a gh that fits neither mode", 30, 1080, valobj.UIScale{}, false},
		{"the owner's game, gh 14 at 1536: Default and Ideal are both 2x", 14, 1536, valobj.UIScale{}, false},
	}

	for i := range cases {
		got, ok := ui.ModeFromGlyphHeight(cases[i].gh, cases[i].height)
		assert.Equal(t, cases[i].ok, ok, cases[i].name)
		assert.Equal(t, cases[i].want.Mode, got.Mode, cases[i].name)
		assert.InDelta(t, cases[i].want.Scale, got.Scale, 1e-12, cases[i].name)
	}

	// The table of digit heights never goes down as windows grow.
	for h := 500; h < 3000; h += 10 {
		assert.LessOrEqual(t, ui.DefaultGlyphHeight(h), ui.DefaultGlyphHeight(h+10), "height %d", h)
	}
}

func TestUILayoutDesignAreaAndWindow(t *testing.T) {
	ui := NewUILayout(DefaultRules())
	sizes := []valobj.Point{{X: 1024, Y: 768}, {X: 1920, Y: 1080}, {X: 3840, Y: 2160}, {X: 5120, Y: 2880}}

	for i := range sizes {
		w, h := sizes[i].X, sizes[i].Y
		scales := []float64{float64(h) / 768, 1, 2}

		for s := range scales {
			there := ui.ToWindow(valobj.PointF{X: 760, Y: 573}, w, h, scales[s])
			back := ui.ToDesign(there, w, h, scales[s])
			assert.InDelta(t, 760.0, back.X, 1e-6)
			assert.InDelta(t, 573.0, back.Y, 1e-6)
		}

		// The design area's bottom centre is the window's.
		assert.Equal(t, valobj.PointF{X: float64(w) / 2, Y: float64(h)}, ui.ToWindow(valobj.PointF{X: 512, Y: 768}, w, h, 2))
	}
}

func TestUILayoutSearchStrip(t *testing.T) {
	ui := NewUILayout(DefaultRules())

	// The bottom 22% of the picture: top = int(height * 0.78).
	assert.Equal(t, valobj.Rect{X: 0, Y: 1198, W: 2732, H: 338}, ui.SearchStrip(2732, 1536))
	assert.Equal(t, valobj.Rect{X: 0, Y: 599, W: 1024, H: 169}, ui.SearchStrip(1024, 768))

	strip := ui.SearchStrip(1920, 1080)
	assert.Equal(t, 1080, strip.Y+strip.H, "the strip ends at the bottom of the picture")
}
