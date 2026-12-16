//go:build windows

package lockfile

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// The lock is on one byte far past anything the file holds: a Windows lock
// keeps other processes from reading the bytes it covers, and the second
// copy reads the process id at the start of the file.
const (
	lockOffsetLow  uint32 = 0
	lockOffsetHigh uint32 = 0x40000000
	lockLength     uint32 = 1
)

// lock takes the file's lock without waiting (LockFileEx, exclusive and
// failing at once). It is true when another open file holds it.
func lock(file *os.File) (bool, error) {
	err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0,
		lockLength, 0, lockRange())
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return true, nil
	}

	return false, err
}

func unlock(file *os.File) error {
	return windows.UnlockFileEx(windows.Handle(file.Fd()), 0, lockLength, 0, lockRange())
}

// lockRange is where the locked byte is.
func lockRange() *windows.Overlapped {
	return &windows.Overlapped{Offset: lockOffsetLow, OffsetHigh: lockOffsetHigh}
}
