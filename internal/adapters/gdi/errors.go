package gdi

import (
	"errors"
	"syscall"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// callErr is the error of a system call that answered r1, with err the
// error the call left: the syscall.Errno of its GetLastError, which
// LazyProc.Call returns whatever happened.
//
// A non-zero r1 is success and gives nil. A zero r1 is a failure: a window
// that is gone (ERROR_INVALID_WINDOW_HANDLE) is *valobj.ErrNoWindow, and
// anything else *valobj.ErrPlatform with the code and the system's
// description. A caller whose call can answer zero on success, or answers
// failure some other way, decides for itself whether it failed and passes 0
// when it did.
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
