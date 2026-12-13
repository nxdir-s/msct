package domain

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// blockTally is how the bars of one size and kind read, with the block
// drawing and without it.
type blockTally struct {
	bars                 int
	readWith, readBefore int
	wrong                int
	byBlock              int
	lowWith, lowBefore   float64
}

// The block drawing is msct's addition: the font drawn block for block, as
// the game draws its interface at a whole scale, tried beside the smooth
// drawing where the fitted scale is within half a percent of a whole number
// from 2 up. The better drawing wins, and every threshold is where it was.
//
// On msct's own drawn bars (tools/parity/exp_scenes.py, drawn by OpenCV
// with nearest-neighbour scaling at 2x and 3x) it must read every bar,
// score higher than the smooth drawing alone, and leave everything else
// exactly as it was: the 1x bars, the smooth bars, and the smooth 2x bars,
// where the smooth drawing is the right one.
func TestBlockDrawingOnDrawnBars(t *testing.T) {
	// Heavy and on its own: it shares nothing with the other tests, so it
	// runs beside them (the race detector makes it many times slower).
	t.Parallel()

	rules := DefaultRules()
	with := NewExpReader(rules, testFont(t))

	smoothRules := DefaultRules()
	smoothRules.Digits.BlockMinScale = 1e9
	without := NewExpReader(smoothRules, testFont(t))

	require.Equal(t, 0.005, rules.Digits.BlockNear)
	require.Equal(t, 2, rules.Digits.BlockMinScale)

	// Everything but the two rules of the block drawing is the same.
	same := smoothRules
	same.Digits.BlockMinScale = rules.Digits.BlockMinScale
	require.Equal(t, rules, same, "no threshold changed")

	all := scenes(t, "bar")
	require.NotEmpty(t, all)

	tallies := map[string]*blockTally{}
	keys := []string{}

	for i := range all {
		s := &all[i]
		frame := loadFrame(t, synthDir+s.File)

		lay, found := with.Find(frame, valobj.Rect{})
		require.True(t, found, s.File)

		kind := "smooth"
		if s.Block {
			kind = "block"
		}

		key := strconv.FormatFloat(s.Scale, 'f', 4, 64) + " " + kind

		c := tallies[key]
		if c == nil {
			c = &blockTally{lowWith: 1, lowBefore: 1}
			tallies[key] = c
			keys = append(keys, key)
		}

		c.bars++

		after, okWith := with.Read(frame, lay)
		before, okBefore := without.Read(frame, lay)

		right := func(got valobj.ExpReading) bool {
			if strconv.FormatFloat(got.Percent, 'f', 2, 64) != s.Pct {
				return false
			}

			if s.Exp == nil {
				return got.PercentOnly
			}

			return !got.PercentOnly && got.Exp == *s.Exp
		}

		if okWith {
			c.readWith++
			c.lowWith = min(c.lowWith, after.Score)

			if !right(after) {
				c.wrong++
			}

			if after.Block {
				c.byBlock++
			}
		}

		if okBefore {
			c.readBefore++
			c.lowBefore = min(c.lowBefore, before.Score)

			assert.True(t, right(before), s.File)
			assert.False(t, before.Block, s.File)
		}

		whole := s.Scale >= 2 && s.Scale == float64(int(s.Scale))

		switch {
		case whole && s.Block:
			// The game's own way of drawing at this size: read, by the
			// block drawing, and at least as well as before.
			require.True(t, okWith, s.File)
			assert.True(t, after.Block, s.File)
			assert.Zero(t, after.Blur, s.File)

			if okBefore {
				assert.GreaterOrEqual(t, after.Score, before.Score, s.File)
			}
		default:
			// Everything else reads exactly as it did.
			assert.Equal(t, okBefore, okWith, s.File)
			assert.False(t, after.Block, s.File)

			if okWith && okBefore {
				assert.Equal(t, before, after, s.File)
			}
		}
	}

	wrong := 0

	for i := range keys {
		c := tallies[keys[i]]
		wrong += c.wrong

		t.Logf("%-14s %2d bars: read %2d with the block drawing (lowest line %.3f, %2d by it), %2d without (lowest line %.3f), %d wrong",
			keys[i], c.bars, c.readWith, c.lowWith, c.byBlock, c.readBefore, c.lowBefore, c.wrong)
	}

	assert.Zero(t, wrong)

	two, three := tallies["2.0000 block"], tallies["3.0000 block"]
	require.NotNil(t, two)
	require.NotNil(t, three)

	assert.Equal(t, two.bars, two.readWith)
	assert.Equal(t, two.bars, two.byBlock)
	assert.Equal(t, three.bars, three.readWith)
	assert.Equal(t, three.bars, three.byBlock)
	assert.Greater(t, two.lowWith, two.lowBefore)
	assert.Greater(t, two.lowWith, 0.98, "block for block, the drawing is the picture")
	assert.Greater(t, three.lowWith, 0.98)

	if smooth := tallies["2.0000 smooth"]; smooth != nil {
		assert.Zero(t, smooth.byBlock, "a smooth 2x bar is the smooth drawing's")
	}
}
