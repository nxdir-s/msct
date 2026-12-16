// Package win32 is the outbound adapter behind ports.Windows,
// ports.OverlayWindow, ports.Clipboard and ports.Opener on Windows: the
// window list (EnumWindows) with each window's owner, title, layer and
// frame, one window's live bounds, the game window match, the window in
// front, and the doctor's extras (Candidates, DisplayScale, Describe); the
// overlay window's band, place and taskbar button (overlay.go), text on the
// clipboard (clipboard.go), a folder shown in Explorer and the alert
// (open.go).
//
// A window's ID is its handle (HWND) as a uint32. Its frame is its client
// area, not the whole window (domain.Rules.Window.MaxTitleBar is 0 on
// Windows, through internal/platformrules), in global points: Ebitengine's,
// each display's top left in pixels plus the offset divided by its scale
// (points.go). NewAdapter makes the process per-monitor DPI aware (v2), so
// that every answer is in real pixels.
//
// It is two platform pairs: desktop_windows.go and overlay_windows.go make
// the system calls on Windows, and desktop_other.go and overlay_other.go
// answer *valobj.ErrUnsupported everywhere else. Every decision is plain Go
// in the untagged files, behind the small desktop interface, and is tested
// on every system with a fake. The matching rule itself is plain Go in
// internal/windowmatch.
package win32

import (
	"context"
	"errors"
	"image"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/windowmatch"
)

// Adapter implements ports.Windows, ports.OverlayWindow, ports.Clipboard
// and ports.Opener over the Windows desktop. It may be called from several
// goroutines at once.
type Adapter struct {
	logger *slog.Logger
	desk   desktop
	// ownPID is msct's own process: its windows are never the game, and
	// the overlay window is one of them.
	ownPID int32
	// overlayClass is the overlay window's class: GLFW30.
	overlayClass string
	// pause is how long SetText waits before it tries the clipboard
	// again.
	pause time.Duration

	// mu guards descriptions and overlay, and is never held across a
	// system call. descriptions is each program's FileDescription by its
	// path, empty for a program that has none, so that each program's
	// version resource is read once; overlay is the overlay window's
	// handle once it was found, 0 before.
	mu           sync.Mutex
	descriptions map[string]string
	overlay      uintptr
}

type Option func(a *Adapter)

// WithOwnPID sets the process whose windows are never taken for the game,
// and among whose windows the overlay window is looked for. The default is
// this process.
func WithOwnPID(pid int32) Option {
	return func(a *Adapter) {
		a.ownPID = pid
	}
}

// NewAdapter builds the adapter and makes this process per-monitor DPI aware
// (v2). When the process already has an awareness (from its manifest, or
// from GLFW), Windows refuses with ERROR_ACCESS_DENIED, which is fine; any
// other refusal is logged at debug level, and the answers are then in the
// pixels the system scales for this process.
func NewAdapter(logger *slog.Logger, opts ...Option) *Adapter {
	adapter := &Adapter{
		logger:       logger,
		ownPID:       int32(os.Getpid()),
		overlayClass: glfwClass,
		pause:        clipboardPause,
		descriptions: make(map[string]string),
	}

	for i := range opts {
		opts[i](adapter)
	}

	if adapter.desk == nil {
		adapter.desk = newDesktop(logger)
	}

	adapter.setAwareness()

	return adapter
}

// setAwareness makes the process per-monitor DPI aware (v2).
func (a *Adapter) setAwareness() {
	err := a.desk.setAwareness()
	if err == nil {
		return
	}

	var platform *valobj.ErrPlatform
	if errors.As(err, &platform) && platform.Code == errAccessDenied {
		return
	}

	a.logger.Debug("the process could not be made per-monitor DPI aware", slog.String("error", err.Error()))
}

// List returns every visible top-level window, front to back, without the
// shell's desktop window. A minimised or cloaked window is listed with
// OnScreen false. A window that goes away while it is being listed is left
// out, and so is one the system will not describe (logged at debug level).
func (a *Adapter) List(ctx context.Context) ([]entity.Window, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	handles, err := a.desk.windows()
	if err != nil {
		return nil, err
	}

	shell, err := a.desk.shell()
	if err != nil {
		return nil, err
	}

	monitors, err := a.monitors()
	if err != nil {
		return nil, err
	}

	paths := make(map[uint32]string)
	windows := make([]entity.Window, 0, len(handles))

	for i := range handles {
		h := handles[i]

		if h == shell || !a.desk.visible(h) {
			continue
		}

		f, err := a.facts(h)
		if err != nil {
			var gone *valobj.ErrNoWindow
			if !errors.As(err, &gone) {
				a.logger.DebugContext(ctx, "a window was left out of the list", slog.Uint64("id", uint64(idOf(h))),
					slog.String("error", err.Error()))
			}

			continue
		}

		w := windowOf(h, &f, monitors)
		w.Owner = a.owner(ctx, &f, paths)
		w.Title = f.title

		windows = append(windows, w)
	}

	return windows, nil
}

// Find returns the window match picks, or *valobj.ErrNoWindow. A window that
// is not on screen is only returned when no matching one is.
func (a *Adapter) Find(ctx context.Context, match valobj.WindowMatch) (*entity.Window, error) {
	windows, err := a.List(ctx)
	if err != nil {
		return nil, err
	}

	i, ok := windowmatch.Pick(windows, &match, a.ownPID)
	if !ok {
		return nil, &valobj.ErrNoWindow{}
	}

	return &windows[i], nil
}

// Bounds is window id as it is now: its frame (the client area, or the
// restored rectangle of a minimised window) in global points, its layer, its
// process and whether it is on screen, without its owner or title. A window
// that is gone is *valobj.ErrNoWindow.
func (a *Adapter) Bounds(ctx context.Context, id uint32) (*entity.Window, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if id == 0 {
		return nil, &valobj.ErrNoWindow{}
	}

	h := handleOf(id)

	f, err := a.facts(h)
	if err != nil {
		return nil, err
	}

	monitors, err := a.monitors()
	if err != nil {
		return nil, err
	}

	w := windowOf(h, &f, monitors)

	return &w, nil
}

// Candidates returns every window with what the rule made of it, for
// tools/doctor: the same list and the same choice as Find.
func (a *Adapter) Candidates(ctx context.Context, match valobj.WindowMatch) ([]windowmatch.Candidate, error) {
	windows, err := a.List(ctx)
	if err != nil {
		return nil, err
	}

	return windowmatch.Explain(windows, &match, a.ownPID), nil
}

// Frontmost returns the window in front (GetForegroundWindow), with its
// owner and title. There is *valobj.ErrNoWindow when no window is in front,
// as while the focus moves from one window to another.
func (a *Adapter) Frontmost(ctx context.Context) (*entity.Window, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	h, err := a.desk.foreground()
	if err != nil {
		return nil, err
	}

	if h == 0 {
		return nil, &valobj.ErrNoWindow{}
	}

	f, err := a.facts(h)
	if err != nil {
		return nil, err
	}

	monitors, err := a.monitors()
	if err != nil {
		return nil, err
	}

	w := windowOf(h, &f, monitors)
	w.Owner = a.owner(ctx, &f, make(map[uint32]string))
	w.Title = f.title

	return &w, nil
}

// DisplayScale returns the scale of the display w is mostly on (its DPI over
// 96): 1.5 at 150%. It is not part of ports.Windows; tools/doctor prints
// it. A window on no display is *valobj.ErrPlatform.
func (a *Adapter) DisplayScale(ctx context.Context, w *entity.Window) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	monitors, err := a.monitors()
	if err != nil {
		return 0, err
	}

	i, ok := monitorForPoints(monitors, valobj.RectF{X: w.X, Y: w.Y, W: w.Width, H: w.Height})
	if !ok {
		return 0, &valobj.ErrPlatform{Op: "display scale", Detail: "the window is on no display"}
	}

	return monitors[i].scale, nil
}

// Details is what tools/doctor prints of one window, beyond entity.Window.
type Details struct {
	// Class is the window's class, Exe its program's path (empty when
	// the process could not be opened) and Description the program's
	// FileDescription (empty when it has none).
	Class       string
	Exe         string
	Description string

	// Window is the whole window, Client its client area and Restored
	// where it comes back to when minimised, in screen pixels.
	Window   image.Rectangle
	Client   image.Rectangle
	Restored image.Rectangle

	Visible bool
	Iconic  bool
	Cloaked bool
	Topmost bool

	// Monitor is the display the window is mostly on, in pixels, and
	// Scale that display's scale.
	Monitor image.Rectangle
	Scale   float64

	// Awareness is this process's DPI awareness and WindowAwareness the
	// window's, as text: "per-monitor aware (v2)", "system aware",
	// "unaware", or why it is not known.
	Awareness       string
	WindowAwareness string
}

// Describe returns what tools/doctor prints of window id. A window that is
// gone is *valobj.ErrNoWindow.
func (a *Adapter) Describe(ctx context.Context, id uint32) (*Details, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if id == 0 {
		return nil, &valobj.ErrNoWindow{}
	}

	h := handleOf(id)

	f, err := a.facts(h)
	if err != nil {
		return nil, err
	}

	monitors, err := a.monitors()
	if err != nil {
		return nil, err
	}

	d := &Details{
		Class:           f.class,
		Window:          rectangle(f.outer),
		Client:          rectangle(f.client),
		Restored:        rectangle(restored(&f, monitors)),
		Visible:         f.visible,
		Iconic:          f.iconic,
		Cloaked:         f.cloaked,
		Topmost:         layerOf(&f) == valobj.LayerTopmost,
		Awareness:       a.awarenessText(0),
		WindowAwareness: a.awarenessText(h),
	}

	if i, ok := monitorFor(monitors, pixelFrame(&f, monitors)); ok {
		d.Monitor = rectangle(monitors[i].bounds)
		d.Scale = monitors[i].scale
	}

	path, err := a.desk.exePath(f.pid)
	if err != nil {
		a.logger.DebugContext(ctx, "the window's program is not known", slog.Uint64("pid", uint64(f.pid)),
			slog.String("error", err.Error()))

		return d, nil
	}

	d.Exe = path
	d.Description = a.description(ctx, path)

	return d, nil
}

// ScreenAccess reports whether the screen may be captured: always on
// Windows, which asks no permission.
func (a *Adapter) ScreenAccess(ctx context.Context, _ bool) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	return screenAccess()
}

// facts is what the system says of window h. The error of asking whether it
// is cloaked is logged at debug level, and the window then counts as not
// cloaked: a window is better shown than lost.
func (a *Adapter) facts(h uintptr) (windowFacts, error) {
	f, err := a.desk.window(h)
	if err != nil {
		return windowFacts{}, err
	}

	if f.cloakErr != nil {
		a.logger.Debug("whether a window is cloaked is not known", slog.Uint64("id", uint64(idOf(h))),
			slog.String("error", f.cloakErr.Error()))

		f.cloaked = false
	}

	return f, nil
}

// monitors is every display with its scale. A display whose DPI is not
// known counts as 100% (logged at debug level). No display at all is
// *valobj.ErrPlatform.
func (a *Adapter) monitors() ([]monitor, error) {
	facts, err := a.desk.monitors()
	if err != nil {
		return nil, err
	}

	if len(facts) == 0 {
		return nil, &valobj.ErrPlatform{Op: "display list", Detail: "there is no display"}
	}

	for i := range facts {
		if facts[i].dpiErr != nil {
			a.logger.Debug("a display's DPI is not known: taken as 96", slog.Int("display", i),
				slog.String("error", facts[i].dpiErr.Error()))
		}
	}

	return monitorsOf(facts), nil
}

// owner is a window's owner (ownerName). paths keeps each process's program
// path for one list; a process that cannot be opened (an elevated or a
// protected one) has none, and its windows are named by their class.
func (a *Adapter) owner(ctx context.Context, f *windowFacts, paths map[uint32]string) string {
	path, ok := paths[f.pid]
	if !ok {
		p, err := a.desk.exePath(f.pid)
		if err != nil {
			a.logger.DebugContext(ctx, "a window's program is not known: named by its class",
				slog.Uint64("pid", uint64(f.pid)), slog.String("error", err.Error()))
		} else {
			path = p
		}

		paths[f.pid] = path
	}

	if len(path) == 0 {
		return ownerName("", "", f.class)
	}

	return ownerName(a.description(ctx, path), path, f.class)
}

// description is the FileDescription of the program at path, empty when it
// has none, read once per path. A program whose version resource cannot be
// read has none (logged at debug level).
func (a *Adapter) description(ctx context.Context, path string) string {
	a.mu.Lock()
	text, ok := a.descriptions[path]
	a.mu.Unlock()

	if ok {
		return text
	}

	block, err := a.desk.versionInfo(path)
	if err != nil {
		a.logger.DebugContext(ctx, "a program has no version resource", slog.String("path", path),
			slog.String("error", err.Error()))
	} else {
		text, _ = fileDescription(block)
	}

	a.mu.Lock()
	a.descriptions[path] = text
	a.mu.Unlock()

	return text
}

// awarenessText is the DPI awareness of window h (of this process for 0) as
// Details has it.
func (a *Adapter) awarenessText(h uintptr) string {
	w, err := a.desk.awareness(h)
	if err != nil {
		return "not known: " + err.Error()
	}

	return w.String()
}

// rectangle is r as an image.Rectangle.
func rectangle(r rect) image.Rectangle {
	return image.Rect(int(r.Left), int(r.Top), int(r.Right), int(r.Bottom))
}
