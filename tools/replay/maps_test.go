package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// expectedLog is the expected.json of the drawn session on two maps: what
// each picture shows, and the lines the log must end with, worked out by
// hand in replay_scenes.py.
type expectedLog struct {
	Expect struct {
		Looks   int     `json:"looks"`
		Gained  int64   `json:"gained"`
		Elapsed float64 `json:"elapsed_seconds"`
		Exp     int64   `json:"exp"`
		Level   int     `json:"level"`
		Map     string  `json:"map"`
		Job     string  `json:"job"`
		Entries []struct {
			Date    string  `json:"date"`
			Map     string  `json:"map"`
			Level   int     `json:"level"`
			Job     string  `json:"job"`
			Party   int     `json:"party"`
			Exp     int64   `json:"exp"`
			Seconds float64 `json:"seconds"`
		} `json:"entries"`
	} `json:"expect"`
	Frames []struct {
		File string `json:"file"`
		Map  string `json:"map"`
		Job  string `json:"job"`
	} `json:"frames"`
}

func readExpectedLog(t *testing.T, folder string) expectedLog {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(drawn, folder, "expected.json"))
	require.NoError(t, err)

	var want expectedLog

	require.NoError(t, json.Unmarshal(data, &want))

	return want
}

// The drawn session on two maps: five minutes and a little on the first,
// through a portal, six and a half on the second. The log ends with the two
// lines worked out by hand: one for each map, the second with what was open
// when the program stopped written onto it. The text comes from the
// recorded answers beside the frames; Vision is not asked.
func TestReplayOfTwoMapsGivesTheHandWorkedLog(t *testing.T) {
	t.Parallel()

	want := readExpectedLog(t, "maps-1x")
	got := replayOf(t, options{dir: drawn + "maps-1x", insetTop: insetMeasured})

	require.Len(t, want.Expect.Entries, 2, "the hand-worked log has a line for each map")
	require.Len(t, got.result.Entries, len(want.Expect.Entries))

	for i := range want.Expect.Entries {
		says, entry := &want.Expect.Entries[i], &got.result.Entries[i]

		assert.Equal(t, says.Date, entry.Date, "line %d", i)
		assert.Equal(t, says.Map, entry.Map, "line %d", i)
		assert.Equal(t, says.Map, entry.MapRead, "line %d: nothing renamed it", i)
		assert.Equal(t, says.Level, entry.Level, "line %d", i)
		assert.Equal(t, says.Job, entry.Job, "line %d", i)
		assert.Equal(t, says.Party, entry.Party, "line %d", i)
		assert.Equal(t, says.Exp, entry.Exp, "line %d", i)
		assert.InDelta(t, says.Seconds, entry.Seconds, 1e-9, "line %d", i)
		assert.False(t, entry.Estimated, "line %d: the bar showed its number", i)
		assert.Zero(t, entry.Mesos, "line %d: the inventory was never open", i)
	}

	// Every picture shown to the recognizer had its recorded answer, and
	// nothing was asked of Vision.
	assert.True(t, got.result.Text.Wired)
	assert.Positive(t, got.result.Text.Asked)

	// The answers were recorded on arm64. Their fingerprints cover every
	// pixel, so where floating-point rounding differs (amd64) a picture can
	// differ in one grey level and miss: the textfile limit of
	// docs/how-msct-works/adapters/portable-adapters/index.md. The log below
	// holds on every CPU.
	if runtime.GOARCH == "arm64" {
		assert.Zero(t, got.result.Text.Missed)
		assert.Zero(t, got.result.Text.Added)
	}

	// Text is read now and then, not at every look: each map's name once
	// in each of its six versions, and the class a few times.
	assert.Less(t, got.result.Text.Asked, 2*len(want.Frames))

	// The session itself: fresh numbers on the second map.
	sum := got.result.Summary
	require.NotNil(t, sum.Final)
	assert.Equal(t, want.Expect.Looks, sum.Looks)
	assert.Equal(t, want.Expect.Looks, sum.Read)
	assert.Equal(t, want.Expect.Gained, sum.Final.ExpGained)
	assert.InDelta(t, want.Expect.Elapsed, sum.Final.Elapsed.Seconds(), 1e-9)
	assert.Equal(t, want.Expect.Exp, sum.Final.Exp)
	assert.Equal(t, want.Expect.Level, sum.Final.Level)
	assert.Equal(t, want.Expect.Map, sum.Final.Map)
	assert.Equal(t, want.Expect.Job, sum.Final.Job)

	// What was printed: a line per look, the summary, a line per log
	// entry, and how the text was served.
	require.Len(t, got.lines, len(want.Frames)+1+len(want.Expect.Entries)+1)

	changed := 0

	for i := range want.Frames {
		shown := strconv.Quote(want.Frames[i].Map)

		if i > 0 && want.Frames[i].Map != want.Frames[i-1].Map {
			changed = i
		}

		// The look that first shows another map only notices that the
		// box changed; the next one finds the box again and reads it.
		if changed > 0 && i == changed {
			continue
		}

		assert.True(t, strings.Contains(got.lines[i], " map="+shown+" "), "look %d: %s", i, got.lines[i])
		assert.True(t, strings.Contains(got.lines[i], " job="+strconv.Quote(want.Frames[i].Job)+" party="), "look %d: %s", i, got.lines[i])
	}

	require.Positive(t, changed)

	// Off the map the session waits, and says why; the first EXP on the
	// new map starts fresh numbers.
	left := got.lines[changed+1]
	assert.Equal(t, `"Paused"`, field(t, left, "status"), left)
	assert.Contains(t, left, "left the map")
	assert.Equal(t, "0", field(t, got.lines[changed+3], "gained"), got.lines[changed+3])

	summary := got.lines[len(want.Frames)]
	assert.True(t, strings.HasPrefix(summary, "summary: frames="+strconv.Itoa(len(want.Frames))+" "), summary)
	assert.True(t, strings.HasSuffix(summary, ` map="`+want.Expect.Map+`" job="`+want.Expect.Job+`"`), summary)

	assert.Equal(t, `entry: date=2026-01-01 map="Quiet Glade" level=30 job="Bandit" party=1 exp=3000 seconds=300.0 mesos=0`, got.lines[len(want.Frames)+1])
	assert.Equal(t, `entry: date=2026-01-01 map="Old Stone Bridge" level=30 job="Bandit" party=1 exp=3800 seconds=380.0 mesos=0`, got.lines[len(want.Frames)+2])
	assert.True(t, strings.HasPrefix(got.lines[len(want.Frames)+3], "text: asked="), got.lines[len(want.Frames)+3])
	assert.Empty(t, got.logs)
}

// Without recorded answers no text is read: the session is counted as
// before, on a map without a name, and the log's lines say so.
func TestReplayOfTwoMapsWithoutItsTextAnswers(t *testing.T) {
	t.Parallel()

	got := replayOf(t, options{dir: drawn + "maps-1x", insetTop: insetMeasured, text: filepath.Join(t.TempDir(), "none.json")})

	assert.True(t, got.result.Text.Wired)
	assert.Equal(t, got.result.Text.Asked, got.result.Text.Missed, "no picture had an answer")
	assert.Positive(t, got.result.Text.Missed)

	require.NotNil(t, got.result.Summary.Final)
	assert.Empty(t, got.result.Summary.Final.Map)
	assert.Empty(t, got.result.Summary.Final.Job)

	for i := range got.result.Entries {
		assert.Equal(t, "Unknown map", got.result.Entries[i].Map, "line %d", i)
	}
}

func TestParseTextFlags(t *testing.T) {
	got, err := parse([]string{"frames", "-text", "answers.json", "-record-text"})
	require.NoError(t, err)
	assert.Equal(t, options{dir: "frames", insetTop: insetMeasured, text: "answers.json", recordText: true}, got)
}

// "Save to log" two minutes into the drawn session on two maps writes what
// those minutes timed as one line of the first map, then the session starts
// over: the rest of the first map is too short for a line of its own when
// the portal comes, and the second map is written as before.
func TestReplaySaveAt(t *testing.T) {
	t.Parallel()

	got := replayOf(t, options{dir: drawn + "maps-1x", insetTop: insetMeasured, save: true, saveAt: 120})

	saves := 0

	for i := range got.lines {
		if strings.HasPrefix(got.lines[i], "save: ") {
			saves++

			assert.Equal(t, `save: at=120.0s note="Saved to the log. Press Start to track again."`, got.lines[i])
		}
	}

	assert.Equal(t, 1, saves)
	require.Len(t, got.result.Entries, 2)

	first := &got.result.Entries[0]
	assert.Equal(t, "Quiet Glade", first.Map)
	assert.Equal(t, int64(800), first.Exp, "the gains of the first two minutes after the one that started the clock")
	assert.InDelta(t, 80.0, first.Seconds, 0)

	second := &got.result.Entries[1]
	assert.Equal(t, "Old Stone Bridge", second.Map)
	assert.Equal(t, int64(3800), second.Exp)
	assert.Empty(t, got.logs, "nothing went wrong on the way")
}
