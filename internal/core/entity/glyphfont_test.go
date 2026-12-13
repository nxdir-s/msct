package entity

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const glyphFontDir string = "../../../assets/fonts_v2/"

func TestParseGlyphFontReadsTheMesosDigits(t *testing.T) {
	data, err := os.ReadFile(glyphFontDir + "mesos.json")
	require.NoError(t, err)

	font, err := ParseGlyphFont(data)
	require.NoError(t, err)

	assert.Equal(t, "mesos", font.Name)
	assert.Equal(t, 10, font.Rows())
	assert.Equal(t, 12, font.Height())
	assert.Equal(t, OutlineNone, font.Rule)
	assert.Equal(t, ",0123456789", font.Chars())
	assert.Equal(t, 6, font.MaxAdvance())
	assert.Empty(t, font.Styles)

	seven := font.Glyphs['7']
	assert.Equal(t, 5, seven.Width)
	assert.Equal(t, 6, seven.Advance)
	assert.Equal(t, []uint8{1, 1, 1, 1, 1}, seven.Rows[0])
	assert.Equal(t, []uint8{0, 0, 0, 0, 1}, seven.Rows[1])

	comma := font.Glyphs[',']
	assert.Equal(t, 4, comma.Advance)
	assert.Equal(t, []uint8{0, 0, 1, 0, 0}, comma.Rows[9], "the comma hangs under the digits")

	for y := range font.Fill {
		assert.Equal(t, [3]float32{}, font.Fill[y], "the digits are black")
	}
}

func TestParseGlyphFontReadsThePotionCounts(t *testing.T) {
	data, err := os.ReadFile(glyphFontDir + "potion_count.json")
	require.NoError(t, err)

	font, err := ParseGlyphFont(data)
	require.NoError(t, err)

	assert.Equal(t, "potion_count", font.Name)
	assert.Equal(t, 9, font.Rows())
	assert.Equal(t, OutlineCross, font.Rule)
	assert.Equal(t, "0123456789", font.Chars())
	assert.Equal(t, 8, font.MaxAdvance())
	assert.Equal(t, 5, font.Glyphs['1'].Advance, "a one is narrower than the other digits")
	assert.Equal(t, [3]float32{255, 255, 255}, font.Fill[0])
	assert.Equal(t, [3]float32{255, 204, 153}, font.Fill[8], "the rows shade from white to blue")
	assert.Equal(t, [2]float64{-0.02, -10.9}, font.Styles["keyboard"].Origin)
	assert.Equal(t, [2]float64{-0.06, -10.59}, font.Styles["controller"].Origin)
	assert.Equal(t, [2]float64{0.3, -12.1}, font.Styles["inventory"].Origin, "the Use tab's counts")
}

func TestParseGlyphFontRefusesABadAsset(t *testing.T) {
	const good string = `"name":"f","fill":[[0,0,0],[1,2,3]],"outline":{"rule":"cross","color":[0,0,0]}`

	cases := []struct {
		name string
		data string
	}{
		{"not json", `{`},
		{"no name", `{"fill":[[0,0,0]],"outline":{"rule":"none","color":[0,0,0]},"glyphs":{"1":{"rows":["X"],"adv":2}}}`},
		{"no fill", `{"name":"f","fill":[],"outline":{"rule":"none","color":[0,0,0]},"glyphs":{"1":{"rows":["X"],"adv":2}}}`},
		{"short fill colour", `{"name":"f","fill":[[0,0]],"outline":{"rule":"none","color":[0,0,0]},"glyphs":{"1":{"rows":["X"],"adv":2}}}`},
		{"unknown rule", `{"name":"f","fill":[[0,0,0]],"outline":{"rule":"ring","color":[0,0,0]},"glyphs":{"1":{"rows":["X"],"adv":2}}}`},
		{"short outline colour", `{"name":"f","fill":[[0,0,0]],"outline":{"rule":"none","color":[0]},"glyphs":{"1":{"rows":["X"],"adv":2}}}`},
		{"no glyphs", `{` + good + `,"glyphs":{}}`},
		{"two characters", `{` + good + `,"glyphs":{"12":{"rows":["X.","X."],"adv":3}}}`},
		{"too few rows", `{` + good + `,"glyphs":{"1":{"rows":["X."],"adv":3}}}`},
		{"empty row", `{` + good + `,"glyphs":{"1":{"rows":["",""],"adv":3}}}`},
		{"ragged rows", `{` + good + `,"glyphs":{"1":{"rows":["X.","X"],"adv":3}}}`},
		{"no advance", `{` + good + `,"glyphs":{"1":{"rows":["X.","X."]}}}`},
		{"other marks", `{` + good + `,"glyphs":{"1":{"rows":["X.","Xo"],"adv":3}}}`},
		{"bad style", `{` + good + `,"glyphs":{"1":{"rows":["X.","X."],"adv":3}},"styles":{"a":{"origin":[1]}}}`},
	}

	for i := range cases {
		c := cases[i]

		font, err := ParseGlyphFont([]byte(c.data))
		assert.Nil(t, font, c.name)

		var bad *ErrBadAsset
		require.ErrorAs(t, err, &bad, c.name)
		assert.NotEmpty(t, bad.Reason, c.name)
	}

	font, err := ParseGlyphFont([]byte(`{` + good + `,"glyphs":{"1":{"rows":["X.","X."],"adv":3}},"styles":{"a":{"origin":[1,-2.5]}}}`))
	require.NoError(t, err)
	assert.Equal(t, [2]float64{1, -2.5}, font.Styles["a"].Origin)
}
