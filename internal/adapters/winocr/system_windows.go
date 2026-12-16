//go:build windows

package winocr

import (
	"log/slog"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// winrt is the system on Windows: combase's functions and calls through an
// object's vtable, and no decision. Every procedure is loaded from the
// system directory on first use, and looked up (Find) before the first
// call, since LazyProc.Call panics on a missing one.
//
// An object's vtable and a method's address are the system's memory: they
// are read with RtlMoveMemory into a local uintptr and never made a Go
// pointer. A method is called with syscall.SyscallN, with each Go pointer
// it takes made in the call expression itself.
type winrt struct {
	logger *slog.Logger

	coIncrementMTAUsage       *windows.LazyProc
	coDecrementMTAUsage       *windows.LazyProc
	roGetActivationFactory    *windows.LazyProc
	windowsCreateString       *windows.LazyProc
	windowsDeleteString       *windows.LazyProc
	windowsGetStringRawBuffer *windows.LazyProc
	moveMemory                *windows.LazyProc
}

func newSystem(logger *slog.Logger) system {
	ole32 := windows.NewLazySystemDLL("ole32.dll")
	combase := windows.NewLazySystemDLL("combase.dll")
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")

	return &winrt{
		logger: logger,

		coIncrementMTAUsage:       ole32.NewProc("CoIncrementMTAUsage"),
		coDecrementMTAUsage:       ole32.NewProc("CoDecrementMTAUsage"),
		roGetActivationFactory:    combase.NewProc("RoGetActivationFactory"),
		windowsCreateString:       combase.NewProc("WindowsCreateString"),
		windowsDeleteString:       combase.NewProc("WindowsDeleteString"),
		windowsGetStringRawBuffer: combase.NewProc("WindowsGetStringRawBuffer"),
		moveMemory:                kernel32.NewProc("RtlMoveMemory"),
	}
}

// pointerSize is the size of one vtable entry.
const pointerSize uintptr = unsafe.Sizeof(uintptr(0))

func (s *winrt) enterMTA() (uintptr, error) {
	for _, p := range []*windows.LazyProc{
		s.coIncrementMTAUsage, s.coDecrementMTAUsage, s.roGetActivationFactory,
		s.windowsCreateString, s.windowsDeleteString, s.windowsGetStringRawBuffer, s.moveMemory,
	} {
		if err := p.Find(); err != nil {
			return 0, &valobj.ErrUnsupported{Feature: p.Name}
		}
	}

	var cookie uintptr

	hr, _, _ := s.coIncrementMTAUsage.Call(uintptr(unsafe.Pointer(&cookie)))
	if err := callErr("keeping the multithreaded apartment", hr); err != nil {
		return 0, err
	}

	return cookie, nil
}

func (s *winrt) leaveMTA(cookie uintptr) error {
	hr, _, _ := s.coDecrementMTAUsage.Call(cookie)

	return callErr("leaving the multithreaded apartment", hr)
}

// factory makes the class name an HSTRING for the call and frees it after.
// When only the freeing fails, the factory is released and the freeing's
// error answered; when both fail, the freeing's is logged.
func (s *winrt) factory(class, iid string) (f uintptr, err error) {
	op := "activating " + class

	id, ok := parseGUID(iid)
	if !ok {
		return 0, &valobj.ErrPlatform{Op: op, Detail: "not an IID: " + iid}
	}

	name, err := s.newString(class)
	if err != nil {
		return 0, err
	}

	defer func() {
		delErr := s.deleteString(name)

		switch {
		case delErr == nil:
		case err != nil:
			s.logger.Warn("freeing a class name failed", slog.String("err", delErr.Error()))
		default:
			s.release(f)
			f, err = 0, delErr
		}
	}()

	var out uintptr

	hr, _, _ := s.roGetActivationFactory.Call(name, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&out)))
	if err := callErr(op, hr); err != nil {
		return 0, err
	}

	if out == 0 {
		return 0, &valobj.ErrPlatform{Op: op, Detail: detailNoObject}
	}

	return out, nil
}

func (s *winrt) query(obj uintptr, iid string) (uintptr, error) {
	op := "asking for interface " + iid

	id, ok := parseGUID(iid)
	if !ok {
		return 0, &valobj.ErrPlatform{Op: op, Detail: "not an IID: " + iid}
	}

	fn, err := s.method(op, obj, slotQueryInterface)
	if err != nil {
		return 0, err
	}

	var out uintptr

	hr, _, _ := syscall.SyscallN(fn, obj, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&out)))
	if err := callErr(op, hr); err != nil {
		return 0, err
	}

	if out == 0 {
		return 0, &valobj.ErrPlatform{Op: op, Detail: detailNoObject}
	}

	return out, nil
}

func (s *winrt) release(obj uintptr) {
	fn, err := s.method("releasing an object", obj, slotRelease)
	if err != nil {
		s.logger.Warn("an object could not be released", slog.String("err", err.Error()))

		return
	}

	// Release answers the count of references left, which is only
	// meant for debugging.
	_, _, _ = syscall.SyscallN(fn, obj)
}

func (s *winrt) call(op string, obj uintptr, slot int, args ...uintptr) error {
	fn, err := s.method(op, obj, slot)
	if err != nil {
		return err
	}

	var hr uintptr

	switch len(args) {
	case 0:
		hr, _, _ = syscall.SyscallN(fn, obj)
	case 1:
		hr, _, _ = syscall.SyscallN(fn, obj, args[0])
	case 2:
		hr, _, _ = syscall.SyscallN(fn, obj, args[0], args[1])
	case 3:
		hr, _, _ = syscall.SyscallN(fn, obj, args[0], args[1], args[2])
	case maxArgs:
		hr, _, _ = syscall.SyscallN(fn, obj, args[0], args[1], args[2], args[3])
	default:
		return &valobj.ErrPlatform{Op: op, Detail: "too many arguments"}
	}

	return callErr(op, hr)
}

func (s *winrt) get(op string, obj uintptr, slot int, args ...uintptr) (uintptr, error) {
	fn, err := s.method(op, obj, slot)
	if err != nil {
		return 0, err
	}

	// out is zeroed, so a 32-bit answer leaves its upper half 0.
	var out uintptr

	var hr uintptr

	switch len(args) {
	case 0:
		hr, _, _ = syscall.SyscallN(fn, obj, uintptr(unsafe.Pointer(&out)))
	case 1:
		hr, _, _ = syscall.SyscallN(fn, obj, args[0], uintptr(unsafe.Pointer(&out)))
	case 2:
		hr, _, _ = syscall.SyscallN(fn, obj, args[0], args[1], uintptr(unsafe.Pointer(&out)))
	case 3:
		hr, _, _ = syscall.SyscallN(fn, obj, args[0], args[1], args[2], uintptr(unsafe.Pointer(&out)))
	case maxArgs:
		hr, _, _ = syscall.SyscallN(fn, obj, args[0], args[1], args[2], args[3], uintptr(unsafe.Pointer(&out)))
	default:
		return 0, &valobj.ErrPlatform{Op: op, Detail: "too many arguments"}
	}

	if err := callErr(op, hr); err != nil {
		return 0, err
	}

	return out, nil
}

func (s *winrt) rect(op string, obj uintptr, slot int) (bounds, error) {
	fn, err := s.method(op, obj, slot)
	if err != nil {
		return bounds{}, err
	}

	var r bounds

	hr, _, _ := syscall.SyscallN(fn, obj, uintptr(unsafe.Pointer(&r)))
	if err := callErr(op, hr); err != nil {
		return bounds{}, err
	}

	return r, nil
}

// method is the address of method slot of obj: the vtable's address is
// obj's first pointer, and the method's the slot'th of the vtable.
func (s *winrt) method(op string, obj uintptr, slot int) (uintptr, error) {
	if obj == 0 {
		return 0, &valobj.ErrPlatform{Op: op, Detail: detailNoObject}
	}

	var table uintptr

	// RtlMoveMemory has no answer to give.
	_, _, _ = s.moveMemory.Call(uintptr(unsafe.Pointer(&table)), obj, pointerSize)

	if table == 0 {
		return 0, &valobj.ErrPlatform{Op: op, Detail: "the object has no vtable"}
	}

	var fn uintptr

	_, _, _ = s.moveMemory.Call(uintptr(unsafe.Pointer(&fn)), table+uintptr(slot)*pointerSize, pointerSize)

	if fn == 0 {
		return 0, &valobj.ErrPlatform{Op: op, Detail: "the vtable has no method in that slot"}
	}

	return fn, nil
}

func (s *winrt) newString(str string) (uintptr, error) {
	text := utf16.Encode([]rune(str))
	if len(text) == 0 {
		// The null HSTRING is the empty string.
		return 0, nil
	}

	var h uintptr

	hr, _, _ := s.windowsCreateString.Call(uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)), uintptr(unsafe.Pointer(&h)))
	if err := callErr("making a string", hr); err != nil {
		return 0, err
	}

	return h, nil
}

func (s *winrt) deleteString(h uintptr) error {
	hr, _, _ := s.windowsDeleteString.Call(h)

	return callErr("freeing a string", hr)
}

func (s *winrt) stringOf(h uintptr) string {
	if h == 0 {
		return ""
	}

	var n uint32

	at, _, _ := s.windowsGetStringRawBuffer.Call(h, uintptr(unsafe.Pointer(&n)))
	if at == 0 || n == 0 {
		return ""
	}

	n = min(n, maxStringLength)
	text := make([]uint16, n)

	_, _, _ = s.moveMemory.Call(uintptr(unsafe.Pointer(&text[0])), at, uintptr(n)*2)

	return string(utf16.Decode(text))
}

func (s *winrt) write(dst uintptr, src []byte) {
	if len(src) == 0 {
		return
	}

	_, _, _ = s.moveMemory.Call(dst, uintptr(unsafe.Pointer(&src[0])), uintptr(len(src)))
}
