package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The net mesos: the mesos earned between the first and the latest
// inventory count, less what the priced potions used over the same stretch
// cost. It is known once the mesos count has started, the mesos earned alone
// while nothing priced was used in the stretch. The prices are the test's
// own, made up.

// netStart is a potion session with the given prices, started and
// counting, its mesos box not looked at yet.
func netStart(t *testing.T, clock *sessionClock, prices map[string]int64) *Session {
	t.Helper()

	s := potionSession(t, clock, prices)
	s.Start(clock.now)
	gains(s, clock, 6)
	require.True(t, s.exp.Running())

	return s
}

// netLook is one look after seconds that reads both the mesos count and the
// potion bar, with the EXP bar as it was.
func netLook(s *Session, clock *sessionClock, after float64, mesos int64, look valobj.PotionLook) {
	clock.now = clock.now.Add(time.Duration(after * float64(time.Second)))

	trusted, _ := s.exp.Trusted()
	r := mesosReading(trusted.Exp, mesos, valobj.MoneyNone)
	r.Potions = look

	s.Observe(r, clock.now)
}

// blue is a Blue Potion stack of n.
func blue(n int) potionSlot {
	return potionSlot{item: "Blue Potion", count: n}
}

// What is drunk before the first inventory count since Start is not in the
// net: no mesos were counted then. The cost still is the session's in full.
func TestSessionNetLeavesOutPotionsBeforeTheFirstCount(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := netStart(t, clock, map[string]int64{"Red Potion": 10})

	barSeen(s, clock, bar(red(100)), 0.5)
	barSeen(s, clock, bar(red(95)), 3)

	snap := s.Snapshot(clock.now)
	assert.Equal(t, int64(50), snap.PotionCost)
	assert.False(t, snap.MesosStarted)
	assert.False(t, snap.NetKnown, "no count yet, so no stretch for a net")

	mesos := hunt(s, clock, 3, 10000, 30, valobj.MoneyNone)

	snap = s.Snapshot(clock.now)
	assert.True(t, snap.MesosStarted)
	require.True(t, snap.NetKnown, "the count has started")
	assert.Equal(t, snap.MesosGained, snap.Net, "everything drunk so far came before the first count")

	barSeen(s, clock, bar(red(92)), 0.5)
	hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)

	snap = s.Snapshot(clock.now)
	assert.Equal(t, int64(80), snap.PotionCost, "the cost is the session's in full")
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained-30, snap.Net, "only the three drunk since the first count")
}

// What is drunk while the inventory is closed joins the net at the next
// count, with the mesos earned meanwhile. A look that reads both moves the
// stretch first, so what it sees drunk waits for the count after it.
func TestSessionNetTakesPotionsInAtTheNextCount(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := netStart(t, clock, map[string]int64{"Red Potion": 10})

	mesos := hunt(s, clock, 3, 10000, 30, valobj.MoneyNone)
	barSeen(s, clock, bar(red(100)), 0.5)
	barSeen(s, clock, bar(red(96)), 3)

	snap := s.Snapshot(clock.now)
	assert.Equal(t, int64(40), snap.PotionCost)
	require.True(t, snap.NetKnown, "the count has started")
	assert.Equal(t, snap.MesosGained, snap.Net, "the inventory has been closed since they were drunk")

	netLook(s, clock, 3, mesos, bar(red(94)))

	snap = s.Snapshot(clock.now)
	assert.Equal(t, int64(60), snap.PotionCost)
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained-40, snap.Net, "the four drunk meanwhile join; the two this look saw wait")

	hunt(s, clock, 1, mesos, 0, valobj.MoneyNone)

	snap = s.Snapshot(clock.now)
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained-60, snap.Net, "the next count takes them in")
}

// The net is the mesos earned less the cost over the stretch, and it holds
// still while the inventory is closed.
func TestSessionNetHoldsStillWhileTheInventoryIsClosed(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := netStart(t, clock, map[string]int64{"Red Potion": 10})

	mesos := hunt(s, clock, 3, 10000, 30, valobj.MoneyNone)
	barSeen(s, clock, bar(red(100)), 0.5)
	barSeen(s, clock, bar(red(97)), 3)
	hunt(s, clock, 40, mesos, 30, valobj.MoneyNone)

	snap := s.Snapshot(clock.now)
	require.True(t, snap.MesosPerHourKnown)
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained-30, snap.Net)
	assert.Positive(t, snap.Net)

	// EXP comes in with the inventory closed: nothing about the net moves.
	gains(s, clock, 6)

	later := s.Snapshot(clock.now)
	assert.Greater(t, later.Elapsed, snap.Elapsed)
	assert.Equal(t, snap.Net, later.Net)
}

// Only a priced cost over the stretch comes off the net: a priced potion
// drunk before it, and an unpriced one in it, leave the mesos earned.
func TestSessionNetTakesOnlyAPricedCostInTheStretch(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := netStart(t, clock, map[string]int64{"Blue Potion": 50})

	barSeen(s, clock, bar(red(100), blue(40)), 0.5)
	barSeen(s, clock, bar(red(100), blue(39)), 3)

	mesos := hunt(s, clock, 3, 10000, 30, valobj.MoneyNone)
	barSeen(s, clock, bar(red(97), blue(39)), 0.5)
	hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)

	snap := s.Snapshot(clock.now)
	assert.True(t, snap.PotionCostKnown, "the Blue Potion has a price")
	assert.Equal(t, int64(50), snap.PotionCost)
	require.True(t, snap.NetKnown, "the count has started")
	assert.Equal(t, snap.MesosGained, snap.Net, "only an unpriced potion was drunk in the stretch")
}

// A map change starts the stretch over with the mesos and the potions;
// with No Reset the stretch carries on across maps.
func TestSessionNetStartsOverOnAnotherMap(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := netStart(t, clock, map[string]int64{"Red Potion": 10})

	mesos := hunt(s, clock, 3, 10000, 30, valobj.MoneyNone)
	barSeen(s, clock, bar(red(100)), 0.5)
	barSeen(s, clock, bar(red(98)), 3)
	hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)
	require.True(t, s.Snapshot(clock.now).NetKnown)

	mapTestSee(s, clock, mapTestB)
	require.Equal(t, waitMap, s.waiting)

	snap := mapTestGain(s, clock, 3*time.Second).snap
	require.True(t, snap.Log.Running)
	assert.False(t, snap.MesosStarted)
	assert.False(t, snap.NetKnown)
	assert.False(t, s.netSet)
	assert.Zero(t, snap.PotionCost)

	mesos = hunt(s, clock, 3, 20000, 30, valobj.MoneyNone)

	snap = s.Snapshot(clock.now)
	assert.True(t, snap.MesosStarted)
	require.True(t, snap.NetKnown, "the count has started on this map")
	assert.Equal(t, snap.MesosGained, snap.Net, "nothing drunk on this map yet")

	barSeen(s, clock, bar(red(98)), 0.5)
	barSeen(s, clock, bar(red(97)), 3)
	hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)

	snap = s.Snapshot(clock.now)
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained-10, snap.Net, "only what this map's stretch used")

	// No Reset: one stretch across both maps.
	s = potionSession(t, clock, map[string]int64{"Red Potion": 10})
	s.SetNoReset(true, clock.now)
	s.Start(clock.now)
	gains(s, clock, 6)

	mesos = hunt(s, clock, 3, 10000, 30, valobj.MoneyNone)
	barSeen(s, clock, bar(red(100)), 0.5)
	barSeen(s, clock, bar(red(98)), 3)
	mesos = hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)

	res := mapTestSee(s, clock, mapTestB)
	require.False(t, res.Paused)

	barSeen(s, clock, bar(red(97)), 3)
	hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)

	snap = s.Snapshot(clock.now)
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained-30, snap.Net, "the potions of both maps")
}

// Mesos moved at a shop or storage window are not earned, so they are not
// in the net either.
func TestSessionNetLeavesOutTheShopAndStorage(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := netStart(t, clock, map[string]int64{"Red Potion": 10})

	mesos := hunt(s, clock, 3, 10000, 30, valobj.MoneyNone)
	barSeen(s, clock, bar(red(100)), 0.5)
	barSeen(s, clock, bar(red(98)), 3)
	mesos = hunt(s, clock, 30, mesos, 30, valobj.MoneyNone)

	before := s.Snapshot(clock.now)
	require.True(t, before.NetKnown)
	require.Equal(t, before.MesosGained-20, before.Net)

	mesos = hunt(s, clock, 3, mesos, 0, valobj.MoneyShop)
	mesos = hunt(s, clock, 6, mesos-5000, 0, valobj.MoneyShop)
	mesos = hunt(s, clock, 3, mesos, 0, valobj.MoneyNone)
	mesos = hunt(s, clock, 3, mesos, 0, valobj.MoneyStorage)
	mesos = hunt(s, clock, 6, mesos-2000, 0, valobj.MoneyStorage)
	hunt(s, clock, 3, mesos, 0, valobj.MoneyNone)

	snap := s.Snapshot(clock.now)
	assert.Equal(t, int64(7000), snap.MesosLeftOut)
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained-20, snap.Net)
	assert.InDelta(t, before.Net, snap.Net, 30, "the last drop before the shop may have been waiting")
}

// A use undone after the stretch began (a misread) leaves the count below
// the one at its start: that is no use, not a use less.
func TestSessionNetClampsAnUndoneUse(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := netStart(t, clock, map[string]int64{"Red Potion": 10, "Blue Potion": 50})

	barSeen(s, clock, bar(red(100), blue(40)), 0.5)
	barSeen(s, clock, bar(red(99), blue(40)), 1)

	mesos := hunt(s, clock, 3, 10000, 30, valobj.MoneyNone)
	require.Equal(t, map[string]int{"Red Potion": 1}, s.netBase)

	barSeen(s, clock, bar(red(100), blue(40)), 0.5)
	barSeen(s, clock, bar(red(100), blue(39)), 3)
	hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)

	snap := s.Snapshot(clock.now)
	assert.Equal(t, int64(50), snap.PotionCost, "the Red Potion was a misread")
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained-50, snap.Net, "the undone Red Potion is none, not one less")
}

// usedFrom keeps only what rose above the count before.
func TestUsedFromKeepsOnlyWhatRose(t *testing.T) {
	before := map[string]int{"Red Potion": 5, "Blue Potion": 2}
	after := map[string]int{"Red Potion": 4, "Blue Potion": 5, "Lemon": 1}

	assert.Equal(t, map[string]int{"Blue Potion": 3, "Lemon": 1}, usedFrom(before, after))
	assert.Equal(t, map[string]int{"Lemon": 1}, usedFrom(nil, map[string]int{"Lemon": 1}))
	assert.Empty(t, usedFrom(after, after))
}

// An inventory look before Start knows the count, but the mesos and the net
// only start from the first count after it.
func TestSessionNetWaitsForACountAfterStart(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := potionSession(t, clock, map[string]int64{"Red Potion": 10})

	for range 3 {
		s.Observe(mesosReading(60000, 10000, valobj.MoneyNone), clock.step())
	}

	snap := s.Snapshot(clock.now)
	require.True(t, snap.MesosKnown)
	assert.False(t, snap.MesosStarted)

	s.Start(clock.now)
	gains(s, clock, 6)

	snap = s.Snapshot(clock.now)
	assert.True(t, snap.Started)
	assert.True(t, snap.MesosKnown)
	assert.False(t, snap.MesosStarted, "the count from before Start is not where the net starts")

	hunt(s, clock, 3, 10000, 30, valobj.MoneyNone)
	assert.True(t, s.Snapshot(clock.now).MesosStarted)
	assert.True(t, s.netSet)
}

// With potions not counted the net is the mesos earned: it is known once
// the mesos count has started, whatever the Potions switch says.
func TestSessionNetWithPotionsOffIsTheMesosEarned(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := netStart(t, clock, map[string]int64{"Red Potion": 10})
	s.SetPotions(false, map[string]int64{"Red Potion": 10})

	snap := s.Snapshot(clock.now)
	assert.False(t, snap.PotionsOn)
	assert.False(t, snap.MesosStarted)
	assert.False(t, snap.NetKnown, "no count yet")

	mesos := hunt(s, clock, 3, 10000, 30, valobj.MoneyNone)
	barSeen(s, clock, bar(red(100)), 0.5)
	barSeen(s, clock, bar(red(95)), 3)
	hunt(s, clock, 30, mesos, 30, valobj.MoneyNone)

	snap = s.Snapshot(clock.now)
	assert.False(t, snap.PotionsOn)
	assert.True(t, snap.MesosStarted)
	require.Positive(t, snap.MesosGained)
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained, snap.Net, "nothing is taken off while potions are not counted")
}

// With potions counted and none priced the net is the mesos earned too.
func TestSessionNetWithoutPricesIsTheMesosEarned(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := netStart(t, clock, nil)

	mesos := hunt(s, clock, 3, 10000, 30, valobj.MoneyNone)
	barSeen(s, clock, bar(red(100)), 0.5)
	barSeen(s, clock, bar(red(95)), 3)
	hunt(s, clock, 30, mesos, 30, valobj.MoneyNone)

	snap := s.Snapshot(clock.now)
	assert.True(t, snap.PotionsOn)
	assert.Equal(t, []valobj.PotionUse{{Item: "Red Potion", Count: 5}}, snap.Potions)
	assert.Zero(t, snap.PotionCost)
	require.Positive(t, snap.MesosGained)
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained, snap.Net, "no price, nothing taken off")
}

// Before the first mesos count since Start there is no net, with potions
// counted or not, priced or not.
func TestSessionNetWaitsForTheFirstCount(t *testing.T) {
	clock := &sessionClock{now: testTime()}

	switches := []bool{true, false}

	for i := range switches {
		on := switches[i]
		s := netStart(t, clock, map[string]int64{"Red Potion": 10})
		s.SetPotions(on, map[string]int64{"Red Potion": 10})

		barSeen(s, clock, bar(red(100)), 0.5)
		barSeen(s, clock, bar(red(95)), 3)
		gains(s, clock, 30)

		snap := s.Snapshot(clock.now)
		assert.True(t, snap.Started, "potions on: %v", on)
		assert.False(t, snap.MesosStarted, "potions on: %v", on)
		assert.False(t, snap.NetKnown, "potions on: %v", on)
		assert.Zero(t, snap.Net, "potions on: %v", on)
	}
}

// Switching Potions off mid-session drops the cost already counted, so the
// net jumps up to the mesos earned; switching it on again brings the cost
// back, as the tracker keeps what was used while it is paused.
func TestSessionNetDropsTheCostWhilePotionsAreOff(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	prices := map[string]int64{"Red Potion": 10}
	s := netStart(t, clock, prices)

	mesos := hunt(s, clock, 3, 10000, 30, valobj.MoneyNone)
	barSeen(s, clock, bar(red(100)), 0.5)
	barSeen(s, clock, bar(red(97)), 3)
	hunt(s, clock, 30, mesos, 30, valobj.MoneyNone)

	snap := s.Snapshot(clock.now)
	require.True(t, snap.NetKnown)
	require.Equal(t, snap.MesosGained-30, snap.Net, "the three drunk in the stretch")

	s.SetPotions(false, prices)

	off := s.Snapshot(clock.now)
	require.True(t, off.NetKnown)
	assert.Equal(t, off.MesosGained, off.Net, "the cost counts only while potions are counted")
	assert.Equal(t, snap.Net+30, off.Net, "the net jumps up by the cost")

	s.SetPotions(true, prices)

	on := s.Snapshot(clock.now)
	require.True(t, on.NetKnown)
	assert.Equal(t, snap.Net, on.Net, "the cost comes back")
}
