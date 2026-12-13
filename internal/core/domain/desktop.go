package domain

import (
	"context"
	"errors"
	"math"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// Desktop is the few things the overlay asks of the desktop around it: the
// windows that could be the game ("Pick window"), where to dock on the
// game's window (its live bounds, its client area, the free strip right of
// the game's interface, and the layer to sit above), text on the clipboard,
// and the data folder in the file manager. It holds ports.Windows,
// ports.Clipboard and ports.Opener and no state of its own, so it may be
// called from any goroutine; Copy and OpenDataFolder reach AppKit and are
// called on the main thread by the overlay. It implements ports.Desktop.
type Desktop struct {
	rules     Rules
	area      *ClientArea
	layout    *UILayout
	windows   ports.Windows
	clipboard ports.Clipboard
	opener    ports.Opener
	dataDir   string
	// own is the process whose windows are never offered: msct's own.
	// Zero offers every window.
	own int32
}

// DesktopOption sets one optional part of a Desktop.
type DesktopOption func(d *Desktop)

// WithOwnProcess names the process whose windows are left out of Windows:
// msct itself.
func WithOwnProcess(pid int32) DesktopOption {
	return func(d *Desktop) {
		d.own = pid
	}
}

// NewDesktop builds the desktop over its three ports. dataDir is the folder
// OpenDataFolder shows.
func NewDesktop(rules Rules, windows ports.Windows, clipboard ports.Clipboard, opener ports.Opener, dataDir string, opts ...DesktopOption) *Desktop {
	d := &Desktop{
		rules:     rules,
		area:      NewClientArea(rules),
		layout:    NewUILayout(rules),
		windows:   windows,
		clipboard: clipboard,
		opener:    opener,
		dataDir:   dataDir,
	}

	for i := range opts {
		opts[i](d)
	}

	return d
}

// Windows lists the windows that could be picked as the game: not msct's
// own, not below the layer of ordinary windows, not smaller than the game
// window rule allows, and with an application or a title to show. The
// windows on screen come first, in the window server's order.
func (d *Desktop) Windows(ctx context.Context) ([]entity.Window, error) {
	all, err := d.windows.List(ctx)
	if err != nil {
		return nil, err
	}

	match := &d.rules.Window.Match
	out := make([]entity.Window, 0, len(all))

	for pass := range 2 {
		for i := range all {
			w := &all[i]

			if w.OnScreen != (pass == 0) {
				continue
			}

			if w.Layer < 0 || (d.own != 0 && w.PID == d.own) || w.Width < match.MinWidth || w.Height < match.MinHeight {
				continue
			}

			if len(w.Owner) == 0 && len(w.Title) == 0 {
				continue
			}

			out = append(out, *w)
		}
	}

	return out, nil
}

// Dock is where the overlay docks on the game's window: the window game
// names (the one the engine last found), measured from its live bounds
// (ports.Windows.Bounds), so that it follows a window being moved or
// resized between two looks. A game that is not running, or whose window is
// gone, is a Dock with Found false; only a failing window server is an
// error.
//
// The client area is the live frame without the title bar, measured on the
// live size (ClientArea.Measure), or, for a window that holds no known
// resolution, without the black bands the engine cut off the last picture.
// The game's interface is centred on its bottom edge, HUDRight design
// pixels to the right and HUDTop up (Rules.Layout), at Dock.Scale points per
// design pixel:
//
//   - the UI scale the readers matched (GameGeometry.Measured) over the
//     readers' pixels per point, while the client area is as tall as it was
//     measured at;
//   - after a resize, the measured "UI Size" applied to the new height:
//     Ideal's whole step, or Default's scale;
//   - with the mode unknown, or nothing measured yet, Default's scale (the
//     first of UILayout's two main pairs; the hedge steps are never taken).
//     That is 1 at 1366 x 768.
func (d *Desktop) Dock(ctx context.Context, game valobj.GameGeometry) (*valobj.Dock, error) {
	if game.WindowID == 0 {
		return &valobj.Dock{}, nil
	}

	w, err := d.windows.Bounds(ctx, game.WindowID)

	var gone *valobj.ErrNoWindow

	if errors.As(err, &gone) {
		return &valobj.Dock{}, nil
	}

	if err != nil {
		return nil, err
	}

	if w == nil {
		return &valobj.Dock{}, nil
	}

	dock := &valobj.Dock{
		Found:    true,
		OnScreen: w.OnScreen,
		Layer:    w.Layer,
		Window:   valobj.RectF{X: w.X, Y: w.Y, W: w.Width, H: w.Height},
	}

	client := dock.Window

	if area, ok := d.area.Measure(w.Width, w.Height); ok {
		client.Y += area.Top
		client.H -= area.Top
	} else if bands := game.Bands; bands.Top >= 0 && bands.Bottom >= 0 && bands.Top+bands.Bottom < client.H/2 {
		client.Y += bands.Top
		client.H -= bands.Top + bands.Bottom
	}

	layout := &d.rules.Layout

	dock.Client = client
	dock.Scale = d.uiScale(client.H, game)
	dock.Anchor = valobj.PointF{X: client.X + client.W, Y: client.Y + client.H}
	dock.Strip = max(0, client.W/2-layout.HUDRight*dock.Scale)
	dock.Lift = valobj.PointF{X: dock.Anchor.X, Y: dock.Anchor.Y - layout.HUDTop*dock.Scale}
	dock.Lifted = dock.Strip < layout.StripMin

	return dock, nil
}

// uiScale is the points one design pixel takes in a client area height
// points tall (Dock).
func (d *Desktop) uiScale(height float64, game valobj.GameGeometry) float64 {
	perPoint := game.PixelScale
	if !(perPoint > 0) {
		perPoint = 1
	}

	measured := game.Measured

	if measured.Measured() && math.Abs(measured.Height-height) <= d.rules.Layout.MeasuredSlack {
		return measured.Scale / perPoint
	}

	pixels := int(math.Round(height * perPoint))

	if measured.Measured() && measured.Mode == valobj.UIModeIdeal {
		return float64(d.layout.IdealStep(pixels)) / perPoint
	}

	return d.layout.mainPairs(pixels)[0].Scale / perPoint
}

// Copy puts text on the clipboard.
func (d *Desktop) Copy(ctx context.Context, text string) error {
	return d.clipboard.SetText(ctx, text)
}

// OpenDataFolder shows the data folder in the file manager. The folder is
// there: msct creates it when it starts.
func (d *Desktop) OpenDataFolder(ctx context.Context) error {
	return d.opener.Open(ctx, d.dataDir)
}
