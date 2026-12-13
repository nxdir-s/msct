package domain

import (
	"math"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// FilterProbe is what one look at the status bar measured.
type FilterProbe struct {
	// Match is how much the probe, shrunk to design size, looks like the
	// stored bar: a correlation, 1 for the same picture.
	Match float64
	// Bright is the share of the probe's pixels that are nearly white.
	Bright float64
}

// FilterWatch answers "is the game's Default Ratio (Filter Applied) option
// on?". The filter is a sharpening and a contrast curve that the game
// applies where it enlarges its interface, so the answer is one of four
// states (valobj.FilterState), and only FilterOn lets a reader use its
// sharpened glyphs. It implements ports.FilterWatch.
//
// The cue is the status bar at the bottom of the window, whose art is the
// same for every player. A probe measures two things on it: how much it
// looks like the stored bar (entity.FilterBar), which says it really is the
// bar, at the Default scale, with nothing over it; and the share of nearly
// white pixels, which the filter raises by clipping light greys to white.
// The state only changes after Rules.Filter.Votes agreeing probes in a row,
// so a cursor or a flicker never flips it.
//
// One thing is msct's own: a probe drawn block for block at a whole scale
// never votes "on" (see Feed).
//
// FilterWatch holds state and belongs to the engine goroutine.
type FilterWatch struct {
	rules  FilterRules
	layout *UILayout
	// blockNear and blockMin are Rules.Digits.BlockNear and BlockMinScale:
	// when a UI scale counts as a whole one.
	blockNear float64
	blockMin  int
	// ref is the stored bar less its mean, refNorm the sum of its squares,
	// and hasRef false when no bar was injected: the state then stays
	// unknown at enlarged sizes.
	ref     []float64
	refNorm float64
	hasRef  bool

	state valobj.FilterState
	// last is the last probe measured, for diagnostics.
	last    FilterProbe
	hasLast bool
	// width and height are the window size the state is for.
	width  int
	height int
	// grey is Measure's working memory: the probe's grey levels.
	grey []uint8
	// run is the vote of the last probes, how many in a row, and when the
	// last one was.
	run      valobj.FilterState
	runCount int
	runAt    time.Time
	// next is when the next probe is due.
	next time.Time
}

// NewFilterWatch builds the watch from rules.Filter and the injected bar
// (entity.ParseFilterBar over assets/filter_bar.bar.png in production). A
// nil bar is allowed: nothing is then probed.
func NewFilterWatch(rules Rules, bar *entity.FilterBar) *FilterWatch {
	w := &FilterWatch{
		rules:     rules.Filter,
		layout:    NewUILayout(rules),
		blockNear: rules.Digits.BlockNear,
		blockMin:  rules.Digits.BlockMinScale,
	}

	if bar == nil || len(bar.Pix) != entity.FilterBarWidth*entity.FilterBarHeight {
		return w
	}

	mean := 0.0
	for i := range bar.Pix {
		mean += float64(bar.Pix[i])
	}

	mean /= float64(len(bar.Pix))
	w.ref = make([]float64, len(bar.Pix))

	for i := range bar.Pix {
		w.ref[i] = float64(bar.Pix[i]) - mean
		w.refNorm += w.ref[i] * w.ref[i]
	}

	w.hasRef = true

	return w
}

// State is the held answer.
func (w *FilterWatch) State() valobj.FilterState {
	return w.state
}

// Filtered is true only when the filter is known to be on.
func (w *FilterWatch) Filtered() bool {
	return w.state == valobj.FilterOn
}

// Last is the last probe measured. It is false before the first.
func (w *FilterWatch) Last() (FilterProbe, bool) {
	return w.last, w.hasLast
}

// Reset forgets everything: the state is unknown again and the next probe is
// due at once.
func (w *FilterWatch) Reset() {
	w.state, w.last, w.hasLast = valobj.FilterUnknown, FilterProbe{}, false
	w.width, w.height = 0, 0
	w.run, w.runCount, w.runAt = valobj.FilterUnknown, 0, time.Time{}
	w.next = time.Time{}
}

// Look keeps the answer up to date from one frame of the game window and
// returns it: nothing at all where the interface is drawn 1:1, else a probe
// of the status bar every Rules.Filter.EverySeconds. mode is the UI size the
// EXP digit height says is set, or UIModeUnknown.
func (w *FilterWatch) Look(frame *valobj.Frame, mode valobj.UIMode, now time.Time) valobj.FilterState {
	if frame == nil || frame.Width <= 0 || frame.Height <= 0 {
		w.Reset()

		return w.state
	}

	if w.Settle(frame.Width, frame.Height, mode) || !w.Due(now) {
		return w.state
	}

	return w.Feed(now, frame)
}

// Settle decides without a picture where it can, and is true when it did:
// there is nothing to probe. A new window size starts over (FilterWatch.
// settle).
func (w *FilterWatch) Settle(width, height int, mode valobj.UIMode) bool {
	if width != w.width || height != w.height {
		// A new window size is a new layout.
		w.Reset()
		w.width, w.height = width, height
	}

	if w.layout.DefaultScale(height) < w.rules.MinScale {
		w.state = valobj.FilterNoEffect

		return true
	}

	if w.state == valobj.FilterNoEffect {
		w.state = valobj.FilterUnknown
	}

	if mode == valobj.UIModeIdeal {
		// The filter has no Ideal version.
		w.state = valobj.FilterOff
		w.run, w.runCount, w.runAt = valobj.FilterUnknown, 0, time.Time{}

		return true
	}

	return !w.hasRef
}

// Due is true when it is time for a probe, and marks it taken: it is only
// asked when the probe is going to be made.
func (w *FilterWatch) Due(now time.Time) bool {
	if now.Before(w.next) {
		return false
	}

	w.next = now.Add(time.Duration(w.rules.EverySeconds * float64(time.Second)))

	return true
}

// ProbeBox is where the cue is in a width x height game window, in window
// pixels.
func (w *FilterWatch) ProbeBox(width, height int) valobj.Rect {
	r := w.rules
	scale := w.layout.DefaultScale(height)
	from := w.layout.ToWindow(valobj.PointF{X: r.ProbeX, Y: r.ProbeY}, width, height, scale)
	to := w.layout.ToWindow(valobj.PointF{X: r.ProbeX + r.ProbeWidth, Y: r.ProbeY + r.ProbeHeight}, width, height, scale)
	x0, y0 := int(math.RoundToEven(from.X)), int(math.RoundToEven(from.Y))

	return valobj.Rect{X: x0, Y: y0, W: int(math.RoundToEven(to.X)) - x0, H: int(math.RoundToEven(to.Y)) - y0}
}

// Feed takes one probe from a frame of the game window and returns the
// state. A frame that does not hold the whole probe (part of the window is
// off the picture) is no vote, and neither is a probe that is not the bar.
//
// A probe that votes "on" but is drawn block for block at a whole scale
// votes "off", because the window's pixels are not always the game's. On a
// display with two pixels per point a game that draws its interface 1:1
// arrives doubled, every pixel a block of four: the frame is 1536 rows tall,
// the scale taken from that is 2, the bar matches, and its crisp art has
// more white than the smoothed Default enlargement the thresholds were
// measured on (0.123 of the owner's bar against the 0.088 that splits the
// two), so the bright share alone says "on". The filter is a sharpening of a
// smooth enlargement and is never block for block, so such a bar is
// certainly not filtered.
func (w *FilterWatch) Feed(now time.Time, frame *valobj.Frame) valobj.FilterState {
	if frame == nil {
		return w.state
	}

	box := w.ProbeBox(frame.Width, frame.Height)
	if box.X < 0 || box.Y < 0 || box.X+box.W > frame.Width || box.Y+box.H > frame.Height {
		return w.state
	}

	probe, ok := w.Measure(frame, box)
	if !ok {
		return w.state
	}

	w.last, w.hasLast = probe, true

	vote, ok := w.Vote(probe)
	if !ok {
		return w.state
	}

	if vote == valobj.FilterOn && w.Blocky(frame, box) {
		vote = valobj.FilterOff
	}

	age := now.Sub(w.runAt).Seconds()

	if w.runCount > 0 && w.run == vote && age <= w.rules.RunSeconds {
		w.runCount++
	} else {
		w.runCount = 1
	}

	w.run, w.runAt = vote, now

	if w.runCount >= w.rules.Votes {
		w.state = vote
	}

	return w.state
}

// Measure is the match and the bright share of the part of frame inside
// area. It is false without a reference bar, or when area is smaller than
// the bar.
func (w *FilterWatch) Measure(frame *valobj.Frame, area valobj.Rect) (FilterProbe, bool) {
	if !w.hasRef || frame == nil {
		return FilterProbe{}, false
	}

	grey := pixel.GrayOfInto(frame, area, w.grey)
	w.grey = grey.Pix

	if grey.Width == 0 || grey.Height == 0 {
		return FilterProbe{}, false
	}

	small, ok := pixel.ResizeAreaGray(grey, entity.FilterBarWidth, entity.FilterBarHeight)
	if !ok {
		return FilterProbe{}, false
	}

	// The probe at design size against the stored bar.
	mean := 0.0

	for y := range small.Height {
		row := small.Pix[y*small.Stride : y*small.Stride+small.Width]

		for x := range row {
			mean += float64(row[x])
		}
	}

	mean /= float64(small.Width * small.Height)

	dot, norm := 0.0, 0.0

	for y := range small.Height {
		row := small.Pix[y*small.Stride : y*small.Stride+small.Width]
		ref := w.ref[y*entity.FilterBarWidth:]

		for x := range row {
			d := float64(row[x]) - mean
			dot += d * ref[x]
			norm += d * d
		}
	}

	bright := 0

	for y := range grey.Height {
		row := grey.Pix[y*grey.Stride : y*grey.Stride+grey.Width]

		for x := range row {
			if row[x] >= w.rules.BrightLevel {
				bright++
			}
		}
	}

	return FilterProbe{
		Match:  dot / (math.Sqrt(norm*w.refNorm) + 1e-9),
		Bright: float64(bright) / float64(grey.Width*grey.Height),
	}, true
}

// Blocky is true when the part of frame inside area is drawn block for
// block at the whole UI scale a frame this tall has: every place where two
// neighbouring pixels differ lies on one grid of that step, across and
// down. It is false at a scale that is not whole, and for a picture too
// flat to tell.
func (w *FilterWatch) Blocky(frame *valobj.Frame, area valobj.Rect) bool {
	if frame == nil {
		return false
	}

	scale := w.layout.DefaultScale(frame.Height)
	n := int(math.Round(scale))

	if n < w.blockMin || n < 2 || math.Abs(scale-float64(n))/float64(n) > w.blockNear {
		return false
	}

	area = pixel.Clip(area, frame.Width, frame.Height)
	if area.Empty() {
		return false
	}

	// Where a pixel differs from the one before it, by its place on a
	// grid of step n.
	across, down := make([]int, n), make([]int, n)

	for y := area.Y; y < area.Y+area.H; y++ {
		row := frame.Pix[y*frame.Stride:]

		for x := area.X; x < area.X+area.W; x++ {
			at := x * 4

			if x > area.X && (row[at] != row[at-4] || row[at+1] != row[at-3] || row[at+2] != row[at-2]) {
				across[x%n]++
			}

			if y > area.Y {
				up := frame.Pix[(y-1)*frame.Stride+at:]

				if row[at] != up[0] || row[at+1] != up[1] || row[at+2] != up[2] {
					down[y%n]++
				}
			}
		}
	}

	return w.onGrid(across) && w.onGrid(down)
}

// onGrid is true when nearly all of the counted places share one place on
// the grid, and there are enough of them to say.
func (w *FilterWatch) onGrid(counts []int) bool {
	total, most := 0, 0

	for i := range counts {
		total += counts[i]
		most = max(most, counts[i])
	}

	return total >= w.rules.BlockEdges && float64(most) >= w.rules.BlockShare*float64(total)
}

// Vote is FilterOn or FilterOff for a probe that is the bar. It is false
// when the probe is not the bar and so says nothing.
func (w *FilterWatch) Vote(probe FilterProbe) (valobj.FilterState, bool) {
	if probe.Match < w.rules.MatchMin {
		return valobj.FilterUnknown, false
	}

	if probe.Bright > w.rules.BrightSplit {
		return valobj.FilterOn, true
	}

	return valobj.FilterOff, true
}
