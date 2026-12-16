// Package winocr is the outbound adapter behind ports.TextRecognizer on
// Windows: Windows.Media.Ocr, the system's own text recognizer, over grey
// images. It reads the two pieces of free text, the map name and the class
// name, as adapters/vision does on macOS, and answers the same way: one
// string per picture, in order, empty where nothing was read, the words
// sorted by their left edge and joined with spaces.
//
// The Windows Runtime is reached by hand, without go-ole and without cgo:
// combase's RoGetActivationFactory and HSTRING functions, and calls through
// an object's vtable with syscall.SyscallN. The process's multithreaded
// apartment is kept alive with CoIncrementMTAUsage while the adapter holds
// its objects, so no thread is initialised for COM. The recognizer is made
// for en-US (WithLanguage), else for the user's profile languages; a
// Windows with neither is *ErrNoLanguage. Each picture is made a Bgra8
// SoftwareBitmap, with a margin of its own edge colour (WithPadding), through
// a Buffer whose bytes are written through IBufferByteAccess; RecognizeAsync
// is polled every millisecond for up to DefaultTimeout (WithTimeout), or the
// context's deadline, and cancelled when it does not answer.
//
// com.go holds every runtime class name, IID and vtable slot, each with the
// Windows SDK header it comes from; a value marked UNVERIFIED there has not
// been checked against the header. Every decision is plain Go in the
// untagged files (read.go: the order of the calls, what is released when,
// the polling; picture.go: the pixels; words.go: the line), behind the
// small system interface (system.go), and is tested on every system with a
// fake that counts every reference. The system calls are a platform pair:
// system_windows.go, and system_other.go, which answers
// *valobj.ErrUnsupported everywhere else.
package winocr
