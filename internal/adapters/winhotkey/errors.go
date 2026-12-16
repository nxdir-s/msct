package winhotkey

import (
	"errors"
	"syscall"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/hotkeys"
)

// callErr is the error of a system call that answered r1, with err the
// error the call left: the syscall.Errno of its GetLastError, which
// LazyProc.Call returns whatever happened.
//
// A non-zero r1 is success and gives nil. A zero r1 is a failure:
// ERROR_HOTKEY_ALREADY_REGISTERED is *hotkeys.ErrTaken for key (the hotkey
// as the settings write it, empty for a call that registers none), and
// anything else *valobj.ErrPlatform with the code and the system's
// description. A caller whose call answers failure some other way decides
// for itself whether it failed and passes 0 when it did.
func callErr(op, key string, r1 uintptr, err error) error {
	if r1 != 0 {
		return nil
	}

	var errno syscall.Errno
	if !errors.As(err, &errno) {
		detail := ""
		if err != nil {
			detail = err.Error()
		}

		return &valobj.ErrPlatform{Op: op, Detail: detail}
	}

	if int(errno) == errHotkeyAlreadyRegistered {
		return &hotkeys.ErrTaken{Key: key}
	}

	if errno == 0 {
		return &valobj.ErrPlatform{Op: op}
	}

	return &valobj.ErrPlatform{Op: op, Code: int(errno), Detail: errno.Error()}
}
