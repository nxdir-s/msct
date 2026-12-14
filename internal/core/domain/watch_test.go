package domain

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeScreen is a ports.Screen that hands out what a test put in it. Every
// call is written to the shared log, so a test can check the order across
// the fakes.
type fakeScreen struct {
	log *[]string

	reading *valobj.Reading
	err     error

	looks   int
	forgets int
	picks   []valobj.WindowMatch
	areas   []valobj.Rect
	// mapRequests counts RequestMap. The calls Phase 7 added to the ports
	// are noted in fields of their own, not in the shared log, so the
	// orders the earlier tests hold still say what they said.
	mapRequests int
	// geometry is what Geometry hands out.
	geometry valobj.GameGeometry
}

func (f *fakeScreen) Geometry() valobj.GameGeometry {
	return f.geometry
}

func (f *fakeScreen) RequestMap() {
	f.mapRequests++
}

func (f *fakeScreen) SelectArea(area valobj.Rect) {
	*f.log = append(*f.log, "area")
	f.areas = append(f.areas, area)
}

func (f *fakeScreen) Look(context.Context, time.Time) (*valobj.Reading, error) {
	*f.log = append(*f.log, "look")
	f.looks++

	return f.reading, f.err
}

func (f *fakeScreen) Forget() {
	*f.log = append(*f.log, "forget")
	f.forgets++
}

func (f *fakeScreen) PickWindow(match valobj.WindowMatch) {
	*f.log = append(*f.log, "pick")
	f.picks = append(f.picks, match)
}

func (f *fakeScreen) ForgetLevel() {
	*f.log = append(*f.log, "forget level")
}

func (f *fakeScreen) RecheckLevel() {
	*f.log = append(*f.log, "recheck level")
}

// fakeSession is a ports.Session that notes what it was given and answers
// with what a test put in it.
type fakeSession struct {
	log *[]string

	result valobj.ObserveResult
	snap   valobj.Snapshot

	observed []*valobj.Reading
	times    []time.Time
	gaps     []float64
	levels   []int
	// levelErr is what SetLevel answers.
	levelErr error

	noResets []bool
	logRuns  []bool
	renames  int
	// potions is every SetPotions call, prices the last prices set.
	potions []bool
	prices  map[string]int64
	// stars is every SetStars call.
	stars []bool
}

func (f *fakeSession) SetPotions(on bool, prices map[string]int64) {
	f.potions, f.prices = append(f.potions, on), prices
}

func (f *fakeSession) SetStars(on bool) {
	f.stars = append(f.stars, on)
}

func (f *fakeSession) SetNoReset(on bool, _ time.Time) {
	f.noResets = append(f.noResets, on)
}

func (f *fakeSession) SetLogRun(on bool, _ time.Time) {
	f.logRuns = append(f.logRuns, on)
}

func (f *fakeSession) RenameMaps(rename func(name string) string) {
	f.renames++
	f.snap.Map = rename(f.snap.Map)
}

func (f *fakeSession) SetLevel(level int, now time.Time) error {
	*f.log = append(*f.log, "level")
	f.levels = append(f.levels, level)
	f.times = append(f.times, now)

	return f.levelErr
}

func (f *fakeSession) SetGap(seconds float64) {
	*f.log = append(*f.log, "gap")
	f.gaps = append(f.gaps, seconds)
}

func (f *fakeSession) Observe(r *valobj.Reading, now time.Time) valobj.ObserveResult {
	*f.log = append(*f.log, "observe")
	f.observed = append(f.observed, r)
	f.times = append(f.times, now)

	return f.result
}

func (f *fakeSession) Start(now time.Time) {
	*f.log = append(*f.log, "start")
	f.times = append(f.times, now)
}

func (f *fakeSession) Pause(now time.Time) {
	*f.log = append(*f.log, "pause")
	f.times = append(f.times, now)
}

func (f *fakeSession) Reset() {
	*f.log = append(*f.log, "reset")
}

func (f *fakeSession) Snapshot(now time.Time) valobj.Snapshot {
	*f.log = append(*f.log, "snapshot")

	snap := f.snap
	snap.Elapsed = now.Sub(testTime())

	return snap
}

// fakeJournal is a ports.Journal that keeps what it was ticked with.
type fakeJournal struct {
	log *[]string

	err     error
	ticks   []valobj.Snapshot
	flushes []time.Time

	// state is what State answers, canonical the names Canonical changes,
	// and the rest what the log's commands were given.
	state     valobj.LogState
	canonical map[string]string
	asked     []string
	resets    int
	renamed   []valobj.Command
	noted     []valobj.Command
	deleted   []int64
	// cmdErr is what Rename, SetNote and Delete answer.
	cmdErr error
	// saved is what Save answers, with saveErr, and saves how often it was
	// asked. calls is Flush, Save and ResetClock in the order they came.
	saved   valobj.LogSave
	saveErr error
	saves   int
	calls   []string
}

func (f *fakeJournal) ResetClock() {
	f.resets++
	f.calls = append(f.calls, "reset-clock")
}

func (f *fakeJournal) Save(context.Context, time.Time) (valobj.LogSave, error) {
	f.saves++
	f.calls = append(f.calls, "save")

	return f.saved, f.saveErr
}

func (f *fakeJournal) Canonical(_ context.Context, name string, _ []string) string {
	f.asked = append(f.asked, name)

	if shown, ok := f.canonical[name]; ok {
		return shown
	}

	return name
}

func (f *fakeJournal) Rename(_ context.Context, id int64, name string, _ time.Time) error {
	f.renamed = append(f.renamed, valobj.Command{EntryID: id, Text: name})

	return f.cmdErr
}

func (f *fakeJournal) SetNote(_ context.Context, id int64, text string, _ time.Time) error {
	f.noted = append(f.noted, valobj.Command{EntryID: id, Text: text})

	return f.cmdErr
}

func (f *fakeJournal) Delete(_ context.Context, id int64, _ time.Time) error {
	f.deleted = append(f.deleted, id)

	return f.cmdErr
}

func (f *fakeJournal) State(time.Time) valobj.LogState {
	return f.state
}

func (f *fakeJournal) Tick(_ context.Context, s valobj.Snapshot, _ time.Time) error {
	*f.log = append(*f.log, "tick")
	f.ticks = append(f.ticks, s)

	return f.err
}

func (f *fakeJournal) Flush(_ context.Context, now time.Time) error {
	*f.log = append(*f.log, "flush")
	f.flushes = append(f.flushes, now)
	f.calls = append(f.calls, "flush")

	return f.err
}

// fakeBoard is a ports.Board that notes every Publish.
type fakeBoard struct {
	log *[]string

	snapshots []*valobj.Snapshot
	captures  []*valobj.CaptureView
}

func (f *fakeBoard) Publish(s *valobj.Snapshot, c *valobj.CaptureView) {
	*f.log = append(*f.log, "publish")
	f.snapshots = append(f.snapshots, s)
	f.captures = append(f.captures, c)
}

func (f *fakeBoard) Snapshot() *valobj.Snapshot {
	if len(f.snapshots) == 0 {
		return nil
	}

	return f.snapshots[len(f.snapshots)-1]
}

func (f *fakeBoard) Capture() *valobj.CaptureView {
	if len(f.captures) == 0 {
		return nil
	}

	return f.captures[len(f.captures)-1]
}

// watchUnderTest is a Watch over four fakes.
type watchUnderTest struct {
	watch    *Watch
	screen   *fakeScreen
	session  *fakeSession
	journal  *fakeJournal
	board    *fakeBoard
	settings *fakeSettings
	log      *[]string
}

// fakeSettings is a ports.Settings that hands out what a test put in it.
type fakeSettings struct {
	stored entity.Settings
	err    error
	loads  int
	saved  []entity.Settings
}

func (f *fakeSettings) Load(context.Context) (*entity.Settings, error) {
	f.loads++

	if f.err != nil {
		return nil, f.err
	}

	out := f.stored

	return &out, nil
}

func (f *fakeSettings) Save(_ context.Context, s *entity.Settings) error {
	f.saved = append(f.saved, *s)
	f.stored = *s

	return f.err
}

func newWatchUnderTest() *watchUnderTest {
	log := &[]string{}

	w := &watchUnderTest{
		screen:   &fakeScreen{log: log},
		session:  &fakeSession{log: log, snap: valobj.Snapshot{State: valobj.StateTracking, Status: "Tracking", Detail: "Tracking your EXP.", ExpGained: 300}},
		journal:  &fakeJournal{log: log},
		board:    &fakeBoard{log: log},
		settings: &fakeSettings{stored: entity.DefaultSettings()},
		log:      log,
	}
	w.watch = NewWatch(DefaultRules(), w.screen, w.session, w.journal, w.board, w.settings)

	return w
}

func TestWatchIsThePort(t *testing.T) {
	var watch ports.Watch = newWatchUnderTest().watch

	assert.NotNil(t, watch)

	var journal ports.Journal = NewNoJournal()

	require.NoError(t, journal.Tick(context.Background(), valobj.Snapshot{}, testTime()))
	require.NoError(t, journal.Flush(context.Background(), testTime()))
}

// One look: screen, session, board, journal, in that order, all at the
// engine's time.
func TestWatchHandleLook(t *testing.T) {
	w := newWatchUnderTest()
	view := &valobj.CaptureView{Boxes: []valobj.ViewBox{{Kind: "exp"}}}
	w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookOK, Exp: valobj.ExpReading{Exp: 60000, Percent: 62.69}, View: view}

	now := testTime().Add(90 * time.Second)

	require.NoError(t, w.watch.HandleLook(context.Background(), now))

	assert.Equal(t, []string{"look", "observe", "snapshot", "publish", "tick"}, *w.log)
	assert.Same(t, w.screen.reading, w.session.observed[0])
	assert.Equal(t, now, w.session.times[0])

	// What is published is what the session said, and what the journal
	// got is the same.
	require.Len(t, w.board.snapshots, 1)
	published := w.board.snapshots[0]

	assert.Equal(t, valobj.StateTracking, published.State)
	assert.Equal(t, int64(300), published.ExpGained)
	assert.Equal(t, 90*time.Second, published.Elapsed)
	assert.Equal(t, *published, w.journal.ticks[0])
	assert.Same(t, view, w.board.captures[0])

	// A look without a view keeps the last one on the board.
	w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookNotFound, ExpErr: &valobj.ErrBarNotFound{}}

	require.NoError(t, w.watch.HandleLook(context.Background(), now.Add(1500*time.Millisecond)))
	assert.Same(t, view, w.board.captures[1])
	assert.Same(t, w.screen.reading, w.session.observed[1], "the session hears of a look that read nothing")

	// Every Publish hands over its own Snapshot.
	assert.NotSame(t, w.board.snapshots[0], w.board.snapshots[1])
	assert.Equal(t, 90*time.Second, w.board.snapshots[0].Elapsed, "a published Snapshot is never changed")
}

// A look with no picture: the session still runs its idle rule, and the
// Snapshot says why. The states of the world are not errors.
func TestWatchLookWithoutAPicture(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		state    valobj.SessionState
		status   string
		detail   string
		returned bool
	}{
		{"no game", &valobj.ErrNoWindow{}, valobj.StateWaiting, "Looking for the game", "MapleStory window not found", false},
		{"minimised", &valobj.ErrMinimized{Title: "MapleStory"}, valobj.StateWaiting, "Game minimized", "Bring the game back up", false},
		{"no permission", &valobj.ErrNoPermission{Permission: "Screen Recording"}, valobj.StateAlert, "No permission", "Privacy & Security > Screen Recording", false},
		{"the capture broke", &valobj.ErrPlatform{Op: "window capture", Code: -3801}, valobj.StateAlert, "Can't read the screen", "window capture failed (code -3801)", true},
		{"the capture hung", &valobj.ErrTimeout{Op: "window capture", After: 3 * time.Second}, valobj.StateAlert, "Can't read the screen", "did not answer within 3s", true},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			w := newWatchUnderTest()
			w.screen.err = tt.err
			// A Screen must not hand out a Reading with an error; if one
			// does, the Reading is not used.
			w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookOK}

			err := w.watch.HandleLook(context.Background(), testTime())

			if tt.returned {
				assert.Same(t, tt.err, err, "worth a line in the log")
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, []string{"look", "observe", "snapshot", "publish", "tick"}, *w.log)
			assert.Nil(t, w.session.observed[0], "no Reading: only the idle rule runs")

			published := w.board.Snapshot()
			assert.Equal(t, tt.state, published.State)
			assert.Equal(t, tt.status, published.Status)
			assert.Contains(t, published.Detail, tt.detail)
			assert.Equal(t, int64(300), published.ExpGained, "the session's numbers stay")

			// A command meanwhile publishes the same state.
			require.NoError(t, w.watch.HandleCommand(context.Background(), valobj.Command{Kind: valobj.CommandPause}, testTime()))
			assert.Equal(t, tt.status, w.board.Snapshot().Status)

			// The game is back: the next look says what the session says.
			w.screen.err = nil
			require.NoError(t, w.watch.HandleLook(context.Background(), testTime()))
			assert.Equal(t, "Tracking", w.board.Snapshot().Status)
			assert.Equal(t, "Tracking your EXP.", w.board.Snapshot().Detail)
		})
	}
}

func TestWatchLooksAgainWhenTheSessionAsks(t *testing.T) {
	w := newWatchUnderTest()
	w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookOK}

	require.NoError(t, w.watch.HandleLook(context.Background(), testTime()))
	assert.Zero(t, w.screen.forgets)

	w.session.result = valobj.ObserveResult{LookAgain: true}

	require.NoError(t, w.watch.HandleLook(context.Background(), testTime()))
	assert.Equal(t, 1, w.screen.forgets)
}

func TestWatchJournalFailureIsReturnedAfterPublishing(t *testing.T) {
	w := newWatchUnderTest()
	w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookOK}
	w.journal.err = &valobj.ErrPlatform{Op: "write log"}

	err := w.watch.HandleLook(context.Background(), testTime())

	assert.Same(t, w.journal.err, err)
	assert.Len(t, w.board.snapshots, 1, "the overlay still gets its numbers")
}

// A look cut short by shutdown says nothing about the game: nothing is
// observed and nothing published.
func TestWatchLookDuringShutdown(t *testing.T) {
	w := newWatchUnderTest()
	w.screen.err = context.Canceled

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := w.watch.HandleLook(ctx, testTime())

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, []string{"look"}, *w.log)
}

func TestWatchHandleCommand(t *testing.T) {
	now := testTime().Add(42 * time.Second)

	tests := []struct {
		name string
		cmd  valobj.Command
		log  []string
	}{
		{"start writes the stretch a pause parked first", valobj.Command{Kind: valobj.CommandStart}, []string{"flush", "start", "snapshot", "publish"}},
		{"pause", valobj.Command{Kind: valobj.CommandPause}, []string{"pause", "snapshot", "publish"}},
		{"reset also looks for everything again, the badge's level too", valobj.Command{Kind: valobj.CommandReset}, []string{"reset", "forget", "forget level", "snapshot", "publish"}},
		{"a level typed in goes to the session", valobj.Command{Kind: valobj.CommandSetLevel, Level: 61}, []string{"level", "snapshot", "publish"}},
		{"pick window", valobj.Command{Kind: valobj.CommandPickWindow, Match: valobj.WindowMatch{ID: 12}}, []string{"pick", "snapshot", "publish"}},
		{"select area", valobj.Command{Kind: valobj.CommandSelectArea, Area: valobj.Rect{X: 5, Y: 6, W: 70, H: 20}}, []string{"area", "snapshot", "publish"}},
		{"apply settings: only the gap, nothing else changed", valobj.Command{Kind: valobj.CommandApplySettings}, []string{"gap", "snapshot", "publish"}},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			w := newWatchUnderTest()

			require.NoError(t, w.watch.HandleCommand(context.Background(), tt.cmd, now))

			assert.Equal(t, tt.log, *w.log)
			assert.Equal(t, 42*time.Second, w.board.Snapshot().Elapsed, "published as of the engine's time")

			if tt.cmd.Kind == valobj.CommandPickWindow {
				assert.Equal(t, []valobj.WindowMatch{GameRule(DefaultRules(), "", 12)}, w.screen.picks, "the number, with the usual rule behind it")
			}

			if tt.cmd.Kind == valobj.CommandSelectArea {
				assert.Equal(t, []valobj.Rect{{X: 5, Y: 6, W: 70, H: 20}}, w.screen.areas)
			}

			if tt.cmd.Kind == valobj.CommandStart || tt.cmd.Kind == valobj.CommandPause || tt.cmd.Kind == valobj.CommandSetLevel {
				assert.Equal(t, []time.Time{now}, w.session.times)
			}

			if tt.cmd.Kind == valobj.CommandSetLevel {
				assert.Equal(t, []int{61}, w.session.levels)
			}
		})
	}

	// A kind the core does not know is refused, and changes nothing. (Until
	// Phase 7 the log's own commands were refused here too; they run now:
	// TestWatchRunsTheLogsCommands.)
	later := []valobj.CommandKind{valobj.CommandNone, valobj.CommandKind(200)}

	for i := range later {
		w := newWatchUnderTest()

		var bad *valobj.ErrBadCommand

		err := w.watch.HandleCommand(context.Background(), valobj.Command{Kind: later[i]}, now)

		require.ErrorAs(t, err, &bad)
		assert.Equal(t, later[i], bad.Kind)
		assert.Contains(t, err.Error(), later[i].String())
		assert.Empty(t, *w.log)
	}
}

// A level the session does not take is the command's error, and nothing is
// published for it.
func TestWatchSetLevelRefused(t *testing.T) {
	w := newWatchUnderTest()
	w.session.levelErr = &valobj.ErrBadLevel{Level: 400}

	var bad *valobj.ErrBadLevel

	err := w.watch.HandleCommand(context.Background(), valobj.Command{Kind: valobj.CommandSetLevel, Level: 400}, testTime())

	require.ErrorAs(t, err, &bad)
	assert.Equal(t, 400, bad.Level)
	assert.Contains(t, err.Error(), "400")
	assert.Equal(t, []string{"level", "snapshot", "publish"}, *w.log, "the session's status line says what was wrong")

	notNeeded := &valobj.ErrBadLevel{Level: 30, NotNeeded: true}
	assert.Contains(t, notNeeded.Error(), "by itself")
}

// What the session asks of the screen after a look: drop the badge's level
// (another character, or the tracker gave its level up), read the badge
// again (the percentage wrapped), search for everything again.
func TestWatchPassesTheSessionsWishesToTheScreen(t *testing.T) {
	tests := []struct {
		name   string
		result valobj.ObserveResult
		log    []string
	}{
		{"nothing asked", valobj.ObserveResult{}, []string{"look", "observe", "snapshot", "publish", "tick"}},
		{"forget the level", valobj.ObserveResult{ForgetLevel: true}, []string{"look", "observe", "forget level", "snapshot", "publish", "tick"}},
		{"read the badge again", valobj.ObserveResult{RecheckLevel: true}, []string{"look", "observe", "recheck level", "snapshot", "publish", "tick"}},
		{
			"another character: everything again",
			valobj.ObserveResult{OtherCharacter: true, LookAgain: true, ForgetLevel: true},
			[]string{"look", "observe", "forget", "forget level", "snapshot", "publish", "tick"},
		},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			w := newWatchUnderTest()
			w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookOK}
			w.session.result = tt.result

			require.NoError(t, w.watch.HandleLook(context.Background(), testTime()))
			assert.Equal(t, tt.log, *w.log)
		})
	}
}

// A reader part that broke at a look is the look's error, for the log; the
// look itself is observed and published like any other.
func TestWatchReportsAPartThatBroke(t *testing.T) {
	w := newWatchUnderTest()
	failed := &valobj.ErrPartFailed{Part: PartLevel, Detail: "index out of range"}
	w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookOK, PartErrs: []error{failed}}

	err := w.watch.HandleLook(context.Background(), testTime())

	var part *valobj.ErrPartFailed
	require.ErrorAs(t, err, &part)
	assert.Equal(t, PartLevel, part.Part)
	assert.Equal(t, []string{"look", "observe", "snapshot", "publish", "tick"}, *w.log)
}

// ApplySettings reads the stored settings again and gives the engine side
// what it owns: the gap to the session, and the game's application and the
// selected area to the screen, each only when it changed.
func TestWatchApplySettings(t *testing.T) {
	ctx := context.Background()
	now := testTime().Add(42 * time.Second)
	apply := valobj.Command{Kind: valobj.CommandApplySettings}

	w := newWatchUnderTest()
	w.settings.stored.GapSeconds = 40
	w.settings.stored.GameOwner = "Some Client"
	w.settings.stored.AreaX, w.settings.stored.AreaY, w.settings.stored.AreaW, w.settings.stored.AreaH = 10, 600, 300, 40

	require.NoError(t, w.watch.HandleCommand(ctx, apply, now))

	assert.Equal(t, []string{"gap", "pick", "area", "snapshot", "publish"}, *w.log)
	assert.Equal(t, []float64{40}, w.session.gaps)
	require.Len(t, w.screen.picks, 1)
	assert.Equal(t, []string{"Some Client"}, w.screen.picks[0].Contains)
	assert.Empty(t, w.screen.picks[0].Deny, "a picked application is taken whatever the deny-list says")
	assert.Zero(t, w.screen.picks[0].ID)
	assert.Equal(t, DefaultRules().Window.Match.MinWidth, w.screen.picks[0].MinWidth)
	assert.Equal(t, []valobj.Rect{{X: 10, Y: 600, W: 300, H: 40}}, w.screen.areas)

	// Nothing changed: only the gap is given again, so the screen does
	// not forget where the EXP line is.
	*w.log = nil
	w.settings.stored.GapSeconds = 20

	require.NoError(t, w.watch.HandleCommand(ctx, apply, now))
	assert.Equal(t, []string{"gap", "snapshot", "publish"}, *w.log)
	assert.Equal(t, []float64{40, 20}, w.session.gaps)

	// Back to the usual rule and to searching.
	*w.log = nil
	w.settings.stored.GameOwner = ""
	w.settings.stored.AreaW = 0

	require.NoError(t, w.watch.HandleCommand(ctx, apply, now))
	assert.Equal(t, []string{"gap", "pick", "area", "snapshot", "publish"}, *w.log)
	assert.Equal(t, DefaultRules().Window.Match, w.screen.picks[1])
	assert.Equal(t, valobj.Rect{}, w.screen.areas[1])

	// An area selected by command is the one in force: settings that
	// hold the same area do not select it again.
	w = newWatchUnderTest()
	area := valobj.Rect{X: 1, Y: 2, W: 30, H: 40}

	require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandSelectArea, Area: area}, now))

	w.settings.stored.AreaX, w.settings.stored.AreaY, w.settings.stored.AreaW, w.settings.stored.AreaH = 1, 2, 30, 40

	require.NoError(t, w.watch.HandleCommand(ctx, apply, now))
	assert.Equal(t, []valobj.Rect{area}, w.screen.areas)
}

// A window picked after the user's application was applied carries that
// application's rule; a pick that brings its own rule is taken as it is.
func TestWatchPickWindowCarriesTheRuleInForce(t *testing.T) {
	ctx := context.Background()
	w := newWatchUnderTest()
	w.settings.stored.GameOwner = "Some Client"

	require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandApplySettings}, testTime()))
	require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandPickWindow, Match: valobj.WindowMatch{ID: 9}}, testTime()))

	require.Len(t, w.screen.picks, 2)
	assert.Equal(t, GameRule(DefaultRules(), "Some Client", 9), w.screen.picks[1])

	own := valobj.WindowMatch{ID: 4, Contains: []string{"other"}}

	require.NoError(t, w.watch.HandleCommand(ctx, valobj.Command{Kind: valobj.CommandPickWindow, Match: own}, testTime()))
	assert.Equal(t, own, w.screen.picks[2])
}

func TestWatchApplySettingsFailures(t *testing.T) {
	ctx := context.Background()
	apply := valobj.Command{Kind: valobj.CommandApplySettings}

	// The database failed: the error comes back and nothing is applied
	// or published.
	w := newWatchUnderTest()
	w.settings.err = &valobj.ErrPlatform{Op: "read settings"}

	assert.Same(t, w.settings.err, w.watch.HandleCommand(ctx, apply, testTime()))
	assert.Empty(t, *w.log)

	// No settings wired (a replay).
	log := &[]string{}
	bare := NewWatch(DefaultRules(), &fakeScreen{log: log}, &fakeSession{log: log}, &fakeJournal{log: log}, &fakeBoard{log: log}, nil)

	var unwired *valobj.ErrNilDomain

	require.ErrorAs(t, bare.HandleCommand(ctx, apply, testTime()), &unwired)
	assert.Equal(t, "settings", unwired.Domain)
	assert.Empty(t, *log)
}

func TestWatchSaysWhenTheGameIsMissing(t *testing.T) {
	w := newWatchUnderTest()
	w.screen.err = &valobj.ErrNoWindow{}

	require.NoError(t, w.watch.HandleLook(context.Background(), testTime()))
	assert.True(t, w.board.Snapshot().GameMissing)

	w.screen.err = &valobj.ErrMinimized{}

	require.NoError(t, w.watch.HandleLook(context.Background(), testTime()))
	assert.False(t, w.board.Snapshot().GameMissing, "a minimised game is there")
}

func TestWatchHandleStopFlushesTheJournal(t *testing.T) {
	w := newWatchUnderTest()
	now := testTime().Add(time.Hour)

	require.NoError(t, w.watch.HandleStop(context.Background(), now))
	assert.Equal(t, []string{"flush"}, *w.log)
	assert.Equal(t, []time.Time{now}, w.journal.flushes)

	w.journal.err = &valobj.ErrPlatform{Op: "write log"}
	assert.Same(t, w.journal.err, w.watch.HandleStop(context.Background(), now))
}

// The real objects together: a look at a drawn bar goes through the screen,
// the session and the board.
func TestWatchWithTheRealObjects(t *testing.T) {
	rules := DefaultRules()
	levels := testLevels()
	window := &fakeGameWindow{frame: gameFrame(t, 1024, 768, bar1x, 538, 730)}
	board := NewBoard()
	watch := NewWatch(rules, NewScreen(rules, window, testReader(t), levels), NewSession(rules, levels), NewNoJournal(), board, nil)
	now := testTime()

	assert.Nil(t, board.Snapshot())
	assert.Nil(t, board.Capture())

	require.NoError(t, watch.HandleCommand(context.Background(), valobj.Command{Kind: valobj.CommandStart}, now))
	require.NotNil(t, board.Snapshot())
	assert.Equal(t, valobj.StateWaiting, board.Snapshot().State)
	assert.Nil(t, board.Capture())

	for range 2 {
		now = now.Add(1500 * time.Millisecond)
		require.NoError(t, watch.HandleLook(context.Background(), now))
	}

	snap := board.Snapshot()
	assert.Equal(t, valobj.StateTracking, snap.State)
	assert.Equal(t, "Tracking · Lv 30", snap.Status)
	assert.Equal(t, int64(68601), snap.Exp)
	assert.Equal(t, 30, snap.Level)
	assert.NotNil(t, board.Capture())

	// The game goes away.
	window.err = &valobj.ErrNoWindow{}
	now = now.Add(1500 * time.Millisecond)

	require.NoError(t, watch.HandleLook(context.Background(), now))
	assert.Equal(t, "Looking for the game", board.Snapshot().Status)
	assert.Equal(t, int64(68601), board.Snapshot().Exp)
	assert.NotNil(t, board.Capture(), "the last view stays")

	require.NoError(t, watch.HandleStop(context.Background(), now))
}

// The board is read by any goroutine while the engine publishes: every
// reader sees a whole Snapshot, never half of one. Run with -race.
func TestBoardIsSafeToReadWhilePublishing(t *testing.T) {
	var board ports.Board = NewBoard()

	const rounds = 2000

	var readers sync.WaitGroup

	stop := make(chan struct{})

	for range 4 {
		readers.Add(1)

		go func() {
			defer readers.Done()

			for {
				select {
				case <-stop:
					return
				default:
				}

				snap, view := board.Snapshot(), board.Capture()

				if snap != nil {
					// Publish stores the two halves of a pair in step.
					assert.Equal(t, snap.ExpGained, int64(snap.Level))
				}

				if view != nil {
					assert.Len(t, view.Boxes, 1)
				}
			}
		}()
	}

	for i := range rounds {
		board.Publish(&valobj.Snapshot{ExpGained: int64(i), Level: i}, &valobj.CaptureView{Boxes: []valobj.ViewBox{{Kind: "exp"}}})
	}

	close(stop)
	readers.Wait()

	assert.Equal(t, int64(rounds-1), board.Snapshot().ExpGained)
}

// The picture round the mesos box rides along with the picture of the EXP
// line: each is kept as it was last seen, and the EXP line's own view is
// never written to.
func TestWatchKeepsTheMesosPictureWithTheExpLines(t *testing.T) {
	w := newWatchUnderTest()
	now := testTime()

	look := func(view, mesos *valobj.CaptureView) *valobj.CaptureView {
		now = now.Add(1500 * time.Millisecond)
		w.screen.reading = &valobj.Reading{ExpStatus: valobj.LookOK, Exp: valobj.ExpReading{Exp: 60000, Percent: 62.69}, View: view, MesosView: mesos}

		require.NoError(t, w.watch.HandleLook(context.Background(), now))

		return w.board.captures[len(w.board.captures)-1]
	}

	// A mesos picture alone has nothing to be shown under yet.
	box := &valobj.CaptureView{Boxes: []valobj.ViewBox{{Kind: "mesos"}}}
	assert.Nil(t, look(nil, box))

	// With the EXP line's picture it is published as its Mesos.
	line := &valobj.CaptureView{Boxes: []valobj.ViewBox{{Kind: "exp"}}}

	got := look(line, box)
	require.NotNil(t, got)
	assert.Equal(t, line.Boxes, got.Boxes)
	assert.Same(t, box, got.Mesos)
	assert.Nil(t, line.Mesos, "the look's own view is not written to")

	// A look with neither keeps both; a look with a new one of either
	// keeps the other.
	got = look(nil, nil)
	assert.Same(t, box, got.Mesos)

	other := &valobj.CaptureView{Boxes: []valobj.ViewBox{{Kind: "mesos"}, {Kind: "mesos"}}}
	got = look(nil, other)
	assert.Equal(t, line.Boxes, got.Boxes)
	assert.Same(t, other, got.Mesos)

	next := &valobj.CaptureView{Boxes: []valobj.ViewBox{{Kind: "exp"}, {Kind: "pct"}}}
	got = look(next, nil)
	assert.Equal(t, next.Boxes, got.Boxes)
	assert.Same(t, other, got.Mesos)
}
