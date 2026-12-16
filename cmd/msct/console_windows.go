//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

const (
	// attachParentProcess is ATTACH_PARENT_PROCESS, (DWORD)-1: the console
	// of the process that started this one.
	attachParentProcess uint32 = ^uint32(0)

	// conout is the name CreateFile opens the attached console's output
	// by.
	conout string = "CONOUT$"
)

// console is consoleSystem on Windows. AttachConsole is not in x/sys, so it
// goes through kernel32's LazyProc, kept on the struct.
type console struct {
	attachConsole *windows.LazyProc
}

func newConsole() *console {
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")

	return &console{attachConsole: kernel32.NewProc("AttachConsole")}
}

// usable is whether the system can tell what h is (GetFileType).
func (c *console) usable(h uintptr) bool {
	kind, err := windows.GetFileType(windows.Handle(h))
	if err != nil {
		return false
	}

	return kind != windows.FILE_TYPE_UNKNOWN
}

// attach is AttachConsole(ATTACH_PARENT_PROCESS).
func (c *console) attach() error {
	if err := c.attachConsole.Find(); err != nil {
		return &valobj.ErrPlatform{Op: opAttach, Detail: err.Error()}
	}

	r1, _, err := c.attachConsole.Call(uintptr(attachParentProcess))

	return callErr(opAttach, r1, err)
}

// open opens CONOUT$ for writing. Go writes to it as to a console.
func (c *console) open() (*os.File, error) {
	return os.OpenFile(conout, os.O_WRONLY, 0)
}

// useConsole points standard output and standard error, where either goes
// nowhere, at the console of the terminal msct was started from
// (toConsole). It runs first in main, before anything reads them.
func useConsole() {
	s := toConsole(newConsole(), streams{stdout: os.Stdout, stderr: os.Stderr})

	os.Stdout = s.stdout
	os.Stderr = s.stderr
}
