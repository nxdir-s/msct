//go:build windows

package main

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/adapters/gdi"
	"github.com/nxdir-s/msct/internal/adapters/win32"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/wintest"
)

// TestCaptureSmoke takes a real picture of a test window through win32 and
// gdi together, as doctor and msct do, and checks that it is the window's
// own size and colour. Nothing is saved. It skips itself where no window can
// be opened (no desktop).
func TestCaptureSmoke(t *testing.T) {
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	// The window list first: it makes the process per-monitor DPI aware,
	// so the window is made in real pixels.
	windows := win32.NewAdapter(logger)

	// 0x00BBGGRR: red 0x99, green 0x66, blue 0x33.
	win, err := wintest.New(wintest.Spec{Title: "msct doctor smoke", X: 140, Y: 160, Width: 360, Height: 240, Color: 0x00336699})
	if err != nil {
		t.Skip("no window can be opened here: " + err.Error())
	}

	t.Cleanup(func() {
		assert.NoError(t, win.Close())
	})

	w, err := windows.Bounds(ctx, win.ID())
	require.NoError(t, err)

	scale, err := windows.DisplayScale(ctx, w)
	require.NoError(t, err)

	for _, clientOnly := range []bool{true, false} {
		capture := gdi.NewAdapter(logger, windows, gdi.WithClientOnly(clientOnly))

		shot, err := capture.Shot(ctx, win.ID())
		require.NoError(t, err)

		f := shot.Frame
		require.NotNil(t, f)
		// A WS_POPUP window has no frame: the whole window is its client
		// area, 360x240 pixels either way.
		assert.Equal(t, 360, f.Width)
		assert.Equal(t, 240, f.Height)
		assert.Equal(t, 360, shot.ClientWidth)
		assert.Equal(t, 240, shot.ClientHeight)
		assert.InDelta(t, scale, f.Scale, 0.01, "pixels per point are the display's scale")
		assert.Zero(t, black(f), "the picture is the window's colour, not black")

		at := 120*f.Stride + 180*4
		assert.Equal(t, []uint8{0x33, 0x66, 0x99, 255}, f.Pix[at:at+4], "the window's colour in the middle")

		require.NoError(t, capture.Close())
	}

	// The window is described as doctor prints it.
	d, err := windows.Describe(ctx, win.ID())
	require.NoError(t, err)
	assert.Equal(t, 360, d.Client.Dx())
	assert.Equal(t, 240, d.Client.Dy())
	assert.False(t, d.Iconic)

	var gone *valobj.ErrNoWindow

	_, err = windows.Describe(ctx, 0)
	assert.ErrorAs(t, err, &gone)
}
