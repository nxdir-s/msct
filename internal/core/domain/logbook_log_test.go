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

// The log as the overlay reads it: the lines newest first, the text of a
// line, when it was logged, the party label and the two status lines.

// The line written last comes first, whatever order the database has them
// in; of two written at the same moment the one of the later day, then the
// one added later.
func TestLogbookEntriesNewestFirst(t *testing.T) {
	ctx := context.Background()
	at := logTestTime()

	line := func(date, name string, written time.Time) entity.Entry {
		return entity.Entry{Date: date, Map: name, MapRead: name, Level: 27, Party: 1, Exp: 10000, Seconds: 300, Updated: written}
	}

	db := newFakeLogDatabase()
	ids := db.seed(t,
		line("2026-03-14", "Written second", at.Add(2*time.Hour)),
		line("2026-03-12", "Written last, on an old day's line", at.Add(9*time.Hour)),
		line("2026-03-14", "Written first", at.Add(time.Hour)),
		line("2026-03-13", "Never stamped, the earlier day", time.Time{}),
		line("2026-03-15", "Never stamped, the later day", time.Time{}),
		line("2026-03-15", "Never stamped, the later day, added later", time.Time{}),
		line("2026-03-14", "Written third", at.Add(3*time.Hour)),
	)

	logbook := NewLogbook(DefaultRules(), db)

	entries, err := logbook.Entries(ctx)
	require.NoError(t, err)

	got := make([]int64, len(entries))
	for i := range entries {
		got[i] = entries[i].ID
	}

	assert.Equal(t, []int64{ids[1], ids[6], ids[0], ids[2], ids[5], ids[4], ids[3]}, got)
	assert.Equal(t, "Written last, on an old day's line", entries[0].Map)
	assert.Equal(t, int64(10000), entries[0].Exp, "the whole entry comes along")

	// The lines the journal writes come out the same way: the line that
	// was added to last is first.
	r := newLogTestRun(t)
	r.farm(310)
	r.on(logTestB, logTestB)
	r.farm(310)
	r.on(logTestA, logTestA)
	r.farm(310)

	entries, err = NewLogbook(DefaultRules(), r.db).Entries(ctx)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Equal(t, logTestA, entries[0].Map)
	assert.Equal(t, int64(20000), entries[0].Exp)
	assert.Equal(t, logTestB, entries[1].Map)

	// What the database could not read is the answer.
	db.failReads = true

	_, err = logbook.Entries(ctx)

	var failed *valobj.ErrPlatform

	require.ErrorAs(t, err, &failed)

	_, err = logbook.Line(ctx, ids[0])
	require.ErrorAs(t, err, &failed)
}

// The full line format, the class in the line and how long each line was
// measured over, and the "≈" before the EXP of a line that was partly
// estimated.
func TestEntryLineMarksAnEstimate(t *testing.T) {
	e := entity.Entry{
		Date: "2026-10-11", Map: "The Vale of Wild Geese II", Level: 29, Party: 4,
		Exp: 51862, Seconds: 3600, Mesos: 32713, MesosSeconds: 3600,
	}

	assert.Equal(t, "Oct 11th, 2026 - The Vale of Wild Geese II - Lv 29 - 4ppl party - 51,862exp/hr - 32,713mesos/hr - 32,713net - 1 h 00 min", EntryLine(&e))

	e.Job = "Bandit"
	assert.Equal(t, "Oct 11th, 2026 - The Vale of Wild Geese II - Lv 29 - Bandit - 4ppl party - 51,862exp/hr - 32,713mesos/hr - 32,713net - 1 h 00 min", EntryLine(&e))

	e.Estimated = true
	assert.Equal(t, "Oct 11th, 2026 - The Vale of Wild Geese II - Lv 29 - Bandit - 4ppl party - ≈51,862exp/hr - 32,713mesos/hr - 32,713net - 1 h 00 min", EntryLine(&e))

	// The mark is on the EXP alone, also when nothing else is known.
	bare := entity.Entry{Date: "2026-03-01", Map: UnknownMap, Exp: 500, Seconds: 300, Estimated: true}
	assert.Equal(t, "Mar 1st, 2026 - Unknown map - Lv ? - Solo - ≈6,000exp/hr - ?mesos/hr - 5 min", EntryLine(&bare))

	// A note is never part of the line that is copied.
	e.Note = "Great with a Priest."
	assert.NotContains(t, EntryLine(&e), "Priest")

	// Through the logbook it is the same line.
	db := newFakeLogDatabase()
	ids := db.seed(t, e)

	line, err := NewLogbook(DefaultRules(), db).Line(context.Background(), ids[0])
	require.NoError(t, err)
	assert.Equal(t, EntryLine(&e), line)

	assert.Equal(t, "5 min", loggedFor(300.4))
	assert.Equal(t, "25 min", loggedFor(1500))
	assert.Equal(t, "1 h 05 min", loggedFor(3900))
	assert.Equal(t, "Solo", partyLabel(0))
	assert.Equal(t, "Solo", partyLabel(1))
	assert.Equal(t, "2ppl party", partyLabel(2))
	assert.Equal(t, "6ppl party", partyLabel(6))
}

// The log status's first line: the map, the level, the class and the
// party, each only when there is something to say.
func TestLogWhere(t *testing.T) {
	tests := []struct {
		name string
		snap valobj.Snapshot
		want string
	}{
		{"nothing read yet", valobj.Snapshot{}, "Map not read yet · Lv ? · Solo"},
		{"the map alone", valobj.Snapshot{Map: logTestA}, "Mossy Hollow II · Lv ? · Solo"},
		{"the level alone", valobj.Snapshot{Level: 58}, "Map not read yet · Lv 58 · Solo"},
		{"map, level and class", valobj.Snapshot{Map: logTestA, Level: 58, Job: "Bandit"}, "Mossy Hollow II · Lv 58 · Bandit · Solo"},
		{"alone in a party", valobj.Snapshot{Map: logTestA, Level: 58, Job: "Bandit", Party: 1}, "Mossy Hollow II · Lv 58 · Bandit · Solo"},
		{"in a party", valobj.Snapshot{Map: logTestB, Level: 27, Party: 4}, "Gravel Pass I · Lv 27 · 4ppl party"},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, logWhere(&tt.snap))
		})
	}
}

// The log status's second line, state by state and in this order of
// precedence: not logged, not started, paused by itself, waiting for EXP,
// counting down, just logged. In a town it says so rather than count down,
// since nothing is logged there.
func TestLogStatus(t *testing.T) {
	running := func(journal valobj.LogState) valobj.Snapshot {
		return valobj.Snapshot{LogRun: true, Started: true, Log: valobj.LogFeed{Running: true}, Journal: journal}
	}

	left := func(seconds float64) valobj.LogState {
		return valobj.LogState{Open: true, Left: logTestSeconds(seconds)}
	}

	town := running(left(120))
	town.Town = true

	skipped := running(left(120))
	skipped.LogRun = false

	tests := []struct {
		name string
		snap valobj.Snapshot
		want string
	}{
		{"not logged: said before anything else", skipped, "Not logging this run."},
		{"not logged, not started either", valobj.Snapshot{}, "Not logging this run."},
		{"not started", valobj.Snapshot{LogRun: true, Journal: left(120)}, "Press Start to log EXP/hr here."},
		{
			"paused by itself",
			valobj.Snapshot{LogRun: true, Started: true, Journal: left(120)},
			"Paused. Logging carries on at your next EXP gain.",
		},
		{"in a town", town, "In a town: nothing is logged here."},
		{"no stretch yet", running(valobj.LogState{}), "Waiting for EXP gain..."},
		{"a whole stretch to go", running(left(300)), "Next log in 5:00 of non-stop EXP gain"},
		{"minutes and seconds", running(left(252)), "Next log in 4:12 of non-stop EXP gain"},
		{"parts of a second are cut off", running(left(252.9)), "Next log in 4:12 of non-stop EXP gain"},
		{"under a minute", running(left(59.999)), "Next log in 0:59 of non-stop EXP gain"},
		{"seconds have two digits", running(left(65)), "Next log in 1:05 of non-stop EXP gain"},
		{"due", running(left(0)), "Next log in 0:00 of non-stop EXP gain"},
		{
			"just logged",
			running(valobj.LogState{Open: true, Left: 295 * time.Second, JustLogged: true, Version: 1}),
			"Next log in 4:55 of non-stop EXP gain  (just logged)",
		},
		{
			"just logged, and no stretch going on",
			running(valobj.LogState{JustLogged: true, Version: 1}),
			"Waiting for EXP gain...  (just logged)",
		},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, logStatus(&tt.snap))
		})
	}
}
