package gdi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeWindows is a ports.Windows that knows the windows in its table and
// answers only Bounds; every other call is *valobj.ErrUnsupported. It
// counts the Bounds calls.
type fakeWindows struct {
	mu      sync.Mutex
	windows map[uint32]entity.Window
	err     error
	bounds  int
}

// oneWindow is a fakeWindows with window id of the given size in points.
func oneWindow(id uint32, width, height float64) *fakeWindows {
	return &fakeWindows{windows: map[uint32]entity.Window{
		id: {ID: id, Width: width, Height: height, OnScreen: true},
	}}
}

func (f *fakeWindows) List(context.Context) ([]entity.Window, error) {
	return nil, &valobj.ErrUnsupported{Feature: "window list"}
}

func (f *fakeWindows) Find(context.Context, valobj.WindowMatch) (*entity.Window, error) {
	return nil, &valobj.ErrUnsupported{Feature: "window match"}
}

func (f *fakeWindows) Bounds(_ context.Context, id uint32) (*entity.Window, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.bounds++

	if f.err != nil {
		return nil, f.err
	}

	w, ok := f.windows[id]
	if !ok {
		return nil, &valobj.ErrNoWindow{}
	}

	return &w, nil
}

func (f *fakeWindows) Frontmost(context.Context) (*entity.Window, error) {
	return nil, &valobj.ErrUnsupported{Feature: "frontmost window"}
}

func (f *fakeWindows) ScreenAccess(context.Context, bool) (bool, error) {
	return true, nil
}

func (f *fakeWindows) boundsCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.bounds
}

// fakeShooter is a shooter made of fields. It notes every call by name, in
// order, and draws every picture in one colour with the alpha left 0, as
// PrintWindow does. When block is set print waits for release, and tells
// printing first.
type fakeShooter struct {
	mu sync.Mutex

	minimised bool
	client    size
	whole     size
	clientErr error
	wholeErr  error
	printErr  error
	// pixel is the B, G, R of every pixel print draws.
	pixel [3]uint8

	enterErr error
	leaveErr error
	context  uintptr

	winDPI    uint32
	winDPIErr error
	monDPI    uint32
	monDPIErr error

	block    bool
	printing chan struct{}
	release  chan struct{}

	calls []string
	areas []size
	flags []uint32
	olds  []uintptr
}

// newFakeShooter is a shooter whose window has a client area of the given
// size, and a whole window 16 pixels wider and 39 taller.
func newFakeShooter(width, height int32) *fakeShooter {
	return &fakeShooter{
		client:   size{width: width, height: height},
		whole:    size{width: width + 16, height: height + 39},
		pixel:    [3]uint8{0x33, 0x66, 0x99},
		context:  0x7001,
		winDPI:   144,
		monDPI:   144,
		printing: make(chan struct{}, 8),
		release:  make(chan struct{}),
	}
}

func (f *fakeShooter) note(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call)
}

func (f *fakeShooter) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.calls...)
}

func (f *fakeShooter) count(call string) int {
	n := 0

	calls := f.called()
	for i := range calls {
		if calls[i] == call {
			n++
		}
	}

	return n
}

func (f *fakeShooter) iconic(uintptr) bool {
	f.note("iconic")

	return f.minimised
}

func (f *fakeShooter) clientSize(uintptr) (size, error) {
	f.note("clientSize")

	return f.client, f.clientErr
}

func (f *fakeShooter) windowSize(uintptr) (size, error) {
	f.note("windowSize")

	return f.whole, f.wholeErr
}

func (f *fakeShooter) print(_ uintptr, area size, flags uint32) ([]uint8, error) {
	f.note("print")

	f.mu.Lock()
	f.areas = append(f.areas, area)
	f.flags = append(f.flags, flags)
	block := f.block
	f.mu.Unlock()

	if block {
		f.printing <- struct{}{}
		<-f.release
	}

	if f.printErr != nil {
		return nil, f.printErr
	}

	pix := make([]uint8, int(area.width)*int(area.height)*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2] = f.pixel[0], f.pixel[1], f.pixel[2]
	}

	return pix, nil
}

func (f *fakeShooter) enterDPI(uintptr) (uintptr, error) {
	f.note("enterDPI")

	if f.enterErr != nil {
		return 0, f.enterErr
	}

	return f.context, nil
}

func (f *fakeShooter) leaveDPI(old uintptr) error {
	f.note("leaveDPI")

	f.mu.Lock()
	f.olds = append(f.olds, old)
	f.mu.Unlock()

	return f.leaveErr
}

func (f *fakeShooter) windowDPI(uintptr) (uint32, error) {
	f.note("windowDPI")

	return f.winDPI, f.winDPIErr
}

func (f *fakeShooter) monitorDPI(uintptr) (uint32, error) {
	f.note("monitorDPI")

	return f.monDPI, f.monDPIErr
}

// withShooter puts s in place of the system.
func withShooter(s shooter) Option {
	return func(a *Adapter) {
		a.shoot = s
	}
}

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// debugLog is a logger that keeps everything in buf.
func debugLog(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// letGo releases a blocked fake's PrintWindow once, and waits until the
// shot's goroutine has ended (it lets the slot go last), so no goroutine
// outlives the test.
func letGo(t *testing.T, a *Adapter, shoot *fakeShooter) func() {
	t.Helper()

	var once sync.Once

	return func() {
		once.Do(func() {
			close(shoot.release)

			select {
			case a.slot <- struct{}{}:
				<-a.slot
			case <-time.After(5 * time.Second):
				t.Error("the blocked shot did not end")
			}
		})
	}
}

func TestNewAdapterOptions(t *testing.T) {
	a := NewAdapter(quiet(), oneWindow(7, 800, 600))
	assert.Equal(t, DefaultTimeout, a.timeout)
	assert.True(t, a.clientOnly)
	assert.NotNil(t, a.shoot)

	a = NewAdapter(quiet(), oneWindow(7, 800, 600), WithTimeout(time.Second), WithTimeout(-1), WithTimeout(0),
		WithClientOnly(false))
	assert.Equal(t, time.Second, a.timeout)
	assert.False(t, a.clientOnly)
}

func TestTheAdapterIsTheCapturePort(t *testing.T) {
	var capture ports.Capture = NewAdapter(quiet(), oneWindow(7, 800, 600))

	assert.NotNil(t, capture)
}

func TestWindowStopsOnACancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	windows := oneWindow(7, 800, 600)
	shoot := newFakeShooter(800, 600)
	a := NewAdapter(quiet(), windows, withShooter(shoot))

	_, err := a.Window(ctx, 7)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, windows.boundsCalls())
	assert.Empty(t, shoot.called())
	require.NoError(t, a.Close())
}

func TestAWindowThatIsGoneIsErrNoWindow(t *testing.T) {
	shoot := newFakeShooter(800, 600)

	// Bounds answers first, and its answer is passed on as it is.
	gone := &valobj.ErrNoWindow{}
	windows := &fakeWindows{err: gone}
	a := NewAdapter(quiet(), windows, withShooter(shoot))

	_, err := a.Window(context.Background(), 7)

	var noWindow *valobj.ErrNoWindow
	require.ErrorAs(t, err, &noWindow)
	assert.Same(t, gone, noWindow)
	assert.Empty(t, shoot.called(), "nothing is asked of the system")

	// A window that went between Bounds and the picture.
	shoot.clientErr = &valobj.ErrNoWindow{}
	a = NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(shoot))

	_, err = a.Window(context.Background(), 7)
	require.ErrorAs(t, err, &noWindow)
	assert.Zero(t, shoot.count("print"))

	// And one whose DPI awareness can no longer be read.
	shoot = newFakeShooter(800, 600)
	shoot.enterErr = &valobj.ErrNoWindow{}
	a = NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(shoot))

	_, err = a.Window(context.Background(), 7)
	require.ErrorAs(t, err, &noWindow)
	assert.Zero(t, shoot.count("print"))
	assert.Zero(t, shoot.count("leaveDPI"))
}

// TestAMinimisedWindowIsNotPictured: a minimised window is
// *valobj.ErrPlatform without a PrintWindow. domain.GameWindow then lists
// the windows again, finds the game off screen and reports it minimised
// (TestGameWindowMinimised in core/domain holds that).
func TestAMinimisedWindowIsNotPictured(t *testing.T) {
	shoot := newFakeShooter(800, 600)
	shoot.minimised = true
	// Bounds answers a minimised window's restored rectangle.
	windows := oneWindow(7, 800, 600)
	windows.windows[7] = entity.Window{ID: 7, Width: 800, Height: 600, OnScreen: false}
	a := NewAdapter(quiet(), windows, withShooter(shoot))

	_, err := a.Window(context.Background(), 7)

	var platform *valobj.ErrPlatform
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, opCapture, platform.Op)
	assert.Equal(t, detailMinimised, platform.Detail)
	assert.Zero(t, shoot.count("print"))
	assert.Zero(t, shoot.count("clientSize"))
	assert.Equal(t, 1, shoot.count("leaveDPI"), "the thread's awareness is put back")
}

func TestAnEmptyClientAreaIsNotPictured(t *testing.T) {
	var platform *valobj.ErrPlatform

	// Bounds says so: nothing is asked of the system.
	shoot := newFakeShooter(800, 600)
	a := NewAdapter(quiet(), oneWindow(7, 0, 0), withShooter(shoot))

	_, err := a.Window(context.Background(), 7)
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, detailEmpty, platform.Detail)
	assert.Empty(t, shoot.called())

	a = NewAdapter(quiet(), oneWindow(7, 800, 0), withShooter(shoot))

	_, err = a.Window(context.Background(), 7)
	require.ErrorAs(t, err, &platform)
	assert.Empty(t, shoot.called())

	// The client area at capture time says so.
	for _, client := range []size{{}, {width: 800}, {height: 600}, {width: -1, height: 600}} {
		shoot = newFakeShooter(client.width, client.height)
		a = NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(shoot))

		_, err = a.Window(context.Background(), 7)
		require.ErrorAs(t, err, &platform)
		assert.Equal(t, detailEmpty, platform.Detail)
		assert.Zero(t, shoot.count("print"))
	}

	// The whole window, when it is asked for.
	shoot = newFakeShooter(800, 600)
	shoot.whole = size{}
	a = NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(shoot), WithClientOnly(false))

	_, err = a.Window(context.Background(), 7)
	require.ErrorAs(t, err, &platform)
	assert.Zero(t, shoot.count("print"))
}

func TestTheFrameIsTheClientArea(t *testing.T) {
	shoot := newFakeShooter(1200, 900)
	a := NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(shoot))

	frame, err := a.Window(context.Background(), 7)
	require.NoError(t, err)
	assert.Equal(t, 1200, frame.Width)
	assert.Equal(t, 900, frame.Height)
	assert.Equal(t, 1200*4, frame.Stride)
	assert.Equal(t, []uint8{0x33, 0x66, 0x99, 255}, frame.Pix[:4])
	assert.Equal(t, []uint32{pwClientOnly | pwRenderFullContent}, shoot.flags)
	assert.Equal(t, []size{{width: 1200, height: 900}}, shoot.areas)
}

func TestTheScaleIsPixelsPerPoint(t *testing.T) {
	tests := []struct {
		name   string
		client size
		points [2]float64
		scale  float64
	}{
		{name: "a window at 100%", client: size{width: 1366, height: 768}, points: [2]float64{1366, 768}, scale: 1},
		{name: "a DPI-aware window at 150%", client: size{width: 1200, height: 900}, points: [2]float64{800, 600}, scale: 1.5},
		{name: "a DPI-aware window at 200%", client: size{width: 2732, height: 1536}, points: [2]float64{1366, 768}, scale: 2},
		// A DPI-unaware window at 150% is 1200x900 pixels on the display
		// (800x600 points), but in its own awareness its client area,
		// and so the picture, is 800x600.
		{name: "a DPI-virtualised window at 150%", client: size{width: 800, height: 600}, points: [2]float64{800, 600}, scale: 1},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			shoot := newFakeShooter(tt.client.width, tt.client.height)
			a := NewAdapter(quiet(), oneWindow(7, tt.points[0], tt.points[1]), withShooter(shoot))

			frame, err := a.Window(context.Background(), 7)
			require.NoError(t, err)
			assert.InDelta(t, tt.scale, frame.Scale, 1e-9)
			assert.Equal(t, int(tt.client.width), frame.Width)
			assert.Equal(t, int(tt.client.height), frame.Height)
		})
	}
}

// TestThePictureIsTakenInTheWindowsDPIAwareness: the DPIs first, in the
// process's own awareness, then the window's awareness around the client
// area and PrintWindow, put back after.
func TestThePictureIsTakenInTheWindowsDPIAwareness(t *testing.T) {
	shoot := newFakeShooter(800, 600)
	a := NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(shoot))

	_, err := a.Window(context.Background(), 7)
	require.NoError(t, err)
	assert.Equal(t, []string{"windowDPI", "monitorDPI", "enterDPI", "iconic", "clientSize", "print", "leaveDPI"}, shoot.called())
	assert.Equal(t, []uintptr{0x7001}, shoot.olds, "the context enterDPI replaced is put back")

	// A system without the calls: pictured all the same, with nothing to
	// put back, and nothing logged.
	var buf bytes.Buffer

	shoot = newFakeShooter(800, 600)
	shoot.enterErr = &valobj.ErrUnsupported{Feature: "SetThreadDpiAwarenessContext"}
	a = NewAdapter(debugLog(&buf), oneWindow(7, 800, 600), withShooter(shoot))

	_, err = a.Window(context.Background(), 7)
	require.NoError(t, err)
	assert.Equal(t, 1, shoot.count("print"))
	assert.Zero(t, shoot.count("leaveDPI"))
	assert.NotContains(t, buf.String(), "DPI awareness could not be taken on")

	// A refusal: pictured in the process's awareness, and logged.
	buf.Reset()

	shoot = newFakeShooter(800, 600)
	shoot.enterErr = &valobj.ErrPlatform{Op: "taking on the window's DPI awareness", Code: 87}
	a = NewAdapter(debugLog(&buf), oneWindow(7, 800, 600), withShooter(shoot))

	_, err = a.Window(context.Background(), 7)
	require.NoError(t, err)
	assert.Equal(t, 1, shoot.count("print"))
	assert.Zero(t, shoot.count("leaveDPI"))
	assert.Contains(t, buf.String(), "DPI awareness could not be taken on")

	// An awareness that cannot be put back: the picture stands, the
	// failure is logged.
	buf.Reset()

	shoot = newFakeShooter(800, 600)
	shoot.leaveErr = &valobj.ErrPlatform{Op: "putting back the thread's DPI awareness", Code: 87}
	a = NewAdapter(debugLog(&buf), oneWindow(7, 800, 600), withShooter(shoot))

	_, err = a.Window(context.Background(), 7)
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "could not be put back")
}

func TestAWholeWindowShot(t *testing.T) {
	shoot := newFakeShooter(1200, 900)
	a := NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(shoot), WithClientOnly(false))

	shot, err := a.Shot(context.Background(), 7)
	require.NoError(t, err)
	assert.False(t, shot.ClientOnly)
	assert.Equal(t, 1216, shot.Frame.Width)
	assert.Equal(t, 939, shot.Frame.Height)
	assert.InDelta(t, 1.5, shot.Frame.Scale, 1e-9, "the scale is the client area's")
	assert.Equal(t, 1200, shot.ClientWidth)
	assert.Equal(t, 900, shot.ClientHeight)
	assert.Equal(t, []uint32{pwRenderFullContent}, shoot.flags)
	assert.Equal(t, 1, shoot.count("windowSize"))

	shoot = newFakeShooter(1200, 900)
	shoot.wholeErr = &valobj.ErrNoWindow{}
	a = NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(shoot), WithClientOnly(false))

	_, err = a.Shot(context.Background(), 7)

	var gone *valobj.ErrNoWindow
	require.ErrorAs(t, err, &gone)
	assert.Zero(t, shoot.count("print"))
}

func TestShotKeepsWhatTheSystemSaid(t *testing.T) {
	shoot := newFakeShooter(1200, 900)
	a := NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(shoot))

	shot, err := a.Shot(context.Background(), 7)
	require.NoError(t, err)
	assert.True(t, shot.ClientOnly)
	assert.InDelta(t, 800, shot.WindowWidth, 1e-9)
	assert.InDelta(t, 600, shot.WindowHeight, 1e-9)
	assert.Equal(t, 1200, shot.ClientWidth)
	assert.Equal(t, 900, shot.ClientHeight)
	assert.Equal(t, uint32(144), shot.WindowDPI)
	assert.Equal(t, uint32(144), shot.MonitorDPI)
	assert.GreaterOrEqual(t, shot.Capture, time.Duration(0))

	// A DPI the system cannot give is 0; the picture is taken anyway.
	var buf bytes.Buffer

	shoot = newFakeShooter(1200, 900)
	shoot.winDPIErr = &valobj.ErrUnsupported{Feature: "GetDpiForWindow"}
	shoot.monDPIErr = &valobj.ErrPlatform{Op: "reading the display's DPI", Code: 87}
	a = NewAdapter(debugLog(&buf), oneWindow(7, 800, 600), withShooter(shoot))

	shot, err = a.Shot(context.Background(), 7)
	require.NoError(t, err)
	assert.Zero(t, shot.WindowDPI)
	assert.Zero(t, shot.MonitorDPI)
	assert.NotContains(t, buf.String(), "the window DPI is not known")
	assert.Contains(t, buf.String(), "the display DPI is not known")
}

func TestAFailedPrintWindowIsAnError(t *testing.T) {
	failure := &valobj.ErrPlatform{Op: opCapture, Code: 5, Detail: "Access is denied."}

	shoot := newFakeShooter(800, 600)
	shoot.printErr = failure
	a := NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(shoot))

	_, err := a.Window(context.Background(), 7)

	var platform *valobj.ErrPlatform
	require.ErrorAs(t, err, &platform)
	assert.Same(t, failure, platform)
	assert.Equal(t, 1, shoot.count("leaveDPI"))

	// A black picture that PrintWindow said it drew is a picture: failure
	// is never read from the pixels.
	shoot = newFakeShooter(800, 600)
	shoot.pixel = [3]uint8{}
	a = NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(shoot))

	frame, err := a.Window(context.Background(), 7)
	require.NoError(t, err)
	assert.Equal(t, []uint8{0, 0, 0, 255}, frame.Pix[:4])
}

// TestAShotThatDoesNotAnswerTimesOut blocks the fake's PrintWindow: the
// wait gives up after the timeout, the next shot waits for the slot the
// first one still holds and gives up too without a second PrintWindow, and
// once the first answers the slot is free again. The blocked goroutine is
// let go before the test ends.
func TestAShotThatDoesNotAnswerTimesOut(t *testing.T) {
	shoot := newFakeShooter(800, 600)
	shoot.block = true

	const timeout = 50 * time.Millisecond

	a := NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(shoot), WithTimeout(timeout))

	release := letGo(t, a, shoot)
	t.Cleanup(release)

	var late *valobj.ErrTimeout

	_, err := a.Window(context.Background(), 7)
	require.ErrorAs(t, err, &late)
	assert.Equal(t, opCapture, late.Op)
	assert.Equal(t, timeout, late.After)

	<-shoot.printing

	_, err = a.Window(context.Background(), 7)
	require.ErrorAs(t, err, &late)
	assert.Equal(t, 1, shoot.count("print"), "no second shot while the first one runs")

	release()

	shoot.mu.Lock()
	shoot.block = false
	shoot.mu.Unlock()

	a.timeout = 5 * time.Second

	frame, err := a.Window(context.Background(), 7)
	require.NoError(t, err)
	assert.Equal(t, 800, frame.Width)
	assert.Equal(t, 2, shoot.count("print"))
	assert.Equal(t, 2, shoot.count("leaveDPI"), "the late shot put its awareness back too")
}

func TestAContextDeadlineSoonerThanTheTimeoutWins(t *testing.T) {
	shoot := newFakeShooter(800, 600)
	shoot.block = true

	a := NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(shoot), WithTimeout(time.Hour))
	t.Cleanup(letGo(t, a, shoot))

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := a.Window(ctx, 7)

	var late *valobj.ErrTimeout
	require.ErrorAs(t, err, &late)
	assert.LessOrEqual(t, late.After, 50*time.Millisecond)

	// A cancelled context ends the wait with its own error: here the
	// wait for the slot, which the first shot still holds.
	<-shoot.printing

	ctx, cancel = context.WithCancel(context.Background())
	stop := time.AfterFunc(20*time.Millisecond, cancel)
	defer stop.Stop()

	_, err = a.Window(ctx, 7)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, shoot.count("print"))
}

func TestCloseMayBeCalledTwice(t *testing.T) {
	a := NewAdapter(quiet(), oneWindow(7, 800, 600), withShooter(newFakeShooter(800, 600)))

	require.NoError(t, a.Close())
	require.NoError(t, a.Close())

	_, err := a.Window(context.Background(), 7)
	require.NoError(t, err)
}
