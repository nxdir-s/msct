package domain

import (
	"context"
	"errors"
	"math"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/internal/ports"
)

// screenRecording names the permission a capture needs, for
// valobj.ErrNoPermission.
const screenRecording string = "Screen Recording"

// ClientArea says which part of the game's window is the game. The readers
// take the UI scale from the height of the picture (the game draws its
// interface on a 1024 x 768 design area), so they need exactly the client
// area: no title bar above it.
//
// The window server does not say how tall a window's title bar is, so it is
// measured: the game offers a fixed list of resolutions, and a window as
// wide as one of them and a little taller has a title bar on top. Measured
// on the owner's machine with tools/doctor: a 1366 x 796 point window holds
// 1366 x 768 under a 28 point title bar, captured at two pixels per point as
// 2732 x 1592, so the client area is rows 56 and below.
//
// What the crop leaves in, because it lies inside the client area: the
// leftmost pixel column is the window's border, the first three client rows
// are darkened by the title bar's shadow, and the rounded bottom corners are
// transparent (12 pixels on the last row). The EXP bar is clear of all
// three.
//
// ClientArea holds no state and may be used from any goroutine.
type ClientArea struct {
	rules WindowRules
}

// NewClientArea builds the measure from rules.Window.
func NewClientArea(rules Rules) *ClientArea {
	return &ClientArea{rules: rules.Window}
}

// Measure finds the game resolution a window of width x height points
// holds and the height of the title bar above it. It is false when no
// resolution fits: the window is then all game, as a borderless or
// fullscreen one is. Of several that fit, the one with the smallest title
// bar wins.
func (c *ClientArea) Measure(width, height float64) (valobj.ClientArea, bool) {
	list := c.rules.Resolutions
	best, found := valobj.ClientArea{}, false

	for i := range list {
		top := height - list[i].Height

		if math.Abs(list[i].Width-width) > c.rules.SizeSlack || top < -c.rules.SizeSlack || top > c.rules.MaxTitleBar {
			continue
		}

		top = math.Max(top, 0)

		if !found || top < best.Top {
			best, found = valobj.ClientArea{Width: list[i].Width, Height: list[i].Height, Top: top}, true
		}
	}

	return best, found
}

// InsetTop is the number of pixel rows at the top of a whole-window capture
// that are title bar: Rules.Window.InsetTop when that is set, otherwise the
// measured title bar at the capture's scale. A capture that holds no known
// resolution has none.
func (c *ClientArea) InsetTop(frame *valobj.Frame) int {
	if c.rules.InsetTop >= 0 {
		return c.rules.InsetTop
	}

	scale := frame.Scale
	if !(scale > 0) {
		scale = 1
	}

	area, ok := c.Measure(float64(frame.Width)/scale, float64(frame.Height)/scale)
	if !ok {
		return 0
	}

	return int(math.Round(area.Top * scale))
}

// Crop cuts the client area out of a whole-window capture. The result
// shares the capture's pixels; a capture without a title bar comes back as
// it is. It is false when nothing is left under the title bar.
//
// A capture that holds no known resolution, and has no title bar to cut,
// may still not be all game: a full-screen game on a display of another
// shape stands between two black bands. Measured on the owner's machine
// (2026-12-12): a 1800 x 1168 point display, captured as 3600 x 2336,
// holds the game on rows 154 to 2181 with 154 black rows above and below.
// Such bands are cut off too (Bands).
func (c *ClientArea) Crop(frame *valobj.Frame) (*valobj.Frame, bool) {
	k, ok := c.cut(frame)

	return k.frame, ok
}

// clientCut is a whole-window capture cut down to its client area: the
// picture, and the rows of black bands cut off above and below it (none
// under a title bar).
type clientCut struct {
	frame      *valobj.Frame
	bandTop    int
	bandBottom int
}

// cut is Crop, with the bands it cut off.
func (c *ClientArea) cut(frame *valobj.Frame) (clientCut, bool) {
	top := c.InsetTop(frame)
	if top == 0 {
		if frame.Width <= 0 || frame.Height <= 0 {
			return clientCut{frame: frame}, false
		}

		if band := c.Bands(frame); band.H != frame.Height {
			view, ok := pixel.View(frame, band)

			return clientCut{frame: view, bandTop: band.Y, bandBottom: frame.Height - band.Y - band.H}, ok
		}

		return clientCut{frame: frame}, true
	}

	view, ok := pixel.View(frame, valobj.Rect{X: 0, Y: top, W: frame.Width, H: frame.Height - top})

	return clientCut{frame: view}, ok
}

// Bands is the part of a capture between the two black bands a full-screen
// game stands between on a display taller than its picture: the whole
// capture when there are none, when Rules.Window.InsetTop is set, or when
// the capture holds a known resolution under a title bar.
//
// The bands are told by what a letterbox is: rows of pure black from edge
// to edge, at least Rules.Window.BandMin of them at the bottom, and as
// many at the top (one fewer when the picture is centred on an odd number
// of rows). The game's own picture never ends in a black row from edge to
// edge while it shows its interface, so a dark scene is not taken for a
// band: without a bottom band nothing is cut, and the top is cut by the
// bottom band's height, never by how dark the scene under it is. A capture
// that would keep less than half its rows is left whole (a black screen
// between two maps).
func (c *ClientArea) Bands(frame *valobj.Frame) valobj.Rect {
	whole := valobj.Rect{W: frame.Width, H: frame.Height}
	need := c.rules.BandMin

	if c.rules.InsetTop >= 0 || need <= 0 || frame.Width <= 0 || frame.Height <= 2*need {
		return whole
	}

	scale := frame.Scale
	if !(scale > 0) {
		scale = 1
	}

	if _, ok := c.Measure(float64(frame.Width)/scale, float64(frame.Height)/scale); ok {
		return whole
	}

	bottom := 0
	for bottom < frame.Height/4 && blackRow(frame, frame.Height-1-bottom) {
		bottom++
	}

	if bottom < need || bottom >= frame.Height/4 {
		return whole
	}

	top := 0
	for top < bottom && blackRow(frame, top) {
		top++
	}

	if top < bottom-1 {
		return whole
	}

	return valobj.Rect{X: 0, Y: top, W: frame.Width, H: frame.Height - top - bottom}
}

// Repeat says how the pixels of a client-area picture are repeated across
// and down: the largest of Rules.Window.Repeats that holds, and the pixel
// its blocks are counted from, or N 1 for a picture whose pixels are not
// repeated. A display with several pixels per point shows a game that draws
// one pixel per point that way, and the readers want the game's own pixels:
// Screen thins such a picture once per look, before any reader sees it.
//
// Measured on the owner's machine (2026-12-12): the game in a window
// arrives with every pixel doubled, the blocks starting one pixel right of
// the capture's edge, after the window's border; in full screen its
// picture, smoothed by the game to the display's height in points, arrives
// doubled from the first pixel.
//
// The blocks may start on any pixel. The outermost Rules.Window.RepeatEdge
// blocks are not asked: the window server draws a window's border, the
// shadow of its title bar and its rounded corners at the display's own
// pixels over the game's repeated ones. Everything inside them must be
// repeated, to the pixel.
//
// last is what the picture before this one gave, and is tried first. The
// answer is false when the picture cannot say: it is repeated from every
// pixel alike, as a picture of one colour is (the black between two maps).
// The caller then keeps what it knew.
func (c *ClientArea) Repeat(frame *valobj.Frame, last valobj.Repeat) (valobj.Repeat, bool) {
	none := valobj.Repeat{N: 1}

	if frame == nil || frame.Width <= 0 || frame.Height <= 0 {
		return none, true
	}

	if last.Repeated() && last.X >= 0 && last.X < last.N && last.Y >= 0 && last.Y < last.N && c.repeated(frame, last) {
		return last, !c.repeated(frame, repeatShifted(last))
	}

	for i := range c.rules.Repeats {
		n := c.rules.Repeats[i]
		if n < 2 {
			continue
		}

		for at := range n * n {
			found := valobj.Repeat{N: n, X: at % n, Y: at / n}

			if !c.repeated(frame, found) {
				continue
			}

			if c.repeated(frame, repeatShifted(found)) {
				// From this pixel and from the next: it says nothing.
				return none, false
			}

			return found, true
		}
	}

	return none, true
}

// repeatShifted is the same repeat counted from one pixel further right.
func repeatShifted(p valobj.Repeat) valobj.Repeat {
	p.X = (p.X + 1) % p.N

	return p
}

// repeated is true when the frame's pixels are repeated as p says,
// everywhere but in its outermost blocks.
func (c *ClientArea) repeated(frame *valobj.Frame, p valobj.Repeat) bool {
	whole := RepeatArea(frame, p)
	edge := p.N * c.rules.RepeatEdge
	inside := valobj.Rect{X: whole.X + edge, Y: whole.Y + edge, W: whole.W - 2*edge, H: whole.H - 2*edge}

	return inside.W >= p.N*c.rules.RepeatMin && inside.H >= p.N*c.rules.RepeatMin && pixel.Repeated(frame, inside, p.N)
}

// RepeatArea is the part of the frame that is whole blocks of a repeat:
// from the pixel the blocks are counted from, as far as whole blocks go.
func RepeatArea(frame *valobj.Frame, p valobj.Repeat) valobj.Rect {
	if !p.Repeated() {
		return valobj.Rect{W: frame.Width, H: frame.Height}
	}

	return valobj.Rect{X: p.X, Y: p.Y, W: max(frame.Width-p.X, 0) / p.N * p.N, H: max(frame.Height-p.Y, 0) / p.N * p.N}
}

// Thinned is a picture whose pixels are repeated as p says, at its own
// size: one pixel of every block. Its pixels are written into pix when
// that is large enough, and into new memory otherwise. A picture that is
// not repeated comes back as it is.
func Thinned(frame *valobj.Frame, p valobj.Repeat, pix []uint8) *valobj.Frame {
	whole := RepeatArea(frame, p)

	if !p.Repeated() || whole.W <= 0 || whole.H <= 0 {
		return frame
	}

	small := &valobj.Frame{Width: whole.W / p.N, Height: whole.H / p.N, Stride: whole.W / p.N * 4, Scale: frame.Scale / float64(p.N)}

	if cap(pix) < small.Stride*small.Height {
		pix = make([]uint8, small.Stride*small.Height)
	}

	small.Pix = pix[:small.Stride*small.Height]

	if !pixel.Thin(small, frame, whole, p.N) {
		return frame
	}

	return small
}

// blackRow is true when every pixel of row y is pure black, whatever its
// alpha.
func blackRow(frame *valobj.Frame, y int) bool {
	row := frame.Pix[y*frame.Stride : y*frame.Stride+frame.Width*4]

	for x := 0; x < len(row); x += 4 {
		if row[x]|row[x+1]|row[x+2] != 0 {
			return false
		}
	}

	return true
}

// GameRule is the rule that finds the game's window: rules.Window.Match, or,
// when the user picked a window of the application owner, every large enough
// window of that application, whatever the deny-list says. id, when not
// zero, is the one window to take while it exists.
func GameRule(rules Rules, owner string, id uint32) valobj.WindowMatch {
	match := rules.Window.Match

	if len(owner) != 0 {
		match.Contains = []string{owner}
		match.Deny = nil
	}

	match.ID = id

	return match
}

// GameWindow is the game's window as the readers need it: found, pictured
// once per look, and cut down to the client area. It holds ports.Windows
// and ports.Capture, and implements ports.GameWindow.
//
// It remembers the window it picked and pictures it by its number from then
// on, without listing the desktop's windows again; only when that window is
// gone does it look for the game anew. It also remembers that the Screen
// Recording permission was granted, and asks again only after a capture was
// refused.
//
// A window that is listed as not on screen is still pictured: the game stays
// capturable on another Space or behind a fullscreen app (measured in
// Phase 1). Only when such a window gives no picture is it reported as
// minimised.
//
// GameWindow holds state and belongs to the engine goroutine.
type GameWindow struct {
	rules   WindowRules
	area    *ClientArea
	windows ports.Windows
	capture ports.Capture

	match valobj.WindowMatch
	// picked is the window taken for the game, nil until it is found.
	picked *entity.Window
	// found is the number of the window last found for the game. Unlike
	// picked it stays while the window gives no picture (minimised), and
	// is cleared only when no window is the game.
	found uint32
	// bands is what was cut off the last picture as black bands, in
	// points.
	bands valobj.Bands
	// access is true once the permission was seen granted; asked is true
	// once the system was asked for it.
	access bool
	asked  bool
}

// NewGameWindow builds the game window over the two ports. It starts with
// rules.Window.Match.
func NewGameWindow(rules Rules, windows ports.Windows, capture ports.Capture) *GameWindow {
	return &GameWindow{
		rules:   rules.Window,
		area:    NewClientArea(rules),
		windows: windows,
		capture: capture,
		match:   rules.Window.Match,
	}
}

// Pick changes which window is taken for the game, from the next Frame on.
func (g *GameWindow) Pick(match valobj.WindowMatch) {
	g.match = match
	g.picked = nil
}

// Geometry is the window last found for the game, and the bands cut off its
// last picture. A look without a picture keeps both; the window is
// forgotten only when no window is the game.
func (g *GameWindow) Geometry() valobj.GameGeometry {
	return valobj.GameGeometry{WindowID: g.found, Bands: g.bands}
}

// Frame takes one picture of the game and returns its client area.
//
// It returns *valobj.ErrNoPermission without the Screen Recording
// permission, *valobj.ErrNoWindow when no window is the game, and
// *valobj.ErrMinimized when the window is there, not on screen, and gives
// no picture. Any other error is the capture's own.
func (g *GameWindow) Frame(ctx context.Context) (*valobj.Frame, error) {
	if err := g.checkAccess(ctx); err != nil {
		return nil, err
	}

	if g.picked == nil {
		if err := g.find(ctx); err != nil {
			return nil, err
		}
	}

	frame, err := g.capture.Window(ctx, g.picked.ID)

	var gone *valobj.ErrNoWindow

	if errors.As(err, &gone) {
		// The remembered window is gone (the game was restarted): the
		// game is looked for again, and pictured if it is found.
		if err := g.find(ctx); err != nil {
			return nil, err
		}

		frame, err = g.capture.Window(ctx, g.picked.ID)
	}

	if err != nil {
		return nil, g.explain(ctx, err)
	}

	if blank(frame, g.rules.BlankGrid) {
		return nil, g.explain(ctx, nil)
	}

	client, ok := g.area.cut(frame)
	if !ok {
		return nil, g.explain(ctx, nil)
	}

	scale := frame.Scale
	if !(scale > 0) {
		scale = 1
	}

	g.bands = valobj.Bands{Top: float64(client.bandTop) / scale, Bottom: float64(client.bandBottom) / scale}

	return client.frame, nil
}

// checkAccess makes sure the screen may be captured. The system is asked
// for the permission once, which shows its prompt the first time; after a
// grant was seen nothing is asked any more.
func (g *GameWindow) checkAccess(ctx context.Context) error {
	if g.access {
		return nil
	}

	ok, err := g.windows.ScreenAccess(ctx, !g.asked)
	g.asked = true

	if err != nil {
		return err
	}

	if !ok {
		return &valobj.ErrNoPermission{Permission: screenRecording}
	}

	g.access = true

	return nil
}

// find looks for the game's window and remembers it. A window picked by
// its number that is gone (the game was restarted) is looked for by the rule
// that came with the pick instead, from then on.
func (g *GameWindow) find(ctx context.Context) error {
	g.picked = nil

	w, err := g.windows.Find(ctx, g.match)

	var gone *valobj.ErrNoWindow

	if g.match.ID != 0 && len(g.match.Contains) != 0 && (errors.As(err, &gone) || (err == nil && w == nil)) {
		g.match.ID = 0
		w, err = g.windows.Find(ctx, g.match)
	}

	if err != nil {
		g.lost(err)

		return err
	}

	if w == nil {
		g.found = 0

		return &valobj.ErrNoWindow{}
	}

	g.picked, g.found = w, w.ID

	return nil
}

// lost forgets the window last found when err says no window is the game.
func (g *GameWindow) lost(err error) {
	var gone *valobj.ErrNoWindow

	if errors.As(err, &gone) {
		g.found = 0
	}
}

// explain turns a capture that gave no picture into what the player should
// hear. cause is the capture's error, or nil when the picture itself was
// unusable. The windows are listed again to tell the cases apart, and the
// pick is forgotten so the next look starts afresh.
func (g *GameWindow) explain(ctx context.Context, cause error) error {
	var denied *valobj.ErrNoPermission

	if errors.As(cause, &denied) {
		g.access = false

		return cause
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	title := ""
	if g.picked != nil {
		title = g.picked.Title
	}

	g.picked = nil

	w, err := g.windows.Find(ctx, g.match)
	if err != nil {
		g.lost(err)

		return err
	}

	if w == nil {
		g.found = 0

		return &valobj.ErrNoWindow{}
	}

	// The window is there, giving no picture: it stays the game's.
	g.found = w.ID

	if !w.OnScreen || cause == nil {
		return &valobj.ErrMinimized{Title: title}
	}

	return cause
}

// blank is true when the capture holds nothing: no pixels, or every probed
// pixel fully transparent, on a grid of grid x grid points. A window that
// shows the game is opaque everywhere but its rounded corners.
func blank(frame *valobj.Frame, grid int) bool {
	if frame == nil || frame.Width <= 0 || frame.Height <= 0 {
		return true
	}

	if grid <= 0 {
		return false
	}

	for j := range grid {
		y := (2*j + 1) * frame.Height / (2 * grid)

		for i := range grid {
			x := (2*i + 1) * frame.Width / (2 * grid)

			if frame.Pix[y*frame.Stride+x*4+3] != 0 {
				return false
			}
		}
	}

	return true
}
