package winocr

// system is the Windows Runtime as the adapter uses it: combase's few
// functions and a call through an object's vtable. Each method is one or two
// system calls and makes no decision. system_windows.go is the real one,
// system_other.go answers *valobj.ErrUnsupported, and the tests use a
// fakeSystem. Which object is asked for what, through which slot, in which
// order, what is released when, and what the answers mean, is decided in
// plain Go in read.go.
//
// An object is the address of a COM interface pointer, held as a uintptr:
// it is the system's memory, never made a Go pointer. A string is an
// HSTRING, held the same way. Every Go pointer a call needs (an out value,
// an IID) is made inside the real system's methods, in the call expression
// itself. op names what was asked for in the *valobj.ErrPlatform of a call
// that fails, made by callErr from the call's HRESULT.
type system interface {
	// enterMTA is CoIncrementMTAUsage: the process's multithreaded
	// apartment is kept alive, and every thread that is in no apartment of
	// its own is in it. It answers the cookie leaveMTA gives back
	// (CoDecrementMTAUsage).
	enterMTA() (uintptr, error)
	leaveMTA(cookie uintptr) error

	// factory is RoGetActivationFactory: runtime class class's activation
	// factory, or its statics, as the interface iid.
	factory(class, iid string) (uintptr, error)
	// query is QueryInterface (slot 0): obj as the interface iid. The
	// answer is a reference of its own, released on its own.
	query(obj uintptr, iid string) (uintptr, error)
	// release is Release (slot 2). It has nothing to answer.
	release(obj uintptr)

	// call calls method slot of obj with args, and get the same with one
	// more argument, an out pointer to a pointer-sized value it answers: an
	// object, an HSTRING, an address, or a 32-bit number (an enumeration,
	// a UINT32, an HRESULT) in its low 32 bits. args are numbers and
	// objects, never Go pointers; there are at most four.
	call(op string, obj uintptr, slot int, args ...uintptr) error
	get(op string, obj uintptr, slot int, args ...uintptr) (uintptr, error)
	// rect calls method slot of obj with an out pointer to a
	// Windows.Foundation.Rect.
	rect(op string, obj uintptr, slot int) (bounds, error)

	// newString is WindowsCreateString, deleteString WindowsDeleteString
	// (for a string the adapter made, or one a method answered), and
	// stringOf the text of an HSTRING, copied out of the system's memory
	// (WindowsGetStringRawBuffer and RtlMoveMemory): empty for a null one.
	newString(s string) (uintptr, error)
	deleteString(h uintptr) error
	stringOf(h uintptr) string

	// write copies src to the system's memory at dst (RtlMoveMemory).
	write(dst uintptr, src []byte)
}

const (
	// maxArgs is the most arguments call and get pass before the out
	// pointer: CreateCopyFromBuffer's four.
	maxArgs int = 4

	// maxStringLength is the most UTF-16 code units stringOf copies out of
	// one HSTRING. A word is a few; a length past this is not believed.
	maxStringLength uint32 = 1 << 16
)
