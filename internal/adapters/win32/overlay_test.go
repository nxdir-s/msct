package win32

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// move is one SetWindowPos the fake was asked for.
type move struct {
	h     uintptr
	after uintptr
	at    point
	flags uint32
}

// box is one message box the fake showed.
type box struct {
	title  string
	text   string
	flags  uint32
	millis uint32
	timed  bool
}

const (
	// wsExTransparent and wsExLayered are WS_EX_TRANSPARENT and
	// WS_EX_LAYERED, Ebitengine's click passthrough, which the adapter
	// must leave alone.
	wsExTransparent uint32 = 0x00000020
	wsExLayered     uint32 = 0x00080000
)

func (d *fakeDesktop) identity(h uintptr) (windowIdentity, error) {
	if err, ok := d.identErr[h]; ok {
		return windowIdentity{}, err
	}

	f, ok := d.facts[h]
	if !ok || d.dead[h] {
		return windowIdentity{}, &valobj.ErrNoWindow{}
	}

	return windowIdentity{pid: f.pid, class: f.class, title: f.title}, nil
}

func (d *fakeDesktop) alive(h uintptr) bool {
	_, ok := d.facts[h]

	return ok && !d.dead[h]
}

func (d *fakeDesktop) exStyle(h uintptr) (uint32, error) {
	f, ok := d.facts[h]
	if !ok {
		return 0, &valobj.ErrNoWindow{}
	}

	return f.exStyle, nil
}

func (d *fakeDesktop) setExStyle(h uintptr, style uint32) error {
	f, ok := d.facts[h]
	if !ok {
		return &valobj.ErrNoWindow{}
	}

	d.styles = append(d.styles, style)
	f.exStyle = style
	d.facts[h] = f

	return nil
}

func (d *fakeDesktop) windowRect(h uintptr) (rect, error) {
	f, ok := d.facts[h]
	if !ok {
		return rect{}, &valobj.ErrNoWindow{}
	}

	return f.outer, nil
}

// setWindowPos notes the call and, unless it is not to move, puts the
// window at (x, y) plus the next drift, keeping its size.
func (d *fakeDesktop) setWindowPos(h, after uintptr, x, y int32, flags uint32) error {
	d.moves = append(d.moves, move{h: h, after: after, at: point{X: x, Y: y}, flags: flags})

	if d.moveErr != nil {
		return d.moveErr
	}

	f, ok := d.facts[h]
	if !ok {
		return &valobj.ErrNoWindow{}
	}

	if flags&swpNoMove != 0 {
		return nil
	}

	if len(d.drift) != 0 {
		x, y = x+d.drift[0].X, y+d.drift[0].Y
		d.drift = d.drift[1:]
	}

	w, h2 := f.outer.width(), f.outer.height()
	f.outer = rect{Left: x, Top: y, Right: x + w, Bottom: y + h2}
	d.facts[h] = f

	return nil
}

func (d *fakeDesktop) openClipboard(owner uintptr) error {
	d.opens = append(d.opens, owner)

	if len(d.openErrs) != 0 {
		err := d.openErrs[0]
		d.openErrs = d.openErrs[1:]

		return err
	}

	return nil
}

func (d *fakeDesktop) closeClipboard() error {
	d.closes++

	return d.closeErr
}

func (d *fakeDesktop) emptyClipboard() error {
	if d.emptyErr != nil {
		return d.emptyErr
	}

	d.board = nil

	return nil
}

func (d *fakeDesktop) allocText(text []uint16) (uintptr, error) {
	if d.allocErr != nil {
		return 0, d.allocErr
	}

	block := uintptr(0x1000 + len(d.blocks))
	d.blocks[block] = append([]uint16(nil), text...)

	return block, nil
}

func (d *fakeDesktop) setClipboardText(block uintptr) error {
	if d.setDataErr != nil {
		return d.setDataErr
	}

	d.board = d.blocks[block]

	return nil
}

func (d *fakeDesktop) freeBlock(block uintptr) error {
	d.freed = append(d.freed, block)

	return d.freeErr
}

func (d *fakeDesktop) explore(path string) error {
	d.explored = append(d.explored, path)

	return d.exploreErr
}

func (d *fakeDesktop) hasTimedMessageBox() bool {
	return d.timed
}

func (d *fakeDesktop) timedMessageBox(title, text string, flags, millis uint32) error {
	d.boxes = append(d.boxes, box{title: title, text: text, flags: flags, millis: millis, timed: true})

	return nil
}

func (d *fakeDesktop) messageBox(title, text string, flags uint32) error {
	d.boxes = append(d.boxes, box{title: title, text: text, flags: flags})

	return nil
}

// withPause sets how long SetText waits between two tries.
func withPause(pause time.Duration) Option {
	return func(a *Adapter) {
		a.pause = pause
	}
}

const (
	// ownPID is the process the tests take for msct's own.
	ownPID int32 = 77
	// overlayH is the overlay window in withOverlay's desktop.
	overlayH uintptr = 0x70
)

// withOverlay is a desktop with msct's overlay window, hidden, at (300, 150)
// pixels and 600x90 in size, behind GLFW's message window and among other
// windows: a GLFW30 window of another process, and a window of msct's own
// of another class.
func withOverlay() *fakeDesktop {
	d := newFakeDesktop()
	d.hidden[0x50] = true
	d.hidden[overlayH] = true

	d.add(0x10, clientAt(9, glfwClass, "another GLFW program", rect{Right: 400, Bottom: 300}))
	d.add(0x20, clientAt(uint32(ownPID), "msct-other", "msct", rect{Right: 100, Bottom: 100}))
	d.add(0x50, clientAt(uint32(ownPID), glfwClass, glfwMessageTitle, rect{Right: 1, Bottom: 1}))

	f := clientAt(uint32(ownPID), glfwClass, "msct", rect{Left: 300, Top: 150, Right: 900, Bottom: 240})
	f.exStyle = wsExAppWindow | wsExTopmost | wsExTransparent | wsExLayered
	d.add(overlayH, f)

	return d
}

// overlayAdapter is an adapter over d that takes ownPID for msct's process.
func overlayAdapter(d *fakeDesktop, opts ...Option) *Adapter {
	return NewAdapter(quiet(), append([]Option{withDesktop(d), WithOwnPID(ownPID), withPause(0)}, opts...)...)
}

func TestAdapterIsThePorts(t *testing.T) {
	adapter := NewAdapter(quiet(), withDesktop(newFakeDesktop()))

	var (
		windows   ports.Windows       = adapter
		window    ports.OverlayWindow = adapter
		clipboard ports.Clipboard     = adapter
		opener    ports.Opener        = adapter
	)

	assert.NotNil(t, windows)
	assert.NotNil(t, window)
	assert.NotNil(t, clipboard)
	assert.NotNil(t, opener)
}

// The overlay is msct's own GLFW30 window, hidden or not, and never GLFW's
// message window or another program's GLFW window.
func TestTheOverlayWindowIsOwnHiddenGLFWWindow(t *testing.T) {
	d := withOverlay()

	require.NoError(t, overlayAdapter(d).Raise(26))
	require.Len(t, d.moves, 1)
	assert.Equal(t, overlayH, d.moves[0].h)
}

func TestWithOverlayClassChoosesTheClass(t *testing.T) {
	d := withOverlay()

	require.NoError(t, overlayAdapter(d, WithOverlayClass("msct-other")).Raise(0))
	require.Len(t, d.moves, 1)
	assert.Equal(t, uintptr(0x20), d.moves[0].h)
}

// The window is looked for once, and again only when it is gone.
func TestTheOverlayWindowIsRememberedWhileItIsAWindow(t *testing.T) {
	d := withOverlay()
	adapter := overlayAdapter(d)

	require.NoError(t, adapter.Raise(0))
	require.NoError(t, adapter.Raise(0))
	_, err := adapter.TopLeft()
	require.NoError(t, err)
	assert.Equal(t, 1, d.listCalls, "found once")

	// The window closed, and another came.
	d.dead[overlayH] = true
	f := clientAt(uint32(ownPID), glfwClass, "msct", rect{Right: 600, Bottom: 90})
	d.add(0x80, f)

	require.NoError(t, adapter.Raise(0))
	assert.Equal(t, 2, d.listCalls)
	assert.Equal(t, uintptr(0x80), d.moves[len(d.moves)-1].h)
}

// A window that cannot be asked about is passed over, and logged unless it
// is gone.
func TestTheSearchPassesOverAWindowItCannotAsk(t *testing.T) {
	d := withOverlay()
	d.identErr[0x10] = &valobj.ErrPlatform{Op: "reading the window's class", Code: errAccessDenied}
	d.identErr[0x20] = &valobj.ErrNoWindow{}

	var log bytes.Buffer

	adapter := NewAdapter(debugLog(&log), withDesktop(d), WithOwnPID(ownPID))

	require.NoError(t, adapter.Raise(0))
	assert.Contains(t, log.String(), "passed over")
	assert.Equal(t, 1, bytes.Count(log.Bytes(), []byte("passed over")), "a window that is gone is not logged")
}

func TestEveryWindowCallWantsTheWindow(t *testing.T) {
	d := newFakeDesktop()
	d.add(0x50, clientAt(uint32(ownPID), glfwClass, glfwMessageTitle, rect{Right: 1, Bottom: 1}))

	adapter := overlayAdapter(d)

	var none *ErrNoOverlayWindow

	require.ErrorAs(t, adapter.Raise(0), &none)
	require.ErrorAs(t, adapter.Place(valobj.PointF{X: 10, Y: 10}), &none)
	require.ErrorAs(t, adapter.SetActivation(true), &none)

	_, err := adapter.TopLeft()
	require.ErrorAs(t, err, &none)
	assert.Empty(t, d.moves)
	assert.Empty(t, d.styles)
}

func TestWindowCallsFailWhenTheListDoes(t *testing.T) {
	d := withOverlay()
	d.listErr = &valobj.ErrPlatform{Op: "listing the windows", Code: 5}

	var platform *valobj.ErrPlatform
	assert.ErrorAs(t, overlayAdapter(d).Raise(0), &platform)
}

// Raise puts the window on the topmost band without moving, sizing or
// activating it, whatever the game's layer.
func TestRaiseIsTopmostWithoutMovingOrActivating(t *testing.T) {
	d := withOverlay()
	adapter := overlayAdapter(d)

	require.NoError(t, adapter.Raise(26))
	require.NoError(t, adapter.Raise(0))
	require.Len(t, d.moves, 2)

	for i := range d.moves {
		m := &d.moves[i]
		assert.Equal(t, ^uintptr(0), m.after, "HWND_TOPMOST is -1")
		assert.Equal(t, swpNoMove|swpNoSize|swpNoActivate, m.flags)
	}

	assert.Equal(t, rect{Left: 300, Top: 150, Right: 900, Bottom: 240}, d.facts[overlayH].outer, "not moved")
}

// Place turns points into pixels on the display (150% here), moves the
// window without sizing it, changing its z-order or activating it, and
// reads where it landed.
func TestPlaceMovesTheWindowToThePixel(t *testing.T) {
	d := withOverlay()

	require.NoError(t, overlayAdapter(d).Place(valobj.PointF{X: 100, Y: 40}))
	require.Len(t, d.moves, 1, "it landed where it was put")

	m := &d.moves[0]
	assert.Equal(t, point{X: 150, Y: 60}, m.at)
	assert.Equal(t, uintptr(0), m.after)
	assert.Equal(t, swpNoSize|swpNoZOrder|swpNoActivate, m.flags)
	assert.Equal(t, rect{Left: 150, Top: 60, Right: 750, Bottom: 150}, d.facts[overlayH].outer, "the size is kept")
}

// A window that landed elsewhere is put down once more.
func TestPlaceTriesOnceMoreWhenTheWindowLandedElsewhere(t *testing.T) {
	d := withOverlay()
	d.drift = []point{{X: 12, Y: -4}}

	require.NoError(t, overlayAdapter(d).Place(valobj.PointF{X: 100, Y: 40}))
	require.Len(t, d.moves, 2)
	assert.Equal(t, d.moves[0].at, d.moves[1].at)
	assert.Equal(t, int32(150), d.facts[overlayH].outer.Left)
}

// Twice elsewhere: the window is left there, and that is logged.
func TestPlaceGivesUpAfterTheSecondTry(t *testing.T) {
	d := withOverlay()
	d.drift = []point{{X: 12}, {X: 12}, {X: 12}}

	var log bytes.Buffer

	adapter := NewAdapter(debugLog(&log), withDesktop(d), WithOwnPID(ownPID))

	require.NoError(t, adapter.Place(valobj.PointF{X: 100, Y: 40}))
	assert.Len(t, d.moves, placeTries)
	assert.Contains(t, log.String(), "landed elsewhere")
}

func TestPlaceFailsWhenTheMoveDoes(t *testing.T) {
	d := withOverlay()
	d.moveErr = &valobj.ErrPlatform{Op: "moving the window", Code: 5}

	var platform *valobj.ErrPlatform
	assert.ErrorAs(t, overlayAdapter(d).Place(valobj.PointF{X: 1, Y: 1}), &platform)
	assert.Len(t, d.moves, 1, "a failed move is not tried again")
}

// TopLeft is the window's corner in points: Place's way back.
func TestTopLeftIsTheCornerInPoints(t *testing.T) {
	d := withOverlay()
	adapter := overlayAdapter(d)

	at, err := adapter.TopLeft()
	require.NoError(t, err)
	assert.InDelta(t, 200, at.X, 1e-9)
	assert.InDelta(t, 100, at.Y, 1e-9)

	require.NoError(t, adapter.Place(valobj.PointF{X: 640, Y: 360}))

	at, err = adapter.TopLeft()
	require.NoError(t, err)
	assert.InDelta(t, 640, at.X, 1e-9)
	assert.InDelta(t, 360, at.Y, 1e-9)
}

// The tool window style keeps the window off the taskbar; every other bit,
// Ebitengine's click passthrough among them, is kept.
func TestSetActivationKeepsTheOtherStyleBits(t *testing.T) {
	d := withOverlay()
	adapter := overlayAdapter(d)

	require.NoError(t, adapter.SetActivation(true))
	assert.Equal(t, wsExToolWindow|wsExTopmost|wsExTransparent|wsExLayered, d.facts[overlayH].exStyle)

	require.NoError(t, adapter.SetActivation(true))
	assert.Len(t, d.styles, 1, "a style that is already right is not set again")

	require.NoError(t, adapter.SetActivation(false))
	assert.Equal(t, wsExAppWindow|wsExTopmost|wsExTransparent|wsExLayered, d.facts[overlayH].exStyle)
}

func TestActivationStyle(t *testing.T) {
	keep := wsExTopmost | wsExTransparent | wsExLayered

	assert.Equal(t, keep|wsExToolWindow, activationStyle(keep|wsExAppWindow, true))
	assert.Equal(t, keep|wsExToolWindow, activationStyle(keep|wsExToolWindow, true))
	assert.Equal(t, keep|wsExAppWindow, activationStyle(keep|wsExToolWindow, false))
	assert.Equal(t, keep|wsExAppWindow, activationStyle(keep, false))
	assert.Equal(t, wsExToolWindow, activationStyle(0, true))
}

// SetText opens the clipboard for the overlay window, empties it, hands it
// the text in UTF-16 with its ending zero, and closes it.
func TestSetTextPutsUTF16OnTheClipboard(t *testing.T) {
	d := withOverlay()
	line := "Oct 8th, 2026 - Rocky Road II - ≈3,210mesos/hr - 😀"

	require.NoError(t, overlayAdapter(d).SetText(context.Background(), line))

	assert.Equal(t, []uintptr{overlayH}, d.opens)
	assert.Equal(t, 1, d.closes)
	assert.Equal(t, clipboardText(line), d.board)
	assert.Equal(t, uint16(0), d.board[len(d.board)-1])
	assert.Empty(t, d.freed, "the clipboard owns the block")
}

func TestClipboardText(t *testing.T) {
	assert.Equal(t, []uint16{'a', 'b', 0}, clipboardText("ab"))
	assert.Equal(t, []uint16{0}, clipboardText(""))
	assert.Equal(t, []uint16{0xD83D, 0xDE00, 0}, clipboardText("😀"), "a surrogate pair")
}

// Before the overlay exists the clipboard is opened for no window.
func TestSetTextBeforeTheWindowExists(t *testing.T) {
	d := newFakeDesktop()

	require.NoError(t, overlayAdapter(d).SetText(context.Background(), "x"))
	assert.Equal(t, []uintptr{0}, d.opens)
}

func TestSetTextRefusesAZeroByte(t *testing.T) {
	d := withOverlay()

	var bad *ErrBadText

	require.ErrorAs(t, overlayAdapter(d).SetText(context.Background(), "a\x00b"), &bad)
	assert.Empty(t, d.opens)

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	require.ErrorIs(t, overlayAdapter(d).SetText(cancelled, "never"), context.Canceled)
	assert.Empty(t, d.opens)
}

// A clipboard another program holds is tried again, up to ten times.
func TestSetTextTriesTheClipboardAgain(t *testing.T) {
	busy := func() error {
		return &valobj.ErrPlatform{Op: "opening the clipboard", Code: errAccessDenied}
	}

	d := withOverlay()
	d.openErrs = []error{busy(), busy(), busy()}

	require.NoError(t, overlayAdapter(d).SetText(context.Background(), "x"))
	assert.Len(t, d.opens, 4)
	assert.Equal(t, clipboardText("x"), d.board)

	d = withOverlay()
	for range clipboardTries + 1 {
		d.openErrs = append(d.openErrs, busy())
	}

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, overlayAdapter(d).SetText(context.Background(), "x"), &platform)
	assert.Len(t, d.opens, clipboardTries)
	assert.Zero(t, d.closes, "a clipboard that was never opened is not closed")
}

// Only a refusal is tried again.
func TestSetTextDoesNotRetryWhatIsNotARefusal(t *testing.T) {
	d := withOverlay()
	d.openErrs = []error{&valobj.ErrUnsupported{Feature: "clipboard"}}

	var unsupported *valobj.ErrUnsupported

	require.ErrorAs(t, overlayAdapter(d).SetText(context.Background(), "x"), &unsupported)
	assert.Len(t, d.opens, 1)
}

// The wait between two tries ends with the context.
func TestSetTextStopsWaitingWhenTheContextEnds(t *testing.T) {
	d := withOverlay()
	d.openErrs = []error{&valobj.ErrPlatform{Op: "opening the clipboard", Code: errAccessDenied}}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	err := overlayAdapter(d, withPause(time.Hour)).SetText(ctx, "x")
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Len(t, d.opens, 1)
}

// A block the clipboard did not take is freed, and the clipboard is closed
// all the same.
func TestSetTextFreesTheBlockTheClipboardDidNotTake(t *testing.T) {
	d := withOverlay()
	d.setDataErr = &valobj.ErrPlatform{Op: "handing the text to the clipboard", Code: 1418}

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, overlayAdapter(d).SetText(context.Background(), "x"), &platform)
	assert.Equal(t, 1418, platform.Code)
	require.Len(t, d.blocks, 1)
	assert.Len(t, d.freed, 1)
	assert.Equal(t, 1, d.closes)

	// A free that fails too is logged; the first error is the answer.
	d = withOverlay()
	d.setDataErr = &valobj.ErrPlatform{Op: "handing the text to the clipboard", Code: 1418}
	d.freeErr = &valobj.ErrPlatform{Op: "freeing the clipboard's memory", Code: 6}

	var log bytes.Buffer

	err := NewAdapter(debugLog(&log), withDesktop(d), WithOwnPID(ownPID)).SetText(context.Background(), "x")
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, 1418, platform.Code)
	assert.Contains(t, log.String(), "freeing the clipboard's memory failed")
}

// What fails before the block is made leaves nothing to free; the clipboard
// is closed.
func TestSetTextClosesTheClipboardAfterAFailure(t *testing.T) {
	empty := withOverlay()
	empty.emptyErr = &valobj.ErrPlatform{Op: "emptying the clipboard", Code: 1418}

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, overlayAdapter(empty).SetText(context.Background(), "x"), &platform)
	assert.Empty(t, empty.blocks)
	assert.Equal(t, 1, empty.closes)

	alloc := withOverlay()
	alloc.allocErr = &valobj.ErrPlatform{Op: "allocating the clipboard's memory", Code: 8}

	require.ErrorAs(t, overlayAdapter(alloc).SetText(context.Background(), "x"), &platform)
	assert.Equal(t, 8, platform.Code)
	assert.Empty(t, alloc.freed)
	assert.Equal(t, 1, alloc.closes)
}

// A close that fails is the error when nothing else failed, and is logged
// when something did.
func TestSetTextCloseErrors(t *testing.T) {
	d := withOverlay()
	d.closeErr = &valobj.ErrPlatform{Op: "closing the clipboard", Code: 1418}

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, overlayAdapter(d).SetText(context.Background(), "x"), &platform)
	assert.Equal(t, "closing the clipboard", platform.Op)

	d = withOverlay()
	d.closeErr = &valobj.ErrPlatform{Op: "closing the clipboard", Code: 1418}
	d.emptyErr = &valobj.ErrPlatform{Op: "emptying the clipboard", Code: 5}

	var log bytes.Buffer

	err := NewAdapter(debugLog(&log), withDesktop(d), WithOwnPID(ownPID)).SetText(context.Background(), "x")
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, "emptying the clipboard", platform.Op)
	assert.Contains(t, log.String(), "closing the clipboard failed")
}

// What is not a folder is refused before Explorer is asked.
func TestOpenRefusesWhatIsNotAFolder(t *testing.T) {
	d := newFakeDesktop()
	adapter := NewAdapter(quiet(), withDesktop(d))
	ctx := context.Background()
	dir := t.TempDir()

	var none *ErrNoFolder

	err := adapter.Open(ctx, filepath.Join(dir, "missing"))
	require.ErrorAs(t, err, &none)
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.Contains(t, err.Error(), "missing")

	file := filepath.Join(dir, "a-file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	err = adapter.Open(ctx, file)
	require.ErrorAs(t, err, &none)
	assert.Contains(t, err.Error(), "is not a folder")

	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	require.ErrorIs(t, adapter.Open(cancelled, dir), context.Canceled)
	assert.Empty(t, d.explored)
}

func TestOpenExploresAFolder(t *testing.T) {
	d := newFakeDesktop()
	dir := t.TempDir()

	require.NoError(t, NewAdapter(quiet(), withDesktop(d)).Open(context.Background(), dir))
	assert.Equal(t, []string{dir}, d.explored)

	d.exploreErr = &valobj.ErrPlatform{Op: "opening the folder", Code: 2}

	var platform *valobj.ErrPlatform
	assert.ErrorAs(t, NewAdapter(quiet(), withDesktop(d)).Open(context.Background(), dir), &platform)
}

// The alert closes by itself where user32 can, and waits for the user where
// it cannot.
func TestAlertIsTimedWhereItCanBe(t *testing.T) {
	d := newFakeDesktop()
	d.timed = true
	adapter := NewAdapter(quiet(), withDesktop(d))

	require.NoError(t, adapter.Alert("msct", "msct is running already.", 30*time.Second))
	require.Len(t, d.boxes, 1)
	assert.Equal(t, box{title: "msct", text: "msct is running already.", flags: mbIconWarning | mbSetForeground | mbTopmost,
		millis: 30000, timed: true}, d.boxes[0])

	d.timed = false

	require.NoError(t, adapter.Alert("msct", "again", time.Second))
	require.Len(t, d.boxes, 2)
	assert.False(t, d.boxes[1].timed)
	assert.Equal(t, mbIconWarning|mbSetForeground|mbTopmost, d.boxes[1].flags)

	var bad *ErrBadText

	require.ErrorAs(t, adapter.Alert("a\x00", "b", time.Second), &bad)
	require.ErrorAs(t, adapter.Alert("a", "b\x00", time.Second), &bad)
	assert.Len(t, d.boxes, 2)
}

func TestMillis(t *testing.T) {
	assert.Equal(t, uint32(1), millis(0))
	assert.Equal(t, uint32(1), millis(-time.Second))
	assert.Equal(t, uint32(1), millis(time.Microsecond))
	assert.Equal(t, uint32(1500), millis(1500*time.Millisecond))
	assert.Equal(t, uint32(0xFFFFFFFF), millis(2000*time.Hour))
}
