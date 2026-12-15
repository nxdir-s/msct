package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// potionsFeed is the potions counted so far as the session hands them to
// the log, at the test's own made-up prices: a Red Potion 7, a Blue Potion
// 20.
func potionsFeed(reds, blues int) valobj.LogPotions {
	used := []valobj.PotionUse{}

	if blues > 0 {
		used = append(used, valobj.PotionUse{Item: "Blue Potion", Count: blues, Price: 20})
	}

	if reds > 0 {
		used = append(used, valobj.PotionUse{Item: "Red Potion", Count: reds, Price: 7})
	}

	return valobj.LogPotions{Counted: true, Used: used, Cost: int64(reds*7 + blues*20)}
}

// A stretch's potions are what was used between its first look and its
// last, and a second stretch on the same line adds its own.
func TestJournalLogsTheStretchesPotions(t *testing.T) {
	r := newLogTestRun(t)

	// Two reds were drunk before the stretch began: not its own.
	r.feed.Potions = potionsFeed(2, 0)
	require.Empty(t, r.farm(150))

	r.feed.Potions = potionsFeed(6, 1)
	require.Len(t, r.farm(160), 1)

	lines := r.db.list()
	require.Len(t, lines, 1)

	first := lines[0]
	assert.Equal(t, int64(4*7+20), first.PotionCost)
	assert.Equal(t, map[string]int{"Red Potion": 4, "Blue Potion": 1}, first.Potions)
	assert.InDelta(t, first.Seconds, first.PotionSeconds, 1e-9, "counted over the whole stretch")

	// The next stretch starts from what was used when the first was
	// written.
	r.feed.Potions = potionsFeed(9, 1)
	require.Len(t, r.farm(300), 1)

	lines = r.db.list()
	require.Len(t, lines, 1, "the same day, map, level, class and party: one line")

	both := lines[0]
	assert.Equal(t, int64(4*7+20+3*7), both.PotionCost)
	assert.Equal(t, map[string]int{"Red Potion": 7, "Blue Potion": 1}, both.Potions)
	assert.InDelta(t, both.Seconds, both.PotionSeconds, 1e-9)

	// Potions not counted (switched off): a stretch with no potion time,
	// which is not a cost of 0; the line keeps what it had.
	r.feed.Potions = valobj.LogPotions{}
	require.Len(t, r.farm(300), 1)

	lines = r.db.list()
	require.Len(t, lines, 1)
	assert.Equal(t, both.PotionCost, lines[0].PotionCost)
	assert.InDelta(t, both.PotionSeconds, lines[0].PotionSeconds, 1e-9)
	assert.Greater(t, lines[0].Seconds, lines[0].PotionSeconds)
}

// A party size not read yet is playing alone to the log: reading "alone"
// later neither starts the stretch over nor makes another line.
func TestJournalTakesAnUnreadPartyForAlone(t *testing.T) {
	r := newLogTestRun(t)
	r.feed.Party = 0
	require.Empty(t, r.farm(100))

	r.feed.Party = 1
	assert.Len(t, r.farm(210), 1, "the stretch carried on")

	r.feed.Party = 0
	require.Len(t, r.farm(300), 1)
	assert.Len(t, r.db.list(), 1, "one line for both")

	// A real party is another line, and starts the stretch over.
	r.feed.Party = 3
	logged := r.farm(305)
	require.Len(t, logged, 1)
	assert.GreaterOrEqual(t, logged[0], 300)
	assert.Len(t, r.db.list(), 2)
}

// The line that is copied carries the net mesos in all whenever its mesos
// were counted: less what its potions cost, with the test's own prices, or
// the mesos alone when they cost nothing.
func TestEntryLineCarriesTheNet(t *testing.T) {
	e := entity.Entry{
		Date: "2026-10-11", Map: "The Vale of Wild Geese II", Level: 29, Party: 4,
		Exp: 51862, Seconds: 3600, Mesos: 32713, MesosSeconds: 3600,
		PotionCost: 2400, Potions: map[string]int{"Red Potion": 300}, PotionSeconds: 1800,
	}

	assert.Equal(t, "Oct 11th, 2026 - The Vale of Wild Geese II - Lv 29 - 4ppl party - 51,862exp/hr - 32,713mesos/hr - 27,913net - Red Potion x300 - 1 h 00 min", EntryLine(&e))
	assert.Equal(t, "27,913", EntryNetTotal(&e), "an hour of mesos less the cost of an hour of potions")

	// Mesos counted for half the hour the potions were: the cost over that
	// half hour comes off.
	half := e
	half.Mesos, half.MesosSeconds, half.PotionSeconds = 16000, 1800, 3600
	assert.Equal(t, "14,800", EntryNetTotal(&half))
	assert.Contains(t, EntryLine(&half), " - 32,000mesos/hr - 14,800net - ")

	e.PotionCost = 80000
	assert.Equal(t, "-127,287", EntryNetTotal(&e), "more spent than earned")

	// A cost of 0 (no price was set), or potions not counted: the net is
	// the mesos.
	free := e
	free.PotionCost = 0
	assert.Equal(t, "32,713", EntryNetTotal(&free), "a cost of 0: no price was set")
	assert.Contains(t, EntryLine(&free), " - 32,713mesos/hr - 32,713net - Red Potion x300 - ")

	uncounted := e
	uncounted.Potions, uncounted.PotionSeconds = nil, 0
	assert.Equal(t, "32,713", EntryNetTotal(&uncounted), "potions were not counted")
	assert.Equal(t, "Oct 11th, 2026 - The Vale of Wild Geese II - Lv 29 - 4ppl party - 51,862exp/hr - 32,713mesos/hr - 32,713net - 1 h 00 min", EntryLine(&uncounted))

	// The mesos not read: "?" with a priced cost, no net without one.
	e.MesosSeconds = 0
	assert.Equal(t, "?", EntryNetTotal(&e), "the mesos were not read")
	assert.Contains(t, EntryLine(&e), " - ?mesos/hr - ?net - ")

	e.PotionCost = 0
	assert.Empty(t, EntryNetTotal(&e), "the mesos were not read and the potions cost nothing")
	assert.Equal(t, "Oct 11th, 2026 - The Vale of Wild Geese II - Lv 29 - 4ppl party - 51,862exp/hr - ?mesos/hr - Red Potion x300 - 1 h 00 min", EntryLine(&e))

	e.PotionCost, e.PotionSeconds = 2400, 0
	assert.Empty(t, EntryNetTotal(&e), "the mesos were not read and the potions were not counted")
	assert.NotContains(t, EntryLine(&e), "net")
}

// Potions with no price take nothing off the net, and the line still says
// what was used.
func TestEntryLineCarriesPotionsWithoutAPrice(t *testing.T) {
	e := entity.Entry{
		Date: "2026-10-11", Map: "Rocky Road II", Level: 27, Job: "Bandit", Party: 1,
		Exp: 15429, Seconds: 1500, Mesos: 1337, MesosSeconds: 1500,
		Potions: map[string]int{"Orange Potion": 25}, PotionSeconds: 1500,
	}

	assert.Equal(t, "Oct 11th, 2026 - Rocky Road II - Lv 27 - Bandit - Solo - 37,030exp/hr - 3,209mesos/hr - 1,337net - Orange Potion x25 - 25 min", EntryLine(&e))
}

// Phase 16: an unpriced return scroll is logged and listed, and its line's
// net is its mesos.
func TestEntryLineCarriesAnUnpricedScroll(t *testing.T) {
	const scroll = "Return Scroll - Nearest Town"

	r := newLogTestRun(t)
	r.feed.Potions = valobj.LogPotions{Counted: true, Used: []valobj.PotionUse{}}
	require.Empty(t, r.farm(150))

	r.feed.Potions = valobj.LogPotions{Counted: true, Used: []valobj.PotionUse{{Item: scroll, Count: 2}}}
	require.Len(t, r.farm(160), 1)

	lines := r.db.list()
	require.Len(t, lines, 1)
	assert.Equal(t, map[string]int{scroll: 2}, lines[0].Potions)
	assert.Zero(t, lines[0].PotionCost)

	e := entity.Entry{
		Date: "2026-12-14", Map: "Rocky Road II", Level: 27, Job: "Bandit", Party: 1,
		Exp: 15429, Seconds: 1500, Mesos: 1337, MesosSeconds: 1500,
		Potions: map[string]int{scroll: 2}, PotionSeconds: 1500,
	}

	assert.Equal(t, "1,337", EntryNetTotal(&e), "an unpriced scroll takes nothing off the net")
	assert.Equal(t, scroll+" x2", EntryPotions(&e))
	assert.Equal(t, "Dec 14th, 2026 - Rocky Road II - Lv 27 - Bandit - Solo - 37,030exp/hr - 3,209mesos/hr - 1,337net - "+scroll+" x2 - 25 min", EntryLine(&e))
}

// A line that used no potions has no potions part, whether its potions were
// counted or not; its net is its mesos.
func TestEntryLineWithoutPotions(t *testing.T) {
	e := entity.Entry{
		Date: "2026-10-08", Map: "Rocky Road II", Level: 27, Job: "Bandit", Party: 1,
		Exp: 6429, Seconds: 1500, Mesos: 1337, MesosSeconds: 1500,
		Potions: map[string]int{}, PotionSeconds: 1500,
	}

	want := "Oct 8th, 2026 - Rocky Road II - Lv 27 - Bandit - Solo - 15,430exp/hr - 3,209mesos/hr - 1,337net - 25 min"
	assert.Equal(t, want, EntryLine(&e))
	assert.Empty(t, EntryPotions(&e))

	e.Potions, e.PotionSeconds = nil, 0
	assert.Equal(t, want, EntryLine(&e), "potions not counted")
}

// The potions are listed by name, with a comma between two items and none
// inside a count.
func TestEntryPotionsInNameOrder(t *testing.T) {
	e := entity.Entry{Potions: map[string]int{"Red Potion": 1204, "Blue Potion": 12, "White Potion": 0}}

	assert.Equal(t, "Blue Potion x12, Red Potion x1204", EntryPotions(&e))
}
