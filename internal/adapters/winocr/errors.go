package winocr

import (
	"strconv"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// ErrBadImage is a picture whose size and pixels do not agree.
type ErrBadImage struct {
	// Index is the picture's place in the batch.
	Index int
}

func (e *ErrBadImage) Error() string {
	return "image " + strconv.Itoa(e.Index) + " is empty or shorter than its size says"
}

// ErrNoLanguage is a Windows with no OCR language the adapter can use:
// neither the language it asked for (WithLanguage, en-US by default) nor any
// of the user's profile languages has its recognizer installed. The
// recognizer comes with the language's optional "Optical character
// recognition" feature (Settings, Time & language, Language & region).
// domain.TextReader pauses on it, as on any failure: the map name and the
// class are not read, and every other reader keeps working.
type ErrNoLanguage struct {
	// Language is the tag asked for first, empty when only the profile's
	// languages were tried.
	Language string
}

func (e *ErrNoLanguage) Error() string {
	if len(e.Language) == 0 {
		return "no Windows OCR language is installed for the user's languages"
	}

	return "no Windows OCR language is installed for " + e.Language + " or the user's languages"
}

// The HRESULTs the adapter names. A failure HRESULT has its top bit set.
const (
	hrNotImplemented     uint32 = 0x80004001 // E_NOTIMPL
	hrNoInterface        uint32 = 0x80004002 // E_NOINTERFACE
	hrPointer            uint32 = 0x80004003 // E_POINTER
	hrAbort              uint32 = 0x80004004 // E_ABORT
	hrFail               uint32 = 0x80004005 // E_FAIL
	hrBounds             uint32 = 0x8000000B // E_BOUNDS
	hrIllegalStateChange uint32 = 0x8000000D // E_ILLEGAL_STATE_CHANGE
	hrIllegalMethodCall  uint32 = 0x8000000E // E_ILLEGAL_METHOD_CALL
	hrWrongThread        uint32 = 0x8001010E // RPC_E_WRONG_THREAD
	hrClassNotRegistered uint32 = 0x80040154 // REGDB_E_CLASSNOTREG
	hrNotInitialized     uint32 = 0x800401F0 // CO_E_NOTINITIALIZED
	hrAccessDenied       uint32 = 0x80070005 // E_ACCESSDENIED
	hrOutOfMemory        uint32 = 0x8007000E // E_OUTOFMEMORY
	hrInvalidArgument    uint32 = 0x80070057 // E_INVALIDARG
	hrCancelled          uint32 = 0x800704C7 // HRESULT_FROM_WIN32(ERROR_CANCELLED)
)

// callErr is the error of a call that answered the HRESULT hr. Every call
// the adapter makes, of combase or of an object's vtable, answers one, so
// the errno that LazyProc.Call and syscall.SyscallN also leave is never
// read. An HRESULT is 32 bits; the upper half of the register it comes back
// in is not part of it, and is dropped.
//
// A success (the top bit clear: S_OK, S_FALSE) gives nil. A failure is
// *valobj.ErrPlatform with the HRESULT in Code and, in Detail, the HRESULT
// in hexadecimal and what it means when the adapter knows it.
func callErr(op string, hr uintptr) error {
	code := uint32(hr)
	if int32(code) >= 0 {
		return nil
	}

	return &valobj.ErrPlatform{Op: op, Code: int(code), Detail: describe(code)}
}

// describe is an HRESULT in hexadecimal, and what it means when the
// adapter knows it.
func describe(code uint32) string {
	hexCode := "0x" + strconv.FormatUint(uint64(code), 16)

	meaning := ""

	switch code {
	case hrNotImplemented:
		meaning = "not implemented"
	case hrNoInterface:
		meaning = "no such interface"
	case hrPointer:
		meaning = "a pointer that is not valid"
	case hrAbort:
		meaning = "aborted"
	case hrFail:
		meaning = "unspecified failure"
	case hrBounds:
		meaning = "out of bounds"
	case hrIllegalStateChange:
		meaning = "an illegal state change"
	case hrIllegalMethodCall:
		meaning = "a method called at an unexpected time"
	case hrWrongThread:
		meaning = "called on the wrong thread"
	case hrClassNotRegistered:
		meaning = "the class is not registered"
	case hrNotInitialized:
		meaning = "COM is not initialised on this thread"
	case hrAccessDenied:
		meaning = "access denied"
	case hrOutOfMemory:
		meaning = "out of memory"
	case hrInvalidArgument:
		meaning = "an invalid argument"
	case hrCancelled:
		meaning = "cancelled"
	}

	if len(meaning) == 0 {
		return hexCode
	}

	return hexCode + ", " + meaning
}
