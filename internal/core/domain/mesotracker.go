package domain

import (
	"math"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// mesoSample is how many mesos were gained by a point of the counted time.
type mesoSample struct {
	// at is counted time, in seconds.
	at     float64
	gained int64
}

// mesoCandidate is a new count that is not confirmed yet: the number read
// last, and how many readings in a row back it, close to it (near) and
// exactly it (same).
type mesoCandidate struct {
	value int64
	set   bool
	near  int
	same  int
}

// mesoIgnored is the last change that was left out: how much, at which
// window, and when.
type mesoIgnored struct {
	amount int64
	window valobj.MoneyWindow
	at     time.Time
	set    bool
}

// MesoTracker turns readings of the mesos count into mesos gained, per hour
// and over the last five minutes.
//
// The first count is where counting starts from; every later one adds what
// changed since. The inventory does not have to stay open: after a long wait
// (Rules.Meso.GapSeconds) a big rise is believed, and the rates cover the
// run up to the last look, so they hold still while the inventory is closed.
//
// A new count only counts once two readings in a row agree on it (three for
// a big change), so a one-off misread never shows up as mesos gained. A
// change by more than half, or a change in the number of digits bigger than
// a tenth, starts counting afresh from the new number instead: that is a
// shop visit or a corrected misread, not mesos picked up. A small digit
// rollover counts after three identical readings.
//
// Mesos that move at a shop, storage or trade window are not earned: the
// change there is left out, and so is whatever changes while the session is
// paused by the player (a trip to town).
//
// For the log it also keeps when a shop, storage or trade window was last
// seen, the stretches whose count was later proven wrong (a count that goes
// back to the one before it, A, B, A, with no window seen meanwhile:
// grinding cannot do that, so B was a misread), and how often it was reset,
// because a look from before a reset says nothing about one after it.
//
// Time is never asked for: every method that needs it takes now, and the
// counted time as elapsed. MesoTracker holds state and belongs to the
// engine goroutine.
type MesoTracker struct {
	rules MesoRules

	// value is the confirmed count, and seenAt when it was last confirmed.
	value  int64
	known  bool
	seenAt time.Time
	seen   bool

	candidate mesoCandidate

	gained  int64
	samples []mesoSample
	// start is the counted time at which counting began, and readAt the
	// counted time of the last confirmed count, both in seconds.
	start   float64
	started bool
	readAt  float64
	read    bool

	// counting is true once a count was confirmed while the session ran,
	// until the next Pause.
	counting bool
	// window is the money window that is open, windowReads the confirmed
	// counts seen in it so far.
	window      valobj.MoneyWindow
	windowReads int
	// dropNext: a window was never read, so the next change is not earned.
	dropNext bool
	// afterWindow: the next count follows a window that just closed, and
	// lateChange: a new count was still being confirmed as it closed.
	afterWindow bool
	lateChange  bool
	// idlePause: paused only because EXP stopped, so nothing is left out.
	idlePause bool
	ignored   mesoIgnored
	// stale: paused since the last count, so what changed meanwhile is
	// unknown. staleSince is when the status line first had to ask.
	stale      bool
	staleSince time.Time
	staleAsked bool
	// bankWindow: the first window opened after a trip banks what came
	// before it. bankInventory: so does the inventory, right after a pause
	// on the map.
	bankWindow    bool
	bankInventory bool
	// leftIn and leftOut are the mesos gained and lost at windows.
	leftIn  int64
	leftOut int64

	// resets counts Reset: it is the only thing a Reset keeps.
	resets int
	// windowAt is when a money window was last seen open.
	windowAt time.Time
	// misreads is when a count later proven wrong was shown. shown is the
	// count shown now, with when it was first and last seen, and before
	// the one before it. windowSince: a window was seen since the count
	// shown now came in.
	misreads    []valobj.Span
	shown       mesoShown
	before      mesoShown
	windowSince bool
}

// mesoShown is one confirmed count and when it was first and last seen.
type mesoShown struct {
	value int64
	first time.Time
	last  time.Time
	set   bool
}

// NewMesoTracker builds a tracker from rules.Meso.
func NewMesoTracker(rules Rules) *MesoTracker {
	return &MesoTracker{rules: rules.Meso}
}

// Reset forgets everything.
func (t *MesoTracker) Reset() {
	*t = MesoTracker{rules: t.rules, resets: t.resets + 1}
}

// Pause says that tracking paused. Unless it is only an idle pause (stale
// false), what changes now, a sale in town or a trade, cannot be told from
// earnings: the count goes stale.
//
// What was earned before the pause has not been counted yet if the inventory
// was closed. It is banked by the first look at the inventory right after
// pausing where the player farms (bankInventory), or by the first shop,
// storage or trade window that is read.
func (t *MesoTracker) Pause(stale, bankInventory bool) {
	t.counting = false
	t.idlePause = !stale
	t.stale = stale && t.known
	t.bankWindow = t.stale
	t.bankInventory = t.stale && bankInventory
}

// StaleNote asks for the inventory: right after pausing, to keep what was
// earned, or once tracking has carried on with the count still stale. It is
// empty when there is nothing to ask. It keeps its own time, so it is asked
// at every look.
func (t *MesoTracker) StaleNote(now time.Time, running bool) string {
	if !running && t.bankInventory && (!t.seen || now.Sub(t.seenAt).Seconds() > t.rules.SaveNoteSeconds) {
		return "Open the inventory now to save your mesos."
	}

	if !t.stale || !running {
		t.staleAsked = false

		return ""
	}

	if !t.staleAsked {
		t.staleAsked, t.staleSince = true, now
	}

	// Not at once: the inventory may be open already.
	if now.Sub(t.staleSince).Seconds() >= t.rules.StaleNoteSeconds {
		return "Open the inventory to set the mesos start."
	}

	return ""
}

// SetWindow says which money window is open, MoneyNone for none. Mesos
// change there without being earned: the first count in a window is still
// earned (it shows what came before), every later change is left out. A
// window closed without a single count leaves the next change unexplained,
// so that is left out too.
func (t *MesoTracker) SetWindow(window valobj.MoneyWindow) {
	if window != valobj.MoneyNone {
		t.windowSince = true
	}

	if window == t.window {
		return
	}

	open, opens := t.window != valobj.MoneyNone, window != valobj.MoneyNone

	if open && !opens {
		// A sale or purchase seen, not yet confirmed: not earned either.
		t.lateChange = t.candidate.set && (!t.known || t.candidate.value != t.value)
	}

	switch {
	case opens && !open:
		t.windowReads = 0
	case open && !opens && t.windowReads == 0:
		t.dropNext = true
		t.afterWindow = true
	case open && !opens:
		t.afterWindow = true

		if !t.counting {
			// Read exactly while paused: the count is still good.
			t.stale = false
		}
	}

	t.window = window
}

// SetWindowAt is SetWindow at a look taken at now: it also remembers when a
// window was last seen open, for the log.
func (t *MesoTracker) SetWindowAt(window valobj.MoneyWindow, now time.Time) {
	if window != valobj.MoneyNone {
		t.windowAt = now
	}

	t.SetWindow(window)
}

// ForLog is the tracker's numbers as the log takes them: the last look at
// the mesos box, however old (the log decides what is too old), when a
// window was last seen, the misreads and the count of resets.
func (t *MesoTracker) ForLog() valobj.LogMesos {
	out := valobj.LogMesos{Known: t.known, WindowAt: t.windowAt, Epoch: t.resets}

	if t.known {
		out.Gained, out.SeenAt = t.gained, t.seenAt
	}

	if len(t.misreads) != 0 {
		out.Misreads = append([]valobj.Span(nil), t.misreads...)
	}

	return out
}

// snapBack notes a count that goes back to the one before it (A, B, A) with
// no window seen meanwhile: B was a misread, and when it was shown is kept,
// the last Rules.Meso.MisreadsKept of them.
func (t *MesoTracker) snapBack(value int64, now time.Time) {
	if t.shown.set && value == t.shown.value {
		t.shown.last = now

		return
	}

	if t.shown.set && t.before.set && value == t.before.value && !t.windowSince {
		if keep := t.rules.MisreadsKept - 1; keep >= 0 && len(t.misreads) > keep {
			t.misreads = append([]valobj.Span(nil), t.misreads[len(t.misreads)-keep:]...)
		}

		t.misreads = append(t.misreads, valobj.Span{From: t.shown.first, To: t.shown.last})
	}

	t.before, t.shown = t.shown, mesoShown{value: value, first: now, last: now, set: true}
	t.windowSince = t.window != valobj.MoneyNone
}

// IgnoredNote says why the last change was left out, for the status line. It
// is empty when none was, or after Rules.Meso.IgnoredNoteSeconds.
func (t *MesoTracker) IgnoredNote(now time.Time) string {
	if !t.ignored.set || now.Sub(t.ignored.at).Seconds() > t.rules.IgnoredNoteSeconds {
		return ""
	}

	where := "a shop or trade"

	switch t.ignored.window {
	case valobj.MoneyShop:
		where = "the NPC shop"
	case valobj.MoneyStorage:
		where = "storage"
	case valobj.MoneyTrade:
		where = "a trade"
	}

	sign, amount := "+", t.ignored.amount
	if amount < 0 {
		sign, amount = "-", -amount
	}

	return "Left out " + sign + groupDigits(amount) + " mesos (" + where + ", not earned)."
}

// agrees is true when two readings could both be right: as many digits, and
// close together.
func (t *MesoTracker) agrees(value, last int64) bool {
	return digitsOf(value) == digitsOf(last) &&
		math.Abs(float64(value-last)) <= max(t.rules.AgreeFloor, t.rules.AgreeShare*float64(last))
}

// digitsOf is how many characters n takes written out.
func digitsOf(n int64) int {
	count := 1

	if n < 0 {
		count, n = 2, -n
	}

	for n >= 10 {
		n /= 10
		count++
	}

	return count
}

// mesoConfirmed is what became of one reading: ok is true when its value
// may be used now (it is the confirmed count, or enough readings in a row
// back it), and jump when the change is too big to be mesos picked up.
type mesoConfirmed struct {
	ok   bool
	jump bool
}

// confirm is the first half of MesoTracker.Observe: how many readings a new
// count needs before it is believed.
func (t *MesoTracker) confirm(value int64, now time.Time) mesoConfirmed {
	if t.known && value == t.value {
		// Unchanged: nothing new to confirm.
		t.candidate = mesoCandidate{}

		return mesoConfirmed{ok: true}
	}

	// How many readings in a row back the new number: close to it, and
	// exactly it.
	near, same := 1, 1

	if t.candidate.set && t.agrees(value, t.candidate.value) {
		near = t.candidate.near + 1
	}

	if t.candidate.set && value == t.candidate.value {
		same = t.candidate.same + 1
	}

	t.candidate = mesoCandidate{value: value, set: true, near: near, same: same}

	if !t.known {
		// The first count needs the very same number: it is not gained,
		// so a misread there would never cancel out.
		if same < t.rules.ConfirmSame {
			return mesoConfirmed{}
		}

		t.candidate = mesoCandidate{}

		return mesoConfirmed{ok: true}
	}

	old := t.value
	change := math.Abs(float64(value - old))
	// Measured against the bigger of the two, so a misread and its
	// correction are always judged the same way (both counted, or both
	// not), and cancel out.
	top := float64(max(value, old))
	digitsChanged := digitsOf(value) != digitsOf(old)

	share := t.rules.JumpShare
	if digitsChanged {
		share = t.rules.JumpShareDigits
	}

	jump := change > share*top
	// Not looked at for a while, so a big rise is more likely mesos earned
	// than a shop visit (selling is seen as it happens, and a drop is
	// still treated as a shop).
	bigJump := jump
	if jump && value > old && t.seen && now.Sub(t.seenAt).Seconds() > t.rules.GapSeconds {
		jump = false
	}

	big := change > max(t.rules.BigFloor, t.rules.BigShare*top)

	// About ten times as much, or a tenth: almost always a digit read too
	// many, or lost.
	tenfold := false

	if old > 0 {
		ratio := float64(value) / float64(old)
		tenfold = (ratio >= t.rules.TenfoldMin && ratio <= t.rules.TenfoldMax) || (ratio >= t.rules.TenthMin && ratio <= t.rules.TenthMax)
	}

	// A digit change and a jump need the very same number too: a jump is
	// not gained, and digit changes can also be different, nearby misreads
	// of an extra digit.
	if bigJump || digitsChanged {
		need := t.rules.ConfirmSame
		if tenfold {
			need = t.rules.ConfirmTenfold
		}

		if same < need {
			return mesoConfirmed{}
		}
	} else {
		need := t.rules.Confirm
		if big {
			need = t.rules.ConfirmBig
		}

		if near < need {
			return mesoConfirmed{}
		}
	}

	t.candidate = mesoCandidate{}

	return mesoConfirmed{ok: true, jump: jump}
}

// Observe takes in one reading of the mesos count. now is when it was read,
// elapsed the session's counted time then, and running whether the session
// counts.
func (t *MesoTracker) Observe(value int64, now time.Time, elapsed time.Duration, running bool) {
	conf := t.confirm(value, now)
	if !conf.ok {
		return
	}

	jump := conf.jump
	at := elapsed.Seconds()
	open := t.window != valobj.MoneyNone

	if !running && t.idlePause && !open && t.known && t.started {
		if value == t.value {
			// Still a look, for a run waiting for one.
			t.seenAt, t.seen = now, true
		}

		// An idle pause: counted once tracking carries on.
		return
	}

	t.seenAt, t.seen = now, true
	t.readAt, t.read = at, true

	resumed := running && !t.counting
	first := !t.known

	if resumed {
		// Changes count from this reading on.
		t.counting = true

		if !t.started {
			t.start, t.started = at, true
		}

		if len(t.samples) == 0 {
			// The rates always have a starting point.
			t.samples = append(t.samples, mesoSample{at: at, gained: t.gained})
		}
	}

	moved := (first || value != t.value) && !jump
	change := value - t.value

	if jump && open && t.known {
		// A big sale or purchase: a new start, and said so.
		t.leaveOut(change, now)
	}

	// Mesos never go down by grinding. A drop at a window's first look, or
	// at the first look after one, is a purchase that was not read in
	// time, not negative earnings.
	unreadSpend := moved && t.known &&
		(((open && t.windowReads == 0) || t.afterWindow) && value < t.value || t.afterWindow && t.lateChange)
	banking := !running && t.stale && t.known &&
		((open && t.windowReads == 0 && t.bankWindow) || (!open && t.bankInventory))

	switch {
	case banking:
		// What was earned before the trip, seen at last.
		t.bankWindow, t.bankInventory = false, false

		switch {
		case moved && unreadSpend:
			t.leaveOut(change, now)
		case moved:
			t.earn(change, at)
		}
	case moved && open && t.windowReads != 0 && t.known:
		// An exact change at a window.
		t.leaveOut(change, now)
	case moved && !running && !t.idlePause && t.known && t.started:
		// Anything while paused.
		t.leaveOut(change, now)
	case resumed && (t.stale || first):
		// A first or stale count is only a new start.
		t.stale = false
		t.samples = append(t.samples, mesoSample{at: at, gained: t.gained})
	case running && moved && t.known:
		if t.dropNext || unreadSpend {
			t.leaveOut(change, now)
		} else {
			t.earn(change, at)
		}
	}

	t.dropNext = false

	if open {
		t.windowReads++
	} else {
		t.afterWindow, t.lateChange = false, false
	}

	t.snapBack(value, now)
	t.value, t.known = value, true
}

// earn counts amount as gained at counted time at.
func (t *MesoTracker) earn(amount int64, at float64) {
	t.gained += amount
	t.samples = append(t.samples, mesoSample{at: at, gained: t.gained})

	for len(t.samples) > 2 && t.samples[1].at <= at-t.rules.RollingSeconds {
		t.samples = t.samples[1:]
	}
}

// leaveOut keeps amount apart as not earned.
func (t *MesoTracker) leaveOut(amount int64, now time.Time) {
	t.ignored = mesoIgnored{amount: amount, window: t.window, at: now, set: true}

	if amount < 0 {
		t.leftOut -= amount
	} else {
		t.leftIn += amount
	}
}

// Value is the confirmed mesos count. It is false before the first one.
func (t *MesoTracker) Value() (int64, bool) {
	return t.value, t.known
}

// SeenAt is when the count was last confirmed. It is false before the first
// look. With Gained it is the look the log is given.
func (t *MesoTracker) SeenAt() (time.Time, bool) {
	return t.seenAt, t.seen
}

// Gained is the mesos earned so far.
func (t *MesoTracker) Gained() int64 {
	return t.gained
}

// Started is true once a count was confirmed while the session ran: that
// count is where counting started from.
func (t *MesoTracker) Started() bool {
	return t.started
}

// LastRead is the counted time of the last confirmed count, in seconds. It
// is false before the first one.
func (t *MesoTracker) LastRead() (float64, bool) {
	return t.readAt, t.read
}

// Span is the counted time PerHour divides by, in seconds: from where
// counting started up to the last look. It is zero before counting started.
func (t *MesoTracker) Span(elapsed time.Duration) float64 {
	if !t.started {
		return 0
	}

	return t.end(elapsed) - t.start
}

// Stale is true while the count is from before a pause, so what changed
// since is unknown.
func (t *MesoTracker) Stale() bool {
	return t.stale
}

// Window is the money window that is open, MoneyNone for none.
func (t *MesoTracker) Window() valobj.MoneyWindow {
	return t.window
}

// LeftIn is the mesos that came in at windows and were not counted (sold,
// withdrawn, traded for).
func (t *MesoTracker) LeftIn() int64 {
	return t.leftIn
}

// LeftOut is the mesos that went out at windows and were not counted
// (bought, deposited, traded away).
func (t *MesoTracker) LeftOut() int64 {
	return t.leftOut
}

// end is the counted time the rates run up to: the last look, not now, so
// that the numbers hold still while nobody looks.
func (t *MesoTracker) end(elapsed time.Duration) float64 {
	if t.read {
		return t.readAt
	}

	return elapsed.Seconds()
}

// PerHour is the mesos gained per hour of counted time, up to the last look.
// It is false until Rules.Meso.RateSeconds were counted.
func (t *MesoTracker) PerHour(elapsed time.Duration) (float64, bool) {
	end := t.end(elapsed)
	if !t.started || end-t.start < t.rules.RateSeconds {
		return 0, false
	}

	return float64(t.gained) / (end - t.start) * 3600, true
}

// PerFiveMinutes is the mesos gained over the last Rules.Meso.RollingSeconds
// before the last look, or at that rate when less was counted. It is false
// until Rules.Meso.RecentSeconds were.
func (t *MesoTracker) PerFiveMinutes(elapsed time.Duration) (float64, bool) {
	if !t.started {
		return 0, false
	}

	end := t.end(elapsed)
	from := max(t.start, end-t.rules.RollingSeconds)

	if end-from < t.rules.RecentSeconds {
		return 0, false
	}

	return (float64(t.gained) - t.gainedAt(from)) / (end - from) * t.rules.RollingSeconds, true
}

// RecentPerHour is PerFiveMinutes as a rate per hour, which is how the
// overlay shows the last five minutes beside the session's rate.
func (t *MesoTracker) RecentPerHour(elapsed time.Duration) (float64, bool) {
	recent, ok := t.PerFiveMinutes(elapsed)
	if !ok || !(t.rules.RollingSeconds > 0) {
		return 0, false
	}

	return recent * 3600 / t.rules.RollingSeconds, true
}

// gainedAt is the mesos gained by counted time at, taking a steady rate
// between two looks.
func (t *MesoTracker) gainedAt(at float64) float64 {
	before := mesoSample{at: t.start}
	if len(t.samples) != 0 {
		before = t.samples[0]
	}

	for i := range t.samples {
		s := t.samples[i]

		if s.at > at {
			if s.at == before.at {
				// at is before the first look there is.
				return float64(s.gained)
			}

			return float64(before.gained) + float64(s.gained-before.gained)*(at-before.at)/(s.at-before.at)
		}

		before = s
	}

	return float64(before.gained)
}
