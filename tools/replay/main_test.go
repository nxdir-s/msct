package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/adapters/replay"
)

const (
	// drawn holds the committed sessions of drawn frames, written by
	// tools/parity/replay_scenes.py.
	drawn string = "../../testdata/replay/"
	// live is where the owner's own captures are, when there are any. It
	// is git-ignored and never copied anywhere.
	live string = "../../frames"
)

// expected is the expected.json of a drawn session: what a session started
// before the first picture must add up to, worked out by hand in
// replay_scenes.py.
type expected struct {
	Scale  float64 `json:"scale"`
	Title  int     `json:"title_bar_points"`
	Expect struct {
		Looks      int     `json:"looks"`
		Gained     int64   `json:"gained"`
		Levels     int     `json:"levels_gained"`
		Deaths     int     `json:"deaths"`
		Elapsed    float64 `json:"elapsed_seconds"`
		ExpPerHour float64 `json:"exp_per_hour"`
		Exp        int64   `json:"exp"`
		Pct        string  `json:"pct"`
		Level      int     `json:"level"`
	} `json:"expect"`
	Frames []struct {
		File  string  `json:"file"`
		Exp   *int64  `json:"exp"`
		Pct   *string `json:"pct"`
		Level *int    `json:"level"`
	} `json:"frames"`
}

func readExpected(t *testing.T, folder string) expected {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(drawn, folder, "expected.json"))
	require.NoError(t, err)

	var want expected

	require.NoError(t, json.Unmarshal(data, &want))

	return want
}

// The replays share nothing (each run wires its own readers, session and
// engine, and writes to its own buffers), so the tests that replay a
// folder run beside each other: under the race detector one takes the
// better part of a minute.

// replayed is a run of the tool: what it wrote and what it returned.
type replayed struct {
	result result
	lines  []string
	logs   string
}

func replayOf(t *testing.T, opts options) replayed {
	t.Helper()

	var out, logs bytes.Buffer

	res, err := run(context.Background(), opts, &out, &logs)
	require.NoError(t, err)

	return replayed{result: res, lines: strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n"), logs: logs.String()}
}

// field is the value of key in a "key=value key=value" line.
func field(t *testing.T, line, key string) string {
	t.Helper()

	_, rest, ok := strings.Cut(" "+line, " "+key+"=")
	require.True(t, ok, "no %s in %q", key, line)

	value, _, _ := strings.Cut(rest, " ")

	return value
}

func TestParse(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want options
	}{
		{"the folder alone", []string{"frames"}, options{dir: "frames", insetTop: insetMeasured}},
		{"flags after the folder", []string{"frames", "-inset-top", "56"}, options{dir: "frames", insetTop: 56}},
		{"flags before the folder", []string{"-scale", "2", "-limit=5", "frames"}, options{dir: "frames", insetTop: insetMeasured, scale: 2, limit: 5}},
		{"no title bar", []string{"frames", "-inset-top=0"}, options{dir: "frames", insetTop: 0}},
		{"a save to log", []string{"frames", "-save-at", "120"}, options{dir: "frames", insetTop: insetMeasured, save: true, saveAt: 120}},
	}

	for i := range cases {
		got, err := parse(cases[i].args)
		require.NoError(t, err, cases[i].name)
		assert.Equal(t, cases[i].want, got, cases[i].name)
	}

	bad := [][]string{
		{},
		{"-scale", "2"},
		{"a", "b"},
		{"frames", "-inset-top", "-2"},
		{"frames", "-scale", "-1"},
		{"frames", "-limit", "-1"},
		{"frames", "-limit", "many"},
		{"frames", "-no-such-flag"},
		{"frames", "-save-at", "-5"},
		{"frames", "-save-at", "soon"},
	}

	for i := range bad {
		var usage *ErrUsage

		_, err := parse(bad[i])
		require.ErrorAs(t, err, &usage, "%v", bad[i])
		assert.Contains(t, err.Error(), "usage: replay DIR")
	}
}

// noMesos is the end of the summary of a session that never saw the mesos
// box: the fields before it read as they did before mesos were counted.
const noMesos string = ` mesos=- mesos_gained=0 mesos_hr=- mesos_left_out=+0/-0`

// noMap is what Phase 7 put after every earlier field of a summary, for a
// session whose map and class were not read: these folders have no
// recorded text answers, so no text is read.
const noMap string = ` map=- job=-`

// The drawn session: gains, an idle pause that takes its time back, a gain
// that restarts the clock without counting, a look with the bar covered, a
// level-up. Its total is the one worked out by hand.
func TestReplayOfTheDrawnSessionGivesTheRecordedTotal(t *testing.T) {
	t.Parallel()

	want := readExpected(t, "session-1x")
	got := replayOf(t, options{dir: drawn + "session-1x", insetTop: insetMeasured})

	sum := got.result.Summary

	require.NotNil(t, sum.Final)
	assert.Equal(t, 41, got.result.Frames)
	assert.Equal(t, 1.0, got.result.Scale)
	assert.Equal(t, 28, got.result.InsetTop, "the title bar was measured and cut off")

	assert.Equal(t, want.Expect.Looks, sum.Looks)
	assert.Zero(t, sum.Failed)
	assert.Equal(t, want.Expect.Gained, sum.Final.ExpGained)
	assert.Equal(t, int64(3470), sum.Final.ExpGained)
	assert.Equal(t, want.Expect.Levels, sum.Final.LevelsGained)
	assert.Equal(t, want.Expect.Deaths, sum.Final.Deaths)
	assert.Equal(t, time.Duration(want.Expect.Elapsed*float64(time.Second)), sum.Final.Elapsed)
	assert.Equal(t, 39*time.Second, sum.Final.Elapsed)
	assert.True(t, sum.Final.ExpPerHourKnown)
	assert.InDelta(t, want.Expect.ExpPerHour, sum.Final.ExpPerHour, 0.01)
	assert.Equal(t, want.Expect.Exp, sum.Final.Exp)
	assert.Equal(t, want.Expect.Pct, strconv.FormatFloat(sum.Final.Percent, 'f', 2, 64))
	assert.Equal(t, want.Expect.Level, sum.Final.Level)
	assert.Empty(t, got.logs, "nothing went wrong on the way")

	// One line per look, then the summary.
	require.Len(t, got.lines, len(want.Frames)+1)
	assert.Equal(t,
		`summary: frames=41 scale=1 inset_top=28 looks=41 read=41 failed=0 gained=3470 levels=1 deaths=0 elapsed=39s exp_hr=320308 exp=920 pct=0.84 level=31 status="Tracking · Lv 31"`+noMesos+noMap,
		got.lines[len(got.lines)-1])

	frames, err := replay.NewAdapter(slog.New(slog.DiscardHandler), drawn+"session-1x")
	require.NoError(t, err)

	stamps := frames.Frames()

	// Every look shows what its picture shows, at its picture's time.
	// The two exceptions are the looks that read nothing new: the covered
	// bar (31) and the level-up waiting for its second reading (33) keep
	// showing the last number that was trusted.
	last := ""

	for i := range want.Frames {
		line := got.lines[i]

		assert.Equal(t, stamps[i].At.Format("15:04:05.000"), field(t, line, "time"), "look %d", i)

		switch {
		case want.Frames[i].Exp == nil:
			assert.Equal(t, last, field(t, line, "exp"), "look %d: the bar is covered", i)
			assert.Contains(t, line, "Can't find the EXP bar")
		case i == 33:
			assert.Equal(t, last, field(t, line, "exp"), "look %d: a level-up is not believed at once", i)
			assert.Equal(t, "30", field(t, line, "level"))
		default:
			last = strconv.FormatInt(*want.Frames[i].Exp, 10)

			assert.Equal(t, last, field(t, line, "exp"), "look %d", i)
			assert.Equal(t, *want.Frames[i].Pct, field(t, line, "pct"), "look %d", i)
		}
	}

	// The idle pause: 15 seconds after the last gain (look 11, 16.5 s) the
	// status turns to Paused and the time counted goes back to 16.5 s.
	assert.Equal(t, `"Tracking`, field(t, got.lines[21], "status"))
	assert.Equal(t, "31.5s", field(t, got.lines[21], "elapsed"))
	assert.Equal(t, `"Paused"`, field(t, got.lines[22], "status"))
	assert.Equal(t, "16.5s", field(t, got.lines[22], "elapsed"))
	assert.Equal(t, "1200", field(t, got.lines[24], "gained"))

	// The gain that restarts it is not counted; the next one is.
	assert.Equal(t, `"Tracking`, field(t, got.lines[25], "status"))
	assert.Equal(t, "1200", field(t, got.lines[25], "gained"))
	assert.Equal(t, "1400", field(t, got.lines[26], "gained"))

	// The level-up: the rest of level 30 and what is in level 31.
	assert.Equal(t, "2450", field(t, got.lines[33], "gained"))
	assert.Equal(t, "2870", field(t, got.lines[34], "gained"))
	assert.Equal(t, "31", field(t, got.lines[34], "level"))
	assert.Equal(t, `"Level`, field(t, got.lines[34], "status"))
}

// A replay is the same every time: the clock is the frames', not the
// machine's.
func TestReplayIsDeterministic(t *testing.T) {
	t.Parallel()

	opts := options{dir: drawn + "session-1x", insetTop: insetMeasured, limit: 14}

	first := replayOf(t, opts)
	second := replayOf(t, opts)

	assert.Equal(t, first.lines, second.lines)
	assert.Len(t, first.lines, 15)
	assert.Equal(t, 14, first.result.Frames)
	assert.Equal(t, int64(1200), first.result.Summary.Final.ExpGained)
}

// The owner's window: 2732 x 1592 pixels are 1366 x 796 points at two
// pixels per point, a 1366 x 768 game under a 28 point title bar. The scale
// is found, 56 rows are cut off, and the interface is read at 2x.
func TestReplayOfAWindowAtTwoPixelsPerPoint(t *testing.T) {
	t.Parallel()

	want := readExpected(t, "window-2x")
	got := replayOf(t, options{dir: drawn + "window-2x", insetTop: insetMeasured})

	sum := got.result.Summary

	require.NotNil(t, sum.Final)
	assert.Equal(t, 2.0, got.result.Scale)
	assert.Equal(t, 56, got.result.InsetTop)
	assert.Equal(t, want.Expect.Looks, sum.Looks)
	assert.Equal(t, sum.Looks, sum.Read)
	assert.Zero(t, sum.Failed)
	assert.Equal(t, want.Expect.Gained, sum.Final.ExpGained)
	assert.Equal(t, int64(445), sum.Final.ExpGained)
	assert.Equal(t, time.Duration(want.Expect.Elapsed*float64(time.Second)), sum.Final.Elapsed)
	assert.InDelta(t, want.Expect.ExpPerHour, sum.Final.ExpPerHour, 0.01)
	assert.Equal(t, want.Expect.Exp, sum.Final.Exp)
	assert.Equal(t, want.Expect.Level, sum.Final.Level)
	assert.Equal(t, "Tracking your EXP.", sum.Final.Detail, "no complaint about the frame's geometry")
	assert.Empty(t, got.logs)
}

func TestReplayOfAFolderWithoutFrames(t *testing.T) {
	var (
		none *replay.ErrNoFrames
		read *replay.ErrRead
		out  bytes.Buffer
	)

	_, err := run(context.Background(), options{dir: t.TempDir(), insetTop: insetMeasured}, &out, &out)
	require.ErrorAs(t, err, &none)

	_, err = run(context.Background(), options{dir: filepath.Join(t.TempDir(), "missing"), insetTop: insetMeasured, scale: 2}, &out, &out)
	require.ErrorAs(t, err, &read)
	assert.Empty(t, out.String())
}

// The owner's own captures, when they are there: every look reads the bar,
// and as the character stood still, nothing is gained. Only numbers are
// looked at; the pictures stay where they are.
func TestReplayOfTheLiveCaptures(t *testing.T) {
	t.Parallel()

	found, err := filepath.Glob(filepath.Join(live, "frame-*.png"))
	require.NoError(t, err)

	if len(found) == 0 {
		t.Skip("no captures under ./frames (they are git-ignored)")
	}

	// Decoding a Retina capture takes over a second under the race
	// detector, so a few are enough here; tools/replay ./frames reads
	// them all.
	got := replayOf(t, options{dir: live, insetTop: insetMeasured, limit: 3})
	sum := got.result.Summary

	require.NotNil(t, sum.Final)
	assert.Equal(t, 3, sum.Looks)
	assert.Equal(t, 3, sum.Read, "every look read the bar")
	assert.Zero(t, sum.Failed)
	assert.True(t, sum.Final.ExpRead)
	assert.NotZero(t, sum.Final.Level, "two clean readings name the level")
	assert.Zero(t, sum.Final.ExpGained)
	assert.NotContains(t, sum.Final.Detail, "not the game's exact area")
	assert.Empty(t, got.logs)

	// Where the owner wrote down what a capture shows (labels.json, by
	// file name), the look that got that capture must have read it.
	data, err := os.ReadFile(filepath.Join(live, "labels.json"))
	if err != nil {
		return
	}

	var labels map[string]struct {
		Exp *int64 `json:"exp"`
		Pct string `json:"pct"`
	}

	require.NoError(t, json.Unmarshal(data, &labels))

	frames, err := replay.NewAdapter(slog.New(slog.DiscardHandler), live, replay.WithLimit(3))
	require.NoError(t, err)

	served := frames.Frames()
	checked := 0

	for i := range served {
		label, ok := labels[served[i].Name]
		if !ok || label.Exp == nil {
			continue
		}

		checked++

		assert.Equal(t, strconv.FormatInt(*label.Exp, 10), field(t, got.lines[i], "exp"), "look %d", i)
		assert.Equal(t, label.Pct, field(t, got.lines[i], "pct"), "look %d", i)
	}

	t.Logf("%d of %d looks held against labels.json", checked, len(served))
}

// The session on a bar that shows only its percentage (testdata/replay/
// percent-1x: the status bar and its level badge drawn by tools/parity, the
// EXP line drawn by msct): the level is read from the badge, the EXP is the
// level's EXP times the percentage, and a level-up is counted once the
// badge has shown the next level. Its total is the one worked out by hand
// in tools/parity.
func TestReplayOfAPercentOnlySessionThroughALevelUp(t *testing.T) {
	t.Parallel()

	want := readExpected(t, "percent-1x")
	got := replayOf(t, options{dir: drawn + "percent-1x", insetTop: insetMeasured})

	sum := got.result.Summary

	require.NotNil(t, sum.Final)
	assert.Equal(t, 18, got.result.Frames)
	assert.Equal(t, 1.0, got.result.Scale)
	assert.Equal(t, 28, got.result.InsetTop)

	assert.Equal(t, want.Expect.Looks, sum.Looks)
	assert.Zero(t, sum.Failed)
	assert.Equal(t, want.Expect.Gained, sum.Final.ExpGained)
	assert.Equal(t, int64(1933), sum.Final.ExpGained)
	assert.Equal(t, want.Expect.Levels, sum.Final.LevelsGained)
	assert.Equal(t, 1, sum.Final.LevelsGained)
	assert.Equal(t, want.Expect.Deaths, sum.Final.Deaths)
	assert.Equal(t, time.Duration(want.Expect.Elapsed*float64(time.Second)), sum.Final.Elapsed)
	assert.True(t, sum.Final.ExpPerHourKnown)
	assert.InDelta(t, want.Expect.ExpPerHour, sum.Final.ExpPerHour, 0.01)
	assert.Equal(t, want.Expect.Exp, sum.Final.Exp)
	assert.Equal(t, want.Expect.Pct, strconv.FormatFloat(sum.Final.Percent, 'f', 2, 64))
	assert.Equal(t, want.Expect.Level, sum.Final.Level)
	assert.Empty(t, got.logs, "nothing went wrong on the way")

	// What the session says of its numbers: all estimated, the level read.
	assert.True(t, sum.Final.PercentOnly)
	assert.True(t, sum.Final.ExpEstimated)
	assert.False(t, sum.Final.LevelEstimated, "the level came from the badge")
	assert.False(t, sum.Final.LevelNeeded)

	require.Len(t, got.lines, len(want.Frames)+1)
	assert.Equal(t,
		`summary: frames=18 scale=1 inset_top=28 looks=18 read=17 failed=0 gained=~1933 levels=1 deaths=0 elapsed=25.5s exp_hr=272894 exp=~976 pct=0.90 level=31 status="Tracking · Lv 31"`+noMesos+noMap,
		got.lines[len(got.lines)-1])

	// The first look has the percentage and no level yet: the badge was
	// read once, and one look is no level.
	assert.Equal(t, "-", field(t, got.lines[0], "exp"))
	assert.Equal(t, "-", field(t, got.lines[0], "level"))
	assert.Contains(t, got.lines[0], "Reading your level from the badge")

	// The second look agrees: level 30, and the estimate is the baseline.
	assert.Equal(t, "30", field(t, got.lines[1], "level"))
	assert.Equal(t, "~94743", field(t, got.lines[1], "exp"))
	assert.Equal(t, "0", field(t, got.lines[1], "gained"))

	// Every look before the level-up shows its picture's percentage.
	for i := 1; i <= 7; i++ {
		assert.Equal(t, *want.Frames[i].Pct, field(t, got.lines[i], "pct"), "look %d", i)
		assert.Contains(t, got.lines[i], "your level was read from the badge", "look %d", i)
	}

	assert.Equal(t, "~574", field(t, got.lines[7], "gained"))

	// The level-up: the percentage wraps (8), the badge shows 31 once (9)
	// and twice (10), and the tracker counts it at the second look that
	// carries the new level (11). Until then nothing is counted and the
	// old level stays.
	for i := 8; i <= 10; i++ {
		assert.Equal(t, "~574", field(t, got.lines[i], "gained"), "look %d", i)
		assert.Equal(t, "30", field(t, got.lines[i], "level"), "look %d", i)
		assert.Equal(t, "99.60", field(t, got.lines[i], "pct"), "look %d: the last reading that was trusted", i)
	}

	assert.Contains(t, got.lines[8], "The percentage wrapped around")
	assert.Contains(t, got.lines[9], "The percentage wrapped around")
	assert.Contains(t, got.lines[10], "Level up? Making sure from the level badge")

	assert.Equal(t, "31", field(t, got.lines[11], "level"))
	assert.Equal(t, "~1282", field(t, got.lines[11], "gained"), "the rest of level 30 (383) and 0.30% of level 31 (325)")
	assert.Equal(t, "~325", field(t, got.lines[11], "exp"))
	assert.Equal(t, `"Level`, field(t, got.lines[11], "status"))

	for i := 11; i < len(want.Frames); i++ {
		assert.Equal(t, *want.Frames[i].Pct, field(t, got.lines[i], "pct"), "look %d", i)
	}

	// The same again gives the same.
	assert.Equal(t, got.lines, replayOf(t, options{dir: drawn + "percent-1x", insetTop: insetMeasured}).lines)
}

// mesosExpected is the expected.json of the drawn session with mesos: what
// every look must say and what the session must add up to, worked out by
// hand in tools/parity (mesos_session_steps).
type mesosExpected struct {
	Expect struct {
		Looks        int      `json:"looks"`
		Gained       int64    `json:"gained"`
		Elapsed      float64  `json:"elapsed_seconds"`
		Mesos        int64    `json:"mesos"`
		MesosGained  int64    `json:"mesos_gained"`
		MesosPerHour float64  `json:"mesos_per_hour"`
		Recent       *float64 `json:"mesos_per_hour_recent"`
		LeftIn       int64    `json:"mesos_left_in"`
		LeftOut      int64    `json:"mesos_left_out"`
	} `json:"expect"`
	Frames []struct {
		File string `json:"file"`
		Says struct {
			Mesos   *int64  `json:"mesos"`
			Gained  int64   `json:"mesos_gained"`
			Window  *string `json:"window"`
			LeftOut int64   `json:"mesos_left_out"`
		} `json:"says"`
	} `json:"frames"`
}

// The drawn session with mesos: the inventory opens, drops are picked up,
// one look shows a wrong number, potions are bought at a shop, the
// inventory closes. Every look says what was worked out by hand, and the
// total is the drops alone: neither the wrong number nor the shop is in
// it.
func TestReplayOfTheMesosSessionGivesTheHandWorkedTotal(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join(drawn, "mesos-1x", "expected.json"))
	require.NoError(t, err)

	var want mesosExpected
	require.NoError(t, json.Unmarshal(data, &want))
	require.Len(t, want.Frames, 32)

	got := replayOf(t, options{dir: drawn + "mesos-1x", insetTop: insetMeasured})
	sum := got.result.Summary

	require.NotNil(t, sum.Final)
	assert.Equal(t, want.Expect.Looks, sum.Looks)
	assert.Equal(t, want.Expect.Looks, sum.Read)
	assert.Zero(t, sum.Failed)
	assert.Empty(t, got.logs, "nothing went wrong on the way")
	assert.Equal(t, want.Expect.Gained, sum.Final.ExpGained)
	assert.Equal(t, time.Duration(want.Expect.Elapsed*float64(time.Second)), sum.Final.Elapsed)

	// The totals, to the meso.
	assert.True(t, sum.Final.MesosKnown)
	assert.Equal(t, want.Expect.Mesos, sum.Final.Mesos)
	assert.Equal(t, int64(49900), sum.Final.Mesos)
	assert.Equal(t, want.Expect.MesosGained, sum.Final.MesosGained)
	assert.Equal(t, int64(900), sum.Final.MesosGained, "six drops of 150; not the 6,000 of the wrong number, not the 3,000 of the shop")
	assert.Equal(t, want.Expect.LeftIn, sum.Final.MesosLeftIn)
	assert.Equal(t, want.Expect.LeftOut, sum.Final.MesosLeftOut)
	assert.Equal(t, int64(3000), sum.Final.MesosLeftOut)

	require.True(t, sum.Final.MesosPerHourKnown)
	assert.InDelta(t, want.Expect.MesosPerHour, sum.Final.MesosPerHour, 0.01)
	assert.Nil(t, want.Expect.Recent)
	assert.False(t, sum.Final.MesosPerHourRecentKnown, "the session is shorter than the minute the five-minute rate needs")

	// Every look, as the headless line says it.
	require.Len(t, got.lines, len(want.Frames)+1)

	for i := range want.Frames {
		says, line := want.Frames[i].Says, got.lines[i]

		mesos := "-"
		if says.Mesos != nil {
			mesos = strconv.FormatInt(*says.Mesos, 10)
		}

		window := "-"
		if says.Window != nil {
			window = *says.Window
		}

		assert.Equal(t, mesos, field(t, line, "mesos"), "look %d", i)
		assert.Equal(t, strconv.FormatInt(says.Gained, 10), field(t, line, "mesos_gained"), "look %d", i)
		assert.Equal(t, window, field(t, line, "window"), "look %d", i)
		assert.Equal(t, "+0/-"+strconv.FormatInt(says.LeftOut, 10), field(t, line, "mesos_left_out"), "look %d", i)
	}

	// While the shop is open the status line says so, and then why the
	// 3,000 were left out.
	assert.Contains(t, got.lines[15], `NPC shop window open.`)
	assert.Contains(t, got.lines[18], `Left out -3,000 mesos (the NPC shop, not earned).`)
	assert.NotContains(t, got.lines[22], `window open`)

	assert.Equal(t,
		`summary: frames=32 scale=1 inset_top=28 looks=32 read=32 failed=0 gained=3000 levels=0 deaths=0 elapsed=46.5s exp_hr=232258 exp=43000 pct=44.93 level=30 status="Tracking · Lv 30" mesos=49900 mesos_gained=900 mesos_hr=98182 mesos_left_out=+0/-3000`+noMap,
		got.lines[len(got.lines)-1])
}
