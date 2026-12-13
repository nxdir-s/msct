// Package appkit is the outbound adapter behind ports.OverlayWindow,
// ports.Clipboard and ports.Opener on macOS: the overlay window's level,
// collection behaviour and place (NSWindow), the application's activation policy
// (NSApplication), text on the clipboard (NSPasteboard) and a folder shown
// in the Finder (NSWorkspace).
//
// It is two platform pairs: window.go and desktop.go with shim_darwin.{h,m}
// on macOS, and window_other.go and desktop_other.go, which answer
// *valobj.ErrUnsupported, everywhere else. The window calls must be made on
// the main thread and refuse anything else; the overlay shell makes every
// call here through ebiten.RunOnMainThread.
package appkit

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// ErrNotMainThread is a window call made off the main thread, where AppKit
// may not be touched.
type ErrNotMainThread struct {
	// Op names the call.
	Op string
}

func (e *ErrNotMainThread) Error() string {
	return e.Op + " must be called on the main thread"
}

// ErrNoOverlayWindow is a window call (Raise, Place, TopLeft) made before
// the application has a window.
type ErrNoOverlayWindow struct{}

func (e *ErrNoOverlayWindow) Error() string {
	return "the application has no overlay window yet"
}

// ErrNoFolder is Open asked for a path that is not a folder on this
// machine.
type ErrNoFolder struct {
	Path string
	// Err is why, or nil when the path is there but is a file.
	Err error
}

func (e *ErrNoFolder) Error() string {
	if e.Err != nil {
		return "no folder '" + e.Path + "': " + e.Err.Error()
	}

	return "'" + e.Path + "' is not a folder"
}

func (e *ErrNoFolder) Unwrap() error {
	return e.Err
}

// ErrBadText is text the clipboard cannot hold: it has a zero byte in it.
type ErrBadText struct{}

func (e *ErrBadText) Error() string {
	return "the text has a zero byte in it"
}

// Adapter implements ports.OverlayWindow, ports.Clipboard and ports.Opener
// over AppKit.
type Adapter struct {
	logger *slog.Logger
	// pasteboard is the pasteboard SetText writes to: empty for the
	// general one, the clipboard.
	pasteboard string
}

type Option func(a *Adapter)

func NewAdapter(logger *slog.Logger, opts ...Option) *Adapter {
	adapter := &Adapter{
		logger: logger,
	}

	for i := range opts {
		opts[i](adapter)
	}

	return adapter
}

// Raise puts msct's window above the windows on layer aboveLayer, and never
// below the floating level an "always on top" window has. It also makes the
// window join every Space, sit beside a full-screen window and stay put in
// Mission Control. Ebitengine's SetWindowFloating puts the level back to
// floating, so Raise is called again after it.
//
// It returns *ErrNotMainThread off the main thread and *ErrNoOverlayWindow
// before the window exists.
func (a *Adapter) Raise(aboveLayer int) error {
	level, err := raise(aboveLayer)
	if err != nil {
		return err
	}

	a.logger.Debug("overlay window raised", slog.Int("above_layer", aboveLayer), slog.Int("level", level))

	return nil
}

// Place puts the top-left corner of msct's window at topLeft, in global
// points from the main display's top left, the window server's coordinates
// (valobj.Dock's). AppKit counts from the main display's bottom left, so y
// is flipped against the first screen's frame.
//
// It returns *ErrNotMainThread off the main thread and *ErrNoOverlayWindow
// before the window exists.
func (a *Adapter) Place(at valobj.PointF) error {
	return place(at)
}

// TopLeft is where the top-left corner of msct's window is, in the global
// points Place takes.
//
// It returns *ErrNotMainThread off the main thread and *ErrNoOverlayWindow
// before the window exists.
func (a *Adapter) TopLeft() (valobj.PointF, error) {
	return topLeft()
}

// SetActivation chooses the application's activation policy: accessory (no
// Dock icon and no menu bar) or regular. Ebitengine sets regular when it
// starts, so this is called after the window exists.
//
// It returns *ErrNotMainThread off the main thread.
func (a *Adapter) SetActivation(accessory bool) error {
	if err := setActivation(accessory); err != nil {
		return err
	}

	a.logger.Debug("activation policy set", slog.Bool("accessory", accessory))

	return nil
}

// Alert shows a warning with title and text and an OK button, and returns
// when it is closed or after wait. It is not part of a port: the
// composition root uses it for what must be said before the overlay exists
// (msct running already), when nobody may be watching standard error.
//
// It returns *ErrNotMainThread off the main thread.
func (a *Adapter) Alert(title, text string, wait time.Duration) error {
	return alert(title, text, wait)
}

// SetText puts text on the clipboard, replacing what was there.
func (a *Adapter) SetText(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if strings.ContainsRune(text, 0) {
		return &ErrBadText{}
	}

	return setPasteboard(a.pasteboard, text)
}

// Open shows the folder at path in the Finder. It returns *ErrNoFolder for
// a path that is not a folder; nothing is opened then.
func (a *Adapter) Open(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := folder(path); err != nil {
		return err
	}

	return openFolder(path)
}

// folder is nil when path is a folder.
func folder(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return &ErrNoFolder{Path: path, Err: err}
	}

	if !info.IsDir() {
		return &ErrNoFolder{Path: path}
	}

	return nil
}

// levelAbove is the window level that sits above layer: one more, and at
// least floor, the floating level.
func levelAbove(layer, floor int) int {
	if layer+1 > floor {
		return layer + 1
	}

	return floor
}
