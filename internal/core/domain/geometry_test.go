package domain

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The window the game window last found stays its geometry's while the
// window gives no picture, and goes only when no window is the game.
func TestGameWindowGeometryKeepsTheWindow(t *testing.T) {
	ctx := context.Background()
	windows := &fakeWindows{access: true}
	capture := &fakeCapture{frames: map[uint32]*valobj.Frame{7: capturedWindow(1366, 796, 1)}}
	window := newTestWindow(windows, capture)

	assert.Equal(t, valobj.GameGeometry{}, window.Geometry(), "nothing found yet")

	var none *valobj.ErrNoWindow

	_, err := window.Frame(ctx)
	require.ErrorAs(t, err, &none)
	assert.Zero(t, window.Geometry().WindowID)

	windows.windows = []entity.Window{theGame()}

	_, err = window.Frame(ctx)
	require.NoError(t, err)
	assert.Equal(t, valobj.GameGeometry{WindowID: 7}, window.Geometry(), "a window under a title bar has no bands")

	// Minimised: no picture, the window stays.
	hidden := theGame()
	hidden.OnScreen = false
	windows.windows = []entity.Window{hidden}
	capture.frames[7] = nil

	var minimized *valobj.ErrMinimized

	_, err = window.Frame(ctx)
	require.ErrorAs(t, err, &minimized)
	assert.Equal(t, uint32(7), window.Geometry().WindowID)

	// The window server fails: nothing is known, nothing is forgotten.
	windows.err = &valobj.ErrPlatform{Op: "window list"}

	_, err = window.Frame(ctx)
	require.Error(t, err)
	assert.Equal(t, uint32(7), window.Geometry().WindowID)

	// The game is closed.
	windows.err = nil
	windows.windows = nil

	_, err = window.Frame(ctx)
	require.ErrorAs(t, err, &none)
	assert.Zero(t, window.Geometry().WindowID)

	// Started again under another number.
	again := theGame()
	again.ID = 9
	windows.windows = []entity.Window{again}
	capture.frames[9] = capturedWindow(1366, 796, 1)

	_, err = window.Frame(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint32(9), window.Geometry().WindowID)
}

// A full-screen game's bands are in the geometry, in points; a look without
// a picture keeps them, and a window with a title bar has none.
func TestGameWindowGeometryBands(t *testing.T) {
	ctx := context.Background()
	full := entity.Window{ID: 7, Owner: "MapleStory Classic World", Layer: 26, Width: 1800, Height: 1168, OnScreen: true}
	windows := &fakeWindows{windows: []entity.Window{full}, access: true}
	capture := &fakeCapture{frames: map[uint32]*valobj.Frame{7: letterboxed(3600, 2336, 154, 154)}}
	window := newTestWindow(windows, capture)

	frame, err := window.Frame(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2028, frame.Height)
	assert.Equal(t, valobj.GameGeometry{WindowID: 7, Bands: valobj.Bands{Top: 77, Bottom: 77}}, window.Geometry())

	capture.frames[7] = nil
	windows.windows[0].OnScreen = false

	_, err = window.Frame(ctx)
	require.Error(t, err)
	assert.Equal(t, valobj.Bands{Top: 77, Bottom: 77}, window.Geometry().Bands)

	windows.windows[0] = theGame()
	capture.frames[7] = capturedWindow(1366, 796, 1)

	_, err = window.Frame(ctx)
	require.NoError(t, err)
	assert.Equal(t, valobj.Bands{}, window.Geometry().Bands)
}

// The screen adds the readers' pixels per point and the UI scale they
// matched to the game window's geometry, and keeps both across looks that
// cannot say.
func TestScreenGeometry(t *testing.T) {
	s := newScreenUnderTest(t, gameFrame(t, 1024, 768, bar1x, 538, 730))
	s.window.geometry = valobj.GameGeometry{WindowID: 7, Bands: valobj.Bands{Top: 3, Bottom: 3}}

	assert.Equal(t, valobj.GameGeometry{WindowID: 7, Bands: valobj.Bands{Top: 3, Bottom: 3}}, s.screen.Geometry(), "no look yet")

	// A picture that does not say its scale is taken at one pixel a point.
	reading := s.look(t, 0)
	require.Equal(t, valobj.LookOK, reading.ExpStatus)

	want := valobj.GameGeometry{WindowID: 7, Bands: valobj.Bands{Top: 3, Bottom: 3}, PixelScale: 1,
		Measured: valobj.UIMeasure{Scale: 1, Height: 768, Mode: valobj.UIModeUnknown}}
	assert.Equal(t, want, s.screen.Geometry())

	// No bar: nothing measured, the last measure stays.
	s.window.frame = gameFrame(t, 1024, 768, "", 0, 0)
	reading = s.look(t, 1.5)
	require.NotEqual(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, want, s.screen.Geometry())

	// No picture at all.
	s.window.err = &valobj.ErrMinimized{}

	_, err := s.screen.Look(context.Background(), s.now)
	require.Error(t, err)
	assert.Equal(t, want, s.screen.Geometry())

	// Resized to 1280 x 960: Default's 1.25.
	s.window.err = nil
	s.window.frame = gameFrame(t, 1280, 960, bar125, 700, 915)
	s.window.frame.Scale = 1

	reading = s.look(t, 3)
	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, valobj.UIMeasure{Scale: 1.25, Height: 960, Mode: valobj.UIModeDefault}, s.screen.Geometry().Measured)

	// A scale the height does not allow (the frame is not the client
	// area) measures nothing.
	s.window.frame = ownPixels(gameFrame(t, 1024, 768, bar125, 500, 725))

	reading = s.look(t, 3)
	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	require.Error(t, reading.FrameErr)
	assert.Equal(t, valobj.UIMeasure{Scale: 1.25, Height: 960, Mode: valobj.UIModeDefault}, s.screen.Geometry().Measured)
}

// The geometry is in the readers' pixels: a capture whose pixels are
// repeated is read thinned, one pixel a point; a game drawing at the
// display's own pixels is read at two.
func TestScreenGeometryPerPoint(t *testing.T) {
	game := repeatTestGame(t, 1024)
	game.Scale = 1

	s := newScreenUnderTest(t, repeatTestCapture(game, 2, 1, 0, 0, 0))

	reading := s.look(t, 0)
	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	require.True(t, reading.Repeat.Repeated())

	got := s.screen.Geometry()
	assert.InDelta(t, 1, got.PixelScale, 1e-9)
	assert.Equal(t, valobj.UIMeasure{Scale: 1, Height: 768, Mode: valobj.UIModeUnknown}, got.Measured)

	own := ownPixels(gameFrame(t, 1400, 1536, bar2x, 700, 1470))
	own.Scale = 2
	s = newScreenUnderTest(t, own)

	reading = s.look(t, 0)
	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	require.False(t, reading.Repeat.Repeated())

	got = s.screen.Geometry()
	assert.InDelta(t, 2, got.PixelScale, 1e-9)
	assert.Equal(t, valobj.UIMeasure{Scale: 2, Height: 768, Mode: valobj.UIModeUnknown}, got.Measured)
}

// Every published Snapshot carries the screen's geometry, after a look and
// after a command.
func TestWatchPublishesTheGeometry(t *testing.T) {
	ctx := context.Background()
	w := newWatchUnderTest()
	w.screen.reading = &valobj.Reading{}
	w.screen.geometry = valobj.GameGeometry{WindowID: 7, PixelScale: 1, Measured: valobj.UIMeasure{Scale: 1, Height: 768}}

	require.NoError(t, w.watch.HandleLook(ctx, testTime()))
	assert.Equal(t, w.screen.geometry, w.board.Snapshot().Game)

	w.screen.geometry.WindowID = 0

	require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandPause}, testTime()))
	assert.Equal(t, w.screen.geometry, w.board.Snapshot().Game)
}
