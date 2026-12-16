package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// fakeConsole is consoleSystem over handles the test names usable, with the
// attach and the open answering what the test says.
type fakeConsole struct {
	usableHandles map[uintptr]bool
	attachErr     error
	openErr       error
	console       *os.File

	attached int
	opened   int
}

func (f *fakeConsole) usable(h uintptr) bool {
	return f.usableHandles[h]
}

func (f *fakeConsole) attach() error {
	f.attached++

	return f.attachErr
}

func (f *fakeConsole) open() (*os.File, error) {
	f.opened++

	if f.openErr != nil {
		return nil, f.openErr
	}

	return f.console, nil
}

// tempFile is a file of its own for the test, closed at its end.
func tempFile(t *testing.T, name string) *os.File {
	t.Helper()

	f, err := os.Create(filepath.Join(t.TempDir(), name))
	require.NoError(t, err)

	t.Cleanup(func() {
		assert.NoError(t, f.Close())
	})

	return f
}

// Streams that write somewhere (a terminal's console, a file or a pipe) are
// left alone: no console is attached.
func TestUsableStreamsAreLeftAlone(t *testing.T) {
	out, errs := tempFile(t, "out"), tempFile(t, "err")
	sys := &fakeConsole{usableHandles: map[uintptr]bool{out.Fd(): true, errs.Fd(): true}}

	s := toConsole(sys, streams{stdout: out, stderr: errs})

	assert.Same(t, out, s.stdout)
	assert.Same(t, errs, s.stderr)
	assert.Zero(t, sys.attached)
	assert.Zero(t, sys.opened)
}

// A GUI program started from a terminal has no streams: both go to the
// terminal's console.
func TestStreamsThatGoNowhereGoToTheConsole(t *testing.T) {
	console := tempFile(t, "console")
	sys := &fakeConsole{console: console}

	s := toConsole(sys, streams{})

	assert.Same(t, console, s.stdout)
	assert.Same(t, console, s.stderr)
	assert.Equal(t, 1, sys.attached)
	assert.Equal(t, 1, sys.opened)
}

// Standard output redirected to a file stays there, and standard error,
// which goes nowhere, goes to the console; a handle the system cannot tell
// the kind of counts as going nowhere.
func TestOnlyTheStreamThatGoesNowhereIsReplaced(t *testing.T) {
	out, errs, console := tempFile(t, "out"), tempFile(t, "err"), tempFile(t, "console")
	sys := &fakeConsole{usableHandles: map[uintptr]bool{out.Fd(): true}, console: console}

	s := toConsole(sys, streams{stdout: out, stderr: errs})

	assert.Same(t, out, s.stdout)
	assert.Same(t, console, s.stderr)

	sys = &fakeConsole{usableHandles: map[uintptr]bool{errs.Fd(): true}, console: console}

	s = toConsole(sys, streams{stdout: nil, stderr: errs})

	assert.Same(t, console, s.stdout)
	assert.Same(t, errs, s.stderr)
}

// Without a console to attach to (started from Explorer), or one that will
// not open, the streams stay as they were, and nothing is said.
func TestNoConsoleLeavesTheStreams(t *testing.T) {
	errs := tempFile(t, "err")

	sys := &fakeConsole{attachErr: &valobj.ErrPlatform{Op: opAttach, Code: 6}}
	s := toConsole(sys, streams{stderr: errs})

	assert.Nil(t, s.stdout)
	assert.Same(t, errs, s.stderr)
	assert.Equal(t, 1, sys.attached)
	assert.Zero(t, sys.opened, "nothing is opened without a console")

	sys = &fakeConsole{openErr: &valobj.ErrPlatform{Op: "open"}}
	s = toConsole(sys, streams{stderr: errs})

	assert.Nil(t, s.stdout)
	assert.Same(t, errs, s.stderr)
	assert.Equal(t, 1, sys.opened)
}

func TestCallErr(t *testing.T) {
	assert.NoError(t, callErr(opAttach, 1, syscall.Errno(0)))
	assert.NoError(t, callErr(opAttach, 1, syscall.Errno(5)))

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, callErr(opAttach, 0, syscall.Errno(6)), &platform)
	assert.Equal(t, opAttach, platform.Op)
	assert.Equal(t, 6, platform.Code)
	assert.NotEmpty(t, platform.Detail)

	require.ErrorAs(t, callErr(opAttach, 0, syscall.Errno(0)), &platform)
	assert.Zero(t, platform.Code)
	assert.Empty(t, platform.Detail)

	require.ErrorAs(t, callErr(opAttach, 0, &valobj.ErrTimeout{}), &platform)
	assert.Zero(t, platform.Code)
	assert.NotEmpty(t, platform.Detail)

	require.ErrorAs(t, callErr(opAttach, 0, nil), &platform)
	assert.Empty(t, platform.Detail)
}
