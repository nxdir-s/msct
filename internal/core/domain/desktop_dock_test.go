package domain

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

const (
	// dockTitleBar is the owner's title bar, in points; dockBand a band
	// above and below a full-screen game, tall enough that the display's
	// height holds no known resolution under a title bar.
	dockTitleBar float64 = 28
	dockBand     float64 = 100
	// dockX and dockY are where the test's window stands on the desktop.
	dockX float64 = 140
	dockY float64 = 60
)

// dockDesktop is a Desktop over a window list of one game window.
func dockDesktop(w entity.Window) (*Desktop, *fakeWindows) {
	windows := &fakeWindows{windows: []entity.Window{w}}

	return NewDesktop(DefaultRules(), windows, &fakeClipboard{}, &fakeOpener{}, "/data"), windows
}

// dockWindow is the game's window with a client area of width x height
// points: under the owner's title bar, or between two bands of a full-screen
// game.
func dockWindow(width, height float64, banded bool) entity.Window {
	w := entity.Window{ID: 7, Owner: "MapleStory Classic World", Layer: 26, X: dockX, Y: dockY, Width: width, OnScreen: true}

	if banded {
		w.Height = height + 2*dockBand
	} else {
		w.Height = height + dockTitleBar
	}

	return w
}

// defaultScaleAt and idealStepAt are the game's two "UI Size" rules, written
// out here as the game applies them, not taken from UILayout: frame pixels
// per design pixel at a client area pixels tall.
func defaultScaleAt(pixels float64) float64 {
	return math.Max(1, pixels/768)
}

func idealStepAt(pixels float64) float64 {
	if pixels >= 1440 {
		return 2
	}

	return 1
}

// The dock over every resolution the game offers, at one and two of the
// readers' pixels per point, with each "UI Size" measured or nothing, in a
// window or between bands, measured at the height the window has or at
// another.
func TestDesktopDockTable(t *testing.T) {
	rules := DefaultRules()
	layout := rules.Layout

	modes := []struct {
		name     string
		mode     valobj.UIMode
		measured bool
	}{
		{"default", valobj.UIModeDefault, true},
		{"ideal", valobj.UIModeIdeal, true},
		{"unknown", valobj.UIModeUnknown, true},
		{"none", valobj.UIModeUnknown, false},
	}

	for r := range rules.Window.Resolutions {
		res := rules.Window.Resolutions[r]

		for p := range 2 {
			perPoint := float64(p + 1)

			for m := range modes {
				mode := &modes[m]

				for b := range 2 {
					banded := b == 1

					for z := range 2 {
						resized := z == 1
						name := fmt.Sprintf("%vx%v/%vpx/%s/banded=%t/resized=%t", res.Width, res.Height, perPoint, mode.name, banded, resized)

						t.Run(name, func(t *testing.T) {
							desktop, _ := dockDesktop(dockWindow(res.Width, res.Height, banded))

							game := valobj.GameGeometry{WindowID: 7, PixelScale: perPoint}
							if banded {
								game.Bands = valobj.Bands{Top: dockBand, Bottom: dockBand}
							}

							// What was measured, at the height measured at.
							at := res.Height
							if resized {
								at = res.Height + 100
							}

							if mode.measured {
								scale := defaultScaleAt(at * perPoint)
								if mode.mode == valobj.UIModeIdeal {
									scale = idealStepAt(at * perPoint)
								}

								game.Measured = valobj.UIMeasure{Scale: scale, Height: at, Mode: mode.mode}
							}

							// What the dock must take: what was measured while
							// the height holds, the mode's rule on the new
							// height after a resize, Default's without a mode.
							pixels := res.Height * perPoint
							want := defaultScaleAt(pixels) / perPoint

							switch {
							case mode.measured && !resized:
								want = game.Measured.Scale / perPoint
							case mode.measured && mode.mode == valobj.UIModeIdeal:
								want = idealStepAt(pixels) / perPoint
							}

							dock, err := desktop.Dock(context.Background(), game)
							require.NoError(t, err)

							top := dockY + dockTitleBar
							if banded {
								top = dockY + dockBand
							}

							client := valobj.RectF{X: dockX, Y: top, W: res.Width, H: res.Height}
							strip := math.Max(0, res.Width/2-layout.HUDRight*want)

							assert.True(t, dock.Found)
							assert.True(t, dock.OnScreen)
							assert.Equal(t, 26, dock.Layer)
							assert.Equal(t, valobj.RectF{X: dockX, Y: dockY, W: res.Width, H: dockWindow(res.Width, res.Height, banded).Height}, dock.Window)
							assert.Equal(t, client, dock.Client)
							assert.InDelta(t, want, dock.Scale, 1e-9)
							assert.Equal(t, valobj.PointF{X: client.X + client.W, Y: client.Y + client.H}, dock.Anchor)
							assert.InDelta(t, strip, dock.Strip, 1e-9)
							assert.InDelta(t, client.X+client.W, dock.Lift.X, 1e-9)
							assert.InDelta(t, client.Y+client.H-layout.HUDTop*want, dock.Lift.Y, 1e-9)
							assert.Equal(t, strip < layout.StripMin, dock.Lifted)

							// The strip and the lift stay inside the client area.
							assert.LessOrEqual(t, dock.Strip, client.W/2)
							assert.Greater(t, dock.Lift.Y, client.Y)
						})
					}
				}
			}
		}
	}
}

// The cases the plan names, and the owner's own window.
func TestDesktopDockCases(t *testing.T) {
	tests := []struct {
		name   string
		window entity.Window
		game   valobj.GameGeometry
		scale  float64
		strip  float64
		lifted bool
	}{
		{
			"1366x768 on a Retina display, read thinned at 1x",
			dockWindow(1366, 768, false),
			valobj.GameGeometry{WindowID: 7, PixelScale: 1, Measured: valobj.UIMeasure{Scale: 1, Height: 768, Mode: valobj.UIModeDefault}},
			1, 283, false,
		},
		{
			"1366x768 before anything was measured",
			dockWindow(1366, 768, false),
			valobj.GameGeometry{WindowID: 7, PixelScale: 2},
			1, 283, false,
		},
		{
			"1366x768 before the first picture: a point is taken for a pixel",
			dockWindow(1366, 768, false),
			valobj.GameGeometry{WindowID: 7},
			1, 283, false,
		},
		{
			"1024x768: a narrow strip",
			dockWindow(1024, 768, false),
			valobj.GameGeometry{WindowID: 7, PixelScale: 1, Measured: valobj.UIMeasure{Scale: 1, Height: 768, Mode: valobj.UIModeUnknown}},
			1, 112, false,
		},
		{
			"800x600: no strip, the card is lifted",
			dockWindow(800, 600, false),
			valobj.GameGeometry{WindowID: 7, PixelScale: 1, Measured: valobj.UIMeasure{Scale: 1, Height: 600, Mode: valobj.UIModeUnknown}},
			1, 0, true,
		},
		{
			"a measured scale of no rule stands while the height holds",
			dockWindow(1920, 1080, false),
			valobj.GameGeometry{WindowID: 7, PixelScale: 1, Measured: valobj.UIMeasure{Scale: 1.3, Height: 1080, Mode: valobj.UIModeUnknown}},
			1.3, 960 - 400*1.3, false,
		},
		{
			"a thinned picture one row short is the same height",
			dockWindow(1366, 768, false),
			valobj.GameGeometry{WindowID: 7, PixelScale: 1, Measured: valobj.UIMeasure{Scale: 1, Height: 767, Mode: valobj.UIModeDefault}},
			1, 283, false,
		},
		{
			// The owner's display (2026-12-12): 1800 x 1168 points with 77
			// point bands, the game's picture 1800 x 1014 read thinned.
			"the owner's full screen, between bands",
			entity.Window{ID: 7, Layer: 26, Width: 1800, Height: 1168, OnScreen: true},
			valobj.GameGeometry{WindowID: 7, Bands: valobj.Bands{Top: 77, Bottom: 77}, PixelScale: 1,
				Measured: valobj.UIMeasure{Scale: 1014.0 / 768, Height: 1014, Mode: valobj.UIModeDefault}},
			1014.0 / 768, 900 - 400*1014.0/768, false,
		},
		{
			"Ideal at 2x, read at the display's pixels",
			dockWindow(2560, 1440, false),
			valobj.GameGeometry{WindowID: 7, PixelScale: 2, Measured: valobj.UIMeasure{Scale: 2, Height: 1440, Mode: valobj.UIModeIdeal}},
			1, 880, false,
		},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			desktop, _ := dockDesktop(tt.window)

			dock, err := desktop.Dock(context.Background(), tt.game)
			require.NoError(t, err)
			assert.True(t, dock.Found)
			assert.InDelta(t, tt.scale, dock.Scale, 1e-9)
			assert.InDelta(t, tt.strip, dock.Strip, 1e-9)
			assert.Equal(t, tt.lifted, dock.Lifted)
			assert.InDelta(t, dock.Client.Y+dock.Client.H-172.6*tt.scale, dock.Lift.Y, 1e-9)
		})
	}
}

// Bands are the engine's cut of the last picture; a window that holds a
// known resolution under a title bar has none, whatever was cut before.
func TestDesktopDockBandsOnlyWithoutATitleBar(t *testing.T) {
	desktop, _ := dockDesktop(dockWindow(1366, 768, false))

	game := valobj.GameGeometry{WindowID: 7, PixelScale: 1, Bands: valobj.Bands{Top: 77, Bottom: 77}}

	dock, err := desktop.Dock(context.Background(), game)
	require.NoError(t, err)
	assert.Equal(t, valobj.RectF{X: dockX, Y: dockY + dockTitleBar, W: 1366, H: 768}, dock.Client)

	// Bands that would leave less than half the window are not believed.
	desktop, _ = dockDesktop(entity.Window{ID: 7, Width: 1800, Height: 1168, OnScreen: true})
	game.Bands = valobj.Bands{Top: 300, Bottom: 300}

	dock, err = desktop.Dock(context.Background(), game)
	require.NoError(t, err)
	assert.Equal(t, valobj.RectF{W: 1800, H: 1168}, dock.Client)
}

func TestDesktopDockWithoutAGame(t *testing.T) {
	ctx := context.Background()
	desktop, windows := dockDesktop(theGame())

	// No window found yet: nothing is asked of the window server.
	dock, err := desktop.Dock(ctx, valobj.GameGeometry{})
	require.NoError(t, err)
	assert.Equal(t, valobj.Dock{}, *dock)
	assert.Empty(t, windows.bounds)

	// The window the engine found is gone.
	dock, err = desktop.Dock(ctx, valobj.GameGeometry{WindowID: 9})
	require.NoError(t, err)
	assert.False(t, dock.Found)
	assert.Equal(t, []uint32{9}, windows.bounds)

	// The window server fails: that is an error.
	windows.err = &valobj.ErrPlatform{Op: "window bounds"}

	_, err = desktop.Dock(ctx, valobj.GameGeometry{WindowID: 7})
	assert.Same(t, windows.err, err)
}

// A minimised game gives no picture, but the engine keeps its window: the
// dock still finds it, off screen, so the overlay hides instead of showing
// the pill.
func TestDesktopDockMinimised(t *testing.T) {
	ctx := context.Background()

	hidden := theGame()
	hidden.OnScreen = false

	windows := &fakeWindows{windows: []entity.Window{theGame()}, access: true}
	capture := &fakeCapture{frames: map[uint32]*valobj.Frame{7: capturedWindow(1366, 796, 1)}}
	window := newTestWindow(windows, capture)

	_, err := window.Frame(ctx)
	require.NoError(t, err)

	// Minimised: the capture holds nothing.
	windows.windows = []entity.Window{hidden}
	capture.frames[7] = pixel.NewFrame(1366, 796)

	var minimized *valobj.ErrMinimized

	_, err = window.Frame(ctx)
	require.ErrorAs(t, err, &minimized)
	assert.Equal(t, uint32(7), window.Geometry().WindowID)

	desktop := NewDesktop(DefaultRules(), windows, &fakeClipboard{}, &fakeOpener{}, "/data")

	dock, err := desktop.Dock(ctx, window.Geometry())
	require.NoError(t, err)
	assert.True(t, dock.Found)
	assert.False(t, dock.OnScreen)
	assert.Equal(t, 26, dock.Layer)
}

// HUDRight and HUDTop hold both layouts of the quick slots, in the
// convention PotionRules places them in.
func TestHUDEdgesHoldTheQuickSlots(t *testing.T) {
	rules := DefaultRules()
	layout, potion := rules.Layout, rules.Potion

	keyboardRight := potion.KeyboardX0 + 3*potion.KeyboardPitchX + potion.KeyboardW
	controllerRight := potion.ControllerX0 + 5*potion.ControllerPitchX + potion.ControllerW

	// The keyboard row ends at 393.99, 0.01 short of 394 by its rules: the
	// delta leaves room for rounding, which differs between CPUs (arm64
	// fuses the multiply and the add, amd64 does not).
	assert.InDelta(t, 394, keyboardRight, 0.02)
	assert.InDelta(t, 398.4, controllerRight, 0.02)
	assert.GreaterOrEqual(t, layout.HUDRight, keyboardRight)
	assert.GreaterOrEqual(t, layout.HUDRight, controllerRight)

	controllerTop := 0.0

	for i := range potion.ControllerCells {
		top := -(potion.ControllerY0 + float64(potion.ControllerCells[i][2])*potion.ControllerStepY)
		controllerTop = math.Max(controllerTop, top)
	}

	assert.InDelta(t, 133.6, controllerTop, 0.01)
	assert.GreaterOrEqual(t, layout.HUDTop, -potion.KeyboardY0)
	assert.GreaterOrEqual(t, layout.HUDTop, controllerTop)
}

// replayDir is the drawn session whose window shows the keyboard's quick
// slots: tools/parity drew them, at UI scale 1 in a 1024 x 768 window under
// a 28 point title bar.
const replayDir string = "../../../testdata/replay/party-potions-1x/"

// No part of the game's interface lies right of HUDRight or above HUDTop
// along the bottom of the drawn session's window, and the quick slots do
// reach up to HUDTop and out towards HUDRight.
//
// testdata/frames/exp_{win,full}-*.png, which the plan named for this, are
// cut-outs of the EXP line alone (143 to 572 pixels wide): they hold neither
// the window's centre nor the quick slots, so they cannot place an edge.
// The owner's live session checks the real game (docs/plan.md, Phase 11).
func TestHUDEdgesOnADrawnWindow(t *testing.T) {
	rules := DefaultRules()
	layout := rules.Layout
	area := NewClientArea(rules)

	names, err := filepath.Glob(replayDir + "frame-*.png")
	require.NoError(t, err)
	require.NotEmpty(t, names)

	for i := range names {
		capture := loadFrame(t, names[i])
		capture.Scale = 1

		frame, ok := area.Crop(capture)
		require.True(t, ok)
		require.Equal(t, 1024, frame.Width)
		require.Equal(t, 768, frame.Height)

		scale := NewUILayout(rules).DefaultScale(frame.Height)
		right := int(math.Ceil(float64(frame.Width)/2 + layout.HUDRight*scale))
		top := int(math.Floor(float64(frame.Height) - layout.HUDTop*scale))

		// The colour of the game world, far from the interface.
		back := colourAt(frame, frame.Width-1, frame.Height/2)

		reached := 0
		inked := frame.Height

		for y := top - 8; y < frame.Height; y++ {
			for x := frame.Width / 2; x < frame.Width; x++ {
				if colourAt(frame, x, y) == back {
					continue
				}

				reached = max(reached, x)
				inked = min(inked, y)

				assert.Less(t, x, right, "%s: interface right of HUDRight at (%d, %d)", names[i], x, y)
				// The slots' outline is drawn on the row above their
				// top, rounded: a pixel or two of give.
				assert.GreaterOrEqual(t, y, top-2, "%s: interface above HUDTop at (%d, %d)", names[i], x, y)
			}
		}

		assert.LessOrEqual(t, inked, top+2, "%s: the quick slots start at HUDTop", names[i])
		assert.Greater(t, reached, right-10, "%s: the quick slots end near HUDRight", names[i])
	}
}

// colourAt is the pixel at (x, y), alpha left out.
func colourAt(f *valobj.Frame, x, y int) [3]uint8 {
	at := y*f.Stride + x*4

	return [3]uint8{f.Pix[at], f.Pix[at+1], f.Pix[at+2]}
}
