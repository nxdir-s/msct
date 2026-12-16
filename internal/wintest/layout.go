package wintest

import (
	"errors"
	"syscall"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// Spec is the window New makes.
type Spec struct {
	// Title is the window's title.
	Title string
	// X and Y are the window's top-left corner, and Width and Height its
	// size, in screen pixels. The window has no frame, so this is also its
	// client area.
	X      int
	Y      int
	Width  int
	Height int
	// Color is the colour it is filled with, as a COLORREF: 0x00BBGGRR.
	Color uint32
	// Topmost makes it an "always on top" window (WS_EX_TOPMOST).
	Topmost bool
}

// wndClassEx is a WNDCLASSEXW (RegisterClassExW).
type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

// msg is a MSG (GetMessageW).
type msg struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       point
	LPrivate uint32
}

// point is a POINT.
type point struct {
	X int32
	Y int32
}

const (
	// wsPopup is WS_POPUP: a window without a frame or a title bar.
	wsPopup uint32 = 0x80000000
	// wsExTopmost is WS_EX_TOPMOST.
	wsExTopmost uint32 = 0x00000008
	// wmClose is WM_CLOSE.
	wmClose uintptr = 0x0010
	// swShowNoActivate, swMinimize and swRestore are ShowWindow's
	// SW_SHOWNOACTIVATE, SW_MINIMIZE and SW_RESTORE.
	swShowNoActivate uintptr = 4
	swMinimize       uintptr = 6
	swRestore        uintptr = 9

	// waitFor is how long the window's thread is waited for.
	waitFor time.Duration = 5 * time.Second
)

// callErr is the error of a system call that answered r1, with err the
// error the call left (a syscall.Errno, which LazyProc.Call returns whatever
// happened). A non-zero r1 is success and gives nil; a zero one is
// *valobj.ErrPlatform with the system's code.
func callErr(op string, r1 uintptr, err error) error {
	if r1 != 0 {
		return nil
	}

	var errno syscall.Errno
	if !errors.As(err, &errno) || errno == 0 {
		return &valobj.ErrPlatform{Op: op}
	}

	return &valobj.ErrPlatform{Op: op, Code: int(errno), Detail: errno.Error()}
}

// withCleanup is err after a cleanup that answered cleanup: the cleanup's
// error when it is the only one, and both in a *valobj.ErrCleanup when
// there are two.
func withCleanup(err, cleanup error) error {
	switch {
	case cleanup == nil:
		return err
	case err == nil:
		return cleanup
	default:
		return &valobj.ErrCleanup{Err: err, Cleanup: cleanup}
	}
}
