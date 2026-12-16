//go:build !windows

package win32

import (
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The overlay window, the clipboard, Explorer and the message box of a
// system that is not Windows: every call is *valobj.ErrUnsupported.

func (unsupported) identity(uintptr) (windowIdentity, error) {
	return windowIdentity{}, &valobj.ErrUnsupported{Feature: "window identity"}
}

func (unsupported) alive(uintptr) bool {
	return false
}

func (unsupported) exStyle(uintptr) (uint32, error) {
	return 0, &valobj.ErrUnsupported{Feature: "window style"}
}

func (unsupported) setExStyle(uintptr, uint32) error {
	return &valobj.ErrUnsupported{Feature: "window style"}
}

func (unsupported) windowRect(uintptr) (rect, error) {
	return rect{}, &valobj.ErrUnsupported{Feature: "window rectangle"}
}

func (unsupported) setWindowPos(uintptr, uintptr, int32, int32, uint32) error {
	return &valobj.ErrUnsupported{Feature: "window place"}
}

func (unsupported) openClipboard(uintptr) error {
	return &valobj.ErrUnsupported{Feature: "clipboard"}
}

func (unsupported) closeClipboard() error {
	return &valobj.ErrUnsupported{Feature: "clipboard"}
}

func (unsupported) emptyClipboard() error {
	return &valobj.ErrUnsupported{Feature: "clipboard"}
}

func (unsupported) allocText([]uint16) (uintptr, error) {
	return 0, &valobj.ErrUnsupported{Feature: "clipboard"}
}

func (unsupported) setClipboardText(uintptr) error {
	return &valobj.ErrUnsupported{Feature: "clipboard"}
}

func (unsupported) freeBlock(uintptr) error {
	return &valobj.ErrUnsupported{Feature: "clipboard"}
}

func (unsupported) explore(string) error {
	return &valobj.ErrUnsupported{Feature: "opening a folder"}
}

func (unsupported) hasTimedMessageBox() bool {
	return false
}

func (unsupported) timedMessageBox(string, string, uint32, uint32) error {
	return &valobj.ErrUnsupported{Feature: "alert"}
}

func (unsupported) messageBox(string, string, uint32) error {
	return &valobj.ErrUnsupported{Feature: "alert"}
}
