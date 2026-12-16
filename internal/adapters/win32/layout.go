package win32

// The Win32 structures and constants the adapter passes to the system. They
// are written out here, in a file with no build tag, because
// golang.org/x/sys/windows builds on Windows only: the plain Go of the
// adapter, and its tests on every system, need them too. layout_test.go
// holds each structure's size to the one the Windows SDK documents, which is
// the same on amd64 and arm64 (none of them holds a pointer).

// rect is a RECT: a rectangle in pixels, right and bottom excluded.
type rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

// width and height are the rectangle's size in pixels.
func (r rect) width() int32 {
	return r.Right - r.Left
}

func (r rect) height() int32 {
	return r.Bottom - r.Top
}

// point is a POINT, in pixels.
type point struct {
	X int32
	Y int32
}

// windowPlacement is a WINDOWPLACEMENT (GetWindowPlacement). NormalPosition
// is the window's restored rectangle, in workspace coordinates unless the
// window has WS_EX_TOOLWINDOW.
type windowPlacement struct {
	Length         uint32
	Flags          uint32
	ShowCmd        uint32
	MinPosition    point
	MaxPosition    point
	NormalPosition rect
}

// monitorInfo is a MONITORINFO (GetMonitorInfoW): the display's whole
// rectangle and its work area (without the taskbar), in pixels.
type monitorInfo struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

const (
	// gwlStyle and gwlExStyle are GetWindowLongW's GWL_STYLE and
	// GWL_EXSTYLE.
	gwlStyle   int32 = -16
	gwlExStyle int32 = -20

	// wsExTopmost is WS_EX_TOPMOST, an "always on top" window, and
	// wsExToolWindow WS_EX_TOOLWINDOW.
	wsExTopmost    uint32 = 0x00000008
	wsExToolWindow uint32 = 0x00000080

	// wpfRestoreToMaximized is WINDOWPLACEMENT's WPF_RESTORETOMAXIMIZED: a
	// minimised window that comes back maximised.
	wpfRestoreToMaximized uint32 = 0x0002

	// mdtEffectiveDPI is GetDpiForMonitor's MDT_EFFECTIVE_DPI.
	mdtEffectiveDPI uintptr = 0

	// contextPerMonitorV2 is DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2, a
	// pseudo handle of -4.
	contextPerMonitorV2 int32 = -4

	// baseDPI is the DPI of a display at 100%: a scale of 1.
	baseDPI float64 = 96

	// maxClass, maxTitle and maxPath are the buffer lengths, in UTF-16
	// units, for a window class (256 is the system's limit), a title and an
	// exe path (the long path limit).
	maxClass int = 256
	maxTitle int = 512
	maxPath  int = 32768
)

// The overlay window, the clipboard, Explorer and the message box.
const (
	// wsExAppWindow is WS_EX_APPWINDOW, which GLFW gives its windows and
	// which puts a window on the taskbar even when it is a tool window.
	wsExAppWindow uint32 = 0x00040000

	// hwndTopmost is SetWindowPos's HWND_TOPMOST, a pseudo handle of -1.
	hwndTopmost int32 = -1

	// swpNoSize, swpNoMove, swpNoZOrder and swpNoActivate are SetWindowPos's
	// SWP_NOSIZE, SWP_NOMOVE, SWP_NOZORDER and SWP_NOACTIVATE.
	swpNoSize     uint32 = 0x0001
	swpNoMove     uint32 = 0x0002
	swpNoZOrder   uint32 = 0x0004
	swpNoActivate uint32 = 0x0010

	// cfUnicodeText is the clipboard format CF_UNICODETEXT: UTF-16 text
	// that ends in a zero.
	cfUnicodeText uintptr = 13
	// gmemMoveable is GlobalAlloc's GMEM_MOVEABLE, which the clipboard
	// needs.
	gmemMoveable uintptr = 0x0002

	// swShowNormal is ShellExecuteW's SW_SHOWNORMAL.
	swShowNormal uintptr = 1
	// shellExecuteOK is the least ShellExecuteW answers on success; 32 and
	// below are its error codes.
	shellExecuteOK uintptr = 32

	// mbIconWarning, mbSetForeground and mbTopmost are MessageBoxW's
	// MB_ICONWARNING, MB_SETFOREGROUND and MB_TOPMOST; MB_OK is 0.
	mbIconWarning   uint32 = 0x00000030
	mbSetForeground uint32 = 0x00010000
	mbTopmost       uint32 = 0x00040000

	// glfwClass is the window class of GLFW's windows, Ebitengine's among
	// them, and glfwMessageTitle the title of the hidden helper window GLFW
	// makes with that class.
	glfwClass        string = "GLFW30"
	glfwMessageTitle string = "GLFW message window"
)

// Windows error codes the adapter tells apart.
const (
	// errAccessDenied is ERROR_ACCESS_DENIED. SetProcessDpiAwarenessContext
	// answers it when the awareness was set already (by the manifest, or
	// by GLFW).
	errAccessDenied int = 5
	// errInvalidWindowHandle is ERROR_INVALID_WINDOW_HANDLE: the window is
	// gone.
	errInvalidWindowHandle int = 1400
	// rpcChangedMode is RPC_E_CHANGED_MODE: COM was started on this thread
	// in the other apartment model already, which ShellExecuteW can live
	// with.
	rpcChangedMode uint32 = 0x80010106
)

// signed is v as a pointer-sized argument, sign-extended as Windows expects
// of a negative int or of a 32-bit handle on a 64-bit system.
func signed(v int32) uintptr {
	return uintptr(v)
}

// handleOf is the window handle behind a window ID. The ID is the handle's
// low 32 bits (handles fit in 32 bits so that 32-bit processes can share
// them), and Windows sign-extends a handle that comes back to 64 bits.
func handleOf(id uint32) uintptr {
	return signed(int32(id))
}

// idOf is the window ID of a window handle: its low 32 bits.
func idOf(h uintptr) uint32 {
	return uint32(h)
}
