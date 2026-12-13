//go:build darwin && cgo

package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/adapters/vision"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
	"github.com/nxdir-s/msct/tools/internal/frames"
)

// withVision is the wired reader over macOS's own text recognition. The
// test is skipped where Vision does not answer at all (a system without
// it, or one that keeps it from this process).
func withVision(t *testing.T) reader {
	t.Helper()

	rd, err := wire()
	require.NoError(t, err)

	var recognizer ports.TextRecognizer = vision.NewAdapter(slog.New(slog.DiscardHandler))

	blank := valobj.Gray{Width: 64, Height: 32, Stride: 64, Pix: make([]uint8, 64*32)}

	if _, err := recognizer.ReadLines(context.Background(), []valobj.Gray{blank}); err != nil {
		t.Skip("Vision is not available here: " + err.Error())
	}

	return rd.withText(recognizer)
}

// The committed pictures of the status bar give their class through the
// real recognizer, at every size of the interface: the label is found by
// the HP bar beside it, cut out, and read. The anchors are the recorded
// answers in testdata (testdata/frames/screen_parts.json).
func TestVisionReadsTheClassOnTheStatusBars(t *testing.T) {
	rd := withVision(t)

	data, err := os.ReadFile(fixtures + "screen_parts.json")
	require.NoError(t, err)

	var parts struct {
		Status map[string]struct {
			Glyph float64 `json:"gh"`
			X0    float64 `json:"x0"`
			CY    float64 `json:"cy"`
			Job   string  `json:"job"`
		} `json:"status"`
	}

	require.NoError(t, json.Unmarshal(data, &parts))
	require.Len(t, parts.Status, 4)

	want := map[string]string{
		"status_gh7.png": "Bandit", "status_gh11.png": "Bandit", "status_gh28.png": "Bandit", "status_gh28_rogue.png": "Rogue",
	}

	for name, part := range parts.Status {
		require.Equal(t, want[name], part.Job, name)

		frame, err := frames.LoadPNG(fixtures + name)
		require.NoError(t, err, name)

		got := rd.readJob(frame, valobj.PointF{X: part.X0, Y: part.CY}, part.Glyph, "")

		require.NotNil(t, got.Text, "%s: %s", name, got.Why)
		assert.Equal(t, part.Job, *got.Text, name)
		assert.GreaterOrEqual(t, got.Votes, rd.rules.Job.MinVotes, name)
		assert.LessOrEqual(t, got.Votes, got.Tries, name)
		require.NotNil(t, got.Line, name)
		assert.Less(t, float64(got.Line.X+got.Line.W), part.X0, "%s: the class stands left of the EXP number", name)

		t.Logf("%s: %q, %d of %d tries, %.0f ms", name, *got.Text, got.Votes, got.Tries, got.Milliseconds)
	}
}

// A drawn window of the two-map replay gives its map name and its class
// through the real recognizer, by the whole route a look takes: the EXP
// line, the info box by its colour, the lower line of it. These are the
// answers testdata/replay/maps-1x/text.json holds.
func TestVisionReadsTheMapNameOfADrawnWindow(t *testing.T) {
	rd := withVision(t)

	pictures := []struct {
		file string
		name string
	}{
		{"../../testdata/replay/maps-1x/frame-20260101-120000.000.png", "Quiet Glade"},
		{"../../testdata/replay/maps-1x/frame-20260101-120700.000.png", "Old Stone Bridge"},
	}

	for i := range pictures {
		res := look(rd, options{runs: 1, insetTop: 28}, pictures[i].file)

		require.Empty(t, res.Error)
		require.NotNil(t, res.Map)
		require.NotNil(t, res.Map.Text, res.Map.Why)
		assert.Equal(t, pictures[i].name, *res.Map.Text)
		assert.Equal(t, res.Map.Tries, res.Map.Votes, "a name the list does not have is taken only when every try gives it")
		require.NotNil(t, res.Map.Box)
		require.NotNil(t, res.Map.Line)
		assert.GreaterOrEqual(t, res.Map.Line.Y, res.Map.Box.Y+res.Map.Box.H/2, "the name is the lower line of the box")

		require.NotNil(t, res.Job)
		require.NotNil(t, res.Job.Text, res.Job.Why)
		assert.Equal(t, "Bandit", *res.Job.Text)
	}
}
