package domain

import (
	"strconv"
	"strings"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// waitReason is why a started session stands still by itself.
type waitReason uint8

const (
	// waitNone: it is not waiting.
	waitNone waitReason = iota
	// waitIdle: no EXP came in for Rules.Session.GapSeconds.
	waitIdle
	// waitMap: the character left the map the numbers are for.
	waitMap
	// waitBlind: the minimap's name has been out of sight for so long
	// that the map is no longer known.
	waitBlind
)

// Session is what is on screen: the EXP since Start, and when counting
// pauses by itself, with the status pill, the status line and the count of
// readings turned down.
//
// After Start it counts until Pause, except that it pauses by itself when no
// EXP comes in for Rules.Session.GapSeconds, and carries on at the next EXP
// gain. Time spent paused never counts: an idle pause puts the clock back to
// the last gain, and the gain that ends a pause starts the clock again
// rather than counting, as a log stretch's first gain does.
//
// A bar that shows only its percentage is tracked from the level: read from
// the status bar's badge, typed in (SetLevel) once the badge has failed
// Rules.Session.LevelFailsForFallback times, or carried over from when the
// bar showed its number. A level belongs to a character, so the name row is
// watched: when its picture differs on Rules.Session.CharacterLooks looks in
// a row the session starts over. The picture is only compared; the name is
// never read, stored or logged.
//
// Mesos are counted beside the EXP by a MesoTracker: every look says which
// shop, storage or trade window is open, and the mesos count when it was
// read. The tracker counts against the EXP's clock, stands still when the
// session does, and takes Pause as a possible trip to town.
//
// The numbers are for one map. Leaving it pauses the session; the next EXP
// gain carries on, from zero when it comes on another map. With "No Reset"
// switched on the numbers carry on across maps instead. When the minimap's
// name has been out of sight for Rules.Session.MapBlindSeconds the map may
// have changed unnoticed, so the session pauses until the name is back. The
// name arrives already spelt the way the log names maps (Reading.Map, set by
// the Watch through Journal.Canonical); the towns come from the injected map
// list. "Log this run", switched off, keeps the run going on out of the log;
// it switches itself on again when the session pauses by itself and at a
// Reset. What the farming log takes from every look is put in Snapshot.Log.
//
// Potions are Phase 8 of docs/plan.md.
//
// Session holds state and belongs to the engine goroutine. It implements
// ports.Session.
type Session struct {
	rules  SessionRules
	names  NameRules
	levels ports.Levels
	exp    *ExpTracker
	meso   *MesoTracker

	// window is the shop, storage or trade window the last look saw open,
	// and mesoAsk what the mesos tracker asks of the player (to open the
	// inventory), empty for nothing.
	window  valobj.MoneyWindow
	mesoAsk string

	// on is true from Start to Pause, also while the session waits.
	on       bool
	waiting  waitReason
	lastGain time.Time

	// maps knows the towns; nil for none.
	maps ports.Maps
	// mapName is the map the numbers are for and here the map the character
	// is on now, both empty while unknown. shown is the last map name read,
	// as the log names it, and mapRead the same as it was read: they stay
	// while the name is out of sight.
	mapName string
	here    string
	shown   string
	mapRead string
	// job is the class last read.
	job string
	// noReset: the numbers carry on across maps. logRun: the run going on
	// is logged.
	noReset bool
	logRun  bool
	// mapHidden is true while the session is on and the minimap's name
	// has been out of sight for Rules.Session.MapHiddenSeconds; mapBackAt
	// is when it last came back. mapNote is the look's own word on why no
	// name can be read.
	mapHidden bool
	mapBackAt time.Time
	mapBack   bool
	mapNote   string
	// switchNote is what the status line says about a switch just thrown
	// (No Reset, Log this run), and switchAt when.
	switchNote string
	switchAt   time.Time
	// lookGain is the EXP the last look counted for the log.
	lookGain int64

	// level is the last level known, kept while the tracker works the
	// requirement out again. Zero while unknown.
	level int
	// rejected counts the readings in a row the tracker turned down.
	rejected int
	// foundAt is when the bar was last read while the level was known,
	// or first read at all.
	foundAt time.Time
	found   bool
	// levelUpAt and diedAt are when the last level-up and the last death
	// were confirmed.
	levelUpAt time.Time
	leveledUp bool
	diedAt    time.Time
	died      bool

	// problem is why the last look fed the tracker nothing, as the status
	// line says it. Empty when it did.
	problem string
	// geometry is the last look's frame-geometry problem, or nil.
	geometry error

	// percentOnly is true when the last reading fed was of a bar without
	// a number. levelWait is true while such a bar waits for its level,
	// and pctNote what the tracker made of the last such reading.
	percentOnly bool
	levelWait   bool
	pctNote     valobj.ExpNote
	// badgeLevel is true when the last look held a level read from the
	// badge, and badgeFails how many badge reads in a row had failed by
	// then.
	badgeLevel bool
	badgeFails int
	// typedLevel is the level the player typed in last, for the status
	// line, and typedAt when.
	typedLevel int
	typedAt    time.Time
	// refusedLevel is a level typed in that the EXP table does not have,
	// zero for none, for the status line.
	refusedLevel int

	// name is the latest picture of the name row, nil when the row was
	// not in sight, and nameJudged whether it was held against charPrint
	// already. charPrint is the picture of the character the level
	// belongs to. They are compared and nothing else: never formatted,
	// stored or logged.
	name       *valobj.NamePrint
	nameJudged bool
	charPrint  *valobj.NamePrint
	// nameLooked is true once some look pictured the name row, in sight
	// or not. Before that a missing picture says nothing about a cover.
	nameLooked bool
	// charDiff counts the pictures in a row that showed another name, and
	// sameChar is true when the last one judged showed the kept one.
	charDiff int
	sameChar bool
	// nameNote is what the status line adds about the name row, empty
	// for nothing.
	nameNote string
	// staleLevel is the level the character before this one had, which a
	// reading may still carry for a moment, and staleAt when the other
	// character was found.
	staleLevel int
	staleAt    time.Time
	hasStale   bool
	// otherAt is when another character was last found.
	otherAt time.Time
	other   bool

	// potions counts what is used from the potion bar while potionsOn
	// (Settings.PotionsOn), and prices is what each item costs: the
	// player's prices over the table's (whose own are zero).
	potions     *PotionTracker
	potionRules PotionTrackerRules
	table       *entity.PotionTable
	potionsOn   bool
	prices      PotionPrices
	// barSeen is whether the last look at the potion bar saw it, and
	// barUnseenAt since when the bar has not been seen while counting
	// (barUnseen false while it is seen, or nothing is counted).
	barSeen     bool
	barUnseen   bool
	barUnseenAt time.Time
	// netBase and netEnd are what the potion tracker had used at the first
	// confirmed mesos count since the session started and at the latest
	// one: the net counts the priced potions used between the two (while
	// Potions is on), over the same stretch as the mesos earned. netReadAt
	// is the counted time of the latest count, and netSet is true once
	// netBase was taken, which is when the mesos count starts, whatever the
	// Potions switch says: from then on the net is known.
	netBase   map[string]int
	netEnd    map[string]int
	netReadAt float64
	netSet    bool

	// stars counts the throwing stars used, read from the inventory's Use
	// tab, while starsOn (Settings.StarsOn).
	stars   *StarTracker
	starsOn bool

	// party is the party size, 1 (the default) until a size was read
	// twice in a row, which partyRead says; partySeen is the size the
	// last party looks read and partyLooks how many of them in a row.
	// partyHeld is true while the party list cannot be read and the size
	// is the one seen a moment ago.
	party      int
	partyRead  bool
	partySeen  int
	partyLooks int
	partyHeld  bool
}

// SessionOption sets an optional dependency of a Session.
type SessionOption func(s *Session)

// WithMaps gives the session the game's map list, which knows the towns:
// nothing is logged there.
func WithMaps(maps ports.Maps) SessionOption {
	return func(s *Session) {
		s.maps = maps
	}
}

// WithPotionTable gives the session the potion table, whose items are the
// ones the potion bar names: the prices the player did not set are the
// table's (zero: they are not shipped).
func WithPotionTable(table *entity.PotionTable) SessionOption {
	return func(s *Session) {
		s.table = table
	}
}

// NewSession builds a session from rules.Session, with its own EXP tracker
// over the EXP table, its own mesos tracker and its own potion tracker.
// Potions are not counted until SetPotions switches them on: the program
// applies the stored settings (on by default) before its first look.
func NewSession(rules Rules, levels ports.Levels, opts ...SessionOption) *Session {
	s := &Session{
		rules:       rules.Session,
		names:       rules.Name,
		levels:      levels,
		exp:         NewExpTracker(rules, levels),
		meso:        NewMesoTracker(rules),
		potions:     NewPotionTracker(rules),
		potionRules: rules.Potions,
		stars:       NewStarTracker(rules),
		logRun:      true,
		party:       1,
	}

	for i := range opts {
		opts[i](s)
	}

	s.prices = NewPotionPrices(s.table, nil)

	return s
}

// SetPotions switches the counting of potions on or off and sets the
// player's prices (Settings.PotionsOn and PotionPrices). Off, nothing used
// meanwhile counts when it is switched on again.
func (s *Session) SetPotions(on bool, prices map[string]int64) {
	s.potionsOn = on
	s.prices = NewPotionPrices(s.table, prices)

	if !on {
		s.potions.Pause()
		s.barUnseen = false
	}
}

// SetStars switches the counting of throwing stars on or off
// (Settings.StarsOn). A flip starts the tracker's looks over: nothing thrown
// while it was off counts, and the log never subtracts across it.
func (s *Session) SetStars(on bool) {
	if on == s.starsOn {
		return
	}

	s.starsOn = on
	s.stars.Switch()
}

// Start starts or resumes counting at now. The numbers are for the map the
// character is on, unless they already are for one.
func (s *Session) Start(now time.Time) {
	s.on, s.waiting, s.lastGain = true, waitNone, now

	if len(s.mapName) == 0 {
		s.mapName = s.here
	}

	s.exp.Start(now)
}

// Pause stops counting until the next Start.
func (s *Session) Pause(now time.Time) {
	s.on, s.waiting = false, waitNone
	s.exp.Pause(now)
	// A trip to town may follow. The inventory can bank what was earned
	// only while still on the map the numbers are for, which is taken for
	// granted while the map is not known.
	s.meso.Pause(true, len(s.mapName) == 0 || len(s.here) == 0 || s.here == s.mapName)
	s.potions.Pause()
}

// SetNoReset switches "No Reset": with it on, changing maps never starts new
// numbers, and the session does not pause when the minimap's name is out of
// sight. The status line says what changed for
// Rules.Session.NoResetNoteSeconds.
func (s *Session) SetNoReset(on bool, now time.Time) {
	if on == s.noReset {
		return
	}

	s.noReset = on
	s.switchAt = now

	if on {
		s.switchNote = "No Reset is on: changing maps or going AFK won't start new numbers."
	} else {
		s.switchNote = "No Reset is off: a new map starts new numbers again."
	}
}

// SetLogRun switches "Log this run". Off, the run going on stays out of the
// log.
func (s *Session) SetLogRun(on bool, now time.Time) {
	if on == s.logRun {
		return
	}

	s.logRun = on
	s.switchAt = now

	if on {
		s.switchNote = "Logging this run again."
	} else {
		s.switchNote = "This run won't be logged. Logging turns back on when you leave the map or stop getting EXP."
	}
}

// wait pauses the session by itself: the clock goes back to the last gain,
// and unless it is only idle the mesos count goes stale, because a shop or a
// trade may follow.
func (s *Session) wait(why waitReason, now time.Time) {
	end := s.lastGain
	if now.Before(end) {
		end = now
	}

	s.exp.Pause(end)
	s.meso.Pause(why != waitIdle, false)
	s.potions.Pause()
	s.waiting = why
}

// mapSeen takes in a map name just read, already as the log names it.
func (s *Session) mapSeen(name string, now time.Time) {
	if s.waiting == waitBlind {
		// In sight again: the usual rule decides (the same map carries
		// on, another has new numbers).
		s.waiting = waitMap
	}

	s.here = name

	if len(s.mapName) != 0 && name != s.mapName && !s.on {
		// Walked off after pausing: a look at the inventory here is not
		// just earnings.
		s.meso.bankInventory = false
	}

	if !s.on {
		return
	}

	switch {
	case len(s.mapName) == 0:
		s.mapName = name
	case name != s.mapName && s.noReset:
		if s.waiting == waitIdle {
			// Off the map while idle: a shop trip may follow.
			s.meso.Pause(true, false)
		}

		// The numbers carry on: they are for every map since Start.
		s.mapName = name
	case name != s.mapName:
		// Left the map.
		switch {
		case s.exp.Running():
			s.wait(waitMap, now)
		case s.waiting != waitNone:
			if s.waiting == waitIdle {
				// An idle pause kept the count; off the map it goes
				// stale.
				s.meso.Pause(true, false)
			}

			s.waiting = waitMap
		}
	}
}

// mapBlind says that the minimap's name has been out of sight for a while
// (hidden, covered, or closed): the map may have changed unnoticed, so the
// session pauses instead of carrying on under the old name, until the name
// can be read again. With No Reset another map changes nothing.
func (s *Session) mapBlind(now time.Time) {
	s.here = ""

	if s.waiting == waitBlind || !s.on || s.noReset {
		return
	}

	switch {
	case s.exp.Running():
		s.wait(waitBlind, now)
	case s.waiting != waitNone:
		s.waiting = waitBlind
	}
}

// observeMap takes in what the look says about the class and the map: a name
// just read, how long the minimap's name has been out of sight, and the
// look's own note.
func (s *Session) observeMap(r *valobj.Reading, now time.Time) {
	if len(r.Job) != 0 {
		s.job = r.Job
	}

	if len(r.Map) != 0 {
		s.shown, s.mapRead = r.Map, r.MapRead
		if len(s.mapRead) == 0 {
			s.mapRead = r.Map
		}

		waited := s.waiting

		s.mapSeen(r.Map, now)
		s.afterPause(waited)
	}

	blind := 0.0
	if !r.MapSeenAt.IsZero() {
		blind = now.Sub(r.MapSeenAt).Seconds()
	}

	hidden := s.on && len(s.shown) != 0 && blind > s.rules.MapHiddenSeconds
	if hidden != s.mapHidden {
		s.mapHidden = hidden

		if !hidden {
			// Says "back" for a few seconds.
			s.mapBackAt, s.mapBack = now, true
		}
	}

	if s.on && len(s.shown) != 0 && blind > s.rules.MapBlindSeconds {
		s.mapBlind(now)
	}

	s.mapNote = r.MapNote
}

// RenameMaps puts the session's map names through rename, after a map of the
// log was renamed, so that the renamed map is not taken for a new one.
func (s *Session) RenameMaps(rename func(name string) string) {
	if len(s.shown) != 0 {
		s.shown = rename(s.shown)
	}

	if len(s.mapName) != 0 {
		s.mapName = rename(s.mapName)
	}

	if len(s.here) != 0 {
		s.here = rename(s.here)
	}
}

// afterPause switches "Log this run" back on when the session began to wait
// by itself: the run is over, and the next one is logged.
func (s *Session) afterPause(waited waitReason) {
	if !s.logRun && waited == waitNone && s.waiting != waitNone {
		s.logRun = true
	}
}

// town is true while the character is in one of the game's towns.
func (s *Session) town() bool {
	return s.maps != nil && len(s.shown) != 0 && s.maps.IsTown(s.shown)
}

// SetGap changes how many seconds without an EXP gain pause the session
// (Settings > "Pause after no EXP for"). A value of zero or less is ignored.
func (s *Session) SetGap(seconds float64) {
	if seconds > 0 {
		s.rules.GapSeconds = seconds
	}
}

// Reset clears the session's numbers and what it knows about the level and
// the character.
func (s *Session) Reset() {
	s.exp.Reset()
	s.resetMoney()
	s.barUnseen = false
	// The party list is read again; till then the size is the default.
	s.party, s.partyRead, s.partySeen, s.partyLooks, s.partyHeld = 1, false, 0, 0, false
	s.window, s.mesoAsk = valobj.MoneyNone, ""
	s.on, s.waiting, s.lastGain = false, waitNone, time.Time{}
	// The numbers are for no map any more; the map is read again.
	s.mapName, s.shown, s.mapRead = "", "", ""
	s.mapHidden, s.mapBack = false, false
	s.logRun, s.lookGain = true, 0
	s.level, s.rejected = 0, 0
	s.found, s.leveledUp, s.died = false, false, false
	s.problem, s.geometry = "", nil

	s.percentOnly, s.levelWait, s.pctNote = false, false, valobj.ExpNoteNone
	s.badgeLevel, s.badgeFails = false, 0
	s.typedLevel, s.typedAt, s.refusedLevel = 0, time.Time{}, 0
	// What was known about the character is over too. The latest picture
	// stays: it is the next look's to judge.
	s.charPrint, s.nameJudged = nil, false
	s.charDiff, s.sameChar, s.nameNote = 0, false, ""
	s.hasStale, s.other = false, false
}

// resetMoney forgets the mesos, the potions used and the net's stretch
// together, so the net always covers one stretch of both, and the stars
// used with them: after a reset or on a new map the inventory is read again
// for a new start.
func (s *Session) resetMoney() {
	s.meso.Reset()
	s.potions.Reset()
	s.stars.Reset()
	s.netBase, s.netEnd, s.netReadAt, s.netSet = nil, nil, 0, false
}

// canTypeLevel is true when typing the level in can help: a bar that shows
// only a percentage, no level known, and reading it from the badge keeps
// failing.
func (s *Session) canTypeLevel() bool {
	return s.exp.req == 0 && s.levelWait && !s.badgeLevel && s.badgeFails >= s.rules.LevelFailsForFallback
}

// SetLevel takes the character's level as the player typed it. It is only
// taken while it is needed (canTypeLevel), and only when the EXP table has
// the level: otherwise the answer is *valobj.ErrBadLevel and nothing
// changes, except that the status line says which level the table does not
// have. Nothing was counted without a level, so a session that runs carries
// on.
func (s *Session) SetLevel(level int, now time.Time) error {
	if !s.canTypeLevel() {
		return &valobj.ErrBadLevel{Level: level, NotNeeded: true}
	}

	if !s.exp.SetLevel(level, valobj.LevelSourceTyped) {
		s.refusedLevel = level

		return &valobj.ErrBadLevel{Level: level}
	}

	s.levelWait, s.pctNote = false, valobj.ExpNoteNone
	s.charPrint = s.name
	s.typedLevel, s.typedAt, s.refusedLevel = level, now, 0
	s.level = level

	return nil
}

// Observe takes in one look. r is nil when the look gave no Reading. The
// idle rule runs first, so a gain that arrives after the gap finds the
// session paused and restarts it instead of counting.
func (s *Session) Observe(r *valobj.Reading, now time.Time) valobj.ObserveResult {
	res := s.observe(r, now)

	// Always asked: the note keeps its own time.
	s.mesoAsk = s.meso.StaleNote(now, s.exp.Running())

	return res
}

// observeMesos hands the look's money window and mesos count to the mesos
// tracker, against the EXP's clock as it stands before this look's EXP is
// counted.
//
// It also moves the net's stretch: the first count confirmed since the
// session started takes what the potions had used by then, and every later
// count what they have used by now. It runs before observePotions, so what
// this look sees drunk joins the net at the next count.
func (s *Session) observeMesos(r *valobj.Reading, now time.Time) {
	s.window = r.Window
	// Mesos moved at these windows are not earned.
	s.meso.SetWindowAt(r.Window, now)

	if r.Mesos.Status == valobj.LookOK {
		s.meso.Observe(r.Mesos.Value, now, s.exp.Elapsed(now), s.exp.Running())
	}

	at, read := s.meso.LastRead()

	switch {
	case s.meso.Started() && !s.netSet:
		s.netBase, s.netEnd, s.netSet = s.potions.Used(), s.potions.Used(), true
	case s.netSet && read && at != s.netReadAt:
		// A new count: not only a later one, since an idle pause puts the
		// clock back.
		s.netEnd = s.potions.Used()
	}

	s.netReadAt = at
}

// observePotions hands a look at the potion bar to the potion tracker, which
// counts only while the EXP clock runs, and never at a shop, storage or
// trade window. With potions off the tracker forgets its stacks instead. It
// also keeps since when the bar has not been seen while counting.
func (s *Session) observePotions(r *valobj.Reading, now time.Time) {
	if r.Potions.Looked {
		s.barSeen = r.Potions.Seen

		if s.potionsOn {
			s.potions.Observe(r.Potions, s.exp.Running(), now, r.Window != valobj.MoneyNone)
		} else {
			s.potions.Pause()
		}
	}

	switch {
	case !s.potionsOn || !s.exp.Running() || s.barSeen:
		s.barUnseen = false
	case !s.barUnseen:
		s.barUnseen, s.barUnseenAt = true, now
	}
}

// observeStars hands a look at the inventory's Use tab to the star tracker,
// which counts only while the EXP clock runs and never across a shop,
// storage or trade window. With stars off it is not fed at all: the switch
// starts its looks over when it comes back on.
func (s *Session) observeStars(r *valobj.Reading, now time.Time) {
	if !s.starsOn {
		return
	}

	s.stars.SetWindow(r.Window)
	s.stars.Observe(r.Stars, now, s.exp.Running())
}

// observeParty takes in a look at the party list: a size is believed once
// two looks in a row read it. A size held while the list cannot be read
// counts as read; an unclear list says nothing.
func (s *Session) observeParty(r *valobj.Reading) {
	switch r.Party.Status {
	case valobj.LookOK, valobj.LookHeld:
	case valobj.LookUnclear:
		s.partyHeld = false

		return
	default:
		return
	}

	n := max(r.Party.Count, 1)

	if n == s.partySeen {
		s.partyLooks++
	} else {
		s.partySeen, s.partyLooks = n, 1
	}

	if s.partyLooks >= 2 {
		s.party, s.partyRead = n, true
	}

	s.partyHeld = r.Party.Status == valobj.LookHeld
}

// observe is Observe without the mesos tracker's note.
func (s *Session) observe(r *valobj.Reading, now time.Time) valobj.ObserveResult {
	var res valobj.ObserveResult

	waited := s.waiting
	s.lookGain = 0

	res.Paused = s.tick(now)
	s.afterPause(waited)
	s.problem, s.geometry = "", nil

	if r == nil {
		return res
	}

	s.observeMesos(r, now)
	s.observePotions(r, now)
	s.observeStars(r, now)
	s.observeParty(r)

	waited = s.waiting
	s.observeMap(r, now)
	res.Paused = res.Paused || (waited == waitNone && s.waiting != waitNone)

	s.geometry = r.FrameErr

	if r.NameSeen {
		// A new picture of the name row (nil: the row is out of sight).
		s.name, s.nameJudged, s.nameLooked = r.Name, false, true
	}

	if r.ExpStatus != valobj.LookOK {
		s.problem = expProblem(r)

		return res
	}

	if !s.found || s.exp.req != 0 {
		s.found, s.foundAt = true, now
	}

	var verdict valobj.ExpVerdict

	s.percentOnly = r.Exp.PercentOnly

	if r.Exp.PercentOnly {
		verdict = s.observePercent(r, now, &res)
	} else {
		verdict = s.feed(now, &res, func(t *ExpTracker) valobj.ExpVerdict {
			return t.Observe([]valobj.ExpCandidate{{Exp: r.Exp.Exp, Percent: r.Exp.Percent}}, true, now)
		})

		s.levelWait, s.pctNote, s.nameNote = false, valobj.ExpNoteNone, ""

		if s.name != nil {
			// While the bar shows its number the level is the bar's own:
			// the character it shows is the one to compare with later.
			s.charPrint = s.name
		}
	}

	res.Accepted, res.Note = verdict.Accepted, verdict.Note

	// A bar too near 0% to learn the level from is not a misread, and
	// neither is a bar without a number that waits for its level.
	if verdict.Accepted || s.levelWait || s.pctWaits() || verdict.Note == valobj.ExpNoteCalibrating {
		s.rejected = 0
	} else {
		s.rejected++
	}

	if s.rejected >= s.rules.LookAgainRejections {
		// It keeps not adding up: the bar is searched for again.
		s.rejected = 0
		res.LookAgain = true
	}

	switch verdict.Note {
	case valobj.ExpNoteDied:
		res.Died = true
		s.died, s.diedAt = true, now
	case valobj.ExpNoteLevelUp:
		res.LevelUp = true
		s.leveledUp, s.levelUpAt = true, now

		if s.level != 0 {
			// Until the new level's EXP confirms it.
			s.level++
		}
	}

	if level, ok := s.exp.Level(); ok {
		s.level = level
	}

	return res
}

// pctWaits is true while a bar without a number waits for its level to be
// settled: the tracker turned the reading down, but it is no misread.
func (s *Session) pctWaits() bool {
	if !s.percentOnly {
		return false
	}

	switch s.pctNote {
	case valobj.ExpNoteWrapped, valobj.ExpNoteLevelUpPending, valobj.ExpNoteLevelChanged, valobj.ExpNoteLevelUnsupported:
		return true
	default:
		return false
	}
}

// observePercent takes in a look at a bar with only a percentage: the level
// comes from the badge, or is the one known before, or was typed in.
func (s *Session) observePercent(r *valobj.Reading, now time.Time, res *valobj.ObserveResult) valobj.ExpVerdict {
	t := s.exp

	level, source := 0, valobj.LevelSourceNone
	if r.LevelStatus == valobj.LookOK && r.Level != 0 {
		level, source = r.Level, valobj.LevelSourceBadge
	}

	s.badgeLevel, s.badgeFails = level != 0, r.LevelFails

	if s.checkCharacter(level, now) {
		// This reading's level may be the other character's.
		s.levelWait, s.pctNote = true, valobj.ExpNoteOtherCharacter
		res.OtherCharacter, res.ForgetLevel, res.LookAgain = true, true, true

		return valobj.ExpVerdict{Note: valobj.ExpNoteOtherCharacter}
	}

	if s.hasStale && level != 0 && level == s.staleLevel && now.Sub(s.staleAt).Seconds() < s.rules.StaleLevelSeconds {
		// Read before the switch was seen: the old character's.
		level, source = 0, valobj.LevelSourceNone
	}

	if level == 0 && t.req != 0 && t.LevelSource() == valobj.LevelSourceNone && !s.sameChar {
		// A level carried over from the number, but the character cannot
		// be told.
		t.ForgetLevel()
	}

	hadLevel := t.req != 0

	verdict := s.feed(now, res, func(t *ExpTracker) valobj.ExpVerdict {
		return t.ObservePercent(r.Exp.Percent, level, source, now)
	})

	if hadLevel && t.req == 0 {
		// The tracker gave its level up: the badge's old one must not
		// bring it back.
		res.ForgetLevel = true
	}

	s.levelWait = verdict.Note == valobj.ExpNoteLevelWaiting
	s.pctNote = verdict.Note

	if verdict.Note == valobj.ExpNoteWrapped || verdict.Note == valobj.ExpNoteLevelUpPending {
		// It may have gone up: the badge is looked at now.
		res.RecheckLevel = true
	}

	return verdict
}

// checkCharacter holds the latest picture of the name row against the one
// kept and is true when it started the session over for another character.
// Another character has its own level. Only a picture that differs on
// Rules.Session.CharacterLooks looks in a row counts. A name row partly
// covered is judged by what shows: the parts that show matching is the same
// character (kept, but said), not matching another one. Nothing showing
// cannot be told, and the status line says so. level is the level this look
// read from the badge, zero for none.
func (s *Session) checkCharacter(level int, now time.Time) bool {
	cur := s.name
	if cur == nil {
		s.sameChar, s.nameNote = false, ""

		if s.nameLooked {
			s.nameNote = "The name under your character is covered, so it can't tell if it's the same character. Move what covers it."
		}

		return false
	}

	if s.nameJudged {
		return false
	}

	s.nameJudged = true
	s.nameNote = ""

	match := valobj.NameSame
	if s.charPrint != nil {
		match = matchNames(s.names, s.charPrint, cur)
	}

	switch match {
	case valobj.NameHidden:
		// So little shows that it cannot be told: like a covered name,
		// never a reset.
		s.sameChar = false
		s.nameNote = "Most of the name under your character is covered, so it can't tell if it's the same character. Move what covers it."

		return false
	case valobj.NameSame, valobj.NameAlike:
		s.sameChar = s.charPrint != nil
		s.charDiff = 0

		if s.charPrint == nil {
			s.charPrint = cur
		}

		if match == valobj.NameAlike {
			s.nameNote = "Part of the name is hidden. It still looks like the same character."
		}

		return false
	}

	s.sameChar = false
	s.charDiff++

	if s.charDiff < s.rules.CharacterLooks {
		return false
	}

	old := level
	if old == 0 {
		old, _ = s.exp.Level()
	}

	// Everything starts over, as after the Reset button: the numbers were
	// the other character's.
	s.Reset()

	// A reading already on its way may still carry the old level. The new
	// character is the one to compare with from now on.
	s.staleLevel, s.staleAt, s.hasStale = old, now, old != 0
	s.charPrint, s.nameJudged = cur, true
	s.otherAt, s.other = now, true

	return true
}

// feed hands a reading to the tracker and applies the session's rules to
// what came of it.
func (s *Session) feed(now time.Time, res *valobj.ObserveResult, observe func(*ExpTracker) valobj.ExpVerdict) valobj.ExpVerdict {
	t := s.exp
	before, knownBefore := t.Trusted()
	gainedBefore := t.Gained()

	verdict := observe(t)

	after, knownAfter := t.Trusted()
	rose := knownBefore && knownAfter && (after.Exp > before.Exp || verdict.Note == valobj.ExpNoteLevelUp)

	res.Counted = t.Gained() != gainedBefore

	if t.Running() && s.logRun {
		// What the log counts for this look; a misread taken back is
		// negative.
		s.lookGain = t.Gained() - gainedBefore
	}

	switch {
	case t.Running() && t.Gained() > gainedBefore:
		s.lastGain = now
	case s.on && s.waiting != waitNone && s.waiting != waitBlind && rose:
		if len(s.mapName) != 0 && len(s.here) != 0 && s.here != s.mapName {
			if !s.noReset {
				// Another map: its own numbers.
				t.StartOver()
				s.resetMoney()
				s.lookGain = 0
			}

			s.mapName = s.here
			res.MapChanged = true
		}

		// The gain that ends a pause starts the clock again; it was not
		// counted, because the tracker stood still when it came.
		s.waiting = waitNone
		s.lastGain = now
		t.Start(now)
		res.Resumed = true
	}

	return verdict
}

// tick pauses the session after Rules.Session.GapSeconds without an EXP
// gain, and puts the clock back to the last gain. It is true when it did.
func (s *Session) tick(now time.Time) bool {
	if !s.on || !s.exp.Running() || now.Sub(s.lastGain).Seconds() <= s.rules.GapSeconds {
		return false
	}

	// Only idle, on the same map: nothing is left out of the mesos.
	s.wait(waitIdle, now)

	return true
}

// Snapshot is the session as the overlay draws it at now.
func (s *Session) Snapshot(now time.Time) valobj.Snapshot {
	t := s.exp

	snap := valobj.Snapshot{
		Started:      s.on,
		Elapsed:      t.Elapsed(now),
		ExpGained:    t.Gained(),
		LevelsGained: t.LevelUps(),
		Deaths:       t.Deaths(),
	}

	shown, ok := t.Trusted()
	if !ok {
		shown, ok = t.LastRead()
	}

	if ok {
		snap.Exp, snap.Percent, snap.ExpRead = shown.Exp, shown.Percent, true
	}

	snap.PercentOnly, snap.ExpEstimated = t.PercentMode(), t.Estimated()

	snap.Level = s.level
	if level, ok := t.Level(); ok {
		snap.Level = level
	}

	// On a bar without a number the level is only read when the badge
	// gave it: typed in or carried over, it is marked.
	snap.LevelEstimated = t.PercentMode() && snap.Level != 0 && t.LevelSource() != valobj.LevelSourceBadge
	snap.LevelNeeded = s.canTypeLevel()

	if need, ok := t.Requirement(); ok {
		snap.ExpNeed = need
	}

	snap.ExpPerHour, snap.ExpPerHourKnown = t.Rate(now)
	snap.ExpPerHourRecent, snap.ExpPerHourRecentKnown = t.RollingRate()
	snap.ToLevel = s.toLevel(snap)

	snap.Mesos, snap.MesosKnown = s.meso.Value()
	snap.MesosStarted = s.meso.Started()
	snap.MesosGained = s.meso.Gained()
	snap.MesosPerHour, snap.MesosPerHourKnown = s.meso.PerHour(snap.Elapsed)
	snap.MesosPerHourRecent, snap.MesosPerHourRecentKnown = s.meso.RecentPerHour(snap.Elapsed)
	snap.MesosLeftIn, snap.MesosLeftOut = s.meso.LeftIn(), s.meso.LeftOut()
	snap.Window = s.window

	s.potionSnapshot(now, &snap)
	s.netSnapshot(&snap)

	if s.partyRead {
		snap.Party, snap.PartyHeld = s.party, s.partyHeld
	}

	snap.Map, snap.Job, snap.NoReset = s.shown, s.job, s.noReset
	snap.Town, snap.MapHidden, snap.LogRun = s.town(), s.mapHidden, s.logRun
	snap.Log = valobj.LogFeed{
		Running:    t.Running(),
		Skip:       !s.logRun,
		Town:       snap.Town,
		Gain:       s.lookGain,
		Map:        s.shown,
		MapRead:    s.mapRead,
		NumbersMap: s.mapName,
		Hidden:     s.mapHidden,
		Level:      snap.Level,
		Job:        s.job,
		Estimated:  t.Estimated() && t.PercentMode(),
		GapSeconds: s.rules.GapSeconds,
		NoReset:    s.noReset,
		Party:      snap.Party,
		Mesos:      s.meso.ForLog(),
	}

	if s.potionsOn {
		snap.Log.Potions = valobj.LogPotions{Counted: true, Used: snap.Potions, Cost: snap.PotionCost}
	}

	snap.StarsOn = s.starsOn
	if s.starsOn {
		snap.Log.Stars = s.stars.ForLog()
		snap.Log.Stars.Counted = true
	}

	pill := s.state(now, snap.Level)
	snap.State, snap.Status = pill.state, pill.status
	snap.Detail = s.detail(now, snap.Level)

	return snap
}

// potionSnapshot puts the potions in the Snapshot: what was used and what it
// cost, and the note about the cost. The net mesos is netSnapshot's.
func (s *Session) potionSnapshot(now time.Time, snap *valobj.Snapshot) {
	snap.PotionsOn = s.potionsOn
	if !s.potionsOn {
		return
	}

	used := s.potions.Used()
	snap.Potions = s.prices.Uses(used)
	snap.PotionCost = s.prices.Cost(used)
	snap.PotionCostKnown = snap.PotionCost > 0
	snap.PotionBarSeen = s.barSeen

	if s.barUnseen && now.Sub(s.barUnseenAt).Seconds() >= s.potionRules.UnseenSeconds {
		snap.PotionNote = "Potion bar not seen"
	} else if names := s.prices.Unpriced(used); len(names) != 0 {
		snap.PotionNote = "No price for: " + strings.Join(names[:min(2, len(names))], ", ")
		if len(names) > 2 {
			snap.PotionNote += " +" + strconv.Itoa(len(names)-2)
		}
	}
}

// netSnapshot puts the net mesos in the Snapshot: the mesos earned less what
// the priced potions used between the first and the latest mesos count cost.
// It is known once the mesos count has started, whatever the Potions switch
// says; the cost is 0 while Potions is off or no potion used is priced.
func (s *Session) netSnapshot(snap *valobj.Snapshot) {
	if !s.netSet {
		return
	}

	cost := int64(0)
	if s.potionsOn {
		cost = s.prices.Cost(usedFrom(s.netBase, s.netEnd))
	}

	snap.Net, snap.NetKnown = snap.MesosGained-cost, true
}

// toLevel is the time to the next level at the recent rate, or at the
// session rate while there is no recent one. Zero while it cannot be told or
// is longer than Rules.Session.MaxToLevelHours.
func (s *Session) toLevel(snap valobj.Snapshot) time.Duration {
	rate := snap.ExpPerHourRecent
	if !snap.ExpPerHourRecentKnown || rate <= 0 {
		rate = snap.ExpPerHour

		if !snap.ExpPerHourKnown {
			return 0
		}
	}

	trusted, known := s.exp.Trusted()
	req, reqKnown := s.exp.Requirement()

	if !known || !reqKnown || rate <= 0 {
		return 0
	}

	hours := (req - float64(trusted.Exp)) / rate
	if hours < 0 || hours >= s.rules.MaxToLevelHours {
		return 0
	}

	return time.Duration(hours * float64(time.Hour))
}

// since is true when at was set and now is less than seconds after it.
func since(set bool, at, now time.Time, seconds float64) bool {
	return set && now.Sub(at).Seconds() < seconds
}

// statusPill is the state behind the status pill and the words on it.
type statusPill struct {
	state  valobj.SessionState
	status string
}

// state is the word for the status pill and its text. The states that come
// from the look itself (no window, no permission) are Watch's to say.
func (s *Session) state(now time.Time, level int) statusPill {
	t := s.exp

	switch {
	case s.rejected >= s.rules.AlertRejections:
		return statusPill{valobj.StateAlert, "Can't read the EXP bar"}
	case t.req == 0:
		return statusPill{valobj.StateWaiting, "Reading your EXP bar"}
	case since(s.leveledUp, s.levelUpAt, now, s.rules.LevelUpNoteSeconds):
		return statusPill{valobj.StateTracking, "Level up!"}
	case s.waiting != waitNone:
		return statusPill{valobj.StatePaused, "Paused"}
	case s.noReset && t.Running():
		// Instead of the level: it is on the card anyway.
		return statusPill{valobj.StateTracking, "Tracking · No Reset"}
	case s.noReset && t.Elapsed(now) > 0:
		return statusPill{valobj.StatePaused, "Paused · No Reset"}
	case s.noReset:
		return statusPill{valobj.StateReady, "Ready · No Reset"}
	case t.Running() && level != 0:
		return statusPill{valobj.StateTracking, "Tracking · Lv " + strconv.Itoa(level)}
	case t.Running():
		return statusPill{valobj.StateTracking, "Tracking"}
	case t.Elapsed(now) > 0:
		return statusPill{valobj.StatePaused, "Paused"}
	default:
		return statusPill{valobj.StateReady, "Ready"}
	}
}

// detail is the status line (and the look's own message when it read
// nothing).
func (s *Session) detail(now time.Time, level int) string {
	text := s.sentence(now, level)

	// The map's own lines.
	if s.town() {
		text += "\nIn a town: nothing is logged here."
	}

	switch {
	case s.mapHidden && s.exp.Running():
		text += "\nCan't see the minimap's name. Still tracking; it pauses if this lasts " +
			strconv.FormatFloat(s.rules.MapBlindSeconds, 'f', -1, 64) + " seconds."
	case s.on && since(s.mapBack, s.mapBackAt, now, s.rules.MapBackNoteSeconds):
		text += "\nThe minimap's name is back."
	}

	if len(s.mapNote) != 0 {
		text += "\n" + s.mapNote
	}

	if s.percentOnly && len(s.problem) == 0 && len(s.nameNote) != 0 {
		text += "\n" + s.nameNote
	}

	if s.geometry != nil {
		text += "\nThe picture is not the game's exact area (" + s.geometry.Error() + ")."
	}

	if s.partyRead && s.partyHeld {
		text += "\nCan't see the party list: party size kept at " + strconv.Itoa(s.party) + "."
	}

	if name := moneyWindowName(s.window); len(name) != 0 {
		text += "\n" + name + " window open."
	}

	// Why mesos were left out, or else what the tracker asks for.
	if note := s.meso.IgnoredNote(now); len(note) != 0 {
		text += "\n" + note
	} else if len(s.mesoAsk) != 0 {
		text += "\n" + s.mesoAsk
	}

	return text
}

// moneyWindowName is what the status line calls a money window, empty for
// none.
func moneyWindowName(window valobj.MoneyWindow) string {
	switch window {
	case valobj.MoneyShop:
		return "NPC shop"
	case valobj.MoneyStorage:
		return "Storage"
	case valobj.MoneyTrade:
		return "Trade"
	default:
		return ""
	}
}

// sentence is the status line without the notes added to it.
func (s *Session) sentence(now time.Time, level int) string {
	t := s.exp

	switch {
	case len(s.problem) != 0:
		return s.problem
	case since(s.leveledUp, s.levelUpAt, now, s.rules.LevelUpNoteSeconds) && level != 0:
		return "Level up! You're now Lv " + strconv.Itoa(level) + "."
	case since(s.leveledUp, s.levelUpAt, now, s.rules.LevelUpNoteSeconds):
		return "Level up!"
	case since(len(s.switchNote) != 0, s.switchAt, now, s.rules.NoResetNoteSeconds):
		return s.switchNote
	case since(s.died, s.diedAt, now, s.rules.DiedNoteSeconds) && t.LastLoss() != 0:
		return "You died and lost " + strconv.FormatFloat(t.LastLoss(), 'f', 1, 64) + "% EXP. That isn't taken off your EXP/hr."
	case s.rejected >= s.rules.AlertRejections:
		return "Having trouble reading the EXP bar clearly. View capture shows what it sees."
	case since(s.other, s.otherAt, now, s.rules.OtherCharacterNoteSeconds):
		return "This looks like another character: starting over for it."
	case s.levelWait && t.req == 0 && s.canTypeLevel() && s.refusedLevel != 0:
		return "There is no EXP table for level " + strconv.Itoa(s.refusedLevel) + ". Type your level, as the game shows it, into the Level field below."
	case s.levelWait && t.req == 0 && s.canTypeLevel():
		return "The EXP bar shows only a percentage, and your level can't be read from the badge. Type your level into the Level field below."
	case s.levelWait && t.req == 0:
		return "The EXP bar shows only a percentage. Reading your level from the badge..."
	case s.percentOnly && s.pctNote == valobj.ExpNoteLevelChanged:
		return "Your level changed. Press Reset to start again on the new level."
	case s.percentOnly && s.pctNote == valobj.ExpNoteLevelUnsupported:
		return "Can't estimate EXP: the level on the badge isn't supported yet (no EXP table for it)."
	case s.percentOnly && s.pctNote == valobj.ExpNoteWrapped:
		return "The percentage wrapped around. Looking at the level badge to see if you leveled up..."
	case s.percentOnly && s.pctNote == valobj.ExpNoteLevelUpPending:
		return "Level up? Making sure from the level badge..."
	case since(s.typedLevel != 0, s.typedAt, now, s.rules.LevelUpNoteSeconds) && t.LevelSource() == valobj.LevelSourceTyped:
		return "Using Lv " + strconv.Itoa(s.typedLevel) + " as you typed it. EXP is estimated from the % until the badge can be read."
	case t.req == 0 && !s.found:
		return "Looking for your EXP bar."
	case t.req == 0 && since(true, s.foundAt, now, s.rules.LevelHintSeconds):
		// Normally the level is known within seconds; if not, it needs
		// an EXP gain.
		return "Found your EXP bar. Working out your level..."
	case t.req == 0:
		return "Found your EXP bar. Your level shows after your next EXP gain."
	case s.waiting == waitIdle:
		return "Paused: no EXP for " + strconv.FormatFloat(s.rules.GapSeconds, 'f', -1, 64) +
			" seconds, so this time doesn't count. It carries on at your next EXP gain."
	case s.waiting == waitMap:
		return "Paused: you left the map. It carries on at your next EXP gain (from zero if that's on a different map)."
	case s.waiting == waitBlind:
		return "Paused: the minimap's name can't be seen, so it can't tell which map you're on. It carries on when the minimap is back."
	case t.Running() && t.PercentMode():
		return s.tracking() + " Estimated from the % (the bar shows no number; your level was " + s.levelFrom() + ")."
	case t.Running():
		return s.tracking()
	case t.Elapsed(now) > 0:
		return "Paused. Press Resume to carry on."
	default:
		return "Ready. Press Start when you begin farming."
	}
}

// tracking is the status line's first sentence while counting.
func (s *Session) tracking() string {
	if !s.logRun {
		return "Tracking your EXP. Not logging this run."
	}

	return "Tracking your EXP."
}

// levelFrom says where the level a percentage-only bar is estimated from
// came from.
func (s *Session) levelFrom() string {
	switch s.exp.LevelSource() {
	case valobj.LevelSourceBadge:
		return "read from the badge"
	case valobj.LevelSourceTyped:
		return "typed by you"
	default:
		return "known from before"
	}
}

// expProblem says why a look did not read the EXP line, as the status line
// puts it.
func expProblem(r *valobj.Reading) string {
	switch err := r.ExpErr.(type) {
	case *valobj.ErrBarNotFound:
		if err.InArea {
			return "Can't find the EXP bar in your selected area. View capture has Follow game, which goes back to finding it automatically."
		}

		return "Can't find the EXP bar at the bottom of the game. Is something covering it?"
	case *valobj.ErrUnclear:
		return "Found the EXP bar, but can't read its numbers clearly."
	case *valobj.ErrPartFailed:
		return "Reading the EXP bar went wrong, so it rests for a moment (the log has the details)."
	default:
		return "The EXP bar was not read."
	}
}
