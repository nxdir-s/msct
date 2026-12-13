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

// The line that is copied carries the net mesos/hr and the net mesos in all
// when its potions cost something, with the test's own prices.
func TestEntryLineCarriesTheNet(t *testing.T) {
	e := entity.Entry{
		Date: "2026-10-11", Map: "The Vale of Wild Geese II", Level: 29, Party: 4,
		Exp: 51862, Seconds: 3600, Mesos: 32713, MesosSeconds: 3600,
		PotionCost: 2400, Potions: map[string]int{"Red Potion": 300}, PotionSeconds: 1800,
	}

	assert.Equal(t, "Oct 11th, 2026 - The Vale of Wild Geese II - Lv 29 - 4ppl party - 51,862exp/hr - 32,713mesos/hr - 27,913net/hr - 27,913net - 1 h 00 min", EntryLine(&e))
	assert.Equal(t, "27,913", EntryNet(&e))
	assert.Equal(t, "27,913", EntryNetTotal(&e), "an hour of mesos: the total is the rate")

	// Mesos counted for half the hour the potions were: the cost over that
	// half hour comes off, and the total is the rate times half an hour.
	half := e
	half.Mesos, half.MesosSeconds, half.PotionSeconds = 16000, 1800, 3600
	assert.Equal(t, "29,600", EntryNet(&half))
	assert.Equal(t, "14,800", EntryNetTotal(&half))
	assert.Contains(t, EntryLine(&half), " - 29,600net/hr - 14,800net - ")

	e.PotionCost = 80000
	assert.Equal(t, "-127,287", EntryNet(&e), "more spent than earned")
	assert.Equal(t, "-127,287", EntryNetTotal(&e), "more spent than earned")

	e.MesosSeconds = 0
	assert.Equal(t, "?", EntryNet(&e), "the mesos were not read")
	assert.Equal(t, "?", EntryNetTotal(&e), "the mesos were not read")
	assert.Contains(t, EntryLine(&e), " - ?mesos/hr - ?net/hr - ?net - ")

	e.PotionCost = 0
	assert.Empty(t, EntryNet(&e), "a cost of 0: no price was set")
	assert.Empty(t, EntryNetTotal(&e), "a cost of 0: no price was set")

	e.PotionCost, e.PotionSeconds = 2400, 0
	assert.Empty(t, EntryNet(&e), "potions were not counted")
	assert.Empty(t, EntryNetTotal(&e), "potions were not counted")
}
