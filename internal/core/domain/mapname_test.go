package domain

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeTextReader is a text reader that says what the test wrote down: call
// n gives answers[n], or errs[n] when that is set. A call past the end of
// both gives one empty string per picture. It keeps the pictures and the
// time of every call.
type fakeTextReader struct {
	answers [][]string
	errs    []error

	calls [][]valobj.Gray
	nows  []time.Time
}

func (f *fakeTextReader) ReadLines(_ context.Context, images []valobj.Gray, now time.Time) ([]string, error) {
	at := len(f.calls)
	f.calls = append(f.calls, images)
	f.nows = append(f.nows, now)

	if at < len(f.errs) && f.errs[at] != nil {
		return nil, f.errs[at]
	}

	if at < len(f.answers) {
		return f.answers[at], nil
	}

	return make([]string, len(images)), nil
}

// textTestTries is n tries that all gave text.
func textTestTries(n int, text string) []string {
	out := make([]string, 0, n)

	for range n {
		out = append(out, text)
	}

	return out
}

// textTestJoin is the tries of several groups, one after the other.
func textTestJoin(groups ...[]string) []string {
	var out []string

	for i := range groups {
		out = append(out, groups[i]...)
	}

	return out
}

// textTestFlat is a w x h frame of one colour.
func textTestFlat(w, h int, b, g, r uint8) *valobj.Frame {
	f := pixel.NewFrame(w, h)
	textTestPaint(f, valobj.Rect{W: w, H: h}, b, g, r)

	return f
}

// textTestPaint fills the part of area inside f with one colour.
func textTestPaint(f *valobj.Frame, area valobj.Rect, b, g, r uint8) {
	area = pixel.Clip(area, f.Width, f.Height)

	for y := area.Y; y < area.Y+area.H; y++ {
		for x := area.X; x < area.X+area.W; x++ {
			at := y*f.Stride + x*4
			f.Pix[at], f.Pix[at+1], f.Pix[at+2], f.Pix[at+3] = b, g, r, 0xff
		}
	}
}

// textTestWhite fills area with white: a letter, as the readers of white
// text see one.
func textTestWhite(f *valobj.Frame, area valobj.Rect) {
	textTestPaint(f, area, 255, 255, 255)
}

// The picture the map name tests draw: a dark frame with the minimap's
// light-blue info box, and in it the map's icon, the street's name and,
// under it, the map's name, each letter a white block. The EXP digits are
// 16 pixels tall.
const (
	textTestMapGlyph float64 = 16

	textTestMapWidth  int = 600
	textTestMapHeight int = 300

	// The blue of the box: hue 100, saturation 64, value 204, which is
	// what Rules.Map asks for.
	textTestBoxBlue  uint8 = 204
	textTestBoxGreen uint8 = 187
	textTestBoxRed   uint8 = 153

	// The name's letters: five of 12 x 16 pixels, 16 from one to the
	// next.
	textTestNameLetters int = 5
	textTestNameX       int = 160
	textTestNameY       int = 110
	textTestNameStep    int = 16
	textTestLetterW     int = 12
	textTestLetterH     int = 16
)

// textTestMapPatch is where the tests draw the info box, and
// textTestMapBox what FindBox is to make of it: cut to round(7.3 x 16) =
// 117 pixels.
func textTestMapPatch() valobj.Rect {
	return valobj.Rect{X: 20, Y: 30, W: 460, H: 120}
}

func textTestMapBox() valobj.Rect {
	return valobj.Rect{X: 20, Y: 30, W: 460, H: 117}
}

// textTestMapLine is the name's letters with the two pixels round them
// that the name reader cuts out.
func textTestMapLine() valobj.Rect {
	return valobj.Rect{
		X: textTestNameX - 2,
		Y: textTestNameY - 2,
		W: (textTestNameLetters-1)*textTestNameStep + textTestLetterW + 4,
		H: textTestLetterH + 4,
	}
}

// textTestBoxOnly is the dark frame with the info box in it and nothing
// in the box.
func textTestBoxOnly(t testing.TB) *valobj.Frame {
	t.Helper()

	rules := DefaultRules().Map
	blue := pixel.NewHSVTable().Of(textTestBoxBlue, textTestBoxGreen, textTestBoxRed)

	require.Equal(t, pixel.HSVColor{H: uint8(rules.BoxHue), S: uint8(rules.BoxSat), V: uint8(rules.BoxVal)}, blue)

	f := textTestFlat(textTestMapWidth, textTestMapHeight, 20, 20, 20)
	textTestPaint(f, textTestMapPatch(), textTestBoxBlue, textTestBoxGreen, textTestBoxRed)

	return f
}

// textTestMapScene is the whole picture: the box, the icon's side of it
// with white blocks of a letter's size on the name's line (which are not
// text: the name reader skips the icon), the street's name and the map's
// name.
func textTestMapScene(t testing.TB) *valobj.Frame {
	t.Helper()

	f := textTestBoxOnly(t)

	// On the icon: 0.85 of the box's height from its left is skipped,
	// which is up to x = 20 + 99.
	for i := range 3 {
		textTestWhite(f, valobj.Rect{X: 40 + i*textTestNameStep, Y: textTestNameY, W: textTestLetterW, H: textTestLetterH})
	}

	// The street's name: the upper line.
	for i := range 6 {
		textTestWhite(f, valobj.Rect{X: 150 + i*16, Y: 50, W: 10, H: 14})
	}

	// The map's name: the lower line.
	for i := range textTestNameLetters {
		textTestWhite(f, valobj.Rect{X: textTestNameX + i*textTestNameStep, Y: textTestNameY, W: textTestLetterW, H: textTestLetterH})
	}

	return f
}

// textTestMapName is the map name reader over text and the tests' list of
// maps.
func textTestMapName(text ports.TextReader) *MapName {
	return NewMapName(DefaultRules(), text, mapsTestMaps())
}

func TestMapNameIsThePort(t *testing.T) {
	var reader ports.MapName = textTestMapName(&fakeTextReader{})

	_, ok := reader.FindBox(textTestFlat(40, 40, 20, 20, 20), valobj.Rect{}, textTestMapGlyph)

	assert.False(t, ok)
}

func TestMapNameDefaultRules(t *testing.T) {
	// The box search and the name reader, number for number.
	rules := DefaultRules().Map

	assert.Equal(t, 100, rules.BoxHue)
	assert.Equal(t, 8, rules.HueNear)
	assert.Equal(t, 64, rules.BoxSat)
	assert.Equal(t, 30, rules.SatNear)
	assert.Equal(t, 204, rules.BoxVal)
	assert.Equal(t, 30, rules.ValNear)
	assert.Equal(t, 7.3, rules.BoxMaxHeight)
	assert.Equal(t, 10.0, rules.BoxMinWidth)
	assert.Equal(t, 4.0, rules.BoxMinHeight)
	assert.Equal(t, 0.85, rules.IconSkip)
	assert.Equal(t, 0.5, rules.White)
	assert.Equal(t, 0.3, rules.GlyphMinHeight)
	assert.Equal(t, 1.6, rules.GlyphMaxHeight)
	assert.Equal(t, 2.5, rules.GlyphMaxWidth)
	assert.Equal(t, 0.5, rules.LineNear)
	assert.Equal(t, 3, rules.LineMin)
	assert.Equal(t, 2, rules.Pad)
	assert.Equal(t, 2, rules.MinVotes)

	// The name is read at heights 36, 48 and 60, enlarged when the scale is
	// over 0.5, with a border of 24; whiteness is (v - 150) / 90 and
	// (80 - s) / 50.
	text := DefaultRules().Text

	assert.Equal(t, []float64{36, 48, 60}, text.Heights)
	assert.Equal(t, 0.5, text.Binary)
	assert.Equal(t, 24, text.Border)
	assert.Equal(t, 150.0, text.WhiteValFrom)
	assert.Equal(t, 90.0, text.WhiteValSpan)
	assert.Equal(t, 80.0, text.WhiteSatUntil)
	assert.Equal(t, 50.0, text.WhiteSatSpan)
}

func TestMapNameFindBox(t *testing.T) {
	reader := textTestMapName(&fakeTextReader{})

	frames := []*valobj.Frame{textTestBoxOnly(t), textTestMapScene(t)}

	for i := range frames {
		// An empty area is the whole frame.
		box, ok := reader.FindBox(frames[i], valobj.Rect{}, textTestMapGlyph)

		require.True(t, ok)
		assert.Equal(t, textTestMapBox(), box, "cut to the info box's height")

		// An area of its own: the box is still in the frame's pixels.
		box, ok = reader.FindBox(frames[i], valobj.Rect{X: 10, Y: 12, W: 520, H: 200}, textTestMapGlyph)

		require.True(t, ok)
		assert.Equal(t, textTestMapBox(), box)

		// An area that reaches past the frame is clipped to it.
		box, ok = reader.FindBox(frames[i], valobj.Rect{X: -50, Y: -50, W: 5000, H: 5000}, textTestMapGlyph)

		require.True(t, ok)
		assert.Equal(t, textTestMapBox(), box)
	}
}

func TestMapNameFindBoxKeepsAShortBoxAsItIs(t *testing.T) {
	reader := textTestMapName(&fakeTextReader{})

	// 100 pixels is under round(7.3 x 16) = 117: nothing is cut.
	f := textTestFlat(textTestMapWidth, textTestMapHeight, 20, 20, 20)
	textTestPaint(f, valobj.Rect{X: 20, Y: 30, W: 460, H: 100}, textTestBoxBlue, textTestBoxGreen, textTestBoxRed)

	box, ok := reader.FindBox(f, valobj.Rect{}, textTestMapGlyph)

	require.True(t, ok)
	assert.Equal(t, valobj.Rect{X: 20, Y: 30, W: 460, H: 100}, box)

	// With the minimap under it the patch is far taller: only the top is
	// the info box.
	textTestPaint(f, valobj.Rect{X: 20, Y: 30, W: 460, H: 250}, textTestBoxBlue, textTestBoxGreen, textTestBoxRed)

	box, ok = reader.FindBox(f, valobj.Rect{}, textTestMapGlyph)

	require.True(t, ok)
	assert.Equal(t, textTestMapBox(), box)
}

func TestMapNameFindBoxNeedsABoxOfItsSize(t *testing.T) {
	reader := textTestMapName(&fakeTextReader{})

	// "w >= 10 * gh and h >= 4 * gh": 160 x 64 at 16 pixel digits.
	sizes := []valobj.Rect{
		{X: 20, Y: 30, W: 160, H: 64},
		{X: 20, Y: 30, W: 159, H: 64},
		{X: 20, Y: 30, W: 160, H: 63},
		{X: 20, Y: 30, W: 30, H: 200},
		{X: 20, Y: 30, W: 400, H: 10},
	}
	found := []bool{true, false, false, false, false}

	for i := range sizes {
		f := textTestFlat(textTestMapWidth, textTestMapHeight, 20, 20, 20)
		textTestPaint(f, sizes[i], textTestBoxBlue, textTestBoxGreen, textTestBoxRed)

		box, ok := reader.FindBox(f, valobj.Rect{}, textTestMapGlyph)

		assert.Equal(t, found[i], ok, "%+v", sizes[i])

		if found[i] {
			assert.Equal(t, sizes[i], box)
		} else {
			assert.Equal(t, valobj.Rect{}, box)
		}
	}
}

func TestMapNameFindBoxNoBox(t *testing.T) {
	reader := textTestMapName(&fakeTextReader{})
	dark := textTestFlat(textTestMapWidth, textTestMapHeight, 20, 20, 20)
	scene := textTestMapScene(t)

	_, ok := reader.FindBox(dark, valobj.Rect{}, textTestMapGlyph)
	assert.False(t, ok, "no light blue in the picture")

	_, ok = reader.FindBox(textTestFlat(textTestMapWidth, textTestMapHeight, 255, 255, 255), valobj.Rect{}, textTestMapGlyph)
	assert.False(t, ok, "white is not the box's blue")

	_, ok = reader.FindBox(scene, valobj.Rect{}, 0)
	assert.False(t, ok, "no digit height")

	_, ok = reader.FindBox(scene, valobj.Rect{}, -3)
	assert.False(t, ok, "no digit height")

	_, ok = reader.FindBox(scene, valobj.Rect{X: 700, Y: 10, W: 50, H: 50}, textTestMapGlyph)
	assert.False(t, ok, "an area outside the picture")

	_, ok = reader.FindBox(scene, valobj.Rect{X: 500, Y: 160, W: 90, H: 120}, textTestMapGlyph)
	assert.False(t, ok, "an area beside the box")

	_, ok = reader.FindBox(scene, valobj.Rect{X: 0, Y: 0, W: 100, H: 300}, textTestMapGlyph)
	assert.False(t, ok, "too little of the box in the area: 80 pixels wide")
}

func TestMapNameFindBoxColour(t *testing.T) {
	reader := textTestMapName(&fakeTextReader{})
	rules := DefaultRules().Map
	table := pixel.NewHSVTable()

	// A lighter, stronger blue still inside every limit, and blues that
	// leave one limit each.
	near := table.Of(220, 197, 151)

	require.LessOrEqual(t, absInt(int(near.H)-rules.BoxHue), rules.HueNear)
	require.LessOrEqual(t, absInt(int(near.S)-rules.BoxSat), rules.SatNear)
	require.LessOrEqual(t, absInt(int(near.V)-rules.BoxVal), rules.ValNear)
	require.NotEqual(t, uint8(rules.BoxVal), near.V)

	f := textTestFlat(textTestMapWidth, textTestMapHeight, 20, 20, 20)
	textTestPaint(f, textTestMapPatch(), 220, 197, 151)

	box, ok := reader.FindBox(f, valobj.Rect{}, textTestMapGlyph)

	require.True(t, ok)
	assert.Equal(t, textTestMapBox(), box)

	// Too bright, too grey, another hue.
	others := [][3]uint8{{250, 229, 188}, {204, 200, 190}, {153, 187, 204}}

	for i := range others {
		c := table.Of(others[i][0], others[i][1], others[i][2])
		inside := absInt(int(c.H)-rules.BoxHue) <= rules.HueNear &&
			absInt(int(c.S)-rules.BoxSat) <= rules.SatNear &&
			absInt(int(c.V)-rules.BoxVal) <= rules.ValNear

		require.False(t, inside, "%v is %+v", others[i], c)

		f := textTestFlat(textTestMapWidth, textTestMapHeight, 20, 20, 20)
		textTestPaint(f, textTestMapPatch(), others[i][0], others[i][1], others[i][2])

		_, ok := reader.FindBox(f, valobj.Rect{}, textTestMapGlyph)

		assert.False(t, ok, "%v", others[i])
	}
}

func TestMapNameFindBoxTakesTheLargestPatch(t *testing.T) {
	reader := textTestMapName(&fakeTextReader{})

	small := valobj.Rect{X: 10, Y: 10, W: 170, H: 70}
	large := valobj.Rect{X: 200, Y: 150, W: 300, H: 100}

	f := textTestFlat(textTestMapWidth, textTestMapHeight, 20, 20, 20)
	textTestPaint(f, small, textTestBoxBlue, textTestBoxGreen, textTestBoxRed)
	textTestPaint(f, large, textTestBoxBlue, textTestBoxGreen, textTestBoxRed)

	box, ok := reader.FindBox(f, valobj.Rect{}, textTestMapGlyph)

	require.True(t, ok)
	assert.Equal(t, large, box)

	// Looked for only where the small one is, the small one is the box.
	box, ok = reader.FindBox(f, valobj.Rect{X: 0, Y: 0, W: 190, H: 100}, textTestMapGlyph)

	require.True(t, ok)
	assert.Equal(t, small, box)
}

// textTestMapCase is the answers of the tries at the name line and what the
// look is to say.
type textTestMapCase struct {
	name    string
	answers []string
	text    string
	votes   int
	tries   int
	why     string
}

func TestMapNameReadVotes(t *testing.T) {
	// The made-up names stand in for real ones: the game has "Deep Valley
	// I" and "Deep Valley II" but no "Deep Valley", and no "Halloween Event
	// Field".
	const (
		event    string = "Harvest Festival Field"
		eventOff string = "Harvest Festival Fleld"
	)

	cases := []textTestMapCase{
		{
			name:    "a name on the list is read from a plurality, in the list's spelling",
			answers: textTestJoin(textTestTries(5, mapsTestMeadow2), textTestTries(1, "Mushroom Meadow")),
			text:    mapsTestMeadow2, votes: 5, tries: 6,
		},
		{
			name:    "every try gives the listed name",
			answers: textTestTries(6, mapsTestMeadow2),
			text:    mapsTestMeadow2, votes: 6, tries: 6,
		},
		{
			name:    "a near miss of a listed name is snapped to the list",
			answers: textTestJoin(textTestTries(4, "Mushroon Meadow II"), textTestTries(2, mapsTestMeadow2)),
			text:    mapsTestMeadow2, votes: 4, tries: 6,
		},
		{
			name:    "a near miss every try gives is snapped too",
			answers: textTestTries(6, "Old Quarrv Shaft 1"),
			text:    mapsTestShaft1, votes: 6, tries: 6,
		},
		{
			name:    "a listed name in another spelling comes out in the list's",
			answers: textTestJoin(textTestTries(3, "amber coast west ii"), textTestTries(2, "Amber Coast West"), textTestTries(1, "")),
			text:    mapsTestCoast, votes: 3, tries: 5,
		},
		{
			name:    "the answers are cleaned before they are counted",
			answers: []string{"Mushroom Meadow Il\n", " Mushroom Meadow II ", "Mushroom Meadow lI", "Mushroom  Meadow ||", "Mushroom Meadow II.", "\"Mushroom Meadow II\""},
			text:    mapsTestMeadow2, votes: 6, tries: 6,
		},
		{
			name:    "a name not on the list with a split vote is unknown, not a wrong name",
			answers: textTestJoin(textTestTries(4, "Mushroom Meadow"), textTestTries(2, "Mushroom Meadow I")),
			votes:   4, tries: 6, why: mapWhyNotListed,
		},
		{
			name:    "also a misread one, two letters off a short name",
			answers: textTestJoin(textTestTries(4, "Mushroon Meadaw II"), textTestTries(1, "Mushroon Meadawil"), textTestTries(1, "Mushroom Meadaw II")),
			votes:   4, tries: 6, why: mapWhyNotListed,
		},
		{
			name:    "a misread name in most tries is unknown",
			answers: textTestJoin(textTestTries(5, "Mushroon Meadawil"), textTestTries(1, mapsTestMeadow2)),
			votes:   5, tries: 6, why: mapWhyNotListed,
		},
		{
			name:    "a name not on the list that every try gives is kept",
			answers: textTestTries(6, event),
			text:    event, votes: 6, tries: 6,
		},
		{
			name:    "an unlisted name with one try off is unknown (no snapping of near misses)",
			answers: textTestJoin(textTestTries(5, event), textTestTries(1, eventOff)),
			votes:   5, tries: 6, why: mapWhyNotListed,
		},
		{
			name:    "tries that gave nothing do not count against an unlisted name",
			answers: textTestJoin(textTestTries(2, ""), textTestTries(4, event)),
			text:    event, votes: 4, tries: 4,
		},
		{
			name:    "nor do tries of which nothing is left after cleaning",
			answers: textTestJoin(textTestTries(3, event), []string{"??", "a", " \n"}),
			text:    event, votes: 3, tries: 3,
		},
		{
			name:    "two tries are enough for an unlisted name when no other try gave anything",
			answers: textTestJoin(textTestTries(4, ""), textTestTries(2, event)),
			text:    event, votes: 2, tries: 2,
		},
		{
			name:    "one try is not enough, on the list or not",
			answers: textTestJoin(textTestTries(1, mapsTestMeadow2), textTestTries(5, "")),
			votes:   1, tries: 1, why: mapWhyNoVotes,
		},
		{
			name:    "one try for an unlisted name is not enough",
			answers: textTestJoin(textTestTries(5, ""), textTestTries(1, event)),
			votes:   1, tries: 1, why: mapWhyNoVotes,
		},
		{
			name:    "six tries, six answers: no two agree",
			answers: []string{mapsTestMeadow2, mapsTestMeadow3, mapsTestShaft1, mapsTestShaft2, mapsTestTown, mapsTestGrove},
			votes:   1, tries: 6, why: mapWhyNoVotes,
		},
		{
			name:    "no try gave anything",
			answers: textTestTries(6, ""),
			votes:   0, tries: 0, why: mapWhyNoVotes,
		},
		{
			name:    "of two answers as common the one that came first stands (Counter.most_common)",
			answers: []string{mapsTestMeadow2, mapsTestMeadow3, mapsTestMeadow3, mapsTestMeadow2, mapsTestMeadow3, mapsTestMeadow2},
			text:    mapsTestMeadow2, votes: 3, tries: 6,
		},
		{
			name:    "...whichever that is",
			answers: []string{mapsTestMeadow3, mapsTestMeadow2, mapsTestMeadow2, mapsTestMeadow3, mapsTestMeadow2, mapsTestMeadow3},
			text:    mapsTestMeadow3, votes: 3, tries: 6,
		},
		{
			name:    "a tie between two unlisted names is no name",
			answers: textTestJoin(textTestTries(3, event), textTestTries(3, eventOff)),
			votes:   3, tries: 6, why: mapWhyNotListed,
		},
		{
			name:    "a name between two listed ones is neither",
			answers: textTestTries(6, "Fennel Grxve"),
			text:    "Fennel Grxve", votes: 6, tries: 6,
		},
		{
			name:    "...and with a try off it is no name",
			answers: textTestJoin(textTestTries(5, "Fennel Grxve"), textTestTries(1, mapsTestGrove)),
			votes:   5, tries: 6, why: mapWhyNotListed,
		},
	}

	frame := textTestMapScene(t)

	for i := range cases {
		fake := &fakeTextReader{answers: [][]string{cases[i].answers}}
		reader := textTestMapName(fake)

		look, err := reader.Read(context.Background(), frame, textTestMapBox(), textTestMapGlyph, testTime())

		require.NoError(t, err, cases[i].name)
		assert.Equal(t, valobj.TextLook{
			Text:  cases[i].text,
			Votes: cases[i].votes,
			Tries: cases[i].tries,
			Line:  textTestMapLine(),
			Why:   cases[i].why,
		}, look, cases[i].name)
		assert.Len(t, fake.calls, 1, cases[i].name)
	}
}

func TestMapNameReadWithNoList(t *testing.T) {
	// As msct ships: an empty list. Every name is unlisted, so only a name
	// all tries agree on is read, and none is set right.
	frame := textTestMapScene(t)

	cases := []textTestMapCase{
		{
			name:    "every try agrees",
			answers: textTestTries(6, mapsTestMeadow2),
			text:    mapsTestMeadow2, votes: 6, tries: 6,
		},
		{
			name:    "a misread every try gives is kept as read",
			answers: textTestTries(6, "Mushroon Meadow II"),
			text:    "Mushroon Meadow II", votes: 6, tries: 6,
		},
		{
			name:    "the name is still cleaned",
			answers: textTestTries(6, "Mushroom Meadow Il\n"),
			text:    mapsTestMeadow2, votes: 6, tries: 6,
		},
		{
			name:    "one try off: no name",
			answers: textTestJoin(textTestTries(5, mapsTestMeadow2), textTestTries(1, "Mushroom Meadow")),
			votes:   5, tries: 6, why: mapWhyNotListed,
		},
		{
			name:    "one try alone: no name",
			answers: textTestJoin(textTestTries(1, mapsTestMeadow2), textTestTries(5, "")),
			votes:   1, tries: 1, why: mapWhyNoVotes,
		},
	}

	for i := range cases {
		fake := &fakeTextReader{answers: [][]string{cases[i].answers}}
		reader := NewMapName(DefaultRules(), fake, NewMaps(DefaultRules(), entity.DefaultMaps()))

		look, err := reader.Read(context.Background(), frame, textTestMapBox(), textTestMapGlyph, testTime())

		require.NoError(t, err, cases[i].name)
		assert.Equal(t, valobj.TextLook{
			Text:  cases[i].text,
			Votes: cases[i].votes,
			Tries: cases[i].tries,
			Line:  textTestMapLine(),
			Why:   cases[i].why,
		}, look, cases[i].name)
	}
}

func TestMapNameReadShowsTheNameLine(t *testing.T) {
	fake := &fakeTextReader{answers: [][]string{textTestTries(6, mapsTestMeadow2)}}
	reader := textTestMapName(fake)
	frame := textTestMapScene(t)
	now := testTime().Add(42 * time.Second)

	box, ok := reader.FindBox(frame, valobj.Rect{}, textTestMapGlyph)
	require.True(t, ok)

	look, err := reader.Read(context.Background(), frame, box, textTestMapGlyph, now)

	require.NoError(t, err)
	assert.Equal(t, mapsTestMeadow2, look.Text)
	// The lower line, without the blocks on the icon, two pixels round
	// it, in the frame's pixels.
	assert.Equal(t, valobj.Rect{X: 158, Y: 108, W: 80, H: 20}, look.Line)

	// One batch: the line at three sizes, each once cut in two and once in
	// its greys, with 24 white pixels round it.
	require.Len(t, fake.calls, 1)
	assert.Equal(t, []time.Time{now}, fake.nows)

	pictures := fake.calls[0]
	heights := DefaultRules().Text.Heights
	border := DefaultRules().Text.Border

	require.Len(t, pictures, 2*len(heights))

	// The letters are 16 pixels tall, so the line grows by 36/16, 48/16
	// and 60/16: from 80 x 20 to 180 x 45, 240 x 60 and 300 x 75.
	widths := []int{180, 240, 300}
	talls := []int{45, 60, 75}

	for i := range pictures {
		p := &pictures[i]
		scale := heights[i/2] / float64(textTestLetterH)

		require.Equal(t, widths[i/2]+2*border, p.Width, "picture %d", i)
		require.Equal(t, talls[i/2]+2*border, p.Height, "picture %d", i)
		require.Len(t, p.Pix, p.Stride*p.Height)

		// The border is white.
		for x := range p.Width {
			require.Equal(t, uint8(255), p.Pix[x], "picture %d, top row", i)
			require.Equal(t, uint8(255), p.Pix[(border-1)*p.Stride+x], "picture %d, row %d", i, border-1)
			require.Equal(t, uint8(255), p.Pix[(p.Height-1)*p.Stride+x], "picture %d, bottom row", i)
		}

		for y := range p.Height {
			require.Equal(t, uint8(255), p.Pix[y*p.Stride], "picture %d, left column", i)
			require.Equal(t, uint8(255), p.Pix[y*p.Stride+border-1], "picture %d, column %d", i, border-1)
			require.Equal(t, uint8(255), p.Pix[y*p.Stride+p.Width-1], "picture %d, right column", i)
		}

		// Dark letters on a light ground: the middle of every letter is
		// black. The middle of every gap is the box's blue, which is
		// white in the picture cut in two and, in the greys, 255 less its
		// whiteness: (204 - 150) / 90 x (80 - 64) / 50 = 0.192 of 255,
		// cut off below the point as NumPy's astype(uint8) cuts, is 206.
		// In the cut-out the first letter starts 2 pixels in.
		ground := uint8(255)
		if i%2 == 1 {
			ground = 206
		}

		middle := border + int(scale*float64(2+textTestLetterH/2))

		for k := range textTestNameLetters {
			letter := border + int(scale*float64(2+k*textTestNameStep+textTestLetterW/2))

			assert.Equal(t, uint8(0), p.Pix[middle*p.Stride+letter], "picture %d, letter %d", i, k)

			if k+1 < textTestNameLetters {
				gap := border + int(scale*float64(2+k*textTestNameStep+textTestLetterW+(textTestNameStep-textTestLetterW)/2))

				assert.Equal(t, ground, p.Pix[middle*p.Stride+gap], "picture %d, gap %d", i, k)
			}
		}

		if i%2 == 1 {
			continue
		}

		// The first of each pair is cut in two: black or white only.
		for j := range p.Pix {
			if p.Pix[j] != 0 && p.Pix[j] != 255 {
				require.Fail(t, "a grey in a picture cut in two", "picture %d, pixel %d is %d", i, j, p.Pix[j])
			}
		}
	}
}

func TestMapNameReadNoBox(t *testing.T) {
	fake := &fakeTextReader{}
	reader := textTestMapName(fake)
	frame := textTestMapScene(t)

	boxes := []valobj.Rect{
		{},
		{X: 20, Y: 30, W: 0, H: 117},
		{X: 20, Y: 30, W: 460, H: 0},
		// Outside the picture.
		{X: 700, Y: 30, W: 460, H: 117},
		{X: 20, Y: 400, W: 460, H: 117},
		// No wider than the icon: 0.85 of 117 pixels are skipped.
		{X: 20, Y: 30, W: 99, H: 117},
		{X: 20, Y: 30, W: 50, H: 117},
	}

	for i := range boxes {
		look, err := reader.Read(context.Background(), frame, boxes[i], textTestMapGlyph, testTime())

		require.NoError(t, err)
		assert.Equal(t, valobj.TextLook{Why: mapWhyNoBox}, look, "%+v", boxes[i])
	}

	glyphs := []float64{0, -1}

	for i := range glyphs {
		look, err := reader.Read(context.Background(), frame, textTestMapBox(), glyphs[i], testTime())

		require.NoError(t, err)
		assert.Equal(t, valobj.TextLook{Why: mapWhyNoBox}, look, "digit height %v", glyphs[i])
	}

	assert.Equal(t, 0, len(fake.calls), "nothing to ask the text reader")
	assert.Equal(t, "the minimap's info box is not in the picture", mapWhyNoBox)
}

func TestMapNameReadNoLine(t *testing.T) {
	fake := &fakeTextReader{}
	reader := textTestMapName(fake)

	// An empty box.
	empty := textTestBoxOnly(t)

	// Two letters are no line (a line has at least 3).
	two := textTestBoxOnly(t)
	for i := range 2 {
		textTestWhite(two, valobj.Rect{X: textTestNameX + i*textTestNameStep, Y: textTestNameY, W: textTestLetterW, H: textTestLetterH})
	}

	// Blocks that are no letters: too small (under 0.3 of 16 pixels), too
	// tall (over 1.6), too wide (over 2.5).
	shapes := textTestBoxOnly(t)
	for i := range 4 {
		textTestWhite(shapes, valobj.Rect{X: 130 + i*8, Y: 40, W: 4, H: 4})
		textTestWhite(shapes, valobj.Rect{X: 130 + i*16, Y: 60, W: 10, H: 26})
		textTestWhite(shapes, valobj.Rect{X: 130 + i*50, Y: 110, W: 41, H: 16})
	}

	// Letters only on the icon.
	icon := textTestBoxOnly(t)
	for i := range 4 {
		textTestWhite(icon, valobj.Rect{X: 30 + i*textTestNameStep, Y: textTestNameY, W: textTestLetterW, H: textTestLetterH})
	}

	// Three letters, each on a line of its own: more than 0.5 of 16
	// pixels from one centre to the next.
	steps := textTestBoxOnly(t)
	for i := range 3 {
		textTestWhite(steps, valobj.Rect{X: 160 + i*16, Y: 40 + i*30, W: 12, H: 16})
	}

	frames := []*valobj.Frame{empty, two, shapes, icon, steps}
	names := []string{"empty", "two letters", "no letters", "on the icon", "three lines of one"}

	for i := range frames {
		look, err := reader.Read(context.Background(), frames[i], textTestMapBox(), textTestMapGlyph, testTime())

		require.NoError(t, err)
		assert.Equal(t, valobj.TextLook{Why: mapWhyNoLine}, look, names[i])
	}

	assert.Equal(t, 0, len(fake.calls), "nothing to ask the text reader")
	assert.Equal(t, "no line of text in the minimap's info box", mapWhyNoLine)
}

func TestMapNameReadTakesTheLowestLine(t *testing.T) {
	// Only the street's line: it is the lowest, so it is read.
	street := textTestBoxOnly(t)
	for i := range 6 {
		textTestWhite(street, valobj.Rect{X: 150 + i*16, Y: 50, W: 10, H: 14})
	}

	fake := &fakeTextReader{}
	look, err := textTestMapName(fake).Read(context.Background(), street, textTestMapBox(), textTestMapGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, valobj.Rect{X: 148, Y: 48, W: 5*16 + 10 + 4, H: 18}, look.Line)
	assert.Len(t, fake.calls, 1)

	// A lower line of two letters is no line: the street's stays.
	textTestWhite(street, valobj.Rect{X: 200, Y: 110, W: 12, H: 16})
	textTestWhite(street, valobj.Rect{X: 216, Y: 110, W: 12, H: 16})

	look, err = textTestMapName(&fakeTextReader{}).Read(context.Background(), street, textTestMapBox(), textTestMapGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, valobj.Rect{X: 148, Y: 48, W: 5*16 + 10 + 4, H: 18}, look.Line)

	// Letters of different heights on one line (centres within 0.5 of 16
	// pixels): one line, as tall as its tallest letter.
	mixed := textTestBoxOnly(t)
	textTestWhite(mixed, valobj.Rect{X: 160, Y: 106, W: 12, H: 20})
	textTestWhite(mixed, valobj.Rect{X: 176, Y: 114, W: 12, H: 12})
	textTestWhite(mixed, valobj.Rect{X: 192, Y: 112, W: 12, H: 14})
	textTestWhite(mixed, valobj.Rect{X: 208, Y: 114, W: 12, H: 12})

	look, err = textTestMapName(&fakeTextReader{}).Read(context.Background(), mixed, textTestMapBox(), textTestMapGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, valobj.Rect{X: 158, Y: 104, W: 64, H: 24}, look.Line)
}

func TestMapNameReadPadStaysInsideTheBox(t *testing.T) {
	// Letters at the very bottom right of the box: the two pixels round
	// them end where the box ends.
	f := textTestBoxOnly(t)
	box := textTestMapBox()

	for i := range 3 {
		textTestWhite(f, valobj.Rect{X: box.X + box.W - 12 - i*16, Y: box.Y + box.H - 16, W: 12, H: 16})
	}

	look, err := textTestMapName(&fakeTextReader{}).Read(context.Background(), f, box, textTestMapGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, valobj.Rect{X: box.X + box.W - 44 - 2, Y: box.Y + box.H - 16 - 2, W: 46, H: 18}, look.Line)
}

func TestMapNameReadPassesTheReadersErrorOn(t *testing.T) {
	frame := textTestMapScene(t)

	failures := []error{
		&valobj.ErrTextPaused{Until: testTime().Add(time.Minute)},
		&valobj.ErrTextFailed{Timeout: true, Err: context.DeadlineExceeded},
		&valobj.ErrTextCount{Want: 6, Got: 5},
		&valobj.ErrUnsupported{Feature: "text recognition"},
	}

	for i := range failures {
		fake := &fakeTextReader{errs: []error{failures[i]}}
		reader := textTestMapName(fake)

		look, err := reader.Read(context.Background(), frame, textTestMapBox(), textTestMapGlyph, testTime())

		require.Error(t, err)
		assert.Same(t, failures[i], err, "the reader's own error")
		// The line was found; nothing was read in it.
		assert.Equal(t, valobj.TextLook{Line: textTestMapLine()}, look)
		assert.Len(t, fake.calls, 1)
	}
}

func TestMapNameReadWithoutATextReader(t *testing.T) {
	reader := NewMapName(DefaultRules(), nil, mapsTestMaps())

	look, err := reader.Read(context.Background(), textTestMapScene(t), textTestMapBox(), textTestMapGlyph, testTime())

	var unsupported *valobj.ErrUnsupported

	require.ErrorAs(t, err, &unsupported)
	assert.Equal(t, valobj.TextLook{Line: textTestMapLine()}, look)

	// Where there is nothing to read, nothing is missing.
	look, err = reader.Read(context.Background(), textTestBoxOnly(t), textTestMapBox(), textTestMapGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, valobj.TextLook{Why: mapWhyNoLine}, look)
}

func TestMapNameReadThroughTheRealTextReader(t *testing.T) {
	// MapName over TextReader over a recognizer: one batch for the look,
	// and after a failure the next look is not asked at all.
	recognizer := &fakeTextRecognizer{
		answers: [][]string{textTestTries(6, "Mushroon Meadow Il")},
		errs:    []error{nil, &valobj.ErrPlatform{Op: "text recognition", Code: 3}},
	}
	reader := NewMapName(DefaultRules(), NewTextReader(DefaultRules(), recognizer), mapsTestMaps())
	frame := textTestMapScene(t)
	now := testTime()

	look, err := reader.Read(context.Background(), frame, textTestMapBox(), textTestMapGlyph, now)

	require.NoError(t, err)
	assert.Equal(t, mapsTestMeadow2, look.Text)
	require.Len(t, recognizer.calls, 1)
	assert.Len(t, recognizer.calls[0], 6)

	_, err = reader.Read(context.Background(), frame, textTestMapBox(), textTestMapGlyph, now.Add(time.Second))

	var failed *valobj.ErrTextFailed

	require.ErrorAs(t, err, &failed)
	assert.Len(t, recognizer.calls, 2)

	look, err = reader.Read(context.Background(), frame, textTestMapBox(), textTestMapGlyph, now.Add(2*time.Second))

	var paused *valobj.ErrTextPaused

	require.ErrorAs(t, err, &paused)
	assert.Equal(t, now.Add(time.Second).Add(textTestPause()), paused.Until)
	assert.Empty(t, look.Text)
	assert.Len(t, recognizer.calls, 2, "left alone")
}

func TestMapNamePrint(t *testing.T) {
	reader := textTestMapName(&fakeTextReader{})
	rules := DefaultRules().Map
	box := textTestMapBox()

	empty, ok := reader.Print(textTestBoxOnly(t), box)

	require.True(t, ok)
	require.NotNil(t, empty)
	assert.Equal(t, rules.PrintWidth, empty.Width)
	assert.Equal(t, rules.PrintHeight, empty.Height)
	require.Len(t, empty.Pix, rules.PrintWidth*rules.PrintHeight)

	for i := range empty.Pix {
		require.Equal(t, uint8(0), empty.Pix[i], "the box's blue is no text (pixel %d)", i)
	}

	named, ok := reader.Print(textTestMapScene(t), box)

	require.True(t, ok)
	require.Len(t, named.Pix, rules.PrintWidth*rules.PrintHeight)

	ones := 0

	for i := range named.Pix {
		require.LessOrEqual(t, named.Pix[i], uint8(1))

		ones += int(named.Pix[i])
	}

	assert.Positive(t, ones, "the text shows in the print")
	assert.Less(t, ones, len(named.Pix)/2)

	// The name's first letter covers the box's pixels 140..152 across and
	// 80..96 down; the print's pixel (20, 11) lies inside it.
	assert.Equal(t, uint8(1), named.Pix[11*named.Width+20])

	// A box outside the picture has no print.
	gone, ok := reader.Print(textTestMapScene(t), valobj.Rect{X: 900, Y: 30, W: 460, H: 117})

	assert.False(t, ok)
	assert.Nil(t, gone)

	gone, ok = reader.Print(textTestMapScene(t), valobj.Rect{})

	assert.False(t, ok)
	assert.Nil(t, gone)
}

func TestMapNameChanged(t *testing.T) {
	reader := textTestMapName(&fakeTextReader{})
	box := textTestMapBox()

	named, ok := reader.Print(textTestMapScene(t), box)
	require.True(t, ok)

	again, ok := reader.Print(textTestMapScene(t), box)
	require.True(t, ok)

	empty, ok := reader.Print(textTestBoxOnly(t), box)
	require.True(t, ok)

	assert.False(t, reader.Changed(named, named))
	assert.False(t, reader.Changed(named, again), "the same picture twice")
	assert.False(t, reader.Changed(empty, empty))

	// Another name: other letters on the name's line.
	other := textTestBoxOnly(t)
	for i := range 12 {
		textTestWhite(other, valobj.Rect{X: 130 + i*24, Y: textTestNameY, W: 14, H: textTestLetterH})
	}

	renamed, ok := reader.Print(other, box)
	require.True(t, ok)

	assert.True(t, reader.Changed(named, renamed))
	assert.True(t, reader.Changed(renamed, named))
	assert.True(t, reader.Changed(named, empty))

	// A missing print, or two of different sizes, are different.
	assert.True(t, reader.Changed(nil, named))
	assert.True(t, reader.Changed(named, nil))
	assert.True(t, reader.Changed(nil, nil))
	assert.True(t, reader.Changed(named, &valobj.MapPrint{Width: 2, Height: 2, Pix: make([]uint8, 4)}))
	assert.True(t, reader.Changed(&valobj.MapPrint{}, &valobj.MapPrint{}))
}

func TestMapNameChangedCountsPixels(t *testing.T) {
	reader := textTestMapName(&fakeTextReader{})
	rules := DefaultRules().Map

	// More than 0.04 of the print's pixels must differ: of 64 x 16 = 1024
	// pixels 40 may differ (0.039), 41 may not (0.04004).
	require.Equal(t, 64, rules.PrintWidth)
	require.Equal(t, 16, rules.PrintHeight)
	require.Equal(t, 0.04, rules.PrintChanged)

	blank := &valobj.MapPrint{Width: 64, Height: 16, Pix: make([]uint8, 1024)}
	some := &valobj.MapPrint{Width: 64, Height: 16, Pix: make([]uint8, 1024)}

	for i := range 40 {
		some.Pix[i*3] = 1
	}

	assert.False(t, reader.Changed(blank, some), "40 of 1024 pixels")

	some.Pix[1000] = 1

	assert.True(t, reader.Changed(blank, some), "41 of 1024 pixels")
	assert.True(t, reader.Changed(some, blank))
}
