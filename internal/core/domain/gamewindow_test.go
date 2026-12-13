package domain

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeWindows is a ports.Windows over a list of windows. Find takes the
// window with the match's ID when one is asked for, otherwise the first on
// screen, otherwise the first.
type fakeWindows struct {
	windows []entity.Window
	access  bool
	err     error

	finds    []valobj.WindowMatch
	accesses []bool // the request flag of each ScreenAccess call
	bounds   []uint32
}

func (f *fakeWindows) List(context.Context) ([]entity.Window, error) {
	return f.windows, f.err
}

func (f *fakeWindows) Find(_ context.Context, match valobj.WindowMatch) (*entity.Window, error) {
	f.finds = append(f.finds, match)

	if f.err != nil {
		return nil, f.err
	}

	pick := -1

	for i := range f.windows {
		switch {
		case match.ID != 0 && f.windows[i].ID == match.ID:
			w := f.windows[i]

			return &w, nil
		case match.ID != 0:
		case pick < 0 || (f.windows[i].OnScreen && !f.windows[pick].OnScreen):
			pick = i
		}
	}

	if pick < 0 {
		return nil, &valobj.ErrNoWindow{}
	}

	w := f.windows[pick]

	return &w, nil
}

// Bounds is the listed window with number id.
func (f *fakeWindows) Bounds(_ context.Context, id uint32) (*entity.Window, error) {
	f.bounds = append(f.bounds, id)

	if f.err != nil {
		return nil, f.err
	}

	for i := range f.windows {
		if f.windows[i].ID == id {
			w := f.windows[i]

			return &w, nil
		}
	}

	return nil, &valobj.ErrNoWindow{}
}

func (f *fakeWindows) Frontmost(context.Context) (*entity.Window, error) {
	return nil, &valobj.ErrNoWindow{}
}

func (f *fakeWindows) ScreenAccess(_ context.Context, request bool) (bool, error) {
	f.accesses = append(f.accesses, request)

	return f.access, f.err
}

// fakeCapture is a ports.Capture that hands out a picture, or an error, per
// window.
type fakeCapture struct {
	frames map[uint32]*valobj.Frame
	errs   map[uint32]error

	calls []uint32
}

func (f *fakeCapture) Window(ctx context.Context, id uint32) (*valobj.Frame, error) {
	f.calls = append(f.calls, id)

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if err, ok := f.errs[id]; ok {
		return nil, err
	}

	frame, ok := f.frames[id]
	if !ok {
		return nil, &valobj.ErrNoWindow{}
	}

	return frame, nil
}

// capturedWindow is an opaque picture of a whole window, w x h pixels at
// scale pixels per point. Each row is marked with its own number in the
// first pixel, so a test can tell which row of the capture a row of the
// crop is.
func capturedWindow(w, h int, scale float64) *valobj.Frame {
	f := pixel.NewFrame(w, h)
	f.Scale = scale

	for i := 3; i < len(f.Pix); i += 4 {
		f.Pix[i] = 0xff
	}

	for y := range h {
		f.Pix[y*f.Stride], f.Pix[y*f.Stride+1] = uint8(y), uint8(y>>8)
	}

	return f
}

// rowOf is the row of the capture that row y of f was.
func rowOf(f *valobj.Frame, y int) int {
	return int(f.Pix[y*f.Stride]) | int(f.Pix[y*f.Stride+1])<<8
}

// theGame is the owner's game window as the window server lists it.
func theGame() entity.Window {
	return entity.Window{ID: 7, Owner: "MapleStory Classic World", Title: "MapleStory", Layer: 26, Width: 1366, Height: 796, OnScreen: true}
}

func newTestWindow(windows *fakeWindows, capture *fakeCapture) *GameWindow {
	return NewGameWindow(DefaultRules(), windows, capture)
}

func TestGameWindowIsThePort(t *testing.T) {
	var window ports.GameWindow = newTestWindow(&fakeWindows{}, &fakeCapture{})

	assert.NotNil(t, window)
}

// The numbers measured on the owner's machine: 1366 x 796 points, a 28
// point title bar, captured at one and at two pixels per point.
func TestGameWindowCutsTheTitleBarOff(t *testing.T) {
	tests := []struct {
		name          string
		width, height int
		scale         float64
		wantHeight    int
		firstRow      int
	}{
		{"one pixel per point", 1366, 796, 1, 768, 28},
		{"two pixels per point, as the owner's display", 2732, 1592, 2, 1536, 56},
		{"1024 x 768 under a title bar", 1024, 796, 1, 768, 28},
		{"1920 x 1080 under a title bar at 2x", 3840, 2216, 2, 2160, 56},
		{"a taller title bar", 1280, 772, 1, 720, 52},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			capture := &fakeCapture{frames: map[uint32]*valobj.Frame{7: capturedWindow(tt.width, tt.height, tt.scale)}}
			window := newTestWindow(&fakeWindows{windows: []entity.Window{theGame()}, access: true}, capture)

			frame, err := window.Frame(context.Background())
			require.NoError(t, err)

			assert.Equal(t, tt.width, frame.Width)
			assert.Equal(t, tt.wantHeight, frame.Height)
			assert.Equal(t, tt.scale, frame.Scale)
			assert.Equal(t, tt.firstRow, rowOf(frame, 0), "the first row of the client area")
			assert.Equal(t, tt.height-1, rowOf(frame, frame.Height-1), "the last row is the window's last")
			assert.Equal(t, tt.width*4, frame.Stride)
		})
	}
}

// A window without a title bar is all game: borderless at a game
// resolution, or fullscreen at whatever the display is.
func TestGameWindowLeavesAWindowWithoutATitleBarAlone(t *testing.T) {
	tests := []struct {
		name          string
		width, height int
		scale         float64
	}{
		{"borderless 1920 x 1080", 1920, 1080, 1},
		{"borderless 1366 x 768 at 2x", 2732, 1536, 2},
		{"fullscreen on a 1512 x 982 point display at 2x", 3024, 1964, 2},
		{"fullscreen on a 1440 x 900 display", 1440, 900, 1},
		{"a window too tall for its width to be title bar", 1024, 900, 1},
		{"a capture that does not say its scale", 1366, 768, 0},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			whole := capturedWindow(tt.width, tt.height, tt.scale)
			capture := &fakeCapture{frames: map[uint32]*valobj.Frame{7: whole}}
			window := newTestWindow(&fakeWindows{windows: []entity.Window{theGame()}, access: true}, capture)

			frame, err := window.Frame(context.Background())
			require.NoError(t, err)

			assert.Same(t, whole, frame, "the capture comes through as it is")
		})
	}
}

func TestGameWindowTakesOneCapturePerLook(t *testing.T) {
	windows := &fakeWindows{windows: []entity.Window{theGame()}, access: true}
	capture := &fakeCapture{frames: map[uint32]*valobj.Frame{7: capturedWindow(1366, 796, 1)}}
	window := newTestWindow(windows, capture)

	for range 5 {
		_, err := window.Frame(context.Background())
		require.NoError(t, err)
	}

	assert.Equal(t, []uint32{7, 7, 7, 7, 7}, capture.calls, "one capture per look")
	assert.Len(t, windows.finds, 1, "the pick is remembered: the windows are listed once")
	assert.Equal(t, []bool{true}, windows.accesses, "the permission is asked for once and remembered")
	assert.Equal(t, DefaultRules().Window.Match, windows.finds[0])
}

func TestGameWindowWithoutPermission(t *testing.T) {
	windows := &fakeWindows{windows: []entity.Window{theGame()}}
	capture := &fakeCapture{frames: map[uint32]*valobj.Frame{7: capturedWindow(1366, 796, 1)}}
	window := newTestWindow(windows, capture)

	var denied *valobj.ErrNoPermission

	for range 3 {
		_, err := window.Frame(context.Background())
		require.ErrorAs(t, err, &denied)
		assert.Equal(t, "Screen Recording", denied.Permission)
	}

	assert.Empty(t, capture.calls, "nothing is captured without the permission")
	assert.Empty(t, windows.finds)
	assert.Equal(t, []bool{true, false, false}, windows.accesses, "the system's prompt is asked for once; after that it is only checked")

	// Granted: from now on nothing is asked.
	windows.access = true

	for range 3 {
		_, err := window.Frame(context.Background())
		require.NoError(t, err)
	}

	assert.Len(t, windows.accesses, 4)

	// A capture that is refused all the same makes the next look ask again.
	capture.errs = map[uint32]error{7: &valobj.ErrNoPermission{Permission: "Screen Recording"}}
	windows.access = false

	_, err := window.Frame(context.Background())
	require.ErrorAs(t, err, &denied)
	assert.Len(t, windows.accesses, 4)

	_, err = window.Frame(context.Background())
	require.ErrorAs(t, err, &denied)
	assert.Len(t, windows.accesses, 5)
	assert.False(t, windows.accesses[4], "without the prompt")
}

func TestGameWindowWithoutAWindow(t *testing.T) {
	windows := &fakeWindows{access: true}
	capture := &fakeCapture{}
	window := newTestWindow(windows, capture)

	var none *valobj.ErrNoWindow

	_, err := window.Frame(context.Background())
	require.ErrorAs(t, err, &none)
	assert.Empty(t, capture.calls)

	// The game starts: the next look finds and pictures it.
	windows.windows = []entity.Window{theGame()}
	capture.frames = map[uint32]*valobj.Frame{7: capturedWindow(1366, 796, 1)}

	frame, err := window.Frame(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 768, frame.Height)

	// The game is closed and started again under another number: the old
	// window is gone, the new one is found and pictured in the same look.
	again := theGame()
	again.ID = 9
	windows.windows = []entity.Window{again}
	capture.frames = map[uint32]*valobj.Frame{9: capturedWindow(1366, 796, 1)}
	capture.calls = nil

	frame, err = window.Frame(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 768, frame.Height)
	assert.Equal(t, []uint32{7, 9}, capture.calls)

	_, err = window.Frame(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []uint32{7, 9, 9}, capture.calls, "the new window is remembered")

	// Closed for good.
	windows.windows = nil
	capture.frames = nil

	_, err = window.Frame(context.Background())
	require.ErrorAs(t, err, &none)
}

// The game on another Space is listed as not on screen and still gives a
// picture (measured in Phase 1): that alone does not stop a look.
func TestGameWindowPicturesAWindowThatIsOffScreen(t *testing.T) {
	hidden := theGame()
	hidden.OnScreen = false

	capture := &fakeCapture{frames: map[uint32]*valobj.Frame{7: capturedWindow(2732, 1592, 2)}}
	window := newTestWindow(&fakeWindows{windows: []entity.Window{hidden}, access: true}, capture)

	frame, err := window.Frame(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1536, frame.Height)
}

func TestGameWindowMinimised(t *testing.T) {
	hidden := theGame()
	hidden.OnScreen = false

	failure := &valobj.ErrPlatform{Op: "window capture", Code: -3801}

	var (
		minimized *valobj.ErrMinimized
		platform  *valobj.ErrPlatform
		timeout   *valobj.ErrTimeout
	)

	// Not on screen and the capture fails: minimised.
	windows := &fakeWindows{windows: []entity.Window{hidden}, access: true}
	window := newTestWindow(windows, &fakeCapture{errs: map[uint32]error{7: failure}})

	_, err := window.Frame(context.Background())
	require.ErrorAs(t, err, &minimized)
	assert.Equal(t, "MapleStory", minimized.Title)
	assert.Equal(t, "game window 'MapleStory' is minimized", err.Error())

	// Not on screen and the capture holds nothing: minimised.
	empty := pixel.NewFrame(2732, 1592)
	window = newTestWindow(&fakeWindows{windows: []entity.Window{hidden}, access: true}, &fakeCapture{frames: map[uint32]*valobj.Frame{7: empty}})

	_, err = window.Frame(context.Background())
	require.ErrorAs(t, err, &minimized)

	// The same with no picture at all.
	window = newTestWindow(&fakeWindows{windows: []entity.Window{hidden}, access: true}, &fakeCapture{frames: map[uint32]*valobj.Frame{7: nil}})

	_, err = window.Frame(context.Background())
	require.ErrorAs(t, err, &minimized)

	// On screen and the capture fails: that is the capture's own error.
	window = newTestWindow(&fakeWindows{windows: []entity.Window{theGame()}, access: true}, &fakeCapture{errs: map[uint32]error{7: failure}})

	_, err = window.Frame(context.Background())
	require.ErrorAs(t, err, &platform)
	assert.Same(t, failure, platform)

	slow := &valobj.ErrTimeout{Op: "window capture", After: 3 * time.Second}
	window = newTestWindow(&fakeWindows{windows: []entity.Window{theGame()}, access: true}, &fakeCapture{errs: map[uint32]error{7: slow}})

	_, err = window.Frame(context.Background())
	require.ErrorAs(t, err, &timeout)

	// Brought back up: the next look pictures it again.
	capture := &fakeCapture{errs: map[uint32]error{7: failure}}
	windows = &fakeWindows{windows: []entity.Window{hidden}, access: true}
	window = newTestWindow(windows, capture)

	_, err = window.Frame(context.Background())
	require.ErrorAs(t, err, &minimized)

	windows.windows = []entity.Window{theGame()}
	capture.errs = nil
	capture.frames = map[uint32]*valobj.Frame{7: capturedWindow(1366, 796, 1)}

	frame, err := window.Frame(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 768, frame.Height)
}

func TestGameWindowPickOverridesTheRule(t *testing.T) {
	other := entity.Window{ID: 12, Owner: "Preview", Title: "screenshot.png", Width: 1024, Height: 796, OnScreen: true}
	windows := &fakeWindows{windows: []entity.Window{theGame(), other}, access: true}
	capture := &fakeCapture{frames: map[uint32]*valobj.Frame{
		7:  capturedWindow(1366, 796, 1),
		12: capturedWindow(1024, 796, 1),
	}}
	window := newTestWindow(windows, capture)

	frame, err := window.Frame(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1366, frame.Width)

	window.Pick(valobj.WindowMatch{ID: 12})

	frame, err = window.Frame(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1024, frame.Width)
	assert.Equal(t, []uint32{7, 12}, capture.calls)
	assert.Equal(t, uint32(12), windows.finds[len(windows.finds)-1].ID)

	// The pick stays.
	_, err = window.Frame(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []uint32{7, 12, 12}, capture.calls)
	assert.Len(t, windows.finds, 2)
}

func TestGameWindowStopsWithTheContext(t *testing.T) {
	windows := &fakeWindows{windows: []entity.Window{theGame()}, access: true}
	window := newTestWindow(windows, &fakeCapture{frames: map[uint32]*valobj.Frame{7: capturedWindow(1366, 796, 1)}})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := window.Frame(ctx)
	require.ErrorIs(t, err, context.Canceled)

	// Nothing was forgotten over it.
	_, err = window.Frame(context.Background())
	require.NoError(t, err)
	assert.Len(t, windows.finds, 1)
}

// The cases tools/doctor measured the owner's window with, and the ones
// around them.
func TestClientAreaMeasure(t *testing.T) {
	tests := []struct {
		name          string
		width, height float64
		want          valobj.ClientArea
		ok            bool
	}{
		{"the owner's window: 1366x768 under a 28 point title bar", 1366, 796, valobj.ClientArea{Width: 1366, Height: 768, Top: 28}, true},
		{"no title bar", 1920, 1080, valobj.ClientArea{Width: 1920, Height: 1080}, true},
		{"1280 wide prefers the nearer height", 1280, 748, valobj.ClientArea{Width: 1280, Height: 720, Top: 28}, true},
		{"1280x960 with a title bar is not 1280x720 plus 268", 1280, 988, valobj.ClientArea{Width: 1280, Height: 960, Top: 28}, true},
		{"half a point off is still that resolution", 1366.5, 795.5, valobj.ClientArea{Width: 1366, Height: 768, Top: 27.5}, true},
		{"an odd width fits nothing", 1367, 796, valobj.ClientArea{}, false},
		{"too tall to be a title bar", 1024, 900, valobj.ClientArea{}, false},
		{"shorter than the resolution", 1024, 700, valobj.ClientArea{}, false},
	}

	area := NewClientArea(DefaultRules())

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			got, ok := area.Measure(tt.width, tt.height)

			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestClientAreaCrop(t *testing.T) {
	area := NewClientArea(DefaultRules())

	// The crop shares the capture's pixels.
	whole := capturedWindow(1366, 796, 1)
	client, ok := area.Crop(whole)
	require.True(t, ok)
	assert.Equal(t, 28, area.InsetTop(whole))

	client.Pix[0] = 0xaa
	assert.Equal(t, uint8(0xaa), whole.Pix[28*whole.Stride])

	// Rules.Window.InsetTop, when set, is used as it is: for replayed
	// captures whose window size is not known.
	rules := DefaultRules()
	rules.Window.InsetTop = 56
	fixed := NewClientArea(rules)

	odd := capturedWindow(1000, 500, 1)
	client, ok = fixed.Crop(odd)
	require.True(t, ok)
	assert.Equal(t, 444, client.Height)
	assert.Equal(t, 56, rowOf(client, 0))

	rules.Window.InsetTop = 0
	client, ok = NewClientArea(rules).Crop(whole)
	require.True(t, ok)
	assert.Same(t, whole, client, "zero rows: never cropped, whatever the size")

	// A title bar and nothing under it.
	rules.Window.InsetTop = 500
	_, ok = NewClientArea(rules).Crop(odd)
	assert.False(t, ok)

	_, ok = area.Crop(&valobj.Frame{})
	assert.False(t, ok)
}

// A window picked by its number that is gone is looked for by the rule
// that came with the pick: the game was restarted and has a new number.
func TestGameWindowPickFallsBackToItsRule(t *testing.T) {
	game := theGame()
	windows := &fakeWindows{windows: []entity.Window{game}, access: true}
	capture := &fakeCapture{frames: map[uint32]*valobj.Frame{7: capturedWindow(1366, 796, 2), 9: capturedWindow(1366, 796, 2)}}
	window := newTestWindow(windows, capture)

	window.Pick(GameRule(DefaultRules(), game.Owner, 7))

	_, err := window.Frame(context.Background())
	require.NoError(t, err)
	assert.Equal(t, uint32(7), windows.finds[0].ID)

	// Restarted: window 7 is gone, the same application has window 9.
	game.ID = 9
	windows.windows = []entity.Window{game}
	capture.errs = map[uint32]error{7: &valobj.ErrNoWindow{}}
	windows.finds = nil

	_, err = window.Frame(context.Background())
	require.NoError(t, err)
	require.Len(t, windows.finds, 2)
	assert.Equal(t, uint32(7), windows.finds[0].ID)
	assert.Zero(t, windows.finds[1].ID)
	assert.Equal(t, []string{game.Owner}, windows.finds[1].Contains)
	assert.Equal(t, uint32(9), capture.calls[len(capture.calls)-1])

	// A bare number has no rule to fall back to.
	bare := newTestWindow(&fakeWindows{access: true}, &fakeCapture{})
	bare.Pick(valobj.WindowMatch{ID: 3})

	var none *valobj.ErrNoWindow

	_, err = bare.Frame(context.Background())
	require.ErrorAs(t, err, &none)
}

func TestGameRule(t *testing.T) {
	rules := DefaultRules()

	assert.Equal(t, rules.Window.Match, GameRule(rules, "", 0))

	picked := GameRule(rules, "Some Client", 12)
	assert.Equal(t, uint32(12), picked.ID)
	assert.Equal(t, []string{"Some Client"}, picked.Contains)
	assert.Empty(t, picked.Deny)
	assert.Equal(t, rules.Window.Match.OwnerMaxLayer, picked.OwnerMaxLayer)
	assert.NotEmpty(t, rules.Window.Match.Deny, "the rules themselves are not changed")

	// msct's own rule: a title alone never picks the game, but an
	// application the user picked is the game by its owner, whatever its
	// name.
	assert.Equal(t, valobj.TitleOff, rules.Window.Match.TitleMaxLayer)

	notes := GameRule(rules, "Obsidian", 0)
	assert.Equal(t, []string{"Obsidian"}, notes.Contains)
	assert.Equal(t, valobj.TitleOff, notes.TitleMaxLayer)
}

// letterboxed is a capture of a full-screen game on a taller display: grey
// from edge to edge between top and bottom rows of black.
func letterboxed(w, h, top, bottom int) *valobj.Frame {
	f := capturedWindow(w, h, 2)
	fill(f, valobj.Rect{X: 0, Y: top, W: w, H: h - top - bottom}, 90, 90, 90)

	for y := range h {
		if y < top || y >= h-bottom {
			f.Pix[y*f.Stride], f.Pix[y*f.Stride+1] = 0, 0
		}
	}

	return f
}

// A full-screen game on a display taller than its picture stands between
// two black bands; the client area is what is between them. The sizes are
// the owner's: a 3600 x 2336 capture with the game on rows 154 to 2181.
func TestClientAreaCutsTheBandsOfAFullScreenGame(t *testing.T) {
	t.Parallel()

	area := NewClientArea(DefaultRules())

	full := letterboxed(3600, 2336, 154, 154)
	assert.Equal(t, valobj.Rect{X: 0, Y: 154, W: 3600, H: 2028}, area.Bands(full))

	client, ok := area.Crop(full)
	require.True(t, ok)
	assert.Equal(t, 3600, client.Width)
	assert.Equal(t, 2028, client.Height)
	assert.InDelta(t, 2.0, client.Scale, 1e-9)

	client.Pix[0] = 0xaa
	assert.Equal(t, uint8(0xaa), full.Pix[154*full.Stride], "the crop shares the capture's pixels")

	// Centred on an odd number of rows: the band above is one row
	// shorter.
	assert.Equal(t, valobj.Rect{X: 0, Y: 153, W: 3600, H: 2029}, area.Bands(letterboxed(3600, 2336, 153, 154)))

	// A dark scene under the band above is not band: the top is cut by the
	// bottom band's height.
	dark := letterboxed(3600, 2336, 154, 154)
	fill(dark, valobj.Rect{X: 0, Y: 154, W: 3600, H: 300}, 0, 0, 0)
	assert.Equal(t, valobj.Rect{X: 0, Y: 154, W: 3600, H: 2028}, area.Bands(dark))

	tests := []struct {
		name  string
		frame *valobj.Frame
		rules func(r *Rules)
	}{
		{"no band below: a dark sky is not a band", letterboxed(3600, 2336, 154, 0), nil},
		{"a band below and none above", letterboxed(3600, 2336, 0, 154), nil},
		{"the band above is shorter than the one below", letterboxed(3600, 2336, 100, 154), nil},
		{"too few rows to be a band", letterboxed(3600, 2336, 7, 7), nil},
		{"one pixel in the band below is not black", func() *valobj.Frame {
			f := letterboxed(3600, 2336, 154, 154)
			f.Pix[2335*f.Stride+1800*4+2] = 1

			return f
		}(), nil},
		{"a black screen between two maps", letterboxed(3600, 2336, 1168, 1168), nil},
		{"bands that would leave less than half", letterboxed(3600, 2336, 600, 600), nil},
		{"a known resolution under its title bar", letterboxed(2732, 1592, 56, 56), nil},
		{"the title bar's rows are given", letterboxed(3600, 2336, 154, 154), func(r *Rules) { r.Window.InsetTop = 0 }},
		{"bands are never cut", letterboxed(3600, 2336, 154, 154), func(r *Rules) { r.Window.BandMin = 0 }},
	}

	for i := range tests {
		tt := tests[i]

		t.Run(tt.name, func(t *testing.T) {
			rules := DefaultRules()
			if tt.rules != nil {
				tt.rules(&rules)
			}

			a := NewClientArea(rules)
			assert.Equal(t, whole(tt.frame), a.Bands(tt.frame))

			if rules.Window.InsetTop <= 0 && a.InsetTop(tt.frame) == 0 {
				client, ok := a.Crop(tt.frame)
				require.True(t, ok)
				assert.Same(t, tt.frame, client)
			}
		})
	}
}
