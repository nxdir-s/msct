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

// starsLogAt is a look at the Use tab taken since seconds into the test, with
// a star thrown every two seconds from its start, counted from before.
func starsLogAt(since float64, epoch int) valobj.LogStars {
	return valobj.LogStars{Counted: true, Known: true, Used: 40 + int64(since/2), SeenAt: logTestTime().Add(logTestSeconds(since)), Epoch: epoch}
}

// The look that ends a stretch starts the next one's stars, however old:
// the Use tab read last at 280 s, and again from 400 s, the stars thrown in
// between land in the second stretch, and the line holds all of them from
// the first look to the last.
func TestJournalStarsCarryFromStretchToStretch(t *testing.T) {
	r := newLogTestRun(t)
	r.stars = func(now time.Time) valobj.LogStars {
		since := now.Sub(logTestTime()).Seconds()
		if since >= 280 && since < 400 {
			since = 280
		}

		return starsLogAt(since, 1)
	}

	assert.Equal(t, []int{300}, r.farm(302))

	entries := r.entries()
	require.Len(t, entries, 1)
	// 0 to 280 seconds.
	assert.Equal(t, int64(140), entries[0].Stars)
	assert.InDelta(t, 280.0, entries[0].StarSeconds, 0)

	assert.Equal(t, []int{298}, r.farm(308))

	entries = r.entries()
	require.Len(t, entries, 1)
	// And 280 to 600: Used(600) - Used(0).
	assert.Equal(t, int64(300), entries[0].Stars)
	assert.InDelta(t, 600.0, entries[0].StarSeconds, 0)
}

// A stretch with no new look at the Use tab writes no stars, and what was
// thrown in it lands in the next stretch that has a look.
func TestJournalStarsOfAStretchWithoutALook(t *testing.T) {
	// The Use tab read at 1 s, at 100 s and at 700 s only.
	r := newLogTestRun(t)
	r.stars = func(now time.Time) valobj.LogStars {
		since := now.Sub(logTestTime()).Seconds()

		switch {
		case since < 1:
			return valobj.LogStars{Counted: true}
		case since < 100:
			return starsLogAt(1, 1)
		case since < 700:
			return starsLogAt(100, 1)
		default:
			return starsLogAt(700, 1)
		}
	}

	assert.Equal(t, []int{300}, r.farm(302))

	entries := r.entries()
	require.Len(t, entries, 1)
	// 1 to 100 seconds.
	assert.Equal(t, int64(50), entries[0].Stars)
	assert.InDelta(t, 99.0, entries[0].StarSeconds, 0)

	assert.Equal(t, []int{298}, r.farm(300))

	entries = r.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(50), entries[0].Stars, "no look in the second stretch: nothing written for it")
	assert.InDelta(t, 99.0, entries[0].StarSeconds, 0)

	assert.Equal(t, []int{298}, r.farm(308))

	entries = r.entries()
	require.Len(t, entries, 1)
	// 1 to 700 seconds in all.
	assert.Equal(t, int64(390-40), entries[0].Stars)
	assert.InDelta(t, 699.0, entries[0].StarSeconds, 0)
}

// The look carried from one stretch to the next says nothing once the clock
// was reset, the stars were reset or switched (another epoch), or the stars
// were switched off; and a look from before a run is never carried into it.
func TestJournalCarriedStarsStopAtABreak(t *testing.T) {
	// The Use tab closed from 280 s to 400 s, then read all along.
	closed := func(now time.Time) float64 {
		since := now.Sub(logTestTime()).Seconds()
		if since >= 280 && since < 400 {
			since = 280
		}

		return since
	}

	t.Run("a ResetClock", func(t *testing.T) {
		r := newLogTestRun(t)
		r.stars = func(now time.Time) valobj.LogStars {
			return starsLogAt(closed(now), 1)
		}

		assert.Equal(t, []int{300}, r.farm(302))
		require.True(t, r.j.hasStar0)

		// A map change, a party change, an EXP gap: the clock starts over
		// at the next gain, 302 s.
		r.j.ResetClock()
		require.False(t, r.j.hasStar0)

		assert.Equal(t, []int{300}, r.farm(310))

		entries := r.entries()
		require.Len(t, entries, 1)
		// 0 to 280 seconds, then 400 to 602: not from the look at 280 s.
		assert.Equal(t, int64(140+101), entries[0].Stars)
		assert.InDelta(t, 280.0+202.0, entries[0].StarSeconds, 0)
	})

	t.Run("another epoch", func(t *testing.T) {
		r := newLogTestRun(t)
		r.stars = func(now time.Time) valobj.LogStars {
			since := closed(now)
			if since < 350 {
				return starsLogAt(since, 1)
			}

			// Reset at 350 s, while the Use tab was closed: the count
			// starts over, and is read again from 400 s.
			return valobj.LogStars{Counted: true, Known: true, Used: int64((since - 350) / 2), SeenAt: now, Epoch: 2}
		}

		assert.Equal(t, []int{300, 600}, r.farm(610))

		entries := r.entries()
		require.Len(t, entries, 1)
		// 0 to 280 seconds, then 400 to 600 after the reset.
		assert.Equal(t, int64(140+100), entries[0].Stars)
		assert.InDelta(t, 280.0+200.0, entries[0].StarSeconds, 0)
	})

	t.Run("switched off", func(t *testing.T) {
		// Off from 350 s to 450 s, as the session hands it then; the epoch
		// is kept here, so only the switch drops the carried look.
		r := newLogTestRun(t)
		r.stars = func(now time.Time) valobj.LogStars {
			since := now.Sub(logTestTime()).Seconds()
			if since >= 350 && since < 450 {
				return valobj.LogStars{}
			}

			return starsLogAt(closed(now), 1)
		}

		assert.Equal(t, []int{300, 600}, r.farm(610))

		entries := r.entries()
		require.Len(t, entries, 1)
		// 0 to 280 seconds, then 450 to 600.
		assert.Equal(t, int64(140+75), entries[0].Stars)
		assert.InDelta(t, 280.0+150.0, entries[0].StarSeconds, 0)
	})

	t.Run("from before the run", func(t *testing.T) {
		// The Use tab closed from 100 s to 700 s.
		r := newLogTestRun(t)
		r.stars = func(now time.Time) valobj.LogStars {
			since := now.Sub(logTestTime()).Seconds()
			if since >= 100 && since < 700 {
				since = 100
			}

			return starsLogAt(since, 1)
		}

		assert.Empty(t, r.farm(150))

		// No EXP for 20 s: the run is over. The next one starts at 170 s,
		// and its first stretch has no look of its own.
		r.idle(20)
		assert.Equal(t, []int{300, 600}, r.farm(610))

		entries := r.entries()
		require.Len(t, entries, 1)
		// From the look at 700 s to the one at 770 s, not from the one at
		// 100 s.
		assert.Equal(t, int64(35), entries[0].Stars)
		assert.InDelta(t, 70.0, entries[0].StarSeconds, 0)
	})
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
