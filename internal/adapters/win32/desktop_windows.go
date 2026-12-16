//go:build windows

package win32

import (
	"log/slog"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// system is the desktop on Windows: system calls, and no decision. The
// functions golang.org/x/sys/windows has are called through it; the rest
// through the procedures below, loaded from the system directory on first
// use. Procedures that older systems lack are looked up (Find) before they
// are called, since LazyProc.Call panics on a missing one.
type system struct {
	logger *slog.Logger

	// enumWindows and enumMonitors are the callbacks of EnumWindows and
	// EnumDisplayMonitors, made once here: the runtime allows a process
	// only so many callbacks.
	enumWindows  uintptr
	enumMonitors uintptr

	isIconic               *windows.LazyProc
	getWindowLong          *windows.LazyProc
	internalGetWindowText  *windows.LazyProc
	getClientRect          *windows.LazyProc
	clientToScreen         *windows.LazyProc
	getWindowRect          *windows.LazyProc
	getWindowPlacement     *windows.LazyProc
	enumDisplayMonitors    *windows.LazyProc
	getMonitorInfo         *windows.LazyProc
	setProcessDpiAwareness *windows.LazyProc
	processDpiAwareness    *windows.LazyProc
	windowDpiAwareness     *windows.LazyProc
	awarenessFromContext   *windows.LazyProc
	areContextsEqual       *windows.LazyProc
	getDpiForMonitor       *windows.LazyProc

	// The overlay window, the clipboard, Explorer and the message box
	// (overlay_windows.go).
	setWindowLong      *windows.LazyProc
	setWindowPosProc   *windows.LazyProc
	openClipboardProc  *windows.LazyProc
	closeClipboardProc *windows.LazyProc
	emptyClipboardProc *windows.LazyProc
	setClipboardData   *windows.LazyProc
	globalAlloc        *windows.LazyProc
	globalLock         *windows.LazyProc
	globalUnlock       *windows.LazyProc
	globalFree         *windows.LazyProc
	moveMemory         *windows.LazyProc
	shellExecute       *windows.LazyProc
	messageBoxTimeout  *windows.LazyProc
}

// handleList is what a callback collects: the windows or the displays, in
// the order the system gives them. EnumWindows and EnumDisplayMonitors hand
// it back to the callback as their last argument.
type handleList struct {
	handles []uintptr
}

// enumWindow is EnumWindows' callback: it keeps h and asks for the next.
func enumWindow(h windows.HWND, list *handleList) uintptr {
	list.handles = append(list.handles, uintptr(h))

	return 1
}

// enumMonitor is EnumDisplayMonitors' callback: it keeps the display and
// asks for the next.
func enumMonitor(monitor uintptr, _ uintptr, _ uintptr, list *handleList) uintptr {
	list.handles = append(list.handles, monitor)

	return 1
}

func newDesktop(logger *slog.Logger) desktop {
	user32 := windows.NewLazySystemDLL("user32.dll")
	shcore := windows.NewLazySystemDLL("shcore.dll")
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	shell32 := windows.NewLazySystemDLL("shell32.dll")

	return &system{
		logger:       logger,
		enumWindows:  windows.NewCallback(enumWindow),
		enumMonitors: windows.NewCallback(enumMonitor),

		isIconic:               user32.NewProc("IsIconic"),
		getWindowLong:          user32.NewProc("GetWindowLongW"),
		internalGetWindowText:  user32.NewProc("InternalGetWindowText"),
		getClientRect:          user32.NewProc("GetClientRect"),
		clientToScreen:         user32.NewProc("ClientToScreen"),
		getWindowRect:          user32.NewProc("GetWindowRect"),
		getWindowPlacement:     user32.NewProc("GetWindowPlacement"),
		enumDisplayMonitors:    user32.NewProc("EnumDisplayMonitors"),
		getMonitorInfo:         user32.NewProc("GetMonitorInfoW"),
		setProcessDpiAwareness: user32.NewProc("SetProcessDpiAwarenessContext"),
		processDpiAwareness:    user32.NewProc("GetDpiAwarenessContextForProcess"),
		windowDpiAwareness:     user32.NewProc("GetWindowDpiAwarenessContext"),
		awarenessFromContext:   user32.NewProc("GetAwarenessFromDpiAwarenessContext"),
		areContextsEqual:       user32.NewProc("AreDpiAwarenessContextsEqual"),
		getDpiForMonitor:       shcore.NewProc("GetDpiForMonitor"),

		setWindowLong:      user32.NewProc("SetWindowLongW"),
		setWindowPosProc:   user32.NewProc("SetWindowPos"),
		openClipboardProc:  user32.NewProc("OpenClipboard"),
		closeClipboardProc: user32.NewProc("CloseClipboard"),
		emptyClipboardProc: user32.NewProc("EmptyClipboard"),
		setClipboardData:   user32.NewProc("SetClipboardData"),
		globalAlloc:        kernel32.NewProc("GlobalAlloc"),
		globalLock:         kernel32.NewProc("GlobalLock"),
		globalUnlock:       kernel32.NewProc("GlobalUnlock"),
		globalFree:         kernel32.NewProc("GlobalFree"),
		moveMemory:         kernel32.NewProc("RtlMoveMemory"),
		shellExecute:       shell32.NewProc("ShellExecuteW"),
		messageBoxTimeout:  user32.NewProc("MessageBoxTimeoutW"),
	}
}

func (s *system) windows() ([]uintptr, error) {
	list := &handleList{}

	if err := windows.EnumWindows(s.enumWindows, unsafe.Pointer(list)); err != nil {
		return nil, callErr("listing the windows", 0, err)
	}

	return list.handles, nil
}

func (s *system) shell() (uintptr, error) {
	return uintptr(windows.GetShellWindow()), nil
}

func (s *system) foreground() (uintptr, error) {
	return uintptr(windows.GetForegroundWindow()), nil
}

func (s *system) visible(h uintptr) bool {
	return windows.IsWindowVisible(windows.HWND(h))
}

func (s *system) window(h uintptr) (windowFacts, error) {
	hwnd := windows.HWND(h)

	var f windowFacts

	if _, err := windows.GetWindowThreadProcessId(hwnd, &f.pid); err != nil {
		return windowFacts{}, callErr("reading the window's process", 0, err)
	}

	f.visible = windows.IsWindowVisible(hwnd)

	r1, _, _ := s.isIconic.Call(h)
	f.iconic = r1 != 0

	style, err := s.windowLong(h, gwlStyle)
	if err != nil {
		return windowFacts{}, err
	}

	f.style = style

	exStyle, err := s.windowLong(h, gwlExStyle)
	if err != nil {
		return windowFacts{}, err
	}

	f.exStyle = exStyle

	var cloaked uint32

	if err := windows.DwmGetWindowAttribute(hwnd, windows.DWMWA_CLOAKED, unsafe.Pointer(&cloaked),
		uint32(unsafe.Sizeof(cloaked))); err != nil {
		f.cloakErr = callErr("asking whether the window is cloaked", 0, err)
	}

	f.cloaked = cloaked != 0

	f.class, err = s.className(h)
	if err != nil {
		return windowFacts{}, err
	}

	f.title, err = s.title(h)
	if err != nil {
		return windowFacts{}, err
	}

	var client rect

	r1, _, e := s.getClientRect.Call(h, uintptr(unsafe.Pointer(&client)))
	if err := callErr("reading the window's client area", r1, e); err != nil {
		return windowFacts{}, err
	}

	var origin point

	r1, _, e = s.clientToScreen.Call(h, uintptr(unsafe.Pointer(&origin)))
	if err := callErr("placing the window's client area", r1, e); err != nil {
		return windowFacts{}, err
	}

	f.client = rect{Left: origin.X, Top: origin.Y, Right: origin.X + client.Right, Bottom: origin.Y + client.Bottom}

	r1, _, e = s.getWindowRect.Call(h, uintptr(unsafe.Pointer(&f.outer)))
	if err := callErr("reading the window's rectangle", r1, e); err != nil {
		return windowFacts{}, err
	}

	f.placement.Length = uint32(unsafe.Sizeof(f.placement))

	r1, _, e = s.getWindowPlacement.Call(h, uintptr(unsafe.Pointer(&f.placement)))
	if err := callErr("reading the window's placement", r1, e); err != nil {
		return windowFacts{}, err
	}

	return f, nil
}

// className is window h's class (GetClassNameW).
func (s *system) className(h uintptr) (string, error) {
	class := make([]uint16, maxClass)

	n, err := windows.GetClassName(windows.HWND(h), &class[0], int32(len(class)))
	if err != nil {
		return "", callErr("reading the window's class", 0, err)
	}

	return windows.UTF16ToString(class[:n]), nil
}

// title is window h's title (InternalGetWindowText, which never sends the
// window a message). Zero is the length of an empty title, so only a zero
// with an error code set is a failure.
func (s *system) title(h uintptr) (string, error) {
	title := make([]uint16, maxTitle)

	r1, _, e := s.internalGetWindowText.Call(h, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	if r1 == 0 && errnoOf(e) != 0 {
		return "", callErr("reading the window's title", 0, e)
	}

	return windows.UTF16ToString(title[:min(int(r1), len(title))]), nil
}

// windowLong is GetWindowLongW(h, index). Zero is a value it may have, so
// only a zero with an error code set is a failure (the runtime clears the
// last error before each call).
func (s *system) windowLong(h uintptr, index int32) (uint32, error) {
	r1, _, e := s.getWindowLong.Call(h, signed(index))
	if r1 == 0 && errnoOf(e) != 0 {
		return 0, callErr("reading the window's style", 0, e)
	}

	return uint32(r1), nil
}

func (s *system) exePath(pid uint32) (path string, err error) {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", callErr("opening the process", 0, err)
	}

	// A close that fails is the error when nothing else failed, and is
	// logged when something did.
	defer func() {
		closeErr := windows.CloseHandle(process)
		if closeErr == nil {
			return
		}

		if err == nil {
			err = callErr("closing the process", 0, closeErr)

			return
		}

		s.logger.Warn("closing a process handle failed", slog.String("error", closeErr.Error()))
	}()

	name := make([]uint16, maxPath)
	size := uint32(len(name))

	if err := windows.QueryFullProcessImageName(process, 0, &name[0], &size); err != nil {
		return "", callErr("reading the process's program", 0, err)
	}

	return windows.UTF16ToString(name[:size]), nil
}

func (s *system) versionInfo(path string) ([]byte, error) {
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil {
		return nil, callErr("sizing the version resource", 0, err)
	}

	block := make([]byte, size)

	if err := windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&block[0])); err != nil {
		return nil, callErr("reading the version resource", 0, err)
	}

	return block, nil
}

func (s *system) monitors() ([]monitorFacts, error) {
	list := &handleList{}

	r1, _, e := s.enumDisplayMonitors.Call(0, 0, s.enumMonitors, uintptr(unsafe.Pointer(list)))
	if err := callErr("listing the displays", r1, e); err != nil {
		return nil, err
	}

	facts := make([]monitorFacts, 0, len(list.handles))

	for i := range list.handles {
		m := list.handles[i]

		info := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}

		r1, _, e := s.getMonitorInfo.Call(m, uintptr(unsafe.Pointer(&info)))
		if err := callErr("reading a display", r1, e); err != nil {
			return nil, err
		}

		f := monitorFacts{bounds: info.Monitor, work: info.Work}

		dpi, err := s.monitorDPI(m)
		if err != nil {
			f.dpiErr = err
		} else {
			f.dpi = dpi
		}

		facts = append(facts, f)
	}

	return facts, nil
}

// monitorDPI is the effective DPI of display m (GetDpiForMonitor, Windows
// 8.1 and later).
func (s *system) monitorDPI(m uintptr) (uint32, error) {
	if err := s.getDpiForMonitor.Find(); err != nil {
		return 0, &valobj.ErrUnsupported{Feature: "GetDpiForMonitor"}
	}

	var x, y uint32

	hr, _, _ := s.getDpiForMonitor.Call(m, mdtEffectiveDPI, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)))
	if hr != 0 {
		return 0, callErr("reading a display's DPI", 0, syscall.Errno(uint32(hr)))
	}

	return x, nil
}

func (s *system) awareness(h uintptr) (awareness, error) {
	for _, p := range []*windows.LazyProc{s.processDpiAwareness, s.windowDpiAwareness, s.awarenessFromContext, s.areContextsEqual} {
		if err := p.Find(); err != nil {
			return awareness{}, &valobj.ErrUnsupported{Feature: p.Name}
		}
	}

	var context uintptr

	if h == 0 {
		r1, _, e := s.processDpiAwareness.Call(0)
		if err := callErr("reading the process's DPI awareness", r1, e); err != nil {
			return awareness{}, err
		}

		context = r1
	} else {
		r1, _, e := s.windowDpiAwareness.Call(h)
		if err := callErr("reading the window's DPI awareness", r1, e); err != nil {
			return awareness{}, err
		}

		context = r1
	}

	level, _, _ := s.awarenessFromContext.Call(context)
	v2, _, _ := s.areContextsEqual.Call(context, signed(contextPerMonitorV2))

	return awareness{level: int32(level), v2: v2 != 0}, nil
}

func (s *system) setAwareness() error {
	if err := s.setProcessDpiAwareness.Find(); err != nil {
		return &valobj.ErrUnsupported{Feature: "SetProcessDpiAwarenessContext"}
	}

	r1, _, e := s.setProcessDpiAwareness.Call(signed(contextPerMonitorV2))

	return callErr("setting the DPI awareness", r1, e)
}

func screenAccess() (bool, error) {
	return true, nil
}
