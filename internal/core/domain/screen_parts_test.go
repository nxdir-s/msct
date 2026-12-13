package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// fakeBadge is a ports.LevelBadge that answers what the test set and notes
// what it was asked.
type fakeBadge struct {
	// level is what Read answers; zero is a read that gives no level,
	// with why.
	level int
	why   string
	// print is what NamePrint answers; nil is a row with nothing to see.
	print *valobj.NamePrint

	// readAt and printAt are the seconds since the test began at which
	// each was asked; now is set by the test before a look.
	readAt  []float64
	printAt []float64
	now     float64

	starts   []valobj.PointF
	glyphs   []float64
	scales   [][]float64
	filtered []bool

	// panicRead and panicPrint, when not nil, are what Read and NamePrint
	// panic with.
	panicRead  any
	panicPrint any
}

func (f *fakeBadge) Read(_ *valobj.Frame, start valobj.PointF, glyphHeight float64, scales []float64, filtered bool) (valobj.BadgeLook, bool) {
	f.readAt = append(f.readAt, f.now)
	f.starts = append(f.starts, start)
	f.glyphs = append(f.glyphs, glyphHeight)
	f.scales = append(f.scales, scales)
	f.filtered = append(f.filtered, filtered)

	if f.panicRead != nil {
		panic(f.panicRead)
	}

	if f.level == 0 {
		return valobj.BadgeLook{Why: f.why}, false
	}

	return valobj.BadgeLook{Level: f.level}, true
}

func (f *fakeBadge) NamePrint(*valobj.Frame, valobj.PointF, float64) (*valobj.NamePrint, bool) {
	f.printAt = append(f.printAt, f.now)

	if f.panicPrint != nil {
		panic(f.panicPrint)
	}

	return f.print, f.print != nil
}

// fakeFilter is a ports.FilterWatch whose every probe says what the test
// set. Like the real one it holds the last probe's answer until it is reset.
type fakeFilter struct {
	state valobj.FilterState
	held  valobj.FilterState

	modes  []valobj.UIMode
	resets int

	// panicWith, when not nil, is what Look panics with.
	panicWith any
}

func (f *fakeFilter) Look(_ *valobj.Frame, mode valobj.UIMode, _ time.Time) valobj.FilterState {
	f.modes = append(f.modes, mode)

	if f.panicWith != nil {
		panic(f.panicWith)
	}

	f.held = f.state

	return f.held
}

func (f *fakeFilter) Filtered() bool {
	return f.held == valobj.FilterOn
}

func (f *fakeFilter) Reset() {
	f.resets++
	f.held = valobj.FilterUnknown
}

// partsUnderTest is a Screen with a fake badge and a fake filter probe.
type partsUnderTest struct {
	*screenUnderTest

	badge  *fakeBadge
	filter *fakeFilter
	// at is the seconds since the first look.
	at float64
}

func newPartsUnderTest(t testing.TB, frame *valobj.Frame) *partsUnderTest {
	t.Helper()

	window := &fakeGameWindow{frame: frame}
	reader := &spyReader{inner: testReader(t)}
	badge, filter := &fakeBadge{}, &fakeFilter{}

	return &partsUnderTest{
		screenUnderTest: &screenUnderTest{
			screen: NewScreen(DefaultRules(), window, reader, testLevels(), WithLevelBadge(badge), WithFilterWatch(filter)),
			window: window,
			reader: reader,
			now:    testTime(),
		},
		badge:  badge,
		filter: filter,
	}
}

// look takes one look seconds after the last.
func (p *partsUnderTest) look(t testing.TB, seconds float64) *valobj.Reading {
	t.Helper()

	p.at += seconds
	p.badge.now = p.at

	return p.screenUnderTest.look(t, seconds)
}

// pctFrame is a 1024 x 768 game whose bar shows only "[36.62%]".
func pctFrame(t testing.TB) *valobj.Frame {
	t.Helper()

	return gameFrame(t, 1024, 768, bar1xPct, 538, 730)
}

// On a bar that shows only its percentage the level is read from the badge:
// a level counts once two looks in a row agree, and is then looked at again
// only every Rules.Screen.LevelRecheckSeconds: the first badge reading is
// only a candidate.
func TestScreenReadsTheLevelFromTheBadge(t *testing.T) {
	p := newPartsUnderTest(t, pctFrame(t))
	p.badge.level = 32

	reading := p.look(t, 0)

	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	require.True(t, reading.Exp.PercentOnly)
	assert.InDelta(t, 36.62, reading.Exp.Percent, 1e-9)
	assert.Equal(t, []float64{0}, p.badge.readAt)
	assert.Zero(t, reading.Level, "the first badge reading is only a candidate")
	assert.Equal(t, valobj.LookUnclear, reading.LevelStatus)
	assert.Zero(t, reading.LevelFails)

	// The badge is asked about the place the EXP line gives: where the
	// number would start, on the line's centre, with its digit height and
	// the UI scales a frame this tall allows.
	lay := reading.Layout
	assert.Equal(t, valobj.PointF{X: float64(lay.Box.X), Y: lay.CenterY}, p.badge.starts[0])
	assert.InDelta(t, lay.GlyphHeight, p.badge.glyphs[0], 0)
	assert.Equal(t, []float64{1, 2}, p.badge.scales[0], "768 rows: Default and Ideal draw 1x, the other step is 2x")
	assert.Equal(t, []bool{false}, p.badge.filtered)

	reading = p.look(t, 1.5)
	assert.Equal(t, 32, reading.Level, "a second look that agrees makes it the level")
	assert.Equal(t, valobj.LookOK, reading.LevelStatus)
	assert.Equal(t, []float64{0, 1.5}, p.badge.readAt)

	// Once known it is not read again for a while...
	for range 19 {
		reading = p.look(t, 1.5)
		assert.Equal(t, 32, reading.Level)
	}

	assert.Equal(t, []float64{0, 1.5}, p.badge.readAt, "30 s after the level was read")

	reading = p.look(t, 1.5)
	assert.Equal(t, []float64{0, 1.5, 31.5}, p.badge.readAt)
	assert.Equal(t, 32, reading.Level, "the level known stays while it is looked at again")

	p.look(t, 1.5)
	assert.Equal(t, []float64{0, 1.5, 31.5, 33}, p.badge.readAt)

	// ...unless asked to look again now: the percentage wrapped, a
	// level-up may have happened.
	p.look(t, 1.5)
	p.screen.RecheckLevel()
	p.badge.level = 33

	reading = p.look(t, 1.5)
	assert.Equal(t, []float64{0, 1.5, 31.5, 33, 36}, p.badge.readAt)
	assert.Equal(t, 32, reading.Level, "a new level has to be seen twice, and the old one stays meanwhile")

	// The session asks again at every look while it waits. That must not
	// throw away the look that already saw the new level.
	p.screen.RecheckLevel()

	reading = p.look(t, 1.5)
	assert.Equal(t, 33, reading.Level)

	// A level forgotten is read again at the next look, from nothing.
	p.screen.ForgetLevel()

	reading = p.look(t, 1.5)
	assert.Zero(t, reading.Level)
	assert.Equal(t, valobj.LookUnclear, reading.LevelStatus)

	reading = p.look(t, 1.5)
	assert.Equal(t, 33, reading.Level)
}

// Two looks that disagree are no level; neither is one look either side of
// a look that could not read the badge.
func TestScreenNeedsTwoBadgeReadsInARowToAgree(t *testing.T) {
	p := newPartsUnderTest(t, pctFrame(t))

	p.badge.level = 32
	p.look(t, 0)

	p.badge.level = 37
	reading := p.look(t, 1.5)
	assert.Zero(t, reading.Level, "32 then 37")

	p.badge.level, p.badge.why = 0, "the badge's digits aren't clear enough"
	reading = p.look(t, 1.5)
	assert.Zero(t, reading.Level)
	assert.Equal(t, 1, reading.LevelFails)
	assert.Equal(t, "the badge's digits aren't clear enough", reading.LevelWhy)

	p.badge.level = 37
	reading = p.look(t, 2)
	assert.Zero(t, reading.Level, "37, nothing, 37: not in a row")
	assert.Zero(t, reading.LevelFails, "a read that gave a level is no failure")
	assert.Empty(t, reading.LevelWhy)

	reading = p.look(t, 1.5)
	assert.Equal(t, 37, reading.Level)
}

// A badge that does not read backs off: every 2 s, after three failures
// every 5 s, after six every 30 s. The failures are counted in the Reading:
// after three the level may be typed in.
func TestScreenBacksOffABadgeThatDoesNotRead(t *testing.T) {
	p := newPartsUnderTest(t, pctFrame(t))
	p.badge.why = "no complete level badge in sight"

	reading := p.look(t, 0)
	fails := []int{reading.LevelFails}

	for range 239 {
		reading = p.look(t, 0.5)

		if reading.LevelFails != fails[len(fails)-1] {
			fails = append(fails, reading.LevelFails)
		}

		assert.Zero(t, reading.Level)
		assert.Equal(t, valobj.LookUnclear, reading.LevelStatus)
		assert.Equal(t, "no complete level badge in sight", reading.LevelWhy)
	}

	assert.Equal(t, []float64{0, 2, 4, 9, 14, 19, 49, 79, 109}, p.badge.readAt)
	assert.Equal(t, []int{1, 2, 3, 4, 5, 6, 7, 8, 9}, fails)

	// The badge comes into sight: read at the next time it is due, and
	// the count starts again.
	p.badge.level = 41

	for range 60 {
		reading = p.look(t, 0.5)
	}

	assert.Equal(t, []float64{0, 2, 4, 9, 14, 19, 49, 79, 109, 139, 140.5}, p.badge.readAt)
	assert.Equal(t, 41, reading.Level)
	assert.Zero(t, reading.LevelFails)
	assert.Empty(t, reading.LevelWhy)
}

// The badge is only read while the bar shows no number: a bar with its
// number tells the level itself.
func TestScreenReadsNoBadgeOnABarWithItsNumber(t *testing.T) {
	p := newPartsUnderTest(t, gameFrame(t, 1024, 768, bar1x, 538, 730))
	p.badge.level = 32

	for range 5 {
		reading := p.look(t, 1.5)

		require.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Zero(t, reading.Level)
		assert.Equal(t, valobj.LookNone, reading.LevelStatus)
		assert.Zero(t, reading.LevelFails)
	}

	assert.Empty(t, p.badge.readAt)
	assert.NotEmpty(t, p.badge.printAt, "the name row is pictured on any bar")
}

// Without a badge reader the level cannot be read at all, so typing it in
// is open at once; the bar is read all the same.
func TestScreenWithoutABadgeReaderOpensTypingAtOnce(t *testing.T) {
	s := newScreenUnderTest(t, pctFrame(t))

	reading := s.look(t, 0)

	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.True(t, reading.Exp.PercentOnly)
	assert.Zero(t, reading.Level)
	assert.Equal(t, valobj.LookUnclear, reading.LevelStatus)
	assert.Equal(t, DefaultRules().Session.LevelFailsForFallback, reading.LevelFails)
	assert.False(t, reading.NameSeen)
	assert.Equal(t, valobj.FilterUnknown, reading.Filter)
}

// The name row is pictured every Rules.Screen.NameSeconds, and the Reading
// says at which looks: a row with nothing to see is a picture taken too.
func TestScreenPicturesTheNameRowEveryFiveSeconds(t *testing.T) {
	p := newPartsUnderTest(t, pctFrame(t))
	p.badge.print = namePrint(40, 100, 0)

	seen := make([]float64, 0, 4)

	for i := range 9 {
		wait := 1.5
		if i == 0 {
			wait = 0
		}

		reading := p.look(t, wait)

		if reading.NameSeen {
			seen = append(seen, p.at)

			assert.Same(t, p.badge.print, reading.Name)

			continue
		}

		assert.Nil(t, reading.Name)
	}

	assert.Equal(t, []float64{0, 6, 12}, seen, "looks every 1.5 s: the first at or after 5 s")
	assert.Equal(t, seen, p.badge.printAt)

	// Nothing to see in the row.
	p.badge.print = nil

	reading := p.look(t, 6)
	assert.True(t, reading.NameSeen)
	assert.Nil(t, reading.Name)

	// No line read yet, no row to find: nothing is pictured.
	q := newPartsUnderTest(t, gameFrame(t, 1024, 768, "", 0, 0))
	q.badge.print = namePrint(40, 100, 0)

	reading = q.look(t, 0)
	assert.False(t, reading.NameSeen)
	assert.Empty(t, q.badge.printAt)
}

// A frame that is not the game's exact client area gives the EXP line all
// the same, but the parts that take their scale and place from the frame
// are not run on it: no badge, no name row, no filter probe. Typing the
// level in is open at once.
func TestScreenSkipsTheStatusBarOnAFrameOfTheWrongSize(t *testing.T) {
	// The interface at 1.25x in a frame 768 rows tall: no UI size gives
	// that.
	p := newPartsUnderTest(t, gameFrame(t, 1024, 768, "bar_1.2500_smooth_06.png", 500, 725))
	p.badge.level = 32
	p.badge.print = namePrint(40, 100, 0)
	p.filter.state = valobj.FilterOff

	for range 3 {
		reading := p.look(t, 1.5)

		require.Equal(t, valobj.LookOK, reading.ExpStatus)
		require.True(t, reading.Exp.PercentOnly)
		require.Error(t, reading.FrameErr)
		assert.InDelta(t, 36.62, reading.Exp.Percent, 1e-9)

		assert.Zero(t, reading.Level)
		assert.Equal(t, valobj.LookUnclear, reading.LevelStatus)
		assert.Equal(t, 3, reading.LevelFails)
		assert.False(t, reading.NameSeen)
		assert.Equal(t, valobj.FilterUnknown, reading.Filter)
		assert.Empty(t, reading.PartErrs)
	}

	assert.Empty(t, p.badge.readAt)
	assert.Empty(t, p.badge.printAt)
	assert.Empty(t, p.filter.modes)
}

// The filter probe looks at every frame; what it says goes into the
// Reading, and to the two readers that draw their glyphs differently when
// the game's filter is on.
func TestScreenAsksTheFilterProbe(t *testing.T) {
	p := newPartsUnderTest(t, gameFrame(t, 1280, 1080, "bar_1.0000_block_06.png", 600, 1040))
	p.badge.level = 32
	p.filter.state = valobj.FilterOff

	reading := p.look(t, 0)

	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, valobj.FilterOff, reading.Filter)
	assert.Equal(t, []valobj.UIMode{valobj.UIModeIdeal}, p.filter.modes, "1x in a frame 1080 rows tall is Ideal")
	assert.Equal(t, []bool{false}, p.badge.filtered)

	p.filter.state = valobj.FilterOn

	reading = p.look(t, 1.5)
	assert.Equal(t, valobj.FilterOn, reading.Filter)
	assert.Equal(t, []bool{false, true}, p.badge.filtered[:2], "known from the look before on")

	// The shape finder is told too, when it is asked.
	p.window.frame = gameFrame(t, 1280, 1080, "", 0, 0)

	p.look(t, 1.5)
	require.NotEmpty(t, p.reader.filtered)

	for i := range p.reader.filtered {
		assert.True(t, p.reader.filtered[i])
	}

	// Before any line was read the UI size is not known.
	q := newPartsUnderTest(t, gameFrame(t, 1280, 1080, "", 0, 0))
	q.look(t, 0)
	assert.Equal(t, []valobj.UIMode{valobj.UIModeUnknown}, q.filter.modes)

	// Another window: what was known of the old one is forgotten.
	resets := p.filter.resets
	p.screen.PickWindow(valobj.WindowMatch{})
	assert.Equal(t, resets+1, p.filter.resets)
}

// A line whose colours are gone (a grey bar, as a filter or a see-through
// window leaves it) is found by its shape, read by the same digit reader,
// and looked for at the same spot next time.
func TestScreenFindsTheLineByItsShapeWhenTheColoursFail(t *testing.T) {
	strip := stripOf(1024, 768)

	tests := []struct {
		name string
		x, y int
		// inSpot: the bar lies where the game draws it, inside one of the
		// boxes tried first.
		inSpot bool
	}{
		{"where the game draws the bar", 500, 725, true},
		{"somewhere else on the bottom strip", 120, 640, false},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			frame := gameFrame(t, 1024, 768, "", 0, 0)
			paste(frame, loadFrame(t, percentOnlyDir+"grey_win-1024x768.png"), tt.x, tt.y)

			s := newScreenUnderTest(t, frame)
			spots := s.reader.Spots(1024, 768)

			reading := s.look(t, 0)

			require.Equal(t, valobj.LookOK, reading.ExpStatus)
			assert.NoError(t, reading.ExpErr)
			assert.Equal(t, FinderShape, reading.Finder)
			assert.Equal(t, int64(68601), reading.Exp.Exp)
			assert.InDelta(t, 71.68, reading.Exp.Percent, 1e-9)
			assert.False(t, reading.Exp.PercentOnly)
			assert.NoError(t, reading.FrameErr)
			require.NotNil(t, reading.View)
			assert.False(t, reading.View.Whole, "the view shows the line")

			// The boxes where the bar should be are tried first, and
			// the strip only when the line is in none of them.
			require.NotEmpty(t, s.reader.shapes)
			last := s.reader.shapes[len(s.reader.shapes)-1]

			if tt.inSpot {
				assert.Contains(t, spots, last)
				assert.NotContains(t, s.reader.shapes, strip)
			} else {
				assert.Equal(t, append(spots, strip), s.reader.shapes)
			}

			// The spot: the line's box, six digit heights to its left
			// for the label, three to its right, two above and below
			// its centre.
			spot, lay := s.screen.shapeSpot, reading.Layout
			g := lay.GlyphHeight

			assert.Equal(t, int(float64(lay.Box.X)-6*g), spot.X)
			assert.Equal(t, int(float64(lay.Box.X+lay.Box.W)+3*g), spot.X+spot.W)
			assert.Equal(t, int(lay.CenterY-2*g), spot.Y)
			assert.Equal(t, int(lay.CenterY+2*g), spot.Y+spot.H)

			// The next look goes to the spot first, and finds it there.
			reading = s.look(t, 1.5)

			require.Equal(t, valobj.LookOK, reading.ExpStatus)
			assert.Equal(t, FinderShape, reading.Finder)
			assert.Equal(t, int64(68601), reading.Exp.Exp)
			assert.Equal(t, []valobj.Rect{spot}, s.reader.shapes)
			assert.Equal(t, valobj.Rect{}, s.screen.box, "the colour finder never remembers a spot it could not read itself")
		})
	}

	// A line the colour finder reads is the colour finder's: the shape
	// finder is not asked at all.
	c := newScreenUnderTest(t, gameFrame(t, 1024, 768, bar1x, 538, 730))

	reading := c.look(t, 0)
	assert.Equal(t, FinderColour, reading.Finder)
	assert.Empty(t, c.reader.shapes)
}

// The %-only guard: a bar with its number that has something over its
// first digit stays a bar with a number. The look reads nothing rather than
// a percentage alone, so the tracker never switches to estimating because
// of a cover.
func TestScreenKeepsABarWithItsFirstDigitCoveredExact(t *testing.T) {
	// Heavy and on its own: it shares nothing with the other tests, so it
	// runs beside them (the race detector makes it many times slower).
	t.Parallel()

	bars := []string{"exp_win-1024x768.png", "exp_win-1920x1080.png", "exp_full-1280x720.png"}
	covers := [][3]uint8{{0, 0, 0}, {40, 40, 40}, {200, 200, 200}, {30, 60, 160}}
	looks := 0

	for i := range bars {
		bar := loadFrame(t, framesDir+bars[i])
		x, y := 400, 768-bar.Height-8

		// The uncovered bar, for where its digits are.
		clear := ownPixels(gameFrame(t, 1024, 768, "", 0, 0))
		paste(clear, bar, x, y)

		c := newScreenUnderTest(t, clear)
		whole := c.look(t, 0)

		require.Equal(t, valobj.LookOK, whole.ExpStatus, bars[i])
		require.Equal(t, int64(68601), whole.Exp.Exp, bars[i])

		lay := whole.Layout
		g := lay.GlyphHeight

		for n := 1; n <= 2; n++ {
			for j := range covers {
				frame := ownPixels(gameFrame(t, 1024, 768, "", 0, 0))
				paste(frame, bar, x, y)

				last := lay.Exp[n-1]
				x0 := int(lay.Exp[0].CenterX-lay.Exp[0].Width/2) - 1
				x1 := int(last.CenterX+last.Width/2) + 1
				fill(frame, valobj.Rect{X: x0, Y: int(lay.CenterY - g), W: x1 - x0, H: int(2 * g)}, covers[j][0], covers[j][1], covers[j][2])

				s := newScreenUnderTest(t, frame)

				for range 4 {
					reading := s.look(t, 1.5)
					looks++

					assert.False(t, reading.Exp.PercentOnly, "%s, %d digits under %v", bars[i], n, covers[j])
					assert.NotEqual(t, valobj.LookOK, reading.ExpStatus, "%s, %d digits under %v: read %d [%.2f]", bars[i], n, covers[j], reading.Exp.Exp, reading.Exp.Percent)
					assert.Zero(t, reading.Level)
					assert.Equal(t, valobj.LookNone, reading.LevelStatus, "the badge is not asked about a bar with its number")
				}
			}
		}
	}

	t.Logf("%d looks at bars with their first digits covered: none read as a percentage alone, none read a number", looks)
}

// The same guard with the finders' answers set by hand: the shape finder
// seeing only a % where the colour finder saw a normal bar never switches
// the bar to %-only.
func TestScreenPercentOnlyGuard(t *testing.T) {
	// What the shape finder says it found: a line without a number.
	bare := valobj.Layout{
		PercentOnly: true, GlyphHeight: 7, CenterY: 743.5,
		Box: valobj.Rect{X: 578, Y: 736, W: 48, H: 14},
	}
	half := valobj.ExpReading{PercentOnly: true, Percent: 50, Scale: 1}

	readAs := func(colour bool) func(valobj.Layout) (valobj.ExpReading, bool) {
		return func(lay valobj.Layout) (valobj.ExpReading, bool) {
			if lay.PercentOnly {
				return half, true
			}

			// The colour finder's line: a number is there, and not clear.
			return valobj.ExpReading{}, !colour
		}
	}

	t.Run("the colour finder sees a number it cannot read: not a percentage alone", func(t *testing.T) {
		s := newScreenUnderTest(t, gameFrame(t, 1024, 768, bar1x, 538, 730))
		s.reader.shapeAnswer, s.reader.readAs = &bare, readAs(true)

		for range 4 {
			reading := s.look(t, 1.5)

			assert.Equal(t, valobj.LookUnclear, reading.ExpStatus)
			assert.False(t, reading.Exp.PercentOnly)
			assert.Empty(t, reading.Finder)
			assert.False(t, reading.Layout.PercentOnly, "the layout shown is the colour finder's")
			assert.NotEmpty(t, s.reader.shapes, "the shape finder was asked")
		}
	})

	t.Run("the colour finder sees no bar: the shape finder's percentage is the reading", func(t *testing.T) {
		s := newScreenUnderTest(t, gameFrame(t, 1024, 768, "", 0, 0))
		s.reader.shapeAnswer, s.reader.readAs = &bare, readAs(true)

		reading := s.look(t, 0)

		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.True(t, reading.Exp.PercentOnly)
		assert.InDelta(t, 50.0, reading.Exp.Percent, 0)
		assert.Equal(t, FinderShape, reading.Finder)
	})

	t.Run("both see a bar without a number: a percentage alone", func(t *testing.T) {
		s := newScreenUnderTest(t, pctFrame(t))

		reading := s.look(t, 0)

		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.True(t, reading.Exp.PercentOnly)
		assert.InDelta(t, 36.62, reading.Exp.Percent, 1e-9)
		assert.Equal(t, FinderColour, reading.Finder)
	})
}

// While the colour finder sees no bar the shape finder searches the bottom
// strip, its slow part, at most every Rules.Screen.ShapeSearchSeconds;
// between two searches only the small boxes where the bar should be are
// looked at.
func TestScreenSearchesTheStripByShapeNowAndThen(t *testing.T) {
	t.Parallel()

	s := newScreenUnderTest(t, gameFrame(t, 1024, 768, "", 0, 0))
	strip := stripOf(1024, 768)
	spots := s.reader.Spots(1024, 768)

	require.NotEmpty(t, spots)

	stripAt := make([]float64, 0, 4)
	at := 0.0

	for i := range 30 {
		wait := 1.5
		if i == 0 {
			wait = 0
		}

		at += wait

		reading := s.look(t, wait)
		assert.Equal(t, valobj.LookNotFound, reading.ExpStatus)

		require.GreaterOrEqual(t, len(s.reader.shapes), len(spots))
		assert.Equal(t, spots, s.reader.shapes[:len(spots)], "the expected spots, at every look")

		if len(s.reader.shapes) > len(spots) {
			assert.Equal(t, []valobj.Rect{strip}, s.reader.shapes[len(spots):])

			stripAt = append(stripAt, at)
		}
	}

	assert.Equal(t, []float64{0, 15, 30}, stripAt)
}

// Each part runs under its own recover: a part that breaks is named in the
// Reading once, rests for Rules.Screen.PartPauseSeconds, and takes nothing
// else of the look with it.
func TestScreenAPartThatBreaksRestsAlone(t *testing.T) {
	t.Run("the level", func(t *testing.T) {
		p := newPartsUnderTest(t, pctFrame(t))
		p.badge.panicRead = "the badge reader broke"
		p.badge.print = namePrint(40, 100, 0)
		p.filter.state = valobj.FilterOff

		reading := p.look(t, 0)

		require.Len(t, reading.PartErrs, 1)

		var failed *valobj.ErrPartFailed

		require.ErrorAs(t, reading.PartErrs[0], &failed)
		assert.Equal(t, PartLevel, failed.Part)
		assert.Equal(t, "the badge reader broke", failed.Detail)
		assert.NotEmpty(t, failed.Stack)

		// The rest of the look is whole.
		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.InDelta(t, 36.62, reading.Exp.Percent, 1e-9)
		assert.Equal(t, valobj.FilterOff, reading.Filter)
		assert.True(t, reading.NameSeen)
		assert.Zero(t, reading.Level)
		assert.Equal(t, valobj.LookUnclear, reading.LevelStatus)
		assert.Equal(t, 3, reading.LevelFails, "while the badge reader rests the level may be typed in")
		assert.Equal(t, "the level read failed", reading.LevelWhy)

		// It rests for a minute, and says nothing more meanwhile.
		for range 39 {
			reading = p.look(t, 1.5)

			assert.Empty(t, reading.PartErrs)
			assert.Equal(t, valobj.LookOK, reading.ExpStatus)
			assert.Equal(t, 3, reading.LevelFails)
		}

		assert.Equal(t, []float64{0}, p.badge.readAt)

		// Then it is tried again, and works.
		p.badge.panicRead, p.badge.level = nil, 32

		p.look(t, 1.5)
		reading = p.look(t, 1.5)

		assert.Equal(t, []float64{0, 60, 61.5}, p.badge.readAt)
		assert.Equal(t, 32, reading.Level)
		assert.Empty(t, reading.PartErrs)
	})

	t.Run("the name row", func(t *testing.T) {
		p := newPartsUnderTest(t, pctFrame(t))
		p.badge.panicPrint = &valobj.ErrUnclear{Part: PartName}
		p.badge.level = 32

		reading := p.look(t, 0)

		require.Len(t, reading.PartErrs, 1)

		var failed *valobj.ErrPartFailed

		require.ErrorAs(t, reading.PartErrs[0], &failed)
		assert.Equal(t, PartName, failed.Part)
		assert.ErrorIs(t, failed, p.badge.panicPrint.(error), "a panic with an error wraps it")
		assert.False(t, reading.NameSeen)
		assert.Nil(t, reading.Name)
		assert.Equal(t, valobj.LookOK, reading.ExpStatus)

		reading = p.look(t, 1.5)
		assert.Equal(t, 32, reading.Level, "the badge is read all the same")
		assert.Empty(t, reading.PartErrs)

		for range 38 {
			p.look(t, 1.5)
		}

		assert.Equal(t, []float64{0}, p.badge.printAt)

		p.look(t, 1.5)
		assert.Equal(t, []float64{0, 60}, p.badge.printAt)
	})

	t.Run("the filter probe", func(t *testing.T) {
		p := newPartsUnderTest(t, pctFrame(t))
		p.filter.state = valobj.FilterOn
		p.filter.panicWith = "the probe broke"
		p.badge.level = 32

		reading := p.look(t, 0)

		require.Len(t, reading.PartErrs, 1)

		var failed *valobj.ErrPartFailed

		require.ErrorAs(t, reading.PartErrs[0], &failed)
		assert.Equal(t, PartFilter, failed.Part)
		assert.Equal(t, valobj.FilterUnknown, reading.Filter, "a probe that broke says nothing: unknown, never a guess")
		assert.Equal(t, 2, p.filter.resets, "once for the new frame size, once for the probe that broke")
		assert.Equal(t, valobj.LookOK, reading.ExpStatus)

		for range 39 {
			reading = p.look(t, 1.5)

			assert.Empty(t, reading.PartErrs)
			assert.Equal(t, valobj.FilterUnknown, reading.Filter)
		}

		assert.Len(t, p.filter.modes, 1)

		p.filter.panicWith, p.filter.state = nil, valobj.FilterOff

		reading = p.look(t, 1.5)
		assert.Len(t, p.filter.modes, 2)
		assert.Equal(t, valobj.FilterOff, reading.Filter)
	})
}

// The real parts together on one picture: a recorded status bar with its
// level badge, and a bar of msct's that shows only its percentage where
// the EXP line belongs. Two looks give the level.
func TestScreenReadsLevelAndPercentageOffOneStatusBar(t *testing.T) {
	scenes := loadBadgeScenes(t).Scenes

	var scene *badgeScene

	for i := range scenes {
		if scenes[i].Kind == "plain" && scenes[i].GH == 7 && scenes[i].Level == "58" {
			scene = &scenes[i]
		}
	}

	require.NotNil(t, scene, "the recorded Lv 58 badge at 1x")

	// msct's bar has its text at (40, 10) and its digits seven rows tall:
	// the "[" starts at x 40, the line's centre is row 13.5. The status
	// bar is put so that its number would start there; what of it hangs
	// below the frame is cut off.
	const barX, barY = 538, 730

	frame := gameFrame(t, 1024, 768, "", 0, 0)

	paste(frame, loadFrame(t, badgeDir+scene.File), barX+40-int(scene.X0), barY+14-int(scene.CY))
	paste(frame, loadFrame(t, synthDir+bar1xPct), barX, barY)

	window := &fakeGameWindow{frame: frame}
	screen := NewScreen(DefaultRules(), window, testReader(t), testLevels(),
		WithLevelBadge(testBadge(t)), WithFilterWatch(testFilter(t)))
	s := &screenUnderTest{screen: screen, window: window, reader: &spyReader{}, now: testTime()}

	reading := s.look(t, 0)

	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	require.True(t, reading.Exp.PercentOnly)
	assert.InDelta(t, 36.62, reading.Exp.Percent, 1e-9)
	assert.Empty(t, reading.PartErrs)
	assert.Zero(t, reading.Level)
	assert.Zero(t, reading.LevelFails, "the badge read: %s", reading.LevelWhy)

	reading = s.look(t, 1.5)

	assert.Equal(t, 58, reading.Level)
	assert.Equal(t, valobj.LookOK, reading.LevelStatus)
	assert.Empty(t, reading.PartErrs)
}
