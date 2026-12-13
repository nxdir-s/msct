package entity

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const badgeFontPath string = "../../../assets/fonts_v2/badge.json"

func TestParseBadgeFontReadsTheShippedAsset(t *testing.T) {
	data, err := os.ReadFile(badgeFontPath)
	require.NoError(t, err)

	font, err := ParseBadgeFont(data)
	require.NoError(t, err)

	assert.Equal(t, 11, font.TileWidth)
	assert.Equal(t, 15, font.TileHeight)

	for d := range font.Digits {
		require.Len(t, font.Digits[d], 15)

		ink := float32(0)

		for y := range font.Digits[d] {
			require.Len(t, font.Digits[d][y], 11)

			for x := range font.Digits[d][y] {
				ink += font.Digits[d][y][x]
			}
		}

		assert.Greater(t, ink, float32(8), "digit %d has ink", d)
	}

	// The "1" of the asset: its top row of ink is the two cells at 5 and 6
	// of row 3.
	assert.Equal(t, []float32{0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0}, font.Digits[1][3])
}

func TestParseBadgeFontRefusesABadFile(t *testing.T) {
	data, err := os.ReadFile(badgeFontPath)
	require.NoError(t, err)

	cases := map[string]string{
		"not json":   "{",
		"no tile":    `{"glyphs":{}}`,
		"zero tile":  `{"tile":[0,15],"glyphs":{}}`,
		"no digit":   strings.Replace(string(data), `"7"`, `"x"`, 1),
		"short rows": `{"tile":[2,2],"glyphs":{"0":{"rows":["XX"]}}}`,
		"short row":  `{"tile":[2,2],"glyphs":{"0":{"rows":["XX","X"]}}}`,
	}

	for name, text := range cases {
		_, err := ParseBadgeFont([]byte(text))

		var bad *ErrBadAsset
		require.True(t, errors.As(err, &bad), name)
		assert.Equal(t, "fonts_v2/badge.json", bad.Asset, name)
	}
}
