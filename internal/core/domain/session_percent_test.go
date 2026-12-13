package domain

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// pctReading is a clean look at a bar that shows only "[p%]". level is the
// level the screen holds from the badge, zero for none, and fails how many
// badge reads in a row gave nothing.
func pctReading(p float64, level, fails int) *valobj.Reading {
	r := &valobj.Reading{
		ExpStatus:   valobj.LookOK,
		Exp:         valobj.ExpReading{PercentOnly: true, Percent: p},
		LevelStatus: valobj.LookUnclear,
		LevelFails:  fails,
	}

	if level != 0 {
		r.Level, r.LevelStatus = level, valobj.LookOK
	}

	return r
}

// withName is r with a picture of the name row taken at that look; a nil
// print is a row out of sight.
func withName(r *valobj.Reading, print *valobj.NamePrint) *valobj.Reading {
	r.Name, r.NameSeen = print, true

	return r
}

// namePrint is a made-up print of a name row the size production takes:
// ink from column from to column to, on the rows where row%2 == phase. Two
// prints of different phase share no ink at all.
func namePrint(from, to, phase int) *valobj.NamePrint {
	r := DefaultRules().Name
	p := &valobj.NamePrint{Pix: make([]float32, r.Width*r.Height), Width: r.Width, Height: r.Height}

	for y := range r.Height {
		if y%2 != phase {
			continue
		}

		for x := from; x < to; x++ {
			p.Pix[y*r.Width+x] = 1
		}
	}

	return p
}

// newSession is a session that has seen nothing, with the gap in seconds.
func newSession(gap float64) *Session {
	rules := DefaultRules()
	rules.Session.GapSeconds = gap

	return NewSession(rules, testLevels())
}

// A session on a bar that shows only a percentage: level 30 at 50%, +0.1%
// every three seconds for half a minute; then nothing; then a gain.
func TestSessionTracksAPercentOnlyBarLikeAnyOther(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := newSession(15)

	for range 2 {
		s.Observe(pctReading(50.0, 30, 0), clock.now)
	}

	s.Start(clock.now)

	pct := 50.0

	for step := range 60 {
		now := clock.step()

		if step%6 == 5 {
			pct += 0.1
			s.Observe(pctReading(float64(int(pct*100+0.5))/100, 30, 0), now)

			continue
		}

		s.Observe(nil, now)
	}

	assert.True(t, s.exp.Running())
	assert.Equal(t, int64(957), s.exp.Gained(), "ten gains of 0.1% of 95,700")

	snap := s.Snapshot(clock.now)
	assert.Equal(t, valobj.StateTracking, snap.State)
	assert.Equal(t, "Tracking · Lv 30", snap.Status)
	assert.Equal(t, "Tracking your EXP. Estimated from the % (the bar shows no number; your level was read from the badge).", snap.Detail)
	assert.True(t, snap.PercentOnly)
	assert.True(t, snap.ExpEstimated)
	assert.False(t, snap.LevelEstimated, "the level was read")
	assert.False(t, snap.LevelNeeded)
	assert.Equal(t, 30, snap.Level)
	assert.InDelta(t, 51.0, snap.Percent, 1e-9)
	assert.Equal(t, int64(48807), snap.Exp)
	assert.InDelta(t, 95700.0, snap.ExpNeed, 0)

	// It pauses by itself when the percentage stops moving...
	idle(s, clock, 20)
	assert.Equal(t, waitIdle, s.waiting)
	assert.False(t, s.exp.Running())

	// ...and carries on when it moves again.
	res := s.Observe(pctReading(51.1, 30, 0), clock.step())
	assert.True(t, res.Resumed)
	assert.Equal(t, waitNone, s.waiting)
	assert.True(t, s.exp.Running())
}

// No level yet: the session waits for the badge, and says so. After three
// badge reads that failed the level may be typed in; typed, it is used at
// once and marked as not read; the badge reading the same level later takes
// the mark off.
func TestSessionWaitsForTheLevelAndTakesATypedOne(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := newSession(15)
	s.Start(clock.now)

	// Not needed while nothing was read at all.
	var bad *valobj.ErrBadLevel
	require.ErrorAs(t, s.SetLevel(30, clock.now), &bad)
	assert.True(t, bad.NotNeeded)

	for fails := range 3 {
		res := s.Observe(pctReading(50.0, 0, fails), clock.step())

		assert.Equal(t, valobj.ExpNoteLevelWaiting, res.Note)
		assert.False(t, res.Accepted)
		assert.False(t, res.LookAgain)

		snap := s.Snapshot(clock.now)
		assert.Equal(t, valobj.StateWaiting, snap.State)
		assert.Equal(t, "The EXP bar shows only a percentage. Reading your level from the badge...", snap.Detail)
		assert.False(t, snap.LevelNeeded, "after %d failed badge reads", fails)

		require.ErrorAs(t, s.SetLevel(30, clock.now), &bad, "not offered yet")
	}

	// Waiting for the level is no misread, however long it lasts.
	for range 12 {
		res := s.Observe(pctReading(50.0, 0, 3), clock.step())
		assert.False(t, res.LookAgain)
	}

	assert.Zero(t, s.rejected)

	snap := s.Snapshot(clock.now)
	assert.True(t, snap.LevelNeeded)
	assert.Contains(t, snap.Detail, "your level can't be read from the badge")
	assert.Contains(t, snap.Detail, "Level field")
	assert.False(t, snap.ExpRead, "without a level there is no EXP to show")
	assert.False(t, snap.PercentOnly, "nothing is estimated yet")

	// A level the table does not have is refused, and said.
	require.ErrorAs(t, s.SetLevel(100000, clock.now), &bad)
	assert.False(t, bad.NotNeeded)

	snap = s.Snapshot(clock.now)
	assert.True(t, snap.LevelNeeded)
	assert.Equal(t, "There is no EXP table for level 100000. Type your level, as the game shows it, into the Level field below.", snap.Detail)

	require.NoError(t, s.SetLevel(30, clock.now))

	snap = s.Snapshot(clock.now)
	assert.False(t, snap.LevelNeeded)
	assert.Equal(t, 30, snap.Level)
	assert.Equal(t, "Using Lv 30 as you typed it. EXP is estimated from the % until the badge can be read.", snap.Detail)

	// Not needed any more.
	require.ErrorAs(t, s.SetLevel(31, clock.now), &bad)
	assert.True(t, bad.NotNeeded)

	res := s.Observe(pctReading(50.0, 0, 4), clock.step())
	assert.True(t, res.Accepted)
	assert.Equal(t, valobj.ExpNoteBaseline, res.Note)

	res = s.Observe(pctReading(50.5, 0, 5), clock.step())
	assert.True(t, res.Counted)

	snap = s.Snapshot(clock.now.Add(10 * time.Second))
	assert.Equal(t, int64(478), snap.ExpGained)
	assert.True(t, snap.PercentOnly)
	assert.True(t, snap.ExpEstimated)
	assert.True(t, snap.LevelEstimated, "typed, not read")
	assert.Equal(t, 30, snap.Level)

	// The badge is read after all, and agrees: the level is a read one.
	s.Observe(pctReading(50.5, 30, 0), clock.step())

	snap = s.Snapshot(clock.now)
	assert.False(t, snap.LevelEstimated)
	assert.Contains(t, snap.Detail, "your level was read from the badge")
	assert.Equal(t, int64(478), snap.ExpGained)
}

// The number was on the bar, then it goes. With the same name under the
// character the level it showed carries on; the first reading without the
// number is a fresh start, not a gain.
func TestSessionCarriesTheLevelOverWhenTheNumberGoes(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := newSession(15)
	name := namePrint(40, 100, 0)

	for range 2 {
		s.Observe(withName(expReading(47850), name), clock.step())
	}

	s.Start(clock.now)
	s.Observe(expReading(47950), clock.step())
	require.Equal(t, int64(100), s.exp.Gained())

	// The same name, pictured again, with the first look at the bare bar.
	res := s.Observe(withName(pctReading(51.0, 0, 0), namePrint(40, 100, 0)), clock.step())
	assert.True(t, res.Accepted)
	assert.Equal(t, valobj.ExpNoteBaseline, res.Note, "the estimate and the number differ by rounding")
	assert.False(t, res.ForgetLevel)

	res = s.Observe(pctReading(52.0, 0, 1), clock.step())
	assert.True(t, res.Counted)

	snap := s.Snapshot(clock.now)
	assert.Equal(t, int64(100+957), snap.ExpGained)
	assert.Equal(t, 30, snap.Level)
	assert.True(t, snap.LevelEstimated, "carried over, not read at this bar")
	assert.True(t, snap.ExpEstimated)
	assert.Contains(t, snap.Detail, "your level was known from before")

	// The number comes back: exact again, and the session's EXP stays
	// marked as partly estimated.
	res = s.Observe(expReading(49900), clock.step())
	assert.Equal(t, valobj.ExpNoteBaseline, res.Note)

	snap = s.Snapshot(clock.now)
	assert.False(t, snap.PercentOnly)
	assert.True(t, snap.ExpEstimated)
	assert.False(t, snap.LevelEstimated)
	assert.Equal(t, "Tracking your EXP.", snap.Detail)
}

// Without a picture of the name row the character cannot be told, so a
// level from the number is not carried over: the session waits for the
// badge, and the screen is told to drop what it holds.
func TestSessionDoesNotCarryTheLevelOverWithoutTheName(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := sessionAt(t, clock, 15)
	s.Start(clock.now)

	res := s.Observe(withName(pctReading(62.0, 0, 0), nil), clock.step())

	assert.Equal(t, valobj.ExpNoteLevelWaiting, res.Note)
	assert.False(t, res.ForgetLevel, "the screen holds no badge level to drop: the bar showed its number until now")

	snap := s.Snapshot(clock.now)
	assert.Zero(t, snap.ExpNeed)
	assert.Contains(t, snap.Detail, "Reading your level from the badge...")
	assert.Contains(t, snap.Detail, "The name under your character is covered", "why it cannot tell")

	// The badge gives the level: a fresh start.
	res = s.Observe(pctReading(62.0, 30, 0), clock.step())
	assert.Equal(t, valobj.ExpNoteBaseline, res.Note)
	assert.Equal(t, 30, s.Snapshot(clock.now).Level)
}

// Another character has its own level. A name row that looks different on
// two looks in a row starts the session over; one look alone does not. A
// reading that still carries the old character's level right after is not
// believed.
func TestSessionStartsOverForAnotherCharacter(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := newSession(15)
	first, second := namePrint(40, 100, 0), namePrint(40, 100, 1)

	s.Observe(withName(pctReading(50.0, 30, 0), first), clock.step())
	s.Start(clock.now)
	s.Observe(pctReading(51.0, 30, 0), clock.step())
	s.Observe(pctReading(51.0, 30, 0), clock.step())
	require.Equal(t, int64(957), s.exp.Gained())

	// The same picture again, and a look without a new one: nothing.
	res := s.Observe(withName(pctReading(51.0, 30, 0), namePrint(40, 100, 0)), clock.step())
	assert.False(t, res.OtherCharacter)

	// Another name, once: not yet. The reading is used as it is.
	res = s.Observe(withName(pctReading(51.5, 30, 0), second), clock.step())
	assert.False(t, res.OtherCharacter)
	assert.True(t, res.Counted)

	// Looks in between that took no new picture do not count twice.
	res = s.Observe(pctReading(51.5, 30, 0), clock.step())
	assert.False(t, res.OtherCharacter)

	// The same other name at the next picture: another character.
	res = s.Observe(withName(pctReading(20.0, 30, 0), namePrint(40, 100, 1)), clock.step())
	assert.True(t, res.OtherCharacter)
	assert.True(t, res.ForgetLevel)
	assert.True(t, res.LookAgain)
	assert.False(t, res.Accepted)
	assert.Equal(t, valobj.ExpNoteOtherCharacter, res.Note)

	changed := clock.now
	snap := s.Snapshot(clock.now)
	assert.Equal(t, "This looks like another character: starting over for it.", snap.Detail)
	assert.Zero(t, snap.ExpGained)
	assert.Zero(t, snap.Level)
	assert.False(t, snap.Started, "as after Reset")
	assert.False(t, snap.ExpEstimated)

	// A look that still carries the old level, a moment later: not used.
	res = s.Observe(pctReading(20.0, 30, 0), clock.step())
	assert.Equal(t, valobj.ExpNoteLevelWaiting, res.Note)
	assert.Zero(t, s.Snapshot(clock.now).Level)

	// The badge shows the new character's level.
	res = s.Observe(pctReading(20.0, 45, 0), clock.step())
	assert.Equal(t, valobj.ExpNoteBaseline, res.Note)
	assert.Equal(t, 45, s.Snapshot(clock.now).Level)

	// The note goes after its eight seconds.
	assert.NotContains(t, s.Snapshot(changed.Add(9*time.Second)).Detail, "another character")

	// The new character is the one to compare with now: its own name is
	// the same, the first one's would be another again.
	res = s.Observe(withName(pctReading(20.5, 45, 0), namePrint(40, 100, 1)), clock.step())
	assert.False(t, res.OtherCharacter)

	// Long after the switch the same level number is believed again.
	clock.now = clock.now.Add(10 * time.Second)
	s.Reset()
	s.hasStale, s.staleLevel, s.staleAt = true, 30, changed
	res = s.Observe(pctReading(20.0, 30, 0), clock.step())
	assert.Equal(t, valobj.ExpNoteBaseline, res.Note)
}

// One look at another name between two at the kept one is a flicker, not
// another character.
func TestSessionIgnoresOneOddNamePicture(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := newSession(15)

	s.Observe(withName(pctReading(50.0, 30, 0), namePrint(40, 100, 0)), clock.step())
	s.Observe(withName(pctReading(50.0, 30, 0), namePrint(40, 100, 1)), clock.step())
	s.Observe(withName(pctReading(50.0, 30, 0), namePrint(40, 100, 0)), clock.step())
	res := s.Observe(withName(pctReading(50.0, 30, 0), namePrint(40, 100, 1)), clock.step())

	assert.False(t, res.OtherCharacter)
	assert.Equal(t, 30, s.Snapshot(clock.now).Level)
}

// A name row partly covered is judged by what shows, and said; one out of
// sight, or almost, cannot be told, is said too, and never starts over.
func TestSessionSaysWhenTheNameIsCovered(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := newSession(15)
	whole := namePrint(40, 100, 0)

	s.Observe(withName(pctReading(50.0, 30, 0), whole), clock.step())
	s.Start(clock.now)
	assert.NotContains(t, s.Snapshot(clock.now).Detail, "name")

	// The right half covered: what shows is the same.
	res := s.Observe(withName(pctReading(50.0, 30, 0), namePrint(40, 70, 0)), clock.step())
	assert.False(t, res.OtherCharacter)
	assert.Contains(t, s.Snapshot(clock.now).Detail, "Part of the name is hidden. It still looks like the same character.")

	// Almost all of it covered: two columns of the name show.
	for range 3 {
		res = s.Observe(withName(pctReading(50.0, 30, 0), namePrint(40, 42, 0)), clock.step())
		assert.False(t, res.OtherCharacter)
	}

	assert.Contains(t, s.Snapshot(clock.now).Detail, "Most of the name under your character is covered")

	// Out of sight altogether.
	for range 3 {
		res = s.Observe(withName(pctReading(50.0, 30, 0), nil), clock.step())
		assert.False(t, res.OtherCharacter)
	}

	assert.Contains(t, s.Snapshot(clock.now).Detail, "The name under your character is covered")
	assert.Equal(t, 30, s.Snapshot(clock.now).Level, "a level read from the badge stays")

	// Back in sight: the note goes.
	s.Observe(withName(pctReading(50.0, 30, 0), namePrint(40, 100, 0)), clock.step())
	assert.NotContains(t, s.Snapshot(clock.now).Detail, "name")

	// What shows of another name under a cover is another character.
	s.Observe(withName(pctReading(50.0, 30, 0), namePrint(40, 70, 1)), clock.step())
	res = s.Observe(withName(pctReading(50.0, 30, 0), namePrint(40, 70, 1)), clock.step())
	assert.True(t, res.OtherCharacter)
}

// The percentage wraps: the session asks for the badge to be read now, says
// what it is waiting for, and counts the level-up once the next level was
// read twice.
func TestSessionLevelsUpOnAPercentOnlyBar(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := newSession(15)

	for range 3 {
		s.Observe(pctReading(99.79, 30, 0), clock.step())
	}

	s.Start(clock.now)

	res := s.Observe(pctReading(0.3, 30, 0), clock.step())
	assert.Equal(t, valobj.ExpNoteWrapped, res.Note)
	assert.True(t, res.RecheckLevel)
	assert.Equal(t, "The percentage wrapped around. Looking at the level badge to see if you leveled up...", s.Snapshot(clock.now).Detail)

	res = s.Observe(pctReading(0.3, 31, 0), clock.step())
	assert.Equal(t, valobj.ExpNoteLevelUpPending, res.Note)
	assert.True(t, res.RecheckLevel)
	assert.Equal(t, "Level up? Making sure from the level badge...", s.Snapshot(clock.now).Detail)

	res = s.Observe(pctReading(0.3, 31, 0), clock.step())
	assert.True(t, res.LevelUp)
	assert.True(t, res.Accepted)
	assert.False(t, res.RecheckLevel)

	snap := s.Snapshot(clock.now)
	assert.Equal(t, "Level up! You're now Lv 31.", snap.Detail)
	assert.Equal(t, 31, snap.Level)
	assert.Equal(t, 1, snap.LevelsGained)
	assert.Equal(t, int64(201+325), snap.ExpGained)
	assert.InDelta(t, 108480.0, snap.ExpNeed, 0)

	// Waiting on the badge is no misread: the alert never came up.
	assert.Zero(t, s.rejected)
}

// What the tracker says about a level that does not fit is said to the
// player.
func TestSessionSaysWhatALevelThatDoesNotFitMeans(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := newSession(15)

	for range 3 {
		s.Observe(pctReading(50.0, 30, 0), clock.step())
	}

	s.Start(clock.now)
	s.Observe(pctReading(51.0, 30, 0), clock.step())

	// EXP was counted, and now the badge shows a level two higher.
	res := s.Observe(pctReading(51.0, 32, 0), clock.step())
	assert.Equal(t, valobj.ExpNoteLevelChanged, res.Note)
	assert.Equal(t, "Your level changed. Press Reset to start again on the new level.", s.Snapshot(clock.now).Detail)

	// A level the table does not have.
	res = s.Observe(pctReading(51.0, 240, 0), clock.step())
	assert.Equal(t, valobj.ExpNoteLevelUnsupported, res.Note)
	assert.Contains(t, s.Snapshot(clock.now).Detail, "isn't supported yet")

	for range 12 {
		res = s.Observe(pctReading(51.0, 32, 0), clock.step())
		assert.False(t, res.LookAgain, "none of this is a misread")
	}

	// A bar with its number again clears all of it.
	s.Observe(expReading(48807), clock.step())
	assert.NotContains(t, s.Snapshot(clock.now).Detail, "level changed")
}

// Reset forgets the character with everything else, so the next name
// pictured is the one to compare with.
func TestSessionResetForgetsTheCharacter(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := newSession(15)

	s.Observe(withName(pctReading(50.0, 30, 0), namePrint(40, 100, 0)), clock.step())
	s.Reset()

	s.Observe(withName(pctReading(50.0, 30, 0), namePrint(40, 100, 1)), clock.step())
	res := s.Observe(withName(pctReading(50.0, 30, 0), namePrint(40, 100, 1)), clock.step())

	assert.False(t, res.OtherCharacter)
	assert.Equal(t, 30, s.Snapshot(clock.now).Level)
}

// Nothing the session hands out shows a pixel of the name row: not its
// Snapshot, not its result, not itself when printed.
func TestSessionNeverShowsTheNamePicture(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := newSession(15)

	print := namePrint(40, 100, 0)
	for i := range print.Pix {
		if print.Pix[i] != 0 {
			print.Pix[i] = 0.8765
		}
	}

	res := s.Observe(withName(pctReading(50.0, 30, 0), print), clock.step())
	snap := s.Snapshot(clock.now)

	asJSON, err := json.Marshal(snap)
	require.NoError(t, err)

	texts := []string{
		fmt.Sprintf("%+v", snap), fmt.Sprintf("%#v", snap), string(asJSON),
		fmt.Sprintf("%+v", res), fmt.Sprintf("%+v", s), fmt.Sprintf("%#v", s), fmt.Sprintf("%v", *s),
	}

	for i := range texts {
		assert.NotContains(t, texts[i], "8765")
	}
}

// A wrap that nothing explains for Rules.Tracker.WrapWaitReads readings
// gives the level up: the screen is told to drop the badge's old level, so
// that it cannot bring the old one back, and the next level read is a fresh
// start.
func TestSessionGivesTheLevelUpAfterAWrapNothingExplains(t *testing.T) {
	clock := &sessionClock{now: testTime()}
	s := newSession(15)

	for range 3 {
		s.Observe(pctReading(99.79, 30, 0), clock.step())
	}

	wait := DefaultRules().Tracker.WrapWaitReads

	for i := 1; i <= wait; i++ {
		res := s.Observe(pctReading(0.3, 30, 0), clock.step())

		assert.Equal(t, i == wait, res.ForgetLevel, "reading %d", i)
		assert.Equal(t, i < wait, res.RecheckLevel, "reading %d", i)
		assert.False(t, res.LookAgain, "reading %d", i)
	}

	assert.Zero(t, s.Snapshot(clock.now).ExpNeed)

	res := s.Observe(pctReading(0.3, 31, 0), clock.step())
	assert.Equal(t, valobj.ExpNoteBaseline, res.Note)
	assert.Equal(t, 31, s.Snapshot(clock.now).Level)
}
