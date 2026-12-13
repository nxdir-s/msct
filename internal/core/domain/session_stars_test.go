package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// starsSeen is two looks (ConfirmLooks) at the Use tab with one stack of
// stars in slot 3, half a second apart, the EXP bar unchanged, with window
// open.
func starsSeen(s *Session, clock *sessionClock, count int, window valobj.MoneyWindow) {
	for range 2 {
		trusted, _ := s.exp.Trusted()
		r := expReading(trusted.Exp)
		r.Window = window

		if window == valobj.MoneyNone {
			r.Stars = starsAt(map[int]int{3: count}, nil)
		}

		s.Observe(r, clock.step())
	}
}

func TestSessionCountsTheStarsWhileSwitchedOn(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := sessionAt(t, clock, 15)

	// Off until the settings say otherwise.
	snap := s.Snapshot(clock.now)
	assert.False(t, snap.StarsOn)
	assert.False(t, snap.Log.Stars.Counted)

	s.SetStars(true)
	s.Start(clock.now)
	gains(s, clock, 10)

	starsSeen(s, clock, 700, valobj.MoneyNone)
	starsSeen(s, clock, 690, valobj.MoneyNone)

	snap = s.Snapshot(clock.now)
	assert.True(t, snap.StarsOn)
	require.True(t, snap.Log.Stars.Counted)
	assert.True(t, snap.Log.Stars.Known)
	assert.Equal(t, int64(10), snap.Log.Stars.Used)
	assert.Equal(t, clock.now, snap.Log.Stars.SeenAt)

	// A shop: what changes there is no usage.
	starsSeen(s, clock, 0, valobj.MoneyShop)
	starsSeen(s, clock, 900, valobj.MoneyNone)
	starsSeen(s, clock, 897, valobj.MoneyNone)
	assert.Equal(t, int64(13), s.Snapshot(clock.now).Log.Stars.Used)

	// Off: the log counts none, and the flip moves the epoch.
	epoch := s.Snapshot(clock.now).Log.Stars.Epoch
	s.SetStars(false)

	snap = s.Snapshot(clock.now)
	assert.False(t, snap.StarsOn)
	assert.False(t, snap.Log.Stars.Counted)

	// Thrown while off is not counted: on again, the next look is a base.
	starsSeen(s, clock, 800, valobj.MoneyNone)
	s.SetStars(true)
	starsSeen(s, clock, 700, valobj.MoneyNone)

	snap = s.Snapshot(clock.now)
	assert.Equal(t, int64(13), snap.Log.Stars.Used)
	assert.Equal(t, epoch+2, snap.Log.Stars.Epoch)

	// A reset starts the stars over with the mesos.
	s.Reset()

	snap = s.Snapshot(clock.now)
	assert.Zero(t, snap.Log.Stars.Used)
	assert.False(t, snap.Log.Stars.Known)
	assert.Equal(t, epoch+3, snap.Log.Stars.Epoch)
}
