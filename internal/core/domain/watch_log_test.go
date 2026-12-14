package domain

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The log's side of a look and of a command: what a look, Start, Pause,
// Reset, "Log this run", No Reset, a rename, a delete and the log status do
// with the journal.

// fakeLogJournal is a fakeJournal whose state changes at a tick, as a
// stretch starting or a line being written does.
type fakeLogJournal struct {
	*fakeJournal

	// after is the state from the next Tick on.
	after valobj.LogState
}

func (f *fakeLogJournal) Tick(ctx context.Context, s valobj.Snapshot, now time.Time) error {
	err := f.fakeJournal.Tick(ctx, s, now)
	f.fakeJournal.state = f.after

	return err
}

// The five commands of the log reach the session and the journal, and each
// publishes the session as it stands afterwards.
func TestWatchRunsTheLogsCommands(t *testing.T) {
	ctx := context.Background()
	now := testTime().Add(42 * time.Second)
	published := []string{"snapshot", "publish"}

	t.Run("No Reset goes to the session, and leaves the stretch alone", func(t *testing.T) {
		w := newWatchUnderTest()

		require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandSetNoReset, On: true}, now))
		require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandSetNoReset}, now))

		assert.Equal(t, []bool{true, false}, w.session.noResets)
		assert.Zero(t, w.journal.resets)
		assert.Empty(t, w.session.logRuns)
		assert.Equal(t, []string{"snapshot", "publish", "snapshot", "publish"}, *w.log)
		assert.Equal(t, 42*time.Second, w.board.Snapshot().Elapsed, "published as of the engine's time")
	})

	t.Run("Log this run goes to the session, and drops the stretch", func(t *testing.T) {
		w := newWatchUnderTest()

		require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandSetLogRun}, now))

		assert.Equal(t, []bool{false}, w.session.logRuns)
		assert.Equal(t, 1, w.journal.resets, "nothing from before it is logged")

		require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandSetLogRun, On: true}, now))

		assert.Equal(t, []bool{false, true}, w.session.logRuns)
		assert.Equal(t, 2, w.journal.resets, "nor anything from during it")
		assert.Empty(t, w.session.noResets)
		assert.Equal(t, []string{"snapshot", "publish", "snapshot", "publish"}, *w.log)
	})

	t.Run("a rename goes to the journal, then the session's names follow", func(t *testing.T) {
		w := newWatchUnderTest()
		w.session.snap.Map = "Mossy Holow II"
		w.journal.canonical = map[string]string{"Mossy Holow II": "Fern Gully"}

		require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandRenameMap, EntryID: 7, Text: "Fern Gully"}, now))

		assert.Equal(t, []valobj.Command{{EntryID: 7, Text: "Fern Gully"}}, w.journal.renamed)
		assert.Equal(t, 1, w.session.renames)
		assert.Equal(t, []string{"Mossy Holow II"}, w.journal.asked, "each name the session holds is asked for at the journal")
		assert.Equal(t, published, *w.log)
		assert.Equal(t, "Fern Gully", w.board.Snapshot().Map, "so the renamed map is not taken for a new one")
		assert.Zero(t, w.journal.resets, "the stretch going on is the journal's own to rename")
		assert.Empty(t, w.journal.noted)
		assert.Empty(t, w.journal.deleted)
	})

	t.Run("a note goes to the journal", func(t *testing.T) {
		w := newWatchUnderTest()

		require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandSetNote, EntryID: 7, Text: "Bring 200 pots"}, now))

		assert.Equal(t, []valobj.Command{{EntryID: 7, Text: "Bring 200 pots"}}, w.journal.noted)
		assert.Equal(t, published, *w.log)
		assert.Zero(t, w.session.renames)
		assert.Zero(t, w.journal.resets)
		assert.Empty(t, w.journal.renamed)
		assert.Empty(t, w.journal.deleted)
	})

	t.Run("a delete goes to the journal", func(t *testing.T) {
		w := newWatchUnderTest()

		require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandDeleteEntry, EntryID: 7}, now))

		assert.Equal(t, []int64{7}, w.journal.deleted)
		assert.Equal(t, published, *w.log)
		assert.Zero(t, w.session.renames)
		assert.Zero(t, w.journal.resets)
		assert.Empty(t, w.journal.renamed)
		assert.Empty(t, w.journal.noted)
	})

	t.Run("the journal's error comes back", func(t *testing.T) {
		commands := []valobj.Command{
			{Kind: valobj.CommandRenameMap, EntryID: 7, Text: "Fern Gully"},
			{Kind: valobj.CommandSetNote, EntryID: 7, Text: "Bring 200 pots"},
			{Kind: valobj.CommandDeleteEntry, EntryID: 7},
		}

		for i := range commands {
			w := newWatchUnderTest()
			w.journal.cmdErr = &valobj.ErrNoEntry{ID: 7}

			err := w.watch.HandleCommand(ctx, commands[i], now)

			assert.Same(t, w.journal.cmdErr, err, commands[i].Kind.String())
			assert.Zero(t, w.session.renames, "a rename that failed renames nothing in the session")
			assert.Empty(t, w.journal.asked)
			assert.Equal(t, published, *w.log, "the overlay still gets the session as it stands")
		}
	})
}

// Start asks the screen for the map name at once ("read the map name
// now"). Start and Reset drop the stretch the log is timing; Pause keeps it
// parked, and the Start after it writes it first (Flush, as at a stop), so
// nothing of a pause is logged and nothing before it is lost.
func TestWatchStartPauseAndResetDropTheStretch(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		kind        valobj.CommandKind
		mapRequests int
		calls       []string
	}{
		{valobj.CommandStart, 1, []string{"flush", "reset-clock"}},
		{valobj.CommandPause, 0, nil},
		{valobj.CommandReset, 0, []string{"reset-clock"}},
	}

	for i := range tests {
		w := newWatchUnderTest()

		require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: tests[i].kind}, testTime()))

		assert.Equal(t, tests[i].calls, w.journal.calls, tests[i].kind.String())
		assert.Equal(t, tests[i].mapRequests, w.screen.mapRequests, tests[i].kind.String())
	}

	// The other commands leave both alone.
	others := []valobj.Command{
		{Kind: valobj.CommandSetLevel, Level: 61},
		{Kind: valobj.CommandPickWindow, Match: valobj.WindowMatch{ID: 12}},
		{Kind: valobj.CommandSelectArea, Area: valobj.Rect{X: 5, Y: 6, W: 70, H: 20}},
		{Kind: valobj.CommandApplySettings},
		{Kind: valobj.CommandSetNoReset, On: true},
	}

	for i := range others {
		w := newWatchUnderTest()

		require.NoError(t, w.watch.HandleCommand(ctx, others[i], testTime()))

		assert.Zero(t, w.journal.resets, others[i].Kind.String())
		assert.Empty(t, w.journal.flushes, others[i].Kind.String())
		assert.Zero(t, w.screen.mapRequests, others[i].Kind.String())
	}
}

// A Start whose Flush failed still starts, and the clock still starts over:
// the error is published and returned.
func TestWatchStartAfterAFlushThatFailed(t *testing.T) {
	w := newWatchUnderTest()
	w.journal.err = &valobj.ErrPlatform{Op: "save entry"}

	err := w.watch.HandleCommand(context.Background(), valobj.Command{Kind: valobj.CommandStart}, testTime())

	var database *valobj.ErrPlatform

	require.ErrorAs(t, err, &database)
	assert.Equal(t, []string{"flush", "start", "snapshot", "publish"}, *w.log)
	assert.Equal(t, []string{"flush", "reset-clock"}, w.journal.calls)
	assert.Equal(t, 1, w.screen.mapRequests)
}

// "Save to log": a stretch that was saved clears the session as Reset does,
// and the journal's note about it is published; one that was not leaves
// everything as it was; a day's copy that failed still resets, and is the
// error.
func TestWatchSaveLog(t *testing.T) {
	ctx := context.Background()
	now := testTime().Add(42 * time.Second)
	cmd := valobj.Command{Kind: valobj.CommandSaveLog}

	t.Run("saved: the session and the screen start over", func(t *testing.T) {
		w := newWatchUnderTest()
		w.journal.saved = valobj.LogSave{Saved: true}
		w.journal.state = valobj.LogState{Version: 2, Note: "Saved to the log. Press Start to track again."}

		require.NoError(t, w.watch.HandleCommand(ctx, cmd, now))

		assert.Equal(t, []string{"save", "reset-clock"}, w.journal.calls)
		assert.Equal(t, []string{"reset", "forget", "forget level", "snapshot", "publish"}, *w.log)
		assert.Equal(t, "Saved to the log. Press Start to track again.", w.board.Snapshot().Journal.Note)
	})

	t.Run("already saved counts as saved", func(t *testing.T) {
		w := newWatchUnderTest()
		w.journal.saved = valobj.LogSave{Saved: true, Why: valobj.LogSaveAlreadySaved}

		require.NoError(t, w.watch.HandleCommand(ctx, cmd, now))

		assert.Equal(t, []string{"save", "reset-clock"}, w.journal.calls)
		assert.Equal(t, []string{"reset", "forget", "forget level", "snapshot", "publish"}, *w.log)
	})

	t.Run("refused: nothing is reset, the note is published", func(t *testing.T) {
		w := newWatchUnderTest()
		w.journal.saved = valobj.LogSave{Why: valobj.LogSaveTooShort}
		w.journal.state = valobj.LogState{Open: true, Note: "Less than a minute of EXP gain: too short to save."}

		require.NoError(t, w.watch.HandleCommand(ctx, cmd, now))

		assert.Equal(t, []string{"save"}, w.journal.calls)
		assert.Equal(t, []string{"snapshot", "publish"}, *w.log)
		assert.Zero(t, w.screen.forgets)
		assert.Equal(t, "Less than a minute of EXP gain: too short to save.", w.board.Snapshot().Journal.Note)
	})

	t.Run("a write that failed: nothing is reset, and it is the error", func(t *testing.T) {
		w := newWatchUnderTest()
		w.journal.saveErr = &valobj.ErrPlatform{Op: "save entry"}

		err := w.watch.HandleCommand(ctx, cmd, now)

		var database *valobj.ErrPlatform

		require.ErrorAs(t, err, &database)
		assert.Equal(t, []string{"save"}, w.journal.calls)
		assert.Equal(t, []string{"snapshot", "publish"}, *w.log, "published once")
	})

	t.Run("the day's copy failed: saved and reset, and it is the error", func(t *testing.T) {
		w := newWatchUnderTest()
		w.journal.saved = valobj.LogSave{Saved: true}
		w.journal.saveErr = &valobj.ErrLogBackup{Err: &valobj.ErrPlatform{Op: "backup"}}

		err := w.watch.HandleCommand(ctx, cmd, now)

		var backup *valobj.ErrLogBackup

		require.ErrorAs(t, err, &backup)
		assert.Equal(t, []string{"save", "reset-clock"}, w.journal.calls)
		assert.Equal(t, []string{"reset", "forget", "forget level", "snapshot", "publish"}, *w.log, "published once")
	})
}

// A map name a look read goes through the journal before the session sees
// it: the log's own name for the map is what counts, and the name as read
// stays on record.
func TestWatchNamesTheMapTheLogsWay(t *testing.T) {
	ctx := context.Background()

	w := newWatchUnderTest()
	w.journal.canonical = map[string]string{"Mossy Holow II": mapTestA}
	w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookOK, Map: "Mossy Holow II"}

	require.NoError(t, w.watch.HandleLook(ctx, testTime()))

	require.Len(t, w.session.observed, 1)
	assert.Equal(t, mapTestA, w.session.observed[0].Map)
	assert.Equal(t, "Mossy Holow II", w.session.observed[0].MapRead)
	assert.Equal(t, []string{"Mossy Holow II"}, w.journal.asked)

	// A name the journal has nothing to say about is its own name as
	// read.
	w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookOK, Map: mapTestB}

	require.NoError(t, w.watch.HandleLook(ctx, testTime()))

	assert.Equal(t, mapTestB, w.session.observed[1].Map)
	assert.Equal(t, mapTestB, w.session.observed[1].MapRead)
	assert.Equal(t, []string{"Mossy Holow II", mapTestB}, w.journal.asked)

	// A look that read no name asks nothing, and neither does one without
	// a picture.
	w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookOK}

	require.NoError(t, w.watch.HandleLook(ctx, testTime()))

	assert.Empty(t, w.session.observed[2].Map)
	assert.Empty(t, w.session.observed[2].MapRead)

	w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookOK, Map: mapTestA}
	w.screen.err = &valobj.ErrNoWindow{}

	require.NoError(t, w.watch.HandleLook(ctx, testTime()))

	assert.Nil(t, w.session.observed[3])
	assert.Len(t, w.journal.asked, 2)
}

// When the session starts over for another character, so does the stretch
// being timed.
func TestWatchAnotherCharacterResetsTheLogsClock(t *testing.T) {
	ctx := context.Background()

	w := newWatchUnderTest()
	w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookOK}

	require.NoError(t, w.watch.HandleLook(ctx, testTime()))
	assert.Zero(t, w.journal.resets)

	w.session.result = valobj.ObserveResult{LookAgain: true, ForgetLevel: true, RecheckLevel: true, Paused: true, MapChanged: true}

	require.NoError(t, w.watch.HandleLook(ctx, testTime()))
	assert.Zero(t, w.journal.resets, "nothing else the session reports resets it")

	w.session.result = valobj.ObserveResult{OtherCharacter: true, LookAgain: true, ForgetLevel: true}

	require.NoError(t, w.watch.HandleLook(ctx, testTime()))
	assert.Equal(t, 1, w.journal.resets)

	// The clock is reset before the journal is given the look.
	require.Len(t, w.journal.ticks, 3)
}

// What is published carries the journal's state, the two lines the log
// panel shows under its title, and the journal's problem in the status
// line.
func TestWatchPublishesTheLogsState(t *testing.T) {
	ctx := context.Background()
	now := testTime().Add(90 * time.Second)

	w := newWatchUnderTest()
	w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookOK}
	w.session.snap.Started, w.session.snap.LogRun = true, true
	w.session.snap.Map, w.session.snap.Level, w.session.snap.Job = mapTestA, 58, "Bandit"
	w.session.snap.Log = valobj.LogFeed{Running: true, Map: mapTestA, NumbersMap: mapTestA, Level: 58, Job: "Bandit"}
	w.journal.state = valobj.LogState{Open: true, Left: 252 * time.Second, Version: 3}

	require.NoError(t, w.watch.HandleLook(ctx, now))

	require.Len(t, w.board.snapshots, 1, "the state did not change at the tick: one publish")

	got := w.board.Snapshot()
	assert.Equal(t, valobj.LogState{Open: true, Left: 252 * time.Second, Version: 3}, got.Journal)
	assert.Equal(t, "Mossy Hollow II · Lv 58 · Bandit · Solo", got.LogWhere)
	assert.Equal(t, "Next log in 4:12 of non-stop EXP gain", got.LogStatus)
	assert.Equal(t, "Tracking your EXP.", got.Detail)
	assert.Equal(t, *got, w.journal.ticks[0], "the journal is given what was published")

	// A write that failed is said in the status line, under the
	// session's own sentence.
	w.journal.state.Problem = "The log can't be saved right now. Your last stretch is kept and saved when it can be."

	require.NoError(t, w.watch.HandleLook(ctx, now))

	got = w.board.Snapshot()
	assert.Equal(t, "Tracking your EXP.\nThe log can't be saved right now. Your last stretch is kept and saved when it can be.", got.Detail)
	assert.Equal(t, w.journal.state, got.Journal)

	// A command publishes the same.
	w.journal.state = valobj.LogState{Version: 4}
	w.session.snap.LogRun = false

	require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandSetLogRun}, now))

	got = w.board.Snapshot()
	assert.Equal(t, valobj.LogState{Version: 4}, got.Journal)
	assert.Equal(t, "Not logging this run.", got.LogStatus)
	assert.Equal(t, "Mossy Hollow II · Lv 58 · Bandit · Solo", got.LogWhere)
	assert.Equal(t, "Tracking your EXP.", got.Detail)

	// A look without a picture says why in the status line; the log's
	// own lines stay.
	w.screen.err = &valobj.ErrNoWindow{}
	w.journal.state.Problem = "The log can't be saved right now."

	require.NoError(t, w.watch.HandleLook(ctx, now))

	got = w.board.Snapshot()
	assert.Equal(t, "MapleStory window not found. Is the game running?", got.Detail)
	assert.Equal(t, "The log can't be saved right now.", got.Journal.Problem)
	assert.Equal(t, "Not logging this run.", got.LogStatus)
}

// A look that starts a stretch or writes a line is published twice: what
// the overlay shows says so at once, not a look later.
func TestWatchPublishesAgainWhenTheTickChangedTheLog(t *testing.T) {
	ctx := context.Background()
	now := testTime().Add(90 * time.Second)

	log := &[]string{}
	screen := &fakeScreen{log: log, reading: &valobj.Reading{ExpStatus: valobj.LookOK}}
	session := &fakeSession{log: log, snap: valobj.Snapshot{
		State: valobj.StateTracking, Status: "Tracking", Detail: "Tracking your EXP.",
		Started: true, LogRun: true, Log: valobj.LogFeed{Running: true},
	}}
	journal := &fakeLogJournal{
		fakeJournal: &fakeJournal{log: log, state: valobj.LogState{Open: true, Left: 500 * time.Millisecond, Version: 1}},
		after:       valobj.LogState{Open: true, Left: 300 * time.Second, JustLogged: true, Version: 2},
	}
	board := &fakeBoard{log: log}
	watch := NewWatch(DefaultRules(), screen, session, journal, board, nil)

	require.NoError(t, watch.HandleLook(ctx, now))

	assert.Equal(t, []string{"look", "observe", "snapshot", "publish", "tick", "snapshot", "publish"}, *log)
	require.Len(t, board.snapshots, 2)

	assert.Equal(t, uint64(1), board.snapshots[0].Journal.Version)
	assert.Equal(t, "Next log in 0:00 of non-stop EXP gain", board.snapshots[0].LogStatus)
	assert.Equal(t, *board.snapshots[0], journal.ticks[0], "the journal is ticked once, with the first")

	assert.Equal(t, journal.after, board.snapshots[1].Journal)
	assert.Equal(t, "Next log in 5:00 of non-stop EXP gain  (just logged)", board.snapshots[1].LogStatus)
	require.Len(t, journal.ticks, 1)

	// Nothing changed at the next tick: one publish.
	*log = nil

	require.NoError(t, watch.HandleLook(ctx, now))
	assert.Equal(t, []string{"look", "observe", "snapshot", "publish", "tick"}, *log)

	// A tick that failed and changed the state: published all the same,
	// and the error comes back.
	*log = nil
	journal.fakeJournal.err = &valobj.ErrPlatform{Op: "save entry"}
	journal.after = valobj.LogState{Open: true, Version: 2, Problem: "The log can't be saved right now."}

	err := watch.HandleLook(ctx, now)

	assert.Same(t, journal.fakeJournal.err, err)
	assert.Equal(t, []string{"look", "observe", "snapshot", "publish", "tick", "snapshot", "publish"}, *log)
	assert.Equal(t, "Tracking your EXP.\nThe log can't be saved right now.", board.Snapshot().Detail)
}

// The stored No Reset reaches the session whenever the settings are
// applied (at start, and when the overlay saved them).
func TestWatchApplySettingsNoReset(t *testing.T) {
	ctx := context.Background()
	apply := valobj.Command{Kind: valobj.CommandApplySettings}

	w := newWatchUnderTest()
	require.False(t, w.settings.stored.NoReset, "off unless the player switched it on")

	require.NoError(t, w.watch.HandleCommand(ctx, apply, testTime()))
	assert.Equal(t, []bool{false}, w.session.noResets)

	w.settings.stored.NoReset = true

	require.NoError(t, w.watch.HandleCommand(ctx, apply, testTime()))
	assert.Equal(t, []bool{false, true}, w.session.noResets)
	assert.Zero(t, w.journal.resets)

	// With the real session the switch shows in what is published.
	settings := &fakeSettings{stored: entity.DefaultSettings()}
	settings.stored.NoReset = true

	log := &[]string{}
	board := NewBoard()
	watch := NewWatch(DefaultRules(), &fakeScreen{log: log}, NewSession(DefaultRules(), testLevels()), NewNoJournal(), board, settings)

	require.NoError(t, watch.HandleCommand(ctx, apply, testTime()))

	assert.True(t, board.Snapshot().NoReset)
	assert.True(t, board.Snapshot().Log.NoReset)
}

// logTestWatch is a Watch over the real session, the real journal on a
// fakeLogDatabase and the real board; only the screen is a fake.
type logTestWatch struct {
	t       *testing.T
	watch   *Watch
	session *Session
	screen  *fakeScreen
	db      *fakeLogDatabase
	board   *Board
	now     time.Time
	// exp is what the EXP bar shows, and readMap a map name the next look
	// reads, empty for none.
	exp     int64
	readMap string
	// mesos is what the inventory's mesos box shows, read while inventory
	// is true; stars is what the one star slot of its Use tab shows, read
	// while useTab is true too. A kill adds logTestKillMesos and throws a
	// star.
	mesos     int64
	inventory bool
	useTab    bool
	stars     int
}

// logTestKillMesos is the mesos a kill of farm drops.
const logTestKillMesos int64 = 37

func newLogTestWatch(t *testing.T) *logTestWatch {
	t.Helper()

	rules := DefaultRules()
	log := &[]string{}

	w := &logTestWatch{t: t, screen: &fakeScreen{log: log}, db: newFakeLogDatabase(), board: NewBoard(), now: logTestTime(), exp: 60000}
	w.session = NewSession(rules, testLevels())
	w.watch = NewWatch(rules, w.screen, w.session, NewJournal(rules, w.db), w.board, nil)

	return w
}

// look is one look, half a second after the last: the EXP bar, the class,
// the minimap's box in sight, the map name when one is to be read, and the
// mesos and the Use tab's stars while the inventory is open on them.
func (w *logTestWatch) look() {
	w.t.Helper()

	w.now = w.now.Add(500 * time.Millisecond)

	r := expReading(w.exp)
	r.Job, r.MapSeenAt = "Bandit", w.now
	r.Map, w.readMap = w.readMap, ""

	if w.inventory {
		r.Mesos = valobj.MesosLook{Status: valobj.LookOK, Value: w.mesos}
	}

	if w.inventory && w.useTab {
		r.Stars = valobj.StarLook{Status: valobj.LookOK, Slots: []valobj.StarSlot{{Index: 0, Kind: "Subi Throwing-Stars", Count: w.stars}}, Total: w.stars}
	}

	w.screen.reading = r

	require.NoError(w.t, w.watch.HandleLook(context.Background(), w.now))
}

// farm is seconds of looks with a kill worth 100 EXP every three seconds,
// each dropping logTestKillMesos mesos and taking one star thrown.
func (w *logTestWatch) farm(seconds float64) {
	w.t.Helper()

	end := w.now.Add(logTestSeconds(seconds))
	next := w.now.Add(3 * time.Second)

	for w.now.Before(end) {
		if !w.now.Add(500 * time.Millisecond).Before(next) {
			next = next.Add(3 * time.Second)
			w.exp += 100
			w.mesos += logTestKillMesos

			if w.stars > 0 {
				w.stars--
			}
		}

		w.look()
	}
}

// The objects together, as production wires them: a session on two maps
// makes two lines, each with its own five minutes; a misread of the map
// the character is on changes nothing; and stopping writes the stretch
// going on.
func TestWatchLogsATwoMapSession(t *testing.T) {
	ctx := context.Background()
	w := newLogTestWatch(t)

	// The level is learned and the map read before Start.
	w.readMap = logTestA
	w.look()
	w.look()

	snap := w.board.Snapshot()
	require.Equal(t, 30, snap.Level)
	assert.Equal(t, "Mossy Hollow II · Lv 30 · Bandit · Solo", snap.LogWhere)
	assert.Equal(t, "Press Start to log EXP/hr here.", snap.LogStatus)
	assert.Equal(t, 0, w.screen.mapRequests)

	require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandStart}, w.now))
	assert.Equal(t, 1, w.screen.mapRequests)
	assert.Equal(t, "Waiting for EXP gain...", w.board.Snapshot().LogStatus)

	// The first kill starts the stretch, and the overlay hears of it at
	// that very look.
	w.farm(3)

	snap = w.board.Snapshot()
	assert.True(t, snap.Journal.Open)
	assert.Equal(t, "Next log in 5:00 of non-stop EXP gain", snap.LogStatus)

	// Two minutes in, the minimap's name is read again, a letter off: it
	// is the map the character is on all the same.
	w.farm(120)
	w.readMap = "Mossy Hallow II"
	w.farm(120)

	snap = w.board.Snapshot()
	assert.Equal(t, valobj.StateTracking, snap.State, "no map was left")
	assert.Equal(t, logTestA, snap.Map)
	assert.Equal(t, "Mossy Hallow II", snap.Log.MapRead)
	assert.Empty(t, w.db.rows)

	w.farm(60)

	require.Len(t, w.db.rows, 1)

	first := w.db.rows[0]
	assert.Equal(t, logTestDay, first.Date)
	assert.Equal(t, logTestA, first.Map)
	assert.Equal(t, "Mossy Hallow II", first.MapRead, "the name as it was last read")
	assert.Equal(t, 30, first.Level)
	assert.Equal(t, "Bandit", first.Job)
	assert.Equal(t, int64(10000), first.Exp)
	assert.InDelta(t, 300.0, first.Seconds, 0)

	snap = w.board.Snapshot()
	assert.Equal(t, uint64(1), snap.Journal.Version)
	assert.Contains(t, snap.LogStatus, "  (just logged)")

	// On to the next map: the session pauses, and says so in the log's
	// line too.
	w.readMap = logTestB
	w.look()

	snap = w.board.Snapshot()
	assert.Equal(t, valobj.StatePaused, snap.State)
	assert.Equal(t, "Gravel Pass I · Lv 30 · Bandit · Solo", snap.LogWhere)
	assert.Equal(t, "Paused. Logging carries on at your next EXP gain.", snap.LogStatus)

	// Five minutes there, from the first kill that counts.
	w.farm(312)

	require.Len(t, w.db.rows, 2)

	second := w.db.rows[1]
	assert.Equal(t, logTestB, second.Map)
	assert.Equal(t, logTestB, second.MapRead)
	assert.Equal(t, int64(10000), second.Exp)
	assert.InDelta(t, 300.0, second.Seconds, 0)

	first = w.db.rows[0]
	assert.Equal(t, int64(10000), first.Exp, "nothing from the way over was added to the first map's line")
	assert.InDelta(t, 300.0, first.Seconds, 0)

	snap = w.board.Snapshot()
	assert.Equal(t, valobj.StateTracking, snap.State)
	assert.Equal(t, uint64(2), snap.Journal.Version)
	assert.Equal(t, logTestB, snap.Log.NumbersMap)

	// Two more minutes, and msct stops: the stretch going on is added to
	// the second map's line.
	w.farm(120)

	require.NoError(t, w.watch.HandleStop(ctx, w.now))

	require.Len(t, w.db.rows, 2)

	// The line was written 306 s into the 312, so the stretch going on is
	// the 6 s after it and these 120: 42 kills.
	second = w.db.rows[1]
	assert.Equal(t, int64(10000+4200), second.Exp)
	assert.InDelta(t, 300.0+126.0, second.Seconds, 0)
}

// A break in the EXP longer than the gap ends the stretch, with the real
// objects too: the session pauses by itself, the gain that carries on is
// not counted, and the five minutes start again at the next one.
func TestWatchABreakRestartsTheLogsStretch(t *testing.T) {
	ctx := context.Background()
	w := newLogTestWatch(t)

	w.readMap = logTestA
	w.look()
	w.look()

	require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandStart}, w.now))

	w.farm(201)
	require.True(t, w.board.Snapshot().Journal.Open)

	// A minute without a kill.
	for range 120 {
		w.look()
	}

	snap := w.board.Snapshot()
	assert.Equal(t, valobj.StatePaused, snap.State)
	assert.Equal(t, "Paused. Logging carries on at your next EXP gain.", snap.LogStatus)
	assert.Empty(t, w.db.rows)

	// The kill that carries on, 3 s in, is not counted; the one after it
	// starts the stretch, and the line is written five minutes later.
	w.farm(303)

	assert.Empty(t, w.db.rows, "the 198 s before the break are not part of it")

	w.farm(3)

	require.Len(t, w.db.rows, 1)
	assert.Equal(t, int64(10000), w.db.rows[0].Exp)
	assert.InDelta(t, 300.0, w.db.rows[0].Seconds, 0)
}

// Renaming a map of the log through the Watch: the line, the stretch going
// on and the session's names all follow, so the next line is added to the
// renamed one and nothing pauses.
func TestWatchRenameMapWithTheRealObjects(t *testing.T) {
	ctx := context.Background()
	w := newLogTestWatch(t)

	w.readMap = logTestA
	w.look()
	w.look()

	require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandStart}, w.now))

	w.farm(399)
	require.Len(t, w.db.rows, 1)

	id := w.db.rows[0].ID

	require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandRenameMap, EntryID: id, Text: "Fern Gully"}, w.now))

	snap := w.board.Snapshot()
	assert.Equal(t, "Fern Gully", snap.Map)
	assert.Equal(t, "Fern Gully", snap.Log.NumbersMap)
	assert.Equal(t, "Fern Gully · Lv 30 · Bandit · Solo", snap.LogWhere)
	assert.Equal(t, valobj.StateTracking, snap.State)

	// The minimap's name is read again, as the game spells it.
	w.readMap = logTestA
	w.farm(210)

	snap = w.board.Snapshot()
	assert.Equal(t, valobj.StateTracking, snap.State, "the renamed map is not taken for a new one")
	assert.Equal(t, "Fern Gully", snap.Map)

	require.Len(t, w.db.rows, 1)
	assert.Equal(t, "Fern Gully", w.db.rows[0].Map)
	assert.Equal(t, logTestA, w.db.rows[0].MapRead)
	assert.Equal(t, int64(20000), w.db.rows[0].Exp)
	assert.InDelta(t, 600.0, w.db.rows[0].Seconds, 0)

	// A note and a delete through the Watch.
	require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandSetNote, EntryID: id, Text: " Bring 200 pots \r\n"}, w.now))
	assert.Equal(t, "Bring 200 pots", w.db.rows[0].Note)

	version := w.board.Snapshot().Journal.Version

	var missing *valobj.ErrNoEntry

	require.ErrorAs(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandDeleteEntry, EntryID: id + 50}, w.now), &missing)
	assert.Equal(t, version, w.board.Snapshot().Journal.Version)

	require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandDeleteEntry, EntryID: id}, w.now))
	assert.Empty(t, w.db.rows)
	assert.Equal(t, version+1, w.board.Snapshot().Journal.Version)
}

// The owner's symptom, with the real objects: the inventory opened on the
// Use tab only now and then, as a player does, never within seconds of a
// stretch's end. The line written over the run still holds every mesos the
// card counted, the same net, and every star the session counted: what was
// earned or thrown while the inventory was closed lands in the stretch
// where it is next read.
func TestWatchLogsTheMesosAndStarsTheCardCounted(t *testing.T) {
	ctx := context.Background()
	w := newLogTestWatch(t)
	w.session.SetStars(true)
	w.mesos, w.stars = 500000, 800

	w.readMap = logTestA
	w.look()
	w.look()

	require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandStart}, w.now))

	// The first kill starts the stretch, and the inventory is opened on
	// the Use tab right after it.
	w.farm(3)

	start := w.now

	open := func() {
		w.inventory, w.useTab = true, true
		w.farm(3)
		w.inventory, w.useTab = false, false
	}

	open()

	// Every two or three minutes after that, and never within ten seconds
	// before a stretch is written (300, 600 and 900 s in).
	opens := []float64{140, 260, 400, 530, 680, 820, 950}
	for i := range opens {
		w.farm(opens[i] - w.now.Sub(start).Seconds())
		open()
	}

	w.farm(990 - w.now.Sub(start).Seconds())

	snap := w.board.Snapshot()
	require.True(t, snap.MesosStarted)
	require.True(t, snap.NetKnown)
	require.True(t, snap.StarsOn)
	require.True(t, snap.Log.Stars.Known)
	require.Positive(t, snap.MesosGained)
	require.Positive(t, snap.Log.Stars.Used)
	require.Len(t, w.db.rows, 1, "three stretches and the one going on, on one line")

	require.NoError(t, w.watch.HandleStop(ctx, w.now))

	require.Len(t, w.db.rows, 1)

	line := w.db.rows[0]
	assert.Equal(t, snap.MesosGained, line.Mesos, "the line holds every mesos the card counted")
	assert.Equal(t, groupDigits(snap.Net), EntryNetTotal(&line), "and the same net, with no potion priced")
	assert.Equal(t, snap.Log.Stars.Used, line.Stars, "and every star the session counted")
	assert.Positive(t, line.MesosSeconds)
	assert.Positive(t, line.StarSeconds)
}
