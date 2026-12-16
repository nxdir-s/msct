//go:build windows

package winhotkey

import (
	"log/slog"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/nxdir-s/msct/internal/hotkeys"
)

// newWindows starts the registrar's thread over the system's message queue.
func newWindows(logger *slog.Logger) (hotkeys.Registrar, error) {
	r, err := newRegistrar(logger, newSystem(), waitFor)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// system is the queue on Windows: system calls, and no decision. Every
// procedure is loaded from the system directory on first use.
type system struct {
	registerHotKey    *windows.LazyProc
	unregisterHotKey  *windows.LazyProc
	peekMessage       *windows.LazyProc
	getMessage        *windows.LazyProc
	postThreadMessage *windows.LazyProc
}

func newSystem() *system {
	user32 := windows.NewLazySystemDLL("user32.dll")

	return &system{
		registerHotKey:    user32.NewProc("RegisterHotKey"),
		unregisterHotKey:  user32.NewProc("UnregisterHotKey"),
		peekMessage:       user32.NewProc("PeekMessageW"),
		getMessage:        user32.NewProc("GetMessageW"),
		postThreadMessage: user32.NewProc("PostThreadMessageW"),
	}
}

func (s *system) open() uint32 {
	var m msg

	// PeekMessageW answers whether a message was there, not whether it
	// worked: it has no error to give. Asking makes the queue.
	_, _, _ = s.peekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, uintptr(wmUser), uintptr(wmUser), pmNoRemove)

	return windows.GetCurrentThreadId()
}

func (s *system) next() (message, error) {
	var m msg

	// GetMessageW answers a BOOL: -1 when it fails, 0 for WM_QUIT.
	r1, _, e := s.getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
	if int32(r1) == -1 {
		return message{}, callErr(opRead, "", 0, e)
	}

	return message{kind: m.Message, wParam: m.WParam}, nil
}

func (s *system) register(id uint32, key winKey) error {
	r1, _, e := s.registerHotKey.Call(0, uintptr(id), uintptr(key.modifiers), uintptr(key.code))

	return callErr(opRegister, key.name, r1, e)
}

func (s *system) unregister(id uint32) error {
	r1, _, e := s.unregisterHotKey.Call(0, uintptr(id))

	return callErr(opUnregister, "", r1, e)
}

func (s *system) post(thread uint32, m message) error {
	r1, _, e := s.postThreadMessage.Call(uintptr(thread), uintptr(m.kind), m.wParam, 0)

	return callErr(opPost, "", r1, e)
}
