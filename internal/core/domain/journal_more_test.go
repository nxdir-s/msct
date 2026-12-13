package domain

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The log is copied before the first change of a day whatever the change
// is: a rename, a note or a delete as much as a new line (every save is
// preceded by its copy). A copy that fails is the command's error, and
// the change is made all the same.
func TestJournalBacksUpBeforeARenameANoteAndADelete(t *testing.T) {
	ctx := context.Background()
	old := logTestTime().Add(-48 * time.Hour)

	changes := []struct {
		name string
		do   func(r *logTestRun) error
		done func(t *testing.T, r *logTestRun)
	}{
		{"rename", func(r *logTestRun) error { return r.j.Rename(ctx, r.ids[0], "Fern Gully", r.now) },
			func(t *testing.T, r *logTestRun) { assert.Equal(t, "Fern Gully", r.entries()[0].Map) }},
		{"note", func(r *logTestRun) error { return r.j.SetNote(ctx, r.ids[0], "quiet at night", r.now) },
			func(t *testing.T, r *logTestRun) { assert.Equal(t, "quiet at night", r.entries()[0].Note) }},
		{"delete", func(r *logTestRun) error { return r.j.Delete(ctx, r.ids[0], r.now) },
			func(t *testing.T, r *logTestRun) { assert.Len(t, r.entries(), 1) }},
	}

	for i := range changes {
		c := &changes[i]

		t.Run(c.name, func(t *testing.T) {
			r := logTestSeeded(t, logTestLine(logTestA, 27, old), logTestLine(logTestB, 27, old))

			require.NoError(t, c.do(r))
			assert.Equal(t, 1, r.db.backups, "copied before the change")
			assert.Equal(t, []int64{20000}, r.db.backupExp, "as it was: both lines")
			assert.Equal(t, logTestDay, r.db.kv[journalBackupKey])
			c.done(t, r)

			// Only once a day.
			require.NoError(t, r.j.SetNote(ctx, r.ids[1], "again", r.now))
			assert.Equal(t, 1, r.db.backups)
		})

		t.Run(c.name+", the copy fails", func(t *testing.T) {
			r := logTestSeeded(t, logTestLine(logTestA, 27, old), logTestLine(logTestB, 27, old))
			r.db.failBackup = true

			var backup *valobj.ErrLogBackup

			require.ErrorAs(t, c.do(r), &backup)
			c.done(t, r)
			assert.Equal(t, uint64(1), r.j.State(r.now).Version, "the change counts")
		})
	}

	// A note that changes nothing is no change: no copy.
	r := logTestSeeded(t, logTestLine(logTestA, 27, old))

	require.NoError(t, r.j.SetNote(ctx, r.ids[0], "", r.now))
	assert.Zero(t, r.db.backups)
}

// A stretch written at the stop, after the character left its map, is
// under the name that was read on that map, not under what the last look
// read on the next one.
func TestJournalFlushKeepsTheNameReadOnTheStretchsMap(t *testing.T) {
	ctx := context.Background()

	r := newLogTestRun(t)
	r.on(logTestB, logTestBRead)

	assert.Empty(t, r.farm(200))

	// Off the map: the session waits, and the look reads another name.
	r.feed.Running = false
	r.on(logTestA, logTestA)
	r.idle(3)

	require.NoError(t, r.j.Flush(ctx, r.now))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, logTestB, entries[0].Map)
	assert.Equal(t, logTestBRead, entries[0].MapRead)
}

// A stretch that could not be written and is then dropped takes its
// problem with it: there is nothing left that "is kept".
func TestJournalADroppedStretchTakesItsProblemAlong(t *testing.T) {
	r := newLogTestRun(t)
	r.db.failSaves = 1

	assert.Empty(t, r.farm(310))
	require.NotEmpty(t, r.j.State(r.now).Problem)

	r.j.ResetClock()

	state := r.j.State(r.now)
	assert.Empty(t, state.Problem)
	assert.False(t, state.Open)
	assert.Empty(t, r.entries())
}
