package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// sessionClock is the tests' fake clock: it moves in half-second steps.
type sessionClock struct {
	now time.Time
}

func (c *sessionClock) step() time.Time {
	c.now = c.now.Add(500 * time.Millisecond)

	return c.now
}

// expReading is a clean look at a level 30 bar showing e.
func expReading(e int64) *valobj.Reading {
	return &valobj.Reading{ExpStatus: valobj.LookOK, Exp: valobj.ExpReading{Exp: e, Percent: shown(e, need30)}}
}

// sessionAt is a session with the given gap that has learned the level (30)
// from two clean readings of 60,000, not started.
func sessionAt(t *testing.T, clock *sessionClock, gap float64) *Session {
	t.Helper()

	rules := DefaultRules()
	rules.Session.GapSeconds = gap

	s := NewSession(rules, testLevels())

	for range 2 {
		s.Observe(expReading(60000), clock.now)
	}

	req, ok := s.exp.Requirement()
	require.True(t, ok)
	require.Equal(t, need30, req)

	return s
}

// gains is kills worth 100 EXP every three seconds, the clock moving in
// half-second steps. A look without a reading runs the idle rule at every
// step.
func gains(s *Session, clock *sessionClock, seconds float64) {
	end := clock.now.Add(time.Duration(seconds * float64(time.Second)))
	next := clock.now.Add(3 * time.Second)

	for clock.now.Before(end) {
		now := clock.step()

		if !now.Before(next) {
			next = next.Add(3 * time.Second)

			trusted, _ := s.exp.Trusted()
			s.Observe(expReading(trusted.Exp+100), now)

			continue
		}

		s.Observe(nil, now)
	}
}

// idle is looks that see no change for the given seconds.
func idle(s *Session, clock *sessionClock, seconds float64) {
	end := clock.now.Add(time.Duration(seconds * float64(time.Second)))

	for clock.now.Before(end) {
		s.Observe(nil, clock.step())
	}
}

func TestSessionIsThePort(t *testing.T) {
	var session ports.Session = NewSession(DefaultRules(), testLevels())

	assert.NotNil(t, session)
}

// Pausing, as far as EXP goes: the idle pause, carrying on, Pause, and the
// gap setting.
func TestSessionPausesByItselfAndCarriesOn(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := sessionAt(t, clock, 15)

	s.Start(clock.now)
	gains(s, clock, 30)

	assert.Equal(t, int64(1000), s.exp.Gained())
	assert.True(t, s.exp.Running())

	idle(s, clock, 40)

	// "no EXP for 15 s pauses by itself, without counting the idle time"
	assert.Equal(t, waitIdle, s.waiting)
	assert.False(t, s.exp.Running())
	assert.InDelta(t, 30, s.exp.Elapsed(clock.now).Seconds(), 0.6)

	snap := s.Snapshot(clock.now)
	assert.Equal(t, valobj.StatePaused, snap.State)
	assert.Equal(t, "Paused", snap.Status)
	assert.Contains(t, snap.Detail, "no EXP for 15 seconds")

	// "the next EXP gain carries on (the gain that restarts it isn't
	// counted)"
	gains(s, clock, 3.5)

	assert.Equal(t, waitNone, s.waiting)
	assert.True(t, s.exp.Running())
	assert.Equal(t, int64(1000), s.exp.Gained())

	gains(s, clock, 6.5)
	assert.Equal(t, int64(1200), s.exp.Gained(), "and the ones after it count again")

	// "after pressing Pause, it stays paused"
	s.Pause(clock.now)
	gains(s, clock, 6.5)

	assert.False(t, s.exp.Running())
	assert.False(t, s.on)
	assert.Equal(t, int64(1200), s.exp.Gained())
	assert.Equal(t, waitNone, s.waiting)

	snap = s.Snapshot(clock.now)
	assert.Equal(t, valobj.StatePaused, snap.State)
	assert.Equal(t, "Paused. Press Resume to carry on.", snap.Detail)

	// Start again: the clock carries on, and so do the numbers.
	elapsed := s.exp.Elapsed(clock.now)
	s.Start(clock.now)
	gains(s, clock, 6.5)

	assert.Equal(t, int64(1400), s.exp.Gained())
	assert.InDelta(t, elapsed.Seconds()+6.5, s.exp.Elapsed(clock.now).Seconds(), 0.01)
}

// "the pause time can be changed in Settings (60 s: a 40 s break doesn't
// pause)"
func TestSessionGapIsARule(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := sessionAt(t, clock, 60)

	s.Start(clock.now)
	gains(s, clock, 9.5)
	idle(s, clock, 40)

	assert.True(t, s.exp.Running())
	assert.Equal(t, waitNone, s.waiting)
}

// "with Start never pressed, nothing pauses": the readings are followed and
// nothing is counted.
func TestSessionCountsNothingBeforeStart(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := sessionAt(t, clock, 15)

	snap := s.Snapshot(clock.now)
	assert.Equal(t, valobj.StateReady, snap.State)
	assert.Equal(t, "Ready", snap.Status)
	assert.Equal(t, "Ready. Press Start when you begin farming.", snap.Detail)
	assert.Equal(t, 30, snap.Level)
	assert.True(t, snap.ExpRead)
	assert.Equal(t, int64(60000), snap.Exp)
	assert.InDelta(t, 62.69, snap.Percent, 1e-9)

	gains(s, clock, 30)
	idle(s, clock, 40)

	assert.Equal(t, waitNone, s.waiting)
	assert.Zero(t, s.exp.Gained())
	assert.Zero(t, s.exp.Elapsed(clock.now))

	snap = s.Snapshot(clock.now)
	assert.Equal(t, valobj.StateReady, snap.State)
	assert.Equal(t, int64(61000), snap.Exp, "the bar is followed all the same")
}

// A gain that comes in the same look the gap runs out finds the session
// paused: it restarts the clock and is not counted.
func TestSessionGainAfterTheGapRestartsWithoutCounting(t *testing.T) {
	t0 := testTime()
	clock := &sessionClock{now: t0}
	s := sessionAt(t, clock, 15)

	s.Start(t0)

	res := s.Observe(expReading(60100), t0.Add(3*time.Second))
	assert.True(t, res.Counted)
	assert.False(t, res.Paused)

	res = s.Observe(expReading(60200), t0.Add(19*time.Second))

	assert.True(t, res.Paused, "16 s without a gain")
	assert.True(t, res.Resumed)
	assert.False(t, res.Counted)
	assert.True(t, res.Accepted)
	assert.Equal(t, int64(100), s.exp.Gained())
	assert.True(t, s.exp.Running())

	// The clock went back to the last gain (3 s) and started again at 19 s.
	assert.Equal(t, 3*time.Second, s.exp.Elapsed(t0.Add(19*time.Second)))
	assert.Equal(t, 4*time.Second, s.exp.Elapsed(t0.Add(20*time.Second)))
}

func TestSessionSnapshot(t *testing.T) {
	t0 := testTime()
	at := func(seconds float64) time.Time { return t0.Add(time.Duration(seconds * float64(time.Second))) }

	s := NewSession(DefaultRules(), testLevels())

	// Nothing read yet.
	snap := s.Snapshot(t0)
	assert.Equal(t, valobj.StateWaiting, snap.State)
	assert.Equal(t, "Reading your EXP bar", snap.Status)
	assert.Equal(t, "Looking for your EXP bar.", snap.Detail)
	assert.False(t, snap.ExpRead)
	assert.Zero(t, snap.Level)

	// One reading: shown, the level not known yet.
	res := s.Observe(expReading(60000), at(0))
	assert.Equal(t, valobj.ExpNoteCalibrating, res.Note)

	snap = s.Snapshot(at(0))
	assert.Equal(t, valobj.StateWaiting, snap.State)
	assert.Equal(t, "Found your EXP bar. Working out your level...", snap.Detail)
	assert.True(t, snap.ExpRead)
	assert.Equal(t, int64(60000), snap.Exp)

	s.Observe(expReading(60000), at(1.5))
	s.Start(at(1.5))

	snap = s.Snapshot(at(1.5))
	assert.Equal(t, valobj.StateTracking, snap.State)
	assert.Equal(t, "Tracking · Lv 30", snap.Status)
	assert.Equal(t, "Tracking your EXP.", snap.Detail)
	assert.False(t, snap.ExpPerHourKnown)
	assert.Zero(t, snap.ToLevel)

	// 357 EXP every 3 seconds for a minute.
	e := int64(60000)

	for sec := 4.5; sec <= 61.5; sec += 3 {
		e += 357
		s.Observe(expReading(e), at(sec))
	}

	snap = s.Snapshot(at(61.5))
	assert.Equal(t, int64(20*357), snap.ExpGained)
	assert.Equal(t, 60*time.Second, snap.Elapsed)
	assert.True(t, snap.ExpPerHourKnown)
	assert.InDelta(t, 20*357.0/60*3600, snap.ExpPerHour, 1e-6)
	assert.True(t, snap.ExpPerHourRecentKnown)
	assert.InDelta(t, 19*357.0/57*3600, snap.ExpPerHourRecent, 1e-6)
	assert.Equal(t, e, snap.Exp)
	assert.Equal(t, 30, snap.Level)

	// Time to level at the recent rate: the rest of the level over it.
	want := (need30 - float64(e)) / snap.ExpPerHourRecent * 3600
	assert.InDelta(t, want, snap.ToLevel.Seconds(), 0.001)

	// Dying: said for a while, and not taken off the gain.
	low := e - 9570
	s.Observe(expReading(low), at(63))
	res = s.Observe(expReading(low), at(64.5))

	assert.True(t, res.Died)
	assert.Equal(t, valobj.ExpNoteDied, res.Note)

	snap = s.Snapshot(at(64.5))
	assert.Equal(t, 1, snap.Deaths)
	assert.Equal(t, int64(20*357), snap.ExpGained)
	assert.Equal(t, "You died and lost 10.0% EXP. That isn't taken off your EXP/hr.", snap.Detail)

	snap = s.Snapshot(at(64.5 + 31))
	assert.NotContains(t, snap.Detail, "died")

	// Reset: everything is gone, the level included.
	s.Reset()

	snap = s.Snapshot(at(100))
	assert.Equal(t, valobj.StateWaiting, snap.State)
	assert.Zero(t, snap.ExpGained)
	assert.Zero(t, snap.Elapsed)
	assert.Zero(t, snap.Level)
	assert.False(t, snap.ExpRead)
	assert.False(t, s.on)
}

func TestSessionLevelUp(t *testing.T) {
	t0 := testTime()
	at := func(seconds float64) time.Time { return t0.Add(time.Duration(seconds * float64(time.Second))) }

	s := NewSession(DefaultRules(), testLevels())
	s.Start(t0)

	s.Observe(expReading(95500), at(0))
	s.Observe(expReading(95500), at(1.5))

	up := func(e int64) *valobj.Reading {
		return &valobj.Reading{ExpStatus: valobj.LookOK, Exp: valobj.ExpReading{Exp: e, Percent: shown(e, need31)}}
	}

	res := s.Observe(up(150), at(3))
	assert.Equal(t, valobj.ExpNoteLevelUpPending, res.Note)
	assert.False(t, res.LevelUp)

	res = s.Observe(up(150), at(4.5))
	assert.True(t, res.LevelUp)
	assert.True(t, res.Counted)

	snap := s.Snapshot(at(4.5))
	assert.Equal(t, 31, snap.Level)
	assert.Equal(t, 1, snap.LevelsGained)
	assert.Equal(t, int64(200+150), snap.ExpGained)
	assert.Equal(t, valobj.StateTracking, snap.State)
	assert.Equal(t, "Level up!", snap.Status)
	assert.Equal(t, "Level up! You're now Lv 31.", snap.Detail)

	snap = s.Snapshot(at(4.5 + 6))
	assert.Equal(t, "Tracking · Lv 31", snap.Status)
	assert.Equal(t, "Tracking your EXP.", snap.Detail)
}

// Readings the tracker keeps turning down: after five the status says so,
// after ten the bar is to be searched for again.
func TestSessionRejectionsRaiseAnAlertAndALookAgain(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := sessionAt(t, clock, 15)

	// A reading of another level's bar: it never fits level 30.
	wrong := &valobj.Reading{ExpStatus: valobj.LookOK, Exp: valobj.ExpReading{Exp: 60000, Percent: 20.0}}

	for i := 1; i <= 10; i++ {
		res := s.Observe(wrong, clock.step())

		assert.False(t, res.Accepted)
		assert.Equal(t, i == 10, res.LookAgain, "reading %d", i)

		snap := s.Snapshot(clock.now)

		switch {
		case i < 5:
			assert.Equal(t, valobj.StateReady, snap.State, "reading %d", i)
		case i < 10:
			assert.Equal(t, valobj.StateAlert, snap.State, "reading %d", i)
			assert.Equal(t, "Can't read the EXP bar", snap.Status)
			assert.Contains(t, snap.Detail, "Having trouble reading the EXP bar")
		default:
			assert.Equal(t, valobj.StateReady, snap.State, "the count starts again")
		}
	}

	// A reading that fits clears the count.
	for range 4 {
		s.Observe(wrong, clock.step())
	}

	res := s.Observe(expReading(60000), clock.step())
	assert.True(t, res.Accepted)
	assert.Zero(t, s.rejected)
}

// What a look could not read is said, and changes nothing else.
func TestSessionSaysWhyALookReadNothing(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := sessionAt(t, clock, 15)
	s.Start(clock.now)

	tests := []struct {
		name    string
		reading *valobj.Reading
		detail  string
	}{
		{"no bar", &valobj.Reading{ExpStatus: valobj.LookNotFound, ExpErr: &valobj.ErrBarNotFound{}}, "Can't find the EXP bar"},
		{"unclear", &valobj.Reading{ExpStatus: valobj.LookUnclear, ExpErr: &valobj.ErrUnclear{Part: "exp"}}, "can't read its numbers clearly"},
		{"a part that broke", &valobj.Reading{ExpErr: &valobj.ErrPartFailed{Part: "exp"}}, "went wrong"},
		{"no status at all", &valobj.Reading{}, "was not read"},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			res := s.Observe(tt.reading, clock.step())

			assert.Equal(t, valobj.ObserveResult{}, res)

			snap := s.Snapshot(clock.now)
			assert.Contains(t, snap.Detail, tt.detail)
			assert.Equal(t, valobj.StateTracking, snap.State, "the session carries on")
			assert.Equal(t, int64(60000), snap.Exp)
		})
	}

	// The next good look clears the message.
	s.Observe(expReading(60100), clock.step())
	assert.Equal(t, "Tracking your EXP.", s.Snapshot(clock.now).Detail)
	assert.Equal(t, int64(100), s.exp.Gained())

	// A frame that is not the client area is said beside whatever else.
	geometry := expReading(60200)
	geometry.FrameErr = &valobj.ErrFrameGeometry{Width: 1920, Height: 1108, Scale: 1.406, Nearest: 1.443}

	res := s.Observe(geometry, clock.step())
	assert.True(t, res.Counted, "the EXP reading itself stands")

	detail := s.Snapshot(clock.now).Detail
	assert.Contains(t, detail, "Tracking your EXP.")
	assert.Contains(t, detail, "not the game's exact area")
}

// A time to level too long to mean anything is left out.
func TestSessionToLevelHasALimit(t *testing.T) {
	t0 := testTime()
	s := NewSession(DefaultRules(), testLevels())
	s.Start(t0)

	s.Observe(expReading(1000), t0)
	s.Observe(expReading(1000), t0.Add(time.Second))
	s.Observe(expReading(1001), t0.Add(2*time.Second))

	// 1 EXP in ten hours: 94,699 to go would take a hundred years.
	snap := s.Snapshot(t0.Add(10 * time.Hour))
	require.True(t, snap.ExpPerHourKnown)
	assert.Zero(t, snap.ToLevel)
}

// The gap can be changed while the session runs (Settings > "Pause after no
// EXP for"), and the Snapshot says whether Start was pressed and what the
// level takes.
func TestSessionSetGapAndWhatTheSnapshotSays(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := sessionAt(t, clock, 15)

	snap := s.Snapshot(clock.now)
	assert.False(t, snap.Started)
	assert.Equal(t, need30, snap.ExpNeed)

	s.Start(clock.now)
	gains(s, clock, 9)
	s.SetGap(40)
	idle(s, clock, 30)

	snap = s.Snapshot(clock.now)
	assert.Equal(t, valobj.StateTracking, snap.State, "30 idle seconds are within the new gap")
	assert.True(t, snap.Started)

	idle(s, clock, 15)

	snap = s.Snapshot(clock.now)
	assert.Equal(t, valobj.StatePaused, snap.State)
	assert.True(t, snap.Started, "paused by itself, the session is still on")
	assert.Contains(t, snap.Detail, "no EXP for 40 seconds")

	s.SetGap(0)
	assert.Equal(t, 40.0, s.rules.GapSeconds, "a gap of nothing is ignored")

	s.Pause(clock.now)
	assert.False(t, s.Snapshot(clock.now).Started)

	fresh := NewSession(DefaultRules(), testLevels())
	assert.Zero(t, fresh.Snapshot(clock.now).ExpNeed)

	// A selected area that holds no bar says so.
	fresh.Observe(&valobj.Reading{ExpStatus: valobj.LookNotFound, ExpErr: &valobj.ErrBarNotFound{InArea: true}}, clock.now)
	assert.Contains(t, fresh.Snapshot(clock.now).Detail, "selected area")
}
