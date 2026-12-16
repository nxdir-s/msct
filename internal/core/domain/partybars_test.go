package domain

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

const (
	partyDir       string = "../../../testdata/synth/party/"
	partyShapePath string = "../../../assets/party_shapes.json"
)

// testPartyShape parses assets/party_shapes.json.
func testPartyShape(t testing.TB) *entity.PartyShape {
	t.Helper()

	data, err := os.ReadFile(partyShapePath)
	require.NoError(t, err)

	shape, err := entity.ParsePartyShape(data)
	require.NoError(t, err)

	return shape
}

// partyAnswerLook is a recorded party look as scenes.json writes it.
type partyAnswerLook struct {
	Count *int     `json:"count"`
	Why   string   `json:"why"`
	Scale *float64 `json:"scale"`
	Box   []int    `json:"box"`
	Gone  int      `json:"gone"`
}

// partyScene is one scene of testdata/synth/party/scenes.json.
type partyScene struct {
	File       *string          `json:"file"`
	Name       string           `json:"name"`
	Kind       string           `json:"kind"`
	Scale      float64          `json:"scale"`
	Hint       bool             `json:"hint"`
	Last       *string          `json:"last"`
	Filtered   bool             `json:"filtered"`
	Expect     *int             `json:"expect"`
	Answer     partyAnswerLook  `json:"answer"`
	Held       *partyAnswerLook `json:"held"`
	GH         float64          `json:"gh"`
	Colour     int              `json:"colour_count"`
	ColourBars [][]int          `json:"colour_bars"`
}

// partyBarScene is one single bar of scenes.json's "bars".
type partyBarScene struct {
	File    string               `json:"file"`
	Scale   float64              `json:"scale"`
	Kernel  string               `json:"kernel"`
	At      [2]float64           `json:"at"`
	Trusted int                  `json:"trusted"`
	Canvas  [2]int               `json:"canvas"`
	Off     int                  `json:"off"`
	Agree   map[string][]float64 `json:"agree"`
}

type partyScenes struct {
	HoldLooks int             `json:"hold_looks"`
	Scenes    []partyScene    `json:"scenes"`
	Bars      []partyBarScene `json:"bars"`
}

// loadPartyScenes reads testdata/synth/party/scenes.json.
func loadPartyScenes(t testing.TB) partyScenes {
	t.Helper()

	data, err := os.ReadFile(partyDir + "scenes.json")
	require.NoError(t, err)

	var doc partyScenes
	require.NoError(t, json.Unmarshal(data, &doc))

	return doc
}

// answerPartyLook is a recorded answer as a valobj.PartyLook.
func answerPartyLook(r partyAnswerLook) valobj.PartyLook {
	look := valobj.PartyLook{Gone: r.Gone}

	switch r.Why {
	case "ok":
		look.Status = valobj.LookOK
	case "held":
		look.Status = valobj.LookHeld
	case "unclear":
		look.Status = valobj.LookUnclear
	}

	if r.Count != nil {
		look.Count = *r.Count
	}

	if r.Scale != nil {
		look.Scale = *r.Scale
	}

	if len(r.Box) == 4 {
		look.Box = valobj.Rect{X: r.Box[0], Y: r.Box[1], W: r.Box[2], H: r.Box[3]}
	}

	return look
}

// partyVerdict is a look as (count, status) for comparing: a count only
// where one was given.
func partyVerdict(l valobj.PartyLook) string {
	switch l.Status {
	case valobj.LookOK:
		return fmt.Sprintf("%d ok", l.Count)
	case valobj.LookHeld:
		return fmt.Sprintf("%d held", l.Count)
	default:
		return "unclear"
	}
}

// TestPartyBarsOnTheRecordedScenes reads every party list drawn in
// testdata/synth/party and holds the answers to what the scene shows and
// to the recorded answers: never a wrong count, and every difference from
// the recorded answers listed.
func TestPartyBarsOnTheRecordedScenes(t *testing.T) {
	t.Parallel()

	doc := loadPartyScenes(t)
	bars := NewPartyBars(DefaultRules(), testPartyShape(t))
	looks := map[string]valobj.PartyLook{}
	wrong, differ, colourDiffer := []string{}, []string{}, []string{}
	read := 0

	for i := range doc.Scenes {
		sc := &doc.Scenes[i]

		if sc.File == nil {
			looks[sc.Name] = answerPartyLook(sc.Answer)

			continue
		}

		frame := loadFrame(t, partyDir+*sc.File)
		hint := valobj.UIScale{}

		if sc.Hint {
			hint = valobj.UIScale{Mode: valobj.UIModeDefault, Scale: sc.Scale}
		}

		last := valobj.PartyLook{}
		if sc.Last != nil {
			last = looks[*sc.Last]
		}

		got := bars.Read(frame, hint, last, sc.Filtered)
		looks[*sc.File] = got
		read++

		want := answerPartyLook(sc.Answer)
		if partyVerdict(got) != partyVerdict(want) {
			differ = append(differ, fmt.Sprintf("%s: %s, recorded %s", *sc.File, partyVerdict(got), partyVerdict(want)))
		}

		if got.Status == valobj.LookOK && (sc.Kind == "count" || sc.Kind == "alone" || sc.Kind == "filtered") &&
			sc.Expect != nil && got.Count != *sc.Expect {
			wrong = append(wrong, fmt.Sprintf("%s: %d, shows %d", *sc.File, got.Count, *sc.Expect))
		}

		if (sc.Kind == "unclear" || sc.Kind == "cut") && got.Status == valobj.LookOK {
			wrong = append(wrong, fmt.Sprintf("%s: %d, must not be a number", *sc.File, got.Count))
		}

		if sc.Kind == "weak" {
			n := sc.Expect
			if got.Status == valobj.LookOK && n != nil && got.Count != *n {
				wrong = append(wrong, fmt.Sprintf("%s: %d, shows %d", *sc.File, got.Count, *n))
			}

			colour := bars.ColourCount(frame, sc.GH)
			if colour != sc.Colour {
				colourDiffer = append(colourDiffer, fmt.Sprintf("%s: %d, recorded %d", *sc.File, colour, sc.Colour))
			}

			if n != nil && colour != *n {
				wrong = append(wrong, fmt.Sprintf("%s: colour count %d, shows %d", *sc.File, colour, *n))
			}
		}

		if sc.Held != nil {
			held := bars.Read(frame, hint, valobj.PartyLook{Count: 5, Status: valobj.LookOK, Scale: sc.Scale, Box: valobj.Rect{W: 10, H: 10}}, false)
			if partyVerdict(held) != partyVerdict(answerPartyLook(*sc.Held)) {
				differ = append(differ, fmt.Sprintf("%s after a party of 5: %s, recorded %s", *sc.File, partyVerdict(held),
					partyVerdict(answerPartyLook(*sc.Held))))
			}

			if held.Status != valobj.LookHeld || held.Count != 5 {
				wrong = append(wrong, fmt.Sprintf("%s after a party of 5: %s, must hold 5", *sc.File, partyVerdict(held)))
			}
		}
	}

	t.Logf("%d scenes read: %d answers differ from the recorded ones, %d colour counts differ", read, len(differ), len(colourDiffer))

	for i := range differ {
		t.Log("  " + differ[i])
	}

	assert.Greater(t, read, 200)
	assert.Empty(t, wrong, "a wrong number")
	assert.Empty(t, colourDiffer, "the colour count is exact")
	assert.LessOrEqual(t, len(differ), read/50, "at most one answer in fifty differs from the recorded one")
}

// TestPartyBarsHoldACount follows the recorded hold sequences: after
// a party of four, no list keeps the four for HoldLooks - 1 looks and then
// says alone; a covered list keeps it as long as it lasts.
func TestPartyBarsHoldACount(t *testing.T) {
	t.Parallel()

	doc := loadPartyScenes(t)
	bars := NewPartyBars(DefaultRules(), testPartyShape(t))
	require.Equal(t, doc.HoldLooks, DefaultRules().Party.HoldLooks)

	nolist := loadFrame(t, partyDir+"hold_nolist_0.png")
	covered := loadFrame(t, partyDir+"hold_covered_0.png")
	hint := valobj.UIScale{Mode: valobj.UIModeDefault, Scale: 1}
	party := valobj.PartyLook{Count: 4, Status: valobj.LookOK, Scale: 1, Box: valobj.Rect{X: 10, Y: 10, W: 190, H: 100}}

	last := party
	for i := range doc.HoldLooks + 1 {
		last = bars.Read(nolist, hint, last, false)
		if i < doc.HoldLooks-1 {
			assert.Equal(t, valobj.PartyLook{Count: 4, Status: valobj.LookHeld, Scale: 1, Gone: i + 1}, last, "look %d", i)
		} else {
			assert.Equal(t, valobj.PartyLook{Count: 1, Status: valobj.LookOK}, last, "look %d", i)
		}
	}

	last = party
	for range 3 * doc.HoldLooks {
		last = bars.Read(covered, hint, last, false)
		assert.Equal(t, valobj.LookHeld, last.Status)
		assert.Equal(t, 4, last.Count)
		assert.Equal(t, 0, last.Gone)
	}

	once := bars.Read(covered, hint, valobj.PartyLook{}, false)
	assert.Equal(t, valobj.LookUnclear, once.Status, "unreadable with no count before: unclear, not a guess")

	alone := valobj.PartyLook{Count: 1, Status: valobj.LookOK}
	assert.Equal(t, alone, bars.Read(nolist, hint, alone, false), "after alone, no list stays alone")
}

// TestPartyShapeDrawsAsRecorded holds the drawing of single bars to the
// recorded answers: the same trusted pixels, the same agreement and the
// same mean error.
func TestPartyShapeDrawsAsRecorded(t *testing.T) {
	t.Parallel()

	doc := loadPartyScenes(t)
	bars := NewPartyBars(DefaultRules(), testPartyShape(t))

	var mu sync.Mutex

	for i := range doc.Bars {
		b := &doc.Bars[i]
		frame := loadFrame(t, partyDir+b.File)
		block := b.Kernel == "point"
		fr := bars.paint.frame(b.Scale, block, int(b.At[0]*8)%8, int(b.At[1]*8)%8)

		mu.Lock()
		assert.Equal(t, b.Trusted, len(fr.ys), "%s: trusted pixels", b.File)
		assert.Equal(t, b.Canvas, [2]int{fr.h, fr.w}, "%s: canvas", b.File)
		assert.Equal(t, b.Off, fr.off, "%s: offset", b.File)
		mu.Unlock()

		for key, want := range b.Agree {
			var dx, dy float64

			filtered := false
			_, err := fmt.Sscanf(key, "%f,%f", &dx, &dy)
			require.NoError(t, err)

			if len(key) > 9 && key[len(key)-9:] == ",filtered" {
				filtered = true
			}

			got, ok := bars.paint.agree(frame, b.At[0]+dx, b.At[1]+dy, b.Scale, block, filtered)
			if want == nil {
				assert.False(t, ok, "%s %s: off the picture", b.File, key)

				continue
			}

			require.True(t, ok, "%s %s", b.File, key)
			assert.Equal(t, int(want[0]), got.agree, "%s %s: agree", b.File, key)
			assert.Equal(t, int(want[1]), got.judged, "%s %s: judged", b.File, key)
			assert.InDelta(t, want[2], got.err, 1e-3, "%s %s: mean error", b.File, key)
		}
	}
}

// TestPartyBarsOnThePartyRowCutOuts reads the real party row cut-outs
// (testdata/frames/party_row_*) as tools/parity did when it recorded them:
// each alone, and four of them pasted one under the other on a 1366 x 768
// grey window. The answer is the one readers.json records, and four rows
// are four or unclear, never another number.
func TestPartyBarsOnThePartyRowCutOuts(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(readersGolden)
	require.NoError(t, err)

	var golden struct {
		Frames map[string]struct {
			Party *struct {
				Alone partyAnswerLook  `json:"alone"`
				Four  *partyAnswerLook `json:"four_rows_on_1366x768"`
				Step  int              `json:"row_step"`
			} `json:"party"`
		} `json:"frames"`
	}

	require.NoError(t, json.Unmarshal(data, &golden))

	bars := NewPartyBars(DefaultRules(), testPartyShape(t))
	seen := 0

	for name, fr := range golden.Frames {
		if fr.Party == nil {
			continue
		}

		seen++

		raw := loadRGBA(t, framesDir+name)
		alone := bars.Read(rgbaFrame(raw), valobj.UIScale{}, valobj.PartyLook{}, false)
		assert.Equal(t, partyVerdict(answerPartyLook(fr.Party.Alone)), partyVerdict(alone), "%s alone", name)

		win := pixel.NewFrame(1366, 768)
		fillFrame(win, 60)

		rows := 0

		for i := range 4 {
			y := 300 + i*fr.Party.Step
			if y+raw.Rect.Dy() > win.Height || 900+raw.Rect.Dx() > win.Width {
				break
			}

			pasteOver(win, raw, 900, y)
			rows++
		}

		if fr.Party.Four == nil {
			assert.Less(t, rows, 4, "%s: four rows fit, but none are recorded", name)

			continue
		}

		require.Equal(t, 4, rows, name)

		four := bars.Read(win, valobj.UIScale{}, valobj.PartyLook{}, false)
		assert.Equal(t, partyVerdict(answerPartyLook(*fr.Party.Four)), partyVerdict(four), "%s four rows", name)
		assert.True(t, four.Status != valobj.LookOK || four.Count == 4 || four.Count == 1,
			"%s four rows: 4 or unclear, never another number (1: the row is not the game's bar shape)", name)
	}

	assert.Equal(t, 7, seen)
}

// loadRGBA reads a PNG with its alpha, unpremultiplied.
func loadRGBA(t testing.TB, path string) *image.NRGBA {
	t.Helper()

	file, err := os.Open(path)
	require.NoError(t, err)

	defer func() {
		assert.NoError(t, file.Close())
	}()

	img, err := png.Decode(file)
	require.NoError(t, err)

	out := image.NewNRGBA(img.Bounds())

	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			out.Set(x, y, color.NRGBAModel.Convert(img.At(x, y)))
		}
	}

	return out
}

// rgbaFrame is the picture's colours with the alpha dropped.
func rgbaFrame(img *image.NRGBA) *valobj.Frame {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	f := pixel.NewFrame(w, h)

	for y := range h {
		for x := range w {
			s := img.Pix[y*img.Stride+x*4:]
			d := f.Pix[y*f.Stride+x*4:]
			d[0], d[1], d[2], d[3] = s[2], s[1], s[0], 255
		}
	}

	return f
}

// fillFrame makes every pixel of f the grey v.
func fillFrame(f *valobj.Frame, v uint8) {
	for i := 0; i < len(f.Pix); i += 4 {
		f.Pix[i], f.Pix[i+1], f.Pix[i+2], f.Pix[i+3] = v, v, v, 255
	}
}

// pasteOver lays img over f at (x0, y0) by its alpha: img * alpha +
// f * (1 - alpha), cut down to a whole byte.
func pasteOver(f *valobj.Frame, img *image.NRGBA, x0, y0 int) {
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			s := img.Pix[y*img.Stride+x*4:]
			d := f.Pix[(y0+y)*f.Stride+(x0+x)*4:]
			a := float64(s[3]) / 255.0

			for c := range 3 {
				d[c] = uint8(float64(s[2-c])*a + float64(d[c])*(1-a))
			}
		}
	}
}
