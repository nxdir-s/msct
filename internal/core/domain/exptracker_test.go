package domain

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The EXP these tests work with: level 30 takes 95,700 and level 31 takes
// 108,480.
const (
	need30 float64 = 95700
	need31 float64 = 108480
)

// testLevels is the EXP table as production wires it.
func testLevels() *Levels {
	return NewLevels(DefaultRules(), entity.DefaultLevels())
}

// testTime is where a test's clock starts.
func testTime() time.Time {
	return time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
}

// shown is the percentage the bar shows for e EXP of a level that takes
// need: two decimals, cut off (e / need * 10000, truncated, / 100).
func shown(e int64, need float64) float64 {
	return math.Trunc(float64(e)/need*10000) / 100
}

// one is a single guess.
func one(e int64, p float64) []valobj.ExpCandidate {
	return []valobj.ExpCandidate{{Exp: e, Percent: p}}
}

// trackerAt is a started tracker that has seen "e [p%]" three times,
// clean. Most tests start it at level 30 at 50%: 47,850.
func trackerAt(e int64, p float64) *ExpTracker {
	tr := NewExpTracker(DefaultRules(), testLevels())
	tr.Start(testTime())

	for range 3 {
		tr.Observe(one(e, p), true, testTime())
	}

	return tr
}

// feed is one clean reading of e at the level that takes need.
func feed(tr *ExpTracker, e int64, need float64) valobj.ExpVerdict {
	return tr.Observe(one(e, shown(e, need)), true, testTime())
}

// reading is one guess fed to a tracker in a table.
type fedReading struct {
	exp int64
	pct float64
}

// at30 turns EXP values of level 30 into readings.
func at30(exps ...int64) []fedReading {
	out := make([]fedReading, 0, len(exps))

	for i := range exps {
		out = append(out, fedReading{exps[i], shown(exps[i], need30)})
	}

	return out
}

// at31 is the same for level 31.
func at31(exps ...int64) []fedReading {
	out := make([]fedReading, 0, len(exps))

	for i := range exps {
		out = append(out, fedReading{exps[i], shown(exps[i], need31)})
	}

	return out
}

// The scenarios for EXP outliers and for dying.
func TestExpTrackerScenarios(t *testing.T) {
	tests := []struct {
		name string
		// The tracker starts having seen startExp at startPct three
		// times.
		startExp int64
		startPct float64
		feed     []fedReading
		// confident is false for readings fed as untrusted guesses.
		plain bool

		gained   int64
		levelUps int
		deaths   int
		req      float64
		lastNote valobj.ExpNote
		loss     float64
	}{
		{
			name:     "the real number coming back after a misread isn't taken for a level-up",
			startExp: 47850, startPct: 50.0,
			feed:   at30(86130, 86130, 47850, 47850, 47950, 47950), // too high twice, then the real number
			gained: 100, req: need30, lastNote: valobj.ExpNoteCounted,
		},
		{
			name:     "a real level-up counts, and the new level's EXP is known right away",
			startExp: 95500, startPct: 99.79,
			feed:   at31(150, 150, 270), // into level 31
			gained: 200 + 150 + 120, levelUps: 1, req: need31, lastNote: valobj.ExpNoteCounted,
		},
		{
			// "0 [0.00%]" fits the start of the next level, so it waits as
			// a level-up would; nothing is counted for it.
			name:     "a misread 0 doesn't crash or count",
			startExp: 47850, startPct: 50.0,
			feed:   []fedReading{{0, 0.0}},
			gained: 0, req: need30, lastNote: valobj.ExpNoteLevelUpPending,
		},
		{
			name:     "a level-up whose first readings are misread still counts right",
			startExp: 95680, startPct: 99.97,
			feed:   []fedReading{{32, 0.06}, {32, 0.06}, {32, 0.02}, {32, 0.02}, {152, 0.14}}, // 0.02% misread as 0.06%, twice
			gained: 20 + 32 + 120, levelUps: 1, req: need31, lastNote: valobj.ExpNoteCounted,
		},
		{
			name:     "EXP never drops by more than a death costs: a big drop is ignored",
			startExp: 76560, startPct: 80.0,
			feed:   at30(19140, 19140, 76660, 76660), // 80% misread as 20% twice, then the real number
			gained: 100, req: need30, lastNote: valobj.ExpNoteCounted,
		},
		{
			name:     "misreads can't change the level's EXP once it's known from the table",
			startExp: 47850, startPct: 50.0,
			feed: []fedReading{
				{47850, 70.0}, {47850, 70.0}, {47850, 70.0}, {47850, 70.0}, {47850, 70.0},
				{47850, 70.0}, {47850, 70.0}, {47850, 70.0}, {47850, 70.0}, {47850, 70.0},
			},
			plain:  true,
			gained: 0, req: need30, lastNote: valobj.ExpNoteMisread,
		},
		{
			name:     "dying isn't taken off the EXP gained",
			startExp: 47850, startPct: 50.0,
			feed:   at30(48850, 48850, 39280, 39280), // +1,000, then dies: -10% (9,570)
			gained: 1000, deaths: 1, req: need30, lastNote: valobj.ExpNoteDied, loss: 10,
		},
		{
			name:     "after dying, EXP gained counts as usual",
			startExp: 47850, startPct: 50.0,
			feed:   at30(48850, 48850, 39280, 39280, 39780),
			gained: 1500, deaths: 1, req: need30, lastNote: valobj.ExpNoteCounted, loss: 10,
		},
		{
			name:     "dying with less EXP than it costs (down to 0) isn't counted either",
			startExp: 479, startPct: 0.5,
			feed:   at30(0, 0),
			gained: 0, deaths: 1, req: need30, lastNote: valobj.ExpNoteDied, loss: 0.5,
		},
		{
			name:     "a single low reading is ignored",
			startExp: 47850, startPct: 50.0,
			feed:   at30(43065, 47850), // 5% lower once (a misread), then the real number
			gained: 0, req: need30, lastNote: valobj.ExpNoteCounted,
		},
		{
			name:     "a misread that looks like dying, then the real number: no EXP made up",
			startExp: 47850, startPct: 50.0,
			feed:   at30(43065, 43065, 47850, 47950), // the same low misread twice
			gained: 100, req: need30, lastNote: valobj.ExpNoteCounted, loss: 5,
		},
		{
			name:     "a misread a bit too high and the real number after it cancel out",
			startExp: 47850, startPct: 50.0,
			feed:   at30(50721, 50721, 47850, 47950), // 3% too high twice
			gained: 100, req: need30, lastNote: valobj.ExpNoteCounted,
		},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			tr := trackerAt(tt.startExp, tt.startPct)

			var last valobj.ExpVerdict

			for j := range tt.feed {
				last = tr.Observe(one(tt.feed[j].exp, tt.feed[j].pct), !tt.plain, testTime())
			}

			req, known := tr.Requirement()

			assert.Equal(t, tt.gained, tr.Gained(), "gained")
			assert.Equal(t, tt.levelUps, tr.LevelUps(), "level-ups")
			assert.Equal(t, tt.deaths, tr.Deaths(), "deaths")
			assert.True(t, known)
			assert.Equal(t, tt.req, req, "requirement")
			assert.Equal(t, tt.lastNote.String(), last.Note.String(), "the last reading's note")
			assert.InDelta(t, tt.loss, tr.LastLoss(), 0.1, "the share the last death cost")
		})
	}
}

// The level comes from two clean readings, and an untrusted reading never
// sets it.
func TestExpTrackerKnowsTheLevelFromTwoCleanReadings(t *testing.T) {
	tr := NewExpTracker(DefaultRules(), testLevels())

	first := tr.Observe(one(68601, 71.68), true, testTime())
	assert.Equal(t, valobj.ExpVerdict{Note: valobj.ExpNoteCalibrating}, first)

	_, known := tr.Requirement()
	assert.False(t, known, "one clean reading is not enough")

	second := tr.Observe(one(68601, 71.68), true, testTime())
	assert.Equal(t, valobj.ExpVerdict{Accepted: true, Note: valobj.ExpNoteBaseline}, second)

	req, known := tr.Requirement()
	require.True(t, known)
	assert.Equal(t, need30, req)

	level, ok := tr.Level()
	assert.True(t, ok)
	assert.Equal(t, 30, level)

	// "1 [71.68%]" (digits cut off) fits no level.
	tr = NewExpTracker(DefaultRules(), testLevels())
	tr.Observe(one(1, 71.68), false, testTime())
	tr.Observe(one(1, 71.68), false, testTime())

	_, known = tr.Requirement()
	assert.False(t, known, "an untrusted reading doesn't set the level")

	_, ok = tr.Level()
	assert.False(t, ok)
}

// Two clean readings that name different levels do not lock one in; the
// next pair that agrees does.
func TestExpTrackerTableNeedsTwoReadingsInARow(t *testing.T) {
	tr := NewExpTracker(DefaultRules(), testLevels())

	tr.Observe(one(68601, 71.68), true, testTime())                // level 30
	tr.Observe(one(54240, shown(54240, need31)), true, testTime()) // level 31

	_, known := tr.Requirement()
	assert.False(t, known)

	tr.Observe(one(54240, shown(54240, need31)), true, testTime())

	req, known := tr.Requirement()
	require.True(t, known)
	assert.Equal(t, need31, req)
}

// Without the table (a level it does not have) the requirement is learned
// from different readings that agree, and a level-up takes five readings in
// a row.
func TestExpTrackerLearnsARequirementTheTableDoesNotHave(t *testing.T) {
	// No level of the table takes this much.
	const need float64 = 5_000_000

	levels := NewLevels(DefaultRules(), entity.DefaultLevels())
	require.Empty(t, levels.ForReading(2_500_000, 50.0))

	tr := NewExpTracker(DefaultRules(), levels)
	tr.Start(testTime())

	// One reading, however often it is seen, is one piece of evidence.
	for range 4 {
		v := tr.Observe(one(2_500_000, 50.0), false, testTime())
		assert.Equal(t, valobj.ExpNoteCalibrating, v.Note)
	}

	// Different readings that agree: three plain ones make the weight.
	tr.Observe(one(2_501_000, shown(2_501_000, need)), false, testTime())
	v := tr.Observe(one(2_502_000, shown(2_502_000, need)), false, testTime())

	req, known := tr.Requirement()
	require.True(t, known)
	assert.InEpsilon(t, need, req, 0.001)
	assert.Equal(t, valobj.ExpNoteBaseline, v.Note)

	_, ok := tr.Level()
	assert.False(t, ok, "it is no level of the table")

	v = tr.Observe(one(2_503_000, shown(2_503_000, need)), false, testTime())
	assert.Equal(t, valobj.ExpNoteCounted, v.Note)
	assert.Equal(t, int64(1000), tr.Gained())

	// A level-up from 99.9% into a level that takes a little more: four
	// readings wait, the fifth confirms.
	tr = NewExpTracker(DefaultRules(), levels)
	tr.Start(testTime())

	// The third different reading makes the requirement known and is the
	// baseline; the two after it count.
	for i := range int64(5) {
		e := 4_990_000 + i*1000
		tr.Observe(one(e, shown(e, need)), false, testTime())
	}

	require.Equal(t, int64(2000), tr.Gained())

	const next float64 = 5_600_000

	for i := range int64(5) {
		e := 20_000 + i*1000
		v = tr.Observe(one(e, shown(e, next)), false, testTime())

		if i < 4 {
			assert.Equal(t, valobj.ExpNoteLevelUpPending, v.Note, "reading %d", i+1)
			assert.Equal(t, 0, tr.LevelUps())
		}
	}

	assert.Equal(t, valobj.ExpNoteLevelUp, v.Note)
	assert.Equal(t, 1, tr.LevelUps())

	// The rest of the old level (learned, so to within a few EXP) and
	// the new level's 24,000.
	assert.InDelta(t, 2000+(need-4_994_000)+24_000, float64(tr.Gained()), need*0.001)

	// The new level's requirement is learned again from scratch.
	_, known = tr.Requirement()
	assert.False(t, known)
}

// A requirement learned from misreads gives way once the real one has
// clearly more support, and the switch is not counted as a gain.
func TestExpTrackerSwitchesALearnedRequirement(t *testing.T) {
	const need float64 = 5_000_000

	tr := NewExpTracker(DefaultRules(), testLevels())
	tr.Start(testTime())

	// Three different misreads that agree on a requirement of 7,000,000.
	wrong := []int64{3_500_000, 3_507_000, 3_514_000}
	for i := range wrong {
		tr.Observe(one(wrong[i], shown(wrong[i], 7_000_000)), false, testTime())
	}

	req, known := tr.Requirement()
	require.True(t, known)
	assert.InEpsilon(t, 7_000_000.0, req, 0.001)

	// The real bar, read cleanly many times at different values.
	for i := range int64(8) {
		e := 2_500_000 + i*1000
		tr.Observe(one(e, shown(e, need)), true, testTime())
	}

	req, known = tr.Requirement()
	require.True(t, known)
	assert.InEpsilon(t, need, req, 0.001)

	trusted, ok := tr.Trusted()
	require.True(t, ok)
	assert.Equal(t, int64(2_507_000), trusted.Exp)
	assert.Less(t, tr.Gained(), int64(8000), "only real gains after the switch count")
	assert.GreaterOrEqual(t, tr.Gained(), int64(0))
}

// A misread's gain taken back can dip the total below zero; neither rate
// ever shows that.
func TestExpTrackerRatesNeverShowBelowZero(t *testing.T) {
	tr := NewExpTracker(DefaultRules(), testLevels())
	tr.gained, tr.accum = -160, 120*time.Second
	tr.samples = []rateSample{{0, 100}, {60 * time.Second, -60}}

	rate, ok := tr.Rate(testTime())
	assert.True(t, ok)
	assert.Zero(t, rate)

	rolling, ok := tr.RollingRate()
	assert.True(t, ok)
	assert.Zero(t, rolling)
}

func TestExpTrackerStopwatchAndRates(t *testing.T) {
	t0 := testTime()
	at := func(seconds float64) time.Time { return t0.Add(time.Duration(seconds * float64(time.Second))) }

	tr := NewExpTracker(DefaultRules(), testLevels())

	// Nothing counts before Start.
	tr.Observe(one(47850, 50.0), true, at(0))
	tr.Observe(one(47850, 50.0), true, at(1))
	tr.Observe(one(47950, shown(47950, need30)), true, at(2))
	assert.Zero(t, tr.Gained())
	assert.Zero(t, tr.Elapsed(at(2)))
	assert.False(t, tr.Running())

	tr.Start(at(10))
	tr.Start(at(15)) // already running: nothing changes
	assert.True(t, tr.Running())
	assert.Equal(t, 5*time.Second, tr.Elapsed(at(15)))

	_, ok := tr.Rate(at(15))
	assert.False(t, ok, "the session rate needs ten seconds")

	_, ok = tr.RollingRate()
	assert.False(t, ok)

	// 100 EXP every 10 seconds from 20 s to 60 s on the stopwatch.
	e := int64(47950)

	for s := 30.0; s <= 70; s += 10 {
		e += 100
		v := tr.Observe(one(e, shown(e, need30)), true, at(s))
		require.Equal(t, valobj.ExpNoteCounted, v.Note)
	}

	assert.Equal(t, int64(500), tr.Gained())

	rate, ok := tr.Rate(at(70))
	require.True(t, ok)
	assert.InDelta(t, 500.0/60*3600, rate, 1e-6)

	// The rolling rate runs from the first gain to the last: 400 EXP in
	// 40 seconds.
	rolling, ok := tr.RollingRate()
	require.True(t, ok)
	assert.InDelta(t, 400.0/40*3600, rolling, 1e-6)

	// Pausing as of an earlier moment leaves the time after it out.
	tr.Pause(at(65))
	assert.False(t, tr.Running())
	assert.Equal(t, 55*time.Second, tr.Elapsed(at(500)))

	// Paused, a gain moves the trusted EXP and counts nothing.
	tr.Observe(one(e+100, shown(e+100, need30)), true, at(80))
	assert.Equal(t, int64(500), tr.Gained())

	trusted, ok := tr.Trusted()
	require.True(t, ok)
	assert.Equal(t, e+100, trusted.Exp)

	// Samples older than the window fall out as new gains come in.
	tr.Start(at(100))

	e += 100
	for s := 110.0; s <= 500; s += 10 {
		e += 10
		tr.Observe(one(e, shown(e, need30)), true, at(s))
	}

	first, last := tr.samples[0], tr.samples[len(tr.samples)-1]
	assert.LessOrEqual(t, (last.elapsed - first.elapsed).Seconds(), 300.0)
	assert.Greater(t, (last.elapsed - first.elapsed).Seconds(), 280.0)

	rolling, ok = tr.RollingRate()
	require.True(t, ok)
	assert.InDelta(t, 10.0/10*3600, rolling, 1e-6)

	// StartOver: numbers from zero, the level and the EXP kept.
	tr.StartOver()
	assert.Zero(t, tr.Gained())
	assert.Zero(t, tr.Elapsed(at(600)))
	assert.False(t, tr.Running())

	req, known := tr.Requirement()
	assert.True(t, known)
	assert.Equal(t, need30, req)

	trusted, ok = tr.Trusted()
	assert.True(t, ok)
	assert.Equal(t, e, trusted.Exp)

	// Reset: nothing is known any more.
	tr.Reset()

	_, known = tr.Requirement()
	assert.False(t, known)

	_, ok = tr.Trusted()
	assert.False(t, ok)

	_, ok = tr.LastRead()
	assert.False(t, ok)
}

func TestExpTrackerUnreadableAndLongMisfit(t *testing.T) {
	tr := trackerAt(47850, 50.0)

	assert.Equal(t, valobj.ExpVerdict{Note: valobj.ExpNoteUnreadable}, tr.Observe(nil, true, testTime()))
	assert.Equal(t, valobj.ExpVerdict{Note: valobj.ExpNoteUnreadable}, tr.Observe(one(47850, 100.0), true, testTime()))
	assert.Equal(t, valobj.ExpVerdict{Note: valobj.ExpNoteUnreadable}, tr.Observe(one(47850, -1), true, testTime()))

	// The second guess is taken when the first does not fit the level.
	v := tr.Observe([]valobj.ExpCandidate{{Exp: 4785, Percent: 50.0}, {Exp: 47950, Percent: 50.10}}, false, testTime())
	assert.Equal(t, valobj.ExpVerdict{Accepted: true, Note: valobj.ExpNoteCounted}, v)
	assert.Equal(t, int64(100), tr.Gained())

	last, ok := tr.LastRead()
	require.True(t, ok)
	assert.Equal(t, valobj.ExpCandidate{Exp: 47950, Percent: 50.10}, last)

	// Thirty readings in a row that fit no more: the level from the table
	// is worked out again, and counting starts afresh from a baseline.
	for i := range 30 {
		v = tr.Observe(one(60000, 70.0), false, testTime())
		assert.Equal(t, valobj.ExpNoteMisread, v.Note, "reading %d", i+1)
	}

	_, known := tr.Requirement()
	assert.False(t, known)

	_, ok = tr.Trusted()
	assert.False(t, ok)

	tr.Observe(one(54240, 50.0), true, testTime())
	v = tr.Observe(one(54240, 50.0), true, testTime())
	assert.Equal(t, valobj.ExpNoteBaseline, v.Note)

	req, _ := tr.Requirement()
	assert.Equal(t, need31, req)
	assert.Equal(t, int64(100), tr.Gained(), "the change of level is not a gain")
}

// A drop bigger than a death, shown again and again, is carried on from
// after eight readings, without counting it.
func TestExpTrackerCarriesOnFromADropThatStays(t *testing.T) {
	tr := trackerAt(76560, 80.0)

	var v valobj.ExpVerdict

	for i := range 8 {
		v = feed(tr, 19140, need30)

		switch {
		case i == 0:
			assert.Equal(t, valobj.ExpNoteJumpPending, v.Note)
		case i < 7:
			assert.Equal(t, valobj.ExpNoteMisread, v.Note, "reading %d", i+1)
		}
	}

	assert.Equal(t, valobj.ExpVerdict{Accepted: true, Note: valobj.ExpNoteBaseline}, v)
	assert.Zero(t, tr.Gained())

	feed(tr, 19240, need30)
	assert.Equal(t, int64(100), tr.Gained())
}

// A big jump up is believed once a second reading agrees, and then counts.
func TestExpTrackerBelievesABigJumpSeenTwice(t *testing.T) {
	tr := trackerAt(47850, 50.0)

	assert.Equal(t, valobj.ExpNoteJumpPending, feed(tr, 67850, need30).Note)
	assert.Zero(t, tr.Gained())

	assert.Equal(t, valobj.ExpNoteCounted, feed(tr, 67900, need30).Note)
	assert.Equal(t, int64(20050), tr.Gained())
}
