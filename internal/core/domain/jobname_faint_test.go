package domain

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// textTestFaintScene is the class tests' strip with the HP bar as a
// smoothed interface draws it: its outline too faint for the letters' white
// check (grey of the given value), with only pieces of it fully white.
func textTestFaintScene(value uint8) *valobj.Frame {
	f := textTestJobStrip()

	textTestPaint(f, valobj.Rect{X: textTestBarX, Y: textTestBarY, W: textTestBarW, H: textTestBarH}, value, value, value)
	// The corners stay white: pieces far too small to be a bar.
	textTestWhite(f, valobj.Rect{X: textTestBarX, Y: textTestBarY, W: 12, H: textTestBarH})
	textTestWhite(f, valobj.Rect{X: textTestBarX + textTestBarW - 12, Y: textTestBarY, W: 12, H: textTestBarH})

	textTestJobLabel(f)
	textTestJobLetters(f, textTestClassX, textTestClassN)

	return f
}

// On the owner's game in full screen (the interface smoothed to 1.32) the
// HP bar's outline is fainter than the letters' white check asks for, and
// no blob of that check is the bar. The bar alone is then looked for with a
// gentler check; the label and the class word are found from it as always.
func TestJobNameFindsAFaintBar(t *testing.T) {
	// Grey 175 is 0.28 white: under the letters' 0.3, over the bar's 0.2.
	scene := textTestFaintScene(175)

	fake := &fakeTextReader{answers: [][]string{textTestTries(6, "Bandit")}}

	look, err := textTestJobName(fake).Read(context.Background(), scene, textTestJobStart(), textTestJobGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, "Bandit", look.Text)
	assert.Equal(t, textTestJobLine(), look.Line, "the same word as beside a bar of full white")
	require.Len(t, fake.calls, 1)

	// Without the second look for the bar: no bar, no class.
	strict := DefaultRules()
	strict.Job.BarWhite = 0
	fake = &fakeTextReader{}

	look, err = NewJobName(strict, fake, entity.DefaultJobs()).Read(context.Background(), scene, textTestJobStart(), textTestJobGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, valobj.TextLook{Why: jobWhyNoBar}, look)
	assert.Empty(t, fake.calls)

	// A bar fainter than the gentler check too (grey 165 is 0.17 white)
	// is no bar.
	fake = &fakeTextReader{}

	look, err = textTestJobName(fake).Read(context.Background(), textTestFaintScene(165), textTestJobStart(), textTestJobGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, valobj.TextLook{Why: jobWhyNoBar}, look)
	assert.Empty(t, fake.calls)

	// A bar of full white is found by the first check, as before: the
	// gentler one changes nothing about it.
	fake = &fakeTextReader{answers: [][]string{textTestTries(6, "Bandit")}}

	look, err = textTestJobName(fake).Read(context.Background(), textTestJobScene(), textTestJobStart(), textTestJobGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, textTestJobLine(), look.Line)
}
