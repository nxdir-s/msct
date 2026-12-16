package main

import (
	"errors"
	"os"
	"syscall"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The console. A Windows msct.exe is built as a GUI program, which Windows
// starts with no console: started from a terminal, its standard output and
// standard error go nowhere, and a -headless run would print nothing.
// useConsole (console_windows.go) points each stream that goes nowhere at
// the console of the terminal msct was started from, before run reads them.
// A stream redirected to a file or a pipe is left as it is, so
// `msct.exe -headless > looks.txt` still works. Everywhere else useConsole
// does nothing (console_other.go).
//
// What is decided is here, in plain Go tested on every system;
// console_windows.go makes the system calls.

const (
	// handleNone and handleInvalid are the standard handles of a program
	// that has none: NULL, or INVALID_HANDLE_VALUE, which is also what
	// (*os.File).Fd answers for a nil file.
	handleNone    uintptr = 0
	handleInvalid uintptr = ^uintptr(0)

	opAttach string = "attach console"
)

// consoleSystem is what toConsole asks of the system: console_windows.go's
// on Windows, a fake in the tests.
type consoleSystem interface {
	// usable is whether handle h, neither NULL nor invalid, writes
	// somewhere: a console, a file, a pipe or a device.
	usable(h uintptr) bool
	// attach attaches the process to the console of the process that
	// started it.
	attach() error
	// open opens that console's output for writing.
	open() (*os.File, error)
}

// streams are the process's standard output and standard error.
type streams struct {
	stdout *os.File
	stderr *os.File
}

// toConsole is the streams to write to: s itself where both are usable, or
// else s with each one that is not replaced by the console of the process
// that started this one. When there is no such console (msct was started
// from Explorer), or it cannot be opened, s is answered as it is: there is
// nowhere to say why, so the error is checked and goes no further.
func toConsole(sys consoleSystem, s streams) streams {
	outOK := writable(sys, s.stdout)
	errOK := writable(sys, s.stderr)

	if outOK && errOK {
		return s
	}

	if err := sys.attach(); err != nil {
		return s
	}

	console, err := sys.open()
	if err != nil {
		return s
	}

	if !outOK {
		s.stdout = console
	}

	if !errOK {
		s.stderr = console
	}

	return s
}

// writable is whether f writes somewhere. A nil f, or one whose handle is
// NULL or invalid, does not.
func writable(sys consoleSystem, f *os.File) bool {
	h := f.Fd()
	if h == handleNone || h == handleInvalid {
		return false
	}

	return sys.usable(h)
}

// callErr is the error of a system call that answered r1, with err the
// error the call left: the syscall.Errno of its GetLastError, which
// LazyProc.Call returns whatever happened. A non-zero r1 is success and
// gives nil; a zero r1 is *valobj.ErrPlatform with the code and the
// system's description.
func callErr(op string, r1 uintptr, err error) error {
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

	if errno == 0 {
		return &valobj.ErrPlatform{Op: op}
	}

	return &valobj.ErrPlatform{Op: op, Code: int(errno), Detail: errno.Error()}
}
