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

// "Save to log": the open stretch written at once, however short, or the
// reason it is not, in the order the reasons are looked at, and the note
// that says so.

// save is a Save at the run's clock.
func (r *logTestRun) save() (valobj.LogSave, error) {
	return r.j.Save(context.Background(), r.now)
}

// Each reason nothing is saved, in the order they are looked at: a reason
// further down never hides one further up.
func TestJournalSaveRefusals(t *testing.T) {
	t.Run("not logged, even with a stretch open", func(t *testing.T) {
		r := newLogTestRun(t)

		r.farm(100)
		r.feed.Skip, r.feed.Town, r.feed.Hidden = true, true, true
		r.tick(0)
		require.True(t, r.j.State(r.now).Open)

		got, err := r.save()
		require.NoError(t, err)
		assert.Equal(t, valobj.LogSave{Why: valobj.LogSaveSkip}, got)
		assert.Equal(t, "This run isn't being logged, so nothing was saved.", r.j.State(r.now).Note)
		assert.Empty(t, r.entries())
	})

	t.Run("in a town, no farming map timed", func(t *testing.T) {
		r := newLogTestRun(t)
		r.feed.Town, r.feed.Hidden = true, true
		r.on("", "")

		// Tick counts the gain before it looks at the town: the clock runs.
		r.tick(100)
		r.tick(100)
		require.True(t, r.j.State(r.now).Open)

		got, err := r.save()
		require.NoError(t, err)
		assert.Equal(t, valobj.LogSave{Why: valobj.LogSaveTown}, got)
		assert.Equal(t, "In a town: nothing is logged here.", r.j.State(r.now).Note)

		// In a town before any EXP: the town is said first too.
		r = newLogTestRun(t)
		r.feed.Town = true
		r.tick(0)

		got, err = r.save()
		require.NoError(t, err)
		assert.Equal(t, valobj.LogSave{Why: valobj.LogSaveTown}, got)
	})

	t.Run("no stretch", func(t *testing.T) {
		r := newLogTestRun(t)
		r.feed.Hidden = true
		r.tick(0)

		got, err := r.save()
		require.NoError(t, err)
		assert.Equal(t, valobj.LogSave{Why: valobj.LogSaveNoStretch}, got)
		assert.Equal(t, "Nothing to save yet: the log starts timing at your first EXP gain.", r.j.State(r.now).Note)
		assert.Zero(t, r.db.reads, "the database is not even asked")
	})

	t.Run("the map name out of sight", func(t *testing.T) {
		r := newLogTestRun(t)

		r.farm(100)
		r.feed.Hidden = true
		r.tick(0)

		got, err := r.save()
		require.NoError(t, err)
		assert.Equal(t, valobj.LogSave{Why: valobj.LogSaveHidden}, got)
		assert.Equal(t, "The map name is out of sight, so this stretch can't be saved yet.", r.j.State(r.now).Note)
		assert.Empty(t, r.entries())
	})

	t.Run("already saved: counts as saved, nothing written", func(t *testing.T) {
		r := newLogTestRun(t)

		// The line of the first five minutes is written at 300 seconds, with
		// nothing gained after it.
		assert.Equal(t, []int{300}, r.farm(301))
		saves := r.db.saves

		got, err := r.save()
		require.NoError(t, err)
		assert.Equal(t, valobj.LogSave{Saved: true, Why: valobj.LogSaveAlreadySaved}, got)
		assert.Equal(t, "Everything is already in the log.", r.j.State(r.now).Note)
		assert.Equal(t, saves, r.db.saves)
		assert.Len(t, r.entries(), 1)
	})

	t.Run("too short", func(t *testing.T) {
		r := newLogTestRun(t)

		// Gains at 0 to 57 seconds.
		r.farm(59)

		got, err := r.save()
		require.NoError(t, err)
		assert.Equal(t, valobj.LogSave{Why: valobj.LogSaveTooShort}, got)
		assert.Equal(t, "Less than a minute of EXP gain: too short to save.", r.j.State(r.now).Note)
		assert.Empty(t, r.entries())
		assert.True(t, r.j.State(r.now).Open, "the stretch goes on")
	})

	t.Run("gains taken back: nothing gained after all", func(t *testing.T) {
		r := newLogTestRun(t)
		r.feed.GapSeconds = 600

		r.tick(100)
		r.idle(70)
		r.tick(100)
		r.tick(-100)

		got, err := r.save()
		require.NoError(t, err)
		assert.Equal(t, valobj.LogSave{Why: valobj.LogSaveNoStretch}, got)
		assert.Empty(t, r.entries())
	})
}

// A stretch shorter than the five minutes of a line is saved at once, ending
// at its last gain; the stretch is not cleared (the caller resets).
func TestJournalSaveWritesAShortStretch(t *testing.T) {
	r := newLogTestRun(t)
	r.feed.Job = "Bandit"

	// Gains at 0 to 99 seconds, then a little waiting.
	r.farm(100)
	r.idle(4)

	got, err := r.save()
	require.NoError(t, err)
	assert.Equal(t, valobj.LogSave{Saved: true}, got)

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, logTestA, entries[0].Map)
	assert.Equal(t, "Bandit", entries[0].Job)
	assert.Equal(t, int64(3300), entries[0].Exp)
	assert.InDelta(t, 99.0, entries[0].Seconds, 0)
	assert.Equal(t, logTestTime().Add(99*time.Second), entries[0].Updated)

	state := r.j.State(r.now)
	assert.Equal(t, "Saved to the log. Press Start to track again.", state.Note)
	assert.Equal(t, uint64(1), state.Version)
	assert.True(t, state.JustLogged)

	// A second Save finds it all in the log.
	got, err = r.save()
	require.NoError(t, err)
	assert.Equal(t, valobj.LogSave{Saved: true, Why: valobj.LogSaveAlreadySaved}, got)
	assert.Len(t, r.entries(), 1)
}

// A stretch timed on a farming map is saved under that map after the
// character walked into town.
func TestJournalSaveFromTownKeepsTheFarmingMap(t *testing.T) {
	r := newLogTestRun(t)

	r.farm(100)
	r.on("Lith Harbor", "Lith Harbor")
	r.feed.Town = true
	r.tick(0)

	got, err := r.save()
	require.NoError(t, err)
	assert.True(t, got.Saved)

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, logTestA, entries[0].Map)
	assert.Equal(t, logTestA, entries[0].MapRead)
}

// What is left after a line of five minutes was written on its own is saved
// however short: the run as a whole is long enough, and it joins that line.
func TestJournalSaveWritesTheRemainder(t *testing.T) {
	r := newLogTestRun(t)

	assert.Equal(t, []int{300}, r.farm(320))

	first := r.entries()
	require.Len(t, first, 1)

	// Gains at 303 to 318 seconds after the line: 18 seconds, 600 EXP.
	got, err := r.save()
	require.NoError(t, err)
	assert.Equal(t, valobj.LogSave{Saved: true}, got)

	entries := r.entries()
	require.Len(t, entries, 1, "the same day, map, level, class and party: one line")
	assert.Equal(t, first[0].Exp+600, entries[0].Exp)
	assert.InDelta(t, first[0].Seconds+18, entries[0].Seconds, 0)

	// A new run after a reset has the minute to make again.
	r.j.ResetClock()
	r.farm(30)

	got, err = r.save()
	require.NoError(t, err)
	assert.Equal(t, valobj.LogSave{Why: valobj.LogSaveTooShort}, got)
}

// A write that failed a moment ago waits before it is tried again at a
// tick, but a Save tries it at once.
func TestJournalSaveInsideTheRetryWindow(t *testing.T) {
	r := newLogTestRun(t)
	r.db.failSaves = 1

	assert.Empty(t, r.farm(301), "the line of five minutes failed")
	require.Len(t, r.errs, 1)

	r.farm(10)
	require.True(t, r.now.Before(r.j.retryAt), "still waiting to try again")

	got, err := r.save()
	require.NoError(t, err)
	assert.Equal(t, valobj.LogSave{Saved: true}, got)

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Empty(t, r.j.State(r.now).Problem)
}

// A Save whose write fails saves nothing and loses nothing: the stretch is
// kept, the problem is said, and it is tried again RetrySeconds from the
// Save, not from the stretch's end.
func TestJournalSaveThatFails(t *testing.T) {
	r := newLogTestRun(t)

	r.farm(100)
	r.idle(5)
	r.db.failSaves = 1

	got, err := r.save()

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, err, &platform)
	assert.Equal(t, valobj.LogSave{}, got)
	assert.Empty(t, r.entries())
	assert.Equal(t, r.now.Add(30*time.Second), r.j.retryAt)

	state := r.j.State(r.now)
	assert.True(t, state.Open, "the stretch is kept")
	assert.NotEmpty(t, state.Problem)
	assert.Equal(t, "Couldn't save to the log right now. The stretch is kept.", state.Note)

	// The next Save writes it all.
	got, err = r.save()
	require.NoError(t, err)
	assert.True(t, got.Saved)

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(3300), entries[0].Exp)
}

// A day's copy of the log that failed does not keep the line from being
// written: Saved, with the copy's error.
func TestJournalSaveWithABackupThatFails(t *testing.T) {
	r := newLogTestRun(t)
	r.db.seed(t, entity.Entry{Date: "2026-03-13", Map: logTestB, MapRead: logTestB, Level: 27, Party: 1, Exp: 1000, Seconds: 300})
	r.db.failBackup = true

	r.farm(100)

	got, err := r.save()

	var backup *valobj.ErrLogBackup

	require.ErrorAs(t, err, &backup)
	assert.Equal(t, valobj.LogSave{Saved: true}, got)
	assert.Len(t, r.entries(), 2)
	assert.Equal(t, "Saved to the log. Press Start to track again.", r.j.State(r.now).Note)
}

// The note is said for SaveNoteSeconds, and a reset of the clock does not
// take it away.
func TestJournalSaveNote(t *testing.T) {
	r := newLogTestRun(t)

	r.farm(100)

	at := r.now

	_, err := r.save()
	require.NoError(t, err)

	r.j.ResetClock()

	assert.Equal(t, "Saved to the log. Press Start to track again.", r.j.State(at).Note)
	assert.Equal(t, "Saved to the log. Press Start to track again.", r.j.State(at.Add(7999*time.Millisecond)).Note)
	assert.Empty(t, r.j.State(at.Add(8*time.Second)).Note, "said for eight seconds")

	// A later Save says its own.
	_, err = r.j.Save(context.Background(), at.Add(20*time.Second))
	require.NoError(t, err)
	assert.Equal(t, "Nothing to save yet: the log starts timing at your first EXP gain.", r.j.State(at.Add(20*time.Second)).Note)
}

// Flush keeps its own rules: the stretch itself must be a minute long, the
// run it belongs to does not count.
func TestJournalFlushIgnoresTheRun(t *testing.T) {
	r := newLogTestRun(t)

	assert.Equal(t, []int{300}, r.farm(320))
	require.NoError(t, r.j.Flush(context.Background(), r.now))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.InDelta(t, 300.0, entries[0].Seconds, 0, "the 18 seconds after the line are not written")
}

// A pause parks the stretch: looks while it is paused leave it, and a Save
// then writes it, without the paused time.
func TestJournalSaveAfterAPause(t *testing.T) {
	r := newLogTestRun(t)

	r.farm(100)
	r.feed.Running = false
	r.idle(120)
	require.True(t, r.j.State(r.now).Open, "parked, not dropped")

	got, err := r.save()
	require.NoError(t, err)
	assert.Equal(t, valobj.LogSave{Saved: true}, got)

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.InDelta(t, 99.0, entries[0].Seconds, 0)
}
