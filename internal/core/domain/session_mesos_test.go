package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// mesosReading is a clean look at a level 30 bar showing e, with the mesos
// box read to mesos and window open.
func mesosReading(e, mesos int64, window valobj.MoneyWindow) *valobj.Reading {
	r := expReading(e)
	r.Mesos = valobj.MesosLook{Value: mesos, Status: valobj.LookOK}
	r.Window = window

	return r
}

// hunt is seconds of hunting: a kill worth 100 EXP and drop mesos every
// three seconds, the mesos box in sight at every look (half a second
// apart). It returns the mesos count at the end.
func hunt(s *Session, clock *sessionClock, seconds float64, mesos, drop int64, window valobj.MoneyWindow) int64 {
	end := clock.now.Add(time.Duration(seconds * float64(time.Second)))
	next := clock.now.Add(3 * time.Second)
	trusted, _ := s.exp.Trusted()
	e := trusted.Exp

	for clock.now.Before(end) {
		now := clock.step()

		if !now.Before(next) {
			next = next.Add(3 * time.Second)
			e += 100
			mesos += drop
		}

		s.Observe(mesosReading(e, mesos, window), now)
	}

	return mesos
}

// The mesos side of a session: what the looks read goes to the tracker
// with the session's own clock, and the snapshot says what it counted.
func TestSessionCountsMesosBesideTheExp(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := sessionAt(t, clock, 15)

	// Before Start the count is known, once three looks agree on it, and
	// nothing is earned.
	s.Observe(mesosReading(60000, 10000, valobj.MoneyNone), clock.step())
	s.Observe(mesosReading(60000, 10000, valobj.MoneyNone), clock.step())
	assert.False(t, s.Snapshot(clock.now).MesosKnown, "two looks are not enough for the first count")

	s.Observe(mesosReading(60000, 10000, valobj.MoneyNone), clock.step())

	snap := s.Snapshot(clock.now)
	assert.True(t, snap.MesosKnown)
	assert.Equal(t, int64(10000), snap.Mesos)
	assert.Zero(t, snap.MesosGained)
	assert.False(t, snap.MesosPerHourKnown)
	assert.False(t, snap.MesosPerHourRecentKnown)

	s.Start(clock.now)

	// Two minutes of hunting: 40 kills, 30 mesos each.
	mesos := hunt(s, clock, 120, 10000, 30, valobj.MoneyNone)
	require.Equal(t, int64(11200), mesos)

	snap = s.Snapshot(clock.now)
	require.Equal(t, valobj.StateTracking, snap.State)
	assert.Equal(t, int64(4000), snap.ExpGained)

	// A change counts once the next look agrees, so the very last drop
	// still waits for it.
	assert.Contains(t, []int64{11170, 11200}, snap.Mesos)
	assert.GreaterOrEqual(t, snap.MesosGained, int64(1170))
	assert.LessOrEqual(t, snap.MesosGained, int64(1200))

	// The rates are per hour of the session's own clock.
	require.True(t, snap.MesosPerHourKnown)
	require.True(t, snap.MesosPerHourRecentKnown)
	assert.InDelta(t, float64(snap.MesosGained)*3600/snap.Elapsed.Seconds(), snap.MesosPerHour, 400)
	assert.InDelta(t, snap.MesosPerHour, snap.MesosPerHourRecent, 400, "the session is shorter than the five minutes")
	assert.Zero(t, snap.MesosLeftIn)
	assert.Zero(t, snap.MesosLeftOut)
	assert.Equal(t, valobj.MoneyNone, snap.Window)
	assert.NotContains(t, snap.Detail, "mesos")
	assert.NotContains(t, snap.Detail, "inventory")

	gained := snap.MesosGained

	// A visit to the shop: potions bought for 5,000 while its window is
	// open. The hunt's EXP still counts; the mesos spent do not.
	mesos = hunt(s, clock, 3, mesos, 0, valobj.MoneyShop)
	mesos = hunt(s, clock, 6, mesos-5000, 0, valobj.MoneyShop)

	snap = s.Snapshot(clock.now)
	assert.Equal(t, valobj.MoneyShop, snap.Window)
	assert.Equal(t, int64(6200), snap.Mesos)
	assert.InDelta(t, gained, snap.MesosGained, 30, "the last drop before the shop may have been waiting")
	assert.Equal(t, int64(5000), snap.MesosLeftOut)
	assert.Zero(t, snap.MesosLeftIn)
	assert.Contains(t, snap.Detail, "\nNPC shop window open.")
	assert.Contains(t, snap.Detail, "\nLeft out -5,000 mesos (the NPC shop, not earned).")

	gained = snap.MesosGained

	// Back to hunting: the window is gone from the status, the note stays
	// for a while and goes, and drops count again.
	mesos = hunt(s, clock, 30, mesos, 30, valobj.MoneyNone)

	snap = s.Snapshot(clock.now)
	assert.Equal(t, valobj.MoneyNone, snap.Window)
	assert.NotContains(t, snap.Detail, "window open")
	assert.NotContains(t, snap.Detail, "Left out")
	assert.GreaterOrEqual(t, snap.MesosGained, gained+270)
	assert.LessOrEqual(t, snap.MesosGained, gained+300)
	assert.Equal(t, int64(5000), snap.MesosLeftOut, "what was left out stays told")

	// Reset starts the mesos over with everything else.
	s.Reset()

	snap = s.Snapshot(clock.now)
	assert.False(t, snap.MesosKnown)
	assert.Zero(t, snap.Mesos)
	assert.Zero(t, snap.MesosGained)
	assert.Zero(t, snap.MesosLeftOut)
	assert.Equal(t, valobj.MoneyNone, snap.Window)
	assert.False(t, snap.MesosPerHourKnown)

	_ = mesos
}

// Storage and trade are told in the status line under their own names, and
// a look that says nothing about mesos changes nothing.
func TestSessionNamesTheMoneyWindow(t *testing.T) {
	tests := []struct {
		window valobj.MoneyWindow
		want   string
	}{
		{valobj.MoneyShop, "NPC shop window open."},
		{valobj.MoneyStorage, "Storage window open."},
		{valobj.MoneyTrade, "Trade window open."},
	}

	for i := range tests {
		clock := &sessionClock{now: testTime()}
		s := sessionAt(t, clock, 15)
		s.Start(clock.now)

		r := expReading(60100)
		r.Window = tests[i].window
		s.Observe(r, clock.step())

		snap := s.Snapshot(clock.now)
		assert.Contains(t, snap.Detail, "\n"+tests[i].want)
		assert.Equal(t, tests[i].window, snap.Window)
		assert.False(t, snap.MesosKnown, "no mesos were read")

		s.Observe(expReading(60200), clock.step())
		assert.NotContains(t, s.Snapshot(clock.now).Detail, "window open")
	}
}

// Pausing by hand banks the mesos: what changes while paused is not
// earned. The status line asks for the inventory when the count was not
// seen lately (to save it), and after carrying on (to set the new start).
func TestSessionAsksForTheInventoryRoundAPause(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := sessionAt(t, clock, 15)
	s.Start(clock.now)

	mesos := hunt(s, clock, 60, 10000, 30, valobj.MoneyNone)
	gained := s.Snapshot(clock.now).MesosGained
	require.Positive(t, gained)

	// The inventory closes; a minute later the player pauses.
	gains(s, clock, 60)
	s.Pause(clock.now)
	s.Observe(nil, clock.step())

	snap := s.Snapshot(clock.now)
	require.Equal(t, valobj.StatePaused, snap.State)
	assert.Contains(t, snap.Detail, "\nOpen the inventory now to save your mesos.")

	// Mesos spent while paused, seen with the inventory open: not earned,
	// and the question goes away.
	for range 4 {
		s.Observe(mesosReading(64000, mesos-2000, valobj.MoneyNone), clock.step())
	}

	snap = s.Snapshot(clock.now)
	assert.NotContains(t, snap.Detail, "Open the inventory")
	assert.Equal(t, mesos-2000, snap.Mesos)
	assert.LessOrEqual(t, snap.MesosGained, gained+30)
	assert.GreaterOrEqual(t, snap.MesosGained, gained)

	// Carrying on with the inventory closed: after a few seconds the
	// tracker asks for the new start.
	s.Start(clock.now)
	gains(s, clock, 30)

	snap = s.Snapshot(clock.now)
	require.Equal(t, valobj.StateTracking, snap.State)
	assert.Contains(t, snap.Detail, "\nOpen the inventory to set the mesos start.")

	// The inventory opens: the start is set, nothing is counted for the
	// time in between, and the question is gone.
	before := snap.MesosGained
	hunt(s, clock, 6, mesos+700, 0, valobj.MoneyNone)

	snap = s.Snapshot(clock.now)
	assert.NotContains(t, snap.Detail, "Open the inventory")
	assert.Equal(t, before, snap.MesosGained)
	assert.Equal(t, mesos+700, snap.Mesos)
}
