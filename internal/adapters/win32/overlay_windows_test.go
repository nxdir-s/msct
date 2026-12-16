//go:build windows

package win32

import (
	"context"
	"os"
	"testing"
	"time"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/wintest"
)

// envClipboard, envOpen and envAlert opt in to the tests that touch the
// desktop of whoever runs them: the real clipboard (its text is put back
// afterwards, but anything else on it, such as a picture, is lost), an
// Explorer window, and a message box that closes by itself.
const (
	envClipboard string = "MSCT_TEST_CLIPBOARD"
	envOpen      string = "MSCT_TEST_OPEN"
	envAlert     string = "MSCT_TEST_ALERT"
)

// TestTheOverlayCallsOnATestWindow takes a real test window for the overlay
// (by its class) and places it, reads its place back, raises it and keeps
// it off the taskbar and puts it back.
func TestTheOverlayCallsOnATestWindow(t *testing.T) {
	ctx := context.Background()
	probe := NewAdapter(quiet())

	win := openWindow(t, wintest.Spec{Title: "msct win32 overlay", X: 140, Y: 120, Width: 300, Height: 120, Color: 0x00669933})

	details, err := probe.Describe(ctx, win.ID())
	require.NoError(t, err)

	adapter := NewAdapter(quiet(), WithOverlayClass(details.Class))

	start, err := adapter.TopLeft()
	require.NoError(t, err)

	target := valobj.PointF{X: start.X + 40, Y: start.Y + 30}
	require.NoError(t, adapter.Place(target))

	at, err := adapter.TopLeft()
	require.NoError(t, err)
	assert.InDelta(t, target.X, at.X, 1)
	assert.InDelta(t, target.Y, at.Y, 1)

	require.NoError(t, adapter.Raise(26))

	w, err := adapter.Bounds(ctx, win.ID())
	require.NoError(t, err)
	assert.Equal(t, valobj.LayerTopmost, w.Layer)

	require.NoError(t, adapter.SetActivation(true))

	style, err := adapter.desk.exStyle(win.Handle())
	require.NoError(t, err)
	assert.NotZero(t, style&wsExToolWindow)
	assert.Zero(t, style&wsExAppWindow)
	assert.NotZero(t, style&wsExTopmost, "the other bits are kept")

	require.NoError(t, adapter.SetActivation(false))

	style, err = adapter.desk.exStyle(win.Handle())
	require.NoError(t, err)
	assert.Zero(t, style&wsExToolWindow)
	assert.NotZero(t, style&wsExAppWindow)
}

// TestNoOverlayWindowInATestProcess: a test process has no GLFW window.
func TestNoOverlayWindowInATestProcess(t *testing.T) {
	_, err := NewAdapter(quiet()).TopLeft()

	var none *ErrNoOverlayWindow
	assert.ErrorAs(t, err, &none)
}

// clipboardProcs is what the test reads the clipboard with.
type clipboardProcs struct {
	open    *windows.LazyProc
	close   *windows.LazyProc
	get     *windows.LazyProc
	lock    *windows.LazyProc
	unlock  *windows.LazyProc
	size    *windows.LazyProc
	move    *windows.LazyProc
	isThere *windows.LazyProc
}

func newClipboardProcs() *clipboardProcs {
	user32 := windows.NewLazySystemDLL("user32.dll")
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")

	return &clipboardProcs{
		open:    user32.NewProc("OpenClipboard"),
		close:   user32.NewProc("CloseClipboard"),
		get:     user32.NewProc("GetClipboardData"),
		lock:    kernel32.NewProc("GlobalLock"),
		unlock:  kernel32.NewProc("GlobalUnlock"),
		size:    kernel32.NewProc("GlobalSize"),
		move:    kernel32.NewProc("RtlMoveMemory"),
		isThere: user32.NewProc("IsClipboardFormatAvailable"),
	}
}

// text is the text on the clipboard, false when it holds none. The memory
// is copied out with RtlMoveMemory, so no address becomes a Go pointer.
func (p *clipboardProcs) text(t *testing.T) (string, bool) {
	t.Helper()

	r1, _, e := p.open.Call(0)
	require.NoError(t, callErr("opening the clipboard", r1, e))

	defer func() {
		r1, _, e := p.close.Call()
		assert.NoError(t, callErr("closing the clipboard", r1, e))
	}()

	if r1, _, _ := p.isThere.Call(cfUnicodeText); r1 == 0 {
		return "", false
	}

	block, _, e := p.get.Call(cfUnicodeText)
	require.NoError(t, callErr("reading the clipboard", block, e))

	size, _, e := p.size.Call(block)
	require.NoError(t, callErr("sizing the clipboard's memory", size, e))
	require.GreaterOrEqual(t, size, uintptr(2), "at least the ending zero")

	at, _, e := p.lock.Call(block)
	require.NoError(t, callErr("locking the clipboard's memory", at, e))

	units := make([]uint16, size/2)
	// RtlMoveMemory has no answer to give.
	_, _, _ = p.move.Call(uintptr(unsafe.Pointer(&units[0])), at, uintptr(len(units))*2)

	// GlobalUnlock answers zero once the block is unlocked, with no error
	// code set.
	r1, _, e = p.unlock.Call(block)
	if r1 == 0 {
		assert.Zero(t, errnoOf(e), "unlocking the clipboard's memory")
	}

	return windows.UTF16ToString(units), true
}

// The real clipboard, only when asked for: MSCT_TEST_CLIPBOARD=1. The text
// that was on it is put back.
func TestSetTextOnTheClipboard(t *testing.T) {
	if os.Getenv(envClipboard) != "1" {
		t.Skip("touches the clipboard; set " + envClipboard + "=1 to run it")
	}

	ctx := context.Background()
	adapter := NewAdapter(quiet())
	procs := newClipboardProcs()

	before, had := procs.text(t)

	defer func() {
		if had {
			assert.NoError(t, adapter.SetText(ctx, before))
		}
	}()

	line := "Oct 8th, 2026 - Rocky Road II - Lv 27 - Bandit - Solo - 15,429exp/hr - ≈3,210mesos/hr - 25 min"
	require.NoError(t, adapter.SetText(ctx, line))

	got, has := procs.text(t)
	require.True(t, has)
	assert.Equal(t, line, got)
}

// A real Explorer window, only when asked for: MSCT_TEST_OPEN=1.
func TestOpenShowsAFolder(t *testing.T) {
	if os.Getenv(envOpen) != "1" {
		t.Skip("opens an Explorer window; set " + envOpen + "=1 to run it")
	}

	require.NoError(t, NewAdapter(quiet()).Open(context.Background(), t.TempDir()))
}

// A real message box that closes by itself, only when asked for:
// MSCT_TEST_ALERT=1.
func TestAlertClosesByItself(t *testing.T) {
	if os.Getenv(envAlert) != "1" {
		t.Skip("shows a message box; set " + envAlert + "=1 to run it")
	}

	began := time.Now()

	require.NoError(t, NewAdapter(quiet()).Alert("msct test", "This closes by itself in two seconds.", 2*time.Second))
	assert.Less(t, time.Since(began), time.Minute)
}
