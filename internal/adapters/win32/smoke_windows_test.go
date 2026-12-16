//go:build windows

package win32

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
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

// listed is the window with id in windows, or nil.
func listed(windows []entity.Window, id uint32) *entity.Window {
	for i := range windows {
		if windows[i].ID == id {
			return &windows[i]
		}
	}

	return nil
}

// TestTheSystemListsATestWindow opens a real window and finds it in the
// list, in Bounds, through Find and in Describe, then closes it and finds it
// gone.
func TestTheSystemListsATestWindow(t *testing.T) {
	ctx := context.Background()
	// The adapter first: it makes the process per-monitor DPI aware, so
	// the window is made in real pixels.
	adapter := NewAdapter(quiet())

	win := openWindow(t, wintest.Spec{Title: "msct win32 smoke", X: 120, Y: 140, Width: 320, Height: 200, Color: 0x00336699})

	windows, err := adapter.List(ctx)
	require.NoError(t, err)

	w := listed(windows, win.ID())
	require.NotNil(t, w, "the test window is listed")

	assert.Equal(t, "msct win32 smoke", w.Title)
	assert.Equal(t, int32(os.Getpid()), w.PID)
	assert.NotEmpty(t, w.Owner)
	assert.True(t, w.OnScreen)
	assert.Zero(t, w.Layer)

	scale, err := adapter.DisplayScale(ctx, w)
	require.NoError(t, err)
	assert.InDelta(t, 320, w.Width*scale, 1, "the client area, in pixels")
	assert.InDelta(t, 200, w.Height*scale, 1)

	b, err := adapter.Bounds(ctx, win.ID())
	require.NoError(t, err)
	assert.Equal(t, w.X, b.X)
	assert.Equal(t, w.Width, b.Width)
	assert.True(t, b.OnScreen)

	found, err := adapter.Find(ctx, valobj.WindowMatch{ID: win.ID()})
	require.NoError(t, err)
	assert.Equal(t, win.ID(), found.ID)

	details, err := adapter.Describe(ctx, win.ID())
	require.NoError(t, err)
	assert.Contains(t, details.Class, "msct-wintest-")
	assert.Equal(t, 320, details.Client.Dx())
	assert.Equal(t, "per-monitor aware (v2)", details.Awareness)

	allowed, err := adapter.ScreenAccess(ctx, false)
	require.NoError(t, err)
	assert.True(t, allowed)

	require.NoError(t, win.Close())

	_, err = adapter.Bounds(ctx, win.ID())

	var gone *valobj.ErrNoWindow
	assert.ErrorAs(t, err, &gone)
}

// TestAMinimisedTestWindowKeepsItsSize minimises a real window: it is
// listed off screen, at the size it comes back to.
func TestAMinimisedTestWindowKeepsItsSize(t *testing.T) {
	ctx := context.Background()
	adapter := NewAdapter(quiet())

	win := openWindow(t, wintest.Spec{Title: "msct win32 minimised", X: 160, Y: 160, Width: 300, Height: 180, Color: 0x00996633})

	before, err := adapter.Bounds(ctx, win.ID())
	require.NoError(t, err)

	require.NoError(t, win.Minimize())

	after, err := adapter.Bounds(ctx, win.ID())
	require.NoError(t, err)
	assert.False(t, after.OnScreen)
	assert.InDelta(t, before.Width, after.Width, 1)
	assert.InDelta(t, before.Height, after.Height, 1)

	require.NoError(t, win.Restore())
}

// TestAnAlwaysOnTopTestWindowIsTopmost lists a WS_EX_TOPMOST window on the
// topmost layer.
func TestAnAlwaysOnTopTestWindowIsTopmost(t *testing.T) {
	adapter := NewAdapter(quiet())

	win := openWindow(t, wintest.Spec{Title: "msct win32 topmost", X: 200, Y: 200, Width: 200, Height: 120, Topmost: true})

	w, err := adapter.Bounds(context.Background(), win.ID())
	require.NoError(t, err)
	assert.Equal(t, valobj.LayerTopmost, w.Layer)
}
