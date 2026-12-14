package ports

import (
	"context"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// One interface per domain object, so adapters and tests can stand in for
// them. Screen, GameWindow, TextReader, Session, Journal and Watch hold state
// and belong to the engine goroutine alone. Logbook, Settings and Desktop
// hold only a secondary port and may be called from any goroutine. Board is
// written by the engine and read by anyone.

// ExpReader finds and reads the EXP line "38,849 [61.02%]" in a frame. It is
// a pure function of the picture, but it keeps the digits it has drawn, so
// one ExpReader belongs to one goroutine. It has two finders, one by colour
// and one by shape; which is asked where, and whose answer stands, is the
// caller's decision.
type ExpReader interface {
	// Find looks for the line inside area of the frame; an empty area
	// means the whole frame. It searches nowhere else: where to look (the
	// remembered spot, the bottom strip, now and then everything) is the
	// caller's decision.
	Find(frame *valobj.Frame, area valobj.Rect) (valobj.Layout, bool)
	// FindShape looks for the line inside area by shape and brightness
	// instead of colour, so it also finds a bar on a greyscale or tinted
	// screen; an empty area means the whole frame. filtered says the game's
	// "Default Ratio (Filter Applied)" is known to be on. An area too small
	// to hold the line gives false.
	FindShape(frame *valobj.Frame, area valobj.Rect, filtered bool) (valobj.Layout, bool)
	// Spots is where the line should be in a frame of this size: one box
	// for each UI scale the game might be drawing at, the most likely
	// first. They are hints for FindShape.
	Spots(width, height int) []valobj.Rect
	// Read reads the line at lay. It returns false rather than a number
	// it is not sure of; the reading then carries the scores of its last
	// try and nothing else of it may be used.
	Read(frame *valobj.Frame, lay valobj.Layout) (valobj.ExpReading, bool)
}

// Levels is the EXP table: which levels a reading can belong to.
type Levels interface {
	// ForReading returns the levels whose requirement fits exp EXP at
	// pct percent of the bar.
	ForReading(exp int64, pct float64) []int
	// Fits is true when the reading fits some level, or shows too small a
	// percentage to tell.
	Fits(exp int64, pct float64) bool
	// ForRequirement returns the level that takes req EXP to finish. It
	// is false when req is no level's.
	ForRequirement(req float64) (int, bool)
	// Need returns the EXP it takes to finish level. It is false for a
	// level the table does not have.
	Need(level int) (int64, bool)
}

// LevelBadge reads the character's level from the status bar's "LV." badge,
// and takes the picture of the name row by which another character is told
// from this one.
type LevelBadge interface {
	// Read reads the level off the badge. start is where the EXP number
	// starts on the bar's centre line and glyphHeight the EXP digit
	// height, both from the EXP line's layout; scales are the UI scales
	// worth trying; filtered says the game's filter is known to be on. It
	// is false when no level is certain, and the look says why.
	Read(frame *valobj.Frame, start valobj.PointF, glyphHeight float64, scales []float64, filtered bool) (valobj.BadgeLook, bool)
	// NamePrint is a small picture of the name row under the class. It is
	// false when there is no text to see. The picture is only ever
	// compared with another of the same run.
	NamePrint(frame *valobj.Frame, start valobj.PointF, glyphHeight float64) (*valobj.NamePrint, bool)
}

// GlyphReader reads a short run of characters drawn in one of the game's
// small pixel fonts, at a place the caller knows about. It keeps the cells
// it has drawn, so one GlyphReader belongs to one goroutine.
type GlyphReader interface {
	// Read is the run whose first cell sits near spot.Origin. The run's
	// Status says how it went; its Text is only meaningful with RunOK.
	Read(frame *valobj.Frame, spot valobj.GlyphSpot) valobj.GlyphRun
}

// MesosReader finds and reads the mesos box, the inventory's or the one a
// shop window shows, and tells whether a shop, storage or trade window is
// open. It is a function of the picture, but it keeps the pictures it works
// on between calls, so one MesosReader belongs to one goroutine.
type MesosReader interface {
	// Read is the player's mesos in the part of frame inside area; an
	// empty area means the whole frame. scales are the UI scales worth
	// trying, the most likely first; last is where an earlier look read
	// the box, tried first, or nil. filtered says the game's filter is
	// known to be on. The look's Status is LookOK only when exactly one
	// box is there and it reads with certainty: never a guess.
	Read(frame *valobj.Frame, area valobj.Rect, scales []float64, last *valobj.MesosSpot, filtered bool) valobj.MesosLook
	// Window is the shop, storage or trade window open in the frame, told
	// by the colours and the places of its buttons, or MoneyNone.
	Window(frame *valobj.Frame) valobj.MoneyWindow
}

// PartyReader counts the members of the party list by their HP bars. It
// never reads a name. It keeps a bank of drawn bars between calls, so one
// PartyReader belongs to one goroutine.
type PartyReader interface {
	// Read is the party size on frame (the game window). hint is the UI
	// size the EXP digit height says is set (Scale zero for none), last
	// the look before (the zero PartyLook for none): where the list was
	// is searched first, and a count is held for a few looks while the
	// list cannot be read. filtered says the game's filter is on.
	Read(frame *valobj.Frame, hint valobj.UIScale, last valobj.PartyLook, filtered bool) valobj.PartyLook
	// Weak is true for a UI scale whose frame is too thin for Read to
	// tell an unclear list from none.
	Weak(scale float64) bool
	// ColourCount is the HP bars counted by their dark outlines alone,
	// sized by the EXP digit height: the fallback at a weak scale. It is
	// 0 or 1 when there is no column of two or more.
	ColourCount(frame *valobj.Frame, glyphHeight float64) int
}

// PotionReader finds the potion bar and reads what its slots hold. It keeps
// the cells it draws between calls, so one PotionReader belongs to one
// goroutine.
type PotionReader interface {
	// GrabBox is the part of a width x height game window the bar can be
	// in, round last when it is known (Layout empty for none).
	GrabBox(width, height int, last valobj.BarLook) valobj.Rect
	// Read is what the bar on the picture shows: each slot's item and
	// count, never a guess. filtered says the game's filter is on.
	Read(pic valobj.PotionPicture, hint valobj.PotionHint, filtered bool) valobj.PotionLook
	// BarFromLook is the bar a look saw, as the next look's hint; false
	// when it saw none.
	BarFromLook(look valobj.PotionLook, width, height int) (valobj.BarLook, bool)
}

// StarReader reads the throwing stars in the inventory's Use tab. It keeps
// the cells it draws between calls, so one StarReader belongs to one
// goroutine.
type StarReader interface {
	// Read is the stars the Use grid shows, placed from box, the
	// inventory's mesos box as this look read it: each star slot's kind
	// and count, never a guess. A box that is not the inventory's (a
	// shop's) anchors nothing. filtered says the game's filter is on.
	Read(frame *valobj.Frame, box valobj.MesosSpot, filtered bool) valobj.StarLook
}

// FilterWatch keeps the answer to "is the game's Default Ratio (Filter
// Applied) option on?" from a probe of the status bar now and then.
type FilterWatch interface {
	// Look keeps the answer up to date from one frame of the game window
	// and returns it. mode is the UI size the EXP digit height says is
	// set, or UIModeUnknown.
	Look(frame *valobj.Frame, mode valobj.UIMode, now time.Time) valobj.FilterState
	// Filtered is true only when the filter is known to be on.
	Filtered() bool
	// Reset forgets the answer.
	Reset()
}

// GameWindow is the game's window as the readers need it: found, captured
// once per look, and cropped to the client area.
type GameWindow interface {
	// Frame takes one picture of the game and returns its client area,
	// or *valobj.ErrNoPermission without the Screen Recording permission,
	// *valobj.ErrNoWindow when no window is the game, and
	// *valobj.ErrMinimized when the window is there but gives no picture.
	// Any other error is the capture's own. A window that is merely not
	// on screen (on another Space) is still pictured.
	Frame(ctx context.Context) (*valobj.Frame, error)
	// Pick changes which window is taken for the game, from the next
	// Frame on.
	Pick(match valobj.WindowMatch)
	// Geometry is the window last found for the game and the bands cut
	// off its last picture. Its PixelScale and Measured are Screen's.
	Geometry() valobj.GameGeometry
}

// TextReader reads free text through a TextRecognizer, batching the images
// of one look and pausing for a while after a failure.
type TextReader interface {
	ReadLines(ctx context.Context, images []valobj.Gray, now time.Time) ([]string, error)
}

// Maps is the game's list of map names: it spells a name as read the way
// the game does and knows the towns. A name it does not have is no error.
type Maps interface {
	// Clean puts a name as the text recognizer gave it the way names are
	// written; it is empty when nothing of a name is left.
	Clean(text string) string
	// Find is the list's map for a name as read: the same name, or the
	// one clear match a misread letter away.
	Find(read string) (entity.GameMap, bool)
	// Snap is Find's name, or the name as it is.
	Snap(name string) string
	IsTown(name string) bool
	// Len is how many maps the list holds.
	Len() int
}

// MapName finds the minimap's info box and reads the map name in it. Read
// asks the text recognizer, which is slow: the Screen calls it only when
// the box's text changed.
type MapName interface {
	// FindBox is the info box inside area of the frame; an empty area
	// means the whole frame. glyphHeight is the EXP digit height.
	FindBox(frame *valobj.Frame, area valobj.Rect, glyphHeight float64) (valobj.Rect, bool)
	// Print is a rough picture of the text in box, to notice a change by.
	Print(frame *valobj.Frame, box valobj.Rect) (*valobj.MapPrint, bool)
	// Changed is true when two prints show different text.
	Changed(a, b *valobj.MapPrint) bool
	// Read reads the name in box. The look's Text is empty when no name
	// is certain. The error is the text reader's.
	Read(ctx context.Context, frame *valobj.Frame, box valobj.Rect, glyphHeight float64, now time.Time) (valobj.TextLook, error)
}

// JobName reads the class name from the status bar.
type JobName interface {
	// Read reads the class left of the EXP line. start is where the EXP
	// number starts on the bar's centre line and glyphHeight the EXP
	// digit height. The look's Text is empty when no class is certain.
	// The error is the text reader's.
	Read(ctx context.Context, frame *valobj.Frame, start valobj.PointF, glyphHeight float64, now time.Time) (valobj.TextLook, error)
}

// Logbook reads the farming log.
type Logbook interface {
	Entries(ctx context.Context) ([]entity.Entry, error)
	// Line is log entry id as one line of text, as it is copied to the
	// clipboard. It returns *valobj.ErrNoEntry when the log has no such
	// entry.
	Line(ctx context.Context, id int64) (string, error)
}

// Settings loads and saves the user's settings.
type Settings interface {
	// Load returns the stored settings. A value that was never stored or
	// is damaged comes back as its default, field by field, so Load only
	// fails when the database itself does.
	Load(ctx context.Context) (*entity.Settings, error)
	// Save stores every field. It returns *valobj.ErrBadSetting, and
	// stores nothing, for a value the setting does not allow.
	Save(ctx context.Context, s *entity.Settings) error
}

// Desktop is the few things the overlay asks of the desktop around it.
type Desktop interface {
	// Windows lists the windows that could be picked as the game: every
	// window of another application that is large enough, the ones on
	// screen first.
	Windows(ctx context.Context) ([]entity.Window, error)
	// Dock is where the overlay docks on the game's window game names,
	// from the window's live bounds and what the engine knows of its
	// picture. A game that is not running is a Dock with Found false, not
	// an error.
	Dock(ctx context.Context, game valobj.GameGeometry) (*valobj.Dock, error)
	Copy(ctx context.Context, text string) error
	// OpenDataFolder shows msct's data folder in the file manager.
	OpenDataFolder(ctx context.Context) error
}

// Screen takes one look at the game: one frame, every reader part.
type Screen interface {
	// Look returns an error and no Reading when there is no picture of
	// the game (GameWindow.Frame's errors). With a picture it returns a
	// Reading and no error: what a part could not read is said in the
	// Reading (ExpStatus, ExpErr, FrameErr), because one part failing
	// does not spoil the others.
	Look(ctx context.Context, now time.Time) (*valobj.Reading, error)
	// Forget drops what the screen remembers about where things are, so
	// the next look searches again.
	Forget()
	// PickWindow changes which window is taken for the game, and forgets
	// where things were in the old one.
	PickWindow(match valobj.WindowMatch)
	// SelectArea makes the looks search for the EXP line inside area only,
	// in frame pixels. An empty area goes back to searching the frame.
	SelectArea(area valobj.Rect)
	// ForgetLevel drops the level read from the badge: it belongs to what
	// was looked at before (another character, or a reset).
	ForgetLevel()
	// RecheckLevel makes the next look read the badge again (the
	// percentage wrapped: the level may have gone up). The level known so
	// far stays until a new one has been seen twice.
	RecheckLevel()
	// RequestMap makes the next look read the map name, even if the
	// minimap's text does not seem to have changed.
	RequestMap()
	// Geometry is the game's window and picture as the looks so far saw
	// them: the GameWindow's, with the readers' pixels per point and the
	// last UI scale they matched.
	Geometry() valobj.GameGeometry
}

// Session turns readings into the numbers the overlay shows.
type Session interface {
	// Observe takes in one look. r is nil when the look gave no Reading
	// (no window, no picture); the idle rule still runs then.
	Observe(r *valobj.Reading, now time.Time) valobj.ObserveResult
	Start(now time.Time)
	Pause(now time.Time)
	Reset()
	// SetGap changes how many seconds without an EXP gain pause the
	// session.
	SetGap(seconds float64)
	// SetLevel takes the character's level as the player typed it, for a
	// bar that shows only the percentage while the badge cannot be read.
	// It returns *valobj.ErrBadLevel when the level is not needed right
	// now or the EXP table has no such level.
	SetLevel(level int, now time.Time) error
	// SetNoReset switches "No Reset": the numbers carry on across maps
	// and idle pauses.
	SetNoReset(on bool, now time.Time)
	// SetPotions switches the counting of potions on or off and sets the
	// player's own prices by item name.
	SetPotions(on bool, prices map[string]int64)
	// SetStars switches the counting of throwing stars on or off.
	SetStars(on bool)
	// SetLogRun switches "Log this run". Off, the run going on is not
	// logged; it switches itself on again when the session pauses by
	// itself and at a reset.
	SetLogRun(on bool, now time.Time)
	// RenameMaps puts the map names the session holds through rename,
	// after a map of the log was renamed.
	RenameMaps(rename func(name string) string)
	Snapshot(now time.Time) valobj.Snapshot
}

// Journal writes the farming log from the session's numbers, in five-minute
// stretches.
type Journal interface {
	// Tick takes in the Snapshot the session made after one look
	// (Snapshot.Log) and writes a line when a stretch is complete. An
	// error is a write that failed: the stretch is kept and tried again.
	Tick(ctx context.Context, s valobj.Snapshot, now time.Time) error
	// Flush writes the open stretch when it is long enough, on shutdown
	// and at a Start after a Pause.
	Flush(ctx context.Context, now time.Time) error
	// Save writes the open stretch now, for "Save to log", even a short
	// one, and says whether it was saved or why not. The stretch is kept:
	// the caller resets the clock when it was saved. An error is a write
	// that failed (Saved false), or a *valobj.ErrLogBackup with Saved true.
	Save(ctx context.Context, now time.Time) (valobj.LogSave, error)
	// ResetClock drops the open stretch: nothing from before is logged
	// (Start, Reset, "Log this run", a saved "Save to log"). A Pause keeps
	// it.
	ResetClock()
	// Canonical is the name to log a map under: a rename applied, and a
	// small misread of a name the log already has (or of one of also, such
	// as the map the character was just on) set right.
	Canonical(ctx context.Context, name string, also []string) string
	// Rename renames the map of log entry id, for every line of that map
	// and for future reads of the name, and joins lines that then have the
	// same key. It returns *valobj.ErrNoEntry for an id the log does not
	// have.
	Rename(ctx context.Context, id int64, name string, now time.Time) error
	// SetNote writes the note of log entry id; an empty note takes it off.
	SetNote(ctx context.Context, id int64, text string, now time.Time) error
	Delete(ctx context.Context, id int64, now time.Time) error
	// State is the log as the overlay shows it under its title.
	State(now time.Time) valobj.LogState
}

// Board holds the latest published Snapshot and CaptureView behind an atomic
// pointer. Publish replaces both; the values handed in must not be changed
// afterwards. Snapshot and Capture return nil before the first Publish.
type Board interface {
	Publish(s *valobj.Snapshot, c *valobj.CaptureView)
	Snapshot() *valobj.Snapshot
	Capture() *valobj.CaptureView
}

// Watch composes one look: screen, session, journal, board. adapters/watcher
// calls it for the engine.
type Watch interface {
	HandleLook(ctx context.Context, now time.Time) error
	HandleCommand(ctx context.Context, cmd valobj.Command, now time.Time) error
	HandleStop(ctx context.Context, now time.Time) error
}
