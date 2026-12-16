package gdi

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestFrameOfMakesEveryPixelOpaque(t *testing.T) {
	// Two by two, B, G, R, and an alpha PrintWindow left 0 (or anything).
	pix := []uint8{
		1, 2, 3, 0, 4, 5, 6, 0,
		7, 8, 9, 17, 10, 11, 12, 255,
	}

	frame, err := frameOf(pix, 2, 2, 1.5)
	require.NoError(t, err)

	assert.Equal(t, []uint8{
		1, 2, 3, 255, 4, 5, 6, 255,
		7, 8, 9, 255, 10, 11, 12, 255,
	}, frame.Pix, "only the alpha changes")
	assert.Equal(t, 2, frame.Width)
	assert.Equal(t, 2, frame.Height)
	assert.InDelta(t, 1.5, frame.Scale, 1e-9)
}

func TestFrameOfRowsHaveNoPadding(t *testing.T) {
	// Three pixels a row: 12 bytes, as screencapturekit packs its rows.
	frame, err := frameOf(make([]uint8, 3*5*4), 3, 5, 1)
	require.NoError(t, err)
	assert.Equal(t, 12, frame.Stride)
	assert.Len(t, frame.Pix, frame.Stride*frame.Height)

	// The pixel at (x, y) is at y*Stride+x*4, as pixel and the domain read
	// it.
	pix := make([]uint8, 3*2*4)
	pix[1*12+2*4+2] = 200

	frame, err = frameOf(pix, 3, 2, 1)
	require.NoError(t, err)
	assert.Equal(t, uint8(200), frame.Pix[1*frame.Stride+2*4+2], "red of (2, 1)")
}

func TestFrameOfRefusesPixelsOfAnotherSize(t *testing.T) {
	var platform *valobj.ErrPlatform

	_, err := frameOf(make([]uint8, 15), 2, 2, 1)
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, opCapture, platform.Op)

	_, err = frameOf(nil, 0, 0, 1)
	require.ErrorAs(t, err, &platform)

	_, err = frameOf(make([]uint8, 16), -2, -2, 1)
	require.ErrorAs(t, err, &platform)
}

func TestScaleOf(t *testing.T) {
	assert.InDelta(t, 1, scaleOf(1366, 1366), 1e-9)
	assert.InDelta(t, 1.25, scaleOf(1000, 800), 1e-9)
	assert.InDelta(t, 2, scaleOf(2732, 1366), 1e-9)
}
