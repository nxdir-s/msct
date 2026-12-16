// Package overlay is the delivery layer: the Ebitengine window that docks on
// the game. It talks only to ports.API (every write is a command, every
// number comes from the Board through it, and the dock says where the game
// is) and to ports.OverlayWindow (the window level, the activation policy
// and the window's place in global points, which Ebitengine does not
// offer), and never touches a domain object or an adapter.
//
// It is built in layers, and only the last one needs a window:
//
//   - format.go and model.go turn a Snapshot into a Card: every number
//     written out the way the card shows it.
//   - logmodel.go turns the log's entries into the rows of its table, a
//     map's party sizes grouped under one row, and into the card's drawer
//     of today's maps.
//   - dock.go is where the card and the panels stand on the game, and the
//     docking as a pure state machine: hidden while the game's window
//     moves, docked again once it keeps still, the pill while there is no
//     game.
//   - layout.go, card.go, panels.go, logpanel.go and prices.go turn a Card
//     and the UI's state into a Scene: kit widgets with a rectangle each,
//     for the docked card (narrow, regular or wide by the strip it stands
//     in, with the map log's tab and drawer), the pill, and the settings,
//     capture, window, log, hotkeys and potion price panels.
//   - ui.go, logui.go and prices.go are what a click or a key does: the
//     state machine, which calls the API.
//   - draw.go draws a Scene with kit.Canvas, and shell.go is the
//     ebiten.Game: input in, Scene out, the window sized, docked on the game
//     (or the pill put where the user left it) and kept above the game.
//
// The window itself is a platform pair: shell.go where Ebitengine has its
// window and msct a ports.OverlayWindow for it (macOS and Windows), and
// shell_other.go, which answers *valobj.ErrUnsupported.
//
// The docked card, its tab and drawer and the pill follow the TrackerE
// board.
package overlay

import (
	"context"
	"log/slog"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
	"github.com/nxdir-s/msct/internal/ports"
)

const (
	// ticksPerSecond is how often Update runs. The shell follows the
	// cursor, the keyboard and the Board, none of which needs the
	// display's rate.
	ticksPerSecond int = 30

	// firstDraws is how many frames are drawn after the picture changed
	// before it is left alone: a window does not always show the very
	// first frame after it appeared or changed its size.
	firstDraws int = 3

	// idleAfter is how long after the user last did something the loop
	// stops running at the display's rate, and idleFrame how often it is
	// woken then.
	idleAfter time.Duration = time.Second
	idleFrame time.Duration = 250 * time.Millisecond

	// DefaultSettle is how many ticks a script waits after each step for
	// the window to show it.
	DefaultSettle int = 12

	windowTitle string = "msct"

	// DefaultOptionKey is what the Option modifier is called on screen
	// unless WithOptionKeyName says otherwise: its name on the Mac.
	DefaultOptionKey string = "Option"
)

// Script drives the overlay by itself, for tools/shot and the smoke test.
// It is called on the game loop each time the window has shown the last
// step for a moment, changes the overlay through the Director, and returns
// false when it is over, which closes the window.
type Script func(ctx context.Context, d *Director) bool

// Overlay is the overlay window. Run shows it and blocks until it closes.
type Overlay struct {
	api    ports.API
	window ports.OverlayWindow
	fonts  *kit.Fonts
	logger *slog.Logger
	theme  kit.Theme

	// accessory makes msct an accessory application: no Dock icon and no
	// menu bar on macOS, no taskbar button on Windows.
	accessory bool
	// optionKey is what the Option modifier is called on screen.
	optionKey string

	script Script
	settle int
}

type Option func(o *Overlay)

// WithAccessory chooses the accessory activation policy (no Dock icon and
// no menu bar on macOS, no taskbar button on Windows) over the regular one
// Ebitengine starts with.
func WithAccessory(accessory bool) Option {
	return func(o *Overlay) {
		o.accessory = accessory
	}
}

// WithOptionKeyName sets what the Option modifier is called on screen, in
// the hotkeys' labels and words: "Alt" on Windows. The settings keep
// storing it as "Option" (valobj.Hotkey), whatever it is called. The
// default is DefaultOptionKey.
func WithOptionKeyName(name string) Option {
	return func(o *Overlay) {
		o.optionKey = name
	}
}

// WithScript makes the overlay run script instead of waiting for a user.
// settle is how many ticks pass between two steps; zero or less is
// DefaultSettle.
func WithScript(script Script, settle int) Option {
	return func(o *Overlay) {
		o.script = script

		if settle > 0 {
			o.settle = settle
		}
	}
}

// NewOverlay returns the overlay over the API it shows and drives, the
// window port, and the typeface its text is drawn in.
func NewOverlay(api ports.API, window ports.OverlayWindow, fonts *kit.Fonts, logger *slog.Logger, opts ...Option) *Overlay {
	overlay := &Overlay{
		api:    api,
		window: window,
		fonts:  fonts,
		logger: logger,
		theme:  kit.DefaultTheme(),
		settle: DefaultSettle,

		optionKey: DefaultOptionKey,
	}

	for i := range opts {
		opts[i](overlay)
	}

	return overlay
}

// Run opens the window and blocks until ctx is cancelled, the user quits or
// a script ends. It must be called from the main goroutine: Ebitengine owns
// the main thread from here on.
func (o *Overlay) Run(ctx context.Context) error {
	if o.api == nil {
		return &valobj.ErrNilDomain{Domain: "api"}
	}

	if o.window == nil {
		return &valobj.ErrNilDomain{Domain: "overlay window"}
	}

	if o.fonts == nil {
		return &valobj.ErrNilDomain{Domain: "fonts"}
	}

	return o.run(ctx)
}

// Director is a script's hands: it does to the overlay what a user would,
// from the inside. A click is the press and the release of a widget, found
// by its ID; nothing is sent to the system, and no other application is
// touched.
type Director struct {
	ctx context.Context
	u   *ui
	// render paints what the window shows on a picture of its own; nil
	// when there is no window to paint (a Director built in a test).
	render func() *valobj.Frame
}

// Picture is what the window shows right now, painted on a picture of its
// own instead of taken off the screen: the same scene with the same
// painter, without the window's transparency and its place on the desktop.
// It is nil when there is nothing to paint with.
func (d *Director) Picture() *valobj.Frame {
	if d.render == nil {
		return nil
	}

	return d.render()
}

// IDs lists what can be clicked right now.
func (d *Director) IDs() []string {
	return d.u.scene.IDs()
}

// Size is the window's size, in points.
func (d *Director) Size() kit.Point {
	return kit.Point{X: d.u.scene.W, Y: d.u.scene.H}
}

// Click presses and releases the widget called id. It is false when there
// is no such widget on screen.
func (d *Director) Click(id string) bool {
	target, ok := d.u.scene.Find(id)
	if !ok {
		return false
	}

	at := kit.Point{X: target.Rect.X + target.Rect.W/2, Y: target.Rect.Y + target.Rect.H/2}
	d.u.Step(d.ctx, Input{Cursor: at, Pressed: true})
	d.u.Step(d.ctx, Input{Cursor: at})
	// The cursor leaves, so that nothing stays lit.
	d.u.Step(d.ctx, Input{Cursor: kit.Point{X: -1, Y: -1}})

	return true
}

// Type types text into whatever has the keyboard.
func (d *Director) Type(text string) {
	d.u.Step(d.ctx, Input{Cursor: kit.Point{X: -1, Y: -1}, Chars: []rune(text)})
}

// Key presses one key.
func (d *Director) Key(key kit.Key) {
	d.u.Step(d.ctx, Input{Cursor: kit.Point{X: -1, Y: -1}, Keys: []kit.Key{key}})
}

// Press presses keys with the modifiers held, as a hotkey being chosen
// takes them.
func (d *Director) Press(key valobj.Hotkey) {
	d.u.Step(d.ctx, Input{Cursor: kit.Point{X: -1, Y: -1}, Combos: []valobj.Hotkey{key}})
}

// Drag presses on the capture picture at from and moves to to, both as
// parts of the picture's width and height (0 to 1). With release it lets
// go there, which selects the area; without, the drag stays held, so the
// selection can be seen. It is false when there is no picture on screen.
func (d *Director) Drag(from, to kit.Point, release bool) bool {
	pic := d.u.scene.Picture
	if pic == nil {
		return false
	}

	a := kit.Point{X: pic.Rect.X + from.X*pic.Rect.W, Y: pic.Rect.Y + from.Y*pic.Rect.H}
	b := kit.Point{X: pic.Rect.X + to.X*pic.Rect.W, Y: pic.Rect.Y + to.Y*pic.Rect.H}

	d.u.Step(d.ctx, Input{Cursor: a, Pressed: true})
	d.u.Step(d.ctx, Input{Cursor: b, Pressed: true})

	if release {
		d.u.Step(d.ctx, Input{Cursor: b})
	}

	return true
}

// Scroll turns the wheel by turn notches over the list on screen: a
// negative turn goes down the list, as the wheel does.
func (d *Director) Scroll(turn float64) {
	d.u.Step(d.ctx, Input{Cursor: kit.Point{X: -1, Y: -1}, Wheel: turn})
}

// Release lets go of a drag that was left held.
func (d *Director) Release() {
	d.u.Step(d.ctx, Input{Cursor: kit.Point{X: -1, Y: -1}})
}

// drag follows the mouse while the card is held, so an undecorated window
// can be moved.
type drag struct {
	// down is the button's state at the last step and held whether that
	// press took hold of the card.
	down bool
	held bool
	// grab is where on the card the cursor took hold, in window points.
	grab valobj.Point
}

// step takes one tick of input: whether the button is down, the cursor
// relative to the window, and the window's position and size. It returns
// where the window should go, and false when it should stay.
//
// The cursor is relative to the window, so once the window has followed it
// the cursor is back on the grab point and the next step asks for no move.
func (d *drag) step(pressed bool, cursor, position valobj.Point, width, height int) (valobj.Point, bool) {
	began := pressed && !d.down
	d.down = pressed

	if !pressed {
		d.held = false

		return position, false
	}

	if began {
		// A press that starts off the card is not a grab, and stays
		// none when the cursor wanders onto the card later.
		d.held = cursor.X >= 0 && cursor.Y >= 0 && cursor.X < width && cursor.Y < height
		d.grab = cursor

		return position, false
	}

	if !d.held {
		return position, false
	}

	dx, dy := cursor.X-d.grab.X, cursor.Y-d.grab.Y
	if dx == 0 && dy == 0 {
		return position, false
	}

	return valobj.Point{X: position.X + dx, Y: position.Y + dy}, true
}
