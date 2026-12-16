package domain

import (
	"math"
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// noiseSeeds are the fixed seeds of the randomised tracker tests.
func noiseSeeds() []int64 {
	seeds := make([]int64, 0, 60)

	for s := int64(1); s <= 60; s++ {
		seeds = append(seeds, s)
	}

	return seeds
}

// trueBar is the bar as it really is: a level, and the EXP in it.
type trueBar struct {
	table []entity.Level
	at    int // index into table
	exp   int64
}

func (b *trueBar) need() int64 {
	return b.table[b.at].Need
}

func (b *trueBar) pct() float64 {
	return shown(b.exp, float64(b.need()))
}

// gain adds g EXP and is true when that went into the next level.
func (b *trueBar) gain(g int64) bool {
	b.exp += g

	if b.exp < b.need() {
		return false
	}

	b.exp -= b.need()
	b.at++

	return true
}

// misread changes one digit of what the bar shows, the way a digit reader
// gets it wrong: a digit of the number or of the percentage read as another
// one, or a digit of the number lost.
func misread(t testing.TB, rng *rand.Rand, e int64, p float64) valobj.ExpCandidate {
	t.Helper()

	number := strconv.FormatInt(e, 10)
	percent := strings.Replace(strconv.FormatFloat(p, 'f', 2, 64), ".", "", 1)

	other := func(digits string) string {
		at := rng.Intn(len(digits))
		d := byte('0' + rng.Intn(10))

		for d == digits[at] {
			d = byte('0' + rng.Intn(10))
		}

		return digits[:at] + string(d) + digits[at+1:]
	}

	switch rng.Intn(3) {
	case 0:
		number = other(number)
	case 1:
		percent = other(percent)
	default:
		at := rng.Intn(len(number))
		number = number[:at] + number[at+1:]

		if len(number) == 0 {
			number = "0"
		}
	}

	badE, err := strconv.ParseInt(number, 10, 64)
	require.NoError(t, err)

	badP, err := strconv.ParseFloat(percent, 64)
	require.NoError(t, err)

	return valobj.ExpCandidate{Exp: badE, Percent: badP / 100}
}

// noiseRun is how one randomised session went.
type noiseRun struct {
	looks     int
	misreads  int // looks whose digits were read wrong
	fed       int // of those, the ones that reached the tracker
	swallowed int // of those, the ones the tracker took for real
	levelUps  int
	checks    int // times the gain was held against the truth exactly
	worst     float64
	// slack is what level-ups out of a requirement that was learned, not
	// taken from the table, may have put the gain off by.
	slack float64
}

// runNoise plays a true EXP sequence through a tracker, with digit misreads
// thrown in, and holds the tracker's gain against the truth at every look.
//
// tableOnly is the production pipeline: a misread that fits no level of the
// EXP table never reaches the tracker, because the Screen calls it unclear.
// Otherwise it is fed as an untrusted guess.
//
// What is asserted:
//
//   - at every look, the gain is never above the truth by more than the
//     consistency tolerance let the last misread that was taken for real be
//     off by: (ConsistBase + ConsistPerPercent x its percentage) percent of
//     the level, and one PercentStep more because the bar cuts its
//     percentage off. With no such misread since the last clean reading
//     that was taken, the gain is never above the truth at all;
//   - once settle clean readings in a row have been fed since the last
//     misread that reached the tracker and since the last level-up, the gain
//     is exactly the truth.
//
// One thing can put the gain off for good: a level-up counts "the rest of
// the old level", and when the old level's requirement was learned from
// readings instead of taken from the table, it is only known to a few EXP.
// That is added up in slack and allowed for; in the production pipeline it
// never happens (the caller asserts slack is 0).
func runNoise(t *testing.T, seed int64, tableOnly bool, settle int) noiseRun {
	t.Helper()

	rules := DefaultRules()
	table := entity.DefaultLevels()
	levels := NewLevels(rules, table)
	rng := rand.New(rand.NewSource(seed))

	bar := &trueBar{table: table, at: 19 + rng.Intn(40)}
	bar.exp = int64(float64(bar.need()) * (0.05 + 0.9*rng.Float64()))

	tr := NewExpTracker(rules, levels)
	now := testTime()
	tr.Start(now)

	var (
		run      noiseRun
		counting bool
		trueGain int64
		baseOff  int64 // what the baseline reading was off by
		settled  int
		// allowed is how far above the truth the gain may be just now.
		allowed float64
		// tolerance is how far off a reading of p percent may be and still
		// be taken for real, in EXP.
		tolerance = func(p float64, need int64) float64 {
			tr := rules.Tracker

			return (tr.ConsistBase + tr.ConsistPerPercent*p + tr.PercentStep) / 100 * float64(need)
		}
	)

	for range 600 {
		now = now.Add(1500 * time.Millisecond)
		run.looks++

		if rng.Float64() < 0.35 {
			// A kill, or a few: up to about half a percent of the level.
			g := 1 + rng.Int63n(max(2, bar.need()/200))

			if bar.gain(g) {
				run.levelUps++
				settled = 0
			}

			if counting {
				trueGain += g
			}
		}

		reading := valobj.ExpCandidate{Exp: bar.exp, Percent: bar.pct()}
		wrong := rng.Float64() < 0.12

		if wrong {
			run.misreads++
			reading = misread(t, rng, bar.exp, bar.pct())
		}

		fits := levels.Fits(reading.Exp, reading.Percent)

		if wrong && tableOnly && !fits {
			// The Screen reports it as unclear: nothing is fed.
			continue
		}

		reqBefore, _ := tr.Requirement()

		verdict := tr.Observe([]valobj.ExpCandidate{reading}, !wrong || fits, now)

		if off := math.Abs(reqBefore - float64(bar.table[max(bar.at, 1)-1].Need)); verdict.Note == valobj.ExpNoteLevelUp && off > 0 {
			// Off by that much, and by the rounding to whole EXP.
			run.slack += off + 1
		}

		switch {
		case wrong:
			run.fed++
			settled = 0

			if verdict.Accepted {
				run.swallowed++
				allowed = math.Max(allowed, tolerance(reading.Percent, bar.need()))
			}
		case verdict.Accepted:
			// A clean reading that was taken puts the tracker on the
			// truth again.
			settled++
			allowed = 0
		default:
			settled++
		}

		if !counting && verdict.Note == valobj.ExpNoteBaseline {
			counting, trueGain = true, 0
			baseOff = reading.Exp - bar.exp

			require.LessOrEqual(t, math.Abs(float64(baseOff)), tolerance(reading.Percent, bar.need()),
				"seed %d: the baseline is off by more than a reading may be", seed)
		}

		if !counting {
			continue
		}

		// The tracker counts from its baseline; when that reading was a
		// little off, so is every total after it, by the same amount.
		excess := tr.Gained() - (trueGain - baseOff)

		require.LessOrEqual(t, float64(excess), allowed+run.slack,
			"seed %d look %d: gained %d, truth %d, a misread may be off by %.1f", seed, run.looks, tr.Gained(), trueGain, allowed)

		run.worst = math.Max(run.worst, float64(excess)/float64(bar.need()))

		if settled >= settle {
			if run.slack == 0 {
				require.Equal(t, trueGain-baseOff, tr.Gained(), "seed %d look %d: after %d clean readings the gain is the truth", seed, run.looks, settled)
			} else {
				require.InDelta(t, float64(trueGain-baseOff), float64(tr.Gained()), run.slack,
					"seed %d look %d: after %d clean readings the gain is the truth, but for the learned requirements", seed, run.looks, settled)
			}

			run.checks++
		}
	}

	return run
}

// The production pipeline: only readings that fit the EXP table reach the
// tracker. After two clean readings the gain is exactly the truth; in
// between, a misread the tracker took for real is off by no more than the
// consistency tolerance, and the next clean reading takes it back.
func TestExpTrackerGainIsTheTruthAfterCleanReadings(t *testing.T) {
	t.Parallel()

	var total noiseRun

	seeds := noiseSeeds()

	for i := range seeds {
		run := runNoise(t, seeds[i], true, 2)

		total.looks += run.looks
		total.misreads += run.misreads
		total.fed += run.fed
		total.swallowed += run.swallowed
		total.levelUps += run.levelUps
		total.checks += run.checks
		total.worst = math.Max(total.worst, run.worst)

		// Every requirement came from the table, so the gain is the truth
		// to the last EXP.
		require.Zero(t, run.slack, "seed %d", seeds[i])
	}

	t.Logf("%d looks, %d misreads (%d reached the tracker, %d were taken for real), %d level-ups, %d exact checks, worst excess %.4f%% of a level",
		total.looks, total.misreads, total.fed, total.swallowed, total.levelUps, total.checks, total.worst*100)

	// The test must have had something to bite on.
	assert.Greater(t, total.misreads, 3000)
	assert.Greater(t, total.swallowed, 20, "some misreads must have been close enough to be taken for real")
	assert.Greater(t, total.levelUps, 20)
	assert.Greater(t, total.checks, 20000)
}

// Every misread is fed, the ones that fit no level as untrusted guesses.
// The same two properties hold.
func TestExpTrackerGainIsTheTruthWhenEveryMisreadIsFed(t *testing.T) {
	t.Parallel()

	var total noiseRun

	seeds := noiseSeeds()

	for i := range seeds {
		run := runNoise(t, seeds[i], false, 2)

		total.fed += run.fed
		total.swallowed += run.swallowed
		total.checks += run.checks
		total.worst = math.Max(total.worst, run.worst)
		total.slack = math.Max(total.slack, run.slack)
	}

	t.Logf("%d misreads fed, %d taken for real, %d checks, worst excess %.4f%% of a level, most slack from learned requirements %.1f EXP",
		total.fed, total.swallowed, total.checks, total.worst*100, total.slack)

	assert.Greater(t, total.fed, 3000)
	assert.Greater(t, total.checks, 20000)
}

// A randomised check: three levels, gains of 50 to 150, one reading in ten
// with its last digit dropped and fed as an untrusted guess. Its claim:
// misread EXP never inflates the gain by more than 2%.
func TestExpTrackerMisreadsNeverInflateTheGain(t *testing.T) {
	t.Parallel()

	reqs := []int64{54900, 63666, 73080}
	rng := rand.New(rand.NewSource(1))
	gains := []int64{50, 100, 150}
	worst := 0.0

	for range 60 {
		tr := NewExpTracker(DefaultRules(), testLevels())
		now := testTime()
		tr.Start(now)

		level, e := 0, 20000+rng.Int63n(30001)
		trueGain, counting := int64(0), false

		for range 500 {
			now = now.Add(1500 * time.Millisecond)

			if rng.Float64() < 0.3 {
				g := gains[rng.Intn(len(gains))]
				e += g

				if e >= reqs[level] {
					e, level = e-reqs[level], level+1
				}

				if counting {
					trueGain += g
				}
			}

			p := shown(e, float64(reqs[level]))

			var verdict valobj.ExpVerdict

			if rng.Float64() < 0.1 {
				verdict = tr.Observe(one(e/10, p), false, now) // a dropped digit
			} else {
				verdict = tr.Observe(one(e, p), true, now)
			}

			// Every baseline starts the truth's count again.
			if verdict.Note == valobj.ExpNoteBaseline {
				counting, trueGain = true, 0
			}
		}

		worst = math.Max(worst, float64(tr.Gained()-trueGain)/math.Max(float64(trueGain), 1))
	}

	t.Logf("worst over-count %.2f%%", worst*100)
	assert.LessOrEqual(t, worst, 0.02)
}
