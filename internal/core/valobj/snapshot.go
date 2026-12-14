package valobj

import "time"

// SessionState is the word behind the overlay's status pill.
type SessionState uint8

const (
	// StateWaiting: looking for the game or for the EXP bar.
	StateWaiting SessionState = iota
	// StateReady: the bar is read and nothing has been counted yet.
	StateReady
	// StateTracking: counting.
	StateTracking
	// StatePaused: stopped by the player, by idling or by leaving the map.
	StatePaused
	// StateAlert: something needs the player (no permission, the bar
	// cannot be read).
	StateAlert
)

// Snapshot is the session as the overlay draws it. The engine publishes a
// new one after every look and every command, and a published Snapshot is
// never changed, so any goroutine may read it.
type Snapshot struct {
	State SessionState
	// Status is the few words of the status pill, such as "Tracking" or
	// "Looking for the game", and Detail the sentence under it that says
	// what is going on or what the player can do about it.
	Status string
	Detail string

	// GameMissing is true when no window is taken for the game, which is
	// when the overlay offers to pick one.
	GameMissing bool
	// Game is the game's window and picture as the engine last saw them,
	// for the overlay to dock on (ports.API.Dock).
	Game GameGeometry
	// Started is true from Start to Pause, also while the session stands
	// still by itself (idle): the button then says Pause, not Start.
	Started bool

	// Elapsed is the time counted so far.
	Elapsed time.Duration

	// Level is the character's level, zero while unknown. LevelEstimated
	// marks a level that was not read from the game at this bar: typed in
	// by the player, or carried over from when the bar still showed its
	// number.
	Level          int
	LevelEstimated bool
	// LevelNeeded is true when the bar shows only a percentage, no level
	// is known and the badge keeps not giving one: the overlay then offers
	// a field to type the level in.
	LevelNeeded bool
	// Exp is the EXP the bar shows and Percent its percentage, 0 to 100:
	// the last reading that was trusted, or the last one read while none
	// is. They are only meaningful when ExpRead is true.
	Exp     int64
	Percent float64
	ExpRead bool
	// PercentOnly is true while the bar shows only its percentage, so Exp
	// is the level's EXP times that percentage: an estimate. ExpEstimated
	// is true once any of this session's EXP came from such a bar, so the
	// gain and the rates are estimates too. The overlay marks both with
	// "≈".
	PercentOnly  bool
	ExpEstimated bool
	// ExpNeed is the EXP the level takes from start to finish, zero while
	// it is not known.
	ExpNeed float64

	// ExpGained is the EXP gained this session, LevelsGained the levels
	// gained and Deaths the deaths seen while it ran.
	ExpGained    int64
	LevelsGained int
	Deaths       int
	// ExpPerHour is the session rate and ExpPerHourRecent the rate over
	// the last five minutes. Each is only meaningful when its Known is
	// true: the session rate needs a few seconds of counted time, the
	// recent one half a minute of gains.
	ExpPerHour            float64
	ExpPerHourKnown       bool
	ExpPerHourRecent      float64
	ExpPerHourRecentKnown bool
	// ToLevel is the time to the next level at the recent rate, or at the
	// session rate while there is no recent one. Zero while unknown.
	ToLevel time.Duration

	// Mesos is the mesos the character has, as last read with certainty.
	// It is only meaningful when MesosKnown is true: until the mesos box
	// has been read (the inventory was never open), there is none, and the
	// overlay asks for the inventory.
	Mesos      int64
	MesosKnown bool
	// MesosStarted is true once a mesos count was confirmed while the
	// session ran: that count is where the mesos earned, and the net,
	// start from.
	MesosStarted bool
	// MesosGained is the mesos earned this session. MesosPerHour is the
	// session rate and MesosPerHourRecent the rate over the last five
	// minutes, both per hour and both up to the last look at the mesos
	// box, so they hold still while the inventory is closed. Each is only
	// meaningful when its Known is true.
	MesosGained             int64
	MesosPerHour            float64
	MesosPerHourKnown       bool
	MesosPerHourRecent      float64
	MesosPerHourRecentKnown bool
	// MesosLeftIn and MesosLeftOut are the mesos that came in and went
	// out at a shop, storage or trade window, or while paused: not
	// earned, so not in MesosGained.
	MesosLeftIn  int64
	MesosLeftOut int64
	// Window is the shop, storage or trade window open at the last look.
	Window MoneyWindow

	// PotionsOn is true while potions are counted (Settings > Potions).
	// Potions are the potions used this session, by item name, with the
	// price each was counted at; PotionCost is what they cost in all.
	// PotionCostKnown is true when at least one potion used has a price,
	// so that the cost says something. PotionBarSeen is true when the
	// potion bar was in sight at the last look at it, and PotionNote what
	// is to be said about the cost ("No price for: Red Potion", "Potion
	// bar not seen"), empty for nothing.
	PotionsOn       bool
	Potions         []PotionUse
	PotionCost      int64
	PotionCostKnown bool
	PotionBarSeen   bool
	PotionNote      string
	// Net is the mesos earned between the first and the latest inventory
	// count, less what the potions used over the same stretch cost. It is
	// only meaningful when NetKnown is true: once the mesos count has
	// started since Start or Reset. The potion cost counts only while
	// potions are counted, and only for priced potions; without one, Net
	// is the mesos earned.
	Net      int64
	NetKnown bool
	// StarsOn is true while throwing stars are counted (Settings >
	// Throwing stars). They are only shown in the log (LogFeed.Stars).
	StarsOn bool

	// Map, Job and Party describe where and how the session is running.
	// Party is the party size: 1 alone, 2 to 6 in a party, zero while it
	// is unknown (never read since Start or Reset). PartyHeld is true
	// while the party list cannot be read and Party is the size seen a
	// moment ago.
	Map       string
	Job       string
	Party     int
	PartyHeld bool

	// NoReset is true while the numbers carry on across maps.
	NoReset bool

	// Town is true in one of the game's towns, where nothing is logged.
	// MapHidden is true while the session is on and the minimap's name
	// has been out of sight for a few seconds.
	Town      bool
	MapHidden bool
	// LogRun is false while "Log this run" is switched off.
	LogRun bool
	// LogWhere is what the log would file this moment under, such as
	// "Henesys Hunting Ground I · Lv 58 · Bandit · Solo", and LogStatus the
	// sentence under it ("Next log in 4:12 of non-stop EXP gain").
	LogWhere  string
	LogStatus string
	// Journal is the farming log's own state, filled in by the Watch from
	// the Journal before the Snapshot is published.
	Journal LogState
	// Log is what the Journal takes from this look.
	Log LogFeed
}

// PotionUse is how many of one item were used, and the price each was
// counted at (zero for none).
type PotionUse struct {
	Item  string
	Count int
	Price int64
}

// ExpNote says what an EXP tracker made of one reading.
type ExpNote uint8

const (
	// ExpNoteNone: nothing was fed to the tracker.
	ExpNoteNone ExpNote = iota
	// ExpNoteCounted: the reading was trusted and the change since the
	// last one counted (which may be no change at all).
	ExpNoteCounted
	// ExpNoteBaseline: the reading was trusted and is where counting
	// starts from; nothing was counted for it.
	ExpNoteBaseline
	// ExpNoteLevelUp: a level-up was confirmed and counted.
	ExpNoteLevelUp
	// ExpNoteDied: a death was confirmed; the loss is not counted.
	ExpNoteDied
	// ExpNoteUnreadable: there was nothing usable in the reading.
	ExpNoteUnreadable
	// ExpNoteCalibrating: the level's EXP requirement is not known yet.
	ExpNoteCalibrating
	// ExpNoteMisread: the reading does not fit the level and was ignored.
	ExpNoteMisread
	// ExpNoteLevelUpPending: it looks like a level-up, not confirmed yet.
	ExpNoteLevelUpPending
	// ExpNoteDropPending: the EXP went down, waiting for a second reading.
	ExpNoteDropPending
	// ExpNoteJumpPending: an unusually big change, waiting for a second
	// reading.
	ExpNoteJumpPending
	// ExpNoteLevelWaiting: the bar shows only a percentage and the level
	// is not known, so there is nothing to estimate the EXP from.
	ExpNoteLevelWaiting
	// ExpNoteLevelUnsupported: the level read has no entry in the EXP
	// table.
	ExpNoteLevelUnsupported
	// ExpNoteLevelChanged: the level read is not the one in use, EXP was
	// already counted, and it is no level-up. A reset starts again.
	ExpNoteLevelChanged
	// ExpNoteWrapped: the percentage fell by a lot on a bar that shows no
	// number; only the next level, read, says whether it was a level-up.
	ExpNoteWrapped
	// ExpNoteOtherCharacter: the name row shows another character; the
	// session started over for it and this reading was not used.
	ExpNoteOtherCharacter
)

// LevelSource says where the level a percentage-only bar is estimated from
// came from.
type LevelSource uint8

const (
	// LevelSourceNone: from the bar's own number (carried over from when
	// it showed one), or no level at all.
	LevelSourceNone LevelSource = iota
	// LevelSourceBadge: read from the status bar's badge.
	LevelSourceBadge
	// LevelSourceTyped: typed in by the player.
	LevelSourceTyped
)

// String names the note, for logs.
func (n ExpNote) String() string {
	switch n {
	case ExpNoteCounted:
		return "counted"
	case ExpNoteBaseline:
		return "baseline"
	case ExpNoteLevelUp:
		return "level up"
	case ExpNoteDied:
		return "died"
	case ExpNoteUnreadable:
		return "unreadable"
	case ExpNoteCalibrating:
		return "calibrating"
	case ExpNoteMisread:
		return "misread, ignored"
	case ExpNoteLevelUpPending:
		return "level up? waiting to confirm"
	case ExpNoteDropPending:
		return "EXP went down, waiting to confirm"
	case ExpNoteJumpPending:
		return "big jump, waiting to confirm"
	case ExpNoteLevelWaiting:
		return "waiting to read your level"
	case ExpNoteLevelUnsupported:
		return "level isn't supported yet (no EXP table for it)"
	case ExpNoteLevelChanged:
		return "level changed: Reset to start again on the new level"
	case ExpNoteWrapped:
		return "percentage wrapped: waiting to read the new level"
	case ExpNoteOtherCharacter:
		return "another character"
	default:
		return "none"
	}
}

// ExpVerdict is an EXP tracker's answer to one reading: whether it trusted
// the reading, and what it made of it.
type ExpVerdict struct {
	Accepted bool
	Note     ExpNote
}

// ObserveResult is what a Session reports after taking in one look.
type ObserveResult struct {
	// Accepted is true when the EXP tracker trusted the reading, and Note
	// what it made of it. Note is ExpNoteNone when the look gave the
	// tracker nothing to read.
	Accepted bool
	Note     ExpNote
	// Counted is true when the reading moved the session's numbers.
	Counted bool
	// LevelUp is true when the reading confirmed a new level, and Died
	// when it confirmed a death.
	LevelUp bool
	Died    bool
	// LookAgain is true when readings have not added up for so long that
	// the EXP bar should be searched for again.
	LookAgain bool
	// Paused and Resumed are true when the reading made the session
	// pause (idle, left the map) or carry on.
	Paused  bool
	Resumed bool
	// MapChanged is true when the reading put the session on another map.
	MapChanged bool
	// ForgetLevel is true when the level read from the badge must be
	// dropped: the session gave its level up, or started over for another
	// character.
	ForgetLevel bool
	// RecheckLevel is true when the badge should be read at the next look:
	// the percentage wrapped, so the level may have gone up.
	RecheckLevel bool
	// OtherCharacter is true when the name row showed another character
	// and the session started over for it.
	OtherCharacter bool
}
