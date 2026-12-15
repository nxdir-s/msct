package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// potionSession is a session that has learned the level, not started, with
// potions counted over a table of three made-up items, and made-up prices
// of the test's own (the table's are not shipped).
func potionSession(t *testing.T, clock *sessionClock, prices map[string]int64) *Session {
	t.Helper()

	table := &entity.PotionTable{Items: []entity.PotionItem{
		{Name: "Red Potion", Kind: entity.PotionConsumable},
		{Name: "Blue Potion", Kind: entity.PotionConsumable},
		{Name: "Lemon", Kind: entity.PotionConsumable},
	}}

	rules := DefaultRules()
	rules.Session.GapSeconds = 15

	s := NewSession(rules, testLevels(), WithMaps(mapTestMaps()), WithPotionTable(table))
	s.SetPotions(true, prices)

	first := expReading(60000)
	first.Map, first.MapRead = mapTestA, mapTestA

	s.Observe(first, clock.now)
	s.Observe(expReading(60000), clock.now)

	_, ok := s.exp.Requirement()
	require.True(t, ok)

	return s
}

// bar is a look at the keyboard bar holding these items, in slot order;
// no items is a bar that is not there.
func bar(items ...potionSlot) valobj.PotionLook {
	if len(items) == 0 {
		return valobj.PotionLook{Looked: true}
	}

	for i := range items {
		items[i].index = i
	}

	return plook(kb, items...)
}

// barSeen is a look at the bar after seconds, with the EXP bar as it was
// (no gain).
func barSeen(s *Session, clock *sessionClock, look valobj.PotionLook, after float64) {
	clock.now = clock.now.Add(time.Duration(after * float64(time.Second)))

	trusted, _ := s.exp.Trusted()
	r := expReading(trusted.Exp)
	r.Potions = look

	s.Observe(r, clock.now)
}

// red is a Red Potion stack of n.
func red(n int) potionSlot {
	return potionSlot{item: "Red Potion", count: n}
}

// A slot's count going down while tracking runs is use, through the
// Session.
func TestSessionCountsPotionsWhileTracking(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := potionSession(t, clock, nil)
	s.Start(clock.now)
	gains(s, clock, 30)
	barSeen(s, clock, bar(potionSlot{item: "Lemon", count: 326}), 3)
	barSeen(s, clock, bar(potionSlot{item: "Lemon", count: 325}), 3)
	assert.Equal(t, map[string]int{"Lemon": 1}, s.potions.Used(), "Lemon 326 to 325 is one Lemon")

	s = potionSession(t, clock, nil)
	s.Start(clock.now)
	gains(s, clock, 30)
	barSeen(s, clock, bar(red(100)), 3)
	s.Pause(clock.now)
	barSeen(s, clock, bar(red(90)), 3)
	s.Start(clock.now)
	gains(s, clock, 3.5)
	barSeen(s, clock, bar(red(90)), 3)
	assert.Empty(t, s.potions.Used(), "potions used while paused are not counted")
	barSeen(s, clock, bar(red(89)), 3)
	assert.Equal(t, map[string]int{"Red Potion": 1}, s.potions.Used(), "counting carries on from the count at the resume")

	s = potionSession(t, clock, nil)
	s.Start(clock.now)
	gains(s, clock, 30)
	barSeen(s, clock, bar(red(100)), 3)
	mapTestSee(s, clock, mapTestTown)   // a town trip: tracking waits
	barSeen(s, clock, bar(red(300)), 3) // (bought a lot)
	mapTestSee(s, clock, mapTestA)
	gains(s, clock, 6.5)
	barSeen(s, clock, bar(red(300)), 3)
	barSeen(s, clock, bar(red(298)), 3)
	assert.Equal(t, map[string]int{"Red Potion": 2}, s.potions.Used(), "a trip to town does not count")

	s = potionSession(t, clock, nil)
	gains(s, clock, 10)
	barSeen(s, clock, bar(red(100)), 3)
	barSeen(s, clock, bar(red(99)), 3)
	assert.Empty(t, s.potions.Used(), "nothing counts before Start")
	s.Start(clock.now)
	barSeen(s, clock, bar(), 3)
	barSeen(s, clock, bar(potionSlot{item: "Scroll", count: -1}), 3)
	assert.Empty(t, s.potions.Used(), "a bar with no consumables or no readable count does nothing")

	s = potionSession(t, clock, nil)
	s.Start(clock.now)
	gains(s, clock, 30)
	barSeen(s, clock, bar(red(100)), 3)
	barSeen(s, clock, bar(red(6)), 3)
	barSeen(s, clock, bar(red(100)), 3)
	assert.Empty(t, s.potions.Used(), "a big drop that does not last is a misread")
	gains(s, clock, 3)
	barSeen(s, clock, bar(red(60)), 12)
	barSeen(s, clock, bar(red(60)), 3)
	assert.Equal(t, map[string]int{"Red Potion": 40}, s.potions.Used(), "a big drop seen again is use")
}

// A stack out of sight while the tracking is cut (pause, Reset, map change,
// idle pause) is not counted for what it lost meanwhile.
func TestSessionPotionsOutOfSightAcrossACut(t *testing.T) {
	cuts := []string{"pause", "reset", "map", "idle"}

	for i := range cuts {
		how := cuts[i]

		t.Run(how, func(t *testing.T) {
			clock := &sessionClock{now: testTime()}
			s := potionSession(t, clock, nil)
			s.Start(clock.now)
			gains(s, clock, 30)
			barSeen(s, clock, bar(red(100)), 3)
			barSeen(s, clock, bar(), 3)

			switch how {
			case "pause":
				s.Pause(clock.now)
			case "reset":
				s.Reset()
			case "map":
				mapTestSee(s, clock, mapTestB)
			case "idle":
				idle(s, clock, 20)
			}

			barSeen(s, clock, bar(red(94)), 3)

			switch how {
			case "pause":
				s.Start(clock.now)
				gains(s, clock, 30)
			case "reset":
				for range 2 {
					s.Observe(expReading(60000), clock.now)
				}

				s.Start(clock.now)
				gains(s, clock, 30)
			case "map":
				gains(s, clock, 30)
			case "idle":
				gains(s, clock, 12)
			}

			barSeen(s, clock, bar(red(94)), 3)
			barSeen(s, clock, bar(red(93)), 3)
			assert.Equal(t, map[string]int{"Red Potion": 1}, s.potions.Used())
		})
	}

	clock := &sessionClock{now: testTime()}
	s := potionSession(t, clock, nil)
	s.Start(clock.now)
	gains(s, clock, 30)
	barSeen(s, clock, bar(red(100)), 3)
	barSeen(s, clock, bar(), 3)
	barSeen(s, clock, bar(red(94)), 9)
	assert.Equal(t, map[string]int{"Red Potion": 6}, s.potions.Used(), "out of sight while tracking ran the whole time counts")
}

// What the Snapshot says of the potions: the uses at their prices, the cost
// and its note, and the net mesos, less the cost of the priced potions
// while potions are counted. The prices are the test's own, made up.
func TestSessionPotionCostAndNet(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := potionSession(t, clock, map[string]int64{"Red Potion": 7})

	snap := s.Snapshot(clock.now)
	assert.True(t, snap.PotionsOn)
	assert.Empty(t, snap.Potions)
	assert.False(t, snap.NetKnown, "nothing run yet")

	s.Observe(mesosReading(60000, 10000, valobj.MoneyNone), clock.step())
	s.Observe(mesosReading(60000, 10000, valobj.MoneyNone), clock.step())
	s.Observe(mesosReading(60000, 10000, valobj.MoneyNone), clock.step())
	s.Start(clock.now)

	mesos := hunt(s, clock, 60, 10000, 30, valobj.MoneyNone)
	barSeen(s, clock, bar(red(100), potionSlot{item: "Lemon", count: 50}), 0.5)
	mesos = hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)
	barSeen(s, clock, bar(red(97), potionSlot{item: "Lemon", count: 50}), 0.5)
	hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)

	snap = s.Snapshot(clock.now)
	require.True(t, snap.MesosPerHourKnown)
	assert.Equal(t, []valobj.PotionUse{{Item: "Red Potion", Count: 3, Price: 7}}, snap.Potions)
	assert.Equal(t, int64(21), snap.PotionCost)
	assert.True(t, snap.PotionCostKnown)
	assert.Empty(t, snap.PotionNote)
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained-21, snap.Net)
	assert.Equal(t, valobj.LogPotions{Counted: true, Used: snap.Potions, Cost: 21}, snap.Log.Potions)

	// A Lemon has no price: the cost says so, the net still counts the
	// priced ones.
	barSeen(s, clock, bar(red(97), potionSlot{item: "Lemon", count: 49}), 0.5)

	snap = s.Snapshot(clock.now)
	assert.Equal(t, "No price for: Lemon", snap.PotionNote)
	assert.True(t, snap.NetKnown)

	// Only unpriced potions used: a cost of 0 leaves the mesos earned.
	s.SetPotions(true, nil)

	snap = s.Snapshot(clock.now)
	assert.Zero(t, snap.PotionCost)
	assert.False(t, snap.PotionCostKnown)
	require.True(t, snap.NetKnown, "no price, the net is the mesos earned")
	assert.Equal(t, snap.MesosGained, snap.Net)
	assert.Equal(t, "No price for: Lemon, Red Potion", snap.PotionNote)

	// Off: nothing about potions, and the log counts none.
	s.SetPotions(false, map[string]int64{"Red Potion": 7})

	snap = s.Snapshot(clock.now)
	assert.False(t, snap.PotionsOn)
	assert.Empty(t, snap.Potions)
	require.True(t, snap.NetKnown, "potions off, the net is the mesos earned")
	assert.Equal(t, snap.MesosGained, snap.Net)
	assert.False(t, snap.Log.Potions.Counted)
}

// asOther is look with the slots holding item made SlotOther, as the bar's
// reader reads a return scroll or pet food.
func asOther(look valobj.PotionLook, item string) valobj.PotionLook {
	for i := range look.Slots {
		if look.Slots[i].Item == item {
			look.Slots[i].Kind = valobj.SlotOther
		}
	}

	return look
}

// Phase 16: a return scroll is counted, and with no price it stays out of
// the net: the cost is the priced potions', and the note names the scroll.
// The prices are the test's own, made up.
func TestSessionLeavesUnpricedItemsOutOfTheNet(t *testing.T) {
	const scroll = "Return Scroll - Nearest Town"

	clock := &sessionClock{now: testTime()}
	s := potionSession(t, clock, map[string]int64{"Red Potion": 50})

	s.Observe(mesosReading(60000, 10000, valobj.MoneyNone), clock.step())
	s.Observe(mesosReading(60000, 10000, valobj.MoneyNone), clock.step())
	s.Observe(mesosReading(60000, 10000, valobj.MoneyNone), clock.step())
	s.Start(clock.now)

	mesos := hunt(s, clock, 60, 10000, 30, valobj.MoneyNone)
	barSeen(s, clock, asOther(bar(red(100), potionSlot{item: scroll, count: 5}), scroll), 0.5)
	mesos = hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)
	barSeen(s, clock, asOther(bar(red(95), potionSlot{item: scroll, count: 4}), scroll), 0.5)
	mesos = hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)
	barSeen(s, clock, asOther(bar(red(90), potionSlot{item: scroll, count: 3}), scroll), 0.5)
	hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)

	snap := s.Snapshot(clock.now)
	require.True(t, snap.MesosPerHourKnown)
	assert.Equal(t, []valobj.PotionUse{{Item: "Red Potion", Count: 10, Price: 50}, {Item: scroll, Count: 2}}, snap.Potions)
	assert.Equal(t, int64(500), snap.PotionCost)
	assert.True(t, snap.PotionCostKnown)
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained-500, snap.Net, "the scroll takes nothing off the net")
	assert.Equal(t, "No price for: "+scroll, snap.PotionNote)
	assert.Equal(t, []string{scroll}, s.prices.Unpriced(map[string]int{"Red Potion": 10, scroll: 2}))

	// Only unpriced items used: the net is the mesos earned.
	s.SetPotions(true, nil)

	snap = s.Snapshot(clock.now)
	assert.Zero(t, snap.PotionCost)
	assert.False(t, snap.PotionCostKnown)
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained, snap.Net)

	// A priced potion that was not used, and the scroll that was: the same.
	clock = &sessionClock{now: testTime()}
	s = potionSession(t, clock, map[string]int64{"Red Potion": 50})

	s.Observe(mesosReading(60000, 10000, valobj.MoneyNone), clock.step())
	s.Observe(mesosReading(60000, 10000, valobj.MoneyNone), clock.step())
	s.Observe(mesosReading(60000, 10000, valobj.MoneyNone), clock.step())
	s.Start(clock.now)

	mesos = hunt(s, clock, 60, 10000, 30, valobj.MoneyNone)
	barSeen(s, clock, asOther(bar(red(100), potionSlot{item: scroll, count: 5}), scroll), 0.5)
	mesos = hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)
	barSeen(s, clock, asOther(bar(red(100), potionSlot{item: scroll, count: 4}), scroll), 0.5)
	hunt(s, clock, 3, mesos, 30, valobj.MoneyNone)

	snap = s.Snapshot(clock.now)
	assert.Equal(t, []valobj.PotionUse{{Item: scroll, Count: 1}}, snap.Potions)
	assert.Zero(t, snap.PotionCost)
	assert.False(t, snap.PotionCostKnown)
	require.True(t, snap.NetKnown)
	assert.Equal(t, snap.MesosGained, snap.Net)
	assert.Equal(t, "No price for: "+scroll, snap.PotionNote)
}

// The bar out of sight for a minute while tracking: the cost says so.
func TestSessionSaysThePotionBarIsNotSeen(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := potionSession(t, clock, nil)
	s.Start(clock.now)
	gains(s, clock, 3)
	barSeen(s, clock, bar(red(100)), 0.5)
	barSeen(s, clock, bar(), 0.5)
	gains(s, clock, 59)
	assert.Empty(t, s.Snapshot(clock.now).PotionNote)

	gains(s, clock, 1.5)
	assert.Equal(t, "Potion bar not seen", s.Snapshot(clock.now).PotionNote)

	barSeen(s, clock, bar(red(100)), 0.5)
	assert.Empty(t, s.Snapshot(clock.now).PotionNote, "back in sight")
	assert.True(t, s.Snapshot(clock.now).PotionBarSeen)
}

// partyReading is a look with no EXP change that read the party list.
func partyReading(s *Session, look valobj.PartyLook) *valobj.Reading {
	trusted, _ := s.exp.Trusted()
	r := expReading(trusted.Exp)
	r.Party = look

	return r
}

// A party size is believed once two looks in a row read it;
// until then there is none. A size held while the list is covered counts,
// and says so; an unclear list says nothing; Reset reads it again.
func TestSessionBelievesAPartySizeSeenTwice(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := potionSession(t, clock, nil)

	assert.Zero(t, s.Snapshot(clock.now).Party, "no size read yet")
	assert.Zero(t, s.Snapshot(clock.now).Log.Party)

	four := valobj.PartyLook{Count: 4, Status: valobj.LookOK}
	s.Observe(partyReading(s, four), clock.step())
	assert.Zero(t, s.Snapshot(clock.now).Party, "seen once")

	// A look that did not look at the list, and an unclear one, read no
	// size: they neither count nor break the run (r.party is None).
	s.Observe(partyReading(s, valobj.PartyLook{Status: valobj.LookNone}), clock.step())
	s.Observe(partyReading(s, valobj.PartyLook{Status: valobj.LookUnclear}), clock.step())
	assert.Zero(t, s.Snapshot(clock.now).Party)

	s.Observe(partyReading(s, four), clock.step())

	snap := s.Snapshot(clock.now)
	assert.Equal(t, 4, snap.Party, "seen twice in a row")
	assert.Equal(t, 4, snap.Log.Party)
	assert.False(t, snap.PartyHeld)

	s.Observe(partyReading(s, valobj.PartyLook{Count: 4, Status: valobj.LookHeld}), clock.step())

	snap = s.Snapshot(clock.now)
	assert.Equal(t, 4, snap.Party)
	assert.True(t, snap.PartyHeld)
	assert.Contains(t, snap.Detail, "Can't see the party list: party size kept at 4.")

	alone := valobj.PartyLook{Count: 1, Status: valobj.LookOK}
	s.Observe(partyReading(s, alone), clock.step())
	assert.Equal(t, 4, s.Snapshot(clock.now).Party, "a new size waits for its second look")
	assert.False(t, s.Snapshot(clock.now).PartyHeld)

	s.Observe(partyReading(s, alone), clock.step())
	assert.Equal(t, 1, s.Snapshot(clock.now).Party)

	s.Reset()
	assert.Zero(t, s.Snapshot(clock.now).Party, "Reset reads it again")
}
