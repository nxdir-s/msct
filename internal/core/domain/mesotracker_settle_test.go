package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// What the mesos tracker keeps for the log: a misread taken back, the count
// for the log, when the inventory window opened, and resets.

// "100,000 -> 105,000 -> 100,000 with no window: the 105,000 was a misread"
func TestMesoTrackerSnapBackIsAMisread(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	mesoLooks(m, 105000, 10, 3)

	assert.Empty(t, m.ForLog().Misreads, "a rise alone proves nothing")
	assert.Equal(t, int64(5000), m.Gained(), "and counts, until it is taken back")

	mesoLooks(m, 100000, 20, 3)

	misreads := m.ForLog().Misreads
	require.Len(t, misreads, 1)
	assert.False(t, misreads[0].From.After(mesoAt(10)))
	assert.False(t, misreads[0].To.Before(mesoAt(10)))
	assert.True(t, misreads[0].To.Before(mesoAt(20)))

	// The wrong count's rise and the way back cancel out: nothing of it
	// stays counted.
	mesoIs(t, m, 100000, 0, "after the snap back")
}

// The span is from the look that first showed the wrong count to the last
// look that still did.
func TestMesoTrackerMisreadSpanIsWhileTheWrongCountWasShown(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	// Two looks confirm a small change: the wrong count is shown from the
	// second one.
	mesoLooks(m, 105000, 10, 1)
	mesoLooks(m, 105000, 11, 1)
	mesoLooks(m, 105000, 14, 1)
	mesoLooks(m, 105000, 17.5, 1)
	// The way back is confirmed by its second look too.
	mesoLooks(m, 100000, 20, 1)
	assert.Empty(t, m.ForLog().Misreads, "one look at the old count is not a count yet")

	mesoLooks(m, 100000, 21, 1)

	assert.Equal(t, []valobj.Span{{From: mesoAt(11), To: mesoAt(17.5)}}, m.ForLog().Misreads)

	// Looking at the count that is back changes nothing about the span.
	mesoLooks(m, 100000, 30, 3)
	assert.Equal(t, []valobj.Span{{From: mesoAt(11), To: mesoAt(17.5)}}, m.ForLog().Misreads)
}

// "earning (and a drop that isn't back to the count before) is no snap back"
func TestMesoTrackerEarningIsNoSnapBack(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	values := []int64{100000, 105000, 110000, 104000}

	for i := range values {
		mesoLooks(m, values[i], float64(i*10), 3)
	}

	assert.Empty(t, m.ForLog().Misreads)
	mesoIs(t, m, 104000, 4000, "every change counted")
}

// "buying and selling back at a shop is no snap back", and "the tracker
// hands the log its looks, windows, misreads and resets".
func TestMesoTrackerWindowIsNoSnapBack(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.SetWindowAt(valobj.MoneyShop, mesoAt(5))
	mesoLooks(m, 90000, 10, 3)
	mesoLooks(m, 100000, 20, 3)

	got := m.ForLog()
	assert.Empty(t, got.Misreads)
	assert.Equal(t, mesoAt(5), got.WindowAt)
	assert.True(t, got.Known)
	assert.Equal(t, mesoAt(20), got.SeenAt)

	// A window that opened and closed again while the other count was
	// shown explains the way back just as well.
	m = newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	mesoLooks(m, 105000, 10, 3)
	m.SetWindowAt(valobj.MoneyStorage, mesoAt(12))
	m.SetWindowAt(valobj.MoneyNone, mesoAt(14))
	mesoLooks(m, 100000, 20, 3)

	assert.Empty(t, m.ForLog().Misreads)
	assert.Equal(t, mesoAt(12), m.ForLog().WindowAt, "when a window was last seen open, not when it was gone")

	// A window from before the wrong count came in explains nothing.
	m = newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.SetWindowAt(valobj.MoneyTrade, mesoAt(2))
	m.SetWindowAt(valobj.MoneyNone, mesoAt(4))
	mesoLooks(m, 105000, 10, 3)
	mesoLooks(m, 100000, 20, 3)

	assert.Len(t, m.ForLog().Misreads, 1)
	assert.Equal(t, mesoAt(2), m.ForLog().WindowAt)
}

// Only the last Rules.Meso.MisreadsKept spans are kept (50 by default).
func TestMesoTrackerKeepsTheLastMisreads(t *testing.T) {
	t.Parallel()

	// snaps makes n snap backs: the count goes to and fro every ten
	// seconds, and from the second change on each one is a way back.
	snaps := func(m *MesoTracker, n int) {
		values := []int64{100000, 105000}

		for i := range n + 2 {
			mesoLooks(m, values[i%2], float64(i*10), 3)
		}
	}

	rules := DefaultRules()
	rules.Meso.MisreadsKept = 3

	m := NewMesoTracker(rules)
	snaps(m, 2)
	assert.Len(t, m.ForLog().Misreads, 2)

	// Five snap backs: the counts shown at 10, 20, 30, 40 and 50 seconds
	// were each gone at the next change. The last three are kept.
	m = NewMesoTracker(rules)
	snaps(m, 5)

	misreads := m.ForLog().Misreads
	require.Len(t, misreads, 3)
	assert.Equal(t, []valobj.Span{
		{From: mesoAt(30), To: mesoAt(30)},
		{From: mesoAt(40), To: mesoAt(40)},
		{From: mesoAt(50), To: mesoAt(50)},
	}, misreads)

	m = newTestMesoTracker()
	snaps(m, 60)
	assert.Len(t, m.ForLog().Misreads, 50)
	assert.Equal(t, 50, DefaultRules().Meso.MisreadsKept)
}

// "no look yet: nothing to hand on", and "the last look is handed on
// however old it is".
func TestMesoTrackerForLog(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()

	got := m.ForLog()
	assert.False(t, got.Known)
	assert.Zero(t, got.Gained)
	assert.True(t, got.SeenAt.IsZero())
	assert.True(t, got.WindowAt.IsZero())
	assert.Nil(t, got.Misreads)

	// A count that is not confirmed yet is no look.
	mesoLooks(m, 100000, 10, 2)
	assert.False(t, m.ForLog().Known)

	mesoLooks(m, 100000, 10, 1)
	mesoLooks(m, 105000, 200, 3)

	got = m.ForLog()
	assert.True(t, got.Known)
	assert.Equal(t, int64(5000), got.Gained)
	assert.Equal(t, mesoAt(200), got.SeenAt)

	// What is handed on is the log's own: changing it changes nothing
	// here.
	mesoLooks(m, 100000, 210, 3)

	first := m.ForLog()
	require.Len(t, first.Misreads, 1)
	first.Misreads[0] = valobj.Span{}

	assert.Equal(t, valobj.Span{From: mesoAt(200), To: mesoAt(200)}, m.ForLog().Misreads[0])
}

// SetWindowAt remembers when a window was last seen open: every look that
// sees one moves it on, a look that sees none does not.
func TestMesoTrackerWindowAt(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()

	m.SetWindowAt(valobj.MoneyNone, mesoAt(1))
	assert.True(t, m.ForLog().WindowAt.IsZero(), "no window was ever seen")

	m.SetWindowAt(valobj.MoneyShop, mesoAt(5))
	assert.Equal(t, mesoAt(5), m.ForLog().WindowAt)
	assert.Equal(t, valobj.MoneyShop, m.Window())

	m.SetWindowAt(valobj.MoneyShop, mesoAt(6.5))
	assert.Equal(t, mesoAt(6.5), m.ForLog().WindowAt, "still open at the next look")

	m.SetWindowAt(valobj.MoneyNone, mesoAt(8))
	assert.Equal(t, mesoAt(6.5), m.ForLog().WindowAt)
	assert.Equal(t, valobj.MoneyNone, m.Window())

	m.SetWindowAt(valobj.MoneyTrade, mesoAt(60))
	assert.Equal(t, mesoAt(60), m.ForLog().WindowAt)

	// SetWindow alone, without a time, leaves it where it was.
	m.SetWindow(valobj.MoneyNone)
	m.SetWindow(valobj.MoneyStorage)
	assert.Equal(t, mesoAt(60), m.ForLog().WindowAt)
}

// A reset starts a new epoch, and keeps nothing else: a look from before it
// says nothing about one after it.
func TestMesoTrackerResetStartsANewEpoch(t *testing.T) {
	t.Parallel()

	rules := DefaultRules()
	rules.Meso.MisreadsKept = 7

	m := NewMesoTracker(rules)
	epoch := m.ForLog().Epoch

	mesoLooks(m, 100000, 0, 3)
	m.SetWindowAt(valobj.MoneyShop, mesoAt(3))
	m.SetWindowAt(valobj.MoneyNone, mesoAt(4))
	mesoLooks(m, 105000, 10, 3)
	mesoLooks(m, 100000, 20, 3)
	require.Len(t, m.ForLog().Misreads, 1)
	assert.Equal(t, epoch, m.ForLog().Epoch, "looks alone do not change it")

	m.Reset()

	got := m.ForLog()
	assert.Equal(t, epoch+1, got.Epoch)
	assert.False(t, got.Known)
	assert.Zero(t, got.Gained)
	assert.True(t, got.SeenAt.IsZero())
	assert.True(t, got.WindowAt.IsZero())
	assert.Nil(t, got.Misreads)
	assert.Equal(t, 7, m.rules.MisreadsKept, "the rules stay")

	m.Reset()
	assert.Equal(t, epoch+2, m.ForLog().Epoch)

	// The count before the reset is not "the one before" any more.
	mesoLooks(m, 105000, 30, 3)
	mesoLooks(m, 100000, 40, 3)
	assert.Empty(t, m.ForLog().Misreads)
}
