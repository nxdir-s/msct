package entity

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFilterBarReadsTheShippedAsset(t *testing.T) {
	data, err := os.ReadFile("../../../assets/filter_bar.bar.png")
	require.NoError(t, err)

	bar, err := ParseFilterBar(data)
	require.NoError(t, err)
	require.Len(t, bar.Pix, 820*46)

	sum := 0
	for i := range bar.Pix {
		sum += int(bar.Pix[i])
	}

	mean := float64(sum) / float64(len(bar.Pix))
	assert.Greater(t, mean, 20.0)
	assert.Less(t, mean, 235.0)
}

func TestParseFilterBarRefusesABadFile(t *testing.T) {
	encode := func(img image.Image) []byte {
		var buf bytes.Buffer
		require.NoError(t, png.Encode(&buf, img))

		return buf.Bytes()
	}

	cases := map[string][]byte{
		"not a png":  []byte("bar"),
		"wrong size": encode(image.NewGray(image.Rect(0, 0, 5, 5))),
		"colour":     encode(image.NewNRGBA(image.Rect(0, 0, 820, 46))),
	}

	for name, data := range cases {
		_, err := ParseFilterBar(data)

		var bad *ErrBadAsset
		require.True(t, errors.As(err, &bad), name)
		assert.Equal(t, "filter_bar.bar.png", bad.Asset, name)
	}
}
