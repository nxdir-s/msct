package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// starsAt is an OK look holding the given stacks: index, then count, all of
// kind "B" unless kinds names them.
func starsAt(counts map[int]int, kinds map[int]string) valobj.StarLook {
	look := valobj.StarLook{Status: valobj.LookOK}

	for i := range 30 {
		n, ok := counts[i]
		if !ok {
			continue
		}

		kind := "B"
		if k, ok := kinds[i]; ok {
			kind = k
		}

		look.Slots = append(look.Slots, valobj.StarSlot{Index: i, Kind: kind, Count: n})
		look.Total += n
	}

	return look
}

// starClock hands out times a second apart.
type starClock struct {
	at time.Time
}

func (c *starClock) next() time.Time {
	c.at = c.at.Add(time.Second)

	return c.at
}

func newStarClock() *starClock {
	return &starClock{at: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)}
}

// observeTwice gives the tracker the same look twice, a second apart: what
// ConfirmLooks 2 needs to believe it.
func observeTwice(tr *StarTracker, c *starClock, look valobj.StarLook) {
	tr.Observe(look, c.next(), true)
	tr.Observe(look, c.next(), true)
}

func TestStarTrackerNeedsConfirmedLooks(t *testing.T) {
	tr := NewStarTracker(DefaultRules())
	c := newStarClock()

	tr.Observe(starsAt(map[int]int{3: 700}, nil), c.next(), true)
	assert.False(t, tr.ForLog().Known)

	tr.Observe(starsAt(map[int]int{3: 700}, nil), c.next(), true)
	assert.True(t, tr.ForLog().Known)
	assert.Equal(t, c.at, tr.ForLog().SeenAt)

	// One look of 690 is not believed yet.
	tr.Observe(starsAt(map[int]int{3: 690}, nil), c.next(), true)
	assert.Equal(t, int64(0), tr.Used())

	tr.Observe(starsAt(map[int]int{3: 690}, nil), c.next(), true)
	assert.Equal(t, int64(10), tr.Used())
	assert.Equal(t, c.at, tr.ForLog().SeenAt)
}

func TestStarTrackerUnsureLookBreaksTheRun(t *testing.T) {
	tr := NewStarTracker(DefaultRules())
	c := newStarClock()

	observeTwice(tr, c, starsAt(map[int]int{3: 700}, nil))

	tr.Observe(starsAt(map[int]int{3: 650}, nil), c.next(), true)
	tr.Observe(valobj.StarLook{Status: valobj.LookUnclear}, c.next(), true)
	tr.Observe(starsAt(map[int]int{3: 650}, nil), c.next(), true)
	assert.Equal(t, int64(0), tr.Used())

	tr.Observe(valobj.StarLook{Status: valobj.LookNotFound}, c.next(), true)
	tr.Observe(starsAt(map[int]int{3: 650}, nil), c.next(), true)
	assert.Equal(t, int64(0), tr.Used())

	// A look that did not run changes nothing: the run goes on.
	tr.Observe(valobj.StarLook{}, c.next(), true)
	tr.Observe(starsAt(map[int]int{3: 650}, nil), c.next(), true)
	assert.Equal(t, int64(50), tr.Used())
}

func TestStarTrackerSumsDropsPerSlot(t *testing.T) {
	tr := NewStarTracker(DefaultRules())
	c := newStarClock()

	observeTwice(tr, c, starsAt(map[int]int{1: 441, 3: 700, 9: 500}, map[int]string{1: "K", 9: "C"}))
	observeTwice(tr, c, starsAt(map[int]int{1: 437, 3: 700, 9: 495}, map[int]string{1: "K", 9: "C"}))

	assert.Equal(t, int64(9), tr.Used())

	// Down to 0: the stack stays in its slot as 0.
	observeTwice(tr, c, starsAt(map[int]int{1: 425, 3: 700, 9: 495}, map[int]string{1: "K", 9: "C"}))
	observeTwice(tr, c, starsAt(map[int]int{1: 425, 3: 700, 9: 0}, map[int]string{1: "K", 9: "C"}))
	observeTwice(tr, c, starsAt(map[int]int{1: 425, 3: 700, 9: 0}, map[int]string{1: "K", 9: "C"}))
	assert.Equal(t, int64(9+12+32), tr.Used())
}

func TestStarTrackerRiseRebases(t *testing.T) {
	tr := NewStarTracker(DefaultRules())
	c := newStarClock()

	observeTwice(tr, c, starsAt(map[int]int{3: 100}, nil))
	observeTwice(tr, c, starsAt(map[int]int{3: 800}, nil))
	assert.Equal(t, int64(0), tr.Used())

	observeTwice(tr, c, starsAt(map[int]int{3: 790}, nil))
	assert.Equal(t, int64(10), tr.Used())

	// One stack up as another goes down: only the drop counts, and no
	// more than the total lost (here nothing).
	observeTwice(tr, c, starsAt(map[int]int{3: 780, 4: 700}, nil))
	observeTwice(tr, c, starsAt(map[int]int{3: 770, 4: 710}, nil))
	assert.Equal(t, int64(10), tr.Used())
}

func TestStarTrackerMovedOrVanishedStackIsNotUsage(t *testing.T) {
	tr := NewStarTracker(DefaultRules())
	c := newStarClock()

	observeTwice(tr, c, starsAt(map[int]int{3: 700, 4: 700}, nil))

	// Slot 4 dragged to slot 8.
	observeTwice(tr, c, starsAt(map[int]int{3: 700, 8: 700}, nil))
	assert.Equal(t, int64(0), tr.Used())

	// Slot 8 dropped or sold.
	observeTwice(tr, c, starsAt(map[int]int{3: 700}, nil))
	assert.Equal(t, int64(0), tr.Used())

	// Another kind in slot 3, fewer of them.
	observeTwice(tr, c, starsAt(map[int]int{3: 300}, map[int]string{3: "C"}))
	assert.Equal(t, int64(0), tr.Used())

	observeTwice(tr, c, starsAt(map[int]int{3: 290}, map[int]string{3: "C"}))
	assert.Equal(t, int64(10), tr.Used())
}

func TestStarTrackerCapsByTime(t *testing.T) {
	rules := DefaultRules()
	tr := NewStarTracker(rules)
	c := newStarClock()

	observeTwice(tr, c, starsAt(map[int]int{3: 700}, nil))

	// Two seconds later 500 gone from one slot: a misread, at most
	// MaxPerSecond a second plus Slack.
	observeTwice(tr, c, starsAt(map[int]int{3: 200}, nil))

	most := int64(rules.StarTrack.MaxPerSecond*2) + int64(rules.StarTrack.Slack)
	assert.Equal(t, most, tr.Used())
}

func TestStarTrackerPauseWindowAndSwitchCountNothing(t *testing.T) {
	tr := NewStarTracker(DefaultRules())
	c := newStarClock()

	observeTwice(tr, c, starsAt(map[int]int{3: 700}, nil))

	// Thrown while paused: not counted, and the next look is a new base.
	tr.Observe(starsAt(map[int]int{3: 690}, nil), c.next(), false)
	tr.Observe(starsAt(map[int]int{3: 690}, nil), c.next(), false)
	observeTwice(tr, c, starsAt(map[int]int{3: 680}, nil))
	assert.Equal(t, int64(0), tr.Used())

	observeTwice(tr, c, starsAt(map[int]int{3: 670}, nil))
	assert.Equal(t, int64(10), tr.Used())

	// A shop window opens; what happens there is not usage.
	tr.SetWindow(valobj.MoneyShop)
	observeTwice(tr, c, starsAt(map[int]int{3: 500}, nil))
	assert.Equal(t, int64(10), tr.Used())

	observeTwice(tr, c, starsAt(map[int]int{3: 495}, nil))
	assert.Equal(t, int64(15), tr.Used())

	// The switch: what was used is kept, the base is gone.
	epoch := tr.ForLog().Epoch
	tr.Switch()
	assert.Equal(t, epoch+1, tr.ForLog().Epoch)
	assert.Equal(t, int64(15), tr.Used())

	observeTwice(tr, c, starsAt(map[int]int{3: 400}, nil))
	assert.Equal(t, int64(15), tr.Used())

	observeTwice(tr, c, starsAt(map[int]int{3: 398}, nil))
	assert.Equal(t, int64(17), tr.Used())
}

func TestStarTrackerResetMovesTheEpoch(t *testing.T) {
	tr := NewStarTracker(DefaultRules())
	c := newStarClock()

	observeTwice(tr, c, starsAt(map[int]int{3: 700}, nil))
	observeTwice(tr, c, starsAt(map[int]int{3: 690}, nil))
	require.Equal(t, int64(10), tr.Used())

	epoch := tr.ForLog().Epoch
	tr.Reset()

	log := tr.ForLog()
	assert.Equal(t, epoch+1, log.Epoch)
	assert.False(t, log.Known)
	assert.Equal(t, int64(0), log.Used)
	assert.True(t, log.SeenAt.IsZero())

	// The first look after a reset is a base.
	observeTwice(tr, c, starsAt(map[int]int{3: 600}, nil))
	assert.Equal(t, int64(0), tr.Used())
	assert.True(t, tr.ForLog().Known)
}

func TestStarTrackerOverTheOwnerFrames(t *testing.T) {
	// The four owner frames, five seconds apart, read by the UseTab: the
	// same stars in each, so nothing is used.
	file := loadUseTabFile(t)
	u := testUseTab(t)
	tr := NewStarTracker(DefaultRules())
	at := time.Date(2026, 12, 12, 10, 56, 43, 0, time.UTC)

	for i := range file.Frames {
		look := u.Read(loadUseTabFrame(t, file, file.Frames[i]), file.box(), false)
		require.Equal(t, valobj.LookOK, look.Status, look.Why)

		tr.Observe(look, at.Add(time.Duration(i)*5*time.Second), true)
	}

	log := tr.ForLog()
	assert.True(t, log.Known)
	assert.Equal(t, int64(0), log.Used)
	assert.Equal(t, at.Add(15*time.Second), log.SeenAt)

	// Then one Kumbi star thrown from slot 1.
	look := u.Read(loadUseTabFrame(t, file, file.Frames[0]), file.box(), false)
	for k := range look.Slots {
		if look.Slots[k].Index == 1 {
			look.Slots[k].Count--
			look.Total--
		}
	}

	tr.Observe(look, at.Add(16*time.Second), true)
	tr.Observe(look, at.Add(17*time.Second), true)
	assert.Equal(t, int64(1), tr.Used())
}
