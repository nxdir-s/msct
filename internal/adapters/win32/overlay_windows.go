//go:build windows

package win32

import (
	"errors"
	"log/slog"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The system calls behind the overlay window, the clipboard, Explorer and
// the message box: no decision is made here (overlay.go, clipboard.go and
// open.go make them).

func (s *system) identity(h uintptr) (windowIdentity, error) {
	var id windowIdentity

	if _, err := windows.GetWindowThreadProcessId(windows.HWND(h), &id.pid); err != nil {
		return windowIdentity{}, callErr("reading the window's process", 0, err)
	}

	class, err := s.className(h)
	if err != nil {
		return windowIdentity{}, err
	}

	id.class = class

	title, err := s.title(h)
	if err != nil {
		return windowIdentity{}, err
	}

	id.title = title

	return id, nil
}

func (s *system) alive(h uintptr) bool {
	return windows.IsWindow(windows.HWND(h))
}

func (s *system) exStyle(h uintptr) (uint32, error) {
	return s.windowLong(h, gwlExStyle)
}

// setExStyle is SetWindowLongW(h, GWL_EXSTYLE, style), which answers the
// style it replaced: zero is one it may have had, so only a zero with an
// error code set is a failure (the runtime clears the last error before
// each call).
func (s *system) setExStyle(h uintptr, style uint32) error {
	r1, _, e := s.setWindowLong.Call(h, signed(gwlExStyle), uintptr(style))
	if r1 == 0 && errnoOf(e) != 0 {
		return callErr("setting the window's style", 0, e)
	}

	return nil
}

func (s *system) windowRect(h uintptr) (rect, error) {
	var r rect

	r1, _, e := s.getWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	if err := callErr("reading the window's rectangle", r1, e); err != nil {
		return rect{}, err
	}

	return r, nil
}

func (s *system) setWindowPos(h, after uintptr, x, y int32, flags uint32) error {
	r1, _, e := s.setWindowPosProc.Call(h, after, signed(x), signed(y), 0, 0, uintptr(flags))

	return callErr("moving the window", r1, e)
}

func (s *system) openClipboard(owner uintptr) error {
	r1, _, e := s.openClipboardProc.Call(owner)

	return callErr("opening the clipboard", r1, e)
}

func (s *system) closeClipboard() error {
	r1, _, e := s.closeClipboardProc.Call()

	return callErr("closing the clipboard", r1, e)
}

func (s *system) emptyClipboard() error {
	r1, _, e := s.emptyClipboardProc.Call()

	return callErr("emptying the clipboard", r1, e)
}

// allocText copies text into a new moveable block: GlobalAlloc, then
// GlobalLock for the block's address, RtlMoveMemory into it and
// GlobalUnlock. The address stays a uintptr, handed back to the system,
// and is never made a Go pointer. When a step after the allocation fails
// the block is freed, and a free that fails is logged.
func (s *system) allocText(text []uint16) (uintptr, error) {
	size := uintptr(len(text)) * unsafe.Sizeof(text[0])

	block, _, e := s.globalAlloc.Call(gmemMoveable, size)
	if err := callErr("allocating the clipboard's memory", block, e); err != nil {
		return 0, err
	}

	if err := s.copyInto(block, text, size); err != nil {
		if freeErr := s.freeBlock(block); freeErr != nil {
			s.logger.Warn("freeing the clipboard's memory failed", slog.String("error", freeErr.Error()))
		}

		return 0, err
	}

	return block, nil
}

// copyInto copies size bytes of text into the moveable block.
func (s *system) copyInto(block uintptr, text []uint16, size uintptr) error {
	at, _, e := s.globalLock.Call(block)
	if err := callErr("locking the clipboard's memory", at, e); err != nil {
		return err
	}

	// RtlMoveMemory has no answer to give.
	_, _, _ = s.moveMemory.Call(at, uintptr(unsafe.Pointer(&text[0])), size)

	// GlobalUnlock answers zero once the block is unlocked, with no error
	// code set.
	r1, _, e := s.globalUnlock.Call(block)
	if r1 == 0 && errnoOf(e) != 0 {
		return callErr("unlocking the clipboard's memory", 0, e)
	}

	return nil
}

func (s *system) setClipboardText(block uintptr) error {
	r1, _, e := s.setClipboardData.Call(cfUnicodeText, block)

	return callErr("handing the text to the clipboard", r1, e)
}

// freeBlock is GlobalFree, which answers zero on success and the block when
// it failed.
func (s *system) freeBlock(block uintptr) error {
	r1, _, e := s.globalFree.Call(block)
	if r1 == 0 {
		return nil
	}

	return callErr("freeing the clipboard's memory", 0, e)
}

// explore is ShellExecuteW(0, "explore", path, ...), with COM started on
// the calling thread as the shell asks: ShellExecuteW may hand the folder
// to a shell extension. The thread is held for the call, so that COM is
// stopped on the thread it was started on.
func (s *system) explore(path string) error {
	verb, err := windows.UTF16PtrFromString("explore")
	if err != nil {
		return callErr("opening the folder", 0, err)
	}

	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return callErr("opening the folder", 0, err)
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if s.startCOM() {
		defer windows.CoUninitialize()
	}

	r1, _, e := s.shellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), 0, 0, swShowNormal)
	if r1 > shellExecuteOK {
		return nil
	}

	// ShellExecuteW's own answer is an error code too (2 for a file that
	// is not found, 5 for access denied) when the last error is not set.
	if errnoOf(e) == 0 {
		e = syscall.Errno(r1)
	}

	return callErr("opening the folder", 0, e)
}

// startCOM starts COM on this thread, single-threaded, for the shell. It is
// true when COM is to be stopped afterwards: when it started, or was
// started already in the same model. COM started in the other model is
// left as it is, and COM that will not start at all is logged at debug
// level: the shell may still open the folder without it.
func (s *system) startCOM() bool {
	err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)

	var errno syscall.Errno

	switch {
	case err == nil:
		return true
	case errors.As(err, &errno) && uint32(errno) == uint32(windows.S_FALSE):
		return true
	case errors.As(err, &errno) && uint32(errno) == rpcChangedMode:
		return false
	default:
		s.logger.Debug("COM did not start for the shell", slog.String("error", err.Error()))

		return false
	}
}

func (s *system) hasTimedMessageBox() bool {
	return s.messageBoxTimeout.Find() == nil
}

func (s *system) timedMessageBox(title, text string, flags, millis uint32) error {
	box, err := boxTexts(title, text)
	if err != nil {
		return err
	}

	// MessageBoxTimeoutW(hwnd, text, caption, type, language, milliseconds)
	// answers 0 when it failed, and MB_TIMEDOUT or the button otherwise.
	r1, _, e := s.messageBoxTimeout.Call(0, uintptr(unsafe.Pointer(box.body)), uintptr(unsafe.Pointer(box.caption)),
		uintptr(flags), 0, uintptr(millis))

	return callErr("showing an alert", r1, e)
}

func (s *system) messageBox(title, text string, flags uint32) error {
	box, err := boxTexts(title, text)
	if err != nil {
		return err
	}

	if _, err := windows.MessageBox(0, box.body, box.caption, flags); err != nil {
		return callErr("showing an alert", 0, err)
	}

	return nil
}

// boxText is a message box's title and text in UTF-16.
type boxText struct {
	caption *uint16
	body    *uint16
}

// boxTexts is title and text as a message box takes them. Text with a zero
// in it is *ErrBadText.
func boxTexts(title, text string) (boxText, error) {
	caption, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return boxText{}, &ErrBadText{}
	}

	body, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return boxText{}, &ErrBadText{}
	}

	return boxText{caption: caption, body: body}, nil
}
