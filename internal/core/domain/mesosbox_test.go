package domain

import (
	"encoding/json"
	"math"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// Where the mesos tests' files are, from this package.
const (
	mesosScenesDir string = "../../../testdata/synth/mesos/"
	moneyScenesDir string = "../../../testdata/synth/money/"
	mesosFontPath  string = "../../../assets/fonts_v2/mesos.json"
)

// mesosScene is one entry of testdata/synth/mesos/scenes.json: a picture
// drawn by tools/parity, what it must read to, and the recorded answer.
type mesosScene struct {
	File    string    `json:"file"`
	Kind    string    `json:"kind"`
	Value   *int64    `json:"value"`
	DrawnAt float64   `json:"drawn_at"`
	Scales  []float64 `json:"scales"`
	Expect  string    `json:"expect"`

	Answer struct {
		Value *int64  `json:"value"`
		Why   string  `json:"why"`
		Boxes [][]any `json:"boxes"`
		Spot  any     `json:"spot"`
	} `json:"answer"`
}

// loadMesosScenes reads testdata/synth/mesos/scenes.json.
func loadMesosScenes(t testing.TB) []mesosScene {
	t.Helper()

	data, err := os.ReadFile(mesosScenesDir + "scenes.json")
	require.NoError(t, err)

	var file struct {
		Scenes []mesosScene `json:"scenes"`
	}
	require.NoError(t, json.Unmarshal(data, &file))
	require.NotEmpty(t, file.Scenes)

	return file.Scenes
}

// testMesosFont parses assets/fonts_v2/mesos.json.
func testMesosFont(t testing.TB) *entity.GlyphFont {
	t.Helper()

	data, err := os.ReadFile(mesosFontPath)
	require.NoError(t, err)

	font, err := entity.ParseGlyphFont(data)
	require.NoError(t, err)

	return font
}

// testMesosBox is the mesos reader as production wires it.
func testMesosBox(t testing.TB) *MesosBox {
	t.Helper()

	return NewMesosBox(DefaultRules(), testMesosFont(t))
}

// blocks is f with every pixel a square of n x n pixels: what the game
// shows when it copies its interface block for block at a whole scale.
func blocks(f *valobj.Frame, n int) *valobj.Frame {
	out := pixel.NewFrame(f.Width*n, f.Height*n)

	for y := range out.Height {
		for x := range out.Width {
			copy(out.Pix[y*out.Stride+x*4:y*out.Stride+x*4+4], f.Pix[(y/n)*f.Stride+(x/n)*4:(y/n)*f.Stride+(x/n)*4+4])
		}
	}

	return out
}

// whyOf is a look's status in the words of the recorded answers.
func whyOf(status valobj.LookStatus) string {
	switch status {
	case valobj.LookOK:
		return "ok"
	case valobj.LookNotFound:
		return "not_found"
	default:
		return "unclear"
	}
}

// The exit of Phase 6: every box drawn in testdata reads to its number,
// what is covered or has no coin gives no number, and no picture ever
// gives a wrong one. How often the answer is another than the recorded
// one is counted and held to what was seen when this was
// written.
func TestMesosBoxReadsTheRecordedScenes(t *testing.T) {
	t.Parallel()

	scenes := loadMesosScenes(t)
	box := testMesosBox(t)

	var (
		read, declined int
		wrong, differ  []string
		byKind         = map[string]int{}
	)

	for i := range scenes {
		s := scenes[i]
		frame := loadFrame(t, mesosScenesDir+s.File)
		look := box.Read(frame, valobj.Rect{}, s.Scales, nil, false)
		ok := look.Status == valobj.LookOK

		byKind[s.Kind]++

		switch {
		case !ok:
			declined++
		case s.Value != nil && look.Value == *s.Value:
			read++
		default:
			wrong = append(wrong, s.File)
		}

		switch s.Expect {
		case "value":
			require.NotNil(t, s.Value, s.File)
			assert.True(t, ok, "%s: must read (%s)", s.File, whyOf(look.Status))
			assert.Equal(t, *s.Value, look.Value, s.File)
		case "none":
			assert.False(t, ok, "%s: must give no number, gave %d", s.File, look.Value)
		case "not_found":
			assert.Equal(t, valobj.LookNotFound, look.Status, s.File)
			assert.Empty(t, look.Boxes, s.File)
		case "unclear":
			assert.Equal(t, valobj.LookUnclear, look.Status, s.File)
			assert.Len(t, look.Boxes, 2, s.File)
		case "value_or_none":
			if ok {
				require.NotNil(t, s.Value, s.File)
				assert.Equal(t, *s.Value, look.Value, s.File)
			}
		default:
			t.Fatalf("%s: unknown expectation %q", s.File, s.Expect)
		}

		// Against the recorded answer: the number, the reason and
		// the boxes.
		same := whyOf(look.Status) == s.Answer.Why && len(look.Boxes) == len(s.Answer.Boxes)
		if same && ok {
			same = s.Answer.Value != nil && *s.Answer.Value == look.Value
		}

		for j := 0; same && j < len(look.Boxes); j++ {
			rect := s.Answer.Boxes[j][0].([]any)
			want := valobj.Rect{X: int(rect[0].(float64)), Y: int(rect[1].(float64)), W: int(rect[2].(float64)), H: int(rect[3].(float64))}
			same = look.Boxes[j].Rect == want
		}

		if !same {
			differ = append(differ, s.File+" ("+whyOf(look.Status)+" for "+s.Answer.Why+")")
		}
	}

	t.Logf("%d scenes: %d read, %d declined, %d wrong; %d answers differ from the recorded ones: %v", len(scenes), read, declined, len(wrong), len(differ), differ)

	assert.Empty(t, wrong, "a wrong number is the one thing that must never happen")
	assert.Equal(t, 87, len(scenes), "the scene set changed: write the new counts down here")
	assert.Equal(t, 30, byKind["plain"])
	assert.Equal(t, 5, byKind["covered"])
	assert.Equal(t, 5, byKind["no_coin"])
	assert.Equal(t, 6, byKind["noisy"])
	assert.Equal(t, 2, byKind["noise"])
	assert.Empty(t, differ, "every answer was the recorded one when this was written")
}

// The owner's game draws its interface block for block at 2x. The
// recorded 1x boxes enlarged that way, at 2x and 3x, must read like the
// originals, and say that they matched drawn block for block.
func TestMesosBoxReadsBoxesDrawnBlockForBlock(t *testing.T) {
	t.Parallel()

	scenes := loadMesosScenes(t)
	box := testMesosBox(t)
	seen := 0

	for i := range scenes {
		s := scenes[i]
		if s.DrawnAt != 1.0 || s.Value == nil || (s.Kind != "plain" && s.Kind != "more" && s.Kind != "seethrough") {
			continue
		}

		frame := loadFrame(t, mesosScenesDir+s.File)

		for n := 2; n <= 3; n++ {
			// The window's own scale first, then the other whole steps, as
			// UILayout.Candidates orders them.
			look := box.Read(blocks(frame, n), valobj.Rect{}, []float64{float64(n), 1.0}, nil, false)

			require.Equal(t, valobj.LookOK, look.Status, "%s at %dx", s.File, n)
			assert.Equal(t, *s.Value, look.Value, "%s at %dx", s.File, n)
			assert.True(t, look.Spot.Block, "%s at %dx: matched as drawn block for block", s.File, n)
			assert.InDelta(t, float64(n), look.Spot.Scale, 1e-9, s.File)

			seen++
		}
	}

	assert.Equal(t, 18, seen, "six plain boxes, two more and the see-through one, at 2x and 3x")
}

// What block doubling must not do: turn a covered box, one without its coin
// or two boxes into a number.
func TestMesosBoxStillDeclinesWhenDrawnBlockForBlock(t *testing.T) {
	t.Parallel()

	scenes := loadMesosScenes(t)
	box := testMesosBox(t)
	seen := 0

	for i := range scenes {
		s := scenes[i]
		if s.DrawnAt != 1.0 || (s.Expect != "none" && s.Expect != "not_found" && s.Expect != "unclear") {
			continue
		}

		frame := loadFrame(t, mesosScenesDir+s.File)

		for n := 2; n <= 3; n++ {
			look := box.Read(blocks(frame, n), valobj.Rect{}, []float64{float64(n), 1.0}, nil, false)
			assert.NotEqual(t, valobj.LookOK, look.Status, "%s at %dx gave %d", s.File, n, look.Value)

			seen++
		}
	}

	assert.GreaterOrEqual(t, seen, 12)
}

// A picture squeezed to a sliver holds no box, and must not break the
// reader.
func TestMesosBoxFindsNothingInASliver(t *testing.T) {
	t.Parallel()

	box := testMesosBox(t)
	sizes := [][2]int{{1, 1}, {200, 1}, {1, 200}, {3, 3}, {143, 14}, {0, 0}}

	for i := range sizes {
		frame := pixel.NewFrame(sizes[i][0], sizes[i][1])
		fill(frame, whole(frame), 128, 128, 128)

		look := box.Read(frame, valobj.Rect{}, []float64{1.0, 1.5, 2.0}, nil, false)
		assert.Equal(t, valobj.LookNotFound, look.Status, "%v", sizes[i])
		assert.Empty(t, look.Boxes)
	}

	assert.Equal(t, valobj.LookNotFound, box.Read(nil, valobj.Rect{}, []float64{1.0}, nil, false).Status)

	frame := loadFrame(t, mesosScenesDir+"box_x1.0000_1234.png")
	assert.Equal(t, valobj.LookNotFound, box.Read(frame, valobj.Rect{}, nil, nil, false).Status, "no scale to try")
	assert.Equal(t, valobj.LookNotFound, box.Read(frame, valobj.Rect{}, []float64{0, -1}, nil, false).Status)
	assert.Equal(t, valobj.LookNotFound, box.Read(frame, valobj.Rect{X: 5000, Y: 10, W: 20, H: 20}, []float64{1.0}, nil, false).Status)
}

// The scale that fits is found among several, and a spot that read once
// is tried first and gives the same number.
func TestMesosBoxTriesTheSpotItReadBefore(t *testing.T) {
	t.Parallel()

	box := testMesosBox(t)
	frame := loadFrame(t, mesosScenesDir+"two_scales.png")

	first := box.Read(frame, valobj.Rect{}, []float64{2.0, 1.0}, nil, false)
	require.Equal(t, valobj.LookOK, first.Status)
	assert.Equal(t, int64(1234), first.Value)
	assert.InDelta(t, 1.0, first.Spot.Scale, 1e-9)
	assert.Equal(t, 144, first.Spot.LineWidth, "the inventory's box")

	again := box.Read(frame, valobj.Rect{}, []float64{2.0, 1.0}, &first.Spot, false)
	require.Equal(t, valobj.LookOK, again.Status)
	assert.Equal(t, int64(1234), again.Value)
	assert.Equal(t, first.Spot, again.Spot)

	// The same box with another number in it: the spot still holds, the
	// number is the new one.
	other := loadFrame(t, mesosScenesDir+"box_x1.0000_24697.png")
	moved := box.Read(other, valobj.Rect{}, []float64{1.0}, &first.Spot, false)
	require.Equal(t, valobj.LookOK, moved.Status)
	assert.Equal(t, int64(24697), moved.Value)

	// A spot from somewhere else entirely is no reason to read wrongly.
	stale := first.Spot
	stale.Rect.X += 37
	stale.Rect.Y += 11
	stale.Corner.X += 37
	stale.Corner.Y += 11

	found := box.Read(other, valobj.Rect{}, []float64{1.0}, &stale, false)
	require.Equal(t, valobj.LookOK, found.Status)
	assert.Equal(t, int64(24697), found.Value)
	assert.Equal(t, first.Spot.Rect, found.Spot.Rect, "found where it is, not where it was said to be")

	// With the box gone, the spot gives nothing.
	blank := pixel.NewFrame(other.Width, other.Height)
	fill(blank, whole(blank), 128, 128, 128)
	assert.Equal(t, valobj.LookNotFound, box.Read(blank, valobj.Rect{}, []float64{1.0}, &first.Spot, false).Status)
}

// Reading a part of the frame gives the answer of the whole frame, with
// every position still in frame pixels: the look between two scans reads
// only the part round the box.
func TestMesosBoxReadsAPartOfTheFrame(t *testing.T) {
	t.Parallel()

	box := testMesosBox(t)
	scene := loadFrame(t, mesosScenesDir+"box_x2.0000_9999999.png")

	frame := pixel.NewFrame(scene.Width+300, scene.Height+200)
	fill(frame, whole(frame), 90, 110, 100)
	paste(frame, scene, 211, 97)

	all := box.Read(frame, valobj.Rect{}, []float64{2.0}, nil, false)
	require.Equal(t, valobj.LookOK, all.Status)
	assert.Equal(t, int64(9999999), all.Value)

	// The part the screen reads between scans: two box heights left and
	// right of the box, one above and below.
	r := all.Spot.Rect
	part := valobj.Rect{X: r.X - 2*r.H, Y: r.Y - r.H, W: r.W + 4*r.H, H: 3 * r.H}

	cut := box.Read(frame, part, []float64{2.0}, nil, false)
	require.Equal(t, valobj.LookOK, cut.Status)
	assert.Equal(t, all.Value, cut.Value)
	assert.Equal(t, all.Spot.Rect, cut.Spot.Rect)
	assert.InDelta(t, all.Spot.Corner.X, cut.Spot.Corner.X, 1e-9)
	assert.InDelta(t, all.Spot.Corner.Y, cut.Spot.Corner.Y, 1e-9)

	hinted := box.Read(frame, part, []float64{2.0}, &all.Spot, false)
	require.Equal(t, valobj.LookOK, hinted.Status)
	assert.Equal(t, all.Value, hinted.Value)
	assert.Equal(t, all.Spot, hinted.Spot)

	// The filter flag changes nothing: mesos are read the same way with the
	// game's filter on and off.
	assert.Equal(t, all, box.Read(frame, valobj.Rect{}, []float64{2.0}, nil, true))
}

// The exit of Phase 6: on the real inventory pictures the answer is the
// one testdata/golden/readers.json records.
func TestMesosBoxMatchesTheAnswersOnTheInventoryFrames(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("../../../testdata/golden/readers.json")
	require.NoError(t, err)

	var file struct {
		Frames map[string]struct {
			Mesos *struct {
				Scales []float64 `json:"scales"`
				Value  *int64    `json:"value"`
				Why    string    `json:"why"`
				Boxes  [][]any   `json:"boxes"`
			} `json:"mesos"`
		} `json:"frames"`
	}
	require.NoError(t, json.Unmarshal(data, &file))

	box := testMesosBox(t)
	seen := 0

	for name, f := range file.Frames {
		if f.Mesos == nil {
			continue
		}

		look := box.Read(loadFrame(t, framesDir+name), valobj.Rect{}, f.Mesos.Scales, nil, false)

		assert.Equal(t, f.Mesos.Why, whyOf(look.Status), name)
		require.Len(t, look.Boxes, len(f.Mesos.Boxes), name)

		if f.Mesos.Value != nil {
			assert.Equal(t, *f.Mesos.Value, look.Value, name)
		}

		for j := range look.Boxes {
			rect := f.Mesos.Boxes[j][0].([]any)
			assert.Equal(t, valobj.Rect{X: int(rect[0].(float64)), Y: int(rect[1].(float64)), W: int(rect[2].(float64)), H: int(rect[3].(float64))},
				look.Boxes[j].Rect, name)
		}

		seen++
	}

	assert.Equal(t, 3, seen, "inventory_gh7 reads 18047, gh11 is unclear, gh28 has no box at 4x")
}

// moneyScene is one entry of testdata/synth/money/scenes.json.
type moneyScene struct {
	File   string  `json:"file"`
	Kind   *string `json:"kind"`
	Expect *string `json:"expect"`
	Answer *string `json:"answer"`
	Width  int     `json:"screen_width"`
}

// A shop, a storage and a trade window are told by their buttons over
// every background, and chat lines, lone buttons and buttons that do not
// line up are none.
func TestMesosBoxTellsTheMoneyWindows(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(moneyScenesDir + "scenes.json")
	require.NoError(t, err)

	var file struct {
		Scenes []moneyScene `json:"scenes"`
	}
	require.NoError(t, json.Unmarshal(data, &file))

	box := testMesosBox(t)
	seen := map[string]int{}
	wide := 0

	// Four readers share the scenes out (a reader keeps working memory
	// and belongs to one goroutine): a whole screen takes a second and
	// more under the race detector.
	const readers = 4

	answers := make([]string, len(file.Scenes))

	var all sync.WaitGroup

	for k := range readers {
		own := testMesosBox(t)

		all.Add(1)

		go func() {
			defer all.Done()

			for i := k; i < len(file.Scenes); i += readers {
				answers[i] = own.Window(loadFrame(t, moneyScenesDir+file.Scenes[i].File)).String()
			}
		}()
	}

	all.Wait()

	for i := range file.Scenes {
		s := file.Scenes[i]
		want := ""

		if s.Expect != nil {
			want = *s.Expect
		}

		got := answers[i]
		assert.Equal(t, want, got, s.File)

		if s.Answer != nil {
			assert.Equal(t, *s.Answer, got, "%s: the recorded answer", s.File)
		} else {
			assert.Empty(t, got, "%s: the recorded answer", s.File)
		}

		seen[want]++

		if s.Width > DefaultRules().Money.LookWidth {
			wide++
		}
	}

	assert.Equal(t, 113, len(file.Scenes))
	assert.Equal(t, 17, seen["shop"])
	assert.Equal(t, 17, seen["storage"])
	assert.Equal(t, 17, seen["trade"])
	assert.Equal(t, 49, wide, "pictures wider than the look width are shrunk first")

	assert.Equal(t, valobj.MoneyNone, box.Window(nil))
	assert.Equal(t, valobj.MoneyNone, box.Window(pixel.NewFrame(0, 0)))
}

// The money windows are told the same on a picture whose pixels are
// repeated (it is looked at at its own size), wherever its blocks start.
func TestMesosBoxTellsTheMoneyWindowsOnARepeatedPicture(t *testing.T) {
	t.Parallel()

	box := testMesosBox(t)
	kinds := []string{"shop", "storage", "trade", "none", "chat"}
	grounds := []string{"noise", "blobs"}

	for i := range kinds {
		for j := range grounds {
			name := "money_1280_" + kinds[i] + "_" + grounds[j] + ".png"
			frame := loadFrame(t, moneyScenesDir+name)
			want := box.Window(frame)

			if i < 3 {
				require.Equal(t, kinds[i], want.String(), name)
			} else {
				require.Equal(t, valobj.MoneyNone, want, name)
			}

			for n := 2; n <= 3; n++ {
				big := blocks(frame, n)

				assert.Equal(t, n, box.repeat(big, whole(big)).n, name)
				assert.Equal(t, want, box.Window(big), "%s, every pixel %d times", name, n)
				assert.Equal(t, want, box.Window(shifted(big)), "%s, every pixel %d times, one pixel in", name, n)
			}
		}
	}

	// A whole screen, doubled: two buttons that are no pair stay none, and
	// a shop stays a shop.
	for i := range 2 {
		name := []string{"money_1280_mismatch_stripes.png", "money_1280_shop_stripes.png"}[i]
		frame := loadFrame(t, moneyScenesDir+name)
		big := blocks(frame, 2)

		assert.Equal(t, 2, box.repeat(big, whole(big)).n, name)
		assert.Equal(t, box.Window(frame), box.Window(big), name)
		assert.Equal(t, []valobj.MoneyWindow{valobj.MoneyNone, valobj.MoneyShop}[i], box.Window(big), name)
	}
}

// shifted is f moved one pixel right and one down on a grey ground, so
// that the blocks of a picture whose pixels are repeated start one pixel
// in, as the owner's game in a window does.
func shifted(f *valobj.Frame) *valobj.Frame {
	out := pixel.NewFrame(f.Width+1, f.Height+1)
	fill(out, whole(out), 128, 128, 128)

	for y := range f.Height {
		copy(out.Pix[(y+1)*out.Stride+4:(y+1)*out.Stride+4+f.Width*4], f.Pix[y*f.Stride:y*f.Stride+f.Width*4])
	}

	return out
}

// A display with two or three pixels per point shows every pixel of the
// game's picture as a block. When the game has smoothed its interface to a
// UI scale that is not whole, that is neither of the two drawings the
// reader knows; it reads such a picture at its own size instead. Measured
// on the owner's full-screen game: the interface at 1.32, every pixel
// doubled.
func TestMesosBoxReadsARepeatedPictureAtItsOwnSize(t *testing.T) {
	t.Parallel()

	scenes := loadMesosScenes(t)
	box := testMesosBox(t)
	read, declined := 0, 0

	for i := range scenes {
		s := scenes[i]
		if s.DrawnAt == 1.0 || s.DrawnAt == 2.0 || s.DrawnAt == 3.0 || (s.Kind != "plain" && s.Kind != "covered" && s.Kind != "noisy" && s.Kind != "seethrough") {
			continue
		}

		frame := loadFrame(t, mesosScenesDir+s.File)
		plain := box.Read(frame, valobj.Rect{}, s.Scales, nil, false)

		for n := 2; n <= 3; n++ {
			scales := make([]float64, 0, len(s.Scales)+2)
			for j := range s.Scales {
				scales = append(scales, s.Scales[j]*float64(n))
			}

			// The whole steps a window that tall offers come after.
			scales = append(scales, float64(n), 1.0)

			big := blocks(frame, n)
			look := box.Read(big, valobj.Rect{}, scales, nil, false)

			require.Equal(t, plain.Status, look.Status, "%s at %dx", s.File, n)

			if look.Status != valobj.LookOK {
				declined++

				continue
			}

			read++

			require.NotNil(t, s.Value, s.File)
			assert.Equal(t, *s.Value, look.Value, "%s at %dx", s.File, n)
			assert.Equal(t, n, look.Spot.Repeat, s.File)
			assert.False(t, look.Spot.Block, s.File)
			assert.InDelta(t, plain.Spot.Scale*float64(n), look.Spot.Scale, 1e-9, s.File)
			assert.Equal(t, valobj.Rect{X: plain.Spot.Rect.X * n, Y: plain.Spot.Rect.Y * n, W: plain.Spot.Rect.W * n, H: plain.Spot.Rect.H * n}, look.Spot.Rect, s.File)
			assert.InDelta(t, plain.Spot.Corner.X*float64(n), look.Spot.Corner.X, 1e-9, s.File)
			assert.Equal(t, look.Spot.Rect, look.Boxes[0].Rect, s.File)

			// Between two searches the Screen reads a crop round the box
			// with the spot of the last read: on any pixel, not only on a
			// whole block.
			r := look.Spot.Rect
			crop := valobj.Rect{X: r.X - 2*r.H - 1, Y: r.Y - r.H - 1, W: r.W + 4*r.H + 1, H: 3*r.H + 1}

			again := box.Read(big, crop, []float64{look.Spot.Scale}, &look.Spot, false)
			require.Equal(t, valobj.LookOK, again.Status, "%s at %dx: the crop", s.File, n)
			assert.Equal(t, *s.Value, again.Value, s.File)
			assert.Equal(t, look.Spot, again.Spot, s.File)

			// (The two reads that follow, on the scenes drawn under 2x:
			// the larger ones say nothing more and cost many times as
			// much under the race detector.)
			if s.DrawnAt >= 2.0 {
				continue
			}

			// The blocks may start on any pixel (the owner's game in a
			// window starts one pixel in, after the window's border), and
			// a spot from one pixel away is no reason to read wrongly.
			off := box.Read(shifted(big), valobj.Rect{}, scales, &look.Spot, false)
			require.Equal(t, valobj.LookOK, off.Status, "%s at %dx, one pixel in", s.File, n)
			assert.Equal(t, *s.Value, off.Value, s.File)
			assert.Equal(t, n, off.Spot.Repeat, s.File)
			assert.Equal(t, valobj.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W, H: r.H}, off.Spot.Rect, s.File)

			// One pixel of the picture that is not repeated (the display
			// drew something of its own there) and it is read as it is:
			// to the same number or not at all, never to another.
			marked := pixel.Copy(big)
			marked.Pix[(marked.Height-20*n)*marked.Stride+(marked.Width/2+1)*4] ^= 0x40

			as := box.Read(marked, valobj.Rect{}, scales, nil, false)
			if as.Status == valobj.LookOK {
				assert.Equal(t, *s.Value, as.Value, "%s at %dx, read as it is", s.File, n)
				assert.Zero(t, as.Spot.Repeat, s.File)
			}
		}
	}

	t.Logf("smoothed scenes with every pixel repeated two and three times: %d read, %d declined", read, declined)

	assert.Greater(t, read, 20)
	assert.Greater(t, declined, 5)
}

// A picture doubled block for block of which not every pixel is repeated
// (the display drew something of its own over the game) is not read at its
// own size: the block drawing reads it at the scale it has, as it did
// before repeated pictures were told.
func TestMesosBoxReadsBlocksThatAreNotAllRepeated(t *testing.T) {
	t.Parallel()

	box := testMesosBox(t)
	frame := loadFrame(t, mesosScenesDir+"box_x1.0000_24697.png")

	for n := 2; n <= 3; n++ {
		doubled := blocks(frame, n)

		on := box.Read(doubled, valobj.Rect{}, []float64{float64(n), 1.0}, nil, false)
		require.Equal(t, valobj.LookOK, on.Status)
		assert.Equal(t, n, on.Spot.Repeat, "all of it repeated: read at its own size")
		assert.True(t, on.Spot.Block)

		// One pixel under the box, well inside the picture.
		marked := pixel.Copy(doubled)
		marked.Pix[(65*n+1)*marked.Stride+(150*n+1)*4+1] ^= 0x40

		off := box.Read(marked, valobj.Rect{}, []float64{float64(n), 1.0}, nil, false)
		require.Equal(t, valobj.LookOK, off.Status, "%dx", n)
		assert.Equal(t, int64(24697), off.Value)
		assert.Zero(t, off.Spot.Repeat)
		assert.True(t, off.Spot.Block)
		assert.InDelta(t, float64(n), off.Spot.Scale, 1e-9)

		// The same box, to the pixel or two the frame lines are placed by
		// on the shrunk picture.
		assert.InDelta(t, on.Spot.Rect.X, off.Spot.Rect.X, 2)
		assert.InDelta(t, on.Spot.Rect.Y, off.Spot.Rect.Y, 2)
		assert.InDelta(t, on.Spot.Rect.W, off.Spot.Rect.W, 2)
		assert.Equal(t, on.Spot.Rect.H, off.Spot.Rect.H)

		// A pixel changed in the picture's outermost blocks is a window's
		// border or shadow: it is still read at its own size.
		edged := pixel.Copy(doubled)
		edged.Pix[3*edged.Stride+5*4] ^= 0x40

		edge := box.Read(edged, valobj.Rect{}, []float64{float64(n), 1.0}, nil, false)
		require.Equal(t, valobj.LookOK, edge.Status, "%dx", n)
		assert.Equal(t, int64(24697), edge.Value)
		assert.Equal(t, n, edge.Spot.Repeat)

		// One pixel in from the corner, as the owner's game in a window.
		in := box.Read(shifted(doubled), valobj.Rect{}, []float64{float64(n), 1.0}, nil, false)
		require.Equal(t, valobj.LookOK, in.Status, "%dx", n)
		assert.Equal(t, int64(24697), in.Value)
		assert.Equal(t, n, in.Spot.Repeat)
		assert.Equal(t, valobj.Rect{X: on.Spot.Rect.X + 1, Y: on.Spot.Rect.Y + 1, W: on.Spot.Rect.W, H: on.Spot.Rect.H}, in.Spot.Rect)
	}
}

// closeComma is a 1x scene with every comma of its number given three
// pixels of room instead of four: one of the two empty columns right of
// each comma is taken out, and what is left of it moves one pixel right.
// spot is where the reader found the number in the scene as drawn.
func closeComma(f *valobj.Frame, spot valobj.MesosSpot, commas int) *valobj.Frame {
	out := pixel.Copy(f)
	ox := int(math.Round(spot.Corner.X))

	for c := 1; c <= commas; c++ {
		// The column left of the cell of the digit right of the comma,
		// after the commas right of this one were moved.
		gone := ox - 6*(3*c-1) - 3*(c-1) - 1

		for y := spot.Rect.Y; y < spot.Rect.Y+spot.Rect.H; y++ {
			row := out.Pix[y*out.Stride:]

			for x := gone; x > spot.Rect.X+20; x-- {
				copy(row[x*4:x*4+4], row[(x-1)*4:(x-1)*4+4])
			}
		}
	}

	return out
}

// The comma takes four design pixels in the font and the drawn frames,
// and three in the owner's game (measured on six captures of 2026-12-12:
// the digits either side of the comma start 8.94 design pixels apart). The
// font's room is tried first, the measured one second; neither reads the
// other's picture to a wrong number.
func TestMesosBoxReadsACommaWithThreePixelsOfRoom(t *testing.T) {
	t.Parallel()

	box := testMesosBox(t)

	onlyFour := DefaultRules()
	onlyFour.Mesos.CommaRooms = []float64{4}
	fontRoom := NewMesosBox(onlyFour, testMesosFont(t))

	tests := []struct {
		file   string
		value  int64
		commas int
	}{
		{"box_x1.0000_1234.png", 1234, 1},
		{"box_x1.0000_24697.png", 24697, 1},
		{"box_x1.0000_9999999.png", 9999999, 2},
		{"box_x1.0000_123456789.png", 123456789, 2},
	}

	declined := 0

	for i := range tests {
		tt := tests[i]
		frame := loadFrame(t, mesosScenesDir+tt.file)

		drawn := box.Read(frame, valobj.Rect{}, []float64{1.0}, nil, false)
		require.Equal(t, valobj.LookOK, drawn.Status, tt.file)
		assert.Equal(t, tt.value, drawn.Value, tt.file)
		assert.InDelta(t, 4.0, drawn.Spot.Comma, 1e-9, "%s: the font's room", tt.file)

		close := closeComma(frame, drawn.Spot, tt.commas)

		look := box.Read(close, valobj.Rect{}, []float64{1.0}, nil, false)
		require.Equal(t, valobj.LookOK, look.Status, tt.file)
		assert.Equal(t, tt.value, look.Value, tt.file)
		assert.InDelta(t, 3.0, look.Spot.Comma, 1e-9, tt.file)
		assert.Equal(t, drawn.Spot.Corner, look.Spot.Corner, tt.file)

		// With the spot of the last read, the room it found is the one it
		// tries; a spot with the other room still ends at the right number.
		again := box.Read(close, valobj.Rect{}, []float64{1.0}, &look.Spot, false)
		require.Equal(t, valobj.LookOK, again.Status, tt.file)
		assert.Equal(t, tt.value, again.Value, tt.file)
		assert.Equal(t, look.Spot, again.Spot, tt.file)

		other := box.Read(close, valobj.Rect{}, []float64{1.0}, &drawn.Spot, false)
		require.Equal(t, valobj.LookOK, other.Status, tt.file)
		assert.Equal(t, tt.value, other.Value, tt.file)
		assert.InDelta(t, 3.0, other.Spot.Comma, 1e-9, tt.file)

		// Doubled block for block it reads the same.
		doubled := box.Read(shifted(blocks(close, 2)), valobj.Rect{}, []float64{2.0, 1.0}, nil, false)
		require.Equal(t, valobj.LookOK, doubled.Status, tt.file)
		assert.Equal(t, tt.value, doubled.Value, tt.file)

		// The font's room alone never reads it to another number: a
		// single digit left of the comma still fits one pixel off, more
		// digits do not.
		if alone := fontRoom.Read(close, valobj.Rect{}, []float64{1.0}, nil, false); alone.Status == valobj.LookOK {
			assert.Equal(t, tt.value, alone.Value, tt.file)
		} else {
			declined++
		}
	}

	assert.Equal(t, 3, declined, "what the font's room alone leaves unread")

	// A number without a comma has no room to tell: it reads as before.
	short := box.Read(loadFrame(t, mesosScenesDir+"box_x1.0000_7.png"), valobj.Rect{}, []float64{1.0}, nil, false)
	require.Equal(t, valobj.LookOK, short.Status)
	assert.Equal(t, int64(7), short.Value)
	assert.InDelta(t, 4.0, short.Spot.Comma, 1e-9)
}
