package overlay

import (
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// How long a log line was measured over, long and short.
func TestFmtLogged(t *testing.T) {
	tests := []struct {
		seconds float64
		long    string
		short   string
	}{
		{0, "0 min", "0m"},
		{29, "0 min", "0m"},
		{31, "1 min", "1m"},
		{90, "2 min", "2m"},
		{150, "2 min", "2m"},
		{1500, "25 min", "25m"},
		{3600, "1 h 00 min", "1h 00m"},
		{3900, "1 h 05 min", "1h 05m"},
		{45000, "12 h 30 min", "12h 30m"},
		{-5, "0 min", "0m"},
		{math.NaN(), "0 min", "0m"},
	}

	for i := range tests {
		assert.Equal(t, tests[i].long, fmtLogged(tests[i].seconds, false), "%v", tests[i].seconds)
		assert.Equal(t, tests[i].short, fmtLogged(tests[i].seconds, true), "%v", tests[i].seconds)
	}
}

// A note is cleaned, shown, and joined across lines shown as one.
func TestNotes(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"  a note  ", "a note"},
		{"two\r\nlines\rand a third", "two\nlines\nand a third"},
		{"a\x00b\x07c\x7fd", "abcd"},
		{"tab\tkept", "tab\tkept"},
		{"bad \xff bytes", "bad  bytes"},
		{"\n\n  \n", ""},
	}

	for i := range tests {
		assert.Equal(t, tests[i].want, cleanNote(tests[i].in), "%q", tests[i].in)
		assert.Equal(t, tests[i].want, noteOf(&entity.Entry{Note: tests[i].in}), "%q", tests[i].in)
	}

	entries := []entity.Entry{{Note: "first"}, {Note: ""}, {Note: " first "}, {Note: "second\nline"}, {Note: "\x00"}}
	assert.Equal(t, "first\n\nsecond\nline", notesOf(entries), "each different note once")
	assert.Equal(t, "", notesOf(entries[1:2]))
	assert.Equal(t, "", notesOf(nil))

	// The one-line field shows a note's lines side by side.
	assert.Equal(t, "first / second / line", oneLine(notesOf(entries)))
	assert.Equal(t, "a b", oneLine("a\tb"))
	assert.Equal(t, "", oneLine(""))

	// A note is no longer than noteMax.
	assert.Equal(t, 4000, noteMax)
	assert.Equal(t, "short", clipNote("short"))
	assert.Len(t, []rune(clipNote(strings.Repeat("é", noteMax+50))), noteMax)
}

// A log line's cells; TestNetTotalText has more of the Net.
func TestLogRow(t *testing.T) {
	tests := []struct {
		name  string
		entry entity.Entry
		part  bool
		want  logCells
	}{
		{
			name: "a solo line",
			entry: entity.Entry{Date: "2026-09-30", Map: "Mushroom Meadow II", Level: 27, Job: "Bandit", Party: 1,
				Exp: 6429, Seconds: 1500, Mesos: 1337, MesosSeconds: 1500},
			want: logCells{Date: "Sep 30", Map: "Mushroom Meadow II", Level: "27", Job: "Bandit", Party: "Solo", Time: "25m",
				Exp: "15,430", Mesos: "3,209", NetTotal: "1,337"},
		},
		{
			name: "an estimated line in a party, with a note, from another year",
			entry: entity.Entry{Date: "2025-01-05", Map: "Windy Ridge", Level: 58, Job: "Cleric", Party: 4,
				Exp: 252_210, Seconds: 3600, Estimated: true, Note: " worth it "},
			want: logCells{Date: "Jan 5 '25", Map: "Windy Ridge", Level: "58", Job: "Cleric", Party: "4ppl", Time: "1h 00m",
				Exp: "≈252,210", Mesos: "?", Note: "✎"},
		},
		{
			name:  "nothing known: no level, no class, no party size, no time",
			entry: entity.Entry{Date: "not a date", Map: "Old Quarry Road"},
			want:  logCells{Date: "not a date", Map: "Old Quarry Road", Level: "?", Time: "0m", Exp: "—", Mesos: "?"},
		},
		{
			name: "one party size under a party row: just its own numbers",
			entry: entity.Entry{Date: "2026-09-30", Map: "Windy Ridge", Level: 58, Job: "Bandit", Party: 3,
				Exp: 30_000, Seconds: 300, Mesos: 3000, MesosSeconds: 300, Note: "x"},
			part: true,
			want: logCells{Party: "3ppl", Time: "5m", Exp: "360,000", Mesos: "36,000", NetTotal: "3,000", Note: "✎"},
		},
		{
			name:  "a note that is only blanks is no note",
			entry: entity.Entry{Date: "2026-03-01", Map: "Lantern Marsh", Level: 30, Party: 1, Exp: 100, Seconds: 60, Note: " \n "},
			want:  logCells{Date: "Mar 1", Map: "Lantern Marsh", Level: "30", Party: "Solo", Time: "1m", Exp: "6,000", Mesos: "?"},
		},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, logRow(&tt.entry, tt.part, testYear))
		})
	}

	// The cells go to the columns in the order of their titles.
	cells := logCells{Date: "a", Map: "b", Level: "c", Job: "d", Party: "e", Time: "f", Exp: "g", Mesos: "h", NetTotal: "k", Note: "i"}
	assert.Equal(t, []string{"a", "b", "c", "d", "e", "f", "g", "h", "k", "i"}, cells.list())
	assert.Equal(t, "Net", logTitles()[8])
	assert.Equal(t, "Note", logTitles()[9])
	assert.Equal(t, kit.AlignRight, logAligns()[8], "the Net column stands to the right, as the numbers do")
	assert.Len(t, logTitles(), len(cells.list()))
	assert.Len(t, logAligns(), len(cells.list()))
	assert.Equal(t, "Map", logTitles()[logMapColumn])
}

// The Net cell: the mesos less what the potions cost over the time the mesos
// were counted, the mesos alone without a potion cost counted or with only
// potions that have no price; without the mesos "?" when there is a cost,
// and empty when there is none.
func TestNetTotalText(t *testing.T) {
	tests := []struct {
		name  string
		entry entity.Entry
		want  string
	}{
		{"no potions counted", entity.Entry{Mesos: 9000, MesosSeconds: 600, Seconds: 600}, "9,000"},
		{"counted, but none priced", entity.Entry{Mesos: 9000, MesosSeconds: 600, PotionSeconds: 600}, "9,000"},
		{"a cost without its time", entity.Entry{Mesos: 9000, MesosSeconds: 600, PotionCost: 500}, "9,000"},
		{"the mesos never read", entity.Entry{PotionCost: 500, PotionSeconds: 600}, "?"},
		{"the mesos never read, no cost", entity.Entry{PotionSeconds: 600, Seconds: 600}, ""},
		{"earning, the cost scaled to the mesos' time", entity.Entry{Mesos: 9000, MesosSeconds: 600, PotionCost: 1800, PotionSeconds: 900}, "7,800"},
		{"losing", entity.Entry{Mesos: 1000, MesosSeconds: 3600, PotionCost: 30000, PotionSeconds: 3600}, "-29,000"},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, netTotalText(&tt.entry))
			assert.Equal(t, tt.want, logRow(&tt.entry, false, testYear).NetTotal)
			assert.Equal(t, tt.want, logRow(&tt.entry, true, testYear).NetTotal, "a party size has its own")
		})
	}

	// A party row's Net adds up over all of its party sizes.
	entries := []entity.Entry{
		{ID: 1, Date: "2026-09-30", Map: "Windy Ridge", Party: 2, Seconds: 600, Mesos: 6000, MesosSeconds: 600, PotionCost: 600, PotionSeconds: 600},
		{ID: 2, Date: "2026-09-30", Map: "Windy Ridge", Party: 3, Seconds: 1200, Mesos: 6000, MesosSeconds: 1200, PotionCost: 0, PotionSeconds: 1200},
	}
	assert.Equal(t, "11,400", groupRow(entries, false, testYear).NetTotal)
}

// groupIDs is the IDs of each group's lines, in order.
func groupIDs(groups []logGroup) [][]int64 {
	out := make([][]int64, len(groups))

	for i := range groups {
		for j := range groups[i].entries {
			out[i] = append(out[i], groups[i].entries[j].ID)
		}
	}

	return out
}

// A map's party sizes on one day, level and class are grouped.
func TestPartyGroups(t *testing.T) {
	party := func(id int64, date, name string, level int, job string, size int) entity.Entry {
		return entity.Entry{ID: id, Date: date, Map: name, Level: level, Job: job, Party: size}
	}

	tests := []struct {
		name    string
		entries []entity.Entry
		want    [][]int64
	}{
		{name: "an empty log", entries: nil, want: [][]int64{}},
		{
			name: "party sizes of one map, day, level and class are one row, smallest first, where the first of them stood",
			entries: []entity.Entry{
				party(1, "2026-09-30", "Windy Ridge", 58, "Bandit", 5),
				party(2, "2026-09-30", "Mushroom Meadow II", 58, "Bandit", 1),
				party(3, "2026-09-30", "Windy Ridge", 58, "Bandit", 4),
				party(4, "2026-09-30", "Windy Ridge", 58, "Bandit", 6),
			},
			want: [][]int64{{3, 1, 4}, {2}},
		},
		{
			name: "solo lines and lines whose party size is not known each stand alone",
			entries: []entity.Entry{
				party(1, "2026-09-30", "Windy Ridge", 58, "Bandit", 1),
				party(2, "2026-09-30", "Windy Ridge", 58, "Bandit", 1),
				party(3, "2026-09-30", "Windy Ridge", 58, "Bandit", 0),
				party(4, "2026-09-30", "Windy Ridge", 58, "Bandit", 0),
			},
			want: [][]int64{{1}, {2}, {3}, {4}},
		},
		{
			name: "another day, map, level or class is another row",
			entries: []entity.Entry{
				party(1, "2026-09-30", "Windy Ridge", 58, "Bandit", 2),
				party(2, "2026-09-29", "Windy Ridge", 58, "Bandit", 3),
				party(3, "2026-09-30", "Windy Ridge II", 58, "Bandit", 3),
				party(4, "2026-09-30", "Windy Ridge", 59, "Bandit", 3),
				party(5, "2026-09-30", "Windy Ridge", 58, "Cleric", 3),
				party(6, "2026-09-30", "Windy Ridge", 58, "Bandit", 3),
			},
			want: [][]int64{{1, 6}, {2}, {3}, {4}, {5}},
		},
		{
			name: "one party size alone is a line like any other",
			entries: []entity.Entry{
				party(7, "2026-09-30", "Windy Ridge", 58, "Bandit", 4),
			},
			want: [][]int64{{7}},
		},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			groups := partyGroups(tt.entries)
			assert.Equal(t, tt.want, groupIDs(groups))

			for j := range groups {
				if len(groups[j].entries) == 1 {
					assert.Equal(t, logKey{id: groups[j].entries[0].ID}, groups[j].key)

					continue
				}

				first := &groups[j].entries[0]
				assert.Equal(t, logKey{party: true, date: first.Date, name: first.Map, level: first.Level, job: first.Job}, groups[j].key)
			}
		})
	}

	// The log that was read is left as it was.
	entries := partyEntries()
	partyGroups(entries)
	assert.Equal(t, partyEntries(), entries)
}

// Grouped lines are added up into one row.
func TestMergedAndGroupRow(t *testing.T) {
	groups := partyGroups(partyEntries())
	require.Len(t, groups, 2)
	require.Len(t, groups[0].entries, 3)

	sum := merged(groups[0].entries)
	assert.Equal(t, int64(180_000), sum.Exp)
	assert.Equal(t, 1800.0, sum.Seconds)
	assert.Equal(t, int64(15_000), sum.Mesos)
	assert.Equal(t, 900.0, sum.MesosSeconds)
	assert.True(t, sum.Estimated, "one estimated part makes the whole line an estimate")
	assert.Equal(t, "Windy Ridge", sum.Map)
	assert.Equal(t, 58, sum.Level)

	exact := merged(groups[0].entries[1:])
	assert.False(t, exact.Estimated)

	potions := merged([]entity.Entry{{PotionCost: 400, PotionSeconds: 300}, {PotionCost: 100, PotionSeconds: 600}})
	assert.Equal(t, int64(500), potions.PotionCost)
	assert.Equal(t, 900.0, potions.PotionSeconds)

	assert.Equal(t, entity.Entry{}, merged(nil))

	// The potions are added up in a map of their own: the first line's is
	// left as it was.
	first := entity.Entry{Potions: map[string]int{"Red Potion": 10}, PotionSeconds: 300}
	parts := []entity.Entry{first, {Potions: map[string]int{"Red Potion": 5, "Blue Potion": 2}, PotionSeconds: 300}}
	both := merged(parts)
	assert.Equal(t, map[string]int{"Red Potion": 15, "Blue Potion": 2}, both.Potions)
	assert.Equal(t, map[string]int{"Red Potion": 10}, parts[0].Potions)
	assert.Equal(t, map[string]int{"Red Potion": 10}, first.Potions)
	assert.Nil(t, merged(groups[0].entries).Potions, "no counts, no map")

	// EXP/hr and mesos/hr over all of their time, the sizes from the
	// smallest to the biggest, the net (no potions, so the mesos in all),
	// and the mark of a note any of them has.
	want := logCells{Date: "Sep 30", Map: "Windy Ridge", Level: "58", Job: "Bandit", Party: "2–4ppl ▸", Time: "30m",
		Exp: "≈360,000", Mesos: "60,000", NetTotal: "15,000", Note: "✎"}
	assert.Equal(t, want, groupRow(groups[0].entries, false, testYear))

	want.Party = "2–4ppl ▾"
	assert.Equal(t, want, groupRow(groups[0].entries, true, testYear))

	unnoted := groupRow(groups[0].entries[1:], false, testYear)
	assert.Equal(t, "3–4ppl ▸", unnoted.Party)
	assert.Equal(t, "", unnoted.Note)
	assert.Equal(t, "480,000", unnoted.Exp)

	assert.Equal(t, logCells{}, groupRow(nil, false, testYear))
}

// What the log panel says about a line's potions: nothing when they were
// not counted, that none was counted, or each item by name.
func TestPotionsUsedText(t *testing.T) {
	assert.Empty(t, potionsUsedText(&entity.Entry{Potions: map[string]int{"Red Potion": 4}}), "not counted")
	assert.Equal(t, textNoneCounted, potionsUsedText(&entity.Entry{PotionSeconds: 300}))
	assert.Equal(t, textNoneCounted, potionsUsedText(&entity.Entry{Potions: map[string]int{"Red Potion": 0}, PotionSeconds: 300}))

	e := entity.Entry{Potions: map[string]int{"Red Potion": 1204, "Blue Potion": 12}, PotionSeconds: 300}
	assert.Equal(t, "Potions used: Blue Potion ×12 · Red Potion ×1,204", potionsUsedText(&e))
}

// What the log panel says about a line's throwing stars: nothing when they
// were not counted, otherwise how many, 0 included.
func TestStarsUsedText(t *testing.T) {
	assert.Empty(t, starsUsedText(&entity.Entry{Stars: 12}), "not counted")
	assert.Equal(t, "Throwing stars used: 0", starsUsedText(&entity.Entry{StarSeconds: 300}))
	assert.Equal(t, "Throwing stars used: 1,234", starsUsedText(&entity.Entry{Stars: 1234, StarSeconds: 300}))
}

// A row's throwing stars: a line's own, and on a party row every size's
// together.
func TestLogLineStars(t *testing.T) {
	entries := partyEntries()
	entries[0].Stars, entries[0].StarSeconds = 700, 600
	entries[2].Stars, entries[2].StarSeconds = 41, 300

	lines := logLines(entries, map[logKey]bool{partyKey(): true}, testYear)
	require.Len(t, lines, 5)

	assert.Equal(t, "Throwing stars used: 741", lines[0].stars(), "the party row adds its sizes up")
	assert.Empty(t, lines[1].stars(), "the party of two's were not counted")
	assert.Equal(t, "Throwing stars used: 41", lines[2].stars())
	assert.Equal(t, "Throwing stars used: 700", lines[3].stars())
	assert.Empty(t, lines[4].stars())

	sum := merged(entries)
	assert.Equal(t, int64(741), sum.Stars)
	assert.InDelta(t, 900.0, sum.StarSeconds, 0)

	none := logLine{}
	assert.Empty(t, none.stars())
}

// A row's potions: a line's own, and on a party row every size's together.
func TestLogLinePotions(t *testing.T) {
	entries := partyEntries()
	entries[0].Potions, entries[0].PotionSeconds = map[string]int{"Red Potion": 20}, 600
	entries[2].Potions, entries[2].PotionSeconds = map[string]int{"Red Potion": 5, "Blue Potion": 1}, 300

	lines := logLines(entries, map[logKey]bool{partyKey(): true}, testYear)
	require.Len(t, lines, 5)

	assert.Equal(t, "Potions used: Blue Potion ×1 · Red Potion ×25", lines[0].potions(), "the party row adds its sizes up")
	assert.Empty(t, lines[1].potions(), "the party of two's were not counted")
	assert.Equal(t, "Potions used: Blue Potion ×1 · Red Potion ×5", lines[2].potions(), "an open size has its own")
	assert.Equal(t, "Potions used: Red Potion ×20", lines[3].potions())
	assert.Empty(t, lines[4].potions())
	assert.Equal(t, map[string]int{"Red Potion": 20}, lines[0].entries[2].Potions, "the sum is not written into a line")

	none := logLine{}
	assert.Empty(t, none.potions())
}

// The table: a row for each group, and a row for each party size under a
// party row that is open.
func TestLogLines(t *testing.T) {
	shut := logLines(partyEntries(), nil, testYear)
	require.Len(t, shut, 2)

	assert.True(t, shut[0].merged)
	assert.False(t, shut[0].open)
	assert.Equal(t, partyKey(), shut[0].key)
	assert.Equal(t, "2–4ppl ▸", shut[0].cells.Party)
	assert.Len(t, shut[0].entries, 3)

	assert.False(t, shut[1].merged)
	assert.Equal(t, logKey{id: 4}, shut[1].key)
	assert.Equal(t, "Solo", shut[1].cells.Party)
	assert.Equal(t, "✎", shut[1].cells.Note)

	open := logLines(partyEntries(), map[logKey]bool{partyKey(): true}, testYear)
	require.Len(t, open, 5)
	assert.True(t, open[0].open)
	assert.Equal(t, "2–4ppl ▾", open[0].cells.Party)

	sizes := [3]string{"2ppl", "3ppl", "4ppl"}
	ids := [3]int64{2, 3, 1}

	for i := range sizes {
		part := &open[1+i]

		assert.True(t, part.part)
		assert.False(t, part.merged)
		assert.Equal(t, logKey{id: ids[i]}, part.key)
		assert.Equal(t, sizes[i], part.cells.Party)
		assert.Equal(t, "", part.cells.Map, "a part shows just its own numbers")
		require.Len(t, part.entries, 1)
		assert.Equal(t, ids[i], part.entries[0].ID)
	}

	assert.Equal(t, "✎", open[1].cells.Note)
	assert.Equal(t, "", open[2].cells.Note)
	assert.Equal(t, logKey{id: 4}, open[4].key)

	assert.Empty(t, logLines(nil, nil, testYear))
}

// What the panel says about a row.
func TestLogLineWords(t *testing.T) {
	lines := logLines(partyEntries(), map[logKey]bool{partyKey(): true}, testYear)
	require.Len(t, lines, 5)

	row, part, solo := &lines[0], &lines[1], &lines[4]

	assert.Equal(t, "Sep 30 · Windy Ridge", row.name(testYear))
	assert.Equal(t, "Sep 30 · Windy Ridge · 2ppl", part.name(testYear))
	assert.Equal(t, "Sep 29 · Mushroom Meadow II", solo.name(testYear))
	assert.Equal(t, "Note for Sep 29 · Mushroom Meadow II (kept on this Mac only)", solo.noteTitle(testYear))

	assert.Equal(t, "Windy Ridge: parties of 2, 3 and 4, over 30 min of non-stop EXP gain in all. Click it to hide each party size.", row.hint())
	assert.Equal(t, "Mushroom Meadow II: measured over 25 min of non-stop EXP gain.", solo.hint())

	shut := logLines(partyEntries()[:2], nil, testYear)
	assert.Equal(t, "Windy Ridge: parties of 2 and 4, over 25 min of non-stop EXP gain in all. Click it to see each party size.", shut[0].hint())

	assert.Equal(t, "Delete these 3 log entries? The notes on them will be deleted too. (Sep 30 · Windy Ridge)", row.deleteQuestion(testYear))
	assert.Equal(t, "Delete this log entry? The note on it will be deleted too. (Sep 29 · Mushroom Meadow II)", solo.deleteQuestion(testYear))
	assert.Equal(t, "Delete this log entry? (Sep 30 · Windy Ridge · 3ppl)", lines[2].deleteQuestion(testYear))

	assert.Equal(t, "Delete all 3 party sizes", row.deleteText())
	assert.Equal(t, "Delete entry", solo.deleteText())

	empty := &logLine{}
	assert.Equal(t, "", empty.name(testYear))
	assert.Equal(t, "", empty.hint())
}
