package domain

import (
	"context"
	"errors"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// Watch composes one look: the screen reads, the session counts, the
// journal logs, the board publishes. adapters/watcher calls it for the
// engine, always from the one engine goroutine. It implements ports.Watch.
//
// A look that found no game, no picture or no EXP bar is not an error: the
// Snapshot says it. HandleLook returns an error only for what should be
// logged: a capture that failed for a reason the domain has no name for, or
// a journal that could not write.
type Watch struct {
	rules    Rules
	screen   ports.Screen
	session  ports.Session
	journal  ports.Journal
	board    ports.Board
	settings ports.Settings

	// owner and area are what ApplySettings last gave the screen: the
	// application picked as the game and the selected area. A setting that
	// did not change is not applied again, because applying it forgets
	// where the EXP line was.
	owner string
	area  valobj.Rect

	// view is the last capture view a look produced; it stays published
	// while later looks have none. expView and mesosView are its two
	// pictures as the looks last gave them: the one round the EXP line (or
	// the whole frame) and the one round the mesos box.
	view      *valobj.CaptureView
	expView   *valobj.CaptureView
	mesosView *valobj.CaptureView
	// lookErr is why the last look had no picture, or nil.
	lookErr error
	// here and numbersMap are the map the character was on and the map
	// the numbers were for when the session was last published: a slightly
	// misread name of either still counts as that map.
	here       string
	numbersMap string
	// settingsAt is when the settings are being applied.
	settingsAt time.Time
}

// NewWatch wires the four objects of one look, and the settings the engine
// side applies: how long without EXP pauses the session, No Reset, whether
// quick-slot items and throwing stars are counted and the items' prices,
// which window is the game, and the area the EXP bar is read from. settings
// may be nil, for a replay, which has none; CommandApplySettings then
// answers *valobj.ErrNilDomain.
func NewWatch(rules Rules, screen ports.Screen, session ports.Session, journal ports.Journal, board ports.Board, settings ports.Settings) *Watch {
	return &Watch{rules: rules, screen: screen, session: session, journal: journal, board: board, settings: settings}
}

// HandleLook takes one look at the game at now and publishes what came of
// it.
func (w *Watch) HandleLook(ctx context.Context, now time.Time) error {
	reading, lookErr := w.screen.Look(ctx, now)

	if err := ctx.Err(); err != nil {
		// Shutting down: a look cut short says nothing about the game.
		return err
	}

	if lookErr != nil {
		reading = nil
	}

	w.lookErr = lookErr

	if reading != nil && len(reading.Map) != 0 {
		// The name as read stays on record; the log's own name for the map
		// (a rename, a small misread set right) is what counts.
		reading.MapRead = reading.Map
		reading.Map = w.journal.Canonical(ctx, reading.Map, []string{w.here, w.numbersMap})
	}

	result := w.session.Observe(reading, now)
	if result.LookAgain {
		w.screen.Forget()
	}

	if result.OtherCharacter {
		// The session started over for another character: so does the
		// stretch being timed.
		w.journal.ResetClock()
	}

	if result.ForgetLevel {
		w.screen.ForgetLevel()
	}

	if result.RecheckLevel {
		w.screen.RecheckLevel()
	}

	if reading != nil {
		w.keepViews(reading)
	}

	snap := w.publish(now)

	tickErr := w.journal.Tick(ctx, snap, now)

	if w.journal.State(now) != snap.Journal {
		// The look started a stretch or wrote a line: what is published
		// says so at once, not a look later.
		w.publish(now)
	}

	if tickErr != nil {
		return tickErr
	}

	if !expected(lookErr) {
		return lookErr
	}

	if reading != nil && len(reading.PartErrs) != 0 {
		// A reader part broke at this look: the rest of the look stands,
		// and the log gets to know.
		return reading.PartErrs[0]
	}

	return nil
}

// keepViews takes the look's pictures for "View capture": the one round the
// EXP line, with the one round the mesos box under it. Each stays as it was
// last seen while later looks have none. A published view is never changed,
// so a look that brings either picture makes a new one.
func (w *Watch) keepViews(reading *valobj.Reading) {
	if reading.View == nil && reading.MesosView == nil {
		return
	}

	if reading.View != nil {
		w.expView = reading.View
	}

	if reading.MesosView != nil {
		w.mesosView = reading.MesosView
	}

	if w.expView == nil {
		// Nothing to show the mesos picture under yet.
		return
	}

	if w.mesosView == nil {
		w.view = w.expView

		return
	}

	view := *w.expView
	view.Mesos = w.mesosView
	w.view = &view
}

// HandleCommand runs one command from the overlay at now and publishes the
// session as it stands afterwards. It returns *valobj.ErrBadCommand for a
// kind it does not know. A level typed in that is not needed, or that the
// EXP table does not have, is *valobj.ErrBadLevel; a log entry that is not
// there *valobj.ErrNoEntry. Reset and "Log this run" drop the stretch the
// log is timing. Pause keeps it, parked: a "Save to log" may still write it,
// and the Start that ends the pause writes it when it is long enough (as at
// a stop) before the clock starts over, so the paused time is never logged.
// "Save to log" writes it and, when it was saved, clears the session as
// Reset does; the error is a write that failed (nothing is reset) or the
// day's copy of the log that failed (the line is written and the session
// reset).
func (w *Watch) HandleCommand(ctx context.Context, cmd valobj.Command, now time.Time) error {
	switch cmd.Kind {
	case valobj.CommandStart:
		// The stretch parked by a Pause is written as at a stop. The Start
		// happens whatever came of it.
		flushErr := w.journal.Flush(ctx, now)

		w.session.Start(now)
		// Read the map name now.
		w.screen.RequestMap()
		w.journal.ResetClock()

		if flushErr != nil {
			w.publish(now)

			return flushErr
		}
	case valobj.CommandPause:
		// The stretch stays parked: Tick leaves it while not running.
		w.session.Pause(now)
	case valobj.CommandReset:
		w.reset()
	case valobj.CommandSaveLog:
		res, err := w.journal.Save(ctx, now)
		if res.Saved {
			w.reset()
		}

		if err != nil {
			w.publish(now)

			return err
		}
	case valobj.CommandSetNoReset:
		w.session.SetNoReset(cmd.On, now)
	case valobj.CommandSetLogRun:
		w.session.SetLogRun(cmd.On, now)
		w.journal.ResetClock()
	case valobj.CommandRenameMap:
		err := w.journal.Rename(ctx, cmd.EntryID, cmd.Text, now)

		var backup *valobj.ErrLogBackup

		if err != nil && !errors.As(err, &backup) {
			w.publish(now)

			return err
		}

		// So that the renamed map is not taken for a new one.
		w.session.RenameMaps(func(name string) string {
			return w.journal.Canonical(ctx, name, nil)
		})

		if err != nil {
			// The rename is made; only the day's copy of the log
			// before it failed.
			w.publish(now)

			return err
		}
	case valobj.CommandSetNote:
		if err := w.journal.SetNote(ctx, cmd.EntryID, cmd.Text, now); err != nil {
			w.publish(now)

			return err
		}
	case valobj.CommandDeleteEntry:
		if err := w.journal.Delete(ctx, cmd.EntryID, now); err != nil {
			w.publish(now)

			return err
		}
	case valobj.CommandSetLevel:
		if err := w.session.SetLevel(cmd.Level, now); err != nil {
			// The session says what was wrong with it in its status
			// line: the overlay is told, and the log.
			w.publish(now)

			return err
		}
	case valobj.CommandPickWindow:
		match := cmd.Match
		if match.ID != 0 && len(match.Contains) == 0 {
			// A bare window number: it comes with the rule in force, so
			// that the game is found again when that window is gone.
			match = GameRule(w.rules, w.owner, match.ID)
		}

		w.screen.PickWindow(match)
	case valobj.CommandSelectArea:
		// The area belongs to the picture it was selected on: what the
		// tracker knew of the old place stays.
		w.area = cmd.Area
		w.screen.SelectArea(cmd.Area)
	case valobj.CommandApplySettings:
		if err := w.applySettings(ctx, now); err != nil {
			return err
		}
	default:
		return &valobj.ErrBadCommand{Kind: cmd.Kind}
	}

	w.publish(now)

	return nil
}

// reset clears the session for Reset and a saved "Save to log": its
// numbers, the stretch the log is timing, and what the screen knew, which is
// looked for again (the level read from the badge is the old session's).
func (w *Watch) reset() {
	w.session.Reset()
	w.journal.ResetClock()
	w.screen.Forget()
	w.screen.ForgetLevel()
}

// applySettings reads the stored settings again and applies what the engine
// side owns of them: the seconds without EXP that pause the session, No
// Reset, whether quick-slot items are counted and their prices, whether
// throwing stars are counted, the application whose window is the game, and
// the area the EXP bar is read from. The last two are applied only when
// they changed.
func (w *Watch) applySettings(ctx context.Context, now time.Time) error {
	w.settingsAt = now

	if w.settings == nil {
		return &valobj.ErrNilDomain{Domain: "settings"}
	}

	stored, err := w.settings.Load(ctx)
	if err != nil {
		return err
	}

	w.session.SetGap(float64(stored.GapSeconds))
	w.session.SetNoReset(stored.NoReset, w.settingsAt)
	w.session.SetPotions(stored.PotionsOn, stored.PotionPrices)
	w.session.SetStars(stored.StarsOn)

	if stored.GameOwner != w.owner {
		w.owner = stored.GameOwner
		w.screen.PickWindow(GameRule(w.rules, stored.GameOwner, 0))
	}

	area := valobj.Rect{}
	if stored.HasArea() {
		area = valobj.Rect{X: stored.AreaX, Y: stored.AreaY, W: stored.AreaW, H: stored.AreaH}
	}

	if area != w.area {
		w.area = area
		w.screen.SelectArea(area)
	}

	return nil
}

// HandleStop flushes the open log stretch before shutdown.
func (w *Watch) HandleStop(ctx context.Context, now time.Time) error {
	return w.journal.Flush(ctx, now)
}

// publish puts the session as it stands at now on the board, with the
// game's geometry for the overlay to dock by, and the last look's problem
// over it when the look had no picture.
func (w *Watch) publish(now time.Time) valobj.Snapshot {
	snap := w.session.Snapshot(now)
	w.here, w.numbersMap = snap.Map, snap.Log.NumbersMap
	snap.Game = w.screen.Geometry()

	snap.Journal = w.journal.State(now)
	snap.LogWhere, snap.LogStatus = logWhere(&snap), logStatus(&snap)

	if len(snap.Journal.Problem) != 0 {
		snap.Detail += "\n" + snap.Journal.Problem
	}

	lookProblem(&snap, w.lookErr)

	published := snap
	w.board.Publish(&published, w.view)

	return snap
}

// expected is true for the looks without a picture that are a state of the
// world, not a failure: no error at all, no permission, no game, the game
// minimised.
func expected(err error) bool {
	var (
		noPermission *valobj.ErrNoPermission
		noWindow     *valobj.ErrNoWindow
		minimized    *valobj.ErrMinimized
	)

	return err == nil || errors.As(err, &noPermission) || errors.As(err, &noWindow) || errors.As(err, &minimized)
}

// lookProblem writes why a look had no picture over the session's state.
func lookProblem(snap *valobj.Snapshot, err error) {
	var (
		noPermission *valobj.ErrNoPermission
		noWindow     *valobj.ErrNoWindow
		minimized    *valobj.ErrMinimized
	)

	switch {
	case err == nil:
	case errors.As(err, &noPermission):
		snap.State, snap.Status = valobj.StateAlert, "No permission"
		snap.Detail = "Can't see other windows. Allow msct (or your terminal) in System Settings > Privacy & Security > " +
			noPermission.Permission + ", then restart it."
	case errors.As(err, &noWindow):
		snap.State, snap.Status = valobj.StateWaiting, "Looking for the game"
		snap.Detail = "MapleStory window not found. Is the game running?"
		snap.GameMissing = true
	case errors.As(err, &minimized):
		snap.State, snap.Status = valobj.StateWaiting, "Game minimized"
		snap.Detail = "MapleStory is minimized. Bring the game back up."
	default:
		snap.State, snap.Status = valobj.StateAlert, "Can't read the screen"
		snap.Detail = "Something went wrong reading the screen. Trying again... (" + err.Error() + ")"
	}
}
