package domain

import (
	"context"
	"math"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// The farming log: gains and stretches, the lines they make, misread names
// matched to known ones, renames, notes, deletes, the daily copy and the
// clock. The maps have made-up names in place of the game's.

const (
	logTestA string = "Mossy Hollow II"
	logTestB string = "Gravel Pass I"
	// logTestBRead is logTestB as a look might misread it.
	logTestBRead string = "Gravel Pas I"
	logTestDay   string = "2026-03-14"
)

// logTestTime is where a log test's clock starts: ten in the morning of
// logTestDay.
func logTestTime() time.Time {
	return time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
}

// logTestSeconds is s seconds.
func logTestSeconds(s float64) time.Duration {
	return time.Duration(s * float64(time.Second))
}

// fakeLogStore is the entries and the renames a fakeLogDatabase holds, and
// what one of its transactions works on.
type fakeLogStore struct {
	// rows is the entries in the order they were added.
	rows    []entity.Entry
	nextID  int64
	aliases map[string]string
}

// copyOf is the store's own copy of an entry: nothing is shared with the
// caller.
func (s *fakeLogStore) copyOf(e *entity.Entry) entity.Entry {
	out := *e

	if e.Potions != nil {
		out.Potions = make(map[string]int, len(e.Potions))
		for name, count := range e.Potions {
			out.Potions[name] = count
		}
	}

	return out
}

// clone is a store with the same contents.
func (s *fakeLogStore) clone() fakeLogStore {
	out := fakeLogStore{rows: make([]entity.Entry, len(s.rows)), nextID: s.nextID, aliases: make(map[string]string, len(s.aliases))}

	for i := range s.rows {
		out.rows[i] = s.copyOf(&s.rows[i])
	}

	for name, shown := range s.aliases {
		out.aliases[name] = shown
	}

	return out
}

// list is the entries the way adapters/sqlite hands them out: the latest
// day first and, within a day, the entry added last first.
func (s *fakeLogStore) list() []entity.Entry {
	out := make([]entity.Entry, len(s.rows))

	for i := range s.rows {
		out[i] = s.copyOf(&s.rows[i])
	}

	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Date != out[b].Date {
			return out[a].Date > out[b].Date
		}

		return out[a].ID > out[b].ID
	})

	return out
}

// save inserts an entry without an ID and gives it one, and updates the row
// with the entry's ID otherwise.
func (s *fakeLogStore) save(e *entity.Entry) error {
	if e.ID == 0 {
		s.nextID++
		e.ID = s.nextID
		s.rows = append(s.rows, s.copyOf(e))

		return nil
	}

	for i := range s.rows {
		if s.rows[i].ID == e.ID {
			s.rows[i] = s.copyOf(e)

			return nil
		}
	}

	return &valobj.ErrNoEntry{ID: e.ID}
}

func (s *fakeLogStore) remove(id int64) error {
	for i := range s.rows {
		if s.rows[i].ID == id {
			s.rows = append(s.rows[:i], s.rows[i+1:]...)

			return nil
		}
	}

	return &valobj.ErrNoEntry{ID: id}
}

func (s *fakeLogStore) aliasesCopy() map[string]string {
	out := make(map[string]string, len(s.aliases))
	for name, shown := range s.aliases {
		out[name] = shown
	}

	return out
}

// row is the entry with this ID.
func (s *fakeLogStore) row(id int64) (entity.Entry, bool) {
	for i := range s.rows {
		if s.rows[i].ID == id {
			return s.copyOf(&s.rows[i]), true
		}
	}

	return entity.Entry{}, false
}

// fakeLogDatabase is a ports.Database kept in memory for the Journal's and
// the Logbook's tests: entries by ID, renames, settings, a counted Backup,
// transactions that apply on Commit, and failures a test can script.
type fakeLogDatabase struct {
	fakeLogStore

	kv map[string]string

	// What was called, counted. commits counts the ones that went through.
	reads     int
	saves     int
	deletes   int
	backups   int
	begins    int
	commits   int
	rollbacks int
	// backupExp is the EXP of all entries as each Backup found them.
	backupExp []int64

	// failSaves makes the next so many SaveEntry calls fail (inside a
	// transaction too), failBackup every Backup, failCommit every Commit,
	// failRollback every Rollback and failReads every Entries and Aliases.
	failSaves    int
	failBackup   bool
	failCommit   bool
	failRollback bool
	failReads    bool
}

func newFakeLogDatabase() *fakeLogDatabase {
	return &fakeLogDatabase{fakeLogStore: fakeLogStore{aliases: map[string]string{}}, kv: map[string]string{}}
}

// seed puts entries into the log as they are and returns their IDs.
func (f *fakeLogDatabase) seed(t *testing.T, entries ...entity.Entry) []int64 {
	t.Helper()

	ids := make([]int64, len(entries))

	for i := range entries {
		require.NoError(t, f.fakeLogStore.save(&entries[i]))
		ids[i] = entries[i].ID
	}

	return ids
}

// failure is the error a scripted failure answers.
func (f *fakeLogDatabase) failure(op string) error {
	return &valobj.ErrPlatform{Op: op, Detail: "scripted"}
}

func (f *fakeLogDatabase) NewTransactionAdapter(context.Context) (ports.DatabaseTx, error) {
	f.begins++

	return &fakeLogTx{db: f, store: f.clone()}, nil
}

func (f *fakeLogDatabase) Entries(context.Context) ([]entity.Entry, error) {
	f.reads++

	if f.failReads {
		return nil, f.failure("read entries")
	}

	return f.list(), nil
}

func (f *fakeLogDatabase) SaveEntry(_ context.Context, e *entity.Entry) error {
	if f.failSaves > 0 {
		f.failSaves--

		return f.failure("save entry")
	}

	f.saves++

	return f.fakeLogStore.save(e)
}

func (f *fakeLogDatabase) DeleteEntry(_ context.Context, id int64) error {
	f.deletes++

	return f.remove(id)
}

func (f *fakeLogDatabase) Aliases(context.Context) (map[string]string, error) {
	if f.failReads {
		return nil, f.failure("read aliases")
	}

	return f.aliasesCopy(), nil
}

func (f *fakeLogDatabase) SetAlias(_ context.Context, name, shown string) error {
	f.aliases[name] = shown

	return nil
}

func (f *fakeLogDatabase) GetSetting(_ context.Context, key string) (string, error) {
	value, ok := f.kv[key]
	if !ok {
		return "", &valobj.ErrNoSetting{Key: key}
	}

	return value, nil
}

func (f *fakeLogDatabase) SetSetting(_ context.Context, key, value string) error {
	f.kv[key] = value

	return nil
}

func (f *fakeLogDatabase) Backup(context.Context) error {
	if f.failBackup {
		return f.failure("backup")
	}

	var exp int64

	for i := range f.rows {
		exp += f.rows[i].Exp
	}

	f.backups++
	f.backupExp = append(f.backupExp, exp)

	return nil
}

func (f *fakeLogDatabase) Close() error {
	return nil
}

// fakeLogTx is one transaction of a fakeLogDatabase: it works on its own
// copy of the log, which becomes the log on Commit and is dropped on
// Rollback.
type fakeLogTx struct {
	db    *fakeLogDatabase
	store fakeLogStore
	done  bool
}

func (x *fakeLogTx) Entries(context.Context) ([]entity.Entry, error) {
	if x.db.failReads {
		return nil, x.db.failure("read entries")
	}

	return x.store.list(), nil
}

func (x *fakeLogTx) SaveEntry(_ context.Context, e *entity.Entry) error {
	if x.db.failSaves > 0 {
		x.db.failSaves--

		return x.db.failure("save entry")
	}

	return x.store.save(e)
}

func (x *fakeLogTx) DeleteEntry(_ context.Context, id int64) error {
	return x.store.remove(id)
}

func (x *fakeLogTx) Aliases(context.Context) (map[string]string, error) {
	if x.db.failReads {
		return nil, x.db.failure("read aliases")
	}

	return x.store.aliasesCopy(), nil
}

func (x *fakeLogTx) SetAlias(_ context.Context, name, shown string) error {
	x.store.aliases[name] = shown

	return nil
}

func (x *fakeLogTx) Commit(context.Context) error {
	if x.done {
		return &valobj.ErrUnsupported{Feature: "a second end to one transaction"}
	}

	x.done = true

	if x.db.failCommit {
		return x.db.failure("commit")
	}

	x.db.commits++
	x.db.fakeLogStore = x.store

	return nil
}

func (x *fakeLogTx) Rollback(context.Context) error {
	if x.done {
		return &valobj.ErrUnsupported{Feature: "a second end to one transaction"}
	}

	x.done = true
	x.db.rollbacks++

	if x.db.failRollback {
		return x.db.failure("rollback")
	}

	return nil
}

// logTestRun is a Journal over a fakeLogDatabase with a clock and the feed
// the session would hand it: farming on logTestA at level 27, alone, with
// the usual 15 seconds of gap.
type logTestRun struct {
	t   *testing.T
	j   *Journal
	db  *fakeLogDatabase
	now time.Time
	// feed is what every tick carries, but for the gain.
	feed valobj.LogFeed
	// mesos, when set, is the look at the mesos box the feed carries at
	// now.
	mesos func(now time.Time) valobj.LogMesos
	// stars, when set, is the throwing stars the feed carries at now.
	stars func(now time.Time) valobj.LogStars
	// errs is every error a Tick returned.
	errs []error
	// ids are the IDs of the lines logTestSeeded put in the log, in the
	// order given.
	ids []int64
}

func newLogTestRun(t *testing.T) *logTestRun {
	t.Helper()

	db := newFakeLogDatabase()

	return &logTestRun{
		t:    t,
		j:    NewJournal(DefaultRules(), db),
		db:   db,
		now:  logTestTime(),
		feed: valobj.LogFeed{Running: true, Map: logTestA, MapRead: logTestA, Level: 27, Party: 1, GapSeconds: 15},
	}
}

// tick hands the journal one look at the clock's time, with gain EXP
// counted, and moves the clock on by half a second. It is true when the
// look wrote a line.
func (r *logTestRun) tick(gain int64) bool {
	feed := r.feed
	feed.Gain = gain

	if r.mesos != nil {
		feed.Mesos = r.mesos(r.now)
	}

	if r.stars != nil {
		feed.Stars = r.stars(r.now)
	}

	version := r.j.State(r.now).Version

	if err := r.j.Tick(context.Background(), valobj.Snapshot{Log: feed}, r.now); err != nil {
		r.errs = append(r.errs, err)
	}

	wrote := r.j.State(r.now).Version != version
	r.now = r.now.Add(500 * time.Millisecond)

	return wrote
}

// farm is 100 EXP every three seconds for seconds, a look every half
// second. It returns how many seconds into it each line was written.
func (r *logTestRun) farm(seconds float64) []int {
	return r.farmWithBreak(seconds, -1, 0)
}

// farmWithBreak is farm with no EXP coming in from breakAt seconds into it,
// for pause seconds. As from the session, a look counts a gain only while
// it runs and is logged.
func (r *logTestRun) farmWithBreak(seconds, breakAt, pause float64) []int {
	start, next := r.now, r.now
	end := start.Add(logTestSeconds(seconds))

	var logged []int

	for r.now.Before(end) {
		since := r.now.Sub(start).Seconds()

		var gain int64

		if !r.now.Before(next) {
			paused := breakAt >= 0 && since >= breakAt && since < breakAt+pause
			if !paused && r.feed.Running && !r.feed.Skip {
				gain = 100
			}

			next = r.now.Add(3 * time.Second)
		}

		if r.tick(gain) {
			logged = append(logged, int(math.Round(since)))
		}
	}

	return logged
}

// idle is seconds of looks that count no EXP.
func (r *logTestRun) idle(seconds float64) {
	end := r.now.Add(logTestSeconds(seconds))

	for r.now.Before(end) {
		r.tick(0)
	}
}

// on puts the run on another map, as the log names it and as it was read.
func (r *logTestRun) on(name, read string) {
	r.feed.Map, r.feed.MapRead = name, read
}

// entries is the log, the line added first first.
func (r *logTestRun) entries() []entity.Entry {
	out := make([]entity.Entry, len(r.db.rows))

	for i := range r.db.rows {
		out[i] = r.db.copyOf(&r.db.rows[i])
	}

	return out
}

func TestJournalIsThePort(t *testing.T) {
	var journal ports.Journal = NewJournal(DefaultRules(), newFakeLogDatabase())

	assert.NotNil(t, journal)
	assert.Equal(t, valobj.LogState{}, journal.State(logTestTime()))
}

// "Logs after 5 min of non-stop EXP,
// then updates at 10 min", and "EXP/hr is right (120,000)".
func TestJournalLogsAfterFiveMinutesAndAddsToTheLine(t *testing.T) {
	r := newLogTestRun(t)
	r.feed.Job = "Bandit"
	r.on(logTestB, logTestBRead)

	assert.Equal(t, []int{300}, r.farm(310))

	entries := r.entries()
	require.Len(t, entries, 1)

	first := entries[0]
	assert.Equal(t, entity.Entry{
		ID:      first.ID,
		Date:    logTestDay,
		Map:     logTestB,
		MapRead: logTestBRead,
		Level:   27,
		Job:     "Bandit",
		Party:   1,
		// The gain that starts the clock is not counted: 100 gains.
		Exp:     10000,
		Seconds: 300,
		Updated: logTestTime().Add(300 * time.Second),
	}, first)
	assert.NotZero(t, first.ID)

	assert.Equal(t, []int{290}, r.farm(350))

	entries = r.entries()
	require.Len(t, entries, 1, "the same day, map, level, class and party: one line")

	line := entries[0]
	assert.Equal(t, first.ID, line.ID)
	assert.Equal(t, int64(20000), line.Exp)
	assert.InDelta(t, 600.0, line.Seconds, 0)
	assert.Equal(t, logTestTime().Add(600*time.Second), line.Updated)
	assert.Equal(t, logTestBRead, line.MapRead)
	assert.InDelta(t, 120000.0, float64(line.Exp)/line.Seconds*3600, 2000)

	assert.Equal(t, 2, r.db.saves)
	assert.Zero(t, r.db.begins, "a stretch is one write, no transaction")
	assert.Empty(t, r.errs)
	assert.Equal(t, uint64(2), r.j.State(r.now).Version)
}

// "A 20 s break restarts the 5-minute
// clock", "a 10 s break doesn't".
func TestJournalABreakRestartsTheClock(t *testing.T) {
	r := newLogTestRun(t)

	logged := r.farmWithBreak(540, 180, 20)

	require.Len(t, logged, 1)
	assert.GreaterOrEqual(t, logged[0], 495)
	assert.LessOrEqual(t, logged[0], 505)

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.InDelta(t, 300.0, entries[0].Seconds, 0, "only the stretch after the break")
	assert.Equal(t, int64(10000), entries[0].Exp)

	r = newLogTestRun(t)

	logged = r.farmWithBreak(330, 100, 10)

	require.Len(t, logged, 1)
	assert.GreaterOrEqual(t, logged[0], 300)
	assert.LessOrEqual(t, logged[0], 301)

	entries = r.entries()
	require.Len(t, entries, 1)
	assert.InDelta(t, 300.0, entries[0].Seconds, 0, "the break is part of the stretch")
	// 100 gains but for the three the break took.
	assert.Equal(t, int64(9700), entries[0].Exp)
}

// A stretch that ends in no EXP is thrown away, not logged: a stretch
// starts with an EXP gain and is thrown away if no EXP comes in for the
// gap's seconds.
func TestJournalIdleStretchIsDiscarded(t *testing.T) {
	r := newLogTestRun(t)

	assert.Empty(t, r.farm(200))
	assert.True(t, r.j.State(r.now).Open)

	// The last gain was at 198 seconds. Fifteen seconds without EXP are
	// not yet more than the gap.
	r.idle(13)
	assert.True(t, r.j.State(r.now.Add(-500*time.Millisecond)).Open)

	r.idle(1)
	assert.False(t, r.j.State(r.now).Open, "no EXP for more than 15 seconds")
	assert.Empty(t, r.entries())

	// Nothing of it is left to write when msct stops either.
	require.NoError(t, r.j.Flush(context.Background(), r.now))
	assert.Empty(t, r.entries())
	assert.Zero(t, r.j.State(r.now).Version)

	// The next gain starts a stretch of its own.
	assert.Equal(t, []int{300}, r.farm(310))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(10000), entries[0].Exp, "nothing of the stretch thrown away")
	assert.InDelta(t, 300.0, entries[0].Seconds, 0)
	assert.Empty(t, r.errs)
}

// A stretch that comes due with nothing gained is not a line: its clock
// starts again ("nothing gained after all"), and no log line or run is ever
// made of EXP lost.
func TestJournalNeverLogsAStretchWithoutExp(t *testing.T) {
	r := newLogTestRun(t)
	r.feed.GapSeconds = 600

	// One gain starts the clock, and is not counted; then nothing.
	r.tick(100)
	r.idle(300)

	state := r.j.State(r.now)
	assert.True(t, state.Open)
	assert.Zero(t, state.Version)
	assert.Empty(t, r.entries())
	// The clock started again at the five-minute mark, half a second ago.
	assert.Equal(t, 299500*time.Millisecond, state.Left)

	// A misread took back more than was gained.
	ctx := context.Background()
	db := newFakeLogDatabase()
	j := NewJournal(DefaultRules(), db)
	feed := valobj.LogFeed{Running: true, Map: logTestA, MapRead: logTestA, Level: 27, Party: 1, GapSeconds: 15}
	at := func(second int) time.Time { return logTestTime().Add(time.Duration(second) * time.Second) }

	feed.Gain = 100
	require.NoError(t, j.Tick(ctx, valobj.Snapshot{Log: feed}, at(0)))

	feed.Gain = -2000
	require.NoError(t, j.Tick(ctx, valobj.Snapshot{Log: feed}, at(1)))

	for second := 2; second < 1000; second++ {
		feed.Gain = 0
		if second%3 == 0 {
			feed.Gain = 1
		}

		require.NoError(t, j.Tick(ctx, valobj.Snapshot{Log: feed}, at(second)))
	}

	require.Len(t, db.rows, 1)
	assert.Equal(t, int64(200), db.rows[0].Exp, "the five-minute blocks after the loss")
	assert.InDelta(t, 600.0, db.rows[0].Seconds, 0)
}

// A change of party size or of map starts the clock over; a new level and
// another class get lines of their own.
func TestJournalSplitsByMapLevelClassAndParty(t *testing.T) {
	t.Run("changing party size restarts the clock", func(t *testing.T) {
		r := newLogTestRun(t)

		assert.Empty(t, r.farm(200))

		r.feed.Party = 4

		logged := r.farm(400)

		require.Len(t, logged, 1)
		assert.GreaterOrEqual(t, logged[0], 300)
		assert.LessOrEqual(t, logged[0], 305)

		entries := r.entries()
		require.Len(t, entries, 1)
		assert.Equal(t, 4, entries[0].Party)
		assert.Equal(t, int64(10000), entries[0].Exp, "nothing from before the change")
		assert.InDelta(t, 300.0, entries[0].Seconds, 0)
	})

	t.Run("each party size has its own line", func(t *testing.T) {
		r := newLogTestRun(t)

		r.farm(310)
		r.feed.Party = 4
		r.farm(310)

		entries := r.entries()
		require.Len(t, entries, 2)
		assert.Equal(t, 1, entries[0].Party)
		assert.Equal(t, 4, entries[1].Party)
		assert.Equal(t, int64(10000), entries[0].Exp)
		assert.Equal(t, int64(10000), entries[1].Exp)
	})

	t.Run("changing maps restarts the clock", func(t *testing.T) {
		r := newLogTestRun(t)

		assert.Empty(t, r.farm(200))

		r.on(logTestB, logTestB)

		logged := r.farm(400)

		require.Len(t, logged, 1)
		assert.GreaterOrEqual(t, logged[0], 300)
		assert.LessOrEqual(t, logged[0], 305)

		entries := r.entries()
		require.Len(t, entries, 1)
		assert.Equal(t, logTestB, entries[0].Map)
		assert.Equal(t, int64(10000), entries[0].Exp)
		assert.InDelta(t, 300.0, entries[0].Seconds, 0)
	})

	t.Run("each map has its own line", func(t *testing.T) {
		r := newLogTestRun(t)

		r.farm(310)
		r.on(logTestB, logTestBRead)
		r.farm(310)

		entries := r.entries()
		require.Len(t, entries, 2)
		assert.Equal(t, logTestA, entries[0].Map)
		assert.Equal(t, logTestA, entries[0].MapRead)
		assert.Equal(t, logTestB, entries[1].Map)
		assert.Equal(t, logTestBRead, entries[1].MapRead)
		assert.Equal(t, int64(10000), entries[0].Exp)
		assert.Equal(t, int64(10000), entries[1].Exp)
	})

	t.Run("a new level gets its own line", func(t *testing.T) {
		r := newLogTestRun(t)

		r.farm(310)
		r.now = r.now.Add(60 * time.Second)
		r.feed.Level = 28
		r.farm(310)

		entries := r.entries()
		require.Len(t, entries, 2)
		assert.Equal(t, 27, entries[0].Level)
		assert.Equal(t, 28, entries[1].Level)
		assert.Equal(t, int64(10000), entries[0].Exp, "the old level's line is left alone")
	})

	t.Run("a different class gets its own line", func(t *testing.T) {
		r := newLogTestRun(t)
		r.feed.Job = "Bandit"

		r.farm(310)
		r.now = r.now.Add(60 * time.Second)
		r.feed.Job = "Hunter"
		r.farm(310)

		entries := r.entries()
		require.Len(t, entries, 2)
		assert.Equal(t, "Bandit", entries[0].Job)
		assert.Equal(t, "Hunter", entries[1].Job)
	})

	t.Run("another day gets its own line", func(t *testing.T) {
		r := newLogTestRun(t)

		r.farm(310)
		r.j.ResetClock()
		r.now = logTestTime().Add(24 * time.Hour)
		r.farm(310)

		entries := r.entries()
		require.Len(t, entries, 2)
		assert.Equal(t, logTestDay, entries[0].Date)
		assert.Equal(t, "2026-03-15", entries[1].Date)
	})
}

// A pause drops the stretch going on: "a pause restarts the run" (the app
// resets the log's clock at Start, Pause, Reset and "Log this run").
func TestJournalResetClockDropsTheStretch(t *testing.T) {
	r := newLogTestRun(t)

	assert.Empty(t, r.farm(290))

	r.j.ResetClock()
	assert.Equal(t, valobj.LogState{}, r.j.State(r.now))

	logged := r.farm(310)

	// The first gain starts the clock again.
	assert.Equal(t, []int{300}, logged)

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(10000), entries[0].Exp)
}

// "No Reset: one log line covers both maps", and without it "maps changed
// every 2 minutes log nothing".
func TestJournalNoResetJoinsTheMaps(t *testing.T) {
	// cross farms on A and B in turn, two minutes each, EXP never
	// stopping.
	cross := func(r *logTestRun, seconds float64) []int {
		var logged []int

		start := r.now
		end := start.Add(logTestSeconds(seconds))

		for i := 0; r.now.Before(end); i++ {
			if i%2 == 0 {
				r.on(logTestA, logTestA)
			} else {
				r.on(logTestB, logTestBRead)
			}

			from := int(math.Round(r.now.Sub(start).Seconds()))
			got := r.farm(math.Min(120, end.Sub(r.now).Seconds()))

			for k := range got {
				logged = append(logged, from+got[k])
			}
		}

		return logged
	}

	r := newLogTestRun(t)

	assert.Empty(t, cross(r, 700))
	assert.Empty(t, r.entries())

	r = newLogTestRun(t)
	r.feed.NoReset = true

	assert.Equal(t, []int{300, 600, 900}, cross(r, 1000))

	entries := r.entries()
	require.Len(t, entries, 1)

	// In order of the alphabet, so the same maps always make the same
	// line.
	assert.Equal(t, logTestB+"/"+logTestA, entries[0].Map)
	assert.Equal(t, logTestBRead+"/"+logTestA, entries[0].MapRead)
	assert.InDelta(t, 900.0, entries[0].Seconds, 0)
	assert.Positive(t, entries[0].Exp)

	// The stretch from 900 seconds on began on B and is on A now: both
	// again. The one after it sees only A, and is A's own line.
	r.on(logTestA, logTestA)
	assert.Equal(t, []int{200, 500}, r.farm(510))

	entries = r.entries()
	require.Len(t, entries, 2)
	assert.InDelta(t, 1200.0, entries[0].Seconds, 0)
	assert.Equal(t, logTestA, entries[1].Map)
	assert.Equal(t, logTestA, entries[1].MapRead)
	assert.InDelta(t, 300.0, entries[1].Seconds, 0)

	// "a 'Map A/Map B' line is never taken as the name of the map you're
	// on", however alike it reads.
	ctx := context.Background()
	assert.Equal(t, logTestA, r.j.Canonical(ctx, logTestA, nil))
	assert.Equal(t, "Gravel Pass I/Mossy Holow II", r.j.Canonical(ctx, "Gravel Pass I/Mossy Holow II", nil))
}

// "a line over many maps keeps its map name within the log's 200
// characters"
func TestJournalMapsLabel(t *testing.T) {
	j := NewJournal(DefaultRules(), newFakeLogDatabase())

	assert.Equal(t, "Alder Row/Birch Lane/Cedar Walk", j.mapsLabel([]string{"Cedar Walk", "Alder Row", "Birch Lane"}))

	long := make([]string, 9)
	for i := range long {
		long[i] = "Some Very Long Map Name Number " + string(rune('0'+i)) + " In The Far Away Lands"
	}

	label := j.mapsLabel(long)

	assert.Len(t, label, 200)
	assert.True(t, strings.HasPrefix(label, long[0]))
	assert.True(t, strings.HasSuffix(label, "/..."))

	// The names handed in are left in their order.
	names := []string{"Cedar Walk", "Alder Row"}
	j.mapsLabel(names)
	assert.Equal(t, []string{"Cedar Walk", "Alder Row"}, names)
}

// "Log this run" switched off writes nothing, and switched on again starts
// a new stretch: nothing from before or during it is logged.
func TestJournalLogThisRunOffWritesNothing(t *testing.T) {
	r := newLogTestRun(t)

	assert.Empty(t, r.farm(200))

	// Switched off: the Watch drops the stretch, and the feed says Skip.
	r.j.ResetClock()
	r.feed.Skip = true

	assert.Empty(t, r.farm(400))
	assert.Empty(t, r.entries())
	assert.False(t, r.j.State(r.now).Open)

	// Switched on again.
	r.j.ResetClock()
	r.feed.Skip = false

	assert.Equal(t, []int{300}, r.farm(310))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(10000), entries[0].Exp, "only the stretch since it was switched on")
	assert.InDelta(t, 300.0, entries[0].Seconds, 0)

	// The journal's own guard: a stretch that comes due while the feed
	// says Skip is not written, whatever it holds.
	r = newLogTestRun(t)

	assert.Empty(t, r.farm(295))

	r.feed.Skip = true
	r.idle(10)

	assert.Empty(t, r.entries())
}

// msct's own: the stretch going on is written when msct stops, when it has
// EXP and is at least Rules.Journal.FlushMinSeconds long. It ends at its
// last gain.
func TestJournalFlushWritesTheOpenStretch(t *testing.T) {
	ctx := context.Background()

	r := newLogTestRun(t)
	r.feed.Job = "Bandit"

	assert.Empty(t, r.farm(200))

	// A few seconds of waiting after the last gain, at 198 seconds.
	r.idle(5)

	require.NoError(t, r.j.Flush(ctx, r.now))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, entity.Entry{
		ID:      entries[0].ID,
		Date:    logTestDay,
		Map:     logTestA,
		MapRead: logTestA,
		Level:   27,
		Job:     "Bandit",
		Party:   1,
		Exp:     6600,
		Seconds: 198,
		Updated: logTestTime().Add(198 * time.Second),
	}, entries[0])

	state := r.j.State(r.now)
	assert.False(t, state.Open, "nothing is left open")
	assert.Equal(t, uint64(1), state.Version)

	// Flushed once: a second stop writes nothing more.
	require.NoError(t, r.j.Flush(ctx, r.now))
	assert.Len(t, r.entries(), 1)
	assert.Equal(t, 1, r.db.saves)

	// It adds to the day's line like any other stretch.
	assert.Empty(t, r.farm(100))
	require.NoError(t, r.j.Flush(ctx, r.now))

	entries = r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(6600+3300), entries[0].Exp)
	assert.InDelta(t, 198.0+99.0, entries[0].Seconds, 0)
}

func TestJournalFlushDropsWhatSaysNothing(t *testing.T) {
	ctx := context.Background()

	t.Run("nothing open", func(t *testing.T) {
		r := newLogTestRun(t)

		require.NoError(t, r.j.Flush(ctx, r.now))
		assert.Empty(t, r.entries())
		assert.Zero(t, r.db.reads, "the database is not even asked")
	})

	t.Run("shorter than FlushMinSeconds", func(t *testing.T) {
		r := newLogTestRun(t)

		// Gains at 0 to 57 seconds: a stretch of 57.
		r.farm(59)
		require.NoError(t, r.j.Flush(ctx, r.now))
		assert.Empty(t, r.entries())

		// Gains at 0 to 60 seconds: long enough.
		r = newLogTestRun(t)
		r.farm(61)
		require.NoError(t, r.j.Flush(ctx, r.now))

		entries := r.entries()
		require.Len(t, entries, 1)
		assert.InDelta(t, 60.0, entries[0].Seconds, 0)
		assert.Equal(t, int64(2000), entries[0].Exp)
		assert.InDelta(t, 60.0, DefaultRules().Journal.FlushMinSeconds, 0)
	})

	t.Run("no EXP in it", func(t *testing.T) {
		r := newLogTestRun(t)
		r.feed.GapSeconds = 600

		r.tick(100)
		r.idle(200)

		require.NoError(t, r.j.Flush(ctx, r.now))
		assert.Empty(t, r.entries())
	})

	t.Run("not logged, in a town, or the map's name out of sight", func(t *testing.T) {
		feeds := []func(feed *valobj.LogFeed){
			func(feed *valobj.LogFeed) { feed.Skip = true },
			func(feed *valobj.LogFeed) { feed.Town = true },
			func(feed *valobj.LogFeed) { feed.Hidden = true },
		}

		for i := range feeds {
			r := newLogTestRun(t)

			r.farm(200)
			feeds[i](&r.feed)
			r.tick(0)

			require.NoError(t, r.j.Flush(ctx, r.now))
			assert.Empty(t, r.entries())
		}
	})
}

// "The minimap's name is hidden: nothing is saved under a map name that
// may be stale".
func TestJournalHiddenMapIsNotLogged(t *testing.T) {
	// "a stretch that comes due while the name is hidden isn't saved under
	// the old map"
	r := newLogTestRun(t)

	assert.Empty(t, r.farm(290))

	r.feed.Hidden = true
	assert.Empty(t, r.farm(50), "the five-minute mark falls inside the hidden stretch")

	// The name is back: a different map.
	r.feed.Hidden = false
	r.on(logTestB, logTestB)
	assert.Empty(t, r.farm(10))

	assert.Empty(t, r.entries())
	assert.True(t, r.j.started)
	assert.Equal(t, logTestB, r.j.blockMap)

	// "...on the same map it is saved once the name is back, and the
	// hidden time counts"
	r = newLogTestRun(t)

	assert.Empty(t, r.farm(290))

	r.feed.Hidden = true
	assert.Empty(t, r.farm(50))

	r.feed.Hidden = false
	assert.Equal(t, []int{0}, r.farm(10))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.InDelta(t, 340.0, entries[0].Seconds, 0)
	assert.Equal(t, logTestA, entries[0].Map)
}

// In a town nothing is logged: the stretch is not timed
// there, however long the stay.
func TestJournalTownIsNotLogged(t *testing.T) {
	// Started in a town, with EXP coming in there (a quest): no line.
	r := newLogTestRun(t)
	r.feed.Town = true
	r.on("Stonebridge", "Stonebridge")

	assert.Empty(t, r.farm(400))
	assert.Empty(t, r.entries())
	assert.Zero(t, r.db.saves)

	// A trip to town in the middle of a stretch: the session waits there
	// (it left the map), the five-minute mark passes and nothing is
	// written. Back on the map the gain that carries on is not counted,
	// and the stretch is long over (no EXP for more than the gap): the
	// next gain starts one of its own.
	r = newLogTestRun(t)

	assert.Empty(t, r.farm(200))

	r.feed.Town, r.feed.Running = true, false
	r.on("Stonebridge", "Stonebridge")
	r.idle(150)

	assert.Empty(t, r.entries())

	r.feed.Town, r.feed.Running = false, true
	r.on(logTestA, logTestA)
	r.tick(0)

	assert.False(t, r.j.State(r.now).Open)
	assert.Equal(t, []int{300}, r.farm(310))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, logTestA, entries[0].Map)
	assert.Equal(t, int64(10000), entries[0].Exp, "nothing from before the trip")
	assert.InDelta(t, 300.0, entries[0].Seconds, 0)
}

// While no map name was read a stretch is filed under UnknownMap.
func TestJournalUnknownMap(t *testing.T) {
	r := newLogTestRun(t)
	r.on("", "")

	assert.Equal(t, []int{300}, r.farm(310))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, "Unknown map", entries[0].Map)
	assert.Equal(t, "Unknown map", entries[0].MapRead)
	assert.Equal(t, UnknownMap, entries[0].Map)
}

// "...and the 5-minute log lines say they are estimates": a stretch with
// EXP estimated from a percentage alone marks its line, for good.
func TestJournalEstimatedStretchMarksTheLine(t *testing.T) {
	r := newLogTestRun(t)

	r.farm(310)
	require.Len(t, r.entries(), 1)
	assert.False(t, r.entries()[0].Estimated)

	// Part of the next stretch is estimated.
	r.farm(100)
	r.feed.Estimated = true
	r.farm(10)
	r.feed.Estimated = false
	r.farm(190)

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.True(t, entries[0].Estimated)
	assert.InDelta(t, 600.0, entries[0].Seconds, 0)

	// A stretch read from the number, added to it, does not take the mark
	// off.
	r.farm(300)

	entries = r.entries()
	require.Len(t, entries, 1)
	assert.InDelta(t, 900.0, entries[0].Seconds, 0)
	assert.True(t, entries[0].Estimated)

	// The mark belongs to the stretch that had it: the next map's line
	// has none.
	r.on(logTestB, logTestB)
	r.farm(310)

	entries = r.entries()
	require.Len(t, entries, 2)
	assert.False(t, entries[1].Estimated)
}

// "Mesos in the log from sparse
// looks: the log gets every look, however old, and takes the mesos gained
// between the first and the last look of each stretch".
func TestJournalMesosOfAStretch(t *testing.T) {
	// sparse is the inventory looked at twice, then closed: nothing
	// before the first look, then first until the last one is taken.
	sparse := func(firstAt, lastAt float64) func(now time.Time) valobj.LogMesos {
		return func(now time.Time) valobj.LogMesos {
			since := now.Sub(logTestTime()).Seconds()

			switch {
			case since < firstAt:
				return valobj.LogMesos{}
			case since < lastAt:
				return valobj.LogMesos{Known: true, Gained: 0, SeenAt: logTestTime().Add(logTestSeconds(firstAt))}
			default:
				return valobj.LogMesos{Known: true, Gained: 5000, SeenAt: logTestTime().Add(logTestSeconds(lastAt))}
			}
		}
	}

	// "a log stretch with two looks minutes apart has the mesos between
	// them"
	r := newLogTestRun(t)
	r.mesos = sparse(1, 200)

	assert.Equal(t, []int{300}, r.farm(302))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(5000), entries[0].Mesos)
	assert.InDelta(t, 199.0, entries[0].MesosSeconds, 0)

	// "...the same as before when the last look is recent"
	r = newLogTestRun(t)
	r.mesos = sparse(1, 290)
	r.farm(302)

	entries = r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(5000), entries[0].Mesos)
	assert.InDelta(t, 289.0, entries[0].MesosSeconds, 0)

	// "...and no look at all is no mesos"
	r = newLogTestRun(t)
	r.farm(302)

	entries = r.entries()
	require.Len(t, entries, 1)
	assert.Zero(t, entries[0].Mesos)
	assert.Zero(t, entries[0].MesosSeconds)

	// A look from long before the stretch is not where its mesos start:
	// only one taken no more than MesoStartSeconds before it began.
	r = newLogTestRun(t)
	r.mesos = func(now time.Time) valobj.LogMesos {
		if now.Sub(logTestTime()).Seconds() < 200 {
			return valobj.LogMesos{Known: true, Gained: 1000, SeenAt: logTestTime().Add(-3 * time.Second)}
		}

		return valobj.LogMesos{Known: true, Gained: 6000, SeenAt: logTestTime().Add(200 * time.Second)}
	}
	r.farm(302)

	entries = r.entries()
	require.Len(t, entries, 1)
	assert.Zero(t, entries[0].Mesos, "one look inside the stretch is no time to count over")
	assert.Zero(t, entries[0].MesosSeconds)

	r = newLogTestRun(t)
	r.mesos = func(now time.Time) valobj.LogMesos {
		if now.Sub(logTestTime()).Seconds() < 200 {
			return valobj.LogMesos{Known: true, Gained: 1000, SeenAt: logTestTime().Add(-2 * time.Second)}
		}

		return valobj.LogMesos{Known: true, Gained: 6000, SeenAt: logTestTime().Add(200 * time.Second)}
	}
	r.farm(302)

	entries = r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(5000), entries[0].Mesos)
	assert.InDelta(t, 202.0, entries[0].MesosSeconds, 0)
}

// The look that ends a stretch starts the next one's mesos, however old,
// within one unbroken run, and the mesos of the stretches add up in the
// line: a run's stretches hold exactly what was counted between its first
// look and its last.
func TestJournalMesosCarryFromStretchToStretch(t *testing.T) {
	// The inventory open all along: ten mesos a second.
	steady := func(now time.Time) valobj.LogMesos {
		since := now.Sub(logTestTime()).Seconds()

		return valobj.LogMesos{Known: true, Gained: int64(since * 10), SeenAt: now}
	}

	r := newLogTestRun(t)
	r.mesos = steady

	assert.Equal(t, []int{300, 600}, r.farm(610))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(6000), entries[0].Mesos)
	assert.InDelta(t, 600.0, entries[0].MesosSeconds, 0)

	// The inventory closed 20 seconds before the first stretch ended:
	// that look still starts the second one's mesos, so what was earned
	// while it was closed lands in the second stretch.
	r = newLogTestRun(t)
	r.mesos = func(now time.Time) valobj.LogMesos {
		since := now.Sub(logTestTime()).Seconds()

		switch {
		case since < 280:
			return steady(now)
		case since < 400:
			return steady(logTestTime().Add(280 * time.Second))
		default:
			return steady(now)
		}
	}

	assert.Equal(t, []int{300, 600}, r.farm(610))

	entries = r.entries()
	require.Len(t, entries, 1)
	// 0 to 280 seconds, and 280 to 600.
	assert.Equal(t, int64(2800+3200), entries[0].Mesos)
	assert.InDelta(t, 280.0+320.0, entries[0].MesosSeconds, 0)
}

// A stretch with no new look at the mesos box writes no mesos, and what was
// earned in it lands in the next stretch that has a look: the line holds
// all of it from the first look to the last.
func TestJournalMesosOfAStretchWithoutALook(t *testing.T) {
	// The inventory read at 1 s, at 100 s and at 700 s only: ten mesos a
	// second.
	r := newLogTestRun(t)
	r.mesos = func(now time.Time) valobj.LogMesos {
		since := now.Sub(logTestTime()).Seconds()

		at := 700.0

		switch {
		case since < 1:
			return valobj.LogMesos{}
		case since < 100:
			at = 1
		case since < 700:
			at = 100
		}

		return valobj.LogMesos{Known: true, Gained: int64(at * 10), SeenAt: logTestTime().Add(logTestSeconds(at))}
	}

	assert.Equal(t, []int{300}, r.farm(302))

	entries := r.entries()
	require.Len(t, entries, 1)
	// 1 to 100 seconds.
	assert.Equal(t, int64(990), entries[0].Mesos)
	assert.InDelta(t, 99.0, entries[0].MesosSeconds, 0)

	assert.Equal(t, []int{298}, r.farm(300))

	entries = r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(990), entries[0].Mesos, "no look in the second stretch: nothing written for it")
	assert.InDelta(t, 99.0, entries[0].MesosSeconds, 0)

	assert.Equal(t, []int{298}, r.farm(308))

	entries = r.entries()
	require.Len(t, entries, 1)
	// 100 to 700 seconds, in the third stretch: 1 to 700 in all.
	assert.Equal(t, int64(7000-10), entries[0].Mesos)
	assert.InDelta(t, 699.0, entries[0].MesosSeconds, 0)
}

// The look carried from one stretch to the next does not cross a ResetClock:
// on a new map, the line starts at its own first look.
func TestJournalMesosCarryStopsAtAMapChange(t *testing.T) {
	// Ten mesos a second, the inventory closed from 280 s to 500 s.
	r := newLogTestRun(t)
	r.mesos = func(now time.Time) valobj.LogMesos {
		since := now.Sub(logTestTime()).Seconds()
		if since >= 280 && since < 500 {
			since = 280
		}

		return valobj.LogMesos{Known: true, Gained: int64(since * 10), SeenAt: logTestTime().Add(logTestSeconds(since))}
	}

	assert.Equal(t, []int{300}, r.farm(400))

	// On to another map at 400 s: its clock starts at the next gain, 403 s.
	r.on(logTestB, logTestB)
	assert.Equal(t, []int{303}, r.farm(310))

	entries := r.entries()
	require.Len(t, entries, 2)
	assert.Equal(t, logTestA, entries[0].Map)
	assert.Equal(t, int64(2800), entries[0].Mesos)
	assert.InDelta(t, 280.0, entries[0].MesosSeconds, 0)

	// From the look at 500 s to the one at 703 s: nothing from the 280 s
	// look on the other map.
	assert.Equal(t, logTestB, entries[1].Map)
	assert.Equal(t, int64(2030), entries[1].Mesos)
	assert.InDelta(t, 203.0, entries[1].MesosSeconds, 0)
}

// A look from before a run is never carried into it: after an EXP gap, a run
// whose first stretch had no look of its own does not start its second
// stretch's mesos at the look from before the gap.
func TestJournalMesosNotCarriedFromBeforeTheRun(t *testing.T) {
	// Ten mesos a second, the inventory closed from 100 s to 700 s.
	r := newLogTestRun(t)
	r.mesos = func(now time.Time) valobj.LogMesos {
		since := now.Sub(logTestTime()).Seconds()
		if since >= 100 && since < 700 {
			since = 100
		}

		return valobj.LogMesos{Known: true, Gained: int64(since * 10), SeenAt: logTestTime().Add(logTestSeconds(since))}
	}

	assert.Empty(t, r.farm(150))

	// No EXP for 20 s: the run is over.
	r.idle(20)
	require.False(t, r.j.started)

	// The next run starts at 170 s; its stretches are written at 470 s and
	// 770 s.
	assert.Equal(t, []int{300, 600}, r.farm(610))

	entries := r.entries()
	require.Len(t, entries, 1)
	// From the look at 700 s to the one at 770 s, not from the one at
	// 100 s.
	assert.Equal(t, int64(700), entries[0].Mesos)
	assert.InDelta(t, 70.0, entries[0].MesosSeconds, 0)
}

// This documents what happens, rather than asking for it: the inventory
// read at 10 s and 590 s only, with a level-up at 400 s. The stretch written
// at 300 s, on the old level's line, has no new look and writes no mesos;
// the next one, on the new level's line, has all of 10 s to 590 s, over more
// time than its potions were counted.
func TestJournalMesosCarriedOverALevelUp(t *testing.T) {
	r := newLogTestRun(t)
	r.feed.Potions = valobj.LogPotions{Counted: true}
	r.mesos = func(now time.Time) valobj.LogMesos {
		since := now.Sub(logTestTime()).Seconds()

		switch {
		case since < 10:
			return valobj.LogMesos{}
		case since < 590:
			return valobj.LogMesos{Known: true, Gained: 100, SeenAt: logTestTime().Add(10 * time.Second)}
		default:
			return valobj.LogMesos{Known: true, Gained: 5900, SeenAt: logTestTime().Add(590 * time.Second)}
		}
	}

	assert.Equal(t, []int{300}, r.farm(400))

	r.feed.Level = 28
	assert.Equal(t, []int{200}, r.farm(210))

	entries := r.entries()
	require.Len(t, entries, 2)

	assert.Equal(t, 27, entries[0].Level)
	assert.Zero(t, entries[0].Mesos)
	assert.Zero(t, entries[0].MesosSeconds)
	assert.InDelta(t, 300.0, entries[0].PotionSeconds, 0)

	assert.Equal(t, 28, entries[1].Level)
	assert.Equal(t, int64(5800), entries[1].Mesos)
	assert.InDelta(t, 580.0, entries[1].MesosSeconds, 0)
	assert.InDelta(t, 300.0, entries[1].PotionSeconds, 0)
}

// msct's own: a look from before the mesos tracker was reset says nothing
// about one after it, so it is not what a stretch's mesos start from.
func TestJournalMesosDoNotCrossAReset(t *testing.T) {
	r := newLogTestRun(t)
	r.mesos = func(now time.Time) valobj.LogMesos {
		since := now.Sub(logTestTime()).Seconds()

		if since < 100 {
			return valobj.LogMesos{Known: true, Gained: 90000 + int64(since*10), SeenAt: now, Epoch: 1}
		}

		// Reset at 100 seconds: the count starts over.
		return valobj.LogMesos{Known: true, Gained: int64((since - 100) * 10), SeenAt: now, Epoch: 2}
	}

	assert.Equal(t, []int{300}, r.farm(302))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(2000), entries[0].Mesos, "from the first look after the reset")
	assert.InDelta(t, 200.0, entries[0].MesosSeconds, 0)
}

// logTestSeeded is a journal over a log that holds these lines already.
func logTestSeeded(t *testing.T, entries ...entity.Entry) *logTestRun {
	t.Helper()

	r := newLogTestRun(t)
	r.ids = r.db.seed(t, entries...)

	return r
}

// logTestLine is a line of logTestDay for a map and a level, five minutes
// of 10,000 EXP and 3,000 mesos, written at now.
func logTestLine(name string, level int, written time.Time) entity.Entry {
	return entity.Entry{
		Date: logTestDay, Map: name, MapRead: name, Level: level, Party: 1,
		Exp: 10000, Seconds: 300, Mesos: 3000, MesosSeconds: 300, Updated: written,
	}
}

// "Renaming a map so two lines
// become one keeps both notes". The lines come from farming here, the
// second under a misread name; the rename and the joining are one
// transaction.
func TestJournalRenameMergesInOneTransaction(t *testing.T) {
	ctx := context.Background()

	r := newLogTestRun(t)
	r.mesos = func(now time.Time) valobj.LogMesos {
		return valobj.LogMesos{Known: true, Gained: int64(now.Sub(logTestTime()).Seconds() * 10), SeenAt: now}
	}

	r.on(logTestB, logTestB)
	r.farm(310)
	r.now = r.now.Add(60 * time.Second)
	// The same map, misread.
	r.on(logTestBRead, logTestBRead)
	r.farm(310)

	entries := r.entries()
	require.Len(t, entries, 2)

	good, misread := entries[0], entries[1]
	require.Equal(t, logTestB, good.Map)
	require.Equal(t, logTestBRead, misread.Map)
	require.Equal(t, int64(10000), misread.Exp)

	require.NoError(t, r.j.SetNote(ctx, good.ID, "Mobs drop etc", r.now))
	require.NoError(t, r.j.SetNote(ctx, misread.ID, "Crowded at night", r.now))

	version := r.j.State(r.now).Version
	saves, deletes := r.db.saves, r.db.deletes

	require.NoError(t, r.j.Rename(ctx, misread.ID, logTestB, r.now))

	assert.Equal(t, 1, r.db.begins)
	assert.Equal(t, 1, r.db.commits)
	assert.Zero(t, r.db.rollbacks)
	assert.Equal(t, saves, r.db.saves, "every write of it went through the transaction")
	assert.Equal(t, deletes, r.db.deletes)

	entries = r.entries()
	require.Len(t, entries, 1)

	line := entries[0]
	assert.Equal(t, good.ID, line.ID, "the line added first stays")
	assert.Equal(t, logTestB, line.Map)
	assert.Equal(t, logTestB, line.MapRead)
	assert.Equal(t, good.Exp+misread.Exp, line.Exp)
	assert.Equal(t, int64(20000), line.Exp)
	assert.InDelta(t, 600.0, line.Seconds, 0)
	assert.Equal(t, good.Mesos+misread.Mesos, line.Mesos)
	assert.Equal(t, int64(6000), line.Mesos)
	assert.InDelta(t, 600.0, line.MesosSeconds, 0)
	assert.Equal(t, misread.Updated, line.Updated, "written when the later of the two was")
	assert.Equal(t, "Mobs drop etc\n\nCrowded at night", line.Note)

	_, there := r.db.row(misread.ID)
	assert.False(t, there, "the other row is gone")

	// The old name is remembered for future reads of it.
	assert.Equal(t, map[string]string{logTestBRead: logTestB}, r.db.aliases)
	assert.Equal(t, logTestB, r.j.Canonical(ctx, logTestBRead, nil))
	assert.Equal(t, version+1, r.j.State(r.now).Version)
}

// A commit that fails changes nothing: not the lines, not the renames, not
// what the journal knows.
func TestJournalRenameFailedCommitChangesNothing(t *testing.T) {
	ctx := context.Background()
	written := logTestTime()

	a, b := logTestLine(logTestA, 27, written), logTestLine("Mossy Holow II", 27, written.Add(time.Hour))
	a.Note, b.Note = "First", "Second"

	r := logTestSeeded(t, a, b)
	ids := r.ids

	// The journal has read the log's names.
	require.Equal(t, "Mossy Holow II", r.j.Canonical(ctx, "Mossy Holow II", nil))

	before := r.entries()
	version := r.j.State(r.now).Version

	r.db.failCommit = true

	err := r.j.Rename(ctx, ids[1], logTestA, r.now)

	var failed *valobj.ErrPlatform

	require.ErrorAs(t, err, &failed)
	assert.Equal(t, "commit", failed.Op)

	assert.Equal(t, 1, r.db.begins)
	assert.Zero(t, r.db.commits)
	assert.Equal(t, before, r.entries())
	assert.Empty(t, r.db.aliases)
	assert.Equal(t, version, r.j.State(r.now).Version)
	assert.Equal(t, "Mossy Holow II", r.j.Canonical(ctx, "Mossy Holow II", nil))

	// A write inside the transaction that fails rolls it back.
	r.db.failCommit = false
	r.db.failSaves = 1

	err = r.j.Rename(ctx, ids[1], logTestA, r.now)

	require.ErrorAs(t, err, &failed)
	assert.Equal(t, "save entry", failed.Op)
	assert.Equal(t, 2, r.db.begins)
	assert.Zero(t, r.db.commits)
	assert.Equal(t, 1, r.db.rollbacks)
	assert.Equal(t, before, r.entries())
	assert.Empty(t, r.db.aliases)

	// A rollback that fails too comes back with the cause, for the caller
	// to log both.
	r.db.failSaves = 1
	r.db.failRollback = true

	err = r.j.Rename(ctx, ids[1], logTestA, r.now)

	var cleanup *valobj.ErrCleanup

	require.ErrorAs(t, err, &cleanup)
	require.ErrorAs(t, cleanup.Err, &failed)
	assert.Equal(t, "save entry", failed.Op)
	require.ErrorAs(t, cleanup.Cleanup, &failed)
	assert.Equal(t, "rollback", failed.Op)
	assert.Equal(t, 3, r.db.begins)
	assert.Zero(t, r.db.commits)
	assert.Equal(t, 2, r.db.rollbacks)
	assert.Equal(t, before, r.entries())

	r.db.failRollback = false

	// And when it works, it works.
	require.NoError(t, r.j.Rename(ctx, ids[1], logTestA, r.now))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, ids[0], entries[0].ID)
	assert.Equal(t, "First\n\nSecond", entries[0].Note)
	assert.Equal(t, int64(20000), entries[0].Exp)
	assert.Equal(t, written.Add(time.Hour), entries[0].Updated)
}

// A rename covers every line of the map and future reads of its name;
// renames that led to the old name lead to the new one.
func TestJournalRenameCoversEveryLineOfTheMap(t *testing.T) {
	ctx := context.Background()
	written := logTestTime()

	unread := logTestLine(logTestA, 28, written)
	unread.MapRead = ""

	other := logTestLine(logTestB, 27, written)
	other.Note = "Bring potions"

	r := logTestSeeded(t, logTestLine(logTestA, 27, written), unread, other)
	ids := r.ids

	// The name is tidied: blanks at the ends and runs of them go.
	require.NoError(t, r.j.Rename(ctx, ids[0], "  Fern \t Gully ", r.now))

	entries := r.entries()
	require.Len(t, entries, 3, "different levels stay different lines")
	assert.Equal(t, "Fern Gully", entries[0].Map)
	assert.Equal(t, logTestA, entries[0].MapRead)
	assert.Equal(t, "Fern Gully", entries[1].Map)
	assert.Equal(t, logTestA, entries[1].MapRead, "a line without a name as read gets the old one")
	assert.Equal(t, other, func() entity.Entry {
		e := entries[2]
		e.ID = 0

		return e
	}(), "another map's line is not touched")
	assert.Equal(t, map[string]string{logTestA: "Fern Gully"}, r.db.aliases)

	// The other map renamed to the same name: its line joins the one of
	// its level.
	require.NoError(t, r.j.Rename(ctx, ids[2], "Fern Gully", r.now))

	entries = r.entries()
	require.Len(t, entries, 2)
	assert.Equal(t, ids[0], entries[0].ID)
	assert.Equal(t, int64(20000), entries[0].Exp)
	assert.Equal(t, logTestA, entries[0].MapRead)
	assert.Equal(t, "Bring potions", entries[0].Note)
	assert.Equal(t, 28, entries[1].Level)
	assert.Equal(t, map[string]string{logTestA: "Fern Gully", logTestB: "Fern Gully"}, r.db.aliases)

	// Renamed once more: the names that led to the old one lead to the
	// new one.
	require.NoError(t, r.j.Rename(ctx, ids[1], "Fern Glade", r.now))

	entries = r.entries()
	require.Len(t, entries, 2)
	assert.Equal(t, "Fern Glade", entries[0].Map)
	assert.Equal(t, "Fern Glade", entries[1].Map)
	assert.Equal(t, logTestA, entries[0].MapRead, "the name as read stays on record")
	assert.Equal(t, map[string]string{logTestA: "Fern Glade", logTestB: "Fern Glade", "Fern Gully": "Fern Glade"}, r.db.aliases)

	assert.Equal(t, "Fern Glade", r.j.Canonical(ctx, logTestA, nil))
	assert.Equal(t, "Fern Glade", r.j.Canonical(ctx, logTestB, nil))
	assert.Equal(t, "Fern Glade", r.j.Canonical(ctx, "Fern Gully", nil))
	assert.Equal(t, 3, r.db.begins)
	assert.Equal(t, 3, r.db.commits)
}

// A line of "Unknown map" is renamed alone: the name stands for nothing,
// so no other line follows and nothing is remembered ("just this one").
func TestJournalRenameUnknownMapAlone(t *testing.T) {
	ctx := context.Background()
	written := logTestTime()

	r := logTestSeeded(t, logTestLine(UnknownMap, 27, written), logTestLine(UnknownMap, 28, written), logTestLine(logTestA, 27, written))
	ids := r.ids

	require.NoError(t, r.j.Rename(ctx, ids[1], logTestB, r.now))

	entries := r.entries()
	require.Len(t, entries, 3)
	assert.Equal(t, UnknownMap, entries[0].Map)
	assert.Equal(t, logTestB, entries[1].Map)
	assert.Equal(t, UnknownMap, entries[1].MapRead)
	assert.Equal(t, logTestA, entries[2].Map)
	assert.Empty(t, r.db.aliases)
	assert.Equal(t, UnknownMap, r.j.Canonical(ctx, UnknownMap, nil))

	// Renamed onto a map that has a line with its key: the two join.
	require.NoError(t, r.j.Rename(ctx, ids[0], logTestA, r.now))

	entries = r.entries()
	require.Len(t, entries, 2)
	assert.Equal(t, ids[0], entries[0].ID)
	assert.Equal(t, logTestA, entries[0].Map)
	assert.Equal(t, int64(20000), entries[0].Exp)
	assert.Empty(t, r.db.aliases)
}

func TestJournalRenameRefuses(t *testing.T) {
	ctx := context.Background()

	r := logTestSeeded(t, logTestLine(logTestA, 27, logTestTime()))
	ids := r.ids
	before := r.entries()

	// A name a map cannot have: nothing is even begun.
	bad := []string{"", "  \t ", "Fern/Gully", strings.Repeat("x", 201)}

	for i := range bad {
		var refused *valobj.ErrBadMapName

		require.ErrorAs(t, r.j.Rename(ctx, ids[0], bad[i], r.now), &refused, bad[i])
	}

	assert.Zero(t, r.db.begins)

	// An entry the log does not have: the transaction is rolled back.
	var missing *valobj.ErrNoEntry

	require.ErrorAs(t, r.j.Rename(ctx, 99, "Fern Gully", r.now), &missing)
	assert.Equal(t, int64(99), missing.ID)
	assert.Equal(t, 1, r.db.begins)
	assert.Equal(t, 1, r.db.rollbacks)
	assert.Zero(t, r.db.commits)

	assert.Equal(t, before, r.entries())
	assert.Empty(t, r.db.aliases)
	assert.Zero(t, r.j.State(r.now).Version)

	// The longest name there is room for is taken.
	require.NoError(t, r.j.Rename(ctx, ids[0], strings.Repeat("x", 200), r.now))
	assert.Len(t, r.entries()[0].Map, 200)
}

// The stretch going on is on the renamed map too: it carries on under the
// new name and adds to the renamed line.
func TestJournalRenameFollowsTheOpenStretch(t *testing.T) {
	ctx := context.Background()

	r := newLogTestRun(t)

	assert.Equal(t, []int{300}, r.farm(400))

	entries := r.entries()
	require.Len(t, entries, 1)

	require.NoError(t, r.j.Rename(ctx, entries[0].ID, "Fern Gully", r.now))

	// From now on the Watch hands the name over as the log has it.
	r.on(r.j.Canonical(ctx, logTestA, nil), logTestA)
	require.Equal(t, "Fern Gully", r.feed.Map)

	assert.Equal(t, []int{200}, r.farm(210))

	entries = r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, "Fern Gully", entries[0].Map)
	assert.Equal(t, logTestA, entries[0].MapRead)
	assert.Equal(t, int64(20000), entries[0].Exp)
	assert.InDelta(t, 600.0, entries[0].Seconds, 0)
}

// "A misread map name is matched to the known one", "Rocky Road I and II
// stay different maps".
func TestJournalCanonical(t *testing.T) {
	ctx := context.Background()
	written := logTestTime()

	r := logTestSeeded(t, logTestLine("Stonebridge", 27, written), logTestLine(logTestA, 27, written))

	assert.Equal(t, "Stonebridge", r.j.Canonical(ctx, "Stonebrldge", nil))
	assert.Equal(t, "Mossy Hollow I", r.j.Canonical(ctx, "Mossy Hollow I", nil), "another number is another map")
	assert.Equal(t, logTestA, r.j.Canonical(ctx, "Mossy Hallow II", nil))
	assert.Equal(t, "mossy hollow ii", r.j.Canonical(ctx, "mossy hollow ii", nil), "a numeral is told by its capitals: this name has none")
	assert.Equal(t, logTestA, r.j.Canonical(ctx, logTestA, nil))
	assert.Equal(t, logTestB, r.j.Canonical(ctx, logTestB, nil), "a name the log does not know stays as it is")
	assert.Equal(t, "Stone", r.j.Canonical(ctx, "Stone", nil), "too far from any")

	// The names in also count as known: the map the character was just
	// on. Empty ones are nobody's.
	assert.Equal(t, logTestBRead, r.j.Canonical(ctx, logTestBRead, nil))
	assert.Equal(t, logTestB, r.j.Canonical(ctx, logTestBRead, []string{"", logTestB}))
	assert.Empty(t, r.j.Canonical(ctx, "", []string{""}))

	// The log was read once for all of that.
	assert.Equal(t, 1, r.db.reads)

	// A line written from here on is known without reading the log again.
	r.on(logTestB, logTestB)
	r.farm(310)

	reads := r.db.reads
	assert.Equal(t, logTestB, r.j.Canonical(ctx, logTestBRead, nil))
	assert.Equal(t, reads, r.db.reads)

	// A rename is applied first, and a slight misread of the new name is
	// set right like any other.
	r.db.aliases["Old Quarry"] = "Sunken Quarry"
	fresh := NewJournal(DefaultRules(), r.db)

	assert.Equal(t, "Sunken Quarry", fresh.Canonical(ctx, "Old Quarry", nil))
	assert.Equal(t, "Sunken Quarry", fresh.Canonical(ctx, "Sunken Quary", nil))

	// While the log cannot be read the name comes back as it is; it is
	// read at the next try.
	r.db.failReads = true
	down := NewJournal(DefaultRules(), r.db)

	assert.Equal(t, "Stonebrldge", down.Canonical(ctx, "Stonebrldge", nil))
	assert.Equal(t, "Old Quarry", down.Canonical(ctx, "Old Quarry", nil))

	r.db.failReads = false
	assert.Equal(t, "Stonebridge", down.Canonical(ctx, "Stonebrldge", nil))
}

// Personal notes on log lines.
func TestJournalSetNote(t *testing.T) {
	ctx := context.Background()
	written := logTestTime()

	r := logTestSeeded(t, logTestLine(logTestA, 27, written), logTestLine(logTestB, 27, written))
	ids := r.ids
	later := written.Add(3 * time.Hour)

	// "the note is in the log file, tidied up"
	require.NoError(t, r.j.SetNote(ctx, ids[0], "  Great with a Priest.\r\nBring 200 pots \n", later))

	line, ok := r.db.row(ids[0])
	require.True(t, ok)
	assert.Equal(t, "Great with a Priest.\nBring 200 pots", line.Note)
	// "a note doesn't move the line in the log (it isn't an update to it)"
	assert.Equal(t, written, line.Updated)
	assert.Equal(t, int64(10000), line.Exp)
	assert.Equal(t, uint64(1), r.j.State(later).Version)
	assert.Equal(t, 1, r.db.saves)

	other, _ := r.db.row(ids[1])
	assert.Empty(t, other.Note, "only that line")

	// "writing the same note again changes nothing"
	require.NoError(t, r.j.SetNote(ctx, ids[0], "Great with a Priest.\nBring 200 pots\n", later))
	assert.Equal(t, uint64(1), r.j.State(later).Version)
	assert.Equal(t, 1, r.db.saves)

	// "more farming on that line keeps its note (and adds to the line)"
	r.now = written
	r.farm(310)

	line, _ = r.db.row(ids[0])
	assert.Equal(t, "Great with a Priest.\nBring 200 pots", line.Note)
	assert.Equal(t, int64(20000), line.Exp)

	// "an empty note takes it off"
	version := r.j.State(later).Version

	require.NoError(t, r.j.SetNote(ctx, ids[0], "  \n ", later))

	line, _ = r.db.row(ids[0])
	assert.Empty(t, line.Note)
	assert.Equal(t, version+1, r.j.State(later).Version)

	// "a note can't be longer than the limit", counted in characters.
	require.NoError(t, r.j.SetNote(ctx, ids[0], strings.Repeat("é", 9000), later))

	line, _ = r.db.row(ids[0])
	assert.Equal(t, strings.Repeat("é", 4000), line.Note)
	assert.Equal(t, 4000, DefaultRules().Journal.MaxNoteLength)

	// A line the log does not have.
	var missing *valobj.ErrNoEntry

	version = r.j.State(later).Version

	require.ErrorAs(t, r.j.SetNote(ctx, 99, "Nobody's", later), &missing)
	assert.Equal(t, int64(99), missing.ID)
	assert.Equal(t, version, r.j.State(later).Version)

	// A write that fails is the answer, and the note is not there.
	r.db.failSaves = 1

	var failed *valobj.ErrPlatform

	require.ErrorAs(t, r.j.SetNote(ctx, ids[1], "Lost", later), &failed)
	assert.Equal(t, version, r.j.State(later).Version)

	other, _ = r.db.row(ids[1])
	assert.Empty(t, other.Note)
}

// "control characters and lone surrogates are taken out of notes, new lines
// and tabs kept", and "a line's party sizes with different notes show each
// once; the same note shows once" for the two notes of a join.
func TestCleanNote(t *testing.T) {
	// "\xed\xa0\x80" is how a lone surrogate (U+D800) arrives in bytes.
	assert.Equal(t, "abcd\ne\tf", CleanNote("a\x00b\x07c\xed\xa0\x80d\r\ne\tf\x7f"))
	assert.Empty(t, CleanNote(""))
	assert.Empty(t, CleanNote(" \r\n\t "))
	assert.Equal(t, "one\ntwo\nthree", CleanNote("one\rtwo\r\nthree"))
	assert.Equal(t, "Bring 200 pots · “ok” ✎", CleanNote("  Bring 200 pots · “ok” ✎  "))

	assert.Equal(t, "A\n\nB", joinNotes("A", "B"))
	assert.Equal(t, "A", joinNotes("A", "A"))
	assert.Equal(t, "A", joinNotes("A", ""))
	assert.Equal(t, "B", joinNotes("", " B\r\n"))
	assert.Empty(t, joinNotes("", ""))
}

// "deleting a line deletes its note, and only its note"
func TestJournalDelete(t *testing.T) {
	ctx := context.Background()
	written := logTestTime()

	a, b := logTestLine(logTestA, 27, written), logTestLine(logTestB, 27, written)
	a.Note, b.Note = "Stays", "Goes"

	r := logTestSeeded(t, a, b)
	ids := r.ids

	// The journal knows the map's name from its line.
	require.Equal(t, logTestB, r.j.Canonical(ctx, logTestBRead, nil))

	require.NoError(t, r.j.Delete(ctx, ids[1], r.now))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, ids[0], entries[0].ID)
	assert.Equal(t, "Stays", entries[0].Note)
	assert.Equal(t, uint64(1), r.j.State(r.now).Version)
	assert.Equal(t, 1, r.db.deletes)

	// The deleted line's map is no longer a name of the log.
	assert.Equal(t, logTestBRead, r.j.Canonical(ctx, logTestBRead, nil))

	// What the database answers for a line it does not have is the
	// answer, and nothing changed.
	var missing *valobj.ErrNoEntry

	require.ErrorAs(t, r.j.Delete(ctx, ids[1], r.now), &missing)
	assert.Equal(t, ids[1], missing.ID)
	assert.Equal(t, uint64(1), r.j.State(r.now).Version)
	assert.Len(t, r.entries(), 1)
}

// msct's own: a write that fails loses nothing and stops nothing. The
// stretch is kept, the log's state says so, and it is written at the first
// look after Rules.Journal.RetrySeconds.
func TestJournalFailedWriteKeepsTheStretch(t *testing.T) {
	r := newLogTestRun(t)
	r.db.failSaves = 1

	assert.Empty(t, r.farm(310))

	// The look at 300 seconds failed, and said so; the ones after it are
	// quiet.
	require.Len(t, r.errs, 1)

	var failed *valobj.ErrPlatform

	require.ErrorAs(t, r.errs[0], &failed)
	assert.Equal(t, "save entry", failed.Op)
	assert.Empty(t, r.entries())

	state := r.j.State(r.now)
	assert.True(t, state.Open, "the stretch is still there")
	assert.Zero(t, state.Left)
	assert.False(t, state.JustLogged)
	assert.Zero(t, state.Version)
	assert.Equal(t, "The log can't be saved right now. Your last stretch is kept and saved when it can be.", state.Problem)

	// Tracking carries on; 30 seconds after the failure it is written,
	// with everything gained since.
	assert.Equal(t, []int{20}, r.farm(30))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.InDelta(t, 330.0, entries[0].Seconds, 0)
	assert.Equal(t, int64(11000), entries[0].Exp)
	assert.Equal(t, logTestTime().Add(330*time.Second), entries[0].Updated)
	assert.Len(t, r.errs, 1, "no more errors")

	state = r.j.State(logTestTime().Add(331 * time.Second))
	assert.Empty(t, state.Problem)
	assert.True(t, state.JustLogged)
	assert.Equal(t, uint64(1), state.Version)
	assert.InDelta(t, 30.0, DefaultRules().Journal.RetrySeconds, 0)

	// The next stretch is five minutes from that write.
	assert.Equal(t, []int{290}, r.farm(300))

	entries = r.entries()
	require.Len(t, entries, 1)
	assert.InDelta(t, 630.0, entries[0].Seconds, 0)
	assert.Equal(t, int64(21000), entries[0].Exp)
}

// A write that keeps failing is tried again every RetrySeconds, and the
// stretch grows meanwhile. When msct stops it is tried at once.
func TestJournalFailedWriteIsRetried(t *testing.T) {
	r := newLogTestRun(t)
	r.db.failSaves = 3

	assert.Empty(t, r.farm(390))
	assert.Len(t, r.errs, 3, "at 300, 330 and 360 seconds")
	assert.Empty(t, r.entries())
	assert.NotEmpty(t, r.j.State(r.now).Problem)

	// Stopping before the next try: the flush does not wait for it.
	require.NoError(t, r.j.Flush(context.Background(), r.now))

	entries := r.entries()
	require.Len(t, entries, 1)
	// To the last gain, at 387 seconds.
	assert.InDelta(t, 387.0, entries[0].Seconds, 0)
	assert.Equal(t, int64(12900), entries[0].Exp)
	assert.Empty(t, r.j.State(r.now).Problem)

	// A flush that fails says so.
	r = newLogTestRun(t)
	r.farm(200)
	r.db.failSaves = 1

	var failed *valobj.ErrPlatform

	require.ErrorAs(t, r.j.Flush(context.Background(), r.now), &failed)
	assert.Empty(t, r.entries())
}

// "A copy of the log is kept for each day": "the first save has nothing to
// back up yet", "the first save of a day keeps a copy of the log as it
// was", "...only once a day".
func TestJournalBackupOnceADay(t *testing.T) {
	r := newLogTestRun(t)

	// The first line ever: there was nothing to copy before it.
	assert.Equal(t, []int{300}, r.farm(310))
	assert.Zero(t, r.db.backups)

	// The next write of the day finds a log worth a copy, and copies it
	// as it was: before the stretch is added.
	assert.Equal(t, []int{290}, r.farm(300))
	assert.Equal(t, 1, r.db.backups)
	assert.Equal(t, []int64{10000}, r.db.backupExp)
	assert.Equal(t, logTestDay, r.db.kv[journalBackupKey])

	// Only once a day.
	assert.Equal(t, []int{290}, r.farm(300))
	assert.Equal(t, 1, r.db.backups)

	// msct started again the same day: the day is remembered.
	again := &logTestRun{t: t, j: NewJournal(DefaultRules(), r.db), db: r.db, now: r.now.Add(time.Hour), feed: r.feed}

	assert.Equal(t, []int{300}, again.farm(310))
	assert.Equal(t, 1, r.db.backups)

	// The next day: a copy before its first write.
	next := &logTestRun{t: t, j: NewJournal(DefaultRules(), r.db), db: r.db, now: logTestTime().Add(24 * time.Hour), feed: r.feed}

	assert.Equal(t, []int{300, 600}, next.farm(610))
	assert.Equal(t, 2, r.db.backups)
	assert.Equal(t, []int64{10000, 40000}, r.db.backupExp)
	assert.Equal(t, "2026-03-15", r.db.kv[journalBackupKey])
	assert.Empty(t, r.errs)
	assert.Empty(t, again.errs)
	assert.Empty(t, next.errs)
}

// A copy that fails is reported, and never keeps a line from being written;
// it is tried again at the next write.
func TestJournalFailedBackupStillWrites(t *testing.T) {
	r := logTestSeeded(t, logTestLine(logTestB, 30, logTestTime().Add(-48*time.Hour)))
	r.db.failBackup = true

	assert.Equal(t, []int{300}, r.farm(310))

	require.Len(t, r.errs, 1)

	var backup *valobj.ErrLogBackup

	require.ErrorAs(t, r.errs[0], &backup)

	var cause *valobj.ErrPlatform

	require.ErrorAs(t, r.errs[0], &cause)
	assert.Equal(t, "backup", cause.Op)
	assert.Contains(t, r.errs[0].Error(), "daily backup failed")

	// The line is there all the same.
	entries := r.entries()
	require.Len(t, entries, 2)
	assert.Equal(t, logTestA, entries[1].Map)
	assert.Equal(t, int64(10000), entries[1].Exp)

	state := r.j.State(logTestTime().Add(301 * time.Second))
	assert.Empty(t, state.Problem, "the line was written")
	assert.True(t, state.JustLogged)
	assert.Equal(t, uint64(1), state.Version)
	assert.Zero(t, r.db.backups)
	assert.NotContains(t, r.db.kv, journalBackupKey)

	// The next write tries the copy again.
	r.db.failBackup = false

	assert.Equal(t, []int{290}, r.farm(300))
	assert.Len(t, r.errs, 1)
	assert.Equal(t, 1, r.db.backups)
	assert.Equal(t, logTestDay, r.db.kv[journalBackupKey])
}

// The log as the overlay shows it under its title: the seconds
// left of the stretch, the time of the last line, and the count of writes.
func TestJournalState(t *testing.T) {
	r := newLogTestRun(t)

	assert.Equal(t, valobj.LogState{}, r.j.State(r.now))

	// A look without a gain starts nothing.
	r.tick(0)
	assert.Equal(t, valobj.LogState{}, r.j.State(r.now))

	// The first gain starts the clock: five minutes to go.
	start := r.now
	r.tick(100)

	assert.Equal(t, valobj.LogState{Open: true, Left: 300 * time.Second}, r.j.State(start))
	assert.Equal(t, valobj.LogState{Open: true, Left: 199500 * time.Millisecond}, r.j.State(start.Add(100500*time.Millisecond)))
	assert.Equal(t, valobj.LogState{Open: true}, r.j.State(start.Add(400*time.Second)), "never less than nothing")

	// The rest of the five minutes.
	r.farm(299)
	require.Equal(t, start.Add(299500*time.Millisecond), r.now)

	state := r.j.State(r.now)
	assert.Equal(t, valobj.LogState{Open: true, Left: 500 * time.Millisecond}, state)

	// The line is written at the five-minute mark, and the next five
	// minutes start there.
	wrote := start.Add(300 * time.Second)
	require.False(t, r.tick(0))
	require.True(t, r.tick(100))

	assert.Equal(t, valobj.LogState{Open: true, Left: 300 * time.Second, JustLogged: true, Version: 1}, r.j.State(wrote))
	assert.Equal(t, valobj.LogState{Open: true, Left: 292001 * time.Millisecond, JustLogged: true, Version: 1}, r.j.State(wrote.Add(7999*time.Millisecond)))
	assert.Equal(t, valobj.LogState{Open: true, Left: 292 * time.Second, Version: 1}, r.j.State(wrote.Add(8*time.Second)), "just logged for eight seconds")

	// Every write moves the version on.
	r.farm(300)
	assert.Equal(t, uint64(2), r.j.State(r.now).Version)

	// A dropped stretch: nothing open, and the writes stay counted.
	r.j.ResetClock()

	state = r.j.State(r.now)
	assert.False(t, state.Open)
	assert.Zero(t, state.Left)
	assert.Equal(t, uint64(2), state.Version)
}

// The journal that keeps no log (nojournal.go): what the tools that only
// read frames wire.
func TestNoJournalKeepsNoLog(t *testing.T) {
	ctx := context.Background()

	var journal ports.Journal = NewNoJournal()

	feed := valobj.LogFeed{Running: true, Gain: 100, Map: logTestA, Level: 27, GapSeconds: 15}

	for i := range 700 {
		require.NoError(t, journal.Tick(ctx, valobj.Snapshot{Log: feed}, logTestTime().Add(time.Duration(i)*time.Second)))
	}

	require.NoError(t, journal.Flush(ctx, logTestTime().Add(700*time.Second)))
	journal.ResetClock()

	assert.Equal(t, valobj.LogState{}, journal.State(logTestTime().Add(700*time.Second)))
	assert.Equal(t, "Stonebrldge", journal.Canonical(ctx, "Stonebrldge", []string{"Stonebridge"}))

	var missing *valobj.ErrNoEntry

	require.ErrorAs(t, journal.Rename(ctx, 4, "Fern Gully", logTestTime()), &missing)
	assert.Equal(t, int64(4), missing.ID)

	require.ErrorAs(t, journal.SetNote(ctx, 5, "A note", logTestTime()), &missing)
	assert.Equal(t, int64(5), missing.ID)

	require.ErrorAs(t, journal.Delete(ctx, 6, logTestTime()), &missing)
	assert.Equal(t, int64(6), missing.ID)
}

// The rules the log is kept by: the five minutes of a stretch, the length
// of a note, the 0.85 a misread name must match a known one by, the 2
// seconds of the mesos looks, the 200 characters of a map's name, the 8
// seconds of "just logged".
func TestJournalRules(t *testing.T) {
	rules := DefaultRules().Journal

	assert.InDelta(t, 300.0, rules.BlockSeconds, 0)
	assert.InDelta(t, 2.0, rules.MesoStartSeconds, 0)
	assert.Equal(t, 200, rules.MaxMapLength)
	assert.Equal(t, 4000, rules.MaxNoteLength)
	assert.InDelta(t, 0.85, rules.Alike, 0)
	assert.InDelta(t, 8.0, rules.JustLoggedSeconds, 0)
	assert.InDelta(t, 60.0, rules.FlushMinSeconds, 0)
	assert.InDelta(t, 8.0, rules.SaveNoteSeconds, 0)
	assert.Equal(t, "/", MapsJoin)
	assert.Equal(t, "Unknown map", UnknownMap)

	// A journal follows the rules it was built with.
	custom := DefaultRules()
	custom.Journal.BlockSeconds = 60

	db := newFakeLogDatabase()
	r := &logTestRun{
		t: t, j: NewJournal(custom, db), db: db, now: logTestTime(),
		feed: valobj.LogFeed{Running: true, Map: logTestA, MapRead: logTestA, Level: 27, Party: 1, GapSeconds: 15},
	}

	assert.Equal(t, []int{60, 120}, r.farm(130))
}
