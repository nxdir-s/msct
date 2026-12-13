//go:build darwin && cgo

package appkit

/*
#include <stdlib.h>
#include "shim_darwin.h"
*/
import "C"

import (
	"unsafe"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

const (
	opPasteboard string = "writing to the clipboard"
	opOpen       string = "opening the folder"
)

// boardName is name as the shim takes it: NULL for the general pasteboard.
// The caller frees what is not nil.
func boardName(name string) *C.char {
	if len(name) == 0 {
		return nil
	}

	return C.CString(name)
}

// setPasteboard replaces what is on the pasteboard called name (empty: the
// clipboard) with text.
func setPasteboard(name, text string) error {
	cname := boardName(name)
	defer C.free(unsafe.Pointer(cname))

	ctext := C.CString(text)
	defer C.free(unsafe.Pointer(ctext))

	switch C.msct_pasteboard_set(cname, ctext) {
	case C.MSCT_DESKTOP_OK:
		return nil
	case C.MSCT_DESKTOP_BAD_TEXT:
		return &valobj.ErrPlatform{Op: opPasteboard, Detail: "the text is not valid UTF-8"}
	default:
		return &valobj.ErrPlatform{Op: opPasteboard, Detail: "the pasteboard did not take the text"}
	}
}

// pasteboard returns the text on the pasteboard called name (empty: the
// clipboard). It is false when there is none.
func pasteboard(name string) (string, bool) {
	cname := boardName(name)
	defer C.free(unsafe.Pointer(cname))

	text := C.msct_pasteboard_get(cname)
	if text == nil {
		return "", false
	}

	defer C.free(unsafe.Pointer(text))

	return C.GoString(text), true
}

// uniquePasteboard makes a pasteboard of its own, for a test that must not
// touch the clipboard, and returns its name.
func uniquePasteboard() string {
	name := C.msct_pasteboard_unique()
	if name == nil {
		return ""
	}

	defer C.free(unsafe.Pointer(name))

	return C.GoString(name)
}

// releasePasteboard gives a pasteboard made by uniquePasteboard back.
func releasePasteboard(name string) {
	cname := boardName(name)
	if cname == nil {
		return
	}

	defer C.free(unsafe.Pointer(cname))

	C.msct_pasteboard_release(cname)
}

func openFolder(path string) error {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))

	switch C.msct_open_folder(cpath) {
	case C.MSCT_DESKTOP_OK:
		return nil
	case C.MSCT_DESKTOP_BAD_TEXT:
		return &valobj.ErrPlatform{Op: opOpen, Detail: "the path is not valid UTF-8"}
	default:
		return &valobj.ErrPlatform{Op: opOpen, Detail: "the Finder did not open it"}
	}
}
