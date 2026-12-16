package win32

import (
	"errors"
	"syscall"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// callErr is the error of a system call that answered r1, with err the
// error the call left: the syscall.Errno of its GetLastError, which
// LazyProc.Call returns whatever happened, or the error a
// golang.org/x/sys/windows function returned.
//
// A non-zero r1 is success and gives nil. A zero r1 is a failure: a window
// that is gone (ERROR_INVALID_WINDOW_HANDLE) is *valobj.ErrNoWindow, and
// anything else *valobj.ErrPlatform with the code and the system's
// description. A caller whose call can answer zero on success decides for
// itself whether it failed (errnoOf), and passes 0 when it did.
func callErr(op string, r1 uintptr, err error) error {
	if r1 != 0 {
		return nil
	}

	code := errnoOf(err)

	if code == errInvalidWindowHandle {
		return &valobj.ErrNoWindow{}
	}

	detail := ""

	var errno syscall.Errno

	switch {
	case err == nil:
	case !errors.As(err, &errno):
		detail = err.Error()
	case code != 0:
		detail = err.Error()
	}

	return &valobj.ErrPlatform{Op: op, Code: code, Detail: detail}
}

// errnoOf is the system's error code in err, 0 when it holds none.
func errnoOf(err error) int {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return int(errno)
	}

	return 0
}

// ErrNoOverlayWindow is a window call (Raise, Place, TopLeft,
// SetActivation) made before this process has its overlay window: the
// top-level GLFW30 window that is not GLFW's message window.
type ErrNoOverlayWindow struct{}

func (e *ErrNoOverlayWindow) Error() string {
	return "the process has no overlay window yet"
}

// ErrNoFolder is Open asked for a path that is not a folder on this
// machine.
type ErrNoFolder struct {
	Path string
	// Err is why, or nil when the path is there but is a file.
	Err error
}

func (e *ErrNoFolder) Error() string {
	if e.Err != nil {
		return "no folder '" + e.Path + "': " + e.Err.Error()
	}

	return "'" + e.Path + "' is not a folder"
}

func (e *ErrNoFolder) Unwrap() error {
	return e.Err
}

// ErrBadText is text the clipboard or an alert cannot hold: it has a zero
// byte in it.
type ErrBadText struct{}

func (e *ErrBadText) Error() string {
	return "the text has a zero byte in it"
}
