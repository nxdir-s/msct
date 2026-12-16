package winhotkey

import "time"

// The Win32 structures and constants the registrar passes to the system.
// They are written out here, in a file with no build tag, because
// golang.org/x/sys/windows builds on Windows only: the plain Go of the
// registrar, and its tests on every system, need them too. layout_test.go
// holds the structures to the sizes the Windows SDK documents for a 64-bit
// system (amd64 and arm64).

// msg is a MSG (GetMessageW, PeekMessageW).
type msg struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       point
	LPrivate uint32
}

// point is a POINT.
type point struct {
	X int32
	Y int32
}

const (
	// wmQuit is WM_QUIT: GetMessageW answers 0 for it, and the thread's
	// loop ends.
	wmQuit uint32 = 0x0012
	// wmHotkey is WM_HOTKEY: a registered hotkey was pressed; wParam is
	// its id.
	wmHotkey uint32 = 0x0312
	// wmUser is WM_USER, the message range PeekMessageW is asked about to
	// make the thread's queue.
	wmUser uint32 = 0x0400
	// wmWake is the registrar's own message, WM_APP: there are requests
	// waiting on the channel.
	wmWake uint32 = 0x8000

	// pmNoRemove is PeekMessageW's PM_NOREMOVE.
	pmNoRemove uintptr = 0x0000

	// errHotkeyAlreadyRegistered is ERROR_HOTKEY_ALREADY_REGISTERED:
	// another hotkey, of any application, has the keys.
	errHotkeyAlreadyRegistered int = 1409

	// maxID is the highest id an application may register a hotkey
	// under (RegisterHotKey: 0x0000 to 0xBFFF; msct's ids start at 1).
	maxID uint32 = 0xBFFF

	// pressQueue is how many presses wait for the gate before more are
	// dropped.
	pressQueue int = 8

	// waitFor is how long a request to the registrar's thread, its start
	// and its end are waited for.
	waitFor time.Duration = 2 * time.Second
)
