package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// With No Reset on, the status pill says so in the place of the level (the
// level is on the card anyway).
func TestSessionNoResetIsOnThePill(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := mapTestSession(t, clock, 15)

	s.SetNoReset(true, clock.now)

	snap := s.Snapshot(clock.now)
	assert.Equal(t, valobj.StateReady, snap.State)
	assert.Equal(t, "Ready · No Reset", snap.Status)

	s.Start(clock.now)
	gains(s, clock, 9.5)

	snap = s.Snapshot(clock.now)
	assert.Equal(t, valobj.StateTracking, snap.State)
	assert.Equal(t, "Tracking · No Reset", snap.Status)

	s.Pause(clock.now)

	snap = s.Snapshot(clock.now)
	assert.Equal(t, valobj.StatePaused, snap.State)
	assert.Equal(t, "Paused · No Reset", snap.Status)

	// Off again: the level is back.
	s.SetNoReset(false, clock.now)
	s.Start(clock.now)
	gains(s, clock, 9.5)

	assert.Regexp(t, `^Tracking · Lv \d+$`, s.Snapshot(clock.now).Status)
}
