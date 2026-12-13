package overlay

import (
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The dock, as the TrackerE board draws it: the card stands in the free
// strip right of the game's interface, dockSide points in from the right
// edge of the game's picture and dockBottom up from its bottom, both at
// Size 100%. A strip too narrow for the card (valobj.Dock.Lifted) and every
// panel stand on the interface's top line instead, liftGap points above
// it, right-aligned the same way.
const (
	// settleFor is how long the game's window must keep still before the
	// overlay docks on it again, and dockEvery how often the dock is asked
	// for.
	settleFor time.Duration = 300 * time.Millisecond
	dockEvery time.Duration = 100 * time.Millisecond

	dockSide   float64 = 10
	dockBottom float64 = 6
	// liftGap is in global points: the quick slots' outline stands about
	// 1.4 pixels above the line the dock measures.
	liftGap float64 = 2

	// cardRegular is the card's width where nothing says otherwise (no
	// dock yet, or a card lifted over the interface), narrowMin the least
	// it is ever laid out at, and narrowBelow and wideFrom the widths
	// where it changes class, all in points at the Size it is laid out
	// at.
	cardRegular float64 = 263
	narrowMin   float64 = 92
	narrowBelow float64 = 170
	wideFrom    float64 = 400

	// minK is the least the card is ever shrunk to make it fit a strip.
	minK float64 = 0.5

	// pillInset is how far the pill's default spot is from the main
	// display's top and right edges.
	pillInset float64 = 40
)

// dockStep is what the shell is to do after one look at the dock: hide the
// window now, place it (again) where the dock says, show it (after placing
// it), and which face the overlay shows: the pill while there is no game to
// dock on, the card (or a panel) docked on the game otherwise.
type dockStep struct {
	Hide  bool
	Place bool
	Show  bool
	Pill  bool
}

// docker is the shell's docking as a pure state machine: Step takes the dock
// as the poller last saw it and the time, and says what to do. While the
// game's window moves or resizes the overlay is hidden, and it docks again
// once the window has kept still for settle; a change of the place to dock
// at alone (the UI scale measured anew, a band found) moves it without
// hiding it; a window that is minimised or on another Space hides it; no
// game at all turns it into the pill, which waits for the same settle so
// that a game that is only a moment away does not flash the pill.
type docker struct {
	settle time.Duration

	// last is the dock at the last step, seen false before the first.
	last valobj.Dock
	seen bool

	// settling is true from a move until the window has kept still for
	// settle since since; shown is whether the window was last told to
	// show.
	settling bool
	since    time.Time
	shown    bool
}

// newDocker returns the machine with the window hidden, as the shell starts
// it.
func newDocker(settle time.Duration) *docker {
	return &docker{settle: settle}
}

// Step is one look at the dock, at now. A nil dock is no game.
func (d *docker) Step(now time.Time, dock *valobj.Dock) dockStep {
	cur := valobj.Dock{}
	if dock != nil && dock.Found {
		cur = *dock
	}

	out := dockStep{Pill: !cur.Found}

	last := d.last
	moved := !d.seen || cur.Found != last.Found || cur.Window != last.Window || (cur.OnScreen && !last.OnScreen)
	geometry := cur.Anchor != last.Anchor || cur.Lift != last.Lift || cur.Strip != last.Strip || cur.Lifted != last.Lifted ||
		cur.Client != last.Client || cur.Scale != last.Scale

	d.seen, d.last = true, cur

	if moved {
		d.settling, d.since = true, now
		out.Hide = d.hide()
	}

	if cur.Found && !cur.OnScreen {
		// Minimised, hidden or on another Space: out of sight until it
		// is back, and then it settles first.
		out.Hide = d.hide() || out.Hide
		d.settling = false

		return out
	}

	if d.settling {
		if now.Sub(d.since) >= d.settle {
			d.settling, d.shown = false, true
			out.Place, out.Show = true, true
		}

		return out
	}

	out.Place = geometry && d.shown

	return out
}

// hide marks the window hidden, and is true when it was shown.
func (d *docker) hide() bool {
	was := d.shown
	d.shown = false

	return was
}

// Settling is true while the machine waits for the window to keep still:
// the poller then wakes the loop at every look, so the wait ends on time.
func (d *docker) Settling() bool {
	return d.settling
}

// cardDock is how the card stands on the game: the Size K it is laid out
// at, its width W and the most height MaxH it may take (zero: no limit),
// both in points at K, and its bottom-right corner in global points.
// Docked is false when there is no dock to stand on (before the first one,
// in a test): the card is then cardRegular wide at the Size setting.
type cardDock struct {
	K      float64
	W      float64
	MaxH   float64
	Corner valobj.PointF
	Docked bool
}

// sizeOf is the Size setting as a factor: 1 at 100%.
func sizeOf(uiScale int) float64 {
	if uiScale <= 0 {
		return 1
	}

	return float64(uiScale) / 100
}

// dockCard works out where and how big the card is on dock at the Size
// setting uiScale. The card fills the strip at the Size setting, less the
// margins; where the strip is too narrow for a narrow card at that Size,
// the card is made smaller (K below the setting) rather than narrower. A
// lifted card is cardRegular wide and stands on the interface's top line.
func dockCard(dock *valobj.Dock, uiScale int) cardDock {
	k := sizeOf(uiScale)

	if dock == nil || !dock.Found {
		return cardDock{K: k, W: cardRegular}
	}

	room := dock.Strip
	right, bottom := dock.Anchor.X, dock.Anchor.Y

	if dock.Lifted {
		room = (cardRegular + 2*dockSide) * k
		right, bottom = dock.Lift.X, dock.Lift.Y-liftGap
	}

	k = max(minK, min(k, room/(narrowMin+2*dockSide)))

	out := cardDock{
		K:      k,
		W:      max(narrowMin, room/k-2*dockSide),
		Corner: valobj.PointF{X: right - dockSide*k, Y: bottom},
		Docked: true,
	}

	if !dock.Lifted {
		out.Corner.Y -= dockBottom * k
	}

	if dock.Client.H > 0 {
		out.MaxH = max(0, out.Corner.Y-dock.Client.Y) / k
	}

	return out
}

// panelCorner is where a panel's bottom-right corner goes on dock at the
// Size setting uiScale: on the interface's top line, right-aligned as the
// card is. It is false when there is no dock to stand on.
func panelCorner(dock *valobj.Dock, uiScale int) (valobj.PointF, bool) {
	if dock == nil || !dock.Found {
		return valobj.PointF{}, false
	}

	return valobj.PointF{X: dock.Lift.X - dockSide*sizeOf(uiScale), Y: dock.Lift.Y - liftGap}, true
}

// topLeft is the top-left corner of a window w by h whose bottom-right
// corner is corner, kept inside client: a window too tall for the room
// above corner slides down over what is under it rather than off the top of
// the game's picture, and one too wide is kept off the picture's left edge.
// An empty client keeps nothing.
func topLeft(corner valobj.PointF, w, h float64, client valobj.RectF) valobj.PointF {
	at := valobj.PointF{X: corner.X - w, Y: corner.Y - h}

	if client.W > 0 && client.H > 0 {
		at.X = max(at.X, client.X)
		at.Y = max(at.Y, client.Y)
	}

	return at
}

// widthClass is what a card of width w (in points at the Size it is laid
// out at) shows.
type widthClass uint8

const (
	classRegular widthClass = iota
	// classNarrow has no buttons but one, no bottom line, no tab and no
	// drawer.
	classNarrow
	// classWide has the mesos column in the drawer.
	classWide
)

func classOf(w float64) widthClass {
	switch {
	case w < narrowBelow:
		return classNarrow
	case w >= wideFrom:
		return classWide
	default:
		return classRegular
	}
}
