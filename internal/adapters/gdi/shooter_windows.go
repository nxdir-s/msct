//go:build windows

package gdi

import (
	"log/slog"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// system is the shooter on Windows: system calls, and no decision. Every
// procedure is loaded from the system directory on first use; the ones
// older systems lack are looked up (Find) before they are called, since
// LazyProc.Call panics on a missing one.
//
// The DIB section's pixels are the system's memory: their address stays a
// uintptr, handed to RtlMoveMemory, and is never made a Go pointer.
type system struct {
	logger *slog.Logger

	isIconic           *windows.LazyProc
	getClientRect      *windows.LazyProc
	getWindowRect      *windows.LazyProc
	printWindow        *windows.LazyProc
	windowDpiAwareness *windows.LazyProc
	threadDpiAwareness *windows.LazyProc
	getDpiForWindow    *windows.LazyProc
	monitorFromWindow  *windows.LazyProc
	getDpiForMonitor   *windows.LazyProc
	createCompatibleDC *windows.LazyProc
	createDIBSection   *windows.LazyProc
	selectObject       *windows.LazyProc
	deleteObject       *windows.LazyProc
	deleteDC           *windows.LazyProc
	gdiFlush           *windows.LazyProc
	moveMemory         *windows.LazyProc
}

func newShooter(logger *slog.Logger) shooter {
	user32 := windows.NewLazySystemDLL("user32.dll")
	gdi32 := windows.NewLazySystemDLL("gdi32.dll")
	shcore := windows.NewLazySystemDLL("shcore.dll")
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")

	return &system{
		logger: logger,

		isIconic:           user32.NewProc("IsIconic"),
		getClientRect:      user32.NewProc("GetClientRect"),
		getWindowRect:      user32.NewProc("GetWindowRect"),
		printWindow:        user32.NewProc("PrintWindow"),
		windowDpiAwareness: user32.NewProc("GetWindowDpiAwarenessContext"),
		threadDpiAwareness: user32.NewProc("SetThreadDpiAwarenessContext"),
		getDpiForWindow:    user32.NewProc("GetDpiForWindow"),
		monitorFromWindow:  user32.NewProc("MonitorFromWindow"),
		getDpiForMonitor:   shcore.NewProc("GetDpiForMonitor"),
		createCompatibleDC: gdi32.NewProc("CreateCompatibleDC"),
		createDIBSection:   gdi32.NewProc("CreateDIBSection"),
		selectObject:       gdi32.NewProc("SelectObject"),
		deleteObject:       gdi32.NewProc("DeleteObject"),
		deleteDC:           gdi32.NewProc("DeleteDC"),
		gdiFlush:           gdi32.NewProc("GdiFlush"),
		moveMemory:         kernel32.NewProc("RtlMoveMemory"),
	}
}

func (s *system) iconic(h uintptr) bool {
	r1, _, _ := s.isIconic.Call(h)

	return r1 != 0
}

func (s *system) clientSize(h uintptr) (size, error) {
	var r rect

	r1, _, e := s.getClientRect.Call(h, uintptr(unsafe.Pointer(&r)))
	if err := callErr("reading the window's client area", r1, e); err != nil {
		return size{}, err
	}

	return sizeOf(r), nil
}

func (s *system) windowSize(h uintptr) (size, error) {
	var r rect

	r1, _, e := s.getWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	if err := callErr("reading the window's rectangle", r1, e); err != nil {
		return size{}, err
	}

	return sizeOf(r), nil
}

// print draws the window into a DIB section selected into a memory DC. The
// cleanups run in reverse: the DC's own bitmap is selected back, then the
// DIB section and the DC are deleted. A cleanup that fails is the error when
// nothing else failed, and is logged when something did.
func (s *system) print(h uintptr, area size, flags uint32) (pix []uint8, err error) {
	dc, _, e := s.createCompatibleDC.Call(0)
	if err := callErr("making a memory DC", dc, e); err != nil {
		return nil, err
	}

	defer func() {
		r1, _, e := s.deleteDC.Call(dc)
		err = s.cleanup(err, callErr("deleting the memory DC", r1, e))
	}()

	info := dibOf(area)

	// bits receives the address of the section's pixels, which are the
	// system's memory.
	var bits uintptr

	bitmap, _, e := s.createDIBSection.Call(dc, uintptr(unsafe.Pointer(&info)), dibRGBColors,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if err := callErr("making the DIB section", bitmap, e); err != nil {
		return nil, err
	}

	defer func() {
		r1, _, e := s.deleteObject.Call(bitmap)
		err = s.cleanup(err, callErr("deleting the DIB section", r1, e))
	}()

	// SelectObject answers the DC's bitmap before, or NULL (HGDI_ERROR
	// for a region) when it fails.
	previous, _, e := s.selectObject.Call(dc, bitmap)
	if previous == signed(hgdiError) {
		previous = 0
	}

	if err := callErr("selecting the DIB section", previous, e); err != nil {
		return nil, err
	}

	defer func() {
		r1, _, e := s.selectObject.Call(dc, previous)
		if r1 == signed(hgdiError) {
			r1 = 0
		}

		err = s.cleanup(err, callErr("selecting the memory DC's bitmap back", r1, e))
	}()

	r1, _, e := s.printWindow.Call(h, dc, uintptr(flags))
	if err := callErr(opCapture, r1, e); err != nil {
		return nil, err
	}

	// GDI may batch its drawing: the section's bits are read only once it
	// has all been done.
	r1, _, e = s.gdiFlush.Call()
	if err := callErr("flushing GDI", r1, e); err != nil {
		return nil, err
	}

	n := int(area.width) * int(area.height) * 4
	pix = make([]uint8, n)

	// RtlMoveMemory has no answer to give.
	_, _, _ = s.moveMemory.Call(uintptr(unsafe.Pointer(&pix[0])), bits, uintptr(n))

	return pix, nil
}

// cleanup is err after a cleanup that answered cleanupErr: the cleanup's
// error when it is the only one; when there are two, err, and the cleanup's
// is logged.
func (s *system) cleanup(err, cleanupErr error) error {
	switch {
	case cleanupErr == nil:
		return err
	case err == nil:
		return cleanupErr
	default:
		s.logger.Warn("freeing a capture's DC or bitmap failed", slog.String("error", cleanupErr.Error()))

		return err
	}
}

func (s *system) enterDPI(h uintptr) (uintptr, error) {
	for _, p := range []*windows.LazyProc{s.windowDpiAwareness, s.threadDpiAwareness} {
		if err := p.Find(); err != nil {
			return 0, &valobj.ErrUnsupported{Feature: p.Name}
		}
	}

	context, _, e := s.windowDpiAwareness.Call(h)
	if err := callErr("reading the window's DPI awareness", context, e); err != nil {
		return 0, err
	}

	old, _, e := s.threadDpiAwareness.Call(context)
	if err := callErr("taking on the window's DPI awareness", old, e); err != nil {
		return 0, err
	}

	return old, nil
}

func (s *system) leaveDPI(old uintptr) error {
	r1, _, e := s.threadDpiAwareness.Call(old)

	return callErr("putting back the thread's DPI awareness", r1, e)
}

func (s *system) windowDPI(h uintptr) (uint32, error) {
	if err := s.getDpiForWindow.Find(); err != nil {
		return 0, &valobj.ErrUnsupported{Feature: "GetDpiForWindow"}
	}

	r1, _, e := s.getDpiForWindow.Call(h)
	if err := callErr("reading the window's DPI", r1, e); err != nil {
		return 0, err
	}

	return uint32(r1), nil
}

func (s *system) monitorDPI(h uintptr) (uint32, error) {
	if err := s.getDpiForMonitor.Find(); err != nil {
		return 0, &valobj.ErrUnsupported{Feature: "GetDpiForMonitor"}
	}

	m, _, e := s.monitorFromWindow.Call(h, monitorDefaultToNearest)
	if err := callErr("finding the window's display", m, e); err != nil {
		return 0, err
	}

	var x, y uint32

	hr, _, _ := s.getDpiForMonitor.Call(m, mdtEffectiveDPI, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)))
	if hr != 0 {
		return 0, callErr("reading the display's DPI", 0, syscall.Errno(uint32(hr)))
	}

	return x, nil
}
