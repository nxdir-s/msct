package gdi

// shooter is the system's side of the adapter: each method is a few system
// calls and makes no decision. shooter_windows.go is the real one,
// shooter_other.go answers *valobj.ErrUnsupported, and the tests use a
// fakeShooter. What is asked in which order, on which thread, and what the
// answers mean, is decided in plain Go in adapter.go.
//
// A window that is gone is *valobj.ErrNoWindow from any method that
// returns an error.
type shooter interface {
	// iconic is IsIconic: window h is minimised.
	iconic(h uintptr) bool
	// clientSize is the size of window h's client area (GetClientRect)
	// and windowSize the size of the whole window (GetWindowRect), in
	// pixels of the calling thread's DPI awareness.
	clientSize(h uintptr) (size, error)
	windowSize(h uintptr) (size, error)
	// print draws window h with the PrintWindow flags into a new top-down
	// 32-bit DIB section of the given size on a new memory DC, and copies
	// its pixels out: area.width*area.height*4 bytes, B, G, R, A, top row
	// first, the alpha as the system left it. The DC and the bitmap are
	// freed whatever happened. A FALSE from PrintWindow is
	// *valobj.ErrPlatform.
	print(h uintptr, area size, flags uint32) ([]uint8, error)
	// enterDPI sets the calling thread's DPI awareness context to window
	// h's (SetThreadDpiAwarenessContext with
	// GetWindowDpiAwarenessContext), and returns the context it replaced,
	// which leaveDPI puts back. It is *valobj.ErrUnsupported when user32
	// lacks either call.
	enterDPI(h uintptr) (uintptr, error)
	leaveDPI(old uintptr) error
	// windowDPI is window h's DPI (GetDpiForWindow), and monitorDPI the
	// effective DPI of the display h is mostly on (MonitorFromWindow and
	// GetDpiForMonitor). Each is *valobj.ErrUnsupported where the system
	// lacks the call.
	windowDPI(h uintptr) (uint32, error)
	monitorDPI(h uintptr) (uint32, error)
}

// size is a width and a height in pixels.
type size struct {
	width  int32
	height int32
}

// empty is true when there is not one pixel.
func (s size) empty() bool {
	return s.width <= 0 || s.height <= 0
}

// sizeOf is the size of a RECT.
func sizeOf(r rect) size {
	return size{width: r.Right - r.Left, height: r.Bottom - r.Top}
}

// picture is what one shot gave: the pixels, the size they are, the client
// area's size (the same unless the whole window was asked for), and the
// DPIs, 0 where not known.
type picture struct {
	pix    []uint8
	size   size
	client size

	windowDPI  uint32
	monitorDPI uint32
}

const (
	// detailMinimised and detailEmpty are the Detail of the
	// *valobj.ErrPlatform of a window that is not pictured.
	detailMinimised string = "the window is minimised"
	detailEmpty     string = "the window's client area is empty"
)
