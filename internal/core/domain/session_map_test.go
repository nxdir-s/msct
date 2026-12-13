package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The map side of a session: a map seen, lost and seen again, starting and
// pausing, what a look keeps about the map, "Log this run", No Reset, the
// check after a pause and a rename. The maps have made-up names in place
// of the game's.

const (
	mapTestA    string = "Mossy Hollow II"
	mapTestB    string = "Gravel Pass I"
	mapTestTown string = "Stonebridge"
	mapTestRoom string = "Stonebridge Apothecary"
)

// mapTestMaps is a made-up map list with one town on it.
func mapTestMaps() *Maps {
	return NewMaps(DefaultRules(), []entity.GameMap{
		{Name: mapTestA},
		{Name: mapTestB},
		{Name: mapTestTown, Town: true},
		{Name: mapTestRoom},
	})
}

// mapTestSession is a session with the given gap that has read the map
// (mapTestA) and learned the level (30) from two clean readings of 60,000,
// not started.
func mapTestSession(t *testing.T, clock *sessionClock, gap float64, opts ...SessionOption) *Session {
	t.Helper()

	rules := DefaultRules()
	rules.Session.GapSeconds = gap

	s := NewSession(rules, testLevels(), opts...)

	first := expReading(60000)
	first.Map, first.MapRead = mapTestA, mapTestA

	s.Observe(first, clock.now)
	s.Observe(expReading(60000), clock.now)

	req, ok := s.exp.Requirement()
	require.True(t, ok)
	require.Equal(t, need30, req)

	return s
}

// mapTestSee is a look, at the clock's time, that reads the map name and
// nothing new on the EXP bar.
func mapTestSee(s *Session, clock *sessionClock, name string) valobj.ObserveResult {
	trusted, _ := s.exp.Trusted()

	r := expReading(trusted.Exp)
	r.Map, r.MapRead = name, name

	return s.Observe(r, clock.now)
}

// mapTestMesos is three readings of the mesos count, handed to the
// session's tracker as a look would.
func mapTestMesos(s *Session, clock *sessionClock, value int64) {
	for range 3 {
		s.meso.Observe(value, clock.now, s.exp.Elapsed(clock.now), s.exp.Running())
	}
}

// mapTestLook is what one look left behind: what the session answered and
// what it shows afterwards.
type mapTestLook struct {
	res  valobj.ObserveResult
	snap valobj.Snapshot
}

// mapTestGain is one kill worth 100 EXP, seen after the clock moved on by
// after. It returns what the look said and the snapshot made after it.
func mapTestGain(s *Session, clock *sessionClock, after time.Duration) mapTestLook {
	trusted, _ := s.exp.Trusted()
	clock.now = clock.now.Add(after)

	res := s.Observe(expReading(trusted.Exp+100), clock.now)

	return mapTestLook{res: res, snap: s.Snapshot(clock.now)}
}

// mapTestHunt is seconds of hunting, a look every half second and a kill
// worth 100 EXP every three. seenAt is when the minimap's info box was last
// in sight; the zero time means it is in sight at every look.
func mapTestHunt(s *Session, clock *sessionClock, seconds float64, seenAt time.Time) {
	end := clock.now.Add(time.Duration(seconds * float64(time.Second)))
	next := clock.now.Add(3 * time.Second)

	for clock.now.Before(end) {
		now := clock.step()
		trusted, _ := s.exp.Trusted()
		e := trusted.Exp

		if !now.Before(next) {
			next = next.Add(3 * time.Second)
			e += 100
		}

		r := expReading(e)
		r.MapSeenAt = seenAt

		if seenAt.IsZero() {
			r.MapSeenAt = now
		}

		s.Observe(r, now)
	}
}

// Leaving the map pauses, and back on it the numbers carry on.
func TestSessionMapLeavingTheMapPauses(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15)

	// Before Start the map is only where the character is.
	assert.Equal(t, mapTestA, s.here)
	assert.Empty(t, s.mapName)

	s.Start(clock.now)
	assert.Equal(t, mapTestA, s.mapName, "the numbers are for the map Start was pressed on")

	gains(s, clock, 30)
	mapTestMesos(s, clock, 150000)
	idle(s, clock, 40)

	// "going idle doesn't make the mesos count stale"
	assert.Equal(t, waitIdle, s.waiting)
	assert.False(t, s.meso.Stale())

	gains(s, clock, 3.5)
	require.Equal(t, waitNone, s.waiting)
	require.True(t, s.exp.Running())
	require.Equal(t, int64(1000), s.exp.Gained())

	epoch := s.meso.ForLog().Epoch
	elapsed := s.exp.Elapsed(clock.now)

	// "leaving the map pauses by itself"
	res := mapTestSee(s, clock, mapTestB)

	assert.True(t, res.Paused)
	assert.False(t, res.MapChanged, "not before EXP comes in there")
	assert.Equal(t, waitMap, s.waiting)
	assert.False(t, s.exp.Running())
	assert.True(t, s.on)
	assert.Equal(t, mapTestA, s.mapName)
	assert.Equal(t, mapTestB, s.here)
	assert.True(t, s.meso.Stale(), "a shop or a trade may follow")

	snap := s.Snapshot(clock.now)
	assert.Equal(t, valobj.StatePaused, snap.State)
	assert.Equal(t, "Paused", snap.Status)
	assert.Equal(t, "Paused: you left the map. It carries on at your next EXP gain (from zero if that's on a different map).", snap.Detail)
	assert.True(t, snap.Started)
	assert.Equal(t, mapTestB, snap.Map, "the map the character is on")
	assert.Equal(t, mapTestA, snap.Log.NumbersMap, "the map the numbers are for")
	assert.False(t, snap.Log.Running)

	// The time since the last gain does not count.
	assert.LessOrEqual(t, s.exp.Elapsed(clock.now), elapsed)

	// "back on the same map, it carries on adding up"
	mapTestSee(s, clock, mapTestA)
	assert.Equal(t, waitMap, s.waiting, "until the next EXP gain")

	gains(s, clock, 6.5)

	assert.True(t, s.exp.Running())
	assert.Equal(t, waitNone, s.waiting)
	assert.Equal(t, int64(1100), s.exp.Gained())

	value, known := s.meso.Value()
	assert.True(t, known)
	assert.Equal(t, int64(150000), value)
	assert.Equal(t, epoch, s.meso.ForLog().Epoch, "the mesos were not reset")
}

// "EXP on a different map starts
// from zero, still knowing the level", and the mesos start over with it.
func TestSessionMapNewMapStartsFreshNumbers(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15)

	s.Start(clock.now)
	gains(s, clock, 10)
	mapTestMesos(s, clock, 150000)
	require.Equal(t, int64(300), s.exp.Gained())

	epoch := s.meso.ForLog().Epoch

	mapTestSee(s, clock, mapTestB)
	require.Equal(t, waitMap, s.waiting)

	// The gain that ends the pause starts the new numbers and is not
	// counted itself.
	look := mapTestGain(s, clock, 3*time.Second)
	res, snap := look.res, look.snap

	assert.True(t, res.Resumed)
	assert.True(t, res.MapChanged)
	assert.False(t, res.Counted)
	assert.Equal(t, waitNone, s.waiting)
	assert.True(t, s.exp.Running())
	assert.Equal(t, mapTestB, s.mapName)
	assert.Zero(t, snap.ExpGained)
	assert.Zero(t, snap.Elapsed)
	assert.Zero(t, snap.Log.Gain, "the old map's EXP going is nothing the log counts")
	assert.Equal(t, mapTestB, snap.Log.NumbersMap)
	assert.False(t, snap.MesosKnown, "the mesos start over too")
	assert.Zero(t, snap.MesosGained)
	assert.Equal(t, epoch+1, snap.Log.Mesos.Epoch)

	snap = mapTestGain(s, clock, 3*time.Second).snap

	assert.Equal(t, int64(100), snap.ExpGained)
	assert.Equal(t, 3*time.Second, snap.Elapsed)
	assert.Equal(t, 30, snap.Level)

	req, ok := s.exp.Requirement()
	assert.True(t, ok)
	assert.Equal(t, need30, req)

	// "after pressing Pause, it stays paused"
	s.Pause(clock.now)
	gains(s, clock, 6.5)

	assert.False(t, s.exp.Running())
	assert.False(t, s.on)
	assert.Equal(t, int64(100), s.exp.Gained())
}

// "No Reset: farming across maps keeps one set of numbers".
func TestSessionMapNoResetKeepsTheNumbers(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15)

	s.SetNoReset(true, clock.now)
	s.Start(clock.now)
	gains(s, clock, 30)
	mapTestMesos(s, clock, 150000)

	gained := s.exp.Gained()
	epoch := s.meso.ForLog().Epoch

	// "No Reset: another map doesn't pause"
	res := mapTestSee(s, clock, mapTestB)

	assert.False(t, res.Paused)
	assert.Equal(t, waitNone, s.waiting)
	assert.True(t, s.exp.Running())
	assert.Equal(t, mapTestB, s.mapName)

	// "...and the numbers carry on there"
	gains(s, clock, 9.5)

	assert.Equal(t, gained+300, s.exp.Gained())
	assert.False(t, s.meso.Stale())

	value, known := s.meso.Value()
	assert.True(t, known)
	assert.Equal(t, int64(150000), value)

	// "...and back again"
	mapTestSee(s, clock, mapTestA)
	gains(s, clock, 6.5)

	assert.Equal(t, waitNone, s.waiting)
	assert.Equal(t, gained+500, s.exp.Gained())
	assert.Equal(t, mapTestA, s.mapName)

	// "No Reset still pauses when idle"
	idle(s, clock, 20)

	assert.Equal(t, waitIdle, s.waiting)
	assert.False(t, s.exp.Running())

	// "...a map change while idle makes the mesos count stale (a shop
	// trip may follow), still no new numbers"
	gained = s.exp.Gained()

	mapTestSee(s, clock, mapTestB)

	assert.True(t, s.meso.Stale())
	assert.Equal(t, gained, s.exp.Gained())
	assert.Equal(t, waitIdle, s.waiting)
	assert.Equal(t, mapTestB, s.mapName)

	// "...EXP on the other map carries on from the same numbers"
	gains(s, clock, 6.5)

	assert.Equal(t, waitNone, s.waiting)
	assert.True(t, s.exp.Running())
	assert.Equal(t, gained+100, s.exp.Gained())
	assert.Equal(t, epoch, s.meso.ForLog().Epoch, "and the mesos were never reset")

	// "No Reset: a hidden map name doesn't pause"
	s.mapBlind(clock.now)

	assert.Equal(t, waitNone, s.waiting)
	assert.True(t, s.exp.Running())
	assert.Empty(t, s.here)

	// "without No Reset, another map pauses (as before)"
	s = mapTestSession(t, clock, 15)
	s.Start(clock.now)
	gains(s, clock, 10)

	gained = s.exp.Gained()

	mapTestSee(s, clock, mapTestB)
	require.Equal(t, waitMap, s.waiting)

	// "...switched on then, the next EXP carries on without new numbers"
	s.SetNoReset(true, clock.now)
	gains(s, clock, 6.5)

	assert.True(t, s.exp.Running())
	assert.Equal(t, gained+100, s.exp.Gained())
	assert.Equal(t, mapTestB, s.mapName)
}

// SetNoReset says what it did in the status line for a few seconds, once,
// and the snapshot carries the switch.
func TestSessionMapSetNoResetSaysSo(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15)
	s.Start(clock.now)
	gains(s, clock, 9.5)

	snap := s.Snapshot(clock.now)
	assert.False(t, snap.NoReset)
	assert.False(t, snap.Log.NoReset)

	at := clock.now
	s.SetNoReset(true, at)

	snap = s.Snapshot(at)
	assert.True(t, snap.NoReset)
	assert.True(t, snap.Log.NoReset)
	assert.Equal(t, "No Reset is on: changing maps or going AFK won't start new numbers.", snap.Detail)
	assert.Equal(t, valobj.StateTracking, snap.State)

	rules := DefaultRules().Session
	last := at.Add(time.Duration(rules.NoResetNoteSeconds*float64(time.Second)) - time.Millisecond)

	assert.Contains(t, s.Snapshot(last).Detail, "No Reset is on")
	assert.NotContains(t, s.Snapshot(last.Add(time.Millisecond)).Detail, "No Reset")

	// Switched to what it already is: nothing is said again.
	later := at.Add(time.Minute)
	s.SetNoReset(true, later)
	assert.NotContains(t, s.Snapshot(later).Detail, "No Reset")

	s.SetNoReset(false, later)

	snap = s.Snapshot(later)
	assert.False(t, snap.NoReset)
	assert.False(t, snap.Log.NoReset)
	assert.Equal(t, "No Reset is off: a new map starts new numbers again.", snap.Detail)
}

// "a shop room has its own map
// name: going in pauses, coming back carries on, and the mesos stay put".
func TestSessionMapShopRoomWithItsOwnName(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15)

	s.Start(clock.now)
	gains(s, clock, 10)
	mapTestMesos(s, clock, 150000)

	// "entering a shop room pauses and makes the count stale"
	mapTestSee(s, clock, mapTestRoom)

	assert.Equal(t, waitMap, s.waiting)
	assert.True(t, s.meso.Stale())
	// "...and what was earned before leaving is only banked by a window,
	// not the inventory"
	assert.False(t, s.meso.bankInventory)
	assert.True(t, s.meso.bankWindow)

	// "coming out carries on without resetting the mesos"
	mapTestSee(s, clock, mapTestA)
	gains(s, clock, 6.5)

	assert.True(t, s.exp.Running())

	value, known := s.meso.Value()
	assert.True(t, known)
	assert.Equal(t, int64(150000), value)
}

// A room whose minimap shows no name at all: the look reads no map and says
// why. The session stays on its map and keeps counting; the log is told the
// name is out of sight, so that it holds back.
func TestSessionMapRoomWithoutAName(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15)

	s.Start(clock.now)
	mapTestHunt(s, clock, 12, time.Time{})
	require.Equal(t, int64(400), s.exp.Gained())

	lost := clock.now

	for range 20 {
		now := clock.step()
		trusted, _ := s.exp.Trusted()

		r := expReading(trusted.Exp + 10)
		r.MapSeenAt = lost
		r.MapNote = "Can't see the map name. Is the minimap open?"

		s.Observe(r, now)
	}

	snap := s.Snapshot(clock.now)

	assert.Equal(t, waitNone, s.waiting)
	assert.Equal(t, valobj.StateTracking, snap.State)
	assert.Equal(t, int64(600), snap.ExpGained, "EXP still counts in there")
	assert.Equal(t, mapTestA, snap.Map, "the last name read stays")
	assert.Equal(t, mapTestA, snap.Log.Map)
	assert.Equal(t, mapTestA, snap.Log.NumbersMap)
	assert.True(t, snap.MapHidden)
	assert.True(t, snap.Log.Hidden)
	assert.True(t, snap.Log.Running)
	assert.Contains(t, snap.Detail, "\nCan't see the map name. Is the minimap open?")

	// A look whose note is gone takes it off the status line.
	snap = mapTestGain(s, clock, 500*time.Millisecond).snap
	assert.NotContains(t, snap.Detail, "Is the minimap open?")
}

// While no map name was ever read there is no map to lose: nothing is
// hidden, and nothing pauses however long it lasts.
func TestSessionMapNeverReadNeverPauses(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := sessionAt(t, clock, 15)

	s.Start(clock.now)
	mapTestHunt(s, clock, 60, testTime().Add(-time.Hour))

	snap := s.Snapshot(clock.now)

	assert.Equal(t, waitNone, s.waiting)
	assert.True(t, s.exp.Running())
	assert.Equal(t, int64(2000), snap.ExpGained)
	assert.False(t, snap.MapHidden)
	assert.False(t, snap.Log.Hidden)
	assert.Empty(t, snap.Map)
	assert.Empty(t, snap.Log.Map)
	assert.Empty(t, snap.Log.MapRead)
	assert.Empty(t, snap.Log.NumbersMap)
	assert.NotContains(t, snap.Detail, "minimap")

	// The first name read is the map the numbers are for.
	res := mapTestSee(s, clock, mapTestB)

	assert.False(t, res.Paused)
	assert.Equal(t, waitNone, s.waiting)
	assert.Equal(t, mapTestB, s.mapName)
	assert.Equal(t, int64(2000), s.exp.Gained())
}

// "a manual Pause on the grinding
// map lets the inventory bank what came before ... but not after walking to
// another map". Pause tells the mesos tracker which it is.
func TestSessionMapPauseKnowsTheMap(t *testing.T) {
	// started is a session that ran for ten seconds on mapTestA with the
	// mesos count read.
	started := func(t *testing.T, clock *sessionClock) *Session {
		t.Helper()

		s := mapTestSession(t, clock, 15)
		s.Start(clock.now)
		gains(s, clock, 10)
		mapTestMesos(s, clock, 150000)

		return s
	}

	t.Run("on the map the numbers are for", func(t *testing.T) {
		clock := &sessionClock{now: testTime()}
		s := started(t, clock)

		s.Pause(clock.now)

		assert.False(t, s.on)
		assert.Equal(t, waitNone, s.waiting)
		assert.False(t, s.exp.Running())
		assert.True(t, s.meso.Stale())
		assert.True(t, s.meso.bankInventory)
		assert.True(t, s.meso.bankWindow)

		// "...but not after walking to another map"
		mapTestSee(s, clock, mapTestTown)

		assert.False(t, s.meso.bankInventory)
		assert.True(t, s.meso.bankWindow, "a window still banks it")
		assert.Equal(t, mapTestA, s.mapName, "paused, the numbers stay where they are")
	})

	t.Run("back on the map after pausing, the inventory is not trusted again", func(t *testing.T) {
		clock := &sessionClock{now: testTime()}
		s := started(t, clock)

		s.Pause(clock.now)
		mapTestSee(s, clock, mapTestTown)
		mapTestSee(s, clock, mapTestA)

		assert.False(t, s.meso.bankInventory)
	})

	t.Run("pressed on another map, after leaving", func(t *testing.T) {
		clock := &sessionClock{now: testTime()}
		s := started(t, clock)

		mapTestSee(s, clock, mapTestB)
		require.Equal(t, waitMap, s.waiting)

		s.Pause(clock.now)

		assert.Equal(t, waitNone, s.waiting)
		assert.True(t, s.meso.Stale())
		assert.False(t, s.meso.bankInventory)
		assert.True(t, s.meso.bankWindow)
	})

	t.Run("while the map is not known it is taken for the same one", func(t *testing.T) {
		clock := &sessionClock{now: testTime()}

		// No map name was ever read.
		s := sessionAt(t, clock, 15)
		s.Start(clock.now)
		gains(s, clock, 10)
		mapTestMesos(s, clock, 150000)
		s.Pause(clock.now)

		assert.True(t, s.meso.bankInventory)

		// The minimap's name went out of sight: where the character is,
		// is not known.
		s = started(t, clock)
		s.mapBlind(clock.now)
		require.Equal(t, waitBlind, s.waiting)

		s.Pause(clock.now)

		assert.True(t, s.meso.bankInventory)
	})

	t.Run("without a mesos count there is nothing to bank", func(t *testing.T) {
		clock := &sessionClock{now: testTime()}
		s := mapTestSession(t, clock, 15)
		s.Start(clock.now)
		gains(s, clock, 10)

		s.Pause(clock.now)

		assert.False(t, s.meso.Stale())
		assert.False(t, s.meso.bankInventory)
	})
}

// "an idle pause and then leaving
// the map makes the mesos count stale".
func TestSessionMapIdleThenLeavingMakesTheMesosStale(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15)

	s.Start(clock.now)
	mapTestMesos(s, clock, 100000)
	gains(s, clock, 30)

	clock.now = clock.now.Add(20 * time.Second)
	s.Observe(nil, clock.now)

	require.Equal(t, waitIdle, s.waiting)
	require.False(t, s.meso.Stale())

	mapTestSee(s, clock, mapTestTown)

	assert.Equal(t, waitMap, s.waiting)
	assert.True(t, s.meso.Stale())
}

// "the minimap's name can't be seen: pause rather than log under an old
// map name".
func TestSessionMapBlindPauses(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15)

	s.Start(clock.now)
	gains(s, clock, 12)

	gained := s.exp.Gained()

	// "when the minimap's name has been out of sight, it pauses"
	s.mapBlind(clock.now)

	assert.Equal(t, waitBlind, s.waiting)
	assert.False(t, s.exp.Running())
	assert.Empty(t, s.here)

	// "...and EXP that comes in meanwhile doesn't restart it (it could be
	// another map)"
	gains(s, clock, 12)

	assert.Equal(t, waitBlind, s.waiting)
	assert.False(t, s.exp.Running())
	assert.Equal(t, gained, s.exp.Gained())

	snap := s.Snapshot(clock.now)
	assert.Equal(t, valobj.StatePaused, snap.State)
	assert.Equal(t, "Paused: the minimap's name can't be seen, so it can't tell which map you're on. It carries on when the minimap is back.", snap.Detail)

	// "...seeing the same map again lets the usual rule carry on"
	mapTestSee(s, clock, mapTestA)
	assert.Equal(t, waitMap, s.waiting)

	// "...at the next EXP gain"
	gains(s, clock, 6.5)

	assert.True(t, s.exp.Running())
	assert.Equal(t, waitNone, s.waiting)
	assert.Equal(t, mapTestA, s.mapName)
	assert.Equal(t, gained+100, s.exp.Gained())

	// "...but a different map starts from zero"
	s.mapBlind(clock.now)
	mapTestSee(s, clock, mapTestB)
	gains(s, clock, 6.5)

	assert.Equal(t, mapTestB, s.mapName)
	assert.Equal(t, int64(100), s.exp.Gained())

	// "with Start never pressed, nothing pauses"
	s = mapTestSession(t, clock, 15)
	s.mapBlind(clock.now)

	assert.Equal(t, waitNone, s.waiting)

	// "paused by being idle, then blind: it waits for the minimap too"
	s = mapTestSession(t, clock, 15)
	s.Start(clock.now)
	gains(s, clock, 12)
	idle(s, clock, 40)
	require.Equal(t, waitIdle, s.waiting)

	s.mapBlind(clock.now)

	assert.Equal(t, waitBlind, s.waiting)

	// Blind already: nothing more happens.
	s.mapBlind(clock.now)
	assert.Equal(t, waitBlind, s.waiting)
}

// The same through the looks: the minimap's info box out of sight for
// Rules.Session.MapHiddenSeconds is said and holds the log back, and for
// Rules.Session.MapBlindSeconds (45) pauses; the name read again brings it
// back.
func TestSessionMapHiddenThenBlindThenBack(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15)

	// Not started: nothing is hidden however long the box is gone.
	mapTestHunt(s, clock, 6, testTime().Add(-time.Hour))

	snap := s.Snapshot(clock.now)
	assert.False(t, snap.MapHidden)
	assert.False(t, snap.Log.Hidden)
	assert.Equal(t, waitNone, s.waiting)

	s.Start(clock.now)
	mapTestHunt(s, clock, 12, time.Time{})

	snap = s.Snapshot(clock.now)
	assert.False(t, snap.MapHidden)
	assert.NotContains(t, snap.Detail, "minimap")

	// The box goes out of sight.
	lost := clock.now

	mapTestHunt(s, clock, 3, lost)

	snap = s.Snapshot(clock.now)
	assert.False(t, snap.MapHidden, "three seconds exactly is not yet more than three")

	mapTestHunt(s, clock, 0.5, lost)

	snap = s.Snapshot(clock.now)
	assert.True(t, snap.MapHidden)
	assert.True(t, snap.Log.Hidden)
	assert.True(t, snap.Log.Running, "still tracking")
	assert.Equal(t, mapTestA, snap.Map)
	assert.Equal(t, "Tracking your EXP.\nCan't see the minimap's name. Still tracking; it pauses if this lasts 45 seconds.", snap.Detail)

	mapTestHunt(s, clock, 41.5, lost)
	require.Equal(t, 45*time.Second, clock.now.Sub(lost))

	gained := s.exp.Gained()

	assert.Equal(t, waitNone, s.waiting, "45 seconds exactly is not yet more than 45")
	assert.True(t, s.exp.Running())
	assert.Equal(t, int64(400+100+1300), gained, "what came in meanwhile counted")

	// One look later it pauses.
	res := s.Observe(func() *valobj.Reading {
		r := expReading(60000 + gained)
		r.MapSeenAt = lost

		return r
	}(), clock.step())

	assert.True(t, res.Paused)
	assert.Equal(t, waitBlind, s.waiting)
	assert.False(t, s.exp.Running())
	assert.Empty(t, s.here)
	assert.Equal(t, mapTestA, s.mapName)

	snap = s.Snapshot(clock.now)
	assert.Equal(t, valobj.StatePaused, snap.State)
	assert.True(t, snap.Started)
	assert.True(t, snap.MapHidden)
	assert.True(t, snap.Log.Hidden)
	assert.False(t, snap.Log.Running)
	assert.Equal(t, mapTestA, snap.Map)
	assert.Equal(t, "Paused: the minimap's name can't be seen, so it can't tell which map you're on. It carries on when the minimap is back.", snap.Detail)

	// EXP that comes in meanwhile does not restart it.
	mapTestHunt(s, clock, 12, lost)

	assert.Equal(t, waitBlind, s.waiting)
	assert.Equal(t, gained, s.exp.Gained())

	// The box is back and the name is read again: the same map.
	back := clock.step()
	trusted, _ := s.exp.Trusted()

	r := expReading(trusted.Exp)
	r.Map, r.MapRead, r.MapSeenAt = mapTestA, mapTestA, back

	s.Observe(r, back)

	assert.Equal(t, waitMap, s.waiting)
	assert.Equal(t, mapTestA, s.here)

	snap = s.Snapshot(back)
	assert.False(t, snap.MapHidden)
	assert.False(t, snap.Log.Hidden)
	assert.Contains(t, snap.Detail, "\nThe minimap's name is back.")

	// The next EXP gain carries on, with the numbers it had.
	mapTestHunt(s, clock, 6.5, time.Time{})

	assert.Equal(t, waitNone, s.waiting)
	assert.True(t, s.exp.Running())
	assert.Equal(t, gained+100, s.exp.Gained())

	snap = s.Snapshot(clock.now)
	assert.Equal(t, "Tracking your EXP.", snap.Detail, "the note is gone after a few seconds")
}

// Towns come from the injected map list: the snapshot and the log's feed
// say so, and the status line ("In a town: nothing is logged here.").
func TestSessionMapTownComesFromTheInjectedMaps(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15, WithMaps(mapTestMaps()))

	s.Start(clock.now)
	gains(s, clock, 9.5)

	snap := s.Snapshot(clock.now)
	assert.False(t, snap.Town)
	assert.False(t, snap.Log.Town)
	assert.NotContains(t, snap.Detail, "town")

	// Walking into town leaves the map: it pauses, and it is a town.
	mapTestSee(s, clock, mapTestTown)

	snap = s.Snapshot(clock.now)
	assert.Equal(t, waitMap, s.waiting)
	assert.True(t, snap.Town)
	assert.True(t, snap.Log.Town)
	assert.False(t, snap.Log.Running)
	assert.Equal(t, mapTestTown, snap.Map)
	assert.Contains(t, snap.Detail, "\nIn a town: nothing is logged here.")

	// A room with the town's name in its own is no town.
	mapTestSee(s, clock, mapTestRoom)

	snap = s.Snapshot(clock.now)
	assert.False(t, snap.Town)
	assert.False(t, snap.Log.Town)
	assert.NotContains(t, snap.Detail, "In a town")

	// With No Reset a town does not pause; it is a town all the same, and
	// the feed says both, so that the log leaves the EXP gained there out.
	s = mapTestSession(t, clock, 15, WithMaps(mapTestMaps()))
	s.SetNoReset(true, clock.now)
	s.Start(clock.now)
	gains(s, clock, 9.5)
	mapTestSee(s, clock, mapTestTown)

	snap = mapTestGain(s, clock, 3*time.Second).snap

	assert.True(t, snap.Town)
	assert.True(t, snap.Log.Town)
	assert.True(t, snap.Log.Running)
	assert.Equal(t, int64(100), snap.Log.Gain)
	assert.Equal(t, mapTestTown, snap.Log.Map)

	// Without a map list no map is a town.
	s = mapTestSession(t, clock, 15)
	s.Start(clock.now)
	mapTestSee(s, clock, mapTestTown)

	snap = s.Snapshot(clock.now)
	assert.False(t, snap.Town)
	assert.False(t, snap.Log.Town)
}

// "Log this run" switched off keeps the run out of the log: the feed says
// Skip and counts no gain. It switches itself on again when the session
// pauses by itself, because the run is over; pressed while already paused
// it is for the next run. A Reset switches it on too.
func TestSessionMapLogThisRunOffAndOn(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15)

	s.Start(clock.now)
	gains(s, clock, 9.5)

	snap := s.Snapshot(clock.now)
	assert.True(t, snap.LogRun)
	assert.False(t, snap.Log.Skip)

	s.SetLogRun(false, clock.now)

	snap = s.Snapshot(clock.now)
	assert.False(t, snap.LogRun)
	assert.True(t, snap.Log.Skip)
	assert.Equal(t, "This run won't be logged. Logging turns back on when you leave the map or stop getting EXP.", snap.Detail)

	// EXP still counts for the session; the log is given none of it.
	before := snap.ExpGained

	look := mapTestGain(s, clock, 2500*time.Millisecond)
	res, snap := look.res, look.snap

	assert.True(t, res.Counted)
	assert.Equal(t, before+100, snap.ExpGained)
	assert.Zero(t, snap.Log.Gain)
	assert.True(t, snap.Log.Skip)
	assert.True(t, snap.Log.Running)

	// After the note about the switch the status line keeps saying it.
	gains(s, clock, 9)
	assert.Equal(t, "Tracking your EXP. Not logging this run.", s.Snapshot(clock.now).Detail)

	// Switched on again by hand.
	s.SetLogRun(true, clock.now)

	snap = s.Snapshot(clock.now)
	assert.True(t, snap.LogRun)
	assert.False(t, snap.Log.Skip)
	assert.Equal(t, "Logging this run again.", snap.Detail)

	snap = mapTestGain(s, clock, 3*time.Second).snap
	assert.Equal(t, int64(100), snap.Log.Gain)

	// Switching to what it already is says nothing.
	later := clock.now.Add(20 * time.Second)
	s.SetLogRun(true, later)
	assert.NotContains(t, s.Snapshot(later).Detail, "Logging this run again.")

	// Off, and the session pauses by itself (no EXP): on again.
	s.SetLogRun(false, clock.now)
	idle(s, clock, 20)

	require.Equal(t, waitIdle, s.waiting)

	snap = s.Snapshot(clock.now)
	assert.True(t, snap.LogRun)
	assert.False(t, snap.Log.Skip)

	// Switched off while it is paused by itself: that is for the next
	// run, which is the one that starts at the next gain.
	s.SetLogRun(false, clock.now)
	gains(s, clock, 3.5)

	require.Equal(t, waitNone, s.waiting)
	assert.False(t, s.Snapshot(clock.now).LogRun)

	snap = mapTestGain(s, clock, 3*time.Second).snap

	assert.Zero(t, snap.Log.Gain)
	assert.True(t, snap.Log.Skip)

	// That run ends by leaving the map: on again.
	mapTestSee(s, clock, mapTestB)

	require.Equal(t, waitMap, s.waiting)
	assert.True(t, s.Snapshot(clock.now).LogRun)

	// Pause by hand leaves the switch alone; Reset switches it on.
	s.SetLogRun(false, clock.now)
	s.Pause(clock.now)
	assert.False(t, s.Snapshot(clock.now).LogRun)

	s.Start(clock.now)
	assert.False(t, s.Snapshot(clock.now).LogRun)

	s.Reset()

	snap = s.Snapshot(clock.now)
	assert.True(t, snap.LogRun)
	assert.False(t, snap.Log.Skip)
}

// After a map of the log was renamed the session's names go through the
// rename, so the renamed map is not taken for a new one. The
// name as it was read stays.
func TestSessionMapRenameMaps(t *testing.T) {
	const renamed string = "Fern Gully"

	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15)

	s.Start(clock.now)
	gains(s, clock, 9.5)

	var asked []string

	rename := func(name string) string {
		asked = append(asked, name)

		if name == mapTestA {
			return renamed
		}

		return name
	}

	s.RenameMaps(rename)

	// The name shown, the map the numbers are for and the map the
	// character is on.
	assert.Equal(t, []string{mapTestA, mapTestA, mapTestA}, asked)
	assert.Equal(t, renamed, s.mapName)
	assert.Equal(t, renamed, s.here)

	snap := s.Snapshot(clock.now)
	assert.Equal(t, renamed, snap.Map)
	assert.Equal(t, renamed, snap.Log.Map)
	assert.Equal(t, renamed, snap.Log.NumbersMap)
	assert.Equal(t, mapTestA, snap.Log.MapRead, "as it was read")

	// The next look reads the old name, which the Watch hands over under
	// the new one: the same map, nothing pauses.
	trusted, _ := s.exp.Trusted()

	r := expReading(trusted.Exp)
	r.Map, r.MapRead = renamed, mapTestA

	res := s.Observe(r, clock.now)

	assert.False(t, res.Paused)
	assert.Equal(t, waitNone, s.waiting)
	assert.True(t, s.exp.Running())

	// Away from the map: each name is renamed by itself.
	mapTestSee(s, clock, mapTestB)
	asked = nil

	s.RenameMaps(func(name string) string {
		asked = append(asked, name)

		if name == mapTestB {
			return mapTestRoom
		}

		return name
	})

	assert.Equal(t, []string{mapTestB, renamed, mapTestB}, asked)
	assert.Equal(t, renamed, s.mapName)
	assert.Equal(t, mapTestRoom, s.here)
	assert.Equal(t, mapTestRoom, s.Snapshot(clock.now).Map)

	// A name that is not known is not asked about: no map read yet, and
	// where the character is while the minimap's name is out of sight.
	asked = nil

	bare := sessionAt(t, clock, 15)
	bare.RenameMaps(rename)
	assert.Empty(t, asked)

	s.mapBlind(clock.now)
	s.RenameMaps(rename)
	assert.Equal(t, []string{mapTestRoom, renamed}, asked)
	assert.Empty(t, s.here)
}

// What the farming log takes from every look (Snapshot.Log): the session's
// side of the log's gains and of its ticking.
func TestSessionMapLogFeed(t *testing.T) {
	clock := &sessionClock{now: testTime()}

	rules := DefaultRules()
	rules.Session.GapSeconds = 15

	s := NewSession(rules, testLevels())

	// Nothing read yet.
	feed := s.Snapshot(clock.now).Log
	assert.Equal(t, valobj.LogFeed{GapSeconds: 15, Mesos: valobj.LogMesos{}}, feed)

	// The map as the log names it, and as it was read; the class.
	first := expReading(60000)
	first.Map, first.MapRead, first.Job = mapTestA, "Mossy Hollow Il", "Bandit"

	s.Observe(first, clock.now)
	s.Observe(expReading(60000), clock.now)

	feed = s.Snapshot(clock.now).Log
	assert.False(t, feed.Running)
	assert.False(t, feed.Skip)
	assert.Zero(t, feed.Gain)
	assert.Equal(t, mapTestA, feed.Map)
	assert.Equal(t, "Mossy Hollow Il", feed.MapRead)
	assert.Empty(t, feed.NumbersMap, "no numbers before Start")
	assert.Equal(t, 30, feed.Level)
	assert.Equal(t, "Bandit", feed.Job, "kept from the look that read it")
	assert.Zero(t, feed.Party, "the party size is not read yet")
	assert.False(t, feed.Estimated)
	assert.False(t, feed.Hidden)
	assert.False(t, feed.Town)
	assert.False(t, feed.NoReset)

	// EXP that comes in before Start is not the log's.
	snap := mapTestGain(s, clock, 3*time.Second).snap
	assert.Zero(t, snap.Log.Gain)
	assert.False(t, snap.Log.Running)

	s.Start(clock.now)

	feed = s.Snapshot(clock.now).Log
	assert.True(t, feed.Running)
	assert.Zero(t, feed.Gain)
	assert.Equal(t, mapTestA, feed.NumbersMap)

	// The EXP a look counted, at that look only.
	look := mapTestGain(s, clock, 3*time.Second)
	res, snap := look.res, look.snap

	assert.True(t, res.Counted)
	assert.Equal(t, int64(100), snap.Log.Gain)
	assert.True(t, snap.Log.Running)

	s.Observe(expReading(60200), clock.step())
	assert.Zero(t, s.Snapshot(clock.now).Log.Gain, "a look that saw no change")

	snap = mapTestGain(s, clock, 2500*time.Millisecond).snap
	assert.Equal(t, int64(100), snap.Log.Gain)

	s.Observe(nil, clock.step())
	assert.Zero(t, s.Snapshot(clock.now).Log.Gain, "a look without a picture")

	// A map read without its own "as read" is read as it is named.
	mapTestSee(s, clock, mapTestA)
	assert.Equal(t, mapTestA, s.Snapshot(clock.now).Log.MapRead)

	// The mesos tracker's numbers ride along.
	mapTestMesos(s, clock, 150000)

	feed = s.Snapshot(clock.now).Log
	assert.Equal(t, s.meso.ForLog(), feed.Mesos)
	assert.True(t, feed.Mesos.Known)
	assert.Equal(t, clock.now, feed.Mesos.SeenAt)

	// Paused by itself: not running, and the gain that carries on is not
	// counted.
	idle(s, clock, 20)

	feed = s.Snapshot(clock.now).Log
	assert.False(t, feed.Running)
	assert.Zero(t, feed.Gain)

	look = mapTestGain(s, clock, time.Second)
	res, snap = look.res, look.snap

	assert.True(t, res.Resumed)
	assert.True(t, snap.Log.Running)
	assert.Zero(t, snap.Log.Gain)

	snap = mapTestGain(s, clock, 3*time.Second).snap
	assert.Equal(t, int64(100), snap.Log.Gain)

	// Paused by hand: not running.
	s.Pause(clock.now)

	snap = mapTestGain(s, clock, 3*time.Second).snap
	assert.False(t, snap.Log.Running)
	assert.Zero(t, snap.Log.Gain)

	// The gap setting is the log's too.
	s.SetGap(40)
	assert.InDelta(t, 40.0, s.Snapshot(clock.now).Log.GapSeconds, 0)

	// A Reset forgets the map: it is read again.
	s.Reset()

	feed = s.Snapshot(clock.now).Log
	assert.Empty(t, feed.Map)
	assert.Empty(t, feed.MapRead)
	assert.Empty(t, feed.NumbersMap)
	assert.False(t, feed.Running)
}

// A misread the tracker counted and then took back reaches the log as a
// negative gain, so that what the log counted adds up to what the session
// did.
func TestSessionMapLogFeedTakesAMisreadBack(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15)

	s.Start(clock.now)

	// 3% of the level too high, twice, then the real number and a kill
	// (moved to 60,000).
	readings := []int64{62871, 62871, 60000, 60100}

	var (
		sum      int64
		negative bool
	)

	for i := range readings {
		s.Observe(expReading(readings[i]), clock.step())

		gain := s.Snapshot(clock.now).Log.Gain
		sum += gain
		negative = negative || gain < 0
	}

	assert.Equal(t, int64(100), s.exp.Gained())
	assert.Equal(t, s.exp.Gained(), sum)
	assert.True(t, negative, "the misread's gain was taken back")
}

// On a bar that shows only its percentage the EXP is an estimate, and the
// feed says so.
func TestSessionMapLogFeedSaysEstimated(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := newSession(15)

	for range 2 {
		s.Observe(pctReading(50.0, 30, 0), clock.now)
	}

	s.Start(clock.now)

	clock.now = clock.now.Add(3 * time.Second)
	s.Observe(pctReading(50.1, 30, 0), clock.now)

	feed := s.Snapshot(clock.now).Log
	assert.True(t, feed.Estimated)
	assert.True(t, feed.Running)
	assert.Positive(t, feed.Gain)
	assert.Equal(t, 30, feed.Level)
}
