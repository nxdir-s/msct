package domain

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeGameWindow is a ports.GameWindow that hands out the frame it was
// given, or an error.
type fakeGameWindow struct {
	frame *valobj.Frame
	err   error
	// geometry is what Geometry hands out.
	geometry valobj.GameGeometry

	frames int
	picks  []valobj.WindowMatch
}

func (f *fakeGameWindow) Geometry() valobj.GameGeometry {
	return f.geometry
}

func (f *fakeGameWindow) Frame(context.Context) (*valobj.Frame, error) {
	f.frames++

	return f.frame, f.err
}

func (f *fakeGameWindow) Pick(match valobj.WindowMatch) {
	f.picks = append(f.picks, match)
}

// spyReader is a ports.ExpReader that notes where it was asked to look and
// hands the work to the real reader, unless a test puts its own answer or a
// panic in the way.
type spyReader struct {
	inner ports.ExpReader

	finds []valobj.Rect
	reads int
	// shapes is where the shape finder was asked to look, and filtered
	// what it was told about the game's filter each time.
	shapes   []valobj.Rect
	filtered []bool
	// noShape makes the shape finder find nothing, for the tests of the
	// colour path alone.
	noShape bool

	// shapeAnswer, when not nil, is what the shape finder finds, whatever
	// the picture shows.
	shapeAnswer *valobj.Layout

	// panicWith, when not nil, is what Find panics with.
	panicWith any
	// answer, when not nil, replaces what Read returns.
	answer *valobj.ExpReading
	// readAs, when not nil, reads in the real reader's place.
	readAs func(lay valobj.Layout) (valobj.ExpReading, bool)
}

func (s *spyReader) Find(frame *valobj.Frame, area valobj.Rect) (valobj.Layout, bool) {
	s.finds = append(s.finds, area)

	if s.panicWith != nil {
		panic(s.panicWith)
	}

	return s.inner.Find(frame, area)
}

func (s *spyReader) FindShape(frame *valobj.Frame, area valobj.Rect, filtered bool) (valobj.Layout, bool) {
	s.shapes = append(s.shapes, area)
	s.filtered = append(s.filtered, filtered)

	if s.noShape {
		return valobj.Layout{}, false
	}

	if s.shapeAnswer != nil {
		return *s.shapeAnswer, true
	}

	return s.inner.FindShape(frame, area, filtered)
}

func (s *spyReader) Spots(width, height int) []valobj.Rect {
	return s.inner.Spots(width, height)
}

func (s *spyReader) Read(frame *valobj.Frame, lay valobj.Layout) (valobj.ExpReading, bool) {
	s.reads++

	if s.readAs != nil {
		return s.readAs(lay)
	}

	got, ok := s.inner.Read(frame, lay)
	if s.answer != nil {
		return *s.answer, true
	}

	return got, ok
}

// gameFrame is a dark, opaque picture of a w x h client area with the bar
// scene file pasted with its top left corner at (x, y). An empty file gives
// a frame with no bar.
func gameFrame(t testing.TB, w, h int, file string, x, y int) *valobj.Frame {
	t.Helper()

	f := pixel.NewFrame(w, h)
	fill(f, whole(f), 30, 30, 30)

	if len(file) != 0 {
		paste(f, loadFrame(t, synthDir+file), x, y)
	}

	return f
}

// ownPixels marks a test picture as one drawn at its own pixels: one pixel
// of its plain background, a third of the way down, is a shade off its
// neighbours, as the game's world always is. Without it a plain picture
// with a bar drawn at 2x is, to the last pixel, the picture of a display
// with two pixels per point, and a look reads it thinned
// (ClientArea.Repeat). The tests that are about an interface the game
// itself draws at 2x say so with it.
func ownPixels(f *valobj.Frame) *valobj.Frame {
	at := (f.Height/3|1)*f.Stride + (f.Width/2|1)*4
	f.Pix[at]++

	return f
}

// Bar scenes of testdata/synth/exp (scenes.json), drawn by OpenCV.
const (
	bar1x      string = "bar_1.0000_block_00.png"  // 68,601 [71.68%], 150 x 30
	bar1xOther string = "bar_1.0000_block_01.png"  // 38,849 [61.02%]
	bar1xPct   string = "bar_1.0000_block_06.png"  // [36.62%], no number
	bar125     string = "bar_1.2500_smooth_00.png" // 68,601 [71.68%] at 1.25x, 188 x 38
	bar2x      string = "bar_2.0000_block_00.png"  // 68,601 [71.68%] at 2x, 304 x 60
)

// screenUnderTest is a Screen over a fake window and the real reader, spied
// on.
type screenUnderTest struct {
	screen *Screen
	window *fakeGameWindow
	reader *spyReader
	now    time.Time
}

func newScreenUnderTest(t testing.TB, frame *valobj.Frame) *screenUnderTest {
	t.Helper()

	window := &fakeGameWindow{frame: frame}
	reader := &spyReader{inner: testReader(t)}

	return &screenUnderTest{
		screen: NewScreen(DefaultRules(), window, reader, testLevels()),
		window: window,
		reader: reader,
		now:    testTime(),
	}
}

// look takes one look after the clock moved on by seconds, and forgets what
// the spy saw before it.
func (s *screenUnderTest) look(t testing.TB, seconds float64) *valobj.Reading {
	t.Helper()

	s.now = s.now.Add(time.Duration(seconds * float64(time.Second)))
	s.reader.finds, s.reader.reads = nil, 0
	s.reader.shapes, s.reader.filtered = nil, nil

	reading, err := s.screen.Look(context.Background(), s.now)
	require.NoError(t, err)
	require.NotNil(t, reading)

	return reading
}

// The searches a look can make in a w x h frame.
func stripOf(w, h int) valobj.Rect {
	return NewUILayout(DefaultRules()).SearchStrip(w, h)
}

func TestScreenIsThePort(t *testing.T) {
	var screen ports.Screen = newScreenUnderTest(t, gameFrame(t, 1024, 768, "", 0, 0)).screen

	assert.NotNil(t, screen)
}

func TestScreenReadsTheBarAndRemembersWhere(t *testing.T) {
	frame := gameFrame(t, 1024, 768, bar1x, 538, 730)
	s := newScreenUnderTest(t, frame)

	reading := s.look(t, 0)

	assert.Equal(t, 1024, reading.Width)
	assert.Equal(t, 768, reading.Height)
	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.NoError(t, reading.ExpErr)
	assert.NoError(t, reading.FrameErr)
	assert.Equal(t, int64(68601), reading.Exp.Exp)
	assert.InDelta(t, 71.68, reading.Exp.Percent, 1e-9)
	assert.InDelta(t, 1.0, reading.Exp.Scale, 0.0075)
	assert.Equal(t, valobj.UIModeUnknown, reading.UI, "at 768 pixels Default and Ideal are both 1x")

	// The first look searched the bottom strip, and nothing else.
	assert.Equal(t, []valobj.Rect{stripOf(1024, 768)}, s.reader.finds)
	assert.Equal(t, 1, s.window.frames, "one frame per look")

	// The spot: the line's box with room around it.
	box := s.screen.box
	lay := reading.Layout

	assert.Equal(t, int(float64(lay.Box.X)-lay.GlyphHeight), box.X)
	assert.Equal(t, int(float64(lay.Box.X+lay.Box.W)+6*lay.GlyphHeight), box.X+box.W)
	assert.Equal(t, int(lay.CenterY-1.4*lay.GlyphHeight), box.Y)
	assert.Equal(t, int(lay.CenterY+1.4*lay.GlyphHeight), box.Y+box.H)

	// The second look goes straight to the spot.
	reading = s.look(t, 1.5)

	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, int64(68601), reading.Exp.Exp)
	assert.Equal(t, []valobj.Rect{box}, s.reader.finds)
	assert.Equal(t, 2, s.window.frames)

	// A new number at the same spot is read there.
	s.window.frame = gameFrame(t, 1024, 768, bar1xOther, 538, 730)

	reading = s.look(t, 1.5)
	assert.Equal(t, int64(38849), reading.Exp.Exp)
	assert.Equal(t, []valobj.Rect{box}, s.reader.finds)
}

func TestScreenViewOfTheCapture(t *testing.T) {
	frame := gameFrame(t, 1024, 768, bar1x, 538, 730)
	s := newScreenUnderTest(t, frame)

	reading := s.look(t, 0)
	view := reading.View

	require.NotNil(t, view)
	require.NotNil(t, view.Image)

	lay := reading.Layout
	g := lay.GlyphHeight

	// The crop: two digit heights left of the line, one right, 1.2 above
	// and below its centre.
	assert.Equal(t, int(float64(lay.Box.X)-2*g), view.Origin.X)
	assert.Equal(t, int(lay.CenterY-1.2*g), view.Origin.Y)
	assert.Equal(t, view.Origin.W, view.Image.Width)
	assert.Equal(t, view.Origin.H, view.Image.Height)

	// It is a copy: the frame can change without the view changing.
	at := view.Origin.Y*frame.Stride + view.Origin.X*4
	assert.Equal(t, frame.Pix[at:at+4], view.Image.Pix[0:4])

	before := view.Image.Pix[0]
	frame.Pix[at] = before + 100
	assert.Equal(t, before, view.Image.Pix[0])

	// One box per digit: five of the number, four of the percentage, and
	// none for the percent sign.
	exp, pct := 0, 0

	for i := range view.Boxes {
		b := view.Boxes[i]

		switch b.Kind {
		case "exp":
			exp++
		case "pct":
			pct++
		}

		assert.GreaterOrEqual(t, b.Rect.X, 0)
		assert.LessOrEqual(t, b.Rect.X+b.Rect.W, view.Image.Width)
		assert.Greater(t, b.Rect.W, 0)
		assert.InDelta(t, g, float64(b.Rect.H), 1)
	}

	assert.Equal(t, 5, exp)
	assert.Equal(t, 4, pct)
}

func TestScreenSearchesAgainAfterThreeMisses(t *testing.T) {
	with := gameFrame(t, 1024, 768, bar1x, 538, 730)
	without := gameFrame(t, 1024, 768, "", 0, 0)
	s := newScreenUnderTest(t, with)

	s.look(t, 0)
	box := s.screen.box
	strip, whole := stripOf(1024, 768), valobj.Rect{}

	// A dialog covers the bar. Two looks only try the spot.
	s.window.frame = without

	for i := 1; i <= 2; i++ {
		reading := s.look(t, 1.5)

		assert.Equal(t, valobj.LookNotFound, reading.ExpStatus, "miss %d", i)
		assert.IsType(t, &valobj.ErrBarNotFound{}, reading.ExpErr)
		assert.Equal(t, []valobj.Rect{box}, s.reader.finds, "miss %d", i)
		require.NotNil(t, reading.View, "with no line to show, the whole picture is")
		assert.True(t, reading.View.Whole)
	}

	// The third miss searches again: the strip, and as the strip has no
	// line, the whole frame.
	reading := s.look(t, 1.5)
	assert.Equal(t, valobj.LookNotFound, reading.ExpStatus)
	assert.Equal(t, []valobj.Rect{box, strip, whole}, s.reader.finds)
	assert.Equal(t, valobj.Rect{}, s.screen.box, "the spot is forgotten")

	// With no spot every look searches the strip.
	reading = s.look(t, 1.5)
	assert.Equal(t, valobj.LookNotFound, reading.ExpStatus)
	assert.Equal(t, []valobj.Rect{strip}, s.reader.finds)

	// The bar is back, somewhere else on the strip.
	s.window.frame = gameFrame(t, 1024, 768, bar1xOther, 300, 700)

	reading = s.look(t, 1.5)
	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, int64(38849), reading.Exp.Exp)
	assert.NotEqual(t, box, s.screen.box)
	assert.NotEqual(t, valobj.Rect{}, s.screen.box)

	// One miss, then a read: the count of misses starts again.
	moved := s.screen.box
	s.window.frame = without
	s.look(t, 1.5)
	s.look(t, 1.5)
	s.window.frame = gameFrame(t, 1024, 768, bar1xOther, 300, 700)
	s.look(t, 1.5)
	s.window.frame = without
	s.look(t, 1.5)

	reading = s.look(t, 1.5)
	assert.Equal(t, []valobj.Rect{moved}, s.reader.finds, "two misses after a read: still only the spot")
	assert.Equal(t, valobj.LookNotFound, reading.ExpStatus)
}

func TestScreenSearchesTheWholeFrameAtMostEveryTenSeconds(t *testing.T) {
	t.Parallel()

	// The bar is above the bottom strip (the top 78% of the frame), where
	// only a search of the whole frame finds it.
	high := gameFrame(t, 1024, 768, bar1x, 400, 200)
	empty := gameFrame(t, 1024, 768, "", 0, 0)
	strip, whole := stripOf(1024, 768), valobj.Rect{}

	s := newScreenUnderTest(t, empty)

	// The first look may search everything.
	reading := s.look(t, 0)
	assert.Equal(t, valobj.LookNotFound, reading.ExpStatus)
	assert.Equal(t, []valobj.Rect{strip, whole}, s.reader.finds)

	// The bar shows up, high: for ten seconds only the strip is searched,
	// and it is not found.
	s.window.frame = high
	wholeSearches := 0

	for range 6 { // 1.5 s to 9 s after the search
		reading = s.look(t, 1.5)

		assert.Equal(t, valobj.LookNotFound, reading.ExpStatus)
		assert.Equal(t, []valobj.Rect{strip}, s.reader.finds)
	}

	// 10.5 s after it, the whole frame is searched again, and has it.
	reading = s.look(t, 1.5)
	assert.Equal(t, []valobj.Rect{strip, whole}, s.reader.finds)
	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, int64(68601), reading.Exp.Exp)

	// Over a minute without any bar: a search of everything at most every
	// ten seconds. (The spot is tried first while it is remembered.)
	s.window.frame = empty

	for range 40 {
		s.look(t, 1.5)

		for i := range s.reader.finds {
			if s.reader.finds[i] == whole {
				wholeSearches++
			}
		}
	}

	assert.GreaterOrEqual(t, wholeSearches, 4)
	assert.LessOrEqual(t, wholeSearches, 6, "sixty seconds: six searches at the most")

	// Forgetting the spot does not bring the next whole search forward.
	s.screen.Forget()
	s.look(t, 1.5)

	last := 0

	for i := range s.reader.finds {
		if s.reader.finds[i] == whole {
			last++
		}
	}

	assert.LessOrEqual(t, wholeSearches+last, 7)
}

func TestScreenForgetsTheSpotWhenTheSizeChanges(t *testing.T) {
	s := newScreenUnderTest(t, gameFrame(t, 1024, 768, bar1x, 538, 730))

	s.look(t, 0)
	require.NotEqual(t, valobj.Rect{}, s.screen.box)

	// The window is resized: the bar is elsewhere, at another size.
	s.window.frame = gameFrame(t, 1280, 960, bar125, 700, 915)

	reading := s.look(t, 1.5)

	assert.Equal(t, []valobj.Rect{stripOf(1280, 960)}, s.reader.finds, "the old spot is not tried")
	assert.Equal(t, 1280, reading.Width)
	assert.Equal(t, 960, reading.Height)
	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, int64(68601), reading.Exp.Exp)
	assert.InDelta(t, 1.25, reading.Exp.Scale, 1.25*0.0075)
	assert.Equal(t, valobj.UIModeDefault, reading.UI)
	assert.NoError(t, reading.FrameErr)
}

// The scale the digits were read at must be one the frame's height allows.
func TestScreenScaleCrossCheck(t *testing.T) {
	tests := []struct {
		name          string
		width, height int
		file          string
		x, y          int
		scale         float64
		mode          valobj.UIMode
		geometry      bool
	}{
		{"1x in a 768 pixel frame", 1024, 768, bar1x, 538, 730, 1, valobj.UIModeUnknown, false},
		{"1.25x in a 960 pixel frame: Default", 1280, 960, bar125, 700, 915, 1.25, valobj.UIModeDefault, false},
		{"2x in the owner's 1536 pixel frame", 1400, 1536, bar2x, 700, 1470, 2, valobj.UIModeUnknown, false},
		{"1x in a 1080 pixel frame: Ideal", 1280, 1080, bar1x, 600, 1040, 1, valobj.UIModeIdeal, false},
		{"2x in a 1080 pixel frame: the other step", 1400, 1080, bar2x, 700, 1010, 2, valobj.UIModeIdeal, false},
		// The title bar left on a 1280 x 960 window: 988 rows would show
		// the interface at 1.286x, not 1.25x.
		{"1.25x in a frame 28 rows too tall", 1280, 988, bar125, 700, 943, 1.25, valobj.UIModeUnknown, true},
		{"1.25x in a 768 pixel frame", 1024, 768, bar125, 500, 725, 1.25, valobj.UIModeUnknown, true},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			s := newScreenUnderTest(t, ownPixels(gameFrame(t, tt.width, tt.height, tt.file, tt.x, tt.y)))

			reading := s.look(t, 0)

			// The EXP line is read either way: its reader fits its own
			// scale.
			require.Equal(t, valobj.LookOK, reading.ExpStatus)
			assert.Equal(t, int64(68601), reading.Exp.Exp)
			assert.InDelta(t, tt.scale, reading.Exp.Scale, tt.scale*0.0075)
			assert.Equal(t, tt.mode, reading.UI)

			if !tt.geometry {
				assert.NoError(t, reading.FrameErr)

				return
			}

			var geometry *valobj.ErrFrameGeometry

			require.ErrorAs(t, reading.FrameErr, &geometry)
			assert.Equal(t, tt.width, geometry.Width)
			assert.Equal(t, tt.height, geometry.Height)
			assert.InDelta(t, tt.scale, geometry.Scale, tt.scale*0.0075)
			assert.Contains(t, geometry.Error(), "not the game's client area")
		})
	}

	// The digit reader's scales lie on a grid of half-percent steps, so a
	// true 2.0 is read as 2.0002 or a step beside it: the tolerance must
	// take that, and not a title bar's worth.
	tolerance := DefaultRules().Screen.ScaleTolerance
	assert.GreaterOrEqual(t, tolerance, 0.005)
	assert.Less(t, tolerance, 28.0/2160)
}

func TestScreenTurnsAPanicIntoAFailedPart(t *testing.T) {
	s := newScreenUnderTest(t, gameFrame(t, 1024, 768, bar1x, 538, 730))

	s.look(t, 0)
	require.NotEqual(t, valobj.Rect{}, s.screen.box)

	// The reader breaks: an index out of range, as a real bug would be.
	var none []int

	s.reader.panicWith = func() (cause any) {
		defer func() { cause = recover() }()

		return none[3]
	}()

	reading := s.look(t, 1.5)

	var failed *valobj.ErrPartFailed

	require.ErrorAs(t, reading.ExpErr, &failed)
	assert.Equal(t, "exp", failed.Part)
	assert.Error(t, failed.Err, "the panic was an error and is kept")
	assert.Contains(t, failed.Error(), "index out of range")
	assert.Contains(t, failed.Stack, "spyReader")
	assert.Equal(t, valobj.LookNone, reading.ExpStatus)
	assert.Nil(t, reading.View)
	assert.Equal(t, 1024, reading.Width, "the look itself went through")
	assert.Equal(t, valobj.Rect{}, s.screen.box, "the spot is forgotten")

	// The part rests: for a minute the reader is not called at all.
	for range 39 { // 58.5 s
		reading = s.look(t, 1.5)

		require.ErrorAs(t, reading.ExpErr, &failed)
		assert.Empty(t, s.reader.finds)
	}

	// Then it tries again, and breaks again.
	reading = s.look(t, 1.5)
	require.ErrorAs(t, reading.ExpErr, &failed)
	assert.Len(t, s.reader.finds, 1)

	// A panic that is no error is kept as text.
	s.reader.panicWith = "no such glyph"
	reading = s.look(t, 61)

	require.ErrorAs(t, reading.ExpErr, &failed)
	assert.NoError(t, failed.Err)
	assert.Equal(t, "reader part 'exp' failed: no such glyph", failed.Error())

	// A frame of another size ends the rest: the cause may be gone.
	s.reader.panicWith = nil
	s.window.frame = gameFrame(t, 1280, 960, bar125, 700, 915)

	reading = s.look(t, 1.5)
	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.NoError(t, reading.ExpErr)
}

func TestScreenDoesNotTrustANumberThatFitsNoLevel(t *testing.T) {
	s := newScreenUnderTest(t, gameFrame(t, 1024, 768, bar1x, 538, 730))

	// The digits matched, but "1 [71.68%]" is no level's bar.
	s.reader.answer = &valobj.ExpReading{Exp: 1, Percent: 71.68, Scale: 1}

	reading := s.look(t, 0)

	var unclear *valobj.ErrUnclear

	assert.Equal(t, valobj.LookUnclear, reading.ExpStatus)
	require.ErrorAs(t, reading.ExpErr, &unclear)
	assert.Equal(t, "exp", unclear.Part)
	assert.NotNil(t, reading.View, "View capture still shows what was looked at")
	assert.Equal(t, valobj.Rect{}, s.screen.box, "a spot that did not read is not remembered")

	// Under 0.2% anything fits (too little EXP to tell).
	s.reader.answer = &valobj.ExpReading{Exp: 1, Percent: 0.05, Scale: 1}
	reading = s.look(t, 1.5)
	assert.Equal(t, valobj.LookOK, reading.ExpStatus)

	// A bar the reader cannot make out at all is unclear too.
	s.reader.answer = nil
	s.screen.Forget()

	covered := gameFrame(t, 1024, 768, bar1x, 538, 730)
	lay := reading.Layout
	fill(covered, valobj.Rect{X: lay.Box.X + 8, Y: lay.Box.Y, W: 8, H: lay.Box.H}, 255, 255, 255)
	s.window.frame = covered

	reading = s.look(t, 1.5)
	assert.NotEqual(t, valobj.LookOK, reading.ExpStatus)
	assert.Error(t, reading.ExpErr)
}

// A bar that shows only its percentage is read and said to be one; what to
// do with it is the session's business (Phase 5).
func TestScreenReadsABarWithOnlyAPercentage(t *testing.T) {
	s := newScreenUnderTest(t, gameFrame(t, 1024, 768, bar1xPct, 538, 730))

	reading := s.look(t, 0)

	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.True(t, reading.Exp.PercentOnly)
	assert.InDelta(t, 36.62, reading.Exp.Percent, 1e-9)

	// The spot keeps the label in: 5.5 digit heights to the left.
	lay := reading.Layout
	assert.Equal(t, max(0, int(float64(lay.Box.X)-5.5*lay.GlyphHeight)), s.screen.box.X)

	reading = s.look(t, 1.5)
	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, []valobj.Rect{s.screen.box}, s.reader.finds)
}

func TestScreenWithoutAPicture(t *testing.T) {
	causes := []error{
		&valobj.ErrNoWindow{},
		&valobj.ErrMinimized{Title: "MapleStory"},
		&valobj.ErrNoPermission{Permission: "Screen Recording"},
		&valobj.ErrTimeout{Op: "window capture", After: 3 * time.Second},
	}

	for i := range causes {
		s := newScreenUnderTest(t, nil)
		s.window.err = causes[i]

		reading, err := s.screen.Look(context.Background(), s.now)

		assert.Nil(t, reading)
		assert.Same(t, causes[i], err)
		assert.Empty(t, s.reader.finds)
	}
}

func TestScreenPickWindow(t *testing.T) {
	s := newScreenUnderTest(t, gameFrame(t, 1024, 768, bar1x, 538, 730))

	s.look(t, 0)
	require.NotEqual(t, valobj.Rect{}, s.screen.box)

	s.screen.PickWindow(valobj.WindowMatch{ID: 12})

	assert.Equal(t, []valobj.WindowMatch{{ID: 12}}, s.window.picks)
	assert.Equal(t, valobj.Rect{}, s.screen.box, "where things were in the old window means nothing")

	s.look(t, 1.5)
	assert.Equal(t, []valobj.Rect{stripOf(1024, 768)}, s.reader.finds)
}

// With an area selected only that area is searched: not the remembered
// spot, not the strip, not the whole frame.
func TestScreenSelectArea(t *testing.T) {
	s := newScreenUnderTest(t, gameFrame(t, 1024, 768, bar1x, 538, 730))

	s.look(t, 0)
	require.False(t, s.screen.box.Empty())

	area := valobj.Rect{X: 500, Y: 700, W: 400, H: 68}
	s.screen.SelectArea(area)
	assert.True(t, s.screen.box.Empty(), "selecting forgets the spot")

	for range 3 {
		reading := s.look(t, 1.5)

		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Equal(t, int64(68601), reading.Exp.Exp)
		assert.Equal(t, []valobj.Rect{area}, s.reader.finds)
	}

	// An area without the bar: not found, and it says it only looked there.
	away := valobj.Rect{X: 0, Y: 0, W: 300, H: 200}
	s.screen.SelectArea(away)

	reading := s.look(t, 1.5)

	var missing *valobj.ErrBarNotFound

	require.ErrorAs(t, reading.ExpErr, &missing)
	assert.True(t, missing.InArea)
	assert.Equal(t, []valobj.Rect{away}, s.reader.finds)

	// An area that sticks out of the frame is cut to it.
	s.screen.SelectArea(valobj.Rect{X: 500, Y: 700, W: 4000, H: 4000})
	s.look(t, 1.5)
	assert.Equal(t, []valobj.Rect{{X: 500, Y: 700, W: 524, H: 68}}, s.reader.finds)

	// An area that lies outside the frame altogether means nothing: the
	// look goes back to searching.
	s.screen.SelectArea(valobj.Rect{X: 3000, Y: 3000, W: 50, H: 50})

	reading = s.look(t, 1.5)
	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, []valobj.Rect{stripOf(1024, 768)}, s.reader.finds)

	// The empty area goes back to searching.
	s.screen.SelectArea(area)
	s.screen.SelectArea(valobj.Rect{})

	reading = s.look(t, 1.5)
	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, []valobj.Rect{stripOf(1024, 768)}, s.reader.finds)
}

// A look that finds no line shows the whole picture, shrunk by a whole
// factor, so an area can be selected on it.
func TestScreenShowsTheWholeFrameWhenThereIsNoLine(t *testing.T) {
	t.Parallel()

	frame := gameFrame(t, 2732, 1536, "", 0, 0)
	fill(frame, valobj.Rect{X: 0, Y: 0, W: 10, H: 10}, 250, 130, 10)

	s := newScreenUnderTest(t, frame)
	reading := s.look(t, 0)

	require.Equal(t, valobj.LookNotFound, reading.ExpStatus)
	require.NotNil(t, reading.View)

	view := reading.View
	assert.True(t, view.Whole)
	assert.Equal(t, 5, view.Shrink, "2732 pixels fit into 640 five to one")
	assert.Equal(t, 546, view.Image.Width)
	assert.Equal(t, 307, view.Image.Height)
	assert.Equal(t, valobj.Rect{X: 0, Y: 0, W: 2730, H: 1535}, view.Origin)
	assert.Empty(t, view.Boxes)

	// A pixel is the mean of the pixels it stands for (BGRA).
	assert.Equal(t, []uint8{250, 130, 10, 255}, view.Image.Pix[:4])
	assert.Equal(t, []uint8{30, 30, 30, 255}, view.Image.Pix[4*4:4*4+4])

	// A rectangle dragged on the picture is a rectangle of the frame.
	assert.Equal(t, valobj.Rect{X: 500, Y: 1400, W: 300, H: 50}, view.FrameRect(valobj.Rect{X: 100, Y: 280, W: 60, H: 10}))

	// A crop stands for itself, moved to where it was cut from.
	found := newScreenUnderTest(t, gameFrame(t, 1024, 768, bar1x, 538, 730)).look(t, 0)
	require.NotNil(t, found.View)
	assert.False(t, found.View.Whole)
	assert.Equal(t, 1, found.View.Shrink)
	assert.Equal(t,
		valobj.Rect{X: found.View.Origin.X + 3, Y: found.View.Origin.Y + 4, W: 20, H: 6},
		found.View.FrameRect(valobj.Rect{X: 3, Y: 4, W: 20, H: 6}),
	)
}
