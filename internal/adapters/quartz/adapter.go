// Package quartz is the outbound adapter behind ports.Windows on macOS:
// the window list with owner, title, layer and bounds
// (CGWindowListCopyWindowInfo), one window's live bounds
// (CGWindowListCreateDescriptionFromArray), the game window match, the
// frontmost application, and the Screen Recording permission check and
// request (CGPreflightScreenCaptureAccess, CGRequestScreenCaptureAccess).
//
// It is a platform pair: windows.go with shim_darwin.{h,m} on macOS, and
// windows_other.go, which answers *valobj.ErrUnsupported, everywhere else.
// The matching rule itself is plain Go in internal/windowmatch.
package quartz

import (
	"context"
	"log/slog"
	"os"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/windowmatch"
)

// Adapter implements ports.Windows over the macOS window server.
type Adapter struct {
	logger *slog.Logger
	// ownPID is the process whose windows are never the game: msct's own.
	ownPID int32
}

type Option func(a *Adapter)

// WithOwnPID sets the process whose windows are never taken for the game.
// The default is this process.
func WithOwnPID(pid int32) Option {
	return func(a *Adapter) {
		a.ownPID = pid
	}
}

func NewAdapter(logger *slog.Logger, opts ...Option) *Adapter {
	adapter := &Adapter{
		logger: logger,
		ownPID: int32(os.Getpid()),
	}

	for i := range opts {
		opts[i](adapter)
	}

	return adapter
}

// List returns every window the window server knows, minimised and hidden
// ones included (OnScreen is false for those), without the desktop's own
// elements. Windows on screen come first, front to back.
func (a *Adapter) List(ctx context.Context) ([]entity.Window, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return listWindows(false)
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

// Bounds is window id as the window server has it now: its frame, layer,
// process and whether it is on screen, without its owner or title. Only
// that window is asked for (CGWindowListCreateDescriptionFromArray), so it
// costs far less than List and may be asked several times a second. A
// window that is gone is *valobj.ErrNoWindow.
func (a *Adapter) Bounds(ctx context.Context, id uint32) (*entity.Window, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if id == 0 {
		return nil, &valobj.ErrNoWindow{}
	}

	return windowBounds(id)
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

// Frontmost returns the frontmost application's window: of its windows on
// screen, the one in front. An application with no window on screen comes
// back with only PID and Owner set. There is *valobj.ErrNoWindow when no
// application is frontmost.
//
// The frontmost application is NSWorkspace's, which follows changes only in a
// process that runs the main run loop (the overlay does). A plain command
// line process sees the application that was frontmost when it first asked.
func (a *Adapter) Frontmost(ctx context.Context) (*entity.Window, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	app, err := frontmostApp()
	if err != nil {
		return nil, err
	}

	if app.pid == 0 {
		return nil, &valobj.ErrNoWindow{}
	}

	windows, err := listWindows(true)
	if err != nil {
		return nil, err
	}

	for i := range windows {
		if windows[i].PID == app.pid && windows[i].Layer >= 0 {
			return &windows[i], nil
		}
	}

	return &entity.Window{PID: app.pid, Owner: app.name}, nil
}

// ScreenAccess reports whether the screen may be captured. With request true
// it asks macOS for the Screen Recording permission when it is missing: the
// system shows its prompt the first time only, and a grant reaches only
// processes started after it.
func (a *Adapter) ScreenAccess(ctx context.Context, request bool) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	return screenAccess(request)
}

// DisplayScale returns the backing pixels per point of the display w is on:
// 2 on a Retina display, 1 otherwise. It is not part of ports.Windows;
// tools/doctor prints it.
func (a *Adapter) DisplayScale(ctx context.Context, w *entity.Window) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	return displayScale(w)
}

// app is a running application as frontmostApp reports it.
type app struct {
	pid  int32
	name string
}
