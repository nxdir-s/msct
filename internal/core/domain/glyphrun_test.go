package domain

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// Where the glyph run tests' files are, from this package.
const (
	glyphScenesDir string = "../../../testdata/synth/glyphs/"
	countFontPath  string = "../../../assets/fonts_v2/potion_count.json"
)

// glyphScene is one entry of testdata/synth/glyphs/scenes.json: a potion
// slot drawn by tools/parity, and the recorded answer of a run read at the
// place a count is read from.
type glyphScene struct {
	File     string  `json:"file"`
	Kind     string  `json:"kind"`
	Scale    float64 `json:"scale"`
	Rect     []int   `json:"rect"`
	Filtered bool    `json:"filtered"`
	Hint     *string `json:"hint"`
	Expect   *string `json:"expect"`

	Answer struct {
		Text   *string   `json:"text"`
		Why    string    `json:"why"`
		Kernel *string   `json:"kernel"`
		At     []float64 `json:"at"`
	} `json:"answer"`
	// CheapLook is what the recorded look at design size suggested:
	// character, x, y and correlation, the best first.
	CheapLook [][]any `json:"cheap_look"`
}

// glyphScenes is testdata/synth/glyphs/scenes.json.
type glyphScenes struct {
	Spread   float64      `json:"spread"`
	MaxChars int          `json:"max_chars"`
	Chars    string       `json:"chars"`
	Scenes   []glyphScene `json:"scenes"`
}

func loadGlyphScenes(t testing.TB) glyphScenes {
	t.Helper()

	data, err := os.ReadFile(glyphScenesDir + "scenes.json")
	require.NoError(t, err)

	var file glyphScenes
	require.NoError(t, json.Unmarshal(data, &file))
	require.NotEmpty(t, file.Scenes)

	return file
}

// testCountFont parses assets/fonts_v2/potion_count.json.
func testCountFont(t testing.TB) *entity.GlyphFont {
	t.Helper()

	data, err := os.ReadFile(countFontPath)
	require.NoError(t, err)

	font, err := entity.ParseGlyphFont(data)
	require.NoError(t, err)

	return font
}

// spotOf is where a count is read in a slot: the font's "keyboard"
// origin, from the slot's bottom left corner.
func spotOf(font *entity.GlyphFont, file glyphScenes, s glyphScene) valobj.GlyphSpot {
	origin := font.Styles["keyboard"].Origin

	return valobj.GlyphSpot{
		Origin:   valobj.PointF{X: float64(s.Rect[0]) + origin[0]*s.Scale, Y: float64(s.Rect[1]+s.Rect[3]) + origin[1]*s.Scale},
		Spread:   file.Spread,
		Scale:    s.Scale,
		MaxChars: file.MaxChars,
		Chars:    file.Chars,
		Filtered: s.Filtered,
	}
}

// Every count drawn in testdata reads to its number, at the
// scales the game draws at, on every plate, smoothed, moved and sharpened;
// what is no count (another font, an empty slot, a cover, noise) gives no
// text; and nothing is ever read wrongly. How often the answer is another
// than the recorded one is counted.
func TestGlyphRunReadsTheRecordedSlots(t *testing.T) {
	t.Parallel()

	file := loadGlyphScenes(t)
	font := testCountFont(t)
	runs := NewGlyphRun(DefaultRules(), font)
	before := map[string]valobj.GlyphRun{}

	var (
		read, declined int
		wrong, differ  []string
		byKind         = map[string]int{}
	)

	for i := range file.Scenes {
		s := file.Scenes[i]
		spot := spotOf(font, file, s)

		if s.Hint != nil {
			hint, ok := before[*s.Hint]
			require.True(t, ok, "%s: its hint %s was not read first", s.File, *s.Hint)

			spot.Hint = &hint
		}

		run := runs.Read(loadFrame(t, glyphScenesDir+s.File), spot)
		before[s.File] = run
		byKind[s.Kind]++

		switch {
		case run.Status != valobj.RunOK:
			declined++

			assert.Empty(t, run.Text, s.File)
		case s.Expect != nil && run.Text == *s.Expect:
			read++
		default:
			wrong = append(wrong, s.File+" read "+run.Text)
		}

		// Against the recorded answer: the text, the reason, how
		// the game scaled it and where the first cell is.
		same := run.Status.String() == s.Answer.Why
		if same && run.Status == valobj.RunOK {
			same = s.Answer.Text != nil && *s.Answer.Text == run.Text &&
				s.Answer.Kernel != nil && (*s.Answer.Kernel == "point") == run.Block &&
				math.Abs(run.Corner.X-s.Answer.At[0]) <= 0.25*s.Scale && math.Abs(run.Corner.Y-s.Answer.At[1]) <= 0.25*s.Scale
		}

		if !same {
			differ = append(differ, s.File+" ("+run.Status.String()+" for "+s.Answer.Why+")")
		}
	}

	t.Logf("%d slots: %d read, %d declined, %d wrong; %d answers differ from the recorded ones: %v", len(file.Scenes), read, declined, len(wrong), len(differ), differ)

	assert.Empty(t, wrong, "a wrong count is the one thing that must never happen")
	assert.Equal(t, 68, len(file.Scenes), "the scene set changed: write the new counts down here")
	assert.Equal(t, 36, byKind["count"])
	assert.Equal(t, 10, byKind["refused"])
	assert.Equal(t, 12, byKind["filtered"])
	assert.Equal(t, 57, read, "every count but the one the recorded answers decline too")
	assert.Empty(t, differ, "every answer was the recorded one when this was written")
}

// The first step by itself: the look at design size picks the recorded
// three characters at the recorded places on every slot. (Its sums come
// from plain loops here and from a Fourier transform in the recording, so
// the places agree to a hundredth of a pixel, not to the last bit.)
func TestGlyphRunFirstLookIsTheRecordedOne(t *testing.T) {
	t.Parallel()

	file := loadGlyphScenes(t)
	font := testCountFont(t)
	runs := NewGlyphRun(DefaultRules(), font)

	for i := range file.Scenes {
		s := file.Scenes[i]

		peaks, ok := runs.firstLook(loadFrame(t, glyphScenesDir+s.File), spotOf(font, file, s), []rune(file.Chars))
		require.True(t, ok, s.File)
		require.Len(t, peaks, len(s.CheapLook), s.File)

		for k := range peaks {
			want := s.CheapLook[k]

			assert.Equal(t, want[0].(string), string(peaks[k].place.ch), "%s: pick %d", s.File, k)
			assert.InDelta(t, want[1].(float64), peaks[k].place.x, 0.01, "%s: pick %d", s.File, k)
			assert.InDelta(t, want[2].(float64), peaks[k].place.y, 0.01, "%s: pick %d", s.File, k)
			assert.InDelta(t, want[3].(float64), peaks[k].value, 0.001, "%s: pick %d", s.File, k)
		}
	}
}

// msct's addition: a slot the game copied block for block at a whole scale
// (the recorded 1x slots enlarged 2x and 3x) reads like the original,
// and says it matched drawn block for block.
func TestGlyphRunReadsSlotsDrawnBlockForBlock(t *testing.T) {
	t.Parallel()

	file := loadGlyphScenes(t)
	font := testCountFont(t)
	runs := NewGlyphRun(DefaultRules(), font)
	seen := 0

	for i := range file.Scenes {
		s := file.Scenes[i]
		if s.Scale != 1.0 {
			continue
		}

		frame := loadFrame(t, glyphScenesDir+s.File)

		for n := 2; n <= 3; n++ {
			big := s
			big.Scale = float64(n)
			big.Rect = []int{s.Rect[0] * n, s.Rect[1] * n, s.Rect[2] * n, s.Rect[3] * n}

			run := runs.Read(blocks(frame, n), spotOf(font, file, big))

			if s.Expect == nil {
				assert.NotEqual(t, valobj.RunOK, run.Status, "%s at %dx read %q", s.File, n, run.Text)

				continue
			}

			require.Equal(t, valobj.RunOK, run.Status, "%s at %dx", s.File, n)
			assert.Equal(t, *s.Expect, run.Text, "%s at %dx", s.File, n)
			assert.True(t, run.Block, "%s at %dx", s.File, n)

			seen++
		}
	}

	assert.Equal(t, 12, seen, "six counts at 2x and 3x")
}

// The bank of drawn cells stays within its cap through
// many scales, and what it holds is what it says it holds.
func TestGlyphRunKeepsItsBankWithinTheCap(t *testing.T) {
	t.Parallel()

	file := loadGlyphScenes(t)
	font := testCountFont(t)

	rules := DefaultRules()
	rules.Glyph.BankCells = 300

	small := NewGlyphRun(rules, font)
	full := NewGlyphRun(DefaultRules(), font)
	most := 0

	for i := range file.Scenes {
		// Every second scene: each is read twice here, and all of them
		// are read in TestGlyphRunReadsTheRecordedSlots.
		s := file.Scenes[i]
		if s.Hint != nil || i%2 == 1 {
			continue
		}

		frame := loadFrame(t, glyphScenesDir+s.File)
		spot := spotOf(font, file, s)

		// A bank that starts again mid-read gives the answer of one that
		// never does.
		assert.Equal(t, full.Read(frame, spot), small.Read(frame, spot), s.File)

		most = max(most, small.Banked().X)
	}

	// One read draws at most the cells of one slot past the cap before the
	// bank starts again.
	assert.Less(t, most, 300+2000)
	assert.Greater(t, full.Banked().X, 2*300, "the uncapped bank kept far more")

	held := 0

	for _, cell := range small.bank {
		held += 4*len(cell.xs) + 4*len(cell.ys) + 4*len(cell.colour)
	}

	assert.Equal(t, held, small.Banked().Y)

	rules.Glyph.BankCells, rules.Glyph.BankBytes = 1<<30, 4096
	tight := NewGlyphRun(rules, font)

	for i := range file.Scenes[:12] {
		s := file.Scenes[i]
		tight.Read(loadFrame(t, glyphScenesDir+s.File), spotOf(font, file, s))
		assert.Less(t, tight.Banked().Y, 4096+64<<10, "the byte cap holds too")
	}
}

func TestGlyphRunRefusesWhatItCannotRead(t *testing.T) {
	t.Parallel()

	file := loadGlyphScenes(t)
	font := testCountFont(t)
	runs := NewGlyphRun(DefaultRules(), font)

	s := file.Scenes[0]
	frame := loadFrame(t, glyphScenesDir+s.File)
	good := spotOf(font, file, s)
	require.Equal(t, valobj.RunOK, runs.Read(frame, good).Status)

	assert.Equal(t, valobj.RunEdge, runs.Read(nil, good).Status)
	assert.Equal(t, valobj.RunEdge, runs.Read(pixel.NewFrame(0, 0), good).Status)
	assert.Equal(t, valobj.RunEdge, runs.Read(pixel.NewFrame(6, 6), good).Status, "a picture too small to hold a cell")

	bad := good
	bad.Scale = 0
	assert.Equal(t, valobj.RunEdge, runs.Read(frame, bad).Status)

	bad = good
	bad.Scale = math.NaN()
	assert.Equal(t, valobj.RunEdge, runs.Read(frame, bad).Status)

	bad = good
	bad.Origin = valobj.PointF{X: math.Inf(1), Y: 3}
	assert.Equal(t, valobj.RunEdge, runs.Read(frame, bad).Status)

	bad = good
	bad.Origin = valobj.PointF{X: 5000, Y: 5000}
	assert.Equal(t, valobj.RunEdge, runs.Read(frame, bad).Status, "a spot off the picture")

	bad = good
	bad.MaxChars = 0
	assert.Equal(t, valobj.RunEdge, runs.Read(frame, bad).Status)

	bad = good
	bad.Chars = "xyz"
	assert.Equal(t, valobj.RunNone, runs.Read(frame, bad).Status, "characters the font does not have")

	// A hint from somewhere else is tried, fails, and the spot is found
	// the usual way.
	off := valobj.GlyphRun{Text: "9", Status: valobj.RunOK, Corner: valobj.PointF{X: 2, Y: 2}, Block: true}
	hinted := good
	hinted.Hint = &off

	run := runs.Read(frame, hinted)
	require.Equal(t, valobj.RunOK, run.Status)
	assert.Equal(t, *s.Expect, run.Text)
}
