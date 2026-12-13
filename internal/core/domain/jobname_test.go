package domain

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// The picture the class tests draw: a dark strip like the status bar, with
// EXP digits 10 pixels tall whose first one starts at x = 700 on the centre
// line y = 60. The class reader then looks at the part from 64 to 20 digit
// heights left of that and from 2.5 above the line to 3 below it: x
// 60..500, y 35..90. In it, as JobRules places them: the white HP bar, its
// label "HP" above the bar's left end, the class's letters left of the
// label on the label's line, a word further left on that line (the level),
// and the character's name on the line under it.
const (
	textTestJobGlyph float64 = 10

	textTestJobWidth  int = 800
	textTestJobHeight int = 120
	textTestJobStartX int = 700
	textTestJobStartY int = 60

	// The part looked at starts here.
	textTestJobLeft int = 60
	textTestJobTop  int = 35

	// The HP bar, in the frame's pixels: 300 into the part, 100 x 20.
	textTestBarX int = 360
	textTestBarY int = 60
	textTestBarW int = 100
	textTestBarH int = 20

	// The label's and the class's line: letters 6 x 10, the class's 9
	// apart.
	textTestRowY      int = 47
	textTestClassX    int = 260
	textTestClassStep int = 9
	textTestClassN    int = 6
	textTestJobLetter int = 6
)

// textTestJobStart is where the EXP number starts in the tests' strip.
func textTestJobStart() valobj.PointF {
	return valobj.PointF{X: float64(textTestJobStartX), Y: float64(textTestJobStartY)}
}

// textTestJobLine is the class's letters with the 0.4 digit heights (4
// pixels) round them that the class reader cuts out: from the first letter
// to the last across, and the label's line down.
func textTestJobLine() valobj.Rect {
	return valobj.Rect{
		X: textTestClassX - 4,
		Y: textTestRowY - 4,
		W: (textTestClassN-1)*textTestClassStep + textTestJobLetter + 8,
		H: 10 + 8,
	}
}

// textTestJobStrip is the dark strip with nothing in it.
func textTestJobStrip() *valobj.Frame {
	return textTestFlat(textTestJobWidth, textTestJobHeight, 20, 20, 20)
}

// textTestJobBar draws the HP bar.
func textTestJobBar(f *valobj.Frame) {
	textTestWhite(f, valobj.Rect{X: textTestBarX, Y: textTestBarY, W: textTestBarW, H: textTestBarH})
}

// textTestJobLabel draws the two letters of "HP" above the bar's left end.
func textTestJobLabel(f *valobj.Frame) {
	textTestWhite(f, valobj.Rect{X: textTestBarX + 2, Y: textTestRowY, W: textTestJobLetter, H: 10})
	textTestWhite(f, valobj.Rect{X: textTestBarX + 11, Y: textTestRowY, W: textTestJobLetter, H: 10})
}

// textTestJobLetters draws n letters on the label's line from x on.
func textTestJobLetters(f *valobj.Frame, x, n int) {
	for i := range n {
		textTestWhite(f, valobj.Rect{X: x + i*textTestClassStep, Y: textTestRowY, W: textTestJobLetter, H: 10})
	}
}

// textTestJobScene is the whole strip.
func textTestJobScene() *valobj.Frame {
	f := textTestJobStrip()

	textTestJobBar(f)
	textTestJobLabel(f)
	// The class.
	textTestJobLetters(f, textTestClassX, textTestClassN)
	// A word before it: more than 2 digit heights away.
	textTestJobLetters(f, 180, 3)

	// The character's name, on the line under the class.
	for i := range 8 {
		textTestWhite(f, valobj.Rect{X: 240 + i*textTestClassStep, Y: 65, W: textTestJobLetter, H: 10})
	}

	return f
}

// textTestJobName is the class reader over text and the game's classes.
func textTestJobName(text ports.TextReader) *JobName {
	return NewJobName(DefaultRules(), text, entity.DefaultJobs())
}

func TestJobNameIsThePort(t *testing.T) {
	var reader ports.JobName = textTestJobName(&fakeTextReader{})

	look, err := reader.Read(context.Background(), textTestJobStrip(), textTestJobStart(), textTestJobGlyph, testTime())

	require.NoError(t, err)
	assert.Empty(t, look.Text)
}

func TestJobNameDefaultRules(t *testing.T) {
	// The class reader and its cleaning, number for number.
	assert.Equal(t, JobRules{
		Left: 64, Right: 20, Up: 2.5, Down: 3,
		White:       0.3,
		BarWhite:    0.2, // msct's own, see TestJobNameFindsAFaintBar
		BarMinWidth: 9, BarMaxWidth: 20, BarMinHeight: 1.4, BarMaxHeight: 2.8, BarMinX: 24, BarMaxX: 39,
		LabelBefore: 0.5, LabelAfter: 3, LabelBelow: 0.2, LabelMinHeight: 0.6, LabelMaxHeight: 1.6,
		RowBefore: 1, RowAbove: 0.3, RowBelow: 0.4, RowMinHeight: 0.3, RowMin: 2, WordGap: 2, Pad: 0.4,
		ReadHeight: 10, MinVotes: 2, Alike: 0.72, KeepVotes: 3, MinName: 3,
	}, DefaultRules().Job)

	// The classes are the game's; the fixtures' are among them.
	assert.Contains(t, entity.DefaultJobs(), "Bandit")
	assert.Contains(t, entity.DefaultJobs(), "Rogue")
	assert.Len(t, entity.DefaultJobs(), 45)
}

// textTestJobCase is the answers of the tries at the class and what the
// look is to say.
type textTestJobCase struct {
	name    string
	answers []string
	text    string
	votes   int
	tries   int
	why     string
}

func TestJobNameReadVotes(t *testing.T) {
	cases := []textTestJobCase{
		{
			name:    "every try gives the class",
			answers: textTestTries(6, "Bandit"),
			text:    "Bandit", votes: 6, tries: 6,
		},
		{
			name:    "most tries give it",
			answers: textTestJoin(textTestTries(4, "Bandit"), textTestTries(2, "Bandlt")),
			text:    "Bandit", votes: 4, tries: 6,
		},
		{
			name:    "the other class of the fixtures",
			answers: textTestJoin(textTestTries(1, "Bandit"), textTestTries(5, "Rogue")),
			text:    "Rogue", votes: 5, tries: 6,
		},
		{
			name:    "a misread every try gives is the class most like it (0.83 alike)",
			answers: textTestTries(6, "Bandlt"),
			text:    "Bandit", votes: 6, tries: 6,
		},
		{
			name:    "...in the game's spelling: 'roque' is 0.8 like 'rogue'",
			answers: textTestJoin(textTestTries(4, "roque"), textTestTries(2, "Rogue")),
			text:    "Rogue", votes: 4, tries: 6,
		},
		{
			name:    "capitals make no difference",
			answers: textTestJoin(textTestTries(2, "BANDIT"), textTestTries(4, "")),
			text:    "Bandit", votes: 2, tries: 2,
		},
		{
			name:    "the answers are cleaned before they are counted (_clean_job)",
			answers: []string{"Bandit\n", "  Bandit  ", "Bandit.", "[Bandit]", "B4andit", "Ban-dit"},
			text:    "Bandit", votes: 6, tries: 6,
		},
		{
			name:    "a class with brackets and a comma",
			answers: textTestJoin(textTestTries(5, "Wizard (Ice,Lightning)"), textTestTries(1, "Wizard")),
			text:    "Wizard (Ice,Lightning)", votes: 5, tries: 6,
		},
		{
			name:    "...read with a slip",
			answers: textTestJoin(textTestTries(3, "Wizard  (lce,Lightning)\n"), textTestTries(3, "")),
			text:    "Wizard (Ice,Lightning)", votes: 3, tries: 3,
		},
		{
			name:    "a class of two words",
			answers: textTestJoin(textTestTries(4, "Chief Bandlt"), textTestTries(2, "Bandit")),
			text:    "Chief Bandit", votes: 4, tries: 6,
		},
		{
			// difflib: 'mage' is 0.75 like 'page' and 0.36 like 'mage
			// (fire,poison)'.
			name:    "the class most like the answer, whatever a player would say",
			answers: textTestJoin(textTestTries(2, "Mage"), textTestTries(4, "")),
			text:    "Page", votes: 2, tries: 2,
		},
		{
			name:    "of two answers as common the one that came first stands (Counter.most_common)",
			answers: []string{"Bandit", "Rogue", "Rogue", "Bandit", "", ""},
			text:    "Bandit", votes: 2, tries: 4,
		},
		{
			name:    "...whichever that is",
			answers: []string{"Rogue", "Bandit", "Bandit", "Rogue", "", ""},
			text:    "Rogue", votes: 2, tries: 4,
		},
		{
			name:    "a name like no class is kept as read when three tries gave it, in title case",
			answers: textTestJoin(textTestTries(3, "zorblax"), textTestTries(3, "")),
			text:    "Zorblax", votes: 3, tries: 3,
		},
		{
			name:    "...every word of it (str.title)",
			answers: textTestJoin(textTestTries(4, "MOON dancer"), textTestTries(2, "Bandit")),
			text:    "Moon Dancer", votes: 4, tries: 6,
		},
		{
			name:    "...but not when only two tries gave it",
			answers: textTestJoin(textTestTries(2, "zorblax"), textTestTries(4, "")),
			votes:   2, tries: 2, why: "it reads \"zorblax\", which isn't a class it knows",
		},
		{
			name:    "...even with other tries around",
			answers: textTestJoin(textTestTries(2, "zorblax"), []string{"Bandit", "Rogue", "Hermit", "Thief"}),
			votes:   2, tries: 6, why: "it reads \"zorblax\", which isn't a class it knows",
		},
		{
			name:    "one try is not enough",
			answers: textTestJoin(textTestTries(1, "Bandit"), textTestTries(5, "")),
			votes:   1, tries: 1, why: "the tries didn't agree on what it says (best guess: Bandit)",
		},
		{
			name:    "six tries, six answers: the first is the best guess",
			answers: []string{"Rogue", "Bandit", "Hermit", "Thief", "Pirate", "Cleric"},
			votes:   1, tries: 6, why: "the tries didn't agree on what it says (best guess: Rogue)",
		},
		{
			name:    "no try gave anything",
			answers: textTestTries(6, ""),
			votes:   0, tries: 0, why: "the tries didn't agree on what it says",
		},
		{
			name:    "answers of fewer than three characters are none",
			answers: []string{"ab", "ab", "HP", "HP", "12345", "a1b2"},
			votes:   0, tries: 0, why: "the tries didn't agree on what it says",
		},
	}

	frame := textTestJobScene()

	for i := range cases {
		fake := &fakeTextReader{answers: [][]string{cases[i].answers}}
		reader := textTestJobName(fake)

		look, err := reader.Read(context.Background(), frame, textTestJobStart(), textTestJobGlyph, testTime())

		require.NoError(t, err, cases[i].name)
		assert.Equal(t, valobj.TextLook{
			Text:  cases[i].text,
			Votes: cases[i].votes,
			Tries: cases[i].tries,
			Line:  textTestJobLine(),
			Why:   cases[i].why,
		}, look, cases[i].name)
		assert.Len(t, fake.calls, 1, cases[i].name)
	}
}

func TestJobNameReadShowsTheClassWord(t *testing.T) {
	fake := &fakeTextReader{answers: [][]string{textTestTries(6, "Bandit")}}
	reader := textTestJobName(fake)
	now := testTime().Add(7 * time.Second)

	look, err := reader.Read(context.Background(), textTestJobScene(), textTestJobStart(), textTestJobGlyph, now)

	require.NoError(t, err)
	assert.Equal(t, "Bandit", look.Text)
	// The last word before "HP" on the label's line: not the word before
	// it, not the label, not the name under it. In the frame's pixels.
	assert.Equal(t, valobj.Rect{X: 256, Y: 43, W: 59, H: 18}, look.Line)

	require.Len(t, fake.calls, 1)
	assert.Equal(t, []time.Time{now}, fake.nows)

	// One batch: the word at three sizes, each once cut in two and once in
	// its greys, with 24 white pixels round it. The letters are 10 pixels
	// tall, so the 59 x 18 cut-out grows by 3.6, 4.8 and 6.
	pictures := fake.calls[0]
	border := DefaultRules().Text.Border
	widths := []int{212, 283, 354}
	talls := []int{65, 86, 108}
	scales := []float64{3.6, 4.8, 6}

	require.Len(t, pictures, 6)

	for i := range pictures {
		p := &pictures[i]

		require.Equal(t, widths[i/2]+2*border, p.Width, "picture %d", i)
		require.Equal(t, talls[i/2]+2*border, p.Height, "picture %d", i)

		// Dark letters on white: the middle of each letter is black, a
		// corner of the picture white. The first letter starts 4 pixels
		// into the cut-out.
		assert.Equal(t, uint8(255), p.Pix[0], "picture %d", i)
		assert.Equal(t, uint8(255), p.Pix[len(p.Pix)-1], "picture %d", i)

		middle := border + int(scales[i/2]*9)

		for k := range textTestClassN {
			letter := border + int(scales[i/2]*float64(4+k*textTestClassStep+textTestJobLetter/2))

			assert.Equal(t, uint8(0), p.Pix[middle*p.Stride+letter], "picture %d, letter %d", i, k)
		}
	}
}

func TestJobNameReadTakesTheLastWord(t *testing.T) {
	// Letters up to 2 digit heights (20 pixels) apart are one word; a
	// wider gap starts another, and the last one is the class.
	f := textTestJobStrip()

	textTestJobBar(f)
	textTestJobLabel(f)
	textTestJobLetters(f, 200, 3)
	// 20 pixels after the third letter's end at 224: the same word.
	textTestJobLetters(f, 244, 3)

	look, err := textTestJobName(&fakeTextReader{}).Read(context.Background(), f, textTestJobStart(), textTestJobGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, valobj.Rect{X: 196, Y: 43, W: 268 - 200 + 8, H: 18}, look.Line)

	// 21 pixels: two words, and the second is read.
	g := textTestJobStrip()

	textTestJobBar(g)
	textTestJobLabel(g)
	textTestJobLetters(g, 200, 3)
	textTestJobLetters(g, 245, 3)

	look, err = textTestJobName(&fakeTextReader{}).Read(context.Background(), g, textTestJobStart(), textTestJobGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, valobj.Rect{X: 241, Y: 43, W: 269 - 245 + 8, H: 18}, look.Line)
}

func TestJobNameReadTakesTheLeftBar(t *testing.T) {
	// The HP bar is the leftmost: the MP bar is right of it. The
	// label and the class belong to the left one.
	f := textTestJobStrip()

	// Two bars, 95 and 90 wide, 250 and 350 into the part looked at.
	textTestWhite(f, valobj.Rect{X: 310, Y: textTestBarY, W: 95, H: textTestBarH})
	textTestWhite(f, valobj.Rect{X: 410, Y: textTestBarY, W: 90, H: textTestBarH})
	// "HP" over the left bar, "MP" over the right one.
	textTestJobLetters(f, 312, 2)
	textTestJobLetters(f, 412, 2)
	// The class before the left bar.
	textTestJobLetters(f, 230, 5)

	fake := &fakeTextReader{answers: [][]string{textTestTries(6, "Rogue")}}
	look, err := textTestJobName(fake).Read(context.Background(), f, textTestJobStart(), textTestJobGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, "Rogue", look.Text)
	assert.Equal(t, valobj.Rect{X: 226, Y: 43, W: 4*textTestClassStep + textTestJobLetter + 8, H: 18}, look.Line)
}

func TestJobNameReadOffScreen(t *testing.T) {
	fake := &fakeTextReader{}
	reader := textTestJobName(fake)

	// Off the edge of the screen says so (anchor 10, 150, digit height 11).
	blank := textTestFlat(900, 300, 20, 20, 20)

	look, err := reader.Read(context.Background(), blank, valobj.PointF{X: 10, Y: 150}, 11, testTime())

	require.NoError(t, err)
	assert.Equal(t, valobj.TextLook{Why: jobWhyOffScreen}, look)

	// No digit height, or a start outside the picture.
	starts := []valobj.PointF{
		{X: 600, Y: 150},
		{X: 600, Y: 150},
		{X: 600, Y: 5000},
		{X: 50000, Y: 150},
		{X: 600, Y: -500},
		{X: -600, Y: 150},
	}
	glyphs := []float64{0, -11, 11, 11, 11, 11}

	for i := range starts {
		look, err := reader.Read(context.Background(), blank, starts[i], glyphs[i], testTime())

		require.NoError(t, err)
		assert.Equal(t, valobj.TextLook{Why: jobWhyOffScreen}, look, "%+v at %v", starts[i], glyphs[i])
	}

	assert.Equal(t, 0, len(fake.calls))
	assert.Equal(t, "the status bar is off screen here", jobWhyOffScreen)
}

func TestJobNameReadNoBar(t *testing.T) {
	fake := &fakeTextReader{}
	reader := textTestJobName(fake)

	// A picture with no status bar gives no class, and says why (anchor 600,
	// 150, digit height 11, "HP bar" in the why).
	blank := textTestFlat(900, 300, 20, 20, 20)

	look, err := reader.Read(context.Background(), blank, valobj.PointF{X: 600, Y: 150}, 11, testTime())

	require.NoError(t, err)
	assert.Equal(t, valobj.TextLook{Why: jobWhyNoBar}, look)
	assert.Contains(t, look.Why, "HP bar")
	assert.Equal(t, "can't find the HP bar next to the class name", jobWhyNoBar)

	// Blobs that are no HP bar at 10 pixel digits: too narrow (under 9),
	// too thin (under 1.4), too thick (over 2.8), too far left (under 24
	// into the part).
	shapes := []valobj.Rect{
		{X: 360, Y: 60, W: 89, H: 20},
		{X: 360, Y: 60, W: 100, H: 13},
		{X: 360, Y: 60, W: 100, H: 29},
		{X: 299, Y: 60, W: 100, H: 20},
	}

	for i := range shapes {
		f := textTestJobStrip()

		textTestWhite(f, shapes[i])
		textTestJobLetters(f, shapes[i].X+2, 2)
		textTestJobLetters(f, 200, textTestClassN)

		look, err := reader.Read(context.Background(), f, textTestJobStart(), textTestJobGlyph, testTime())

		require.NoError(t, err)
		assert.Equal(t, valobj.TextLook{Why: jobWhyNoBar}, look, "%+v", shapes[i])
	}

	// The same blobs at the limits are a bar.
	bars := []valobj.Rect{
		{X: 360, Y: 60, W: 90, H: 20},
		{X: 300, Y: 60, W: 200, H: 20},
		{X: 360, Y: 60, W: 100, H: 14},
		{X: 360, Y: 60, W: 100, H: 28},
		{X: 300, Y: 60, W: 100, H: 20},
	}

	for i := range bars {
		f := textTestJobStrip()

		textTestWhite(f, bars[i])

		look, err := reader.Read(context.Background(), f, textTestJobStart(), textTestJobGlyph, testTime())

		require.NoError(t, err)
		assert.Equal(t, valobj.TextLook{Why: jobWhyNoLabel}, look, "%+v", bars[i])
	}

	// A bar that reaches out of the part looked at counts for what is
	// inside it: the part ends 20 digit heights before the EXP number, at
	// x = 500.
	cut := textTestJobStrip()

	textTestWhite(cut, valobj.Rect{X: 300, Y: 60, W: 400, H: 20})

	look, err = reader.Read(context.Background(), cut, textTestJobStart(), textTestJobGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, valobj.TextLook{Why: jobWhyNoLabel}, look)

	assert.Equal(t, 0, len(fake.calls))
}

func TestJobNameReadBarLimitsAcross(t *testing.T) {
	// With the default rules the part looked at is 44 digit heights wide,
	// so a bar can be neither over 20 wide from 24 on nor start past 39
	// and still be 9 wide. A part that ends 10 before the EXP number
	// instead of 20 (x = 600) has room for both.
	rules := DefaultRules()
	rules.Job.Right = 10

	fake := &fakeTextReader{}
	reader := NewJobName(rules, fake, entity.DefaultJobs())

	// Too wide (over 20), too far right (over 39 into the part).
	shapes := []valobj.Rect{
		{X: 300, Y: 60, W: 201, H: 20},
		{X: 451, Y: 60, W: 100, H: 20},
	}

	for i := range shapes {
		f := textTestJobStrip()

		textTestWhite(f, shapes[i])

		look, err := reader.Read(context.Background(), f, textTestJobStart(), textTestJobGlyph, testTime())

		require.NoError(t, err)
		assert.Equal(t, valobj.TextLook{Why: jobWhyNoBar}, look, "%+v", shapes[i])
	}

	bars := []valobj.Rect{
		{X: 300, Y: 60, W: 200, H: 20},
		{X: 450, Y: 60, W: 100, H: 20},
	}

	for i := range bars {
		f := textTestJobStrip()

		textTestWhite(f, bars[i])

		look, err := reader.Read(context.Background(), f, textTestJobStart(), textTestJobGlyph, testTime())

		require.NoError(t, err)
		assert.Equal(t, valobj.TextLook{Why: jobWhyNoLabel}, look, "%+v", bars[i])
	}

	assert.Equal(t, 0, len(fake.calls))
}

func TestJobNameReadNoLabel(t *testing.T) {
	fake := &fakeTextReader{}
	reader := textTestJobName(fake)

	// The bar and the class, but nothing above the bar's left end.
	bare := textTestJobStrip()

	textTestJobBar(bare)
	textTestJobLetters(bare, textTestClassX, textTestClassN)

	// Blobs that are no label: too small (under 0.6 digit heights), too
	// tall (over 1.6), too far right of the bar's left end (over 3), left
	// of it (over 0.5), or reaching below the bar's top (over 0.2).
	shapes := []valobj.Rect{
		{X: textTestBarX + 2, Y: 50, W: 6, H: 5},
		{X: textTestBarX + 2, Y: 40, W: 6, H: 17},
		{X: textTestBarX + 31, Y: textTestRowY, W: 6, H: 10},
		{X: textTestBarX - 6, Y: textTestRowY, W: 5, H: 10},
	}

	frames := []*valobj.Frame{bare}

	for i := range shapes {
		f := textTestJobStrip()

		textTestJobBar(f)
		textTestJobLetters(f, textTestClassX, textTestClassN)
		textTestWhite(f, shapes[i])

		frames = append(frames, f)
	}

	for i := range frames {
		look, err := reader.Read(context.Background(), frames[i], textTestJobStart(), textTestJobGlyph, testTime())

		require.NoError(t, err)
		assert.Equal(t, valobj.TextLook{Why: jobWhyNoLabel}, look, "frame %d", i)
	}

	assert.Equal(t, 0, len(fake.calls))
	assert.Equal(t, "can't find the HP label", jobWhyNoLabel)
}

func TestJobNameReadNoName(t *testing.T) {
	fake := &fakeTextReader{}
	reader := textTestJobName(fake)

	// The bar and its label, and nothing before them.
	none := textTestJobStrip()

	textTestJobBar(none)
	textTestJobLabel(none)

	// One letter is no name (fewer than 2 is none).
	one := textTestJobStrip()

	textTestJobBar(one)
	textTestJobLabel(one)
	textTestJobLetters(one, textTestClassX, 1)

	// Letters on other lines: the name's, under the label's line, and a
	// line above it.
	lines := textTestJobStrip()

	textTestJobBar(lines)
	textTestJobLabel(lines)

	for i := range 6 {
		textTestWhite(lines, valobj.Rect{X: 240 + i*9, Y: 65, W: 6, H: 10})
		textTestWhite(lines, valobj.Rect{X: 240 + i*9, Y: 36, W: 6, H: 7})
	}

	// A letter that ends less than a digit height before the bar is not
	// on the row: with the one before it that would be two.
	near := textTestJobStrip()

	textTestJobBar(near)
	textTestJobLabel(near)
	textTestJobLetters(near, textTestBarX-30, 1)
	textTestJobLetters(near, textTestBarX-15, 1)

	// Specks: under 0.3 digit heights tall.
	specks := textTestJobStrip()

	textTestJobBar(specks)
	textTestJobLabel(specks)

	for i := range 6 {
		textTestWhite(specks, valobj.Rect{X: 240 + i*9, Y: 50, W: 6, H: 2})
	}

	frames := []*valobj.Frame{none, one, lines, near, specks}
	names := []string{"nothing", "one letter", "other lines", "too close to the bar", "specks"}

	for i := range frames {
		look, err := reader.Read(context.Background(), frames[i], textTestJobStart(), textTestJobGlyph, testTime())

		require.NoError(t, err)
		assert.Equal(t, valobj.TextLook{Why: jobWhyNoName}, look, names[i])
	}

	assert.Equal(t, 0, len(fake.calls))
	assert.Equal(t, "no class name found left of the HP bar", jobWhyNoName)
}

func TestJobNameReadPassesTheReadersErrorOn(t *testing.T) {
	failures := []error{
		&valobj.ErrTextPaused{Until: testTime().Add(time.Minute)},
		&valobj.ErrTextFailed{Timeout: true, Err: context.DeadlineExceeded},
		&valobj.ErrTextCount{Want: 6, Got: 5},
		&valobj.ErrUnsupported{Feature: "text recognition"},
	}

	for i := range failures {
		fake := &fakeTextReader{errs: []error{failures[i]}}
		reader := textTestJobName(fake)

		look, err := reader.Read(context.Background(), textTestJobScene(), textTestJobStart(), textTestJobGlyph, testTime())

		require.Error(t, err)
		assert.Same(t, failures[i], err, "the reader's own error")
		// The word was found; nothing was read in it.
		assert.Equal(t, valobj.TextLook{Line: textTestJobLine()}, look)
		assert.Len(t, fake.calls, 1)
	}
}

func TestJobNameReadWithoutATextReader(t *testing.T) {
	reader := NewJobName(DefaultRules(), nil, entity.DefaultJobs())

	look, err := reader.Read(context.Background(), textTestJobScene(), textTestJobStart(), textTestJobGlyph, testTime())

	var unsupported *valobj.ErrUnsupported

	require.ErrorAs(t, err, &unsupported)
	assert.Equal(t, valobj.TextLook{Line: textTestJobLine()}, look)

	// Where there is nothing to read, nothing is missing.
	look, err = reader.Read(context.Background(), textTestJobStrip(), textTestJobStart(), textTestJobGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, valobj.TextLook{Why: jobWhyNoBar}, look)
}

func TestJobNameOfSeveralClassesAsAlikeTheLastByName(t *testing.T) {
	// The best ratio wins, ties to the later name: of two classes as
	// alike the one later in the alphabet, wherever it is in the list.
	// "abc" is 0.857 like "abcd" and like "abce".
	lists := [][]string{{"Abcd", "Abce"}, {"Abce", "Abcd"}, {"Zzzz", "Abce", "Abcd", "Aaaa"}}

	for i := range lists {
		fake := &fakeTextReader{answers: [][]string{textTestTries(6, "abc")}}
		reader := NewJobName(DefaultRules(), fake, lists[i])

		look, err := reader.Read(context.Background(), textTestJobScene(), textTestJobStart(), textTestJobGlyph, testTime())

		require.NoError(t, err)
		assert.Equal(t, "Abce", look.Text, "%v", lists[i])
	}
}

func TestJobNameWithNoClasses(t *testing.T) {
	// Nothing to hold the answer against: it is kept as read when three
	// tries gave it, and is no class when two did.
	lists := [][]string{nil, {}}

	for i := range lists {
		fake := &fakeTextReader{answers: [][]string{
			textTestJoin(textTestTries(3, "bandit"), textTestTries(3, "")),
			textTestJoin(textTestTries(2, "bandit"), textTestTries(4, "")),
		}}
		reader := NewJobName(DefaultRules(), fake, lists[i])

		look, err := reader.Read(context.Background(), textTestJobScene(), textTestJobStart(), textTestJobGlyph, testTime())

		require.NoError(t, err)
		assert.Equal(t, "Bandit", look.Text)
		assert.Empty(t, look.Why)

		look, err = reader.Read(context.Background(), textTestJobScene(), textTestJobStart(), textTestJobGlyph, testTime())

		require.NoError(t, err)
		assert.Empty(t, look.Text)
		assert.Equal(t, "it reads \"bandit\", which isn't a class it knows", look.Why)
	}
}

func TestJobNameKeepsItsOwnClasses(t *testing.T) {
	jobs := []string{"Bandit", "Rogue"}
	fake := &fakeTextReader{answers: [][]string{textTestTries(6, "Bandit")}}
	reader := NewJobName(DefaultRules(), fake, jobs)

	jobs[0], jobs[1] = "Xxxxxx", "Yyyyyy"

	look, err := reader.Read(context.Background(), textTestJobScene(), textTestJobStart(), textTestJobGlyph, testTime())

	require.NoError(t, err)
	assert.Equal(t, "Bandit", look.Text)
	assert.Equal(t, 6, look.Votes)
}

func TestJobNameClean(t *testing.T) {
	reader := textTestJobName(&fakeTextReader{})

	// Anything but letters and "(),/ " is dropped (not made a space), spaces
	// are single, and under three characters is nothing.
	assert.Equal(t, "Bandit", reader.clean("Bandit"))
	assert.Equal(t, "Bandit", reader.clean("  Bandit \n"))
	assert.Equal(t, "Bandit", reader.clean("B-a.n_d1i7t"))
	assert.Equal(t, "Chief Bandit", reader.clean("Chief   Bandit"))
	assert.Equal(t, "ChiefBandit", reader.clean("Chief\tBandit"))
	assert.Equal(t, "Wizard (Ice,Lightning)", reader.clean("Wizard (Ice,Lightning)"))
	assert.Equal(t, "Fire/Poison", reader.clean("Fire/Poison"))
	assert.Equal(t, "Caf", reader.clean("Café"))
	assert.Equal(t, "abc", reader.clean("abc"))
	assert.Empty(t, reader.clean("ab"))
	assert.Empty(t, reader.clean(" a b"[:3]))
	assert.Empty(t, reader.clean("12345"))
	assert.Empty(t, reader.clean(""))
	assert.Equal(t, "a b", reader.clean("a  b"))
}

func TestJobNameTitleCase(t *testing.T) {
	// Python's str.title on what clean leaves.
	assert.Equal(t, "Zorblax", titleCase("zorblax"))
	assert.Equal(t, "Zorblax", titleCase("ZORBLAX"))
	assert.Equal(t, "Moon Dancer", titleCase("mOON dANCER"))
	assert.Equal(t, "Wizard (Ice,Lightning)", titleCase("wizard (ice,lightning)"))
	assert.Equal(t, "Fire/Poison", titleCase("fire/poison"))
	assert.Empty(t, titleCase(""))
}

// textTestStatus is one status bar cut-out of testdata/frames and where
// the EXP number starts in it (screen_parts.json, "status").
type textTestStatus struct {
	file  string
	start valobj.PointF
	glyph float64
	job   string
	// word is the class's word in the cut-out as JobName finds it. Each
	// was cut out of its picture and looked at: it holds the class's
	// letters, all of them, and nothing else.
	word valobj.Rect
}

func textTestStatuses() []textTestStatus {
	return []textTestStatus{
		{file: "status_gh7.png", start: valobj.PointF{X: 462, Y: 21.5}, glyph: 7, job: "Bandit", word: valobj.Rect{X: 79, Y: 14, W: 38, H: 13}},
		{file: "status_gh11.png", start: valobj.PointF{X: 726, Y: 33.5}, glyph: 11, job: "Bandit", word: valobj.Rect{X: 127, Y: 21, W: 60, H: 22}},
		{file: "status_gh28.png", start: valobj.PointF{X: 1848, Y: 84}, glyph: 28, job: "Bandit", word: valobj.Rect{X: 406, Y: 52, W: 148, H: 56}},
		{file: "status_gh28_rogue.png", start: valobj.PointF{X: 1848, Y: 84}, glyph: 28, job: "Rogue", word: valobj.Rect{X: 410, Y: 52, W: 152, H: 56}},
	}
}

func TestJobNameReadOnStatusBars(t *testing.T) {
	// The class, from the status bar, on the real cut-outs. The text
	// recognizer is a fake here (the real one is an adapter), so this checks
	// what the class reader does before and after it: the word it cuts out
	// and what it makes of the answers.
	statuses := textTestStatuses()

	for i := range statuses {
		s := &statuses[i]
		frame := loadFrame(t, framesDir+s.file)
		fake := &fakeTextReader{answers: [][]string{textTestTries(6, s.job)}}
		reader := textTestJobName(fake)

		look, err := reader.Read(context.Background(), frame, s.start, s.glyph, testTime())

		require.NoError(t, err, s.file)
		assert.Equal(t, s.job, look.Text, s.file)
		assert.Empty(t, look.Why, s.file)
		assert.Equal(t, 6, look.Votes, s.file)
		assert.Equal(t, 6, look.Tries, s.file)

		// The word: in the picture, left of the EXP number by at least
		// the 20 digit heights the part looked at ends at, on the
		// status bar's rows, and of a word's shape.
		line := look.Line

		require.False(t, line.Empty(), s.file)
		assert.Equal(t, s.word, line, s.file)
		assert.GreaterOrEqual(t, line.X, 0, s.file)
		assert.GreaterOrEqual(t, line.Y, 0, s.file)
		assert.LessOrEqual(t, line.X+line.W, frame.Width, s.file)
		assert.LessOrEqual(t, line.Y+line.H, frame.Height, s.file)
		assert.LessOrEqual(t, float64(line.X+line.W), s.start.X-20*s.glyph, s.file)
		assert.GreaterOrEqual(t, float64(line.X), s.start.X-64*s.glyph-1, s.file)
		assert.GreaterOrEqual(t, float64(line.Y), s.start.Y-2.5*s.glyph-1, s.file)
		assert.LessOrEqual(t, float64(line.Y+line.H), s.start.Y+3*s.glyph, s.file)
		assert.Greater(t, line.W, line.H, s.file)
		assert.GreaterOrEqual(t, float64(line.H), s.glyph, s.file)
		assert.LessOrEqual(t, float64(line.H), 3*s.glyph, s.file)

		// The fake was handed the word in one batch: three sizes, each
		// once cut in two and once in its greys, larger each time, with
		// dark text on white.
		require.Len(t, fake.calls, 1, s.file)

		pictures := fake.calls[0]
		border := DefaultRules().Text.Border

		require.Len(t, pictures, 6, s.file)

		for k := range pictures {
			p := &pictures[k]

			require.Greater(t, p.Width, 2*border, "%s, picture %d", s.file, k)
			require.Greater(t, p.Height, 2*border, "%s, picture %d", s.file, k)
			require.Len(t, p.Pix, p.Stride*p.Height, "%s, picture %d", s.file, k)
			assert.Greater(t, p.Width, p.Height, "%s, picture %d", s.file, k)

			if k%2 == 1 {
				assert.Equal(t, pictures[k-1].Width, p.Width, "%s, picture %d", s.file, k)
				assert.Equal(t, pictures[k-1].Height, p.Height, "%s, picture %d", s.file, k)
			}

			if k >= 2 {
				assert.Greater(t, p.Width, pictures[k-2].Width, "%s, picture %d", s.file, k)
				assert.Greater(t, p.Height, pictures[k-2].Height, "%s, picture %d", s.file, k)
			}

			// (The greys of thin letters shrunk from a big screen are
			// not black: darker than the middle is dark enough.)
			dark, light := 0, 0

			for j := range p.Pix {
				switch {
				case p.Pix[j] < 128:
					dark++
				case p.Pix[j] > 191:
					light++
				}
			}

			if k%2 == 0 {
				assert.Equal(t, len(p.Pix), dark+light, "%s, picture %d: black or white only", s.file, k)
			}

			assert.Positive(t, dark, "%s, picture %d: the letters", s.file, k)
			assert.Greater(t, light, dark, "%s, picture %d: on white", s.file, k)
			assert.Equal(t, uint8(255), p.Pix[0], "%s, picture %d: the border", s.file, k)
		}

		// The letters are enlarged to 36, 48 and 60 pixels: the
		// pictures' heights are those and the 0.4 digit heights above
		// and below the line, give or take, plus the border. That holds
		// for the big cut-outs too, which are first shrunk to letters of
		// 10 pixels.
		heights := DefaultRules().Text.Heights

		for k := range heights {
			inner := float64(pictures[2*k].Height - 2*border)

			assert.GreaterOrEqual(t, inner, heights[k], "%s, size %d", s.file, k)
			assert.LessOrEqual(t, inner, 3*heights[k], "%s, size %d", s.file, k)
		}
	}
}

func TestJobNameReadOnStatusBarsOtherAnswers(t *testing.T) {
	// The same cut-outs with a recognizer that reads badly: the answer is
	// what the votes say, never the fixture's class by itself.
	statuses := textTestStatuses()

	for i := range statuses {
		s := &statuses[i]
		frame := loadFrame(t, framesDir+s.file)

		fake := &fakeTextReader{answers: [][]string{
			textTestJoin(textTestTries(1, s.job), textTestTries(5, "")),
			textTestTries(6, ""),
			{"Bandlt", "Bandlt", "Rogue", "", "", ""},
		}}
		reader := textTestJobName(fake)

		look, err := reader.Read(context.Background(), frame, s.start, s.glyph, testTime())

		require.NoError(t, err, s.file)
		assert.Empty(t, look.Text, s.file)
		assert.Equal(t, "the tries didn't agree on what it says (best guess: "+s.job+")", look.Why, s.file)
		assert.False(t, look.Line.Empty(), s.file)

		look, err = reader.Read(context.Background(), frame, s.start, s.glyph, testTime())

		require.NoError(t, err, s.file)
		assert.Empty(t, look.Text, s.file)
		assert.Equal(t, jobWhyNoVotes, look.Why, s.file)

		look, err = reader.Read(context.Background(), frame, s.start, s.glyph, testTime())

		require.NoError(t, err, s.file)
		assert.Equal(t, "Bandit", look.Text, s.file)
		assert.Equal(t, 2, look.Votes, s.file)
		assert.Equal(t, 3, look.Tries, s.file)
	}
}

func TestJobNameReadOnStatusBarsSameRowForBothClasses(t *testing.T) {
	// status_gh28.png and status_gh28_rogue.png are the same bar with
	// another class: the word is on the same row and starts at the same
	// place, give or take a letter's side.
	bandit := loadFrame(t, framesDir+"status_gh28.png")
	rogue := loadFrame(t, framesDir+"status_gh28_rogue.png")
	start := valobj.PointF{X: 1848, Y: 84}

	first, err := textTestJobName(&fakeTextReader{}).Read(context.Background(), bandit, start, 28, testTime())
	require.NoError(t, err)

	second, err := textTestJobName(&fakeTextReader{}).Read(context.Background(), rogue, start, 28, testTime())
	require.NoError(t, err)

	require.False(t, first.Line.Empty())
	require.False(t, second.Line.Empty())
	assert.Equal(t, first.Line.Y, second.Line.Y)
	assert.Equal(t, first.Line.H, second.Line.H)
	assert.InDelta(t, first.Line.X, second.Line.X, 14)
	assert.NotEqual(t, first.Line, second.Line, "another word")
}
