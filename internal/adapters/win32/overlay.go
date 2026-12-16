package win32

import (
	"errors"
	"log/slog"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The overlay window: ports.OverlayWindow on Windows.
//
// The overlay is Ebitengine's window, which GLFW makes with the class
// GLFW30. GLFW also makes a hidden helper window of that class, titled
// "GLFW message window", so the overlay is this process's top-level GLFW30
// window with any other title. It is looked for among every top-level
// window, hidden ones included, because the shell places the window before
// it first shows it, and the handle is remembered while it is still a
// window.
//
// Every call here may be made on any goroutine; the shell makes them on the
// main thread, through ebiten.RunOnMainThread, which is the thread that owns
// the window, so that SetWindowPos does its work at once.

const (
	// placeTries is how many times Place puts the window down: once, and
	// once more when it landed elsewhere (a move onto a display of another
	// scale makes GLFW resize the window, and the system may shift it).
	placeTries int = 2
)

// WithOverlayClass sets the window class of the overlay window. The default
// is GLFW30, Ebitengine's; the tests use a test window's class.
func WithOverlayClass(class string) Option {
	return func(a *Adapter) {
		a.overlayClass = class
	}
}

// Raise puts the overlay window on the topmost band, above every window
// that is not "always on top" (SetWindowPos with HWND_TOPMOST), without
// moving it, sizing it or activating it. Windows has no window levels, so
// aboveLayer is not used: an "always on top" game shares the band, and the
// overlay, raised last, is above it. Ebitengine's SetWindowFloating does
// the same, so calling Raise after it changes nothing.
//
// It returns *ErrNoOverlayWindow before the window exists.
func (a *Adapter) Raise(aboveLayer int) error {
	h, err := a.overlayWindow()
	if err != nil {
		return err
	}

	if err := a.desk.setWindowPos(h, signed(hwndTopmost), 0, 0, swpNoMove|swpNoSize|swpNoActivate); err != nil {
		return err
	}

	a.logger.Debug("overlay window raised", slog.Int("above_layer", aboveLayer))

	return nil
}

// Place puts the overlay window's top-left corner at topLeft, in global
// points (points.go): in pixels on the display whose points hold it, or the
// nearest display. It reads the window's place back and puts it down once
// more when it landed elsewhere; when the second try lands elsewhere too,
// that is logged at debug level and the window is left where it is.
//
// It returns *ErrNoOverlayWindow before the window exists.
func (a *Adapter) Place(topLeft valobj.PointF) error {
	h, err := a.overlayWindow()
	if err != nil {
		return err
	}

	monitors, err := a.monitors()
	if err != nil {
		return err
	}

	at := toPixels(monitors, topLeft)

	var landed rect

	for range placeTries {
		if err := a.desk.setWindowPos(h, 0, at.X, at.Y, swpNoSize|swpNoZOrder|swpNoActivate); err != nil {
			return err
		}

		landed, err = a.desk.windowRect(h)
		if err != nil {
			return err
		}

		if landed.Left == at.X && landed.Top == at.Y {
			return nil
		}
	}

	a.logger.Debug("the overlay window landed elsewhere", slog.Int("x", int(at.X)), slog.Int("y", int(at.Y)),
		slog.Int("landed_x", int(landed.Left)), slog.Int("landed_y", int(landed.Top)))

	return nil
}

// TopLeft is where the overlay window's top-left corner is, in the global
// points Place takes (GetWindowRect, then toPoints).
//
// It returns *ErrNoOverlayWindow before the window exists.
func (a *Adapter) TopLeft() (valobj.PointF, error) {
	h, err := a.overlayWindow()
	if err != nil {
		return valobj.PointF{}, err
	}

	r, err := a.desk.windowRect(h)
	if err != nil {
		return valobj.PointF{}, err
	}

	monitors, err := a.monitors()
	if err != nil {
		return valobj.PointF{}, err
	}

	return toPoints(monitors, r.Left, r.Top), nil
}

// SetActivation keeps the overlay window off the taskbar (accessory) or
// puts it back (regular). Windows has no activation policy; what it has is
// the tool window style, which a hidden window keeps when it is shown
// again, where Ebitengine's SkipTaskbar (ITaskbarList.DeleteTab) only lasts
// until then. The other extended style bits are kept: Ebitengine's click
// passthrough is WS_EX_TRANSPARENT and WS_EX_LAYERED on the same window.
// The change shows the next time the window is shown; the shell sets it
// while the window is still hidden.
//
// It returns *ErrNoOverlayWindow before the window exists.
func (a *Adapter) SetActivation(accessory bool) error {
	h, err := a.overlayWindow()
	if err != nil {
		return err
	}

	style, err := a.desk.exStyle(h)
	if err != nil {
		return err
	}

	want := activationStyle(style, accessory)
	if want != style {
		if err := a.desk.setExStyle(h, want); err != nil {
			return err
		}
	}

	a.logger.Debug("taskbar button set", slog.Bool("accessory", accessory))

	return nil
}

// activationStyle is the extended style ex with the overlay kept off the
// taskbar (accessory: WS_EX_TOOLWINDOW, without WS_EX_APPWINDOW, which
// would put it back) or on it (WS_EX_APPWINDOW, as GLFW makes it, without
// WS_EX_TOOLWINDOW). Every other bit stays as it is.
func activationStyle(ex uint32, accessory bool) uint32 {
	if accessory {
		return (ex | wsExToolWindow) &^ wsExAppWindow
	}

	return (ex &^ wsExToolWindow) | wsExAppWindow
}

// overlayWindow is the overlay window's handle: the one found last time
// while it is still a window, else the one found now, else
// *ErrNoOverlayWindow.
func (a *Adapter) overlayWindow() (uintptr, error) {
	a.mu.Lock()
	h := a.overlay
	a.mu.Unlock()

	if h != 0 && a.desk.alive(h) {
		return h, nil
	}

	handles, err := a.desk.windows()
	if err != nil {
		return 0, err
	}

	for i := range handles {
		id, err := a.desk.identity(handles[i])
		if err != nil {
			var gone *valobj.ErrNoWindow
			if !errors.As(err, &gone) {
				a.logger.Debug("a window was passed over in the search for the overlay",
					slog.Uint64("id", uint64(idOf(handles[i]))), slog.String("error", err.Error()))
			}

			continue
		}

		if !isOverlay(&id, a.ownPID, a.overlayClass) {
			continue
		}

		a.mu.Lock()
		a.overlay = handles[i]
		a.mu.Unlock()

		return handles[i], nil
	}

	return 0, &ErrNoOverlayWindow{}
}

// isOverlay is true for the window of process pid with the given class that
// is not GLFW's message window.
func isOverlay(id *windowIdentity, pid int32, class string) bool {
	return int32(id.pid) == pid && id.class == class && id.title != glfwMessageTitle
}
