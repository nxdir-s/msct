package domain

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// Short names for where a level came from: the badge, typed in, or none.
const (
	badge valobj.LevelSource = valobj.LevelSourceBadge
	typed valobj.LevelSource = valobj.LevelSourceTyped
	none  valobj.LevelSource = valobj.LevelSourceNone
)

// pctStep is one thing done to a tracker in a scenario: a reading of a bar
// without a number (pct, with the level read at that look or zero), a
// reading of a bar with its number (exact), a level typed in (setLevel) or
// the level forgotten (forget). times repeats it; zero is once.
type pctStep struct {
	pct    float64
	level  int
	source valobj.LevelSource

	exact    *fedReading
	setLevel int
	forget   bool

	times int
}

// pct is a reading of a bar without a number.
func pct(p float64, level int, source valobj.LevelSource) pctStep {
	return pctStep{pct: p, level: level, source: source}
}

// repeat is step done n times.
func repeat(n int, step pctStep) pctStep {
	step.times = n

	return step
}

// pctTracker is a started tracker that has seen "[p%]" with that level
// three times.
func pctTracker(level int, p float64, source valobj.LevelSource) *ExpTracker {
	tr := NewExpTracker(DefaultRules(), testLevels())
	tr.Start(testTime())

	for range 3 {
		tr.ObservePercent(p, level, source, testTime())
	}

	return tr
}

// newTracker is a started tracker that has seen nothing.
func newTracker() *ExpTracker {
	tr := NewExpTracker(DefaultRules(), testLevels())
	tr.Start(testTime())

	return tr
}

// play runs the steps and returns every verdict.
func play(tr *ExpTracker, steps []pctStep) []valobj.ExpVerdict {
	var out []valobj.ExpVerdict

	for i := range steps {
		step := steps[i]

		for range max(1, step.times) {
			switch {
			case step.forget:
				tr.ForgetLevel()
			case step.setLevel != 0:
				tr.SetLevel(step.setLevel, typed)
			case step.exact != nil:
				out = append(out, tr.Observe(one(step.exact.exp, step.exact.pct), true, testTime()))
			default:
				out = append(out, tr.ObservePercent(step.pct, step.level, step.source, testTime()))
			}
		}
	}

	return out
}

// levelOf is the tracker's level, zero while unknown.
func levelOf(tr *ExpTracker) int {
	level, ok := tr.Level()
	if !ok {
		return 0
	}

	return level
}

// expOf is the tracker's trusted EXP, -1 while it has none.
func expOf(tr *ExpTracker) int64 {
	got, ok := tr.Trusted()
	if !ok {
		return -1
	}

	return got.Exp
}

// The scenarios for a bar that shows only a percentage. Level 30 takes
// 95,700 EXP and level 31 108,480.
func TestExpTrackerPercentScenarios(t *testing.T) {
	need56, ok := testLevels().Need(56)
	require.True(t, ok)

	// The four clean readings of level 56 at 90 to 93%, fed before the
	// bar loses its number.
	var numbered56 []pctStep

	shares := []float64{0.90, 0.91, 0.92, 0.93}

	for i := range shares {
		share := shares[i]

		numbered56 = append(numbered56, pctStep{exact: &fedReading{
			exp: int64(math.RoundToEven(float64(need56) * share)),
			pct: math.Round(share*10000) / 100,
		}})
	}

	last := func(got []valobj.ExpVerdict) valobj.ExpVerdict {
		return got[len(got)-1]
	}

	tests := []struct {
		name  string
		start func() *ExpTracker
		steps []pctStep
		check func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict)
	}{
		{
			name:  "with no level there is nothing to estimate from, and it says so",
			start: newTracker,
			steps: []pctStep{pct(50, 0, none)},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, valobj.ExpVerdict{Note: valobj.ExpNoteLevelWaiting}, last(got))
				assert.Equal(t, int64(-1), expOf(tr))
				assert.Zero(t, levelOf(tr))

				_, known := tr.Requirement()
				assert.False(t, known)
			},
		},
		{
			name:  "a level out of the EXP table is not guessed",
			start: func() *ExpTracker { return NewExpTracker(DefaultRules(), testLevels()) },
			steps: []pctStep{pct(50, 150, badge)},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, valobj.ExpVerdict{Note: valobj.ExpNoteLevelUnsupported}, last(got))
				assert.Zero(t, levelOf(tr))
			},
		},
		{
			name:  "a read level and a % give a baseline and an estimated EXP",
			start: func() *ExpTracker { return pctTracker(30, 50, badge) },
			check: func(t *testing.T, tr *ExpTracker, _ []valobj.ExpVerdict) {
				assert.Equal(t, int64(47850), expOf(tr))
				assert.Equal(t, 30, levelOf(tr))
				assert.True(t, tr.Estimated())
				assert.True(t, tr.PercentMode())
			},
		},
		{
			name:  "a % that moves up counts as the EXP it is worth",
			start: func() *ExpTracker { return pctTracker(30, 50, badge) },
			steps: []pctStep{repeat(2, pct(51, 30, badge))},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, int64(957), tr.Gained())
				assert.Equal(t, valobj.ExpVerdict{Accepted: true, Note: valobj.ExpNoteCounted}, last(got))
			},
		},
		{
			name:  "an exact tracker is not marked as an estimate",
			start: func() *ExpTracker { return trackerAt(47850, 50) },
			check: func(t *testing.T, tr *ExpTracker, _ []valobj.ExpVerdict) {
				assert.False(t, tr.Estimated())
				assert.False(t, tr.PercentMode())
			},
		},
		{
			name:  "when the number goes, the level it showed carries on, with no jump",
			start: func() *ExpTracker { return trackerAt(47850, 50) },
			steps: []pctStep{pct(51, 0, none), pct(51, 0, none), pct(52, 0, none)},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				// The first reading without the number is a fresh
				// baseline, not a gain of 957.
				assert.Equal(t, valobj.ExpNoteBaseline, got[0].Note)
				assert.Equal(t, int64(957), tr.Gained())
				assert.Equal(t, int64(49764), expOf(tr))
				assert.True(t, tr.Estimated())
				assert.Equal(t, none, tr.LevelSource())
			},
		},
		{
			name:  "and when the number comes back, its rounding is not EXP either",
			start: func() *ExpTracker { return trackerAt(47850, 50) },
			steps: []pctStep{
				pct(51, 0, none), pct(51, 0, none), pct(52, 0, none),
				{exact: &fedReading{49800, 52.04}}, {exact: &fedReading{49900, 52.14}},
			},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, valobj.ExpNoteBaseline, got[3].Note)
				assert.Equal(t, int64(957+100), tr.Gained())
				assert.True(t, tr.Estimated(), "the numbers stay marked once some of them were estimated")
				assert.False(t, tr.PercentMode())
			},
		},
		{
			name:  "dying on a %-only bar is not taken off the EXP gained",
			start: func() *ExpTracker { return pctTracker(30, 50, badge) },
			steps: []pctStep{repeat(2, pct(38, 30, badge))},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, valobj.ExpNoteDied, last(got).Note)
				assert.Zero(t, tr.Gained())
				assert.Equal(t, 1, tr.Deaths())
			},
		},
		{
			name:  "a % that wraps with the same level still showing waits for the new level",
			start: func() *ExpTracker { return pctTracker(30, 99.79, badge) },
			steps: []pctStep{pct(0.3, 30, badge)},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, valobj.ExpVerdict{Note: valobj.ExpNoteWrapped}, last(got))
				assert.Zero(t, tr.LevelUps())
				assert.Equal(t, int64(95499), expOf(tr))
			},
		},
		{
			name:  "and with no level read at all it waits too",
			start: func() *ExpTracker { return pctTracker(30, 99.79, badge) },
			steps: []pctStep{pct(0.3, 30, badge), pct(0.3, 0, none)},
			check: func(t *testing.T, _ *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, valobj.ExpNoteWrapped, last(got).Note)
			},
		},
		{
			name:  "the next level read twice makes a level-up",
			start: func() *ExpTracker { return pctTracker(30, 99.79, badge) },
			steps: []pctStep{pct(0.3, 30, badge), pct(0.3, 0, none), repeat(2, pct(0.3, 31, badge))},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, valobj.ExpVerdict{Note: valobj.ExpNoteLevelUpPending}, got[2])
				assert.Equal(t, valobj.ExpVerdict{Accepted: true, Note: valobj.ExpNoteLevelUp}, last(got))
				assert.Equal(t, 1, tr.LevelUps())
				assert.Equal(t, int64(201+325), tr.Gained())
				assert.Equal(t, int64(325), expOf(tr))

				need, _ := tr.Requirement()
				assert.InDelta(t, 108480.0, need, 0)
				assert.Equal(t, badge, tr.LevelSource())
			},
		},
		{
			name:  "and counting carries on in the new level",
			start: func() *ExpTracker { return pctTracker(30, 99.79, badge) },
			steps: []pctStep{pct(0.3, 30, badge), pct(0.3, 0, none), repeat(2, pct(0.3, 31, badge)), pct(0.8, 31, badge)},
			check: func(t *testing.T, tr *ExpTracker, _ []valobj.ExpVerdict) {
				assert.Equal(t, int64(201+325+868-325), tr.Gained())
			},
		},
		{
			name:  "a new level seen only once is not a level-up",
			start: func() *ExpTracker { return pctTracker(30, 99.79, badge) },
			steps: []pctStep{pct(0.3, 31, badge), pct(0.3, 30, badge)},
			check: func(t *testing.T, tr *ExpTracker, _ []valobj.ExpVerdict) {
				assert.Zero(t, tr.LevelUps())
			},
		},
		{
			name:  "a level that jumps by two without the % wrapping is no level-up",
			start: func() *ExpTracker { return pctTracker(30, 50, badge) },
			steps: []pctStep{repeat(2, pct(50, 32, badge))},
			check: func(t *testing.T, tr *ExpTracker, _ []valobj.ExpVerdict) {
				assert.Zero(t, tr.LevelUps())
			},
		},
		{
			name:  "a read level replaces a typed one when nothing was counted yet",
			start: func() *ExpTracker { return pctTracker(30, 50, typed) },
			steps: []pctStep{pct(50, 31, badge)},
			check: func(t *testing.T, tr *ExpTracker, _ []valobj.ExpVerdict) {
				assert.Equal(t, 31, levelOf(tr))
				assert.Equal(t, badge, tr.LevelSource())
				assert.Equal(t, int64(54240), expOf(tr))
			},
		},
		{
			name:  "but not once EXP was counted: it says the level changed",
			start: func() *ExpTracker { return pctTracker(30, 50, badge) },
			steps: []pctStep{repeat(2, pct(51, 30, badge)), pct(51, 31, badge)},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, valobj.ExpVerdict{Note: valobj.ExpNoteLevelChanged}, last(got))
				assert.Equal(t, 30, levelOf(tr))
				assert.Equal(t, int64(957), tr.Gained())
			},
		},
		{
			name:  "forgetting the level (another character) leaves nothing to estimate from",
			start: func() *ExpTracker { return pctTracker(30, 50, badge) },
			steps: []pctStep{repeat(2, pct(51, 30, badge)), pct(51, 31, badge), {forget: true}, pct(50, 0, none)},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				_, known := tr.Requirement()
				assert.False(t, known)
				assert.Equal(t, int64(-1), expOf(tr))
				assert.Equal(t, valobj.ExpVerdict{Note: valobj.ExpNoteLevelWaiting}, last(got))
				assert.Equal(t, none, tr.LevelSource())
			},
		},
		{
			name:  "a wrap the badge never explains does not stop tracking for good: it becomes the new start",
			start: func() *ExpTracker { return pctTracker(30, 99.79, badge) },
			steps: []pctStep{repeat(45, pct(0.3, 30, badge))},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				// 39 readings wait, the 40th gives the level up, the 41st
				// takes level 30 again as a fresh start.
				assert.Equal(t, valobj.ExpNoteWrapped, got[38].Note)
				assert.Equal(t, valobj.ExpNoteLevelWaiting, got[39].Note)
				assert.Equal(t, valobj.ExpNoteBaseline, got[40].Note)
				assert.Equal(t, int64(287), expOf(tr))
				assert.Zero(t, tr.Gained())
				assert.Zero(t, tr.LevelUps())
			},
		},
		{
			name:  "and counting carries on from there",
			start: func() *ExpTracker { return pctTracker(30, 99.79, badge) },
			steps: []pctStep{repeat(45, pct(0.3, 30, badge)), pct(0.4, 30, badge)},
			check: func(t *testing.T, tr *ExpTracker, _ []valobj.ExpVerdict) {
				assert.Equal(t, int64(96), tr.Gained())
			},
		},
		{
			name:  "a read level that agrees with the carried-over one becomes its source",
			start: func() *ExpTracker { return trackerAt(47850, 50) },
			steps: []pctStep{pct(50, 30, badge)},
			check: func(t *testing.T, tr *ExpTracker, _ []valobj.ExpVerdict) {
				assert.Equal(t, badge, tr.LevelSource())
			},
		},
		{
			name:  "and one that agrees with a typed one too",
			start: func() *ExpTracker { return NewExpTracker(DefaultRules(), testLevels()) },
			steps: []pctStep{{setLevel: 30}, pct(50, 30, badge)},
			check: func(t *testing.T, tr *ExpTracker, _ []valobj.ExpVerdict) {
				assert.Equal(t, badge, tr.LevelSource())
			},
		},
		{
			name:  "changing the level by hand right after a level-up counts nothing",
			start: func() *ExpTracker { return pctTracker(10, 90, badge) },
			steps: []pctStep{repeat(2, pct(95, 10, badge)), repeat(2, pct(2, 11, badge)), {setLevel: 50}, repeat(3, pct(10, 50, typed))},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, valobj.ExpNoteLevelUp, got[3].Note)
				assert.Equal(t, 1, tr.LevelUps())

				// What the level-up itself counted, and nothing since.
				need10, _ := testLevels().Need(10)
				need11, _ := testLevels().Need(11)
				before := int64(math.RoundToEven(float64(need10)*0.95)) - int64(math.RoundToEven(float64(need10)*0.90))
				rest := need10 - int64(math.RoundToEven(float64(need10)*0.95))

				assert.Equal(t, before+rest+int64(math.RoundToEven(float64(need11)*0.02)), tr.Gained())
				assert.Equal(t, 50, levelOf(tr))
			},
		},
		{
			name:  "forgetting the level right after a level-up never breaks the next readings",
			start: func() *ExpTracker { return pctTracker(10, 90, badge) },
			steps: []pctStep{
				repeat(2, pct(95, 10, badge)), repeat(2, pct(2, 11, badge)), {forget: true},
				repeat(3, pct(5, 12, badge)), {exact: &fedReading{1000, 5.0}},
			},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, 12, levelOf(tr))
				assert.NotEqual(t, valobj.ExpNoteNone, last(got).Note)
			},
		},
		{
			name:  "a wrap the badge only explains late (after the wait) starts the new level, no 'level changed' for ever",
			start: func() *ExpTracker { return pctTracker(10, 96, badge) },
			steps: []pctStep{repeat(2, pct(98, 10, badge)), repeat(45, pct(3, 0, none)), repeat(3, pct(3, 11, badge))},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, 11, levelOf(tr))
				assert.NotEqual(t, valobj.ExpNoteLevelChanged, last(got).Note)
			},
		},
		{
			name:  "a badge that drops out for a look in between still confirms a level-up",
			start: func() *ExpTracker { return pctTracker(30, 99.79, badge) },
			steps: []pctStep{pct(0.3, 31, badge), pct(0.3, 0, none), pct(0.3, 31, badge)},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, valobj.ExpVerdict{Accepted: true, Note: valobj.ExpNoteLevelUp}, last(got))
				assert.Equal(t, 1, tr.LevelUps())
			},
		},
		{
			name:  "but the old level shown in between does cancel it",
			start: func() *ExpTracker { return pctTracker(30, 99.79, badge) },
			steps: []pctStep{pct(0.3, 31, badge), pct(0.3, 30, badge), pct(0.3, 31, badge)},
			check: func(t *testing.T, tr *ExpTracker, _ []valobj.ExpVerdict) {
				assert.Zero(t, tr.LevelUps())
			},
		},
		{
			name:  "a typed level is used like a read one",
			start: func() *ExpTracker { return NewExpTracker(DefaultRules(), testLevels()) },
			steps: []pctStep{{setLevel: 30}, pct(50, 0, none)},
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.True(t, last(got).Accepted)
				assert.Equal(t, int64(47850), expOf(tr))
				assert.Equal(t, typed, tr.LevelSource())
				assert.True(t, tr.PercentMode())
			},
		},
		{
			name:  "A13-1: the bar goes %-only at the level-up 56 to 57: a level-up, not 'level changed'",
			start: newTracker,
			steps: append(append([]pctStep{}, numbered56...), pct(0.5, 57, badge), pct(0.5, 57, badge), pct(0.6, 57, badge)),
			check: func(t *testing.T, tr *ExpTracker, got []valobj.ExpVerdict) {
				assert.Equal(t, 1, tr.LevelUps())
				assert.Equal(t, 57, levelOf(tr))

				for i := range got {
					assert.NotEqual(t, valobj.ExpNoteLevelChanged, got[i].Note)
				}
			},
		},
		{
			name:  "A13-1: a level-up that leaves a % less than 30 points lower still counts",
			start: func() *ExpTracker { return pctTracker(56, 25, badge) },
			steps: []pctStep{repeat(2, pct(26, 56, badge)), repeat(3, pct(5, 57, badge))},
			check: func(t *testing.T, tr *ExpTracker, _ []valobj.ExpVerdict) {
				assert.Equal(t, 1, tr.LevelUps())
				assert.Equal(t, 57, levelOf(tr))
			},
		},
		{
			name:  "A13-1: but a % that falls with the same level is still no level-up",
			start: func() *ExpTracker { return pctTracker(56, 25, badge) },
			steps: []pctStep{pct(26, 56, badge), pct(10, 56, badge)},
			check: func(t *testing.T, tr *ExpTracker, _ []valobj.ExpVerdict) {
				assert.Zero(t, tr.LevelUps())
			},
		},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			tr := tt.start()
			tt.check(t, tr, play(tr, tt.steps))
		})
	}
}

// A typed level the EXP table does not have is refused, and nothing
// changes (level 100, typed in).
func TestExpTrackerRefusesALevelWithoutATable(t *testing.T) {
	tr := NewExpTracker(DefaultRules(), testLevels())

	top := 0
	for level := 1; level < 1000; level++ {
		if _, ok := testLevels().Need(level); !ok {
			break
		}

		top = level
	}

	require.Positive(t, top)

	none := []int{top + 1, 0, -3, 100000}

	for i := range none {
		assert.False(t, tr.SetLevel(none[i], typed), "level %d", none[i])

		_, known := tr.Requirement()
		assert.False(t, known)
	}

	assert.True(t, tr.SetLevel(top, typed))
	assert.Equal(t, top, levelOf(tr))

	// A percentage that is none.
	odd := []float64{-0.01, 100, 250, math.NaN(), math.Inf(1)}

	for i := range odd {
		assert.Equal(t, valobj.ExpVerdict{Note: valobj.ExpNoteUnreadable}, tr.ObservePercent(odd[i], top, badge, testTime()))
	}

	assert.Equal(t, valobj.ExpNoteLevelUnsupported, tr.ObservePercent(50, top+1, badge, testTime()).Note)
	assert.Equal(t, valobj.ExpNoteLevelUnsupported, tr.ObservePercent(50, -1, badge, testTime()).Note)
}

// Starting the numbers over clears the estimate mark; the level and the
// format stay.
func TestExpTrackerStartOverClearsTheEstimateMark(t *testing.T) {
	tr := pctTracker(30, 50, badge)
	require.True(t, tr.Estimated())

	tr.StartOver()
	assert.False(t, tr.Estimated())
	assert.True(t, tr.PercentMode())
	assert.Equal(t, 30, levelOf(tr))

	tr.Reset()
	assert.False(t, tr.PercentMode())
	assert.Zero(t, levelOf(tr))
	assert.Equal(t, none, tr.LevelSource())
}
