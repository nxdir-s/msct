package win32

import (
	"strings"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// desktop is the system's side of the adapter: each method is a few system
// calls and makes no decision. desktop_windows.go is the real one,
// desktop_other.go answers *valobj.ErrUnsupported, and the tests use a
// fakeDesktop. What the answers mean (which windows are listed, a window's
// owner, its frame in points) is decided in plain Go, in this file,
// points.go and adapter.go.
type desktop interface {
	// windows is every top-level window, front to back (EnumWindows).
	windows() ([]uintptr, error)
	// shell is the shell's desktop window (GetShellWindow), 0 when there
	// is none.
	shell() (uintptr, error)
	// foreground is the window in front (GetForegroundWindow), 0 when
	// there is none.
	foreground() (uintptr, error)
	// visible is IsWindowVisible.
	visible(h uintptr) bool
	// window is what the system says of window h. A window that is gone
	// is *valobj.ErrNoWindow.
	window(h uintptr) (windowFacts, error)
	// exePath is the full path of the program process pid runs.
	exePath(pid uint32) (string, error)
	// versionInfo is the version resource of the program at path
	// (GetFileVersionInfoW).
	versionInfo(path string) ([]byte, error)
	// monitors is every display.
	monitors() ([]monitorFacts, error)
	// awareness is the DPI awareness of window h, or of this process when
	// h is 0.
	awareness(h uintptr) (awareness, error)
	// setAwareness makes this process per-monitor DPI aware (v2).
	setAwareness() error

	// The overlay window (overlay.go).

	// identity is window h's process, class and title, whether it is
	// visible or not. A window that is gone is *valobj.ErrNoWindow.
	identity(h uintptr) (windowIdentity, error)
	// alive is IsWindow: h is still a window.
	alive(h uintptr) bool
	// exStyle is window h's extended style (GetWindowLongW, GWL_EXSTYLE),
	// and setExStyle replaces it (SetWindowLongW).
	exStyle(h uintptr) (uint32, error)
	setExStyle(h uintptr, style uint32) error
	// windowRect is window h's whole rectangle in screen pixels
	// (GetWindowRect).
	windowRect(h uintptr) (rect, error)
	// setWindowPos is SetWindowPos(h, after, x, y, 0, 0, flags).
	setWindowPos(h, after uintptr, x, y int32, flags uint32) error

	// The clipboard (clipboard.go). Between an openClipboard that worked
	// and closeClipboard, the clipboard is this process's alone.

	// openClipboard is OpenClipboard(owner), owner 0 for none.
	openClipboard(owner uintptr) error
	closeClipboard() error
	emptyClipboard() error
	// allocText copies text, UTF-16 with its ending zero, into a new
	// moveable global memory block (GlobalAlloc) and returns the block.
	allocText(text []uint16) (uintptr, error)
	// setClipboardText hands block to the clipboard as CF_UNICODETEXT
	// (SetClipboardData). Once it worked the block is the system's; when
	// it fails it is still the caller's, to free.
	setClipboardText(block uintptr) error
	// freeBlock is GlobalFree.
	freeBlock(block uintptr) error

	// Explorer and the message box (open.go).

	// explore shows the folder at path in Explorer (ShellExecuteW's
	// "explore").
	explore(path string) error
	// hasTimedMessageBox is true when user32 has MessageBoxTimeoutW.
	hasTimedMessageBox() bool
	// timedMessageBox is MessageBoxTimeoutW, which closes by itself after
	// millis milliseconds, and messageBox MessageBoxW.
	timedMessageBox(title, text string, flags, millis uint32) error
	messageBox(title, text string, flags uint32) error
}

// windowIdentity is a window's process, class and title: what tells the
// overlay window from the others.
type windowIdentity struct {
	pid   uint32
	class string
	title string
}

// windowFacts is what the system says of one window.
type windowFacts struct {
	pid     uint32
	visible bool
	iconic  bool
	cloaked bool
	// cloakErr is the error of asking DWM whether the window is cloaked;
	// cloaked is false when there is one.
	cloakErr error
	style    uint32
	exStyle  uint32
	class    string
	title    string
	// client is the client area in screen pixels (GetClientRect and
	// ClientToScreen), outer the whole window (GetWindowRect).
	client rect
	outer  rect
	// placement is GetWindowPlacement's: the restored rectangle of a
	// minimised window.
	placement windowPlacement
}

// monitorFacts is what the system says of one display.
type monitorFacts struct {
	bounds rect
	work   rect
	// dpi is the display's effective DPI, 0 when it could not be had, and
	// dpiErr why.
	dpi    uint32
	dpiErr error
}

// awareness is a DPI awareness: level is DPI_AWARENESS (-1 invalid,
// 0 unaware, 1 system aware, 2 per-monitor aware), and v2 is true for
// per-monitor aware v2.
type awareness struct {
	level int32
	v2    bool
}

// String names the awareness as tools/doctor prints it.
func (w awareness) String() string {
	switch {
	case w.level == 2 && w.v2:
		return "per-monitor aware (v2)"
	case w.level == 2:
		return "per-monitor aware"
	case w.level == 1:
		return "system aware"
	case w.level == 0:
		return "unaware"
	default:
		return "invalid"
	}
}

// onScreen is true for a window that shows: visible, not minimised and not
// cloaked (on another virtual desktop, or a suspended app's).
func onScreen(f *windowFacts) bool {
	return f.visible && !f.iconic && !f.cloaked
}

// layerOf is a window's layer: valobj.LayerTopmost for an "always on top"
// window, 0 for any other.
func layerOf(f *windowFacts) int {
	if f.exStyle&wsExTopmost != 0 {
		return valobj.LayerTopmost
	}

	return 0
}

// pixelFrame is the rectangle that is a window's frame, in pixels: its
// client area, or for a minimised window, which has none, the rectangle it
// comes back to (restored).
func pixelFrame(f *windowFacts, monitors []monitor) rect {
	if !f.iconic {
		return f.client
	}

	return restored(f, monitors)
}

// restored is the rectangle a minimised window comes back to, in screen
// pixels: the whole window, frame included, as GetWindowPlacement has it.
// That rectangle is in workspace coordinates (from the top left of the work
// area) unless the window is a tool window, so it is moved by the offset of
// its display's work area. A window that comes back maximised comes back to
// that work area.
func restored(f *windowFacts, monitors []monitor) rect {
	r := f.placement.NormalPosition

	i, ok := monitorFor(monitors, r)
	if !ok {
		return r
	}

	m := &monitors[i]

	if f.exStyle&wsExToolWindow == 0 {
		dx, dy := m.work.Left-m.bounds.Left, m.work.Top-m.bounds.Top
		r = rect{Left: r.Left + dx, Top: r.Top + dy, Right: r.Right + dx, Bottom: r.Bottom + dy}
	}

	if f.placement.Flags&wpfRestoreToMaximized != 0 {
		return m.work
	}

	return r
}

// windowOf is window h as entity.Window, without its owner or title: its
// frame in global points (pixelFrame, frameOf), its layer and whether it is
// on screen.
func windowOf(h uintptr, f *windowFacts, monitors []monitor) entity.Window {
	frame := frameOf(monitors, pixelFrame(f, monitors))

	return entity.Window{
		ID:       idOf(h),
		PID:      int32(f.pid),
		Layer:    layerOf(f),
		X:        frame.X,
		Y:        frame.Y,
		Width:    frame.W,
		Height:   frame.H,
		OnScreen: onScreen(f),
	}
}

// ownerName is a window's owner: its program's FileDescription, else the
// program's file name without ".exe", else (when the process could not be
// opened) the window's class.
func ownerName(description, path, class string) string {
	if text := strings.TrimSpace(description); len(text) != 0 {
		return text
	}

	if base := exeBase(path); len(base) != 0 {
		return base
	}

	return class
}

// exeBase is the file name at the end of a Windows path, without a final
// ".exe" in any case.
func exeBase(path string) string {
	base := path[strings.LastIndexAny(path, `\/`)+1:]

	if strings.HasSuffix(strings.ToLower(base), ".exe") {
		base = base[:len(base)-len(".exe")]
	}

	return base
}

// monitorsOf is the displays with their scales.
func monitorsOf(facts []monitorFacts) []monitor {
	monitors := make([]monitor, len(facts))

	for i := range facts {
		f := &facts[i]
		monitors[i] = monitor{bounds: f.bounds, work: f.work, scale: scaleOf(f.dpi)}
	}

	return monitors
}
