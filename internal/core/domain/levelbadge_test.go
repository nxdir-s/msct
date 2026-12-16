package domain

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// Where the drawn badge scenes and the badge font are, from this package
// (tools/parity wrote the scenes).
const (
	badgeDir      string = "../../../testdata/synth/badge/"
	badgeFontPath string = "../../../assets/fonts_v2/badge.json"
)

// badgeScene is one drawn status bar with its level badge, with what it
// shows and the recorded answer of the badge reader on it. A scene of kind
// "name" has a made-up name under the class and is for the name row.
type badgeScene struct {
	File     string    `json:"file"`
	Kind     string    `json:"kind"`
	Level    string    `json:"level"`
	GH       float64   `json:"gh"`
	X0       float64   `json:"x0"`
	CY       float64   `json:"cy"`
	Scales   []float64 `json:"scales"`
	Filtered bool      `json:"filtered"`
	Expect   *int      `json:"expect"`
	Answer   *int      `json:"answer"`
	Why      string    `json:"answer_why"`
	Plain    *int      `json:"answer_unfiltered"`

	Name     *string `json:"name"`
	Shift    int     `json:"shift"`
	PrintRow *int    `json:"print_row"`
}

// badgeScenes is testdata/synth/badge/scenes.json.
type badgeScenes struct {
	Scenes   []badgeScene `json:"scenes"`
	SameName []struct {
		GH          float64 `json:"gh"`
		A           string  `json:"a"`
		B           string  `json:"b"`
		Same        bool    `json:"same"`
		SameShifted bool    `json:"same_shifted"`
		Match       string  `json:"match"`
	} `json:"same_name"`
	NameMatch []struct {
		GH      float64   `json:"gh"`
		Old     string    `json:"old"`
		New     string    `json:"new"`
		Covered []float64 `json:"covered"`
		Match   string    `json:"match"`
	} `json:"name_match"`
}

func loadBadgeScenes(t testing.TB) badgeScenes {
	t.Helper()

	data, err := os.ReadFile(badgeDir + "scenes.json")
	require.NoError(t, err)

	var out badgeScenes
	require.NoError(t, json.Unmarshal(data, &out))
	require.NotEmpty(t, out.Scenes)

	return out
}

func testBadgeFont(t testing.TB) *entity.BadgeFont {
	t.Helper()

	data, err := os.ReadFile(badgeFontPath)
	require.NoError(t, err)

	font, err := entity.ParseBadgeFont(data)
	require.NoError(t, err)

	return font
}

func testBadge(t testing.TB) *LevelBadge {
	t.Helper()

	return NewLevelBadge(DefaultRules(), testBadgeFont(t))
}

// matchWord is a NameMatch in the words of the recorded answers.
func matchWord(m valobj.NameMatch) string {
	switch m {
	case valobj.NameSame:
		return "same"
	case valobj.NameAlike:
		return "alike"
	case valobj.NameDifferent:
		return "different"
	case valobj.NameHidden:
		return "hidden"
	default:
		return ""
	}
}

// The exit criterion: the drawn badge scenes, at every UI scale they come
// in, read to their level. Counted per kind: read right, declined, wrong;
// wrong must be 0. Every answer, a level or none, is also the recorded
// answer on the same picture, and for the same reason.
func TestLevelBadgeReadsTheRecordedScenes(t *testing.T) {
	// Heavy and on its own: it shares nothing with the other tests, so it
	// runs beside them (the race detector makes it many times slower).
	t.Parallel()

	scenes := loadBadgeScenes(t)
	badge := testBadge(t)
	kinds := map[string]*tally{}
	total := tally{}
	differ := 0

	for i := range scenes.Scenes {
		scene := scenes.Scenes[i]
		if scene.Kind == "name" {
			continue
		}

		frame := loadFrame(t, badgeDir+scene.File)
		look, ok := badge.Read(frame, valobj.PointF{X: scene.X0, Y: scene.CY}, scene.GH, scene.Scales, scene.Filtered)

		// The recorded answer on this picture.
		if scene.Answer == nil {
			if !assert.False(t, ok, "%s: the recorded answer reads no level (%s), msct read %d", scene.File, scene.Why, look.Level) {
				differ++
			}

			assert.Equal(t, scene.Why, look.Why, scene.File)
		} else if !assert.True(t, ok, "%s: the recorded answer reads %d, msct says %q", scene.File, *scene.Answer, look.Why) ||
			!assert.Equal(t, *scene.Answer, look.Level, scene.File) {
			differ++
		}

		if kinds[scene.Kind] == nil {
			kinds[scene.Kind] = &tally{}
		}

		// What the scene shows. A scene that must be refused has no level
		// to read: any level there is wrong.
		counted := []*tally{kinds[scene.Kind], &total}

		for j := range counted {
			c := counted[j]

			switch {
			case !ok:
				c.declined++
			case scene.Expect != nil && *scene.Expect == look.Level:
				c.read++
			default:
				c.wrong = append(c.wrong, fmt.Sprintf("%s read as %d", scene.File, look.Level))
			}
		}

		if scene.Filtered {
			// The Default reading of a filtered picture is unknown or
			// right, never wrong.
			plain, read := badge.Read(frame, valobj.PointF{X: scene.X0, Y: scene.CY}, scene.GH, scene.Scales, false)
			if read {
				assert.Equal(t, *scene.Expect, plain.Level, "%s read the Default way", scene.File)
			}

			assert.Equal(t, scene.Plain != nil, read, "%s read the Default way: the recorded answer", scene.File)
		}
	}

	order := []string{"plain", "size", "filtered", "refused"}

	for i := range order {
		kind := order[i]
		c := kinds[kind]
		require.NotNil(t, c, kind)
		t.Logf("%-9s %3d scenes: %3d read right, %2d declined, %d wrong", kind, c.read+c.declined+len(c.wrong), c.read, c.declined, len(c.wrong))
	}

	t.Logf("all       %3d scenes: %3d read right, %2d declined, %d wrong; %d answers differ from the recorded ones",
		total.read+total.declined+len(total.wrong), total.read, total.declined, len(total.wrong), differ)

	assert.Empty(t, total.wrong)
	assert.Zero(t, differ)

	// Every scale and level of the scenes reads; only what must be
	// refused is declined.
	assert.Equal(t, 37, kinds["plain"].read)
	assert.Equal(t, 70, kinds["size"].read)
	assert.Equal(t, 40, kinds["filtered"].read)
	assert.Equal(t, 6, kinds["refused"].declined)
	assert.Equal(t, 153, total.read+total.declined)
}

// A picture with no status bar, a start off the picture or a digit height
// that is no digit height gives no level and does not panic.
func TestLevelBadgeTakesAnything(t *testing.T) {
	badge := testBadge(t)
	blank := gameFrame(t, 900, 300, "", 0, 0)

	look, ok := badge.Read(blank, valobj.PointF{X: 600, Y: 150}, 11, []float64{11.0 / 7}, false)
	assert.False(t, ok)
	assert.Equal(t, "no complete level badge in sight", look.Why)

	starts := []valobj.PointF{{X: 10, Y: 150}, {X: -1e12, Y: 1e12}, {X: 1e300, Y: -1e300}, {X: 600, Y: 150}}
	heights := []float64{0, 4.9, 11, 1e9, -3}

	for i := range starts {
		for j := range heights {
			_, ok := badge.Read(blank, starts[i], heights[j], []float64{0, -1, 1e-9, 1e9, 2}, true)
			assert.False(t, ok)

			_, ok = badge.NamePrint(blank, starts[i], heights[j])
			assert.False(t, ok)
		}
	}

	_, ok = badge.Read(nil, valobj.PointF{X: 600, Y: 150}, 11, []float64{2}, false)
	assert.False(t, ok)

	_, ok = NewLevelBadge(DefaultRules(), nil).Read(blank, valobj.PointF{X: 600, Y: 150}, 11, []float64{2}, false)
	assert.False(t, ok)
}

// answerPrints reads name_prints.png: the recorded prints, one under the
// other, 16 bits a value, 65535 standing for 4.0.
func answerPrints(t *testing.T) *image.Gray16 {
	t.Helper()

	file, err := os.Open(badgeDir + "name_prints.png")
	require.NoError(t, err)

	defer func() {
		assert.NoError(t, file.Close())
	}()

	img, err := png.Decode(file)
	require.NoError(t, err)

	grey, ok := img.(*image.Gray16)
	require.True(t, ok)

	return grey
}

// nameRules is the rules with the narrow name row the recorded prints were
// taken from: its box, its print size, and no look for the badge.
func nameRules() Rules {
	rules := DefaultRules()
	rules.Name.Left, rules.Name.Width, rules.Name.BadgePad = 50.5, 96, -1

	return rules
}

// printKey names one of the name scenes: its digit height, the name drawn
// and how many pixels it was moved.
func printKey(gh float64, name string, shift int) string {
	return fmt.Sprintf("%v/%s/%d", gh, name, shift)
}

// namePrints takes the print of every name scene with rules, and holds
// each against the recorded print when want is given.
func namePrints(t *testing.T, rules Rules, scenes badgeScenes, want *image.Gray16) map[string]*valobj.NamePrint {
	t.Helper()

	badge := NewLevelBadge(rules, testBadgeFont(t))
	prints := map[string]*valobj.NamePrint{}
	worst := 0.0

	for i := range scenes.Scenes {
		scene := scenes.Scenes[i]
		if scene.Kind != "name" {
			continue
		}

		frame := loadFrame(t, badgeDir+scene.File)
		got, ok := badge.NamePrint(frame, valobj.PointF{X: scene.X0, Y: scene.CY}, scene.GH)

		if scene.PrintRow == nil {
			assert.False(t, ok, "%s has no name to see", scene.File)

			continue
		}

		require.True(t, ok, scene.File)
		require.Equal(t, rules.Name.Width, got.Width)
		require.Equal(t, rules.Name.Height, got.Height)
		require.Len(t, got.Pix, got.Width*got.Height)

		prints[printKey(scene.GH, *scene.Name, scene.Shift)] = got

		if want == nil {
			continue
		}

		for y := range got.Height {
			for x := range got.Width {
				stored := float64(want.Gray16At(x, *scene.PrintRow*got.Height+y).Y) / 65535 * 4
				worst = max(worst, abs64(stored-float64(got.Pix[y*got.Width+x])))
			}
		}
	}

	require.Len(t, prints, 88)

	if want != nil {
		t.Logf("%d name prints, largest difference from the recorded ones %.2g (their file keeps 16 bits: 6e-5)", len(prints), worst)
		assert.LessOrEqual(t, worst, 1e-4)
	}

	return prints
}

// The narrow name row (its box and print size): the print of each name
// scene is the recorded print, and two prints compare as the recorded
// same-name and name-match answers say, for every pair of names, moved a
// pixel, and partly covered.
func TestNamePrintsMatchTheAnswers(t *testing.T) {
	// Heavy and on its own: it shares nothing with the other tests, so it
	// runs beside them (the race detector makes it many times slower).
	t.Parallel()

	scenes := loadBadgeScenes(t)
	rules := nameRules()
	prints := namePrints(t, rules, scenes, answerPrints(t))

	for i := range scenes.SameName {
		c := scenes.SameName[i]
		a, b, moved := prints[printKey(c.GH, c.A, 0)], prints[printKey(c.GH, c.B, 0)], prints[printKey(c.GH, c.B, 1)]

		assert.Equal(t, c.Same, sameName(rules.Name, a, b), "%v %s %s", c.GH, c.A, c.B)
		assert.Equal(t, c.SameShifted, sameName(rules.Name, a, moved), "%v %s %s moved", c.GH, c.A, c.B)
		assert.Equal(t, c.Match, matchWord(matchNames(rules.Name, a, b)), "%v %s %s", c.GH, c.A, c.B)
	}

	for i := range scenes.NameMatch {
		c := scenes.NameMatch[i]
		old := prints[printKey(c.GH, c.Old, 0)]
		cur := covered(prints[printKey(c.GH, c.New, 0)], c.Covered[0], c.Covered[1])

		assert.Equal(t, c.Match, matchWord(matchNames(rules.Name, old, cur)), "%v %s under %s covered %v", c.GH, c.Old, c.New, c.Covered)
	}

	assert.Len(t, scenes.SameName, 484)
	assert.Len(t, scenes.NameMatch, 20)

	// No print at all.
	some := prints[printKey(11, "Fox", 0)]
	require.NotNil(t, some)
	assert.Equal(t, valobj.NameHidden, matchNames(rules.Name, some, nil))
	assert.Equal(t, valobj.NameDifferent, matchNames(rules.Name, nil, some))
	assert.False(t, sameName(rules.Name, some, nil))
	assert.False(t, sameName(rules.Name, nil, some))
}

// The name row as msct takes it (a wider row, the badge left out): on the
// drawn scenes, where the badge lies inside that row, every pair of names
// is judged as the recorded answers judge it, moved a pixel or not, and so
// is a name partly covered. The same name is the same, and only the same
// name.
func TestNamePrintsTellNamesApartWhereMsctLooks(t *testing.T) {
	// Heavy and on its own: it shares nothing with the other tests, so it
	// runs beside them (the race detector makes it many times slower).
	t.Parallel()

	scenes := loadBadgeScenes(t)
	rules := DefaultRules()
	prints := namePrints(t, rules, scenes, nil)

	// How much further left msct's row starts, in columns of the print:
	// the rest of it is the narrow row.
	extra := rules.Name.Width - 96
	require.Equal(t, 36, extra)

	for i := range scenes.SameName {
		c := scenes.SameName[i]
		a, b, moved := prints[printKey(c.GH, c.A, 0)], prints[printKey(c.GH, c.B, 0)], prints[printKey(c.GH, c.B, 1)]

		assert.Equal(t, c.Same, sameName(rules.Name, a, b), "%v %s %s", c.GH, c.A, c.B)
		assert.Equal(t, c.SameShifted, sameName(rules.Name, a, moved), "%v %s %s moved", c.GH, c.A, c.B)
		assert.Equal(t, c.Match, matchWord(matchNames(rules.Name, a, b)), "%v %s %s", c.GH, c.A, c.B)
		assert.Equal(t, c.A == c.B, sameName(rules.Name, a, b), "%v %s %s", c.GH, c.A, c.B)

		// The badge and what is left of it are not in the print.
		for y := range a.Height {
			for x := range extra - 6 {
				require.Zero(t, a.Pix[y*a.Width+x], "%v %s: the print holds something left of the name", c.GH, c.A)
			}
		}
	}

	for i := range scenes.NameMatch {
		c := scenes.NameMatch[i]
		old := prints[printKey(c.GH, c.Old, 0)]
		whole := prints[printKey(c.GH, c.New, 0)]
		cur := &valobj.NamePrint{Pix: append([]float32{}, whole.Pix...), Width: whole.Width, Height: whole.Height}

		// The same columns of the narrow row are covered.
		for y := range cur.Height {
			for x := extra + int(c.Covered[0]*96); x < extra+int(c.Covered[1]*96); x++ {
				cur.Pix[y*cur.Width+x] = 0
			}
		}

		assert.Equal(t, c.Match, matchWord(matchNames(rules.Name, old, cur)), "%v %s under %s covered %v", c.GH, c.Old, c.New, c.Covered)
	}
}

// covered is a print with the columns from the share left to the share
// right of its width blanked.
func covered(p *valobj.NamePrint, left, right float64) *valobj.NamePrint {
	out := &valobj.NamePrint{Pix: append([]float32{}, p.Pix...), Width: p.Width, Height: p.Height}

	for y := range out.Height {
		for x := int(left * float64(out.Width)); x < int(right*float64(out.Width)); x++ {
			out.Pix[y*out.Width+x] = 0
		}
	}

	return out
}

func abs64(v float64) float64 {
	if v < 0 {
		return -v
	}

	return v
}

// A name print never shows its pixels: not under any verb of fmt, not in
// JSON, not as text, and not when the Reading that carries it is printed.
func TestANamePrintNeverPrintsItsPicture(t *testing.T) {
	print := &valobj.NamePrint{Pix: []float32{0.123456, 3.987654}, Width: 2, Height: 1}
	reading := &valobj.Reading{Name: print, NameSeen: true}

	texts := []string{
		fmt.Sprint(print), fmt.Sprintf("%v", print), fmt.Sprintf("%+v", print), fmt.Sprintf("%#v", print),
		fmt.Sprintf("%s", print), fmt.Sprintf("%d", print), fmt.Sprintf("%x", print), fmt.Sprintf("%v", *print),
		fmt.Sprintf("%+v", *print), fmt.Sprintf("%#v", *print), fmt.Sprintf("%+v", reading), fmt.Sprintf("%#v", *reading),
		fmt.Sprintf("%v", []*valobj.NamePrint{print}),
	}

	asJSON, err := json.Marshal(reading)
	require.NoError(t, err)

	asText, err := print.MarshalText()
	require.NoError(t, err)

	texts = append(texts, string(asJSON), string(asText))

	for i := range texts {
		assert.NotContains(t, texts[i], "123", texts[i])
		assert.NotContains(t, texts[i], "987", texts[i])
		assert.NotContains(t, texts[i], "3de", texts[i])
	}

	assert.True(t, strings.Contains(texts[0], "not shown"))
}

// The other half of "readers.json agrees with the Go readers on every real
// fixture": on each status bar cut-out of testdata/frames the badge reader
// reads what the recorded answer says at the place screen_parts.json
// gives, with the same reason. (None of the cut-outs holds a whole badge:
// the recorded answers decline all four, and so must msct.)
func TestLevelBadgeAgreesWithTheAnswersOnTheRealStatusBars(t *testing.T) {
	answers := loadAnswerReaders(t)
	badge := testBadge(t)
	looked, agreed, read := 0, 0, 0

	for name := range answers.Frames {
		want := answers.Frames[name].Badge
		if want == nil {
			continue
		}

		looked++

		frame := loadFrame(t, framesDir+name)
		look, ok := badge.Read(frame, valobj.PointF{X: want.X0, Y: want.CY}, want.GH, want.Scales, false)

		same := assert.Equal(t, want.Level != nil, ok, "%s: read at all", name)
		same = assert.Equal(t, want.Why, look.Why, "%s: why", name) && same

		if want.Level != nil {
			same = assert.Equal(t, *want.Level, look.Level, "%s: level", name) && same
			read++
		}

		if same {
			agreed++
		}
	}

	t.Logf("%d real status bars: the badge reader agrees with the recorded answers on %d (they read a level on %d)", looked, agreed, read)
	assert.Equal(t, 4, looked)
	assert.Equal(t, looked, agreed)
}
