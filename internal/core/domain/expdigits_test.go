package domain

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// scene is one picture of testdata/synth/exp (scenes.json): a bar drawn
// with OpenCV by tools/parity/exp_scenes.py, and what it says.
type scene struct {
	File   string  `json:"file"`
	Kind   string  `json:"kind"`
	What   string  `json:"what"`
	Scale  float64 `json:"scale"`
	Block  bool    `json:"block"`
	Exp    *int64  `json:"exp"`
	Pct    string  `json:"pct"`
	Layout struct {
		GlyphHeight float64     `json:"gh"`
		CenterY     float64     `json:"cy"`
		Exp         []sceneCell `json:"exp"`
		Pct         []sceneCell `json:"pct"`
		Box         []float64   `json:"box"`
	} `json:"layout"`
}

// sceneCell is one cell of a scene's layout.
type sceneCell struct {
	CenterX float64 `json:"cx"`
	Width   float64 `json:"w"`
	Wide    bool    `json:"wide"`
}

// scenes reads the scenes of one kind.
func scenes(t testing.TB, kind string) []scene {
	t.Helper()

	data, err := os.ReadFile(synthDir + "scenes.json")
	require.NoError(t, err)

	var file struct {
		Scenes []scene `json:"scenes"`
	}

	require.NoError(t, json.Unmarshal(data, &file))

	var out []scene

	for i := range file.Scenes {
		if file.Scenes[i].Kind == kind {
			out = append(out, file.Scenes[i])
		}
	}

	require.NotEmpty(t, out, "no %s scenes", kind)

	return out
}

// truth is what a scene says, as an answer.
func (s scene) truth(t testing.TB) answer {
	t.Helper()

	pct, err := strconv.ParseFloat(s.Pct, 64)
	require.NoError(t, err)

	if s.Exp == nil {
		return answer{ok: true, pct: pct, percentOnly: true}
	}

	return answer{ok: true, exp: *s.Exp, pct: pct}
}

// layout is the layout a finder would hand over for a "layout" scene. The
// script gives the box between pixels; a Layout's box is whole pixels, as
// the colour finder measures it.
func (s scene) layout() valobj.Layout {
	lay := valobj.Layout{GlyphHeight: s.Layout.GlyphHeight, CenterY: s.Layout.CenterY}

	for i := range s.Layout.Exp {
		lay.Exp = append(lay.Exp, valobj.Cell{CenterX: s.Layout.Exp[i].CenterX, Width: s.Layout.Exp[i].Width, Wide: s.Layout.Exp[i].Wide})
	}

	for i := range s.Layout.Pct {
		lay.Pct = append(lay.Pct, valobj.Cell{CenterX: s.Layout.Pct[i].CenterX, Width: s.Layout.Pct[i].Width, Wide: s.Layout.Pct[i].Wide})
	}

	x0, y0 := int(math.Round(s.Layout.Box[0])), int(math.Round(s.Layout.Box[1]))
	lay.Box = valobj.Rect{X: x0, Y: y0, W: int(math.Round(s.Layout.Box[2])) - x0, H: int(math.Round(s.Layout.Box[3])) - y0}

	return lay
}

// readScene reads a "layout" scene with the digit reader alone.
func readScene(t testing.TB, digits *ExpDigits, s scene) answer {
	t.Helper()

	got, ok := digits.Read(loadFrame(t, synthDir+s.File), s.layout())
	if !ok {
		return answer{}
	}

	return answer{ok: true, exp: got.Exp, pct: got.Percent, percentOnly: got.PercentOnly}
}

// The digit reader on bars drawn from the font, at a spread of numbers,
// scales, blur, noise and covers; the pictures are drawn by msct's own
// script.
func TestExpDigitsOnBarsDrawnFromTheFont(t *testing.T) {
	t.Parallel()

	digits := NewExpDigits(DefaultRules(), testFont(t))
	all := scenes(t, "layout")

	unknown := make(map[float64]int)
	seen := make(map[string]int)

	for i := range all {
		s := all[i]
		got := readScene(t, digits, s)
		seen[s.What]++

		switch s.What {
		case "random":
			// No wrong number, and at most one of the six unknown.
			if !got.ok {
				unknown[s.Scale]++

				continue
			}

			assert.Equal(t, s.truth(t), got, s.File)
		case "plain":
			assert.Equal(t, s.truth(t), got, s.File)
		case "blurred_noisy":
			// Read or unknown, never another number.
			if got.ok {
				assert.Equal(t, s.truth(t), got, s.File)
			}
		case "first_digits_covered", "middle_digit_covered":
			assert.False(t, got.ok, "%s: a covered number is unknown", s.File)
		default:
			t.Fatalf("%s: unknown kind of scene %q", s.File, s.What)
		}
	}

	assert.Equal(t, map[string]int{"random": 30, "plain": 5, "blurred_noisy": 5, "first_digits_covered": 5, "middle_digit_covered": 5}, seen)

	for scale, n := range unknown {
		assert.LessOrEqual(t, n, 1, "random numbers at %gx: at most one of six unknown", scale)
	}
}

func TestExpDigitsReportsHowWellItMatched(t *testing.T) {
	digits := NewExpDigits(DefaultRules(), testFont(t))
	finder := NewExpFinder(DefaultRules())
	frame := loadFrame(t, framesDir+"exp_win-1024x768.png")

	lay, ok := finder.Find(frame, valobj.Rect{})
	require.True(t, ok)

	got, ok := digits.Read(frame, lay)
	require.True(t, ok)

	// The game's own pixels at design size: the drawn font is the picture.
	assert.Equal(t, "686017168", got.Digits)
	assert.InDelta(t, 1.0, got.Scale, 1e-9)
	assert.InDelta(t, 0.0, got.Blur, 0)
	assert.Greater(t, got.Score, 0.98)
	assert.Greater(t, got.DigitScore, 0.98)
	assert.Greater(t, got.LabelScore, 0.99)
	assert.Greater(t, got.Lead, DefaultRules().Digits.MinLead)

	// The fit's corner is the first digit's cell: just left of its centre.
	assert.InDelta(t, lay.Exp[0].CenterX-2.5, got.OriginX, 0.5)
	assert.InDelta(t, lay.CenterY-3.5, got.OriginY, 0.5)

	// A layout moved onto the wrong text keeps its scores but gives no
	// number: here every cell sits one digit to the left.
	moved := shiftLayout(lay, -6, 0)

	bad, ok := digits.Read(frame, moved)
	if ok {
		// A fit that still lands on the line may read it; it must not
		// read anything else.
		assert.Equal(t, int64(68601), bad.Exp)
		assert.InDelta(t, 71.68, bad.Percent, 1e-9)
	}
}

func TestExpDigitsDeclinesWhatItCannotRead(t *testing.T) {
	digits := NewExpDigits(DefaultRules(), testFont(t))
	finder := NewExpFinder(DefaultRules())
	frame := loadFrame(t, framesDir+"exp_win-1024x768.png")

	lay, ok := finder.Find(frame, valobj.Rect{})
	require.True(t, ok)

	cell := valobj.Cell{CenterX: 50, Width: 5}
	many := make([]valobj.Cell, 13)

	for i := range many {
		many[i] = valobj.Cell{CenterX: float64(10 + 6*i), Width: 5}
	}

	wideNumber := lay
	wideNumber.Exp = append([]valobj.Cell{}, lay.Exp...)
	wideNumber.Exp[2].Wide = true

	twoDigits := lay
	twoDigits.Pct = lay.Pct[2:]

	sixDigits := lay
	sixDigits.Pct = append([]valobj.Cell{cell, cell}, lay.Pct...)

	longNumber := lay
	longNumber.Exp = many

	flat := lay
	flat.GlyphHeight = 0

	noBox := lay
	noBox.Box = valobj.Rect{}

	farAway := shiftLayout(lay, 1_000_000_000, 1_000_000_000)

	huge := lay
	huge.Box.W = math.MaxInt32 / 2

	notANumber := lay
	notANumber.CenterY = math.NaN()

	endless := lay
	endless.CenterY = math.Inf(1)

	cases := []struct {
		name  string
		frame *valobj.Frame
		lay   valobj.Layout
	}{
		{"no frame", nil, lay},
		{"an empty frame", &valobj.Frame{}, lay},
		{"no layout", frame, valobj.Layout{}},
		{"a wide cell in the number", frame, wideNumber},
		{"two digits of percentage", frame, twoDigits},
		{"six digits of percentage", frame, sixDigits},
		{"thirteen digits of number", frame, longNumber},
		{"a box of no width", frame, noBox},
		{"no digit height: the percent sign cannot be told from a digit", frame, flat},
		{"a layout far outside the picture", frame, farAway},
		{"a box wider than any picture", frame, huge},
		{"a centre that is not a number", frame, notANumber},
		{"a centre at infinity", frame, endless},
		{"a black picture", pixel.NewFrame(frame.Width, frame.Height), lay},
	}

	for i := range cases {
		got, ok := digits.Read(cases[i].frame, cases[i].lay)
		assert.False(t, ok, cases[i].name)
		assert.Zero(t, got.Exp, cases[i].name)
		assert.Zero(t, got.Percent, cases[i].name)
	}

	// A percentage-only layout with no digit height has nothing to start
	// the scale from.
	percent := lay
	percent.Exp = nil
	percent.GlyphHeight = 0

	_, ok = digits.Read(frame, percent)
	assert.False(t, ok)
}

func TestExpDigitsKeepsNoMoreBanksThanAllowed(t *testing.T) {
	rules := DefaultRules()
	rules.Digits.MaxBanks = 3

	digits := NewExpDigits(rules, testFont(t))
	finder := NewExpFinder(rules)
	names := expFixtures()

	// Reading with almost no memory for drawn digits gives the same
	// answers; the banks are thrown away and drawn again.
	for i := range names {
		frame := loadFrame(t, framesDir+names[i])

		lay, ok := finder.Find(frame, valobj.Rect{})
		require.True(t, ok, names[i])

		got, ok := digits.Read(frame, lay)
		require.True(t, ok, names[i])
		assert.Equal(t, int64(68601), got.Exp, names[i])
		assert.LessOrEqual(t, len(digits.banks), 4, names[i])
	}
}

func TestLineText(t *testing.T) {
	cases := []struct {
		exp  string
		pct  string
		want string
	}{
		{"68601", "7168", "68,601 [71.68%]"},
		{"7", "005", "7 [0.05%]"},
		{"999", "9999", "999 [99.99%]"},
		{"1000", "1000", "1,000 [10.00%]"},
		{"1204567", "10000", "1,204,567 [100.00%]"},
		{"123456789012", "302", "123,456,789,012 [3.02%]"},
		{"", "3662", "[36.62%]"},
		{"", "603", "[6.03%]"},
		{"88888", "8888", "88,888 [88.88%]"},
	}

	for i := range cases {
		assert.Equal(t, cases[i].want, lineText(cases[i].exp, cases[i].pct))
	}

	// Fewer than two digits of percentage cannot come from the reader;
	// they must not panic either.
	assert.Equal(t, "[.5%]", lineText("", "5"))
	assert.Equal(t, "[.%]", lineText("", ""))
}

func TestTrimZerosAndParseDigits(t *testing.T) {
	assert.Equal(t, "68601", trimZeros("68601"))
	assert.Equal(t, "8601", trimZeros("08601"))
	assert.Equal(t, "0", trimZeros("000"))
	assert.Equal(t, "", trimZeros(""))

	assert.Equal(t, int64(68601), parseDigits("68601"))
	assert.Equal(t, int64(7168), parseDigits("7168"))
	assert.Equal(t, int64(5), parseDigits("005"))
	assert.Equal(t, int64(999_999_999_999), parseDigits(strings.Repeat("9", 12)))
	assert.Zero(t, parseDigits(""))
}

func TestExpDigitsPlan(t *testing.T) {
	digits := NewExpDigits(DefaultRules(), testFont(t))

	// Five digits of number and four of percentage: "88,888 [88.88%]".
	plan := digits.plan(5, 4)
	assert.Equal(t, "88,888 [88.88%]", plan.text)
	assert.Equal(t, []int{0, 6, 17, 23, 29, 41, 47, 57, 63}, plan.pens)
	assert.Zero(t, plan.inkLeft)
	assert.Equal(t, 80, plan.inkRight)

	// Only a percentage: the line starts at the bracket, two pixels in.
	only := digits.plan(0, 3)
	assert.Equal(t, "[8.88%]", only.text)
	assert.Equal(t, []int{6, 16, 22}, only.pens)
	assert.Equal(t, 2, only.inkLeft)

	// Scale steps are 0.5% apart.
	assert.InDelta(t, 1.0, digits.scale(expPen{k: 0}), 0)
	assert.InDelta(t, 2.0, digits.scale(expPen{k: 139}), 0.001)
	assert.InDelta(t, 1/1.005, digits.scale(expPen{k: -1}), 1e-12)
}
