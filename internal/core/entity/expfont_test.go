package entity_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
)

// fontBytes is assets/exp_font.json. entity may not import the assets
// package, so the test reads the file.
func fontBytes(t *testing.T) []byte {
	t.Helper()

	data, err := os.ReadFile("../../../assets/exp_font.json")
	require.NoError(t, err)

	return data
}

func TestParseExpFontReadsTheShippedFont(t *testing.T) {
	font, err := entity.ParseExpFont(fontBytes(t))
	require.NoError(t, err)

	assert.Equal(t, 7, font.DigitHeight)
	assert.Len(t, font.Glyphs, 15)
	assert.Equal(t, [3]uint8{51, 203, 153}, font.BracketBGR)
	assert.Equal(t, 1024, font.DesignWidth)
	assert.Equal(t, 768, font.DesignHeight)
	assert.InDelta(t, 577.95, font.OriginX, 1e-9)
	assert.InDelta(t, 740.0, font.OriginY, 1e-9)

	one := font.Glyphs['1']
	assert.Equal(t, entity.ExpGlyph{W: 2, H: 7, X0: 1, Y0: -6, Adv: 6, Rows: one.Rows}, one)
	assert.Equal(t, [][]uint8{{0, 255}, {255, 255}, {0, 255}, {0, 255}, {0, 255}, {0, 255}, {0, 255}}, one.Rows)

	dot := font.Glyphs['.']
	assert.Equal(t, 0, dot.Y0)
	assert.Equal(t, 4, dot.Adv)

	assert.Equal(t, 6, font.Glyphs['['].Adv)
	assert.Equal(t, 2, font.Glyphs['['].X0, "the gap before '[' is part of the glyph")

	assert.Equal(t, -30, font.Label.DX)
	assert.Equal(t, -4, font.Label.DY)
	assert.Equal(t, 25, font.Label.W)
	assert.Equal(t, 12, font.Label.H)
	assert.Len(t, font.Label.Rows, 12)
	assert.Len(t, font.Label.Rows[0], 25)
}

func TestParseExpFontRefusesABrokenFile(t *testing.T) {
	var bad *entity.ErrBadAsset

	_, err := entity.ParseExpFont([]byte("{"))
	require.ErrorAs(t, err, &bad)
	assert.Equal(t, "exp_font.json", bad.Asset)
	assert.NotNil(t, errors.Unwrap(err), "the JSON error is kept")

	// Each change breaks one thing the digit reader relies on.
	changes := map[string]func(file map[string]any){
		"no digit height": func(file map[string]any) { file["digit_height"] = 0 },
		"a missing glyph": func(file map[string]any) { delete(file["glyphs"].(map[string]any), "7") },
		"a short row": func(file map[string]any) {
			glyph := file["glyphs"].(map[string]any)["3"].(map[string]any)
			glyph["rows"] = glyph["rows"].([]any)[:6]
		},
		"a glyph taller than the font": func(file map[string]any) {
			file["glyphs"].(map[string]any)["."].(map[string]any)["y0"] = 1
		},
		"no advance": func(file map[string]any) {
			file["glyphs"].(map[string]any)["0"].(map[string]any)["adv"] = 0
		},
		"two bracket colours": func(file map[string]any) { file["bracket_bgr"] = []int{1, 2} },
		"a label of the wrong width": func(file map[string]any) {
			file["label"].(map[string]any)["w"] = 24
		},
		"no design area": func(file map[string]any) {
			file["scale"].(map[string]any)["design"] = []int{1024}
		},
	}

	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			var file map[string]any
			require.NoError(t, json.Unmarshal(fontBytes(t), &file))

			change(file)

			data, err := json.Marshal(file)
			require.NoError(t, err)

			_, err = entity.ParseExpFont(data)
			require.ErrorAs(t, err, &bad)
			assert.NotEmpty(t, bad.Reason)
			assert.Contains(t, err.Error(), "exp_font.json")
		})
	}
}

func TestDefaultLevelsIsTheExpTable(t *testing.T) {
	levels := entity.DefaultLevels()

	require.Len(t, levels, 99)
	assert.Equal(t, entity.Level{Number: 1, Need: 15}, levels[0])
	assert.Equal(t, entity.Level{Number: 30, Need: 95700}, levels[29])
	assert.Equal(t, entity.Level{Number: 50, Need: 709716}, levels[49])
	assert.Equal(t, entity.Level{Number: 90, Need: 11938059}, levels[89])
	assert.Equal(t, entity.Level{Number: 99, Need: 9482161548}, levels[98])

	sum := int64(0)

	for i := range levels {
		assert.Equal(t, i+1, levels[i].Number)

		if i > 0 {
			assert.Greater(t, levels[i].Need, levels[i-1].Need, "level %d", i+1)
		}

		sum += levels[i].Need
	}

	// The sum of the 99 numbers of the game's EXP table.
	assert.Equal(t, int64(18194778397), sum)

	levels[0].Need = 1
	assert.Equal(t, int64(15), entity.DefaultLevels()[0].Need, "every call returns its own table")
}
