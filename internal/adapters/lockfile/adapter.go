// Package lockfile keeps msct to one copy per data directory: a lock on the
// file msct.lock in it, taken at start and let go at the end. Two copies
// over one data directory would each keep their own log and settings in
// the same database. The lock is a file of the data directory, not a
// temporary one, so that two data directories may each have a copy.
//
// The lock is the operating system's (flock on Unix, LockFileEx on Windows),
// not the file: the system lets go of it when the process ends however it
// ends, so a lock left by a copy that crashed or was killed is simply taken
// by the next one. The file only says which process holds the lock, for the
// message the second copy gives. It is never removed, because a copy that
// opened it just before it was removed could then lock a file nobody else
// sees.
//
// It has three sides: lock_unix.go (flock), lock_windows.go (LockFileEx on
// one byte far past the content, so that the process id stays readable),
// and lock_other.go, which answers *valobj.ErrUnsupported.
package lockfile

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// FileName is the lock file's name in the data directory.
const FileName string = "msct.lock"

// fileMode keeps the lock file to its owner, as the data directory is.
const fileMode os.FileMode = 0o600

// ErrRunning is another copy of msct holding the lock.
type ErrRunning struct {
	// PID is the other copy's process, 0 when the file does not say.
	PID int
	// Path is the lock file.
	Path string
}

func (e *ErrRunning) Error() string {
	if e.PID == 0 {
		return "msct is already running for this data folder (" + e.Path + ")"
	}

	return "msct is already running for this data folder (process " + strconv.Itoa(e.PID) + ", " + e.Path + ")"
}

// ErrLock is a lock file that could not be opened, locked, written,
// cleared, unlocked or closed.
type ErrLock struct {
	Op   string
	Path string
	Err  error
}

func (e *ErrLock) Error() string {
	return e.Op + " " + e.Path + ": " + e.Err.Error()
}

func (e *ErrLock) Unwrap() error {
	return e.Err
}

// Adapter is the lock on one data directory.
type Adapter struct {
	logger *slog.Logger
	path   string
	pid    int

	file *os.File
}

// Option sets one optional part of an Adapter.
type Option func(a *Adapter)

// WithPID sets the process id written into the lock file. The default is
// this process's.
func WithPID(pid int) Option {
	return func(a *Adapter) {
		a.pid = pid
	}
}

// NewAdapter returns the lock on dir, not yet taken.
func NewAdapter(logger *slog.Logger, dir string, opts ...Option) *Adapter {
	a := &Adapter{logger: logger, path: filepath.Join(dir, FileName), pid: os.Getpid()}

	for i := range opts {
		opts[i](a)
	}

	return a
}

// Path is the lock file.
func (a *Adapter) Path() string {
	return a.path
}

// Acquire takes the lock. It answers *ErrRunning when another copy holds
// it, and *ErrLock when the file cannot be used. Taking a lock already
// held by this Adapter does nothing.
func (a *Adapter) Acquire() error {
	if a.file != nil {
		return nil
	}

	file, err := os.OpenFile(a.path, os.O_RDWR|os.O_CREATE, fileMode)
	if err != nil {
		return &ErrLock{Op: "open", Path: a.path, Err: err}
	}

	held, err := lock(file)
	if err != nil {
		a.close(file)

		return &ErrLock{Op: "lock", Path: a.path, Err: err}
	}

	if held {
		pid := readPID(file)
		a.close(file)

		return &ErrRunning{PID: pid, Path: a.path}
	}

	if err := writePID(file, a.pid); err != nil {
		if unlockErr := unlock(file); unlockErr != nil {
			a.cleanupFailed("unlock", unlockErr)
		}

		a.close(file)

		return &ErrLock{Op: "write", Path: a.path, Err: err}
	}

	a.file = file

	return nil
}

// Release lets the lock go. It is safe to call when the lock is not held.
func (a *Adapter) Release() error {
	if a.file == nil {
		return nil
	}

	file := a.file
	a.file = nil

	// The process id is taken out, so the file no longer names a copy. A
	// file that still names one does not keep the lock from being let go:
	// it is the error only when nothing after it fails.
	var cleared error
	if err := file.Truncate(0); err != nil {
		cleared = &ErrLock{Op: "clear", Path: a.path, Err: err}
	}

	if err := unlock(file); err != nil {
		if cleared != nil {
			a.cleanupFailed("clear", cleared)
		}

		a.close(file)

		return &ErrLock{Op: "unlock", Path: a.path, Err: err}
	}

	if err := file.Close(); err != nil {
		if cleared != nil {
			a.cleanupFailed("clear", cleared)
		}

		return &ErrLock{Op: "close", Path: a.path, Err: err}
	}

	return cleared
}

// close closes the lock file after another failure, which is the error;
// a close that fails too is logged.
func (a *Adapter) close(file *os.File) {
	if err := file.Close(); err != nil {
		a.cleanupFailed("close", err)
	}
}

// cleanupFailed logs a cleanup of the lock file that failed after another
// failure, which is the error returned.
func (a *Adapter) cleanupFailed(op string, err error) {
	a.logger.Warn("the lock file's cleanup failed", slog.String("op", op), slog.String("path", a.path), slog.String("error", err.Error()))
}

// readPID is the process id in the file, 0 when there is none.
func readPID(file *os.File) int {
	buf := make([]byte, 32)

	// A file shorter than buf ends the read with io.EOF.
	n, err := file.ReadAt(buf, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(buf[:n])))
	if err != nil || pid < 0 {
		return 0
	}

	return pid
}

// writePID puts pid in the file in place of what it held.
func writePID(file *os.File, pid int) error {
	if err := file.Truncate(0); err != nil {
		return err
	}

	_, err := file.WriteAt([]byte(strconv.Itoa(pid)+"\n"), 0)

	return err
}
