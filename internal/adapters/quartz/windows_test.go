//go:build darwin && cgo

package quartz

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// TestWindowServerSmoke talks to the real window server. It skips itself
// where there is no GUI session (the list is empty or refused).
func TestWindowServerSmoke(t *testing.T) {
	ctx := context.Background()
	adapter := NewAdapter(quietLogger())

	windows, err := adapter.List(ctx)
	if err != nil || len(windows) == 0 {
		t.Skip("no GUI session: the window server lists no windows")
	}

	onScreen := 0

	for i := range windows {
		w := &windows[i]
		assert.NotZero(t, w.ID)
		assert.NotZero(t, w.PID)

		if w.OnScreen {
			onScreen++
		}
	}

	t.Logf("%d windows, %d on screen", len(windows), onScreen)

	// The permission is only read, never asked for, in a test.
	allowed, err := adapter.ScreenAccess(ctx, false)
	require.NoError(t, err)
	t.Logf("screen recording allowed: %t", allowed)

	front, err := adapter.Frontmost(ctx)
	if err == nil {
		assert.NotZero(t, front.PID)
	} else {
		var none *valobj.ErrNoWindow
		require.ErrorAs(t, err, &none)
	}

	// Whatever is running, Find answers with a window or the typed error.
	game, err := adapter.Find(ctx, valobj.DefaultWindowMatch())
	if err != nil {
		var none *valobj.ErrNoWindow
		require.ErrorAs(t, err, &none)
	} else {
		assert.NotZero(t, game.ID)

		scale, err := adapter.DisplayScale(ctx, game)
		if err == nil {
			assert.GreaterOrEqual(t, scale, 1.0)
		}
	}

	// A window id nobody has is not found.
	_, err = adapter.Find(ctx, valobj.WindowMatch{ID: 0xfffffff0})

	var none *valobj.ErrNoWindow
	require.ErrorAs(t, err, &none)
}

// TestBoundsSmoke asks the real window server for one window alone and
// holds the answer against the window list. It skips itself where there is
// no GUI session.
func TestBoundsSmoke(t *testing.T) {
	ctx := context.Background()
	adapter := NewAdapter(quietLogger())

	windows, err := adapter.List(ctx)
	if err != nil || len(windows) == 0 {
		t.Skip("no GUI session: the window server lists no windows")
	}

	// A window that stays put while the test runs: the largest on screen
	// of a process that is not this one (the desktop's own are not
	// listed).
	pick := -1

	for i := range windows {
		w := &windows[i]
		if !w.OnScreen || w.Width*w.Height == 0 {
			continue
		}

		if pick < 0 || w.Width*w.Height > windows[pick].Width*windows[pick].Height {
			pick = i
		}
	}

	if pick < 0 {
		t.Skip("no window on screen")
	}

	listed := windows[pick]

	got, err := adapter.Bounds(ctx, listed.ID)
	require.NoError(t, err)
	assert.Equal(t, listed.ID, got.ID)
	assert.Equal(t, listed.PID, got.PID)
	assert.Equal(t, listed.Layer, got.Layer)
	assert.True(t, got.OnScreen)
	assert.Positive(t, got.Width)
	assert.Positive(t, got.Height)
	assert.Empty(t, got.Owner, "Bounds reads no owner")
	assert.Empty(t, got.Title, "Bounds reads no title")

	// A window nobody has, and no window at all.
	var none *valobj.ErrNoWindow

	_, err = adapter.Bounds(ctx, 0xfffffff0)
	require.ErrorAs(t, err, &none)

	_, err = adapter.Bounds(ctx, 0)
	require.ErrorAs(t, err, &none)
}

func TestNewAdapterOptions(t *testing.T) {
	assert.Equal(t, int32(os.Getpid()), NewAdapter(quietLogger()).ownPID)
	assert.Equal(t, int32(7), NewAdapter(quietLogger(), WithOwnPID(7)).ownPID)
}

func TestCallsStopOnACancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	adapter := NewAdapter(quietLogger())

	_, err := adapter.List(ctx)
	assert.ErrorIs(t, err, context.Canceled)

	_, err = adapter.Find(ctx, valobj.DefaultWindowMatch())
	assert.ErrorIs(t, err, context.Canceled)

	_, err = adapter.Frontmost(ctx)
	assert.ErrorIs(t, err, context.Canceled)

	_, err = adapter.Bounds(ctx, 1)
	assert.ErrorIs(t, err, context.Canceled)

	_, err = adapter.ScreenAccess(ctx, false)
	assert.ErrorIs(t, err, context.Canceled)
}
