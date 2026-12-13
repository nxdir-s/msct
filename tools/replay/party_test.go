package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/domain"
)

// partyExpected is the expected.json of party-potions-1x.
type partyExpected struct {
	Expect struct {
		Looks      int              `json:"looks"`
		Gained     int64            `json:"gained"`
		Elapsed    float64          `json:"elapsed_seconds"`
		Exp        int64            `json:"exp"`
		Party      int              `json:"party"`
		Prices     map[string]int64 `json:"prices"`
		Used       map[string]int   `json:"potions_used"`
		PotionCost int64            `json:"potion_cost"`
		Entries    []struct {
			Date          string         `json:"date"`
			Map           string         `json:"map"`
			Level         int            `json:"level"`
			Party         int            `json:"party"`
			Exp           int64          `json:"exp"`
			Seconds       float64        `json:"seconds"`
			PotionCost    int64          `json:"potion_cost"`
			Potions       map[string]int `json:"potions"`
			PotionSeconds float64        `json:"potion_seconds"`
		} `json:"entries"`
	} `json:"expect"`
	Frames []struct {
		Party int `json:"party_drawn"`
		Red   int `json:"red"`
		Blue  int `json:"blue"`
	} `json:"frames"`
}

// The drawn session of a party that forms and leaves, with potions drunk
// all along: the party size is believed after two looks, held while the
// list is just gone, and the log has one line per party size that lasted,
// each with the potions of its own stretch at the test's own made-up prices.
// Everything is held to what tools/parity worked out by hand
// (party_session_steps).
func TestReplayOfThePartyAndPotionSessionGivesTheHandWorkedLog(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(drawn, "party-potions-1x")

	data, err := os.ReadFile(filepath.Join(folder, "expected.json"))
	require.NoError(t, err)

	var want partyExpected
	require.NoError(t, json.Unmarshal(data, &want))
	require.Len(t, want.Frames, 60)
	require.Equal(t, map[string]int64{"Red Potion": 7, "Blue Potion": 20}, want.Expect.Prices)

	got := replayOf(t, options{
		dir: folder, insetTop: insetMeasured, prices: want.Expect.Prices,
		potionTable: filepath.Join("..", "..", "testdata", "synth", "potions", "table.json"),
	})
	sum := got.result.Summary

	require.NotNil(t, sum.Final)
	assert.Equal(t, want.Expect.Looks, sum.Looks)
	assert.Equal(t, want.Expect.Looks, sum.Read)
	assert.Zero(t, sum.Failed)
	assert.Empty(t, got.logs, "nothing went wrong on the way")
	assert.Equal(t, want.Expect.Gained, sum.Final.ExpGained)
	assert.Equal(t, time.Duration(want.Expect.Elapsed*float64(time.Second)), sum.Final.Elapsed)
	assert.Equal(t, want.Expect.Exp, sum.Final.Exp)

	// The party and the potions at the end.
	assert.Equal(t, want.Expect.Party, sum.Final.Party)
	assert.False(t, sum.Final.PartyHeld)
	assert.True(t, sum.Final.PotionsOn)
	assert.Equal(t, want.Expect.PotionCost, sum.Final.PotionCost)
	assert.Equal(t, int64(177), sum.Final.PotionCost, "11 reds at 7 and 5 blues at 20")

	used := map[string]int{}
	for i := range sum.Final.Potions {
		used[sum.Final.Potions[i].Item] = sum.Final.Potions[i].Count
	}

	assert.Equal(t, want.Expect.Used, used)
	assert.False(t, sum.Final.NetKnown, "no mesos box in sight: no net")
	assert.False(t, sum.Final.NetPerHourKnown, "no mesos box in sight: no net")

	// Every look's party size, as the headless line says it: believed at
	// the second look that reads it, held ("~") for four looks once the
	// list is gone.
	require.Len(t, got.lines, len(want.Frames)+1+len(want.Expect.Entries))

	party := func(i int) string {
		switch {
		case i == 0:
			return "-"
		case i < 11:
			return "1"
		case i < 45:
			return "3"
		case i < 49:
			return "~3"
		case i < 50:
			return "3"
		default:
			return "1"
		}
	}

	for i := range want.Frames {
		assert.Equal(t, party(i), field(t, got.lines[i], "party"), "look %d", i)
	}

	assert.Contains(t, got.lines[45], "Can't see the party list: party size kept at 3.")
	assert.NotContains(t, got.lines[49], "Can't see the party list")

	// The log: the party of three's stretch and the last one alone, each
	// with its own potions.
	require.Len(t, got.result.Entries, len(want.Expect.Entries))

	for i := range want.Expect.Entries {
		w, e := want.Expect.Entries[i], got.result.Entries[i]

		assert.Equal(t, w.Date, e.Date, "line %d", i)
		assert.Equal(t, w.Map, e.Map, "line %d", i)
		assert.Equal(t, domain.UnknownMap, e.Map, "line %d", i)
		assert.Equal(t, w.Level, e.Level, "line %d", i)
		assert.Equal(t, w.Party, e.Party, "line %d", i)
		assert.Equal(t, w.Exp, e.Exp, "line %d", i)
		assert.InDelta(t, w.Seconds, e.Seconds, 1e-9, "line %d", i)
		assert.Equal(t, w.PotionCost, e.PotionCost, "line %d", i)
		assert.Equal(t, w.Potions, e.Potions, "line %d", i)
		assert.InDelta(t, w.PotionSeconds, e.PotionSeconds, 1e-9, "line %d", i)
		assert.Equal(t, "?", domain.EntryNet(&e), "line %d: the mesos were not read", i)
		assert.Equal(t, "?", domain.EntryNetTotal(&e), "line %d: the mesos were not read", i)
	}

	assert.Equal(t, `entry: date=2026-01-01 map="Unknown map" level=30 job="" party=3 exp=3000 seconds=300.0 mesos=0`, got.lines[len(want.Frames)+1])
	assert.Equal(t, `entry: date=2026-01-01 map="Unknown map" level=30 job="" party=1 exp=800 seconds=80.0 mesos=0`, got.lines[len(want.Frames)+2])

	// Each frame's potion counts are what the bar shows.
	assert.Equal(t, 60, want.Frames[0].Red)
	assert.Equal(t, 99, want.Frames[59].Red)
	assert.Equal(t, 20, want.Frames[59].Blue)
}
