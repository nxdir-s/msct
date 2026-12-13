package domain

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// Where the recorded answers are, from this package: what the readers
// must return on every real fixture, and the scenes drawn for them with
// what each shows (both written by tools/parity).
const (
	readersGolden  string = "../../../testdata/golden/readers.json"
	percentOnlyDir string = "../../../testdata/synth/percent_only/"
)

// answerLayout is a Layout as the recorded answer has it.
type answerLayout struct {
	GH  float64 `json:"gh"`
	CY  float64 `json:"cy"`
	Box []int   `json:"box"`
	Exp [][]any `json:"exp"`
	Pct [][]any `json:"pct"`
}

// answerRead is what the recorded digit reader read from a layout.
type answerRead struct {
	Exp *int64 `json:"exp"`
	Pct string `json:"pct"`
}

// answerFinder is one finder's recorded answer on one picture: where it
// found the line and what the digit reader made of it there.
type answerFinder struct {
	Layout *answerLayout `json:"layout"`
	Read   *answerRead   `json:"read"`
	Scores *struct {
		Digits string  `json:"digits"`
		Line   float64 `json:"line"`
		Scale  float64 `json:"scale"`
	} `json:"scores"`
}

// answerExp is the three ways of finding the line on one picture, answered.
type answerExp struct {
	Colour        answerFinder `json:"colour"`
	Shape         answerFinder `json:"shape"`
	ShapeFiltered answerFinder `json:"shape_filtered"`
}

// answerFrame is one picture of testdata/frames in readers.json.
type answerFrame struct {
	Size  []int     `json:"size"`
	Exp   answerExp `json:"exp"`
	Badge *struct {
		X0     float64   `json:"x0"`
		CY     float64   `json:"cy"`
		GH     float64   `json:"gh"`
		Scales []float64 `json:"scales"`
		Level  *int      `json:"level"`
		Why    string    `json:"why"`
	} `json:"badge"`
}

// answerReaders is testdata/golden/readers.json.
type answerReaders struct {
	Commit string                 `json:"commit"`
	Frames map[string]answerFrame `json:"frames"`
}

func loadAnswerReaders(t testing.TB) answerReaders {
	t.Helper()

	data, err := os.ReadFile(readersGolden)
	require.NoError(t, err)

	var out answerReaders
	require.NoError(t, json.Unmarshal(data, &out))
	require.NotEmpty(t, out.Frames)

	return out
}

// sameLayout holds a Go layout against the recorded one: found or not, and
// when found the same box, line, digit height and cells.
func sameLayout(t *testing.T, name string, want *answerLayout, got valobj.Layout, found bool) bool {
	t.Helper()

	if want == nil {
		return assert.False(t, found, "%s: the recorded answer finds no line here", name)
	}

	if !assert.True(t, found, "%s: the recorded answer finds the line here", name) {
		return false
	}

	ok := assert.InDelta(t, want.GH, got.GlyphHeight, 1e-9, "%s: digit height", name)
	ok = assert.InDelta(t, want.CY, got.CenterY, 1e-9, "%s: centre line", name) && ok
	// The recorded box is its two corners.
	ok = assert.Equal(t, want.Box, []int{got.Box.X, got.Box.Y, got.Box.X + got.Box.W, got.Box.Y + got.Box.H}, "%s: box", name) && ok
	ok = assert.Equal(t, len(want.Exp) == 0, got.PercentOnly, "%s: percentage only", name) && ok
	ok = sameCells(t, name+" number", want.Exp, got.Exp) && ok

	return sameCells(t, name+" percentage", want.Pct, got.Pct) && ok
}

func sameCells(t *testing.T, name string, want [][]any, got []valobj.Cell) bool {
	t.Helper()

	if !assert.Len(t, got, len(want), name) {
		return false
	}

	ok := true

	for i := range want {
		ok = assert.InDelta(t, want[i][0].(float64), got[i].CenterX, 1e-3, "%s cell %d centre", name, i) && ok
		ok = assert.InDelta(t, want[i][1].(float64), got[i].Width, 1e-3, "%s cell %d width", name, i) && ok
		ok = assert.Equal(t, want[i][2].(string) == "wide", got[i].Wide, "%s cell %d kind", name, i) && ok
	}

	return ok
}

// sameRead holds a Go reading against what the recorded digit reader read
// from the same layout.
func sameRead(t *testing.T, name string, want *answerRead, got valobj.ExpReading, ok bool) bool {
	t.Helper()

	if want == nil {
		return assert.False(t, ok, "%s: the recorded answer reads nothing here", name)
	}

	if !assert.True(t, ok, "%s: the recorded answer reads %v [%s%%] here", name, want.Exp, want.Pct) {
		return false
	}

	same := assert.Equal(t, want.Pct, strconv.FormatFloat(got.Percent, 'f', 2, 64), "%s: percentage", name)

	if want.Exp == nil {
		return assert.True(t, got.PercentOnly, "%s: a bar without a number", name) && same
	}

	return assert.Equal(t, *want.Exp, got.Exp, "%s: number", name) && same
}

// The exit criterion: readers.json agrees with the Go readers on every real
// fixture. For each picture of testdata/frames the colour finder, the shape
// finder and the shape finder told the filter is on find what the recorded
// answers say they find, and the digit reader reads from each layout what
// the recorded answers read.
func TestReadersAgreeWithTheAnswersOnEveryRealFixture(t *testing.T) {
	t.Parallel()

	answers := loadAnswerReaders(t)
	reader := testReader(t)
	names, agreed := 0, 0

	for name := range answers.Frames {
		want := answers.Frames[name]
		frame := loadFrame(t, filepath.Join(framesDir, name))
		names++

		require.Equal(t, want.Size, []int{frame.Width, frame.Height}, name)

		ok := true

		lay, found := reader.Find(frame, valobj.Rect{})
		ok = sameLayout(t, name+" colour", want.Exp.Colour.Layout, lay, found) && ok

		if found {
			got, read := reader.Read(frame, lay)
			ok = sameRead(t, name+" colour", want.Exp.Colour.Read, got, read) && ok
		}

		lay, found = reader.FindShape(frame, valobj.Rect{}, false)
		ok = sameLayout(t, name+" shape", want.Exp.Shape.Layout, lay, found) && ok

		if found {
			got, read := reader.Read(frame, lay)
			ok = sameRead(t, name+" shape", want.Exp.Shape.Read, got, read) && ok
		}

		lay, found = reader.FindShape(frame, valobj.Rect{}, true)
		ok = sameLayout(t, name+" shape, filter on", want.Exp.ShapeFiltered.Layout, lay, found) && ok

		if found {
			got, read := reader.Read(frame, lay)
			ok = sameRead(t, name+" shape, filter on", want.Exp.ShapeFiltered.Read, got, read) && ok
		}

		if ok {
			agreed++
		}
	}

	t.Logf("%d real fixtures: the three finders and the digit reader agree with the recorded answers (%s) on %d", names, answers.Commit[:8], agreed)
	assert.Equal(t, 21, names)
	assert.Equal(t, names, agreed)
}

// The real filtered bar "EXP. 14,503 [6.03%]" has a 6 right after the '[',
// one pixel closer once the picture is sharpened. The Default look does not
// find it; the filtered look does, and it reads.
func TestShapeFinderReadsTheRealFilteredBar(t *testing.T) {
	reader := testReader(t)
	frame := loadFrame(t, framesDir+"filtered_exp-1920x1080.png")

	_, found := reader.FindShape(frame, valobj.Rect{}, false)
	assert.False(t, found, "the Default look misses the sharpened bar")

	lay, found := reader.FindShape(frame, valobj.Rect{}, true)
	require.True(t, found)

	got, ok := reader.Read(frame, lay)
	require.True(t, ok)
	assert.Equal(t, int64(14503), got.Exp)
	assert.InDelta(t, 6.03, got.Percent, 1e-9)
	assert.False(t, got.PercentOnly)

	t.Logf("filtered_exp-1920x1080.png  %d [%.2f%%] scale %.4f line %.3f digit %.3f label %.3f blur %.1f",
		got.Exp, got.Percent, got.Scale, got.Score, got.DigitScore, got.LabelScore, got.Blur)
}

// answerScene is one drawn picture, with what the finders and the digit
// reader answered on it.
type answerScene struct {
	File   string      `json:"file"`
	Kind   string      `json:"kind"`
	From   string      `json:"from"`
	Expect *answerRead `json:"expect"`
	Answer answerExp   `json:"answer"`
}

func loadAnswerScenes(t testing.TB, dir string) []answerScene {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(dir, "scenes.json"))
	require.NoError(t, err)

	var doc struct {
		Scenes []answerScene `json:"scenes"`
	}
	require.NoError(t, json.Unmarshal(data, &doc))
	require.NotEmpty(t, doc.Scenes)

	return doc.Scenes
}

// The drawn scenes for the shape finder: the real bars with the number cut
// out, relabelled HP and MP, in grey, tinted, with brackets of another
// colour or as white as a digit, and with the EXP block wiped out. On each
// the two finders find what the recorded answers find, and what is read is
// what the scene shows: the percentage alone on a bar without its number,
// the whole line on a recoloured one, nothing where the bar is not the EXP
// bar.
func TestShapeFinderOnTheRecordedScenes(t *testing.T) {
	t.Parallel()

	scenes := loadAnswerScenes(t, percentOnlyDir)
	reader := testReader(t)
	kinds := map[string]*tally{}
	percentOnly := 0

	for i := range scenes {
		scene := scenes[i]
		frame := loadFrame(t, percentOnlyDir+scene.File)

		lay, found := reader.Find(frame, valobj.Rect{})
		sameLayout(t, scene.File+" colour", scene.Answer.Colour.Layout, lay, found)

		lay, found = reader.FindShape(frame, valobj.Rect{}, false)
		sameLayout(t, scene.File+" shape", scene.Answer.Shape.Layout, lay, found)

		got := answer{}

		if found {
			reading, ok := reader.Read(frame, lay)
			sameRead(t, scene.File+" shape", scene.Answer.Shape.Read, reading, ok)

			if ok {
				got = answer{ok: true, exp: reading.Exp, pct: reading.Percent, percentOnly: reading.PercentOnly}
			}
		}

		truth := answer{}

		if scene.Expect != nil {
			pct, err := strconv.ParseFloat(scene.Expect.Pct, 64)
			require.NoError(t, err)

			truth = answer{ok: true, pct: pct, percentOnly: scene.Expect.Exp == nil}
			if scene.Expect.Exp != nil {
				truth.exp = *scene.Expect.Exp
			}
		}

		if kinds[scene.Kind] == nil {
			kinds[scene.Kind] = &tally{}
		}

		// A scene that shows no EXP bar must give no answer; one that
		// shows one is counted right, declined or wrong.
		if !truth.ok {
			assert.False(t, got.ok, "%s is not the EXP bar", scene.File)
			kinds[scene.Kind].declined++

			continue
		}

		kinds[scene.Kind].add(scene.File, got, truth)

		if scene.Kind == "percent_only" && got == truth {
			percentOnly++
		}
	}

	for kind, c := range kinds {
		t.Logf("%-13s %2d read right, %2d declined, %d wrong", kind, c.read, c.declined, len(c.wrong))
		assert.Empty(t, c.wrong, kind)
	}

	// Every bar without its number reads as its percentage alone, and
	// every recoloured bar reads whole.
	assert.Equal(t, 6, percentOnly)

	recoloured := []string{"grey", "tinted", "hue", "pale"}

	for i := range recoloured {
		assert.Equal(t, 6, kinds[recoloured[i]].read, recoloured[i])
	}
}

// The remembered spot and the expected spots are searched as boxes of the
// frame, and what is found there is in frame pixels: the remembered spot
// finds the same bar.
func TestShapeFinderSearchesABoxAndAnswersInFramePixels(t *testing.T) {
	reader := testReader(t)
	bar := loadFrame(t, framesDir+"exp_win-1920x1080.png")
	frame := gameFrame(t, 1920, 1080, "", 0, 0)
	paste(frame, bar, 900, 1030)

	wholeLay, found := reader.FindShape(frame, valobj.Rect{}, false)
	require.True(t, found)

	hint := valobj.Rect{X: wholeLay.Box.X - 30, Y: int(wholeLay.CenterY - 3*wholeLay.GlyphHeight), W: wholeLay.Box.W + 60, H: int(6 * wholeLay.GlyphHeight)}
	lay, found := reader.FindShape(frame, hint, false)
	require.True(t, found)
	assert.Equal(t, wholeLay.Box, lay.Box)
	assert.InDelta(t, wholeLay.CenterY, lay.CenterY, 1e-9)

	got, ok := reader.Read(frame, lay)
	require.True(t, ok)
	assert.Equal(t, int64(68601), got.Exp)

	_, found = reader.FindShape(frame, valobj.Rect{X: 0, Y: 0, W: 40, H: 40}, false)
	assert.False(t, found, "a wrong spot holds no bar")

	_, found = reader.FindShape(frame, valobj.Rect{X: 900, Y: 1030, W: 8, H: 300}, false)
	assert.False(t, found, "a box no wider than 8 pixels is not searched")

	_, found = reader.FindShape(nil, valobj.Rect{}, false)
	assert.False(t, found)
}

// A blank picture and noise hold no bar.
func TestShapeFinderFindsNothingWhereThereIsNoLine(t *testing.T) {
	reader := testReader(t)
	blank := gameFrame(t, 1000, 200, "", 0, 0)

	_, found := reader.FindShape(blank, valobj.Rect{}, false)
	assert.False(t, found)

	_, found = reader.FindShape(grain(blank, 80, 3), valobj.Rect{}, false)
	assert.False(t, found)
}

// The expected spots: at 2560 x 1440 one box per UI scale the game might
// use (Default 1.875, Ideal 2, Ideal 1), each around where the first digit
// is drawn.
func TestExpReaderSpots(t *testing.T) {
	reader := testReader(t)
	layout := NewUILayout(DefaultRules())
	font := testFont(t)

	spots := reader.Spots(2560, 1440)
	scales := layout.Candidates(1440)
	require.Len(t, spots, 3)
	require.Len(t, scales, 3)

	for i := range spots {
		at := layout.ToWindow(valobj.PointF{X: font.OriginX, Y: font.OriginY}, 2560, 1440, scales[i].Scale)

		assert.Less(t, float64(spots[i].X), at.X)
		assert.Greater(t, float64(spots[i].X+spots[i].W), at.X)
		assert.Less(t, float64(spots[i].Y), at.Y)
		assert.Greater(t, float64(spots[i].Y+spots[i].H), at.Y)
		assert.Equal(t, int(at.X+150*scales[i].Scale)-int(at.X-70*scales[i].Scale), spots[i].W)
	}

	// The first digit at 1440p, where it was measured.
	first := layout.ToWindow(valobj.PointF{X: font.OriginX, Y: font.OriginY}, 2560, 1440, 1.875)
	assert.Less(t, math.Abs(first.X-1403.65), 0.3)
	assert.Less(t, math.Abs(first.Y-1387.5), 0.3)
	assert.LessOrEqual(t, spots[2].Y+spots[2].H, 1441)

	assert.Empty(t, reader.Spots(0, 0))
}
