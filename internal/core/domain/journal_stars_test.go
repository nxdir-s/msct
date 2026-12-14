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

// steadyStars is the Use tab in sight all along, a star thrown every two
// seconds from the start of the test, counted from before.
func steadyStars(epoch int) func(now time.Time) valobj.LogStars {
	return func(now time.Time) valobj.LogStars {
		since := now.Sub(logTestTime()).Seconds()

		return valobj.LogStars{Counted: true, Known: true, Used: 40 + int64(since/2), SeenAt: now, Epoch: epoch}
	}
}

// A stretch's stars are what was thrown between its first look and its
// last, over the time between them, and a second stretch on the same line
// adds its own.
func TestJournalLogsTheStretchesStars(t *testing.T) {
	r := newLogTestRun(t)
	r.stars = steadyStars(1)

	assert.Equal(t, []int{300, 600}, r.farm(610))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(300), entries[0].Stars)
	assert.InDelta(t, 600.0, entries[0].StarSeconds, 0)
}

// Stars not counted (the switch off, or never a look): no star time, which
// is not 0 stars thrown.
func TestJournalStarsNotCounted(t *testing.T) {
	r := newLogTestRun(t)
	r.farm(302)

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Zero(t, entries[0].Stars)
	assert.Zero(t, entries[0].StarSeconds)

	// Switched off: counted no more, the look kept from before is no
	// start.
	r = newLogTestRun(t)
	r.stars = func(now time.Time) valobj.LogStars {
		look := steadyStars(1)(now)
		look.Counted = false

		return look
	}
	r.farm(302)

	entries = r.entries()
	require.Len(t, entries, 1)
	assert.Zero(t, entries[0].StarSeconds)
}

// A look from before a reset or a flip of the switch says nothing about one
// after it.
func TestJournalStarsDoNotCrossAnEpoch(t *testing.T) {
	r := newLogTestRun(t)
	r.stars = func(now time.Time) valobj.LogStars {
		since := now.Sub(logTestTime()).Seconds()

		if since < 100 {
			return valobj.LogStars{Counted: true, Known: true, Used: 900 + int64(since/2), SeenAt: now, Epoch: 1}
		}

		// Reset at 100 seconds: the count starts over.
		return valobj.LogStars{Counted: true, Known: true, Used: int64((since - 100) / 2), SeenAt: now, Epoch: 2}
	}

	assert.Equal(t, []int{300}, r.farm(302))

	entries := r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(100), entries[0].Stars, "from the first look after the reset")
	assert.InDelta(t, 200.0, entries[0].StarSeconds, 0)
}

// ResetClock forgets the stretch's first look at the stars.
func TestJournalResetClockForgetsTheStars(t *testing.T) {
	r := newLogTestRun(t)
	r.stars = steadyStars(1)
	r.farm(100)

	r.j.ResetClock()
	assert.False(t, r.j.hasStar0)
}

// A rename that merges two lines adds their stars and star times.
func TestJournalRenameMergesTheStars(t *testing.T) {
	ctx := context.Background()

	r := newLogTestRun(t)
	r.stars = steadyStars(1)

	r.on(logTestB, logTestB)
	r.farm(310)
	r.now = r.now.Add(60 * time.Second)
	r.on(logTestBRead, logTestBRead)
	r.farm(310)

	entries := r.entries()
	require.Len(t, entries, 2)

	var want int64

	seconds := 0.0

	for i := range entries {
		require.Positive(t, entries[i].StarSeconds)

		want += entries[i].Stars
		seconds += entries[i].StarSeconds
	}

	require.NoError(t, r.j.Rename(ctx, entries[1].ID, logTestB, r.now))

	entries = r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, want, entries[0].Stars)
	assert.InDelta(t, seconds, entries[0].StarSeconds, 1e-9)
}

// The copied line says the stars thrown after its potions, plain digits, and
// nothing while they were not counted.
func TestEntryLineCarriesTheStars(t *testing.T) {
	e := entity.Entry{
		Date: "2026-10-11", Map: "Rocky Road II", Level: 27, Job: "Bandit", Party: 1,
		Exp: 15429, Seconds: 1500, Mesos: 1337, MesosSeconds: 1500,
		Potions: map[string]int{"Orange Potion": 25}, PotionSeconds: 1500,
		Stars: 1234, StarSeconds: 1500,
	}

	assert.Equal(t, "Oct 11th, 2026 - Rocky Road II - Lv 27 - Bandit - Solo - 37,030exp/hr - 3,209mesos/hr - 1,337net - Orange Potion x25 - Stars x1234 - 25 min", EntryLine(&e))

	e.Stars = 0
	assert.Contains(t, EntryLine(&e), " - Stars x0 - ", "counted and none thrown")

	e.StarSeconds = 0
	assert.NotContains(t, EntryLine(&e), "Stars", "not counted")
}
