//go:build darwin && cgo

package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/adapters/quartz"
	"github.com/nxdir-s/msct/internal/adapters/screencapturekit"
	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// subject is the window the smoke test pictures: the game when it runs,
// otherwise the first ordinary window on screen. It is false when there is
// neither, as in a session without a desktop.
func subject(ctx context.Context, windows *quartz.Adapter) (*entity.Window, bool) {
	game, err := windows.Find(ctx, valobj.DefaultWindowMatch())
	if err == nil {
		return game, true
	}

	list, err := windows.List(ctx)
	if err != nil {
		return nil, false
	}

	for i := range list {
		w := &list[i]
		if w.OnScreen && w.Layer == 0 && w.Width >= 200 && w.Height >= 200 {
			return w, true
		}
	}

	return nil, false
}

// TestCaptureSmoke takes a real picture of a real window through both
// adapters, the way doctor does, and checks that it is the window's own
// size. Nothing is saved. It skips itself without the Screen Recording
// permission or a window to picture.
func TestCaptureSmoke(t *testing.T) {
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	windows := quartz.NewAdapter(logger)

	allowed, err := windows.ScreenAccess(ctx, false)
	require.NoError(t, err)

	if !allowed {
		t.Skip("no Screen Recording permission")
	}

	w, ok := subject(ctx, windows)
	if !ok {
		t.Skip("no GUI session: no window to picture")
	}

	tests := []struct {
		name       string
		resolution screencapturekit.Resolution
		method     screencapturekit.Method
	}{
		{"screenshot manager, nominal", screencapturekit.ResolutionNominal, screencapturekit.MethodScreenshot},
		{"screenshot manager, best", screencapturekit.ResolutionBest, screencapturekit.MethodScreenshot},
		{"window list, nominal", screencapturekit.ResolutionNominal, screencapturekit.MethodWindowList},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			capture := screencapturekit.NewAdapter(logger,
				screencapturekit.WithResolution(tt.resolution),
				screencapturekit.WithMethod(tt.method),
			)

			defer func() {
				assert.NoError(t, capture.Close())
			}()

			shot, err := capture.Shot(ctx, w.ID)

			var denied *valobj.ErrNoPermission
			if errors.As(err, &denied) {
				t.Skip("no Screen Recording permission: " + err.Error())
			}

			require.NoError(t, err)

			f := shot.Frame
			require.NotNil(t, f)
			assert.Equal(t, f.Width*4, f.Stride)
			assert.Len(t, f.Pix, f.Width*f.Height*4)

			// ScreenCaptureKit delivers sRGB as asked. The older call
			// delivers the display's colours, which the adapter redraws.
			if tt.method == screencapturekit.MethodScreenshot {
				assert.Equal(t, "kCGColorSpaceSRGB", shot.ColorSpace)
				assert.False(t, shot.Converted)
			} else {
				t.Logf("window list colour space: %s, converted: %t", shot.ColorSpace, shot.Converted)
			}

			factor := 1.0
			if tt.resolution == screencapturekit.ResolutionBest {
				factor = shot.DisplayScale
			}

			assert.Equal(t, int(math.Round(shot.WindowWidth*factor)), f.Width, "no resampling across")
			assert.Equal(t, int(math.Round(shot.WindowHeight*factor)), f.Height, "no resampling down")
			assert.InDelta(t, factor, f.Scale, 0.01)

			// A second picture comes from the remembered window.
			again, err := capture.Shot(ctx, w.ID)
			require.NoError(t, err)
			assert.Equal(t, f.Width, again.Frame.Width)
			assert.Equal(t, f.Height, again.Frame.Height)

			if tt.method == screencapturekit.MethodScreenshot {
				assert.Zero(t, again.Lookup, "the window was looked up twice")
			}
		})
	}
}
