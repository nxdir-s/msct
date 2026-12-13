package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/tools/internal/frames"
)

const fixtures string = "../../testdata/frames/"

func TestParseTakesFlagsAnywhere(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want options
	}{
		{"files only", []string{"a.png", "b.png"}, options{files: []string{"a.png", "b.png"}, runs: 1}},
		{"flags after the files", []string{"a.png", "-debug", "out.png"}, options{files: []string{"a.png"}, debug: "out.png", runs: 1}},
		{"flags before the files", []string{"-inset-top", "56", "a.png"}, options{files: []string{"a.png"}, insetTop: 56, runs: 1}},
		{"flags between the files", []string{"a.png", "-inset-top=56", "b.png", "-runs", "5", "c.png", "-debug=d.png"},
			options{files: []string{"a.png", "b.png", "c.png"}, debug: "d.png", insetTop: 56, runs: 5}},
		{"the filter taken for on", []string{"-filtered", "a.png"}, options{files: []string{"a.png"}, runs: 1, filtered: true}},
		{"the bands cut off", []string{"a.png", "-bands"}, options{files: []string{"a.png"}, runs: 1, bands: true}},
	}

	for i := range cases {
		got, err := parse(cases[i].args)
		require.NoError(t, err, cases[i].name)
		assert.Equal(t, cases[i].want, got, cases[i].name)
	}
}

func TestParseRefusesABadCommandLine(t *testing.T) {
	bad := [][]string{
		{},
		{"-debug", "out.png"},
		{"a.png", "-inset-top", "-1"},
		{"a.png", "-runs", "0"},
		{"a.png", "-inset-top", "many"},
		{"a.png", "-no-such-flag"},
	}

	for i := range bad {
		var usage *ErrUsage

		_, err := parse(bad[i])
		require.ErrorAs(t, err, &usage, "%v", bad[i])
		assert.Contains(t, err.Error(), "usage: readframe FILE...")
	}
}

func TestLookReadsABarePictureOfTheBar(t *testing.T) {
	t.Parallel()

	rd, err := wire()
	require.NoError(t, err)

	// The recorded answer for this frame is 68,601 [71.68%].
	res := look(rd, options{runs: 2}, fixtures+"exp_win-1920x1080.png")

	assert.Empty(t, res.Error)
	assert.Equal(t, 212, res.Width)
	assert.Equal(t, 44, res.Height)
	assert.True(t, res.Found)
	assert.Equal(t, "whole", res.Search, "the bar fills the picture, so the bottom strip misses it")
	require.NotNil(t, res.Layout)
	assert.Equal(t, 5, res.Layout.ExpCells)
	assert.Equal(t, 5, res.Layout.PctCells)
	assert.InDelta(t, 11.0, res.Layout.GlyphHeight, 0)

	assert.True(t, res.Read)
	require.NotNil(t, res.Exp)
	require.NotNil(t, res.Pct)
	assert.Equal(t, int64(68601), *res.Exp)
	assert.Equal(t, "71.68", *res.Pct)
	assert.False(t, res.PercentOnly)
	assert.Equal(t, []int{30}, res.Levels)
	require.NotNil(t, res.FitsTable)
	assert.True(t, *res.FitsTable)
	assert.Equal(t, "686017168", res.Digits)

	require.NotNil(t, res.Scores)
	assert.GreaterOrEqual(t, res.Scores.Line, 0.85)
	require.NotNil(t, res.Blur)
	assert.InDelta(t, 0.0, *res.Blur, 0)
	require.NotNil(t, res.Scale)
	assert.InDelta(t, 1080.0/768, *res.Scale, 0.01)
	assert.Equal(t, 2, res.Milliseconds.Runs)

	// The line it prints is one JSON object with these names.
	line, err := json.Marshal(res)
	require.NoError(t, err)

	var back map[string]any

	require.NoError(t, json.Unmarshal(line, &back))
	assert.InDelta(t, 68601.0, back["exp"], 0)
	assert.Equal(t, "71.68", back["pct"])
	assert.Contains(t, back, "fitted_scale")
	assert.Contains(t, back, "ms")
	assert.NotContains(t, back, "error")
}

func TestLookCutsTheTitleBarOffAWholeWindow(t *testing.T) {
	t.Parallel()

	rd, err := wire()
	require.NoError(t, err)

	bar, err := frames.LoadPNG(fixtures + "exp_win-1024x768.png")
	require.NoError(t, err)

	// A whole window: 30 rows of title bar that carry a bar of their own
	// (which must not be read), then a dark 1024 x 768 client area with
	// the EXP bar at its bottom.
	const inset = 30

	window := pixel.NewFrame(1024, 768+inset)

	for i := 0; i < len(window.Pix); i += 4 {
		window.Pix[i], window.Pix[i+1], window.Pix[i+2], window.Pix[i+3] = 40, 40, 40, 0xff
	}

	paste(window, bar, 100, 1)
	paste(window, bar, 520, inset+768-bar.Height)

	path := filepath.Join(t.TempDir(), "window.png")
	require.NoError(t, frames.SavePNG(path, window))

	debug := filepath.Join(t.TempDir(), "debug.png")
	res := look(rd, options{insetTop: inset, runs: 1, debug: debug, files: []string{path}}, path)

	assert.Empty(t, res.Error)
	assert.Equal(t, 1024, res.Width)
	assert.Equal(t, 768, res.Height, "the client area, without the title bar")
	assert.Equal(t, inset, res.InsetTop)
	assert.InDelta(t, 1.0, res.UIScale, 0)
	assert.Equal(t, "strip", res.Search)
	require.True(t, res.Read)
	assert.Equal(t, int64(68601), *res.Exp)
	assert.Equal(t, "71.68", *res.Pct)

	// The layout is in client-area pixels: the bar's rows are the last 28.
	require.NotNil(t, res.Layout)
	assert.Greater(t, res.Layout.Box.Y, 768-bar.Height-1)
	assert.Greater(t, res.Layout.Box.X, 520)

	// The debug picture is the line, enlarged four times (digits 7 tall).
	assert.Equal(t, debug, res.Debug)

	shown, err := frames.LoadPNG(debug)
	require.NoError(t, err)
	assert.Equal(t, 0, shown.Width%4)
	assert.Greater(t, shown.Width, 4*res.Layout.Box.W)
	assert.Less(t, shown.Height, 4*bar.Height+1)

	// Without the inset the picture is 30 rows taller, and still reads:
	// the strip is the bottom of whatever it is given.
	res = look(rd, options{runs: 1}, path)
	assert.Equal(t, 768+inset, res.Height)
	assert.True(t, res.Read)

	// An inset that leaves nothing is an error, not a panic.
	res = look(rd, options{insetTop: 5000, runs: 1}, path)
	assert.Contains(t, res.Error, "-inset-top 5000")
	assert.False(t, res.Found)
}

func TestLookSaysWhatItDidNotFindOrRead(t *testing.T) {
	t.Parallel()

	rd, err := wire()
	require.NoError(t, err)

	// A picture with no EXP line: a row of the party list.
	res := look(rd, options{runs: 1}, fixtures+"party_row_gh7_0.png")
	assert.Empty(t, res.Error)
	assert.False(t, res.Found)
	assert.False(t, res.Read)
	assert.Empty(t, res.Search)
	assert.Nil(t, res.Layout)
	assert.Nil(t, res.Exp)
	assert.Nil(t, res.Pct)
	assert.Nil(t, res.Scores)

	line, err := json.Marshal(res)
	require.NoError(t, err)
	assert.Contains(t, string(line), `"found":false`)
	assert.Contains(t, string(line), `"exp":null`)

	// A file that is not there.
	res = look(rd, options{runs: 1}, filepath.Join(t.TempDir(), "none.png"))
	assert.Contains(t, res.Error, "none.png")
	assert.False(t, res.Found)
}

// The mesos object says what the mesos reader made of the picture: the
// committed inventory frames give the recorded answers in testdata
// (testdata/golden/readers.json).
func TestLookReadsTheMesos(t *testing.T) {
	t.Parallel()

	rd, err := wire()
	require.NoError(t, err)

	res := look(rd, options{runs: 1}, fixtures+"inventory_gh7.png")
	require.NotNil(t, res.Mesos)
	assert.Equal(t, "ok", res.Mesos.Status)
	require.NotNil(t, res.Mesos.Value)
	assert.Equal(t, int64(18047), *res.Mesos.Value)
	assert.Empty(t, res.Mesos.Window)
	require.Len(t, res.Mesos.Boxes, 1)
	assert.Equal(t, rectOut{22, 140, 143, 14}, res.Mesos.Boxes[0].Box)
	require.NotNil(t, res.Mesos.Scores)
	assert.InDelta(t, 1.0, res.Mesos.Scores.Scale, 1e-9)
	assert.InDelta(t, 4.0, res.Mesos.Scores.Comma, 1e-9)
	assert.Zero(t, res.Mesos.Scores.Repeat)

	line, err := json.Marshal(res)
	require.NoError(t, err)
	assert.Contains(t, string(line), `"mesos":{"value":18047,"status":"ok","scales":[1`)

	// A picture with no mesos box.
	res = look(rd, options{runs: 1}, fixtures+"party_row_gh7_0.png")
	require.NotNil(t, res.Mesos)
	assert.Equal(t, "not found", res.Mesos.Status)
	assert.Nil(t, res.Mesos.Value)
	assert.Nil(t, res.Mesos.Scores)
	assert.Empty(t, res.Mesos.Boxes)

	line, err = json.Marshal(res)
	require.NoError(t, err)
	assert.Contains(t, string(line), `"mesos":{"value":null,"status":"not found",`)
}

// -bands cuts the black bands a full-screen game leaves above and below
// its picture, as the program does, and says how many rows went.
func TestLookCutsTheBandsOfAFullScreenGame(t *testing.T) {
	t.Parallel()

	rd, err := wire()
	require.NoError(t, err)

	bar, err := frames.LoadPNG(fixtures + "exp_win-1024x768.png")
	require.NoError(t, err)

	// A 1024 x 700 game picture in a 1024 x 740 capture, which holds no
	// known resolution: 20 black rows above it and 20 below.
	const band = 20

	shot := pixel.NewFrame(1024, 700+2*band)

	for y := range shot.Height {
		for x := range shot.Width {
			i := y*shot.Stride + x*4
			shot.Pix[i+3] = 0xff

			if y >= band && y < band+700 {
				shot.Pix[i], shot.Pix[i+1], shot.Pix[i+2] = 40, 40, 40
			}
		}
	}

	paste(shot, bar, 520, band+700-bar.Height)

	path := filepath.Join(t.TempDir(), "fullscreen.png")
	require.NoError(t, frames.SavePNG(path, shot))

	res := look(rd, options{runs: 1, bands: true}, path)
	assert.Empty(t, res.Error)
	require.NotNil(t, res.Bands)
	assert.Equal(t, [2]int{band, band}, *res.Bands)
	assert.Equal(t, 1024, res.Width)
	assert.Equal(t, 700, res.Height)
	require.True(t, res.Read)
	assert.Equal(t, int64(68601), *res.Exp)

	// Without the flag nothing is cut and nothing is said about bands.
	res = look(rd, options{runs: 1}, path)
	assert.Nil(t, res.Bands)
	assert.Equal(t, 700+2*band, res.Height)
}

// Frames harvested from the owner's game with tools/capture, and what a
// person read off each (frames/labels.json, written before the reader was
// run on them). They show names, so they are not in the repository: without
// them the test is skipped. With them, every frame must read to its label
// from the game's own pixels: no extra smoothing, line score 0.85 or more.
func TestHarvestedFramesReadToTheirLabels(t *testing.T) {
	t.Parallel()

	// The captures are of the whole window; its title bar is 56 rows.
	const (
		folder string = "../../frames/"
		inset  int    = 56
	)

	data, err := os.ReadFile(folder + "labels.json")
	if err != nil {
		t.Skip("no harvested frames here: " + err.Error())
	}

	var labels map[string]struct {
		Exp int64  `json:"exp"`
		Pct string `json:"pct"`
	}

	require.NoError(t, json.Unmarshal(data, &labels))

	names := make([]string, 0, len(labels))
	for name := range labels {
		names = append(names, name)
	}

	sort.Strings(names)

	// A look at one capture (decoding it, the EXP line, the mesos search)
	// takes seconds under the race detector, so four readers share the
	// captures out. A reader keeps working memory and belongs to one
	// goroutine; each has its own.
	const readers = 4

	results := make([]result, len(names))

	var all sync.WaitGroup

	for k := range readers {
		rd, err := wire()
		require.NoError(t, err)

		all.Add(1)

		go func() {
			defer all.Done()

			for i := k; i < len(names); i += readers {
				results[i] = look(rd, options{insetTop: inset, runs: 1}, folder+names[i])
			}
		}()
	}

	all.Wait()

	values := make(map[int64]int)

	for i := range names {
		name, want, res := names[i], labels[names[i]], results[i]

		require.Empty(t, res.Error, name)
		require.True(t, res.Read, "%s: not read", name)
		require.NotNil(t, res.Exp, name)
		assert.Equal(t, want.Exp, *res.Exp, name)
		assert.Equal(t, want.Pct, *res.Pct, name)
		assert.Equal(t, "strip", res.Search, name)
		assert.InDelta(t, 0.0, *res.Blur, 0, "%s: read only with extra smoothing", name)
		assert.GreaterOrEqual(t, res.Scores.Line, 0.85, name)

		values[want.Exp]++
	}

	t.Logf("%d harvested frames read to their labels, %d different EXP values among them", len(labels), len(values))
}

func TestDebugPath(t *testing.T) {
	assert.Equal(t, "out.png", debugPath("out.png", "frames/a.png", false))
	assert.Equal(t, "out-a.png", debugPath("out.png", "frames/a.png", true))
	assert.Equal(t, "dir/out-frame-1.png", debugPath("dir/out.png", "/x/frame-1.png", true))
	assert.Equal(t, "out-a", debugPath("out", "a.png", true))
}

func TestMedianAndRounding(t *testing.T) {
	assert.Zero(t, median(nil))
	assert.InDelta(t, 3.0, median([]float64{3}), 0)
	assert.InDelta(t, 2.0, median([]float64{9, 1, 2}), 0)
	assert.InDelta(t, 2.5, median([]float64{4, 1, 2, 3}), 0)

	assert.InDelta(t, 0.426, round3(0.42599999999999993), 0)
	assert.InDelta(t, 0.957, round3(0.9571), 0)
}

func TestDebugPictureStaysInsideThePicture(t *testing.T) {
	frame := pixel.NewFrame(40, 20)

	// A layout that reaches outside the frame, and a fit far off it: the
	// boxes are clipped, nothing panics.
	lay := valobj.Layout{
		GlyphHeight: 7,
		CenterY:     10,
		Exp:         []valobj.Cell{{CenterX: -50, Width: 5}, {CenterX: 12, Width: 5}},
		Pct:         []valobj.Cell{{CenterX: 500, Width: 5}},
		Box:         valobj.Rect{X: 5, Y: 3, W: 300, H: 14},
	}

	out := debugPicture(frame, lay, valobj.ExpReading{Scale: 1, OriginX: -1e6, OriginY: 1e6})
	assert.Equal(t, 40*4, out.Width)
	assert.Positive(t, out.Height)

	// No layout at all still gives a picture of something.
	out = debugPicture(frame, valobj.Layout{}, valobj.ExpReading{})
	assert.NotNil(t, out)
}

// paste copies src into dst with its top left corner at (x0, y0).
func paste(dst, src *valobj.Frame, x0, y0 int) {
	for y := range src.Height {
		copy(dst.Pix[(y0+y)*dst.Stride+x0*4:(y0+y)*dst.Stride+(x0+src.Width)*4], src.Pix[y*src.Stride:y*src.Stride+src.Width*4])
	}
}

// The parts Phase 5 added: which finder found the line, what the filter
// probe says, and the level off the badge.
func TestLookSaysWhichFinderAndWhatTheStatusBarShows(t *testing.T) {
	t.Parallel()

	rd, err := wire()
	require.NoError(t, err)

	// A bar read by its colours. The picture is only the bar: no status
	// bar to probe, no badge left of the line.
	res := look(rd, options{runs: 1}, fixtures+"exp_win-1024x768.png")

	require.True(t, res.Read)
	assert.Equal(t, "colour", res.Finder)
	require.NotNil(t, res.Filter)
	assert.Equal(t, "no effect", res.Filter.State, "28 rows tall: the interface is taken for 1:1")
	assert.Nil(t, res.Filter.Match)
	require.NotNil(t, res.Level)
	assert.Nil(t, res.Level.Level)
	assert.Equal(t, "no complete level badge in sight", res.Level.Why)
	assert.False(t, res.Level.NameRow)

	// The filtered bar reads to the recorded answer, 14,503 [6.03%], and
	// the same with the filter taken for on.
	for i := range 2 {
		filtered := i == 1

		res = look(rd, options{runs: 1, filtered: filtered}, fixtures+"filtered_exp-1920x1080.png")

		require.True(t, res.Read)
		require.NotNil(t, res.Exp)
		assert.Equal(t, int64(14503), *res.Exp)
		assert.Equal(t, "6.03", *res.Pct)
		assert.Equal(t, "colour", res.Finder)
		assert.Equal(t, filtered, res.Filter.Forced)
		assert.Equal(t, filtered, res.Filter.State == "on")
	}

	// A bar whose colours are gone (a grey copy of a real bar): the colour finder sees no line, the shape finder reads it.
	res = look(rd, options{runs: 1}, "../../testdata/synth/percent_only/grey_win-1024x768.png")

	require.True(t, res.Read)
	assert.Equal(t, "shape", res.Finder)
	assert.Equal(t, "shape whole", res.Search, "the bar fills the picture")
	require.NotNil(t, res.Exp)
	assert.Equal(t, int64(68601), *res.Exp)
	assert.Equal(t, "71.68", *res.Pct)
	require.NotNil(t, res.Layout)
	assert.Equal(t, 5, res.Layout.ExpCells)

	// A picture with no line has no place to look for the badge either.
	res = look(rd, options{runs: 1}, fixtures+"party_row_gh7_0.png")

	assert.False(t, res.Found)
	assert.Empty(t, res.Finder)
	assert.Nil(t, res.Level)
	require.NotNil(t, res.Filter)

	// A status bar with its Lv 58 badge and a bar that shows only its
	// percentage: the level is read off the badge.
	const badge string = "../../testdata/synth/badge/badge_gh07_lv058.png"

	status, err := frames.LoadPNG(badge)
	require.NoError(t, err)

	bar, err := frames.LoadPNG("../../testdata/synth/exp/bar_1.0000_block_06.png")
	require.NoError(t, err)

	window := pixel.NewFrame(1024, 768)

	for i := 0; i < len(window.Pix); i += 4 {
		window.Pix[i], window.Pix[i+1], window.Pix[i+2], window.Pix[i+3] = 30, 30, 30, 0xff
	}

	// The scene's EXP number would start at (420, 28); msct's bar has its
	// "[" at (40, 13.5). 49 of the scene's 63 rows fit above the bottom.
	cut, ok := pixel.View(status, valobj.Rect{X: 0, Y: 0, W: status.Width, H: 49})
	require.True(t, ok)

	paste(window, pixel.Copy(cut), 538+40-420, 730+14-28)
	paste(window, bar, 538, 730)

	path := filepath.Join(t.TempDir(), "status.png")
	require.NoError(t, frames.SavePNG(path, window))

	res = look(rd, options{runs: 1}, path)

	require.True(t, res.Read)
	assert.True(t, res.PercentOnly)
	assert.Nil(t, res.Exp)
	assert.Equal(t, "36.62", *res.Pct)
	assert.Contains(t, []string{"colour", "shape"}, res.Finder)
	require.NotNil(t, res.Level)
	require.NotNil(t, res.Level.Level, res.Level.Why)
	assert.Equal(t, 58, *res.Level.Level)
	assert.Empty(t, res.Level.Why)

	line, err := json.Marshal(res)
	require.NoError(t, err)
	assert.Contains(t, string(line), `"finder":"`)
	assert.Contains(t, string(line), `"level":{"level":58,"name_row":false}`)
	assert.Contains(t, string(line), `"filter":{"state":"no effect"`)
}

// Without -vision no text is read: the map's info box and the lines are
// still found, and the objects say why they hold no text.
func TestLookFindsTheMapBoxAndTheClassWithoutReadingThem(t *testing.T) {
	rd, err := wire()
	require.NoError(t, err)

	dir := t.TempDir()
	res := look(rd, options{runs: 1, insetTop: 28, textDebug: dir}, "../../testdata/replay/maps-1x/frame-20260101-120000.000.png")

	require.Empty(t, res.Error)
	require.NotNil(t, res.Map)
	assert.Nil(t, res.Map.Text)
	assert.Equal(t, whyTextOff, res.Map.Why)
	assert.Equal(t, &rectOut{10, 12, 170, 40}, res.Map.Box, "the info box as replay_scenes.py drew it")
	require.NotNil(t, res.Map.Line)
	assert.GreaterOrEqual(t, res.Map.Line.Y, res.Map.Box.Y+res.Map.Box.H/2, "the name is the lower line")
	assert.Zero(t, res.Map.Tries)

	require.NotNil(t, res.Job)
	assert.Nil(t, res.Job.Text)
	assert.Equal(t, whyTextOff, res.Job.Why)
	require.NotNil(t, res.Job.Line)
	assert.Less(t, res.Job.Line.X+res.Job.Line.W, res.Layout.Box.X, "the class stands left of the EXP number")

	// The two parts that would be shown to the recognizer are written,
	// each as large as its box.
	box, err := frames.LoadPNG(filepath.Join(dir, "frame-20260101-120000.000"+mapPicture))
	require.NoError(t, err)
	assert.Equal(t, []int{170, 40}, []int{box.Width, box.Height})
	assert.Equal(t, filepath.Join(dir, "frame-20260101-120000.000"+mapPicture), res.Map.Debug)

	word, err := frames.LoadPNG(filepath.Join(dir, "frame-20260101-120000.000"+jobPicture))
	require.NoError(t, err)
	assert.Equal(t, []int{res.Job.Line.W, res.Job.Line.H}, []int{word.Width, word.Height})

	// A picture without an EXP line has nothing to measure the interface
	// by: neither is looked for.
	res = look(rd, options{runs: 1}, fixtures+"status_gh7.png")
	require.NotNil(t, res.Map)
	assert.Equal(t, whyNoLine, res.Map.Why)
	assert.Equal(t, whyNoLine, res.Job.Why)
}
