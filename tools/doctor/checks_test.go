package main

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/domain"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The doctor measures the client area with the domain's own measure, the
// one the look loop crops with (its cases are in the domain's
// TestClientAreaMeasure); here only that it is wired and named.
func TestClientAreaIsTheDomains(t *testing.T) {
	area, ok := domain.NewClientArea(domain.DefaultRules()).Measure(1366, 796)

	require.True(t, ok)
	assert.Equal(t, 28.0, area.Top)
	assert.Equal(t, "1366x768", clientName(area))

	_, ok = domain.NewClientArea(domain.DefaultRules()).Measure(1367, 796)
	assert.False(t, ok)
}

// frameOf builds an opaque frame from one grey value per pixel.
func frameOf(width, height int, grey []uint8) *valobj.Frame {
	f := &valobj.Frame{Pix: make([]uint8, width*height*4), Stride: width * 4, Width: width, Height: height}

	for i := range grey {
		f.Pix[i*4+0] = grey[i]
		f.Pix[i*4+1] = grey[i]
		f.Pix[i*4+2] = grey[i]
		f.Pix[i*4+3] = 0xff
	}

	return f
}

func TestDoubled(t *testing.T) {
	all := frameOf(4, 2, []uint8{
		1, 1, 9, 9,
		1, 1, 9, 9,
	})
	assert.Equal(t, 1.0, doubled(all))

	half := frameOf(4, 2, []uint8{
		1, 1, 9, 8,
		1, 1, 9, 9,
	})
	assert.Equal(t, 0.5, doubled(half))

	assert.Zero(t, doubled(frameOf(1, 1, []uint8{5})))
}

func TestCorners(t *testing.T) {
	f := frameOf(3, 3, make([]uint8, 9))
	assert.Equal(t, 0, corners(f))

	f.Pix[3] = 0
	f.Pix[(2*3+2)*4+3] = 0x80
	assert.Equal(t, 2, corners(f))

	assert.Equal(t, 0, corners(&valobj.Frame{}))
}

func TestParseRect(t *testing.T) {
	r, err := parseRect("")
	require.NoError(t, err)
	assert.Equal(t, valobj.Rect{}, r)

	r, err = parseRect("10, 20,300,40")
	require.NoError(t, err)
	assert.Equal(t, valobj.Rect{X: 10, Y: 20, W: 300, H: 40}, r)

	bad := []string{"1,2,3", "a,b,c,d", "1,2,0,4", "-1,2,3,4"}
	for i := range bad {
		_, err := parseRect(bad[i])

		var target *ErrBadFlag
		assert.ErrorAs(t, err, &target, bad[i])
	}
}

func TestBlack(t *testing.T) {
	assert.Equal(t, 0.0, black(frameOf(2, 2, []uint8{1, 2, 3, 4})))
	assert.Equal(t, 0.5, black(frameOf(2, 2, []uint8{0, 9, 0, 9})))
	assert.Equal(t, 1.0, black(frameOf(2, 1, []uint8{0, 0})))
	assert.Zero(t, black(&valobj.Frame{}))

	// Only pure black counts, and a stride wider than the row is skipped.
	f := &valobj.Frame{Pix: make([]uint8, 2*12), Stride: 12, Width: 2, Height: 2}
	f.Pix[0] = 1
	f.Pix[8] = 0xff
	f.Pix[12+8] = 0xff
	assert.Equal(t, 0.75, black(f))
}

func TestBeside(t *testing.T) {
	assert.Equal(t, "frames/doctor-1-window.png", beside("frames/doctor-1.png", "-window"))
	assert.Equal(t, "shot-window", beside("shot", "-window"))
}

func TestPixels(t *testing.T) {
	assert.Equal(t, "-8,0 1382x807", pixels(image.Rect(-8, 0, 1374, 807)))
}

func TestDPIText(t *testing.T) {
	assert.Equal(t, "144 DPI (1.5x)", dpiText(144))
	assert.Equal(t, "96 DPI (1x)", dpiText(96))
	assert.Equal(t, "DPI unknown", dpiText(0))
}
