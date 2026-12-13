package domain

import (
	"math"
	"sort"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// seenReading is one distinct reading of this level and what it counts for
// when the requirement is learned.
type seenReading struct {
	exp    int64
	pct    float64
	weight int
}

// reqEstimate is what one reading says the level's requirement is, how far
// off it may be as a share, and its weight.
type reqEstimate struct {
	req    float64
	err    float64
	weight int
}

// pendingChange is a change waiting for more readings to agree: the reading
// that last showed it and how many in a row have.
type pendingChange struct {
	exp int64
	pct float64
	n   int
}

// pendingBadge is a level-up on a bar without a number waiting for the badge
// to show the next level again: that level, and how many readings in a row
// have shown it.
type pendingBadge struct {
	level int
	n     int
}

// barFormat is what the bar showed at the last reading.
type barFormat uint8

const (
	// formatNone: nothing was read yet.
	formatNone barFormat = iota
	// formatExact: the number and the percentage.
	formatExact
	// formatPercent: the percentage alone.
	formatPercent
)

// recentRead is a trusted EXP and the number of the reading that gave it.
type recentRead struct {
	read int
	exp  int64
}

// rateSample is the EXP gained when the session's clock stood at elapsed.
type rateSample struct {
	elapsed time.Duration
	gained  int64
}

// ExpTracker turns noisy readings of the EXP line into trustworthy gains.
//
// Every level takes a fixed amount of EXP (the requirement), and the bar
// shows EXP = percent of it. The requirement comes from the EXP table as
// soon as two clean readings in a row point at the same level; without the
// table it is learned from several different readings that agree. From then
// on a reading only counts when its EXP and its percentage agree with the
// requirement. A misread digit breaks that, so it is ignored instead of
// being counted as a gain.
//
// Time never comes from a clock here: Start, Pause, Observe and the rates
// take now from the caller. The tracker keeps its own stopwatch, which runs
// between Start and Pause.
//
// A bar that shows the percentage alone ("EXP. [58.47%]") is fed through
// ObservePercent with the level read from the status bar's badge, typed in,
// or carried over from when the bar showed its number. Its EXP is the
// level's requirement from the table times the percentage: an estimate,
// and Estimated says so from then on.
//
// ExpTracker holds state and belongs to the engine goroutine.
type ExpTracker struct {
	rules  TrackerRules
	levels ports.Levels

	running bool
	accum   time.Duration
	resumed time.Time

	// exp and pct are the last trusted reading, when known is true.
	known bool
	exp   int64
	pct   float64
	// lastRead is the latest reading, trusted or not, for display.
	lastRead    valobj.ExpCandidate
	hasLastRead bool

	// req is the EXP the current level takes, zero while unknown.
	// reqExact is true when it came straight from the EXP table.
	req      float64
	reqExact bool
	// tableLevel is the level the last clean reading pointed at, zero for
	// none, and tableRun how many in a row have pointed at it.
	tableLevel int
	tableRun   int
	// seen holds the distinct readings of this level, oldest first.
	seen []seenReading
	// pending is a big change or a drop waiting for confirmation.
	pending *pendingChange
	// recent holds the latest trusted readings; reads counts every
	// reading fed, as their clock.
	recent []recentRead
	reads  int
	// misfits counts the readings in a row that did not fit req.
	misfits int
	// pendingLevel is a level-up waiting for confirmation.
	pendingLevel *pendingChange
	// levelStart is the reading right after a level-up, not yet checked
	// against the new requirement.
	levelStart *valobj.ExpCandidate
	// prevReq is the previous level's requirement, which bounds the new
	// one. Zero before the first level-up.
	prevReq float64
	// beforeDeath is the trusted EXP just before the last death.
	beforeDeath *recentRead

	deaths   int
	lastLoss float64
	gained   int64
	levelUps int
	samples  []rateSample

	// format is what the bar showed at the last reading.
	format barFormat
	// estimated is true once some EXP here came from a percentage alone.
	estimated bool
	// levelSource is where the level a percentage-only bar is estimated
	// from came from.
	levelSource valobj.LevelSource
	// pendingBadge is a level-up on a bar without a number waiting for
	// the badge to confirm it, and wrapReads the readings in a row spent
	// waiting for a level after the percentage wrapped.
	pendingBadge *pendingBadge
	wrapReads    int
}

// NewExpTracker builds a tracker from rules.Tracker over the EXP table.
func NewExpTracker(rules Rules, levels ports.Levels) *ExpTracker {
	return &ExpTracker{rules: rules.Tracker, levels: levels}
}

// Reset forgets everything: the numbers, the level and the stopwatch.
func (t *ExpTracker) Reset() {
	*t = ExpTracker{rules: t.rules, levels: t.levels}
}

// Start starts the stopwatch at now. It does nothing while it runs.
func (t *ExpTracker) Start(now time.Time) {
	if t.running {
		return
	}

	t.running = true
	t.resumed = now
}

// Pause stops the stopwatch as of end: now, or an earlier moment such as the
// last EXP gain, so that idle time does not count.
func (t *ExpTracker) Pause(end time.Time) {
	if !t.running {
		return
	}

	if d := end.Sub(t.resumed); d > 0 {
		t.accum += d
	}

	t.running = false
}

// StartOver puts the numbers back to zero and stops the stopwatch, keeping
// what is known about the level and the current EXP (the session uses it for
// a new map in Phase 7).
func (t *ExpTracker) StartOver() {
	t.running = false
	t.accum = 0
	t.resumed = time.Time{}
	t.gained, t.levelUps, t.deaths = 0, 0, 0
	t.samples = nil
	t.estimated = false
}

// Running is true while the stopwatch runs.
func (t *ExpTracker) Running() bool {
	return t.running
}

// Elapsed is the time counted so far.
func (t *ExpTracker) Elapsed(now time.Time) time.Duration {
	if !t.running {
		return t.accum
	}

	if d := now.Sub(t.resumed); d > 0 {
		return t.accum + d
	}

	return t.accum
}

// Trusted is the last reading the tracker trusted. It is false before the
// first one, and for a moment after the level was worked out again.
func (t *ExpTracker) Trusted() (valobj.ExpCandidate, bool) {
	return valobj.ExpCandidate{Exp: t.exp, Percent: t.pct}, t.known
}

// LastRead is the latest reading fed, trusted or not. It is false before the
// first one.
func (t *ExpTracker) LastRead() (valobj.ExpCandidate, bool) {
	return t.lastRead, t.hasLastRead
}

// Requirement is the EXP the current level takes. It is false while that is
// not known.
func (t *ExpTracker) Requirement() (float64, bool) {
	return t.req, t.req > 0
}

// Level is the current level, from the requirement. It is false while the
// requirement is unknown or is no level's in the table.
func (t *ExpTracker) Level() (int, bool) {
	return t.levels.ForRequirement(t.req)
}

// Gained is the EXP gained while the stopwatch ran.
func (t *ExpTracker) Gained() int64 {
	return t.gained
}

// LevelUps is the number of level-ups seen while the stopwatch ran.
func (t *ExpTracker) LevelUps() int {
	return t.levelUps
}

// Deaths is the number of deaths seen.
func (t *ExpTracker) Deaths() int {
	return t.deaths
}

// LastLoss is the share of the level's EXP the last death cost, in percent.
func (t *ExpTracker) LastLoss() float64 {
	return t.lastLoss
}

// Rate is the EXP per hour over the counted time. It is false until
// Rules.Tracker.RateMinSeconds have been counted. A misread's gain taken
// back can dip the total below zero for a moment; the rate never shows that.
func (t *ExpTracker) Rate(now time.Time) (float64, bool) {
	seconds := t.Elapsed(now).Seconds()
	if seconds < t.rules.RateMinSeconds {
		return 0, false
	}

	return math.Max(0, float64(t.gained)) / seconds * 3600, true
}

// RollingRate is the EXP per hour between the oldest and the newest gain of
// the last Rules.Tracker.RollingSeconds of counted time. It is false until
// those are Rules.Tracker.RollingMinSeconds apart.
func (t *ExpTracker) RollingRate() (float64, bool) {
	if len(t.samples) < 2 {
		return 0, false
	}

	first, last := t.samples[0], t.samples[len(t.samples)-1]
	span := (last.elapsed - first.elapsed).Seconds()

	if span < t.rules.RollingMinSeconds {
		return 0, false
	}

	return math.Max(0, float64(last.gained-first.gained)) / span * 3600, true
}

// Estimated is true once some of the EXP here came from a percentage alone,
// so the numbers are estimates. StartOver and Reset clear it.
func (t *ExpTracker) Estimated() bool {
	return t.estimated
}

// PercentMode is true while the bar shows only a percentage, so the EXP
// coming in is an estimate.
func (t *ExpTracker) PercentMode() bool {
	return t.format == formatPercent
}

// LevelSource is where the level a percentage-only bar is estimated from
// came from: the badge, the player, or neither (the bar's own number).
func (t *ExpTracker) LevelSource() valobj.LevelSource {
	return t.levelSource
}

// Observe feeds the guesses for one look at a bar that shows its number,
// best first. confident says they matched the game's font and fit the EXP
// table. It returns whether a guess was trusted and what was made of it.
func (t *ExpTracker) Observe(candidates []valobj.ExpCandidate, confident bool, now time.Time) valobj.ExpVerdict {
	t.switchFormat(formatExact)

	return t.observe(candidates, confident, now)
}

// switchFormat notes what the bar shows. A bar that went from showing its
// number to only a percentage, or back: the estimate and the real EXP differ
// by rounding, so the next reading starts a fresh baseline and is not a
// gain.
func (t *ExpTracker) switchFormat(kind barFormat) {
	if t.format != formatNone && t.format != kind {
		t.known, t.pending, t.beforeDeath = false, nil, nil
		t.pendingLevel, t.pendingBadge, t.levelStart = nil, nil, nil
		// The other format's numbers are off by rounding.
		t.recent = t.recent[:0]
		t.wrapReads = 0
	}

	t.format = kind
}

// ObservePercent feeds the percentage of a bar that shows no number ("EXP.
// [58.47%]"), with the level when it was read this look: level is zero for
// none, and source says where it came from. The EXP is an estimate: the
// level's requirement from the table times the percentage. It returns
// whether the reading was trusted and what was made of it, like Observe.
//
// A level-up needs the percentage to fall and the next level to be read
// Rules.Tracker.PercentLevelUpReads times in a row: a wrap alone never
// makes one.
func (t *ExpTracker) ObservePercent(pct float64, level int, source valobj.LevelSource, now time.Time) valobj.ExpVerdict {
	if !(pct >= 0 && pct < 100) {
		return valobj.ExpVerdict{Note: valobj.ExpNoteUnreadable}
	}

	if level != 0 {
		if _, ok := t.levels.Need(level); !ok || level < 0 {
			return valobj.ExpVerdict{Note: valobj.ExpNoteLevelUnsupported}
		}
	}

	cur, known := t.levels.ForRequirement(t.req)
	if t.req == 0 {
		known = false
	}

	if !known {
		if level == 0 {
			return valobj.ExpVerdict{Note: valobj.ExpNoteLevelWaiting}
		}

		t.useLevel(level, source)
		cur = level
	}

	if level != 0 && level == cur && source != valobj.LevelSourceNone {
		// A level read from the badge beats a carried or typed one.
		t.levelSource = source
	}

	r := &t.rules

	// A percentage that wrapped around (the level went up, or a misread):
	// only the next level, read, says which.
	wrapped := t.known && t.format == formatPercent && t.pct-pct > r.LevelUpPercentDrop

	switch {
	case level != 0 && level != cur:
		// The next level with a lower percentage, whatever the bar showed
		// before and however far it fell: a level-up.
		fell := t.known && pct < t.pct

		if (wrapped || fell) && level == cur+1 {
			n := 1
			if t.pendingBadge != nil && t.pendingBadge.level == level {
				n = t.pendingBadge.n + 1
			}

			t.pendingBadge, t.pendingLevel = &pendingBadge{level: level, n: n}, nil

			if n < r.PercentLevelUpReads {
				return valobj.ExpVerdict{Note: valobj.ExpNoteLevelUpPending}
			}

			need, _ := t.levels.Need(level)

			t.estimated = true
			t.enterLevel(int64(math.RoundToEven(float64(need)*pct/100)), pct, float64(need), now)
			t.levelSource = source

			return valobj.ExpVerdict{Accepted: true, Note: valobj.ExpNoteLevelUp}
		}

		if t.gained != 0 {
			return valobj.ExpVerdict{Note: valobj.ExpNoteLevelChanged}
		}

		// Nothing counted yet: the newer reading wins.
		t.useLevel(level, source)
		cur = level
	case wrapped:
		if level != 0 {
			// A look where the badge was not read does not cancel a
			// level-up seen before it.
			t.pendingBadge, t.pendingLevel = nil, nil
		}

		t.wrapReads++

		if t.wrapReads < r.WrapWaitReads {
			return valobj.ExpVerdict{Note: valobj.ExpNoteWrapped}
		}

		// Nothing explained it for a minute: the level is unknown again,
		// and the next one read (even a new one) is taken as it is, with
		// a fresh start.
		t.ForgetLevel()
		t.wrapReads = 0

		return valobj.ExpVerdict{Note: valobj.ExpNoteLevelWaiting}
	}

	t.wrapReads = 0
	t.pendingBadge, t.pendingLevel = nil, nil
	t.switchFormat(formatPercent)
	t.estimated = true

	need, _ := t.levels.Need(cur)

	return t.observe([]valobj.ExpCandidate{{Exp: int64(math.RoundToEven(float64(need) * pct / 100)), Percent: pct}}, true, now)
}

// useLevel starts estimating from this level: a fresh baseline, nothing is
// counted for the change.
func (t *ExpTracker) useLevel(level int, source valobj.LevelSource) {
	need, _ := t.levels.Need(level)

	t.req, t.reqExact, t.levelSource = float64(need), true, source
	t.known, t.pending, t.pendingLevel, t.pendingBadge, t.levelStart = false, nil, nil, nil, nil
}

// SetLevel gives the level from outside the bar: typed in. It is false when
// the EXP table has no such level, and nothing changes.
func (t *ExpTracker) SetLevel(level int, source valobj.LevelSource) bool {
	if _, ok := t.levels.Need(level); !ok || level < 1 {
		return false
	}

	t.useLevel(level, source)

	return true
}

// ForgetLevel drops the level: another character, or a level that cannot be
// trusted. There is nothing to estimate from until one is read again.
func (t *ExpTracker) ForgetLevel() {
	t.req, t.reqExact, t.tableLevel, t.tableRun, t.levelSource = 0, false, 0, 0, valobj.LevelSourceNone
	t.known, t.pending, t.pendingLevel, t.pendingBadge, t.levelStart = false, nil, nil, nil, nil
	t.seen = nil
}

// observe is what Observe and ObservePercent share.
func (t *ExpTracker) observe(candidates []valobj.ExpCandidate, confident bool, now time.Time) valobj.ExpVerdict {
	usable := make([]valobj.ExpCandidate, 0, len(candidates))

	for i := range candidates {
		if candidates[i].Percent >= 0 && candidates[i].Percent < 100 {
			usable = append(usable, candidates[i])
		}
	}

	if len(usable) == 0 {
		return valobj.ExpVerdict{Note: valobj.ExpNoteUnreadable}
	}

	t.reads++
	t.lastRead, t.hasLastRead = usable[0], true

	if t.checkLevelUp(usable, now) {
		return valobj.ExpVerdict{Accepted: true, Note: valobj.ExpNoteLevelUp}
	}

	if t.pendingLevel != nil || t.pendingBadge != nil {
		// It looks like a level-up that is not confirmed yet: it is not
		// taken for EXP lost as well.
		return valobj.ExpVerdict{Note: valobj.ExpNoteLevelUpPending}
	}

	if t.req == 0 && confident {
		t.reqFromTable(usable[0])
	}

	t.learnReq(usable, confident)

	if t.req == 0 {
		return valobj.ExpVerdict{Note: valobj.ExpNoteCalibrating}
	}

	good, found := valobj.ExpCandidate{}, false

	for i := range usable {
		if t.consistent(usable[i].Exp, usable[i].Percent) {
			good, found = usable[i], true

			break
		}
	}

	if !found {
		t.misfits++

		if t.reqExact && t.misfits >= t.rules.MisfitsToRelearn {
			// Nothing has fitted this level for a long while: the level
			// itself may be wrong. It is worked out again, and counting
			// starts afresh.
			t.req, t.reqExact, t.tableLevel, t.tableRun, t.misfits = 0, false, 0, 0, 0
			t.known, t.pending = false, nil
		}

		return valobj.ExpVerdict{Note: valobj.ExpNoteMisread}
	}

	t.misfits = 0
	e, p := good.Exp, good.Percent
	t.lastRead = good

	if t.levelStart != nil {
		// The first trusted reading after a level-up: the start value is
		// put right if it was misread.
		start := *t.levelStart
		t.levelStart = nil

		if !t.consistent(start.Exp, start.Percent) {
			fixed := int64(math.RoundToEven(start.Percent / 100 * t.req))
			t.addGain(fixed-start.Exp, now)

			if !t.known {
				// The requirement was worked out again since the
				// level-up: counting carries on from the start value.
				t.known, t.pct = true, start.Percent
			}

			t.exp = fixed
		}
	}

	if !t.known {
		t.trust(e, p)

		return valobj.ExpVerdict{Accepted: true, Note: valobj.ExpNoteBaseline}
	}

	delta := float64(e - t.exp)
	r := &t.rules

	if (r.DeathMin*t.req <= -delta || (e == 0 && delta < 0)) && -delta <= r.BigChange*t.req && !t.wasNear(e, r.Near) {
		// The EXP went down a few percent of the level, or to zero: dying
		// (it costs up to about a tenth). Once a second reading agrees,
		// the tracker carries on from the new number without counting
		// the loss, so a death does not drag the rate down.
		n := 1
		if t.pending != nil && math.Abs(float64(e-t.pending.exp)) <= r.Near*t.req {
			n = t.pending.n + 1
		}

		t.pending = &pendingChange{exp: e, pct: p, n: n}

		if n < r.ConfirmReads {
			return valobj.ExpVerdict{Note: valobj.ExpNoteDropPending}
		}

		t.pending = nil
		t.beforeDeath = &recentRead{read: t.reads, exp: t.exp}
		t.lastLoss = -delta / t.req * 100
		t.deaths++
		t.trust(e, p)

		return valobj.ExpVerdict{Accepted: true, Note: valobj.ExpNoteDied}
	}

	if t.beforeDeath != nil && t.reads-t.beforeDeath.read <= r.RecentReads && delta > 0 &&
		float64(e) >= float64(t.beforeDeath.exp)-r.Near*t.req {
		// Right back to where it was before "dying", in one go: those low
		// readings were a misread, not a death (EXP lost on dying comes
		// back only slowly, from monsters).
		t.beforeDeath = nil
		t.deaths = max(0, t.deaths-1)
		t.pending = nil
		t.trust(e, p)

		return valobj.ExpVerdict{Accepted: true, Note: valobj.ExpNoteBaseline}
	}

	if math.Abs(delta) > r.BigChange*t.req {
		// An unusually big change in one look: it is believed only when
		// the next reading agrees.
		n := 1
		if t.pending != nil && math.Abs(float64(e-t.pending.exp)) <= r.BigChange*t.req {
			n = t.pending.n + 1
		}

		t.pending = &pendingChange{exp: e, pct: p, n: n}

		if n < r.ConfirmReads {
			return valobj.ExpVerdict{Note: valobj.ExpNoteJumpPending}
		}

		if delta < 0 && !t.wasNear(e, r.BigChange) {
			// EXP never drops this much (dying costs at most a tenth,
			// level-ups are checked separately), so this is a misread,
			// even twice in a row. If it keeps showing up, the tracker
			// carries on from it without counting the drop.
			if n < r.DropReads {
				return valobj.ExpVerdict{Note: valobj.ExpNoteMisread}
			}

			t.pending = nil
			t.trust(e, p)

			return valobj.ExpVerdict{Accepted: true, Note: valobj.ExpNoteBaseline}
		}
	}

	t.pending = nil
	t.addGain(e-t.exp, now)
	t.trust(e, p)

	return valobj.ExpVerdict{Accepted: true, Note: valobj.ExpNoteCounted}
}

// trust makes (e, p) the last trusted reading.
func (t *ExpTracker) trust(e int64, p float64) {
	t.known, t.exp, t.pct = true, e, p
	t.remember(e)
}

// remember adds a trusted EXP to the recent ones, dropping the oldest past
// Rules.Tracker.RecentKept.
func (t *ExpTracker) remember(e int64) {
	t.recent = append(t.recent, recentRead{read: t.reads, exp: e})

	if over := len(t.recent) - t.rules.RecentKept; over > 0 {
		t.recent = append(t.recent[:0], t.recent[over:]...)
	}
}

// relErr is how precise EXP / percent is: the percentage is shown with two
// decimals.
func (t *ExpTracker) relErr(pct float64) float64 {
	return t.rules.ReqTolerance + t.rules.PercentStep/pct
}

// estimates is what each reading seen at this level says the requirement
// is. After a level-up only those in the range the new level can have are
// kept.
func (t *ExpTracker) estimates() []reqEstimate {
	out := make([]reqEstimate, 0, len(t.seen))

	for i := range t.seen {
		est := reqEstimate{
			req:    float64(t.seen[i].exp) / (t.seen[i].pct / 100),
			err:    t.relErr(t.seen[i].pct),
			weight: t.seen[i].weight,
		}

		if t.prevReq > 0 {
			if ratio := est.req / t.prevReq; ratio < t.rules.NextLevelMin || ratio > t.rules.NextLevelMax {
				continue
			}
		}

		out = append(out, est)
	}

	return out
}

// groupOf is the estimates that agree with a requirement of c known to
// within ce.
func groupOf(ests []reqEstimate, c, ce float64) []reqEstimate {
	var out []reqEstimate

	for i := range ests {
		if math.Abs(ests[i].req-c)/c <= ce+ests[i].err {
			out = append(out, ests[i])
		}
	}

	return out
}

// weightOf is the support of a group.
func weightOf(group []reqEstimate) int {
	sum := 0

	for i := range group {
		sum += group[i].weight
	}

	return sum
}

// centerOf is the requirement a group stands for: its estimates averaged,
// the precise ones counting for more.
func centerOf(group []reqEstimate) float64 {
	var top, bottom float64

	for i := range group {
		w := float64(group[i].weight) / (group[i].err * group[i].err)
		top += group[i].req * w
		bottom += w
	}

	return top / bottom
}

// learnReq works the level's requirement out of the different readings seen
// so far that agree with each other.
func (t *ExpTracker) learnReq(candidates []valobj.ExpCandidate, confident bool) {
	r := &t.rules

	weight := r.PlainWeight
	if confident {
		weight = r.ConfidentWeight
	}

	for i := range candidates {
		// A misread 0 says nothing about the requirement.
		if candidates[i].Percent < r.LearnMinPercent || candidates[i].Exp <= 0 {
			continue
		}

		at := -1

		for j := range t.seen {
			if t.seen[j].exp == candidates[i].Exp && t.seen[j].pct == candidates[i].Percent {
				at = j

				break
			}
		}

		if at < 0 {
			t.seen = append(t.seen, seenReading{exp: candidates[i].Exp, pct: candidates[i].Percent, weight: weight})
		} else {
			t.seen[at].weight = max(t.seen[at].weight, weight)
		}
	}

	if over := len(t.seen) - r.MaxSeen; over > 0 {
		t.seen = append(t.seen[:0], t.seen[over:]...)
	}

	ests := t.estimates()
	groups := make([][]reqEstimate, 0, len(ests))

	for i := range ests {
		groups = append(groups, groupOf(ests, ests[i].req, ests[i].err))
	}

	// Heaviest first; groups of one weight keep their order.
	sort.SliceStable(groups, func(a, b int) bool { return weightOf(groups[a]) > weightOf(groups[b]) })

	if len(groups) == 0 || weightOf(groups[0]) < r.MinWeight {
		return
	}

	best := groups[0]
	mid := centerOf(best)

	if t.req == 0 {
		// It is locked in only once one value clearly beats any other:
		// misreads can agree too.
		rival := -1

		for i := range groups {
			if ratio := centerOf(groups[i]) / mid; ratio < 1-r.SameReq || ratio > 1+r.SameReq {
				rival = i

				break
			}
		}

		if rival < 0 || float64(weightOf(best)) >= r.RivalRatio*float64(weightOf(groups[rival])) {
			t.req = mid
		}

		return
	}

	if t.reqExact {
		// Straight from the EXP table: misreads cannot move it.
		return
	}

	current := groupOf(ests, t.req, r.CurrentTolerance)
	ratio := mid / t.req

	if (ratio >= 1-r.SameReq && ratio <= 1+r.SameReq) || float64(weightOf(best)) < r.SwitchRatio*float64(weightOf(current))+r.SwitchExtra {
		if len(current) > 0 {
			t.req = centerOf(current)
		}

		return
	}

	// A different value now clearly has more support: the old one came
	// from misreads. The tracker switches, and starts the baseline again
	// so that the change is not counted as a gain.
	t.req, t.reqExact = mid, false
	t.known, t.pending = false, nil
}

// reqFromTable takes the level's requirement straight from the EXP table
// once enough clean readings in a row point at the same single level, so
// there is no wait for EXP gains (two in a row, Rules.Tracker.TableReads).
func (t *ExpTracker) reqFromTable(reading valobj.ExpCandidate) {
	level := 0

	if reading.Percent >= t.rules.TableMinPercent {
		if levels := t.levels.ForReading(reading.Exp, reading.Percent); len(levels) == 1 {
			level = levels[0]
		}
	}

	need, ok := t.levels.Need(level)
	if !ok {
		level = 0
	}

	// After a level-up, the next level takes more.
	if level != 0 && t.prevReq > 0 && float64(need) < t.rules.NextLevelMin*t.prevReq {
		level = 0
	}

	if level != 0 && level == t.tableLevel {
		t.tableRun++
	} else {
		t.tableRun = 1
	}

	t.tableLevel = level

	if level != 0 && t.tableRun >= t.rules.TableReads {
		t.req, t.reqExact = float64(need), true
	}
}

// fits is true when e EXP at p percent agrees with a requirement of req.
func (t *ExpTracker) fits(e int64, p, req float64) bool {
	return math.Abs(float64(e)/req*100-p) <= t.rules.ConsistBase+t.rules.ConsistPerPercent*p
}

// consistent is true when the reading agrees with the current requirement.
func (t *ExpTracker) consistent(e int64, p float64) bool {
	return t.fits(e, p, t.req)
}

// addGain counts amount, which may be negative when a misread that was a
// little too high is taken back. Nothing counts while the stopwatch stands.
func (t *ExpTracker) addGain(amount int64, now time.Time) {
	if !t.running {
		return
	}

	t.gained += amount

	at := t.Elapsed(now)
	t.samples = append(t.samples, rateSample{elapsed: at, gained: t.gained})

	window := time.Duration(t.rules.RollingSeconds * float64(time.Second))
	drop := 0

	for drop < len(t.samples) && at-t.samples[drop].elapsed > window {
		drop++
	}

	if drop > 0 {
		t.samples = append(t.samples[:0], t.samples[drop:]...)
	}
}

// wasNear is true when the EXP was within share of the requirement of e a
// moment ago. Going down to e is then the right number coming back after a
// misread that was too high, and counts, to cancel that out
// (Rules.Tracker.Near and Rules.Tracker.BigChange).
func (t *ExpTracker) wasNear(e int64, share float64) bool {
	for i := range t.recent {
		if t.reads-t.recent[i].read <= t.rules.RecentReads && math.Abs(float64(e-t.recent[i].exp)) <= share*t.req {
			return true
		}
	}

	return false
}

// checkLevelUp is true when a level-up was confirmed: the percentage fell a
// lot and the EXP started low again, for enough readings in a row.
//
// With the level known, readings that fit the next level's requirement from
// the table count, and Rules.Tracker.LevelUpReadsKnown in a row are enough.
// Otherwise a reading that still fits this level is never a level-up (it is
// the right number coming back after a misread that was too high), and as
// the next level's requirement is only known to be bigger, it takes
// LevelUpReadsUnknown.
func (t *ExpTracker) checkLevelUp(candidates []valobj.ExpCandidate, now time.Time) bool {
	if !t.known || t.req == 0 {
		return false
	}

	r := &t.rules

	next, nextKnown := int64(0), false
	if level, ok := t.levels.ForRequirement(t.req); ok {
		next, nextKnown = t.levels.Need(level + 1)
	}

	// exact is true when the hit fits the next level's requirement from
	// the table.
	hit, need, exact, found := valobj.ExpCandidate{}, 0, false, false

	for i := range candidates {
		e, p := candidates[i].Exp, candidates[i].Percent

		if !(t.pct-p > r.LevelUpPercentDrop && e < t.exp) {
			continue
		}

		switch {
		case nextKnown && t.fits(e, p, float64(next)):
			// It fits the next level exactly.
			hit, need, exact, found = candidates[i], r.LevelUpReadsKnown, true, true
		case t.consistent(e, p):
			// Still this level: not a level-up.
		case p >= r.LearnMinPercent && r.NextLevelMin*t.req <= float64(e)/(p/100) && float64(e)/(p/100) <= r.NextLevelMax*t.req:
			// The next level's requirement is similar or bigger.
			hit, need, exact, found = candidates[i], r.LevelUpReadsUnknown, false, true
		}

		if found {
			break
		}
	}

	if !found {
		t.pendingLevel, t.pendingBadge = nil, nil

		return false
	}

	// Each reading must carry on from the one before: the EXP only goes up
	// from there.
	span := t.req
	if nextKnown {
		span = float64(next)
	}

	n := 1
	if t.pendingLevel != nil {
		if step := float64(hit.Exp - t.pendingLevel.exp); step >= 0 && step <= r.BigChange*span {
			n = t.pendingLevel.n + 1
		}
	}

	t.pendingLevel, t.pendingBadge = &pendingChange{exp: hit.Exp, pct: hit.Percent, n: n}, nil

	if n < need {
		return false
	}

	// With the table the new level's requirement is known: no relearning.
	newReq := 0.0
	if exact {
		newReq = float64(next)
	}

	t.enterLevel(hit.Exp, hit.Percent, newReq, now)

	return true
}

// enterLevel is a confirmed level-up: the rest of the old level and e count
// as gained. newReq is the new level's requirement when the table gives it,
// zero when it has to be learned again.
func (t *ExpTracker) enterLevel(e int64, p, newReq float64, now time.Time) {
	t.pendingLevel, t.pendingBadge, t.pending = nil, nil, nil

	if t.running {
		t.levelUps++
	}

	t.addGain(int64(math.RoundToEven(t.req-float64(t.exp)))+e, now)
	t.exp, t.pct = e, p
	t.prevReq = t.req
	t.req, t.reqExact = newReq, newReq > 0
	t.tableLevel, t.tableRun = 0, 0
	t.seen = nil
	// The old level's numbers mean nothing now.
	t.recent = t.recent[:0]
	t.remember(e)
	t.levelStart = &valobj.ExpCandidate{Exp: e, Percent: p}
}
