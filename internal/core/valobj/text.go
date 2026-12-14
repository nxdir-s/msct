package valobj

import "time"

// TextLook is what a look at a line of free text (the minimap's map name,
// the status bar's class) gave. The line was shown to the text recognizer
// in several versions; the answers are counted as votes.
type TextLook struct {
	// Text is the answer, empty when there is none.
	Text string
	// Votes is how many versions gave the answer and Tries how many gave
	// any text at all.
	Votes int
	Tries int
	// Line is the part of the picture looked at that holds the text, in
	// that picture's pixels. It is empty when no line was found.
	Line Rect
	// Why says, in a few words, why there is no answer. It is empty when
	// there is one.
	Why string
}

// MapPrint is a rough picture of the text in the minimap's info box, kept
// only to notice that the text changed: another map.
type MapPrint struct {
	Width  int
	Height int
	// Pix is one byte per pixel, row by row: 1 where the box shows text.
	Pix []uint8
}

// LogMesos is the meso tracker's numbers as the log takes them.
type LogMesos struct {
	// Known is false until the mesos box has been read: there is no look
	// then, and Gained and SeenAt mean nothing.
	Known bool
	// Gained is the mesos earned so far and SeenAt when the box was last
	// read with certainty, however long ago.
	Gained int64
	SeenAt time.Time
	// WindowAt is when a shop, storage or trade window was last seen open,
	// zero for never.
	WindowAt time.Time
	// Misreads are the stretches of time whose counts were later proven
	// wrong: from the look before the wrong count to the look that set it
	// right.
	Misreads []Span
	// Epoch counts the tracker's resets: looks from different epochs
	// cannot be subtracted from each other.
	Epoch int
}

// Span is a stretch of time.
type Span struct {
	From time.Time
	To   time.Time
}

// LogFeed is what the farming log takes from one look: the session's side
// of what the log gains and how it moves on. The Journal reads it from the
// Snapshot the session makes after every look.
type LogFeed struct {
	// Running is true while EXP is being counted. Skip is true while "Log
	// this run" is switched off. Town is true in one of the game's towns,
	// where nothing is logged.
	Running bool
	Skip    bool
	Town    bool
	// Gain is the EXP the last look counted while running and not
	// skipped: what changed, which is negative when a misread is taken
	// back.
	Gain int64
	// Map is the map the character is on, as the log names it, and
	// MapRead the name as it was read. Both are empty while no name was
	// read. Hidden is true while the minimap's name has been out of sight
	// for a few seconds: the map may have changed, so nothing is saved.
	Map     string
	MapRead string
	Hidden  bool
	// NumbersMap is the map the session's numbers are for, which is not
	// Map while the character is somewhere else for a moment.
	NumbersMap string
	// Level, Job and Party key the line. Party is zero while unknown,
	// which the log takes as alone.
	Level int
	Job   string
	Party int
	// Estimated is true while the EXP coming in is estimated from a
	// percentage alone.
	Estimated bool
	// GapSeconds without EXP end a stretch. NoReset is true while the
	// numbers carry on across maps: a stretch then covers every map it
	// saw.
	GapSeconds float64
	NoReset    bool
	Mesos      LogMesos
	// Potions is the potion tracker's running totals as the log takes
	// them.
	Potions LogPotions
	// Stars is the star tracker's running total as the log takes it.
	Stars LogStars
}

// LogStars is the throwing stars used since the session's start, as the log
// takes them: a stretch's own are the difference between the reading at
// its end and the one at its start, both seen in the inventory.
type LogStars struct {
	// Counted is false while stars are not counted (switched off): a
	// stretch then has no star count, which is not a count of zero.
	Counted bool
	// Known is false until the Use tab has been read with certainty since
	// the last reset: Used and SeenAt mean nothing then.
	Known bool
	// Used is the stars thrown so far, and SeenAt when the Use tab was
	// last read with certainty, however long ago.
	Used   int64
	SeenAt time.Time
	// Epoch counts the tracker's resets and the switch's flips: readings
	// from different epochs cannot be subtracted from each other.
	Epoch int
}

// LogPotions is the potions used since the session's start and what they
// cost, as the log takes them: a stretch's own are the difference between
// its last look and its first.
type LogPotions struct {
	// Counted is false while potions are not counted (switched off): a
	// stretch then has no potion cost, which is not a cost of zero.
	Counted bool
	// Used holds the counts by item, and Cost their price in all.
	Used []PotionUse
	Cost int64
}

// LogState is the farming log as the overlay shows it under the log's
// title: what the Journal says about the stretch going on.
type LogState struct {
	// Open is true while a stretch is being timed, and Left how much of it
	// is still to go.
	Open bool
	Left time.Duration
	// JustLogged is true for a few seconds after a line was written.
	JustLogged bool
	// Version changes whenever the log's lines changed, so a reader knows
	// when to read them again.
	Version uint64
	// Problem says, in a sentence, that the log could not be written. It
	// is empty while writing works. The stretch is kept and written when
	// it works again.
	Problem string
	// Note says, for a few seconds, what came of the last "Save to log":
	// saved, or why nothing was. It is empty otherwise.
	Note string
}

// LogSaveWhy says why a "Save to log" saved nothing, or that it did not
// need to.
type LogSaveWhy uint8

const (
	// LogSaveNone: the stretch was saved, or the write failed.
	LogSaveNone LogSaveWhy = iota
	// LogSaveSkip: "Log this run" is off.
	LogSaveSkip
	// LogSaveTown: in a town, with no farming map timed.
	LogSaveTown
	// LogSaveNoStretch: no stretch is being timed.
	LogSaveNoStretch
	// LogSaveHidden: the map name is out of sight.
	LogSaveHidden
	// LogSaveAlreadySaved: everything is already in the log.
	LogSaveAlreadySaved
	// LogSaveTooShort: less than Rules.Journal.FlushMinSeconds of EXP gain.
	LogSaveTooShort
)

// LogSave is what came of a "Save to log". Saved is true when the stretch
// is in the log, or everything already was; Why says why not otherwise
// (LogSaveNone with an error: the write failed).
type LogSave struct {
	Saved bool
	Why   LogSaveWhy
}
