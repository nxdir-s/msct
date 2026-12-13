package domain

import (
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// starStack is one star slot of a look: its place in the grid, its kind and
// its count.
type starStack struct {
	index int
	kind  string
	count int
}

// starState is a look at the Use tab reduced to what the tracker compares:
// its star slots in grid order, and when it was taken.
type starState struct {
	stacks []starStack
	at     time.Time
}

// total is the sum of the stacks' counts.
func (s *starState) total() int {
	n := 0

	for i := range s.stacks {
		n += s.stacks[i].count
	}

	return n
}

// same is true when two states show the same slots, kinds and counts.
func (s *starState) same(o *starState) bool {
	if len(s.stacks) != len(o.stacks) {
		return false
	}

	for i := range s.stacks {
		if s.stacks[i] != o.stacks[i] {
			return false
		}
	}

	return true
}

// StarTracker counts the throwing stars used, from looks at the inventory's
// Use tab: a star stack's count going down is stars thrown.
//
// It tracks slot by slot, so that a misread or a moved stack is never
// counted as thrown. A look is believed once the same slots, kinds and
// counts were seen Rules.StarTrack.ConfirmLooks times in a row; an unclear
// or not-found look breaks the run. The first look believed is the base;
// each later one adds what the slots that hold the same kind in both lost,
// at most what the total lost and at most MaxPerSecond a second since the
// base plus Slack, and becomes the base. A slot that appears, vanishes or
// changes kind, and a rise (a recharge, a purchase, a pickup), count for
// nothing: the base simply moves on. An emptied stack stays in its slot as
// "0", so a vanished slot was moved, dropped or sold.
//
// While the session is not running, while a shop, storage or trade window
// is open, and after the switch was thrown, nothing is counted: the first
// look believed afterwards is a new base. Time comes as now; the tracker
// never asks for it.
//
// It is owned by the Session and used by one goroutine.
type StarTracker struct {
	rules StarTrackerRules
	// used is the stars thrown since the last reset.
	used int64
	// base is the last look believed, and based whether there is one.
	// fresh is true when the next look believed is a new base and counts
	// nothing (after a pause, a money window, the switch or a reset).
	base  starState
	based bool
	fresh bool
	// seen is the look the run of agreeing looks is of, and seenLooks how
	// many of them there were in a row.
	seen      starState
	seenLooks int
	// seenAt is when a look was last believed, and known whether one was
	// since the last reset.
	seenAt time.Time
	known  bool
	// epoch counts the resets and the switch's flips.
	epoch int
}

// NewStarTracker builds the tracker from rules.StarTrack.
func NewStarTracker(rules Rules) *StarTracker {
	return &StarTracker{rules: rules.StarTrack, fresh: true}
}

// Reset forgets what was used and every look: the inventory must be read
// again for a new base. The epoch moves on.
func (t *StarTracker) Reset() {
	*t = StarTracker{rules: t.rules, fresh: true, epoch: t.epoch + 1}
}

// Switch says that counting was switched on or off: the looks so far say
// nothing about the stars thrown in between, and the epoch moves on. What
// was used is kept.
func (t *StarTracker) Switch() {
	t.based, t.fresh, t.seenLooks = false, true, 0
	t.epoch++
}

// SetWindow says which money window the look saw open: stars bought or sold
// there are no stars thrown, so the next look believed is a new base.
func (t *StarTracker) SetWindow(window valobj.MoneyWindow) {
	if window != valobj.MoneyNone {
		t.fresh = true
	}
}

// Observe takes in one look at the Use tab taken at now. running is true
// while the session counts. A look that did not run (LookNone) changes
// nothing; one that was not read breaks the run of agreeing looks.
func (t *StarTracker) Observe(look valobj.StarLook, now time.Time, running bool) {
	if !running {
		// Thrown or bought while paused is not counted.
		t.fresh = true
	}

	switch look.Status {
	case valobj.LookOK:
	case valobj.LookNone:
		return
	default:
		t.seenLooks = 0

		return
	}

	state := starState{at: now, stacks: make([]starStack, len(look.Slots))}
	for i := range look.Slots {
		s := &look.Slots[i]
		state.stacks[i] = starStack{index: s.Index, kind: s.Kind, count: s.Count}
	}

	if t.seenLooks > 0 && t.seen.same(&state) {
		t.seenLooks++
	} else {
		t.seen, t.seenLooks = state, 1
	}

	if t.seenLooks < t.rules.ConfirmLooks {
		return
	}

	t.believe(state, running)
}

// believe takes in a look seen often enough: what the stacks lost since
// the base is used, and the look is the new base.
func (t *StarTracker) believe(state starState, running bool) {
	if t.based && !t.fresh && running {
		t.used += int64(t.thrown(&t.base, &state))
	}

	t.base, t.based, t.fresh = state, true, !running
	t.seenAt, t.known = state.at, true
}

// thrown is what was thrown between two looks believed: what the stacks
// that hold the same kind in both lost, at most what the total lost and at
// most what could be thrown in the time between.
func (t *StarTracker) thrown(before, after *starState) int {
	drops := 0

	for i := range after.stacks {
		now := &after.stacks[i]

		for j := range before.stacks {
			was := &before.stacks[j]
			if was.index == now.index && was.kind == now.kind && was.count > now.count {
				drops += was.count - now.count
			}
		}
	}

	seconds := max(0, after.at.Sub(before.at).Seconds())
	most := int(t.rules.MaxPerSecond*seconds) + t.rules.Slack

	return max(0, min(drops, before.total()-after.total(), most))
}

// Used is the stars thrown since the last reset.
func (t *StarTracker) Used() int64 {
	return t.used
}

// ForLog is the tracker's numbers as the log takes them. Counted is the
// session's to set.
func (t *StarTracker) ForLog() valobj.LogStars {
	out := valobj.LogStars{Known: t.known, Epoch: t.epoch}

	if t.known {
		out.Used, out.SeenAt = t.used, t.seenAt
	}

	return out
}
