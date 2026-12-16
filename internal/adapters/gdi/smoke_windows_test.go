//go:build windows

package gdi

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/wintest"
)

// openWindow opens a test window, or skips the test where none can be
// opened (no desktop).
func openWindow(t *testing.T, spec wintest.Spec) *wintest.Window {
	t.Helper()

	w, err := wintest.New(spec)
	if err != nil {
		t.Skip("no window can be opened here: " + err.Error())
	}

	t.Cleanup(func() {
		assert.NoError(t, w.Close())
	})

	return w
}

// TestPicturesAWindowOfItsOwn pictures a real window of one colour. Its
// frame in points comes from a fakeWindows that gives its client size, not
// from adapters/win32 (an adapter does not import another): the test
// process is not made DPI aware, so the window, its client area and the
// picture are all 400x300 in its own awareness, a scale of 1.
func TestPicturesAWindowOfItsOwn(t *testing.T) {
	// 0x00BBGGRR: red 0x99, green 0x66, blue 0x33.
	win := openWindow(t, wintest.Spec{Title: "msct gdi smoke", X: 120, Y: 140, Width: 400, Height: 300, Color: 0x00336699})
	windows := oneWindow(win.ID(), 400, 300)

	for _, clientOnly := range []bool{true, false} {
		adapter := NewAdapter(quiet(), windows, WithClientOnly(clientOnly))

		shot, err := adapter.Shot(context.Background(), win.ID())
		require.NoError(t, err)

		frame := shot.Frame
		// A WS_POPUP window has no frame: the whole window is its client
		// area.
		assert.Equal(t, 400, frame.Width)
		assert.Equal(t, 300, frame.Height)
		assert.Equal(t, 400*4, frame.Stride)
		assert.InDelta(t, 1, frame.Scale, 1e-9)
		assert.Equal(t, 400, shot.ClientWidth)
		assert.Equal(t, 300, shot.ClientHeight)
		assert.Equal(t, clientOnly, shot.ClientOnly)

		at := 150*frame.Stride + 200*4
		assert.Equal(t, []uint8{0x33, 0x66, 0x99, 255}, frame.Pix[at:at+4], "the window's colour in the middle")

		for i := 3; i < len(frame.Pix); i += 4 {
			if frame.Pix[i] != 255 {
				t.Fatalf("the alpha at byte %d is %d", i, frame.Pix[i])
			}
		}

		require.NoError(t, adapter.Close())
	}
}

// TestWindowThatIsGone closes a real window and asks for its picture while
// Bounds still answers for it: the system's own answer is
// *valobj.ErrNoWindow.
func TestWindowThatIsGone(t *testing.T) {
	win := openWindow(t, wintest.Spec{Title: "msct gdi gone", X: 160, Y: 160, Width: 200, Height: 120, Color: 0x00996633})
	windows := oneWindow(win.ID(), 200, 120)

	require.NoError(t, win.Close())

	adapter := NewAdapter(quiet(), windows)

	_, err := adapter.Window(context.Background(), win.ID())

	var gone *valobj.ErrNoWindow
	require.ErrorAs(t, err, &gone)
	require.NoError(t, adapter.Close())
}

// TestAMinimisedTestWindowIsNotPictured minimises a real window: it is
// *valobj.ErrPlatform, as a minimised game is.
func TestAMinimisedTestWindowIsNotPictured(t *testing.T) {
	win := openWindow(t, wintest.Spec{Title: "msct gdi minimised", X: 180, Y: 180, Width: 240, Height: 160, Color: 0x00669933})
	windows := oneWindow(win.ID(), 240, 160)

	require.NoError(t, win.Minimize())

	adapter := NewAdapter(quiet(), windows)

	_, err := adapter.Window(context.Background(), win.ID())

	var platform *valobj.ErrPlatform
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, detailMinimised, platform.Detail)

	require.NoError(t, win.Restore())
}
