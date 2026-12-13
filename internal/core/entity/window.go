package entity

// Window is one window on the desktop as the window server lists it.
type Window struct {
	// ID is the window server's number for the window (a CGWindowID on
	// macOS). It is what ports.Capture takes.
	ID uint32
	// PID is the process that owns the window.
	PID int32
	// Owner is the owning application's name and Title the window's
	// title. Title is empty without the Screen Recording permission.
	Owner string
	Title string
	// Layer is the window's level; ordinary windows are on layer 0.
	Layer int

	// X, Y, Width and Height are the window's frame on the desktop in
	// points, title bar included, from the top left of the main display.
	X      float64
	Y      float64
	Width  float64
	Height float64

	// OnScreen is false for a minimised or hidden window.
	OnScreen bool
}
