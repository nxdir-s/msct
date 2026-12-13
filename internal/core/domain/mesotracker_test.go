package domain

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The mesos tracker's scenarios, from the first looks at the count down to
// "before tracking has started". Each subtest is named after the case it
// checks.

// mesoAt is a moment sec seconds into a test.
func mesoAt(sec float64) time.Time {
	return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC).Add(time.Duration(sec * float64(time.Second)))
}

// mesoSecs is sec seconds of counted time.
func mesoSecs(sec float64) time.Duration {
	return time.Duration(sec * float64(time.Second))
}

// mesoSee feeds values, one reading each, all at time zero while running.
func mesoSee(m *MesoTracker, values ...int64) {
	for i := range values {
		m.Observe(values[i], mesoAt(0), 0, true)
	}
}

// mesoLooks is n readings of value at when, seen and counted time alike,
// while running.
func mesoLooks(m *MesoTracker, value int64, when float64, n int) {
	for range n {
		m.Observe(value, mesoAt(when), mesoSecs(when), true)
	}
}

// mesoPausedReads is mesoLooks while tracking is paused.
func mesoPausedReads(m *MesoTracker, value int64, when float64, n int) {
	for range n {
		m.Observe(value, mesoAt(when), mesoSecs(when), false)
	}
}

// mesoRepeat is value n times.
func mesoRepeat(value int64, n int) []int64 {
	out := make([]int64, n)
	for i := range out {
		out[i] = value
	}

	return out
}

// mesoIs holds the tracker's count and gain against what they should be.
func mesoIs(t *testing.T, m *MesoTracker, value, gained int64, what string) {
	t.Helper()

	got, ok := m.Value()
	require.True(t, ok, what)
	assert.Equal(t, value, got, "%s: the count", what)
	assert.Equal(t, gained, m.Gained(), "%s: gained", what)
}

func newTestMesoTracker() *MesoTracker {
	return NewMesoTracker(DefaultRules())
}

// mesoWindow is a tracker with a good count of 150,000 at time 0, then a
// window opened at start, its first look at the same 150,000 and then the
// given counts, one a second.
type mesoWindow struct {
	m    *MesoTracker
	when float64
}

func mesoAtWindow(kind valobj.MoneyWindow, start float64, steps ...int64) mesoWindow {
	m := newTestMesoTracker()
	mesoLooks(m, 150000, 0, 3)
	m.SetWindow(kind)
	// The first look in the window: nothing changed yet.
	mesoLooks(m, 150000, start, 2)

	when := start + 1

	for i := range steps {
		mesoLooks(m, steps[i], when, 2)
		when++
	}

	return mesoWindow{m: m, when: when}
}

func TestMesoTrackerConfirmsBeforeItCounts(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	mesoSee(m, 9820, 9820)

	_, known := m.Value()
	assert.False(t, known, "the first count needs 3 readings that agree exactly")

	mesoSee(m, 9820, 9850, 9850)
	assert.Equal(t, int64(30), m.Gained(), "mesos picked up are counted")

	mesoSee(m, 9999)
	mesoIs(t, m, 9850, 30, "a one-off reading isn't counted yet")

	mesoSee(m, 820, 820, 820, 9880, 9880, 9880)
	mesoIs(t, m, 9880, 30, "a lost digit and its correction don't count as mesos gained")

	mesoSee(m, 25000, 25000, 25000)
	assert.Equal(t, int64(30), m.Gained(), "selling loot (a big jump) doesn't count as farming")

	mesoSee(m, mesoRepeat(250000, 7)...)
	mesoIs(t, m, 25000, 30, "an extra digit (10x) needs 8 readings in a row, not 3")

	m = newTestMesoTracker()
	mesoSee(m, 20000, 20000, 20000, 15001, 15001, 20000, 20000, 20040, 20040)
	assert.Equal(t, int64(40), m.Gained(), "a misread twice in a row and its correction cancel out")
}

func TestMesoTrackerDigitRollovers(t *testing.T) {
	t.Parallel()

	cases := []struct{ before, after, gained int64 }{
		{9, 10, 1}, {99, 100, 1}, {9999, 10000, 1}, {9000, 10000, 1000}, {10000, 9000, -1000}, {9980, 10020, 40}, {999999, 1000000, 1},
	}

	for i := range cases {
		c := cases[i]
		name := strconv.FormatInt(c.before, 10) + " to " + strconv.FormatInt(c.after, 10)

		m := newTestMesoTracker()
		mesoSee(m, append(mesoRepeat(c.before, 3), mesoRepeat(c.after, 2)...)...)
		mesoIs(t, m, c.before, 0, "a digit rollover still needs 3 exact readings ("+name+")")

		m.Observe(c.after, mesoAt(60), mesoSecs(60), true)
		mesoIs(t, m, c.after, c.gained, "a small digit rollover counts the gain ("+name+")")

		rate, ok := m.PerHour(mesoSecs(60))
		require.True(t, ok, name)
		assert.InDelta(t, float64(c.gained*60), rate, 1e-6, name)

		recent, ok := m.PerFiveMinutes(mesoSecs(60))
		require.True(t, ok, name)
		assert.InDelta(t, float64(c.gained*5), recent, 1e-9, name)

		for range 3 {
			m.Observe(c.before, mesoAt(60), mesoSecs(60), true)
		}

		mesoIs(t, m, c.before, 0, "a digit rollover and its correction cancel out ("+name+")")
	}

	wobbles := []struct{ before, after, nearby, gained int64 }{{9980, 10020, 10010, 40}, {10020, 9980, 9990, -40}}

	for i := range wobbles {
		c := wobbles[i]
		name := strconv.FormatInt(c.before, 10) + " to " + strconv.FormatInt(c.after, 10)

		m := newTestMesoTracker()
		mesoSee(m, append(mesoRepeat(c.before, 3), c.nearby, c.after, c.nearby, c.after, c.after)...)
		mesoIs(t, m, c.before, 0, "fluctuating readings across a digit boundary aren't enough ("+name+")")

		mesoSee(m, c.after)
		mesoIs(t, m, c.after, c.gained, "a digit rollover counts once the readings agree exactly ("+name+")")
	}
}

func TestMesoTrackerStartsAfreshOnAJump(t *testing.T) {
	t.Parallel()

	rebases := [][2]int64{{0, 1}, {0, 10}, {9, 19}, {99, 199}, {9999, 19999}, {19999, 9999}, {8, 10}, {89, 100}, {8999, 10000}}

	for i := range rebases {
		before, after := rebases[i][0], rebases[i][1]
		name := strconv.FormatInt(before, 10) + " to " + strconv.FormatInt(after, 10)

		m := newTestMesoTracker()
		mesoSee(m, append(mesoRepeat(before, 3), mesoRepeat(after, 3)...)...)
		mesoIs(t, m, after, 0, "zero, extra or lost digits, and wider jumps still rebase ("+name+")")

		mesoSee(m, mesoRepeat(before, 3)...)
		mesoIs(t, m, before, 0, "correcting a rebased count doesn't add mesos ("+name+")")
	}

	tenfold := [][2]int64{{9, 90}, {99, 990}, {9999, 99990}, {10, 1}, {100, 10}, {10000, 1000}}

	for i := range tenfold {
		before, after := tenfold[i][0], tenfold[i][1]
		name := strconv.FormatInt(before, 10) + " to " + strconv.FormatInt(after, 10)

		m := newTestMesoTracker()
		mesoSee(m, append(mesoRepeat(before, 3), mesoRepeat(after, 7)...)...)
		mesoIs(t, m, before, 0, "a tenfold change still waits for 8 exact readings ("+name+")")

		mesoSee(m, after)
		mesoIs(t, m, after, 0, "a confirmed tenfold change still rebases ("+name+")")
	}
}

func TestMesoTrackerDoesNotCountWhilePaused(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	mesoSee(m, 9980, 9980, 9980)
	m.Pause(true, false)

	for range 3 {
		m.Observe(10020, mesoAt(30), 0, false)
	}

	mesoIs(t, m, 10020, 0, "a digit rollover while paused isn't counted")

	m.Observe(10020, mesoAt(60), 0, true)

	for range 2 {
		m.Observe(10030, mesoAt(90), mesoSecs(30), true)
	}

	mesoIs(t, m, 10030, 10, "mesos picked up after resuming still count")
}

// The inventory closed most of the run: the first look is where counting
// starts, and a look much later adds everything earned since, however big.
func TestMesoTrackerBelievesARiseAfterALongWait(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	mesoIs(t, m, 100000, 0, "the first look sets the baseline and counts nothing")

	mesoLooks(m, 400000, 1800, 3)
	mesoIs(t, m, 400000, 300000, "a look half an hour later adds all that was earned, even a big gain")

	rate, ok := m.PerHour(mesoSecs(5400))
	require.True(t, ok)
	assert.InDelta(t, 600000, rate, 1, "mesos/hr covers the run up to the last look, not the time since")

	rate, ok = m.PerHour(mesoSecs(7200))
	require.True(t, ok)
	assert.InDelta(t, 600000, rate, 1, "mesos/hr stays put while the inventory stays closed")

	recent, ok := m.PerFiveMinutes(mesoSecs(5400))
	require.True(t, ok)
	assert.InDelta(t, 50000, recent, 1, "the last 5 minutes is the steady rate between the looks")

	m = newTestMesoTracker()
	mesoLooks(m, 99000, 0, 3)
	mesoLooks(m, 140000, 1200, 3)
	mesoIs(t, m, 140000, 41000, "a gain that adds a digit counts after a long wait too")

	m = newTestMesoTracker()
	mesoLooks(m, 1234567, 0, 3)
	mesoLooks(m, 7234567, 1800, 2)
	mesoIs(t, m, 1234567, 0, "a big rise after a long wait still needs 3 identical looks (one digit misread twice)")

	mesoLooks(m, 7234567, 1800, 1)
	mesoIs(t, m, 7234567, 6000000, "...and counts once the third agrees")

	m = newTestMesoTracker()
	mesoLooks(m, 400000, 0, 3)
	mesoLooks(m, 150000, 1800, 3)
	mesoIs(t, m, 150000, 0, "a big drop after a long wait is still not counted (a shop visit)")

	m = newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	mesoLooks(m, 1000000, 1800, 7)
	mesoIs(t, m, 100000, 0, "a tenfold change after a long wait still needs 8 looks")

	m = newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	mesoLooks(m, 400000, 5, 3)
	mesoIs(t, m, 400000, 0, "a big jump seen at once (inventory open all the time) is still a shop visit")
}

// The gap rule at its edge: a rise is believed only when the last look is
// more than Rules.Meso.GapSeconds old.
func TestMesoTrackerGapRuleEdge(t *testing.T) {
	t.Parallel()

	gap := DefaultRules().Meso.GapSeconds
	require.InDelta(t, 120, gap, 0)

	m := newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	mesoLooks(m, 400000, gap, 3)
	mesoIs(t, m, 400000, 0, "a big rise exactly at the gap is still a shop visit")

	m = newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	mesoLooks(m, 400000, gap+1, 3)
	mesoIs(t, m, 400000, 300000, "a big rise just past the gap is earned")

	// A look that confirms the same count moves the gap's start.
	m = newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	mesoLooks(m, 100000, 1000, 1)
	mesoLooks(m, 400000, 1060, 3)
	mesoIs(t, m, 400000, 0, "the gap runs from the last look, not from the last change")
}

// Mesos moved at a shop, storage or trade window are not earned: the change
// between the window opening and closing is left out, in both directions.
func TestMesoTrackerLeavesOutWhatMovesAtAWindow(t *testing.T) {
	t.Parallel()

	cases := []struct {
		kind valobj.MoneyWindow
		step int64
		what string
	}{
		{valobj.MoneyShop, 153000, "a shop sale"},
		{valobj.MoneyShop, 147000, "a shop purchase"},
		{valobj.MoneyStorage, 149000, "a storage deposit"},
		{valobj.MoneyStorage, 160000, "a storage withdrawal"},
		{valobj.MoneyTrade, 145000, "a completed trade"},
	}

	for i := range cases {
		c := cases[i]

		w := mesoAtWindow(c.kind, 600, c.step)
		w.m.SetWindow(valobj.MoneyNone)
		mesoIs(t, w.m, c.step, 0, c.what+" isn't counted")

		mesoLooks(w.m, c.step+250, w.when+30, 2)
		assert.Equal(t, int64(250), w.m.Gained(), "%s: mesos picked up afterwards still count", c.what)
	}

	w := mesoAtWindow(valobj.MoneyTrade, 600, 149000, 149000, 150000)
	w.m.SetWindow(valobj.MoneyNone)
	mesoIs(t, w.m, 150000, 0, "a trade offered then cancelled nets to nothing")

	// 400 was earned before the window opened.
	m := newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.SetWindow(valobj.MoneyShop)
	mesoLooks(m, 100400, 600, 2)
	assert.Equal(t, int64(400), m.Gained(), "what was earned before the window opened still counts")

	mesoLooks(m, 103400, 601, 2)
	m.SetWindow(valobj.MoneyNone)
	mesoIs(t, m, 103400, 400, "...and a sale in the window right after doesn't")

	m = newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.SetWindow(valobj.MoneyShop)
	// Opened and closed without a single readable look.
	m.SetWindow(valobj.MoneyNone)
	mesoLooks(m, 120000, 700, 3)
	mesoIs(t, m, 120000, 0, "a window never read: the whole difference since the last look is dropped")

	mesoLooks(m, 120300, 760, 2)
	assert.Equal(t, int64(300), m.Gained(), "...and counting goes on afterwards")

	w = mesoAtWindow(valobj.MoneyShop, 600, 153000)
	note := w.m.IgnoredNote(mesoAt(w.when + 5))
	assert.Equal(t, "Left out +3,000 mesos (the NPC shop, not earned).", note, "a note says why a jump was ignored")
	assert.Empty(t, w.m.IgnoredNote(mesoAt(w.when+500)), "...and it goes away after a while")

	w = mesoAtWindow(valobj.MoneyStorage, 600, 145500)
	assert.Equal(t, "Left out -4,500 mesos (storage, not earned).", w.m.IgnoredNote(mesoAt(w.when+5)))

	w = mesoAtWindow(valobj.MoneyTrade, 600, 150001)
	assert.Equal(t, "Left out +1 mesos (a trade, not earned).", w.m.IgnoredNote(mesoAt(w.when+5)))
}

// A pause makes the count stale: whatever changed meanwhile (a sale in
// town, a trade) cannot be told from earnings, so the first look after
// resuming is the new start and counts nothing.
func TestMesoTrackerPauseMakesTheCountStale(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.Pause(true, false)
	assert.True(t, m.Stale(), "pausing makes the baseline stale")

	// Sold things in town; the inventory was only seen now.
	mesoLooks(m, 112000, 900, 3)
	mesoIs(t, m, 112000, 0, "a count taken after a pause counts nothing")
	assert.False(t, m.Stale())

	mesoLooks(m, 112400, 960, 2)
	assert.Equal(t, int64(400), m.Gained(), "mesos picked up after that count again")

	m = newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.Pause(true, false)
	m.SetWindow(valobj.MoneyShop)
	// Seen in the shop while paused: the first look, then a sale.
	mesoLooks(m, 100000, 600, 2)
	mesoLooks(m, 103000, 601, 2)
	m.SetWindow(valobj.MoneyNone)
	assert.False(t, m.Stale(), "a shop read exactly while paused keeps the baseline good")
	mesoIs(t, m, 103000, 0, "a shop read exactly while paused")

	mesoLooks(m, 103000, 700, 2)
	mesoLooks(m, 103400, 760, 2)
	assert.Equal(t, int64(400), m.Gained(), "...and only that sale is left out afterwards")

	m = newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.Pause(true, false)
	assert.Empty(t, m.StaleNote(mesoAt(10), false), "no note while the baseline is stale but paused")
	assert.Empty(t, m.StaleNote(mesoAt(20), true), "no note at first after resuming")
	assert.Equal(t, "Open the inventory to set the mesos start.", m.StaleNote(mesoAt(30), true),
		"a note asks for the inventory once it has been stale a while")

	mesoLooks(m, 100000, 31, 2)
	assert.Empty(t, m.StaleNote(mesoAt(32), true), "...and goes away once it is read")
}

// An idle pause (no EXP for a while, same map) is not a trip to town: with
// the inventory closed, what was earned before and after it is all still
// there to be counted at the next look.
func TestMesoTrackerIdlePauseKeepsTheCount(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.Pause(false, false)
	assert.False(t, m.Stale(), "an idle pause doesn't make the count stale")

	// Looked at while paused: nothing is decided yet.
	for range 3 {
		m.Observe(130000, mesoAt(600), mesoSecs(600), false)
	}

	mesoIs(t, m, 100000, 0, "a look while idly paused leaves the count alone")

	// Tracking has carried on.
	mesoLooks(m, 130000, 900, 3)
	mesoIs(t, m, 130000, 30000, "the first look after an idle pause adds everything earned")
}

// Earnings before a trip to town are banked, not lost: reading the
// inventory right after a manual Pause where the player farms, or the first
// window opened in town, counts what came before.
func TestMesoTrackerBanksWhatWasEarnedBeforeATrip(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.Pause(true, true)
	assert.Equal(t, "Open the inventory now to save your mesos.", m.StaleNote(mesoAt(60), false),
		"pausing with the inventory closed asks to open it now")

	mesoPausedReads(m, 130000, 61, 3)
	mesoIs(t, m, 130000, 30000, "the inventory read right after pausing banks what was earned")
	assert.Empty(t, m.StaleNote(mesoAt(70), false), "...and the hint goes away")

	// In town the inventory shows a sale.
	mesoPausedReads(m, 150000, 900, 3)
	mesoIs(t, m, 150000, 30000, "a later read while paused is not earned")

	mesoLooks(m, 150000, 1000, 2)
	mesoLooks(m, 150300, 1060, 2)
	assert.Equal(t, int64(30300), m.Gained(), "after resuming only new mesos count again")

	// Left the map.
	m = newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.Pause(true, false)
	mesoPausedReads(m, 130000, 900, 3)
	mesoIs(t, m, 130000, 0, "an inventory read in town does not bank anything")

	m = newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.Pause(true, false)
	m.SetWindow(valobj.MoneyShop)
	// The first look in the shop: 30,000 earned on the way. Then a sale.
	mesoPausedReads(m, 130000, 900, 3)
	mesoPausedReads(m, 133000, 901, 2)
	m.SetWindow(valobj.MoneyNone)
	mesoIs(t, m, 133000, 30000, "the first window after a trip banks what came before it, not its own changes")
	assert.False(t, m.Stale())

	m.SetWindow(valobj.MoneyTrade)
	mesoPausedReads(m, 135000, 960, 2)
	mesoPausedReads(m, 134000, 961, 2)
	m.SetWindow(valobj.MoneyNone)
	assert.Equal(t, int64(30000), m.Gained(), "a second window banks nothing")

	mesoLooks(m, 134000, 1000, 2)
	mesoLooks(m, 134400, 1060, 2)
	assert.Equal(t, int64(30400), m.Gained(), "...and earnings after resuming count")

	m = newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.Pause(true, true)
	mesoPausedReads(m, 130000, 61, 3)
	m.SetWindow(valobj.MoneyShop)
	mesoPausedReads(m, 130000, 900, 2)
	mesoPausedReads(m, 160000, 901, 2)
	m.SetWindow(valobj.MoneyNone)
	assert.Equal(t, int64(30000), m.Gained(), "a window after the inventory was banked banks nothing more")
}

func TestMesoTrackerKeepsWhatWasLeftOut(t *testing.T) {
	t.Parallel()

	w := mesoAtWindow(valobj.MoneyShop, 600, 153000)
	mesoLooks(w.m, 151000, w.when+1, 2)
	assert.Equal(t, int64(3000), w.m.LeftIn(), "sold and spent are kept apart")
	assert.Equal(t, int64(2000), w.m.LeftOut(), "sold and spent are kept apart")

	w.m.Reset()
	assert.Zero(t, w.m.LeftIn(), "...and a reset clears them")
	assert.Zero(t, w.m.LeftOut(), "...and a reset clears them")

	_, known := w.m.Value()
	assert.False(t, known, "a reset forgets the count")
	assert.Equal(t, valobj.MoneyNone, w.m.Window(), "a reset forgets the window")
}

// Resuming while a window is open must not leave the rates without a
// starting point.
func TestMesoTrackerRatesCopeWithResumingInsideAWindow(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.Pause(true, false)
	m.SetWindow(valobj.MoneyShop)
	mesoPausedReads(m, 100000, 900, 3)
	// Tracking carried on in the shop; a sale.
	mesoLooks(m, 103000, 905, 2)
	m.SetWindow(valobj.MoneyNone)
	mesoLooks(m, 103000, 950, 2)
	mesoLooks(m, 103600, 1100, 2)

	// Above all this must not divide by nothing. The
	// number: 600 mesos between the looks at 0 s and 1100 s, taken as
	// steady, so the last 300 s hold 300/1100 of them.
	recent, ok := m.PerFiveMinutes(mesoSecs(1100))
	require.True(t, ok)
	assert.InDelta(t, 600.0*300/1100, recent, 1e-6)
	assert.Equal(t, int64(600), m.Gained())
}

// Mesos never go down by grinding: a drop at or right after a window is
// something bought there that was not read in time (the shop closed before
// the last look confirmed it), not negative earnings.
func TestMesoTrackerNeverCountsADropAtAWindowAsEarnings(t *testing.T) {
	t.Parallel()

	// A purchase that was read, and one more only seen after closing.
	w := mesoAtWindow(valobj.MoneyShop, 600, 149000)
	w.m.SetWindow(valobj.MoneyNone)
	mesoLooks(w.m, 147000, w.when+20, 2)
	mesoIs(t, w.m, 147000, 0, "a drop right after a window isn't counted")
	assert.Equal(t, int64(3000), w.m.LeftOut(), "...and it is kept with what was left out")

	mesoLooks(w.m, 147300, w.when+80, 2)
	assert.Equal(t, int64(300), w.m.Gained(), "earnings after that count as usual")

	m := newTestMesoTracker()
	mesoLooks(m, 150000, 0, 3)
	m.SetWindow(valobj.MoneyShop)
	// The first confirmed look is already after a purchase.
	mesoLooks(m, 140000, 600, 2)
	mesoIs(t, m, 140000, 0, "a first look in a window that shows less isn't negative earnings")

	m = newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	m.Pause(true, false)
	m.SetWindow(valobj.MoneyShop)
	// Bought something before the first confirmed look.
	mesoPausedReads(m, 95000, 900, 2)
	assert.Zero(t, m.Gained(), "a banked look that shows less than before isn't negative earnings")
}

// While paused after a trip, every change is left out and shown, even a
// purchase that was already done by the time the window's first look was
// confirmed.
func TestMesoTrackerShowsEveryChangeWhilePaused(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	mesoLooks(m, 150000, 0, 3)
	m.Pause(true, false)
	m.SetWindow(valobj.MoneyShop)
	// The first look: already 9,900 spent.
	mesoPausedReads(m, 140100, 900, 3)
	assert.Zero(t, m.Gained(), "a purchase seen at the first look while paused is shown as left out")
	assert.Equal(t, int64(9900), m.LeftOut(), "a purchase seen at the first look while paused is shown as left out")

	m.SetWindow(valobj.MoneyNone)
	// Something else bought later, in town.
	mesoPausedReads(m, 139100, 960, 3)
	assert.Equal(t, int64(10900), m.LeftOut(), "so is any other change while paused")
	assert.Zero(t, m.Gained())

	m = newTestMesoTracker()
	mesoLooks(m, 150000, 0, 3)
	m.Pause(true, true)
	// The inventory right after pausing banks 2,000.
	mesoPausedReads(m, 152000, 30, 3)
	m.SetWindow(valobj.MoneyShop)
	// The shop's first look is already 9,900 lower.
	mesoPausedReads(m, 142100, 900, 3)
	assert.Equal(t, int64(2000), m.Gained(), "after banking, a purchase at the shop's first look is still shown")
	assert.Equal(t, int64(9900), m.LeftOut(), "after banking, a purchase at the shop's first look is still shown")
}

func TestMesoTrackerFollowsTheInventoryBeforeStart(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()

	for range 3 {
		m.Observe(100000, mesoAt(0), 0, false)
	}

	for range 3 {
		m.Observe(100500, mesoAt(10), 0, false)
	}

	mesoIs(t, m, 100500, 0, "mesos seen before Start aren't 'left out'")
	assert.Zero(t, m.LeftIn())
	assert.Zero(t, m.LeftOut())

	_, ok := m.PerHour(mesoSecs(100))
	assert.False(t, ok, "no rate before tracking has started")

	_, ok = m.PerFiveMinutes(mesoSecs(100))
	assert.False(t, ok, "no rate before tracking has started")
}

// The rates wait for enough counted time, and run up to the last look.
func TestMesoTrackerRatesNeedTime(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	mesoLooks(m, 100000, 0, 3)
	mesoLooks(m, 100100, 29, 2)

	_, ok := m.PerHour(mesoSecs(500))
	assert.False(t, ok, "29 counted seconds are not enough for a rate, however long ago the look was")

	mesoLooks(m, 100200, 30, 2)

	rate, ok := m.PerHour(mesoSecs(500))
	require.True(t, ok)
	assert.InDelta(t, 200.0/30*3600, rate, 1e-6)

	_, ok = m.PerFiveMinutes(mesoSecs(500))
	assert.False(t, ok, "the recent rate needs a minute")

	mesoLooks(m, 100500, 60, 2)

	recent, ok := m.PerFiveMinutes(mesoSecs(500))
	require.True(t, ok)
	assert.InDelta(t, 500.0/60*300, recent, 1e-6, "under five minutes it is the rate so far, over five minutes")

	// Ten minutes on: only the last five count, the earlier gain spread
	// evenly between its two looks.
	mesoLooks(m, 106500, 660, 2)

	recent, ok = m.PerFiveMinutes(mesoSecs(660))
	require.True(t, ok)
	assert.InDelta(t, 3000, recent, 1e-6)
}

// A one-off misread, however wild, never moves the numbers: the tracker's
// answer to a reader that is wrong once.
func TestMesoTrackerIgnoresOneOffMisreads(t *testing.T) {
	t.Parallel()

	wrong := []int64{0, 7, 1050, 10500, 15000, 105001, 1050000, 99999999}

	for i := range wrong {
		m := newTestMesoTracker()
		mesoLooks(m, 105000, 0, 3)
		mesoLooks(m, 105200, 10, 2)
		mesoLooks(m, wrong[i], 12, 1)
		mesoLooks(m, 105200, 14, 2)
		mesoLooks(m, 105300, 20, 2)

		mesoIs(t, m, 105300, 300, "a single reading of "+strconv.FormatInt(wrong[i], 10))
		assert.Zero(t, m.LeftIn())
		assert.Zero(t, m.LeftOut())
		assert.False(t, strings.Contains(m.IgnoredNote(mesoAt(21)), "Left out"))
	}
}

// Started, LastRead and Span: where counting started, the last confirmed
// count, and the stretch PerHour divides by, which holds still while
// nobody looks.
func TestMesoTrackerSaysWhereCountingStarted(t *testing.T) {
	t.Parallel()

	m := newTestMesoTracker()
	assert.False(t, m.Started())
	assert.Zero(t, m.Span(mesoSecs(100)), "nothing counted yet")

	_, ok := m.LastRead()
	assert.False(t, ok, "no count yet")

	mesoPausedReads(m, 100000, 5, 3)
	assert.False(t, m.Started(), "a count before the session runs is no start")

	at, ok := m.LastRead()
	require.True(t, ok)
	assert.InDelta(t, 5.0, at, 1e-9)

	mesoLooks(m, 100000, 10, 2)
	require.True(t, m.Started())
	assert.Zero(t, m.Span(mesoSecs(10)))

	mesoLooks(m, 100400, 70, 2)

	at, ok = m.LastRead()
	require.True(t, ok)
	assert.InDelta(t, 70.0, at, 1e-9)
	assert.InDelta(t, 60.0, m.Span(mesoSecs(70)), 1e-9)
	assert.InDelta(t, 60.0, m.Span(mesoSecs(500)), 1e-9, "up to the last look, not now")

	rate, ok := m.PerHour(mesoSecs(500))
	require.True(t, ok)
	assert.InDelta(t, float64(m.Gained())/m.Span(mesoSecs(500))*3600, rate, 1e-9, "the span PerHour divides by")

	m.Reset()
	assert.False(t, m.Started())
	assert.Zero(t, m.Span(mesoSecs(500)))
}
