package domain

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// Where the captures harvested from the owner's game are, from this
// package, and how many rows of each are the window's title bar. They show
// names, so they are git-ignored: without them these tests are skipped.
// Nothing here prints, saves or compares a name: the name row is only ever
// turned into a print and matched against another.
const (
	liveDir   string = "../../../frames/"
	liveInset int    = 56
	liveLevel int    = 58
)

// liveLabel is what a person read off one capture. Mesos is the number in
// the inventory's mesos box, zero when the inventory is closed or
// something covers the number: then no number may be read.
type liveLabel struct {
	Exp   int64  `json:"exp"`
	Pct   string `json:"pct"`
	Mesos int64  `json:"mesos"`
}

// liveSet is the captures' names, sorted, and their labels.
type liveSet struct {
	names  []string
	labels map[string]liveLabel
}

// liveFrames is the captures' names, sorted, and their labels.
func liveFrames(t testing.TB) liveSet {
	t.Helper()

	data, err := os.ReadFile(liveDir + "labels.json")
	if err != nil {
		t.Skip("no harvested frames here: " + err.Error())
	}

	var labels map[string]liveLabel
	require.NoError(t, json.Unmarshal(data, &labels))

	names := make([]string, 0, len(labels))
	for name := range labels {
		names = append(names, name)
	}

	sort.Strings(names)

	return liveSet{names: names, labels: labels}
}

// liveFrame is one capture without its title bar: the game's client area.
func liveFrame(t testing.TB, name string) *valobj.Frame {
	t.Helper()

	whole := loadFrame(t, liveDir+name)

	client, ok := pixel.View(whole, valobj.Rect{X: 0, Y: liveInset, W: whole.Width, H: whole.Height - liveInset})
	require.True(t, ok)

	return pixel.Copy(client)
}

// decodedAhead hands out the captures in order, decoded up to three ahead
// of the one being looked at and three at a time: decoding one takes
// seconds under the race detector, longer than everything that is then
// done with it. The channel closes after the last one, or early when a
// capture cannot be loaded.
func decodedAhead(t *testing.T, names []string, load func(name string) *valobj.Frame) <-chan *valobj.Frame {
	const ahead = 3

	frames := make(chan *valobj.Frame)
	slots := make([]chan *valobj.Frame, len(names))
	room := make(chan struct{}, ahead)
	stop := make(chan struct{})

	for i := range slots {
		slots[i] = make(chan *valobj.Frame, 1)
	}

	t.Cleanup(func() { close(stop) })

	// One goroutine starts the decoding of each capture when there is
	// room for it; another hands the decoded ones on in order.
	go func() {
		for i := range names {
			select {
			case room <- struct{}{}:
			case <-stop:
				return
			}

			go func() {
				defer close(slots[i])

				slots[i] <- load(names[i])
			}()
		}
	}()

	go func() {
		defer close(frames)

		for i := range slots {
			frame, ok := <-slots[i]
			if !ok {
				return
			}

			select {
			case frames <- frame:
				<-room
			case <-stop:
				return
			}
		}
	}()

	return frames
}

// liveThinned is a capture's client area thinned, and how its pixels were
// repeated.
type liveThinned struct {
	frame  *valobj.Frame
	repeat valobj.Repeat
}

// liveThin is a capture's client area as a look reads it: thinned to the
// game's own pixels, and how its pixels were repeated (ClientArea.Repeat,
// as Screen.Look asks it).
func liveThin(t testing.TB, frame *valobj.Frame) liveThinned {
	t.Helper()

	repeat, ok := NewClientArea(DefaultRules()).Repeat(frame, valobj.Repeat{N: 1})
	require.True(t, ok, "the capture says how its pixels are repeated")

	return liveThinned{frame: Thinned(frame, repeat, nil), repeat: repeat}
}

// liveCheck is one thing held against the owner's captures: see is shown
// every capture in turn, and done says what they added up to. A raw check
// is shown the capture as it came, every pixel doubled; the others are
// shown what a look reads since Phase 7, the capture thinned.
type liveCheck struct {
	name string
	raw  bool
	see  func(t *testing.T, i int, name string, want liveLabel, frame *valobj.Frame)
	done func(t *testing.T, captures int)
}

// TestOnTheOwnersGame holds the Phase 5 and 6 parts against the captures of
// the owner's game: the block drawing, the level badge and the name row,
// the filter probe, the mesos reader (the inventory is closed on all of
// them) and a whole look with every part wired. Each capture is
// decoded once and shown to every check, because decoding one takes over a
// second under the race detector; what each check found is a subtest.
//
// The checks share nothing but the capture, which none of them writes to,
// so each capture is shown to all of them at once; and the captures with
// the inventory open, which are a session of their own, are gone through
// beside the others. Under the race detector that is the difference
// between two minutes and six.
func TestOnTheOwnersGame(t *testing.T) {
	// Heavy and on its own: it shares nothing with the other tests, so it
	// runs beside them (the race detector makes it many times slower).
	t.Parallel()

	set := liveFrames(t)
	names, labels := set.names, set.labels

	// The captures with the inventory open, beside the others: a subtest
	// started from a goroutine of its own, so that it neither waits for
	// them nor for a place among the package's parallel tests.
	var open sync.WaitGroup

	open.Add(1)

	go func() {
		defer open.Done()

		t.Run("the inventory open, full screen", inventoryOpenOnTheOwnersGame)
	}()

	defer open.Wait()

	checks := []liveCheck{
		blockDrawingOnTheOwnersGame(t),
		levelBadgeOnTheOwnersGame(t),
		filterProbeOnTheOwnersGame(t),
		noMesosOnTheOwnersGame(t),
		wholeLookOnTheOwnersGame(t),
	}

	frames := decodedAhead(t, names, func(name string) *valobj.Frame { return liveFrame(t, name) })

	for i := range names {
		frame, ok := <-frames
		if !ok {
			break
		}

		// Every one of them is the game's 1365 x 768 picture doubled, the
		// blocks starting one pixel in, after the window's border.
		thinned := liveThin(t, frame)
		thin, repeat := thinned.frame, thinned.repeat
		require.Equal(t, valobj.Repeat{N: 2, X: 1}, repeat, names[i])
		require.Equal(t, valobj.Point{X: 1365, Y: 768}, valobj.Point{X: thin.Width, Y: thin.Height}, names[i])

		var all sync.WaitGroup

		for j := range checks {
			all.Add(1)

			go func() {
				defer all.Done()

				shown := thin
				if checks[j].raw {
					shown = frame
				}

				checks[j].see(t, i, names[i], labels[names[i]], shown)
			}()
		}

		all.Wait()

		if t.Failed() {
			break
		}
	}

	for j := range checks {
		t.Run(checks[j].name, func(t *testing.T) {
			checks[j].done(t, len(names))
		})
	}
}

// Six captures of 2026-12-12 with the inventory open, labelled in
// labels-open.json beside them (git-ignored, like the captures). They are
// of the game in full screen: the whole display, 3600 x 2336, with the
// game's picture between two black bands of 154 rows, its interface
// smoothed to 2028/768 = 2.64 and every pixel doubled by the display. The
// client area is cut out as the program cuts it (ClientArea.Crop), and a
// whole look with every part wired reads each one.
//
// The mesos number is held against what the owner said it was; on the
// captures labelled zero another window lies over the number, and no
// number may be read.
func inventoryOpenOnTheOwnersGame(t *testing.T) {
	data, err := os.ReadFile(liveDir + "labels-open.json")
	if err != nil {
		t.Skip("no captures with the inventory open here: " + err.Error())
	}

	var labels map[string]liveLabel
	require.NoError(t, json.Unmarshal(data, &labels))

	names := make([]string, 0, len(labels))
	for name := range labels {
		names = append(names, name)
	}

	sort.Strings(names)

	rules := DefaultRules()
	area := NewClientArea(rules)
	window := &fakeGameWindow{}
	levelBadge := testBadge(t)
	layout := NewUILayout(rules)
	screen := NewScreen(rules, window, testReader(t), testLevels(),
		WithLevelBadge(testBadge(t)), WithFilterWatch(testFilter(t)), WithMesos(testMesosBox(t)),
		WithParty(NewPartyBars(rules, testPartyShape(t))), WithPotions(liveBar(t)))
	session := NewSession(rules, testLevels(), WithPotionTable(testPotionTable(t, potionTablePath)))
	session.SetPotions(true, nil)

	// The UI at 1.32 is a weak scale for the party list: no list there is
	// unclear, and the colours count it (alone).
	partyBar := newLivePartyAndBar(1.32, true)

	now := testTime()
	session.Start(now)

	read, declined, badge := 0, 0, 0
	worstFit, leastLead, lowLine := 0.0, 1.0, 1.0

	captures := decodedAhead(t, names, func(name string) *valobj.Frame { return loadFrame(t, liveDir+name) })

	for i := range names {
		want := labels[names[i]]

		capture, ok := <-captures
		require.True(t, ok, names[i])

		capture.Scale = 2

		frame, ok := area.Crop(capture)
		require.True(t, ok, names[i])
		require.Less(t, frame.Height, capture.Height, "%s: the bands are cut off", names[i])

		window.frame = frame
		now = now.Add(5 * time.Second)

		reading, err := screen.Look(context.Background(), now)
		require.NoError(t, err)

		require.Equal(t, valobj.LookOK, reading.ExpStatus, names[i])
		assert.Equal(t, want.Exp, reading.Exp.Exp, names[i])
		assert.Equal(t, want.Pct, strconv.FormatFloat(reading.Exp.Percent, 'f', 2, 64), names[i])
		assert.NoError(t, reading.FrameErr, names[i])
		assert.Empty(t, reading.PartErrs, names[i])
		assert.Equal(t, valobj.MoneyNone, reading.Window, names[i])

		// The look read the display's picture thinned: the game's own
		// 1800 x 1014, its interface at 2028/768/2 = 1.32.
		assert.Equal(t, valobj.Repeat{N: 2}, reading.Repeat, names[i])
		assert.Equal(t, frame.Height/2, reading.Height, names[i])
		assert.InDelta(t, 1.32, reading.Exp.Scale, 0.011, names[i])
		assert.False(t, reading.Exp.Block, names[i])

		lowLine = min(lowLine, reading.Exp.Score)

		// A look does not ask the badge about a bar that shows its number,
		// and if it does the badge never reads another level.
		if reading.LevelStatus == valobj.LookOK {
			assert.Equal(t, liveLevel, reading.Level, names[i])
		}

		// Asked by hand on the picture the look read, the badge reads the
		// level on every capture. On the doubled picture it declined on all
		// six (Phase 6): nothing there fitted a UI size.
		thin := liveThin(t, frame).frame
		candidates := layout.Candidates(thin.Height)
		scales := make([]float64, len(candidates))

		for j := range candidates {
			scales[j] = candidates[j].Scale
		}

		start := valobj.PointF{X: float64(reading.Layout.Box.X), Y: reading.Layout.CenterY}

		if got, ok := levelBadge.Read(thin, start, reading.Layout.GlyphHeight, scales, false); assert.True(t, ok, "%s: %s", names[i], got.Why) {
			assert.Equal(t, liveLevel, got.Level, names[i])
			badge++
		}

		if want.Mesos == 0 {
			assert.NotEqual(t, valobj.LookOK, reading.Mesos.Status, "%s: the number is covered", names[i])
			declined++
		} else if assert.Equal(t, valobj.LookOK, reading.Mesos.Status, names[i]) {
			assert.Equal(t, want.Mesos, reading.Mesos.Value, names[i])
			assert.Zero(t, reading.Mesos.Spot.Repeat, "%s: the look thinned the picture, the mesos reader had nothing to thin", names[i])
			assert.False(t, reading.Mesos.Spot.Block, names[i])
			assert.InDelta(t, 3.0, reading.Mesos.Spot.Comma, 1e-9, names[i])
			require.NotNil(t, reading.MesosView, names[i])

			worstFit, leastLead = max(worstFit, reading.Mesos.Fit), min(leastLead, reading.Mesos.Lead)
			read++
		}

		partyBar.see(t, names[i], reading)
		session.Observe(reading, now)

		// The next look reads the crop round the box, and reads the same.
		now = now.Add(1500 * time.Millisecond)

		again, err := screen.Look(context.Background(), now)
		require.NoError(t, err)

		if want.Mesos != 0 {
			assert.Equal(t, valobj.LookOK, again.Mesos.Status, names[i])
			assert.Equal(t, want.Mesos, again.Mesos.Value, names[i])
		} else {
			assert.NotEqual(t, valobj.LookOK, again.Mesos.Status, names[i])
		}

		partyBar.see(t, names[i], again)
		session.Observe(again, now)
	}

	snap := session.Snapshot(now)

	partyBar.done(t, snap)

	t.Logf("%d captures, thinned: lowest line score %.3f; mesos read on %d (worst digit error %.3f against %.2f, smallest lead %.3f against %.2f), declined on %d where a window covers it; the badge read level %d on %d; level %d from the EXP table",
		len(names), lowLine, read, worstFit, rules.Mesos.FitOK, leastLead, rules.Mesos.FitGap, declined, liveLevel, badge, snap.Level)

	assert.Positive(t, read)
	assert.Equal(t, len(names), badge, "the badge reads the level on every thinned capture")
	assert.Equal(t, liveLevel, snap.Level)
	assert.True(t, snap.MesosKnown)
	assert.Zero(t, snap.MesosGained, "the number never changed")
}

// With the inventory closed there is no mesos box: on none of the owner's
// captures may a number be read, and no shop, storage or trade window is
// seen.
func noMesosOnTheOwnersGame(t *testing.T) liveCheck {
	box := testMesosBox(t)
	layout := NewUILayout(DefaultRules())
	read, boxes := 0, 0

	return liveCheck{
		name: "no mesos number with the inventory closed",
		see: func(t *testing.T, _ int, name string, want liveLabel, frame *valobj.Frame) {
			candidates := layout.Candidates(frame.Height)
			scales := make([]float64, len(candidates))

			for j := range candidates {
				scales[j] = candidates[j].Scale
			}

			look := box.Read(frame, valobj.Rect{}, scales, nil, false)
			boxes += len(look.Boxes)

			if want.Mesos == 0 {
				if !assert.NotEqual(t, valobj.LookOK, look.Status, "%s: a number was read", name) {
					read++
				}
			} else if assert.Equal(t, valobj.LookOK, look.Status, name) {
				assert.Equal(t, want.Mesos, look.Value, name)
			}

			assert.Equal(t, valobj.MoneyNone, box.Window(frame), name)
		},
		done: func(t *testing.T, captures int) {
			t.Logf("%d captures: a mesos number read on %d, %d things that look like a mesos box", captures, read, boxes)

			assert.Zero(t, read)
		},
	}
}

// The owner's game draws its UI at exactly twice the design size, block for
// block. The smooth drawing of the font reads those bars, but only just: its
// line score sits near the 0.85 it must reach. The block drawing (msct's
// addition) is the game's own picture of the line, so its score is higher,
// with every threshold where it was. Both numbers are reported.
func blockDrawingOnTheOwnersGame(t *testing.T) liveCheck {
	rules := DefaultRules()
	with := NewExpReader(rules, testFont(t))

	// The same reader without the block drawing: no scale is whole enough.
	smoothRules := DefaultRules()
	smoothRules.Digits.BlockMinScale = 1e9
	without := NewExpReader(smoothRules, testFont(t))

	lowBefore, lowAfter, sumBefore, sumAfter := 1.0, 1.0, 0.0, 0.0
	lowThin, sumThin := 1.0, 0.0
	block := 0

	return liveCheck{
		name: "the block drawing raises the line score",
		raw:  true,
		see: func(t *testing.T, _ int, name string, want liveLabel, frame *valobj.Frame) {
			// What a look reads since Phase 7: the capture thinned, its
			// line at the game's own 1x, where no block drawing is asked.
			thin := liveThin(t, frame).frame

			thinLay, found := with.Find(thin, stripOf(thin.Width, thin.Height))
			require.True(t, found, "%s, thinned", name)

			thinned, ok := with.Read(thin, thinLay)
			require.True(t, ok, "%s, thinned", name)
			assert.Equal(t, want.Exp, thinned.Exp, name)
			assert.Equal(t, want.Pct, strconv.FormatFloat(thinned.Percent, 'f', 2, 64), name)
			assert.False(t, thinned.Block, name)
			assert.InDelta(t, 1.0, thinned.Scale, 0.011, name)

			lowThin, sumThin = min(lowThin, thinned.Score), sumThin+thinned.Score

			lay, found := with.Find(frame, valobj.Rect{})
			require.True(t, found, name)

			before, ok := without.Read(frame, lay)
			require.True(t, ok, "%s: the smooth drawing alone no longer reads it", name)

			after, ok := with.Read(frame, lay)
			require.True(t, ok, name)

			both := []valobj.ExpReading{before, after}

			for j := range both {
				assert.Equal(t, want.Exp, both[j].Exp, name)
				assert.Equal(t, want.Pct, strconv.FormatFloat(both[j].Percent, 'f', 2, 64), name)
				assert.Zero(t, both[j].Blur, name)
			}

			assert.False(t, before.Block)
			assert.GreaterOrEqual(t, after.Score, before.Score, name)
			assert.InDelta(t, 2.0, after.Scale, 0.011, name)

			if after.Block {
				block++
			}

			lowBefore, lowAfter = min(lowBefore, before.Score), min(lowAfter, after.Score)
			sumBefore, sumAfter = sumBefore+before.Score, sumAfter+after.Score
		},
		done: func(t *testing.T, captures int) {
			n := float64(captures)
			t.Logf("%d captures, line score (threshold %.2f): smooth drawing lowest %.3f mean %.3f; with the block drawing lowest %.3f mean %.3f; %d read by the block drawing; thinned as a look reads them lowest %.3f mean %.3f",
				captures, rules.Digits.MinLine, lowBefore, sumBefore/n, lowAfter, sumAfter/n, block, lowThin, sumThin/n)

			assert.GreaterOrEqual(t, lowThin, 0.95)

			assert.Equal(t, captures, block, "every capture is block-doubled")
			assert.Greater(t, lowAfter, lowBefore)
			assert.GreaterOrEqual(t, lowAfter, 0.95)
		},
	}
}

// The badge reads the owner's level on every capture, both finders find the
// same line there, and the name row gives a print that is the same
// character's on every capture (compared only; never shown).
func levelBadgeOnTheOwnersGame(t *testing.T) liveCheck {
	rules := DefaultRules()
	reader := NewExpReader(rules, testFont(t))
	badge := testBadge(t)
	layout := NewUILayout(rules)

	read, same := 0, 0

	var first *valobj.NamePrint

	return liveCheck{
		name: "the level badge and the name row",
		see: func(t *testing.T, _ int, name string, want liveLabel, frame *valobj.Frame) {
			lay, found := reader.Find(frame, valobj.Rect{})
			require.True(t, found, name)

			// The shape finder finds the line the colour finder finds, and
			// it reads the same.
			shaped, found := reader.FindShape(frame, layout.SearchStrip(frame.Width, frame.Height), false)
			require.True(t, found, "%s: the shape finder", name)
			assert.Equal(t, lay.Box, shaped.Box, name)

			got, ok := reader.Read(frame, shaped)
			require.True(t, ok, name)
			assert.Equal(t, want.Exp, got.Exp, name)

			start := valobj.PointF{X: float64(lay.Box.X), Y: lay.CenterY}
			candidates := layout.Candidates(frame.Height)
			scales := make([]float64, len(candidates))

			for j := range candidates {
				scales[j] = candidates[j].Scale
			}

			look, ok := badge.Read(frame, start, lay.GlyphHeight, scales, false)
			if assert.True(t, ok, "%s: %s", name, look.Why) {
				assert.Equal(t, liveLevel, look.Level, name)
				read++
			}

			print, ok := badge.NamePrint(frame, start, lay.GlyphHeight)
			require.True(t, ok, "%s: no name print", name)

			if first == nil {
				first = print
			}

			if sameName(rules.Name, first, print) && matchNames(rules.Name, first, print) == valobj.NameSame {
				same++
			}
		},
		done: func(t *testing.T, captures int) {
			t.Logf("%d captures: the badge read %d on %d, the name print is the first capture's on %d", captures, liveLevel, read, same)

			assert.Equal(t, captures, read)
			assert.Equal(t, captures, same)
		},
	}
}

// The owner's display has two pixels per point and the game draws its
// interface 1:1, so every capture is the game's picture doubled, block for
// block. The match and bright share alone take the doubled bar's share of
// white for the filter's; the block check says it is not filtered.
func filterProbeOnTheOwnersGame(t *testing.T) liveCheck {
	w := testFilter(t)
	on, blocky := 0, 0
	lowMatch, highMatch, lowBright, highBright := 1.0, 0.0, 1.0, 0.0

	return liveCheck{
		name: "the filter probe",
		raw:  true,
		see: func(t *testing.T, i int, name string, _ liveLabel, frame *valobj.Frame) {
			box := w.ProbeBox(frame.Width, frame.Height)

			probe, ok := w.Measure(frame, box)
			require.True(t, ok, name)

			lowMatch, highMatch = min(lowMatch, probe.Match), max(highMatch, probe.Match)
			lowBright, highBright = min(lowBright, probe.Bright), max(highBright, probe.Bright)

			vote, ok := w.Vote(probe)
			require.True(t, ok, "%s: the probe is the status bar", name)

			if vote == valobj.FilterOn {
				on++
			}

			if w.Blocky(frame, box) {
				blocky++
			}

			// Three probes that agree make a state; until then it is
			// unknown.
			state := w.Feed(at(float64(i)*2), frame)

			if i >= 2 {
				assert.Equal(t, valobj.FilterOff, state, name)
			} else {
				assert.Equal(t, valobj.FilterUnknown, state, name)
			}
		},
		done: func(t *testing.T, captures int) {
			t.Logf("%d captures: probe match %.3f to %.3f, bright share %.3f to %.3f; the match and bright share alone vote on for %d; drawn block for block on %d; msct's state: %s",
				captures, lowMatch, highMatch, lowBright, highBright, on, blocky, w.State())

			assert.Equal(t, captures, blocky)
			assert.Equal(t, valobj.FilterOff, w.State())
			assert.False(t, w.Filtered())
		},
	}
}

// The whole look on the owner's captures, every Phase 5 part wired: the
// line is the colour finder's, the frame is the game's exact area, the
// filter is known to be off after three probes, the name row is pictured,
// no part breaks, and the session it feeds knows the level and counts
// nothing (the character stood still).
func wholeLookOnTheOwnersGame(t *testing.T) liveCheck {
	rules := DefaultRules()
	window := &fakeGameWindow{}
	filter := testFilter(t)
	screen := NewScreen(rules, window, testReader(t), testLevels(),
		WithLevelBadge(testBadge(t)), WithFilterWatch(filter), WithMesos(testMesosBox(t)),
		WithParty(NewPartyBars(rules, testPartyShape(t))), WithPotions(liveBar(t)))
	session := NewSession(rules, testLevels(), WithPotionTable(testPotionTable(t, potionTablePath)))
	session.SetPotions(true, nil)

	// The game's own 1x: no weak scale, alone is read as such.
	partyBar := newLivePartyAndBar(1.0, false)

	now := testTime()
	session.Start(now)

	pictured, other := 0, 0

	return liveCheck{
		name: "a whole look with every part",
		raw:  true,
		see: func(t *testing.T, i int, name string, want liveLabel, frame *valobj.Frame) {
			window.frame = frame
			now = now.Add(1500 * time.Millisecond)

			reading, err := screen.Look(context.Background(), now)
			require.NoError(t, err)

			require.Equal(t, valobj.LookOK, reading.ExpStatus, name)
			assert.Equal(t, want.Exp, reading.Exp.Exp, name)
			assert.Equal(t, FinderColour, reading.Finder, name)
			assert.NoError(t, reading.FrameErr, name)
			assert.Empty(t, reading.PartErrs, name)
			assert.Equal(t, valobj.Repeat{N: 2, X: 1}, reading.Repeat, name)
			assert.Equal(t, 768, reading.Height, name)
			assert.InDelta(t, 1.0, reading.Exp.Scale, 0.011, name)
			assert.False(t, reading.Exp.Block, "%s: the thinned line is at 1x, where there are no blocks to draw", name)
			assert.NotEqual(t, valobj.LookOK, reading.Mesos.Status, "%s: the inventory is closed", name)
			assert.Equal(t, valobj.MoneyNone, reading.Window, name)

			if i >= 4 {
				// The thinned picture shows the interface 1:1, where the
				// game's filter changes nothing: no probe is needed.
				assert.Equal(t, valobj.FilterNoEffect, reading.Filter, name)
			}

			if reading.NameSeen {
				require.NotNil(t, reading.Name, "%s: the name row is in sight", name)
				pictured++
			}

			partyBar.see(t, name, reading)

			if session.Observe(reading, now).OtherCharacter {
				other++
			}
		},
		done: func(t *testing.T, captures int) {
			snap := session.Snapshot(now)

			partyBar.done(t, snap)

			t.Logf("%d looks: level %d from the EXP table, gained %d, name row pictured %d times, another character seen %d times, filter %s",
				captures, snap.Level, snap.ExpGained, pictured, other, filter.State())

			assert.Equal(t, liveLevel, snap.Level)
			assert.Zero(t, snap.ExpGained)
			assert.False(t, snap.PercentOnly)
			assert.False(t, snap.ExpEstimated)
			assert.Zero(t, other)
			assert.Greater(t, pictured, 5)
			assert.False(t, snap.MesosKnown, "no mesos were ever seen")
			// 45 seconds without a gain: the session has paused itself, and
			// says nothing about the frame, the level or the character.
			assert.Contains(t, snap.Detail, "Paused: no EXP for 15 seconds")
		},
	}
}

// liveBar is the potion bar reader over the shipped table of items (its
// prices, all zero, are never used here).
func liveBar(t testing.TB) *PotionBar {
	t.Helper()

	return NewPotionBar(DefaultRules(), testPotionTable(t, potionTablePath), testCountFont(t))
}

// livePartyAndBar holds the party list and the potion bar against the
// owner's captures, as the whole look reads them. The owner plays alone on
// all of them: the party size is 1 on every look that reads the list, never
// another number, and the session believes it. The bar is in its keyboard
// layout at the UI scale of the line on every look that reads it; what its
// slots hold is not written here (it is the owner's), only that every count
// read is read again, the same, on every capture that reads that slot, and
// that one look at least reads a count. Nothing is drunk while the session
// stands still, so nothing is counted.
type livePartyAndBar struct {
	scale    float64
	weak     bool
	party    int
	fallback int
	bars     int
	counts   map[int]int
	read     int
	dropped  int
}

func newLivePartyAndBar(scale float64, weak bool) *livePartyAndBar {
	return &livePartyAndBar{scale: scale, weak: weak, counts: map[int]int{}}
}

func (l *livePartyAndBar) see(t *testing.T, name string, reading *valobj.Reading) {
	if reading.Party.Status != valobj.LookNone {
		l.party++

		assert.Equal(t, valobj.LookOK, reading.Party.Status, name)
		assert.Equal(t, 1, reading.Party.Count, "%s: the owner plays alone", name)
		assert.Equal(t, l.weak, reading.Party.Fallback, "%s: the colour count only at a weak scale", name)

		if reading.Party.Fallback {
			l.fallback++
		}
	}

	if !reading.Potions.Looked {
		return
	}

	if !assert.True(t, reading.Potions.Seen, "%s: the bar is in sight", name) {
		return
	}

	l.bars++

	assert.Equal(t, valobj.LayoutKeyboard, reading.Potions.Bar.Layout, name)
	assert.InDelta(t, l.scale, reading.Potions.Bar.Scale, 0.011, name)

	for i := range reading.Potions.Slots {
		slot := &reading.Potions.Slots[i]
		if slot.Kind != valobj.SlotConsumable {
			continue
		}

		if slot.Dropped {
			l.dropped++
		}

		if !slot.CountRead {
			continue
		}

		l.read++

		if first, ok := l.counts[slot.Index]; ok {
			assert.Equal(t, first, slot.Count, "%s: slot %d reads another count", name, slot.Index)
		} else {
			l.counts[slot.Index] = slot.Count
		}
	}
}

func (l *livePartyAndBar) done(t *testing.T, snap valobj.Snapshot) {
	t.Logf("party list read %d times (by the colours %d), always alone; the potion bar seen on %d looks, %d slots with a count, %d counts read, %d dropped for an icon not clearly its item's",
		l.party, l.fallback, l.bars, len(l.counts), l.read, l.dropped)

	assert.Positive(t, l.party)
	assert.Positive(t, l.bars)
	assert.NotEmpty(t, l.counts, "a count is read off the bar")
	assert.Equal(t, 1, snap.Party, "the session believes the owner is alone")
	assert.False(t, snap.PartyHeld)
	assert.True(t, snap.PotionsOn)
	assert.True(t, snap.PotionBarSeen)
	assert.Empty(t, snap.Potions, "nothing drunk while standing still")
	assert.Zero(t, snap.PotionCost)
}
