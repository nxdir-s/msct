package domain

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeMapName is a ports.MapName that answers what the test set and notes
// when it was asked what.
type fakeMapName struct {
	// at is the seconds since the first look, set by the test before a
	// look.
	at float64

	// box is what FindBox finds; empty: no info box in sight.
	box valobj.Rect
	// print is what Print gives; nil: nothing of the box is in the frame.
	print *valobj.MapPrint
	// text is what Read reads (empty: no name is certain) and err what it
	// fails with.
	text string
	err  error

	// panicFind, panicPrint and panicRead, when not nil, are what the
	// three panic with.
	panicFind  any
	panicPrint any
	panicRead  any

	// findAt, printAt, changedAt and readAt are when each was asked.
	findAt    []float64
	printAt   []float64
	changedAt []float64
	readAt    []float64

	// What they were asked with: the size of the frame and the area and
	// digit height FindBox got, the boxes Print and Read got, and the
	// digit height and the time Read got.
	sizes      []valobj.Point
	areas      []valobj.Rect
	glyphs     []float64
	printBoxes []valobj.Rect
	readBoxes  []valobj.Rect
	readGlyphs []float64
	readNows   []time.Time
}

func (f *fakeMapName) FindBox(frame *valobj.Frame, area valobj.Rect, glyphHeight float64) (valobj.Rect, bool) {
	f.findAt = append(f.findAt, f.at)
	f.sizes = append(f.sizes, valobj.Point{X: frame.Width, Y: frame.Height})
	f.areas = append(f.areas, area)
	f.glyphs = append(f.glyphs, glyphHeight)

	if f.panicFind != nil {
		panic(f.panicFind)
	}

	return f.box, !f.box.Empty()
}

func (f *fakeMapName) Print(_ *valobj.Frame, box valobj.Rect) (*valobj.MapPrint, bool) {
	f.printAt = append(f.printAt, f.at)
	f.printBoxes = append(f.printBoxes, box)

	if f.panicPrint != nil {
		panic(f.panicPrint)
	}

	return f.print, f.print != nil
}

// Changed is true when the two prints are of different texts: their one
// pixel differs.
func (f *fakeMapName) Changed(a, b *valobj.MapPrint) bool {
	f.changedAt = append(f.changedAt, f.at)

	if a == nil || b == nil {
		return true
	}

	return a.Pix[0] != b.Pix[0]
}

func (f *fakeMapName) Read(_ context.Context, _ *valobj.Frame, box valobj.Rect, glyphHeight float64, now time.Time) (valobj.TextLook, error) {
	f.readAt = append(f.readAt, f.at)
	f.readBoxes = append(f.readBoxes, box)
	f.readGlyphs = append(f.readGlyphs, glyphHeight)
	f.readNows = append(f.readNows, now)

	if f.panicRead != nil {
		panic(f.panicRead)
	}

	if f.err != nil {
		return valobj.TextLook{}, f.err
	}

	if len(f.text) == 0 {
		return valobj.TextLook{Why: "the letters aren't clear enough"}, nil
	}

	return valobj.TextLook{Text: f.text, Votes: 3, Tries: 3}, nil
}

// fakeJobName is a ports.JobName that answers what the test set and notes
// when it was asked.
type fakeJobName struct {
	// at is the seconds since the first look, set by the test before a
	// look.
	at float64

	// text is what Read reads (empty: no class is certain) and err what
	// it fails with.
	text string
	err  error
	// panicRead, when not nil, is what Read panics with.
	panicRead any

	readAt []float64
	sizes  []valobj.Point
	starts []valobj.PointF
	glyphs []float64
	nows   []time.Time
}

func (f *fakeJobName) Read(_ context.Context, frame *valobj.Frame, start valobj.PointF, glyphHeight float64, now time.Time) (valobj.TextLook, error) {
	f.readAt = append(f.readAt, f.at)
	f.sizes = append(f.sizes, valobj.Point{X: frame.Width, Y: frame.Height})
	f.starts = append(f.starts, start)
	f.glyphs = append(f.glyphs, glyphHeight)
	f.nows = append(f.nows, now)

	if f.panicRead != nil {
		panic(f.panicRead)
	}

	if f.err != nil {
		return valobj.TextLook{}, f.err
	}

	if len(f.text) == 0 {
		return valobj.TextLook{Why: "the letters aren't clear enough"}, nil
	}

	return valobj.TextLook{Text: f.text, Votes: 3, Tries: 3}, nil
}

// screenMapTestPrint is the print of the text numbered id: two with the
// same number show the same text to fakeMapName.Changed.
func screenMapTestPrint(id uint8) *valobj.MapPrint {
	return &valobj.MapPrint{Width: 1, Height: 1, Pix: []uint8{id}}
}

// screenMapTestBox is where the fake finds the minimap's info box.
func screenMapTestBox() valobj.Rect {
	return valobj.Rect{X: 8, Y: 30, W: 120, H: 28}
}

// The frames these tests look at are small, so that the EXP line, which
// every look reads first, costs little: a 420 x 300 game.
const (
	screenMapTestWidth  int = 420
	screenMapTestHeight int = 300
)

// screenMapTestFrame is the small game with the bar scene file at its
// bottom; an empty file gives a game with no bar.
func screenMapTestFrame(t testing.TB, file string) *valobj.Frame {
	t.Helper()

	return gameFrame(t, screenMapTestWidth, screenMapTestHeight, file, 200, 262)
}

// screenMapTest is a Screen with a fake map name reader and a fake class
// reader beside its real EXP reader.
type screenMapTest struct {
	*screenUnderTest

	maps *fakeMapName
	jobs *fakeJobName
	// at is the seconds since the first look.
	at float64
}

// newScreenMapTest is the screen over the small game with its bar, the
// info box in sight and both texts readable.
func newScreenMapTest(t testing.TB) *screenMapTest {
	t.Helper()

	window := &fakeGameWindow{frame: screenMapTestFrame(t, bar1x)}
	reader := &spyReader{inner: testReader(t)}
	maps := &fakeMapName{box: screenMapTestBox(), print: screenMapTestPrint(1), text: "Henesys Hunting Ground I"}
	jobs := &fakeJobName{text: "Cleric"}

	return &screenMapTest{
		screenUnderTest: &screenUnderTest{
			screen: NewScreen(DefaultRules(), window, reader, testLevels(), WithMapName(maps), WithJobName(jobs)),
			window: window,
			reader: reader,
			now:    testTime(),
		},
		maps: maps,
		jobs: jobs,
	}
}

// look takes one look seconds after the last.
func (m *screenMapTest) look(t testing.TB, seconds float64) *valobj.Reading {
	t.Helper()

	m.at += seconds
	m.maps.at, m.jobs.at = m.at, m.at

	return m.screenUnderTest.look(t, seconds)
}

// when is the time of the look at seconds after the first.
func (m *screenMapTest) when(seconds float64) time.Time {
	return testTime().Add(time.Duration(seconds * float64(time.Second)))
}

// The fakes are the ports.
func TestScreenMapFakesAreThePorts(t *testing.T) {
	var (
		maps ports.MapName = &fakeMapName{}
		jobs ports.JobName = &fakeJobName{}
	)

	assert.NotNil(t, maps)
	assert.NotNil(t, jobs)
}

// While the minimap's info box is not known it is searched for every
// Rules.Screen.MapSearchSeconds, in the top left of the frame, and the look
// says that the map name cannot be seen. Once it is found its name is read,
// once.
func TestScreenMapSearchesForTheBoxEveryThreeSeconds(t *testing.T) {
	m := newScreenMapTest(t)
	m.maps.box = valobj.Rect{}

	// Half a second apart, for ten seconds.
	for i := range 21 {
		step := 0.5
		if i == 0 {
			step = 0
		}

		reading := m.look(t, step)

		require.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Empty(t, reading.Map, "at %v", m.at)
		assert.Equal(t, "Can't see the map name. Is the minimap open?", reading.MapNote, "at %v", m.at)
		assert.True(t, reading.MapSeenAt.IsZero(), "at %v: never seen", m.at)
		assert.Empty(t, reading.PartErrs)
	}

	assert.Equal(t, []float64{0, 3, 6, 9}, m.maps.findAt)
	assert.Empty(t, m.maps.printAt)
	assert.Empty(t, m.maps.changedAt)
	assert.Empty(t, m.maps.readAt)

	// It is searched for in the top left 40% by 30% of the picture read,
	// with the EXP digit height.
	lay := m.look(t, 0.5).Layout

	for i := range m.maps.findAt {
		assert.Equal(t, valobj.Point{X: screenMapTestWidth, Y: screenMapTestHeight}, m.maps.sizes[i])
		assert.Equal(t, valobj.Rect{W: 168, H: 90}, m.maps.areas[i])
		assert.InDelta(t, lay.GlyphHeight, m.maps.glyphs[i], 0)
	}

	// The minimap opens at 10.5. The search at 12 finds the box, and the
	// name in it is read at that look, and at that look only.
	m.maps.box = screenMapTestBox()

	for range 20 { // 11 to 20.5
		reading := m.look(t, 0.5)

		switch {
		case m.at < 12:
			assert.Empty(t, reading.Map)
			assert.NotEmpty(t, reading.MapNote)
			assert.True(t, reading.MapSeenAt.IsZero())
		case m.at == 12:
			assert.Equal(t, "Henesys Hunting Ground I", reading.Map)
			assert.Empty(t, reading.MapNote)
			assert.Equal(t, m.now, reading.MapSeenAt)
		default:
			assert.Empty(t, reading.Map, "at %v: the name is carried by the look that read it", m.at)
			assert.Empty(t, reading.MapNote, "at %v", m.at)
			assert.Equal(t, m.now, reading.MapSeenAt, "at %v: the box is in sight", m.at)
		}
	}

	assert.Equal(t, []float64{0, 3, 6, 9, 12}, m.maps.findAt, "a box that is known is not searched for")
	assert.Equal(t, []float64{12}, m.maps.readAt)
	assert.Equal(t, []valobj.Rect{screenMapTestBox()}, m.maps.readBoxes)
	assert.InDelta(t, lay.GlyphHeight, m.maps.readGlyphs[0], 0)
	assert.Equal(t, []time.Time{m.when(12)}, m.maps.readNows, "the read is stamped with the look's time")

	// The print is taken at every look from then on, of the box found.
	assert.Len(t, m.maps.printAt, 18)
	assert.InDelta(t, 12.0, m.maps.printAt[0], 0)
	assert.InDelta(t, 20.5, m.maps.printAt[17], 0)

	for i := range m.maps.printBoxes {
		assert.Equal(t, screenMapTestBox(), m.maps.printBoxes[i])
	}

	// And held against the one before, from the second on.
	assert.Len(t, m.maps.changedAt, 17)
	assert.InDelta(t, 12.5, m.maps.changedAt[0], 0)
}

// The name is read again only when the box's text changed: the box is
// dropped, found again a second later (its size can change), and read.
func TestScreenMapReadsTheNameAgainWhenThePrintChanges(t *testing.T) {
	m := newScreenMapTest(t)

	reading := m.look(t, 0)

	assert.Equal(t, "Henesys Hunting Ground I", reading.Map)
	assert.Equal(t, []float64{0}, m.maps.findAt)
	assert.Equal(t, []float64{0}, m.maps.readAt)

	// A minute on the same map: the print is taken at every look, the
	// name is not read.
	for range 120 {
		reading = m.look(t, 0.5)

		assert.Empty(t, reading.Map)
		assert.Empty(t, reading.MapNote)
		assert.Equal(t, m.now, reading.MapSeenAt)
	}

	assert.Equal(t, []float64{0}, m.maps.findAt)
	assert.Equal(t, []float64{0}, m.maps.readAt)
	assert.Len(t, m.maps.printAt, 121)
	assert.Len(t, m.maps.changedAt, 120)

	// Another map, with a wider box: at 60.5 the print differs.
	wider := valobj.Rect{X: 8, Y: 30, W: 150, H: 28}
	m.maps.print, m.maps.text, m.maps.box = screenMapTestPrint(2), "Ellinia", wider

	reading = m.look(t, 0.5)

	assert.Empty(t, reading.Map, "the changed text is noticed, not read yet")
	assert.Equal(t, m.when(60.5), reading.MapSeenAt, "the box was in sight")
	assert.Equal(t, []float64{0}, m.maps.readAt)
	assert.Equal(t, []float64{0}, m.maps.findAt)

	// Half a second later the box is not known and not yet searched for.
	reading = m.look(t, 0.5)

	assert.Empty(t, reading.Map)
	assert.Equal(t, []float64{0}, m.maps.findAt)
	assert.Len(t, m.maps.printAt, 122, "no box, no print")
	assert.Equal(t, m.when(60.5), reading.MapSeenAt)

	// A second after the change it is found again, and its name read.
	reading = m.look(t, 0.5)

	assert.Equal(t, "Ellinia", reading.Map)
	assert.Empty(t, reading.MapNote)
	assert.Equal(t, m.when(61.5), reading.MapSeenAt)
	assert.Equal(t, []float64{0, 61.5}, m.maps.findAt)
	assert.Equal(t, []float64{0, 61.5}, m.maps.readAt)
	assert.Equal(t, wider, m.maps.readBoxes[1], "the box as it was found again")

	// And then not again.
	for range 40 {
		reading = m.look(t, 0.5)

		assert.Empty(t, reading.Map)
		assert.Empty(t, reading.MapNote)
	}

	assert.Equal(t, []float64{0, 61.5}, m.maps.findAt)
	assert.Equal(t, []float64{0, 61.5}, m.maps.readAt)
	assert.Equal(t, wider, m.maps.printBoxes[len(m.maps.printBoxes)-1])

	// At the engine's pace, a look every second and a half, the look after
	// the change is already a second later: it finds and reads.
	m.maps.print, m.maps.text = screenMapTestPrint(3), "Perion"

	reading = m.look(t, 1.5)
	assert.Empty(t, reading.Map)
	assert.Empty(t, reading.MapNote)

	reading = m.look(t, 1.5)
	assert.Equal(t, "Perion", reading.Map)
	assert.Empty(t, reading.MapNote)
	assert.Len(t, m.maps.readAt, 3)
	assert.Len(t, m.maps.findAt, 3)
}

// A name that does not read is tried again every
// Rules.Screen.MapReadSeconds, until it reads.
func TestScreenMapTriesANameThatDoesNotReadAgain(t *testing.T) {
	m := newScreenMapTest(t)
	m.maps.text = ""

	for i := range 31 { // 0 to 15
		step := 0.5
		if i == 0 {
			step = 0
		}

		if m.at+step == 15 {
			m.maps.text = "Sleepywood"
		}

		reading := m.look(t, step)

		if m.at == 15 {
			assert.Equal(t, "Sleepywood", reading.Map)
		} else {
			assert.Empty(t, reading.Map, "at %v", m.at)
		}

		assert.Empty(t, reading.MapNote, "at %v: the box is in sight, only its name is not clear", m.at)
		assert.Equal(t, m.now, reading.MapSeenAt)
		assert.Empty(t, reading.PartErrs)
	}

	assert.Equal(t, []float64{0, 5, 10, 15}, m.maps.readAt)
	assert.Equal(t, []float64{0}, m.maps.findAt)

	// Read: not again.
	for range 30 {
		m.look(t, 0.5)
	}

	assert.Equal(t, []float64{0, 5, 10, 15}, m.maps.readAt)
}

// A name gone out of sight for more than Rules.Screen.MapHiddenSeconds is
// looked for harder: its box every MapSearchHiddenSeconds, and a name that
// does not read at the look that finds it again after MapReadHiddenSeconds.
func TestScreenMapLooksHarderForANameThatWentMissing(t *testing.T) {
	m := newScreenMapTest(t)

	for i := range 4 { // 0 to 1.5
		step := 0.5
		if i == 0 {
			step = 0
		}

		m.look(t, step)
	}

	require.Equal(t, []float64{0}, m.maps.findAt)
	require.Equal(t, []float64{0}, m.maps.readAt)

	// The minimap is closed at 2: the box gives no print, and is not found.
	m.maps.print, m.maps.box = nil, valobj.Rect{}

	for range 17 { // 2 to 10
		reading := m.look(t, 0.5)

		assert.Empty(t, reading.Map)
		assert.Equal(t, "Can't see the map name. Is the minimap open?", reading.MapNote, "at %v", m.at)
		assert.Equal(t, m.when(1.5), reading.MapSeenAt, "at %v: when it was last in sight", m.at)
		assert.Empty(t, reading.PartErrs)
	}

	// The box was dropped at 2, when it gave no print. The search before
	// it was at 0, so the next is due at 3; out of sight for a second and
	// a half then, the one after is due three seconds later, at 6; and
	// from then on, out of sight for more than three seconds, every second.
	assert.Equal(t, []float64{0, 3, 6, 7, 8, 9, 10}, m.maps.findAt)
	assert.Equal(t, []float64{0, 0.5, 1, 1.5, 2}, m.maps.printAt)
	assert.Equal(t, []float64{0}, m.maps.readAt)

	// It opens again at 10.5, on another map, showing a name that does not
	// read. The search at 11 finds it, and its name is read at that look:
	// the print of a box just found is held against nothing, so it is not
	// taken for a change of map, which would have the box found once more.
	// Found after more than three seconds out of sight, the name is tried
	// again two seconds later, and, in sight since, every five seconds
	// after that.
	changes := len(m.maps.changedAt)
	m.maps.print, m.maps.box, m.maps.text = screenMapTestPrint(2), screenMapTestBox(), ""

	for range 30 { // 10.5 to 25
		reading := m.look(t, 0.5)

		assert.Empty(t, reading.Map)

		if m.at < 11 {
			assert.NotEmpty(t, reading.MapNote)
			assert.Equal(t, m.when(1.5), reading.MapSeenAt)
		} else {
			assert.Empty(t, reading.MapNote, "at %v", m.at)
			assert.Equal(t, m.now, reading.MapSeenAt)
		}
	}

	assert.Equal(t, []float64{0, 3, 6, 7, 8, 9, 10, 11}, m.maps.findAt)
	assert.Equal(t, []float64{0, 11, 13, 18, 23}, m.maps.readAt)
	require.Greater(t, len(m.maps.changedAt), changes)
	assert.InDelta(t, 11.5, m.maps.changedAt[changes], 0, "the first print held against another is the second of the box found")
}

// RequestMap makes the next look read the name though the print did not
// change, and search for a box that is not known though no search is due.
func TestScreenMapRequestMap(t *testing.T) {
	m := newScreenMapTest(t)

	m.look(t, 0)

	for range 4 { // to 6
		reading := m.look(t, 1.5)
		assert.Empty(t, reading.Map)
	}

	require.Equal(t, []float64{0}, m.maps.readAt)

	m.screen.RequestMap()

	reading := m.look(t, 1.5)

	assert.Equal(t, "Henesys Hunting Ground I", reading.Map)
	assert.Equal(t, []float64{0, 7.5}, m.maps.readAt)
	assert.Equal(t, []float64{0}, m.maps.findAt, "the box is known: only its name is read")

	// Once: the look after it reads nothing.
	reading = m.look(t, 1.5)

	assert.Empty(t, reading.Map)
	assert.Equal(t, []float64{0, 7.5}, m.maps.readAt)

	// A name that did not read and waits its five seconds is read at once.
	m.maps.text = ""
	m.screen.RequestMap()
	m.look(t, 1.5)
	require.Equal(t, []float64{0, 7.5, 10.5}, m.maps.readAt)

	m.maps.text = "Kerning City"
	m.screen.RequestMap()

	reading = m.look(t, 0.5)

	assert.Equal(t, "Kerning City", reading.Map)
	assert.Equal(t, []float64{0, 7.5, 10.5, 11}, m.maps.readAt)

	// With no box known the search is brought forward too.
	q := newScreenMapTest(t)
	q.maps.box = valobj.Rect{}

	q.look(t, 0)
	q.look(t, 0.5)
	require.Equal(t, []float64{0}, q.maps.findAt)

	q.screen.RequestMap()
	q.maps.box = screenMapTestBox()

	reading = q.look(t, 0.5)

	assert.Equal(t, []float64{0, 1}, q.maps.findAt)
	assert.Equal(t, []float64{1}, q.maps.readAt)
	assert.Equal(t, "Henesys Hunting Ground I", reading.Map)
}

// Forget drops the box: the next look searches for it and reads its name
// again, and the class too.
func TestScreenMapForget(t *testing.T) {
	m := newScreenMapTest(t)

	m.look(t, 0)
	m.look(t, 1.5)
	m.look(t, 1.5)

	require.Equal(t, []float64{0}, m.maps.findAt)
	require.Equal(t, []float64{0}, m.maps.readAt)
	require.Equal(t, []float64{0}, m.jobs.readAt)

	// The box moved meanwhile: it is the new one that is used from now on.
	moved := valobj.Rect{X: 40, Y: 12, W: 120, H: 28}
	m.maps.box = moved
	m.screen.Forget()

	reading := m.look(t, 1.5)

	assert.Equal(t, []float64{0, 4.5}, m.maps.findAt)
	assert.Equal(t, []float64{0, 4.5}, m.maps.readAt)
	assert.Equal(t, moved, m.maps.readBoxes[1])
	assert.Equal(t, moved, m.maps.printBoxes[len(m.maps.printBoxes)-1])
	assert.Equal(t, "Henesys Hunting Ground I", reading.Map)
	assert.Equal(t, []float64{0, 4.5}, m.jobs.readAt)
	assert.Equal(t, "Cleric", reading.Job)

	// The print of the box before is forgotten with it: the first print
	// of the new box is held against nothing.
	assert.Len(t, m.maps.printAt, 4)
	assert.Equal(t, []float64{1.5, 3}, m.maps.changedAt)

	// Selecting an area and picking a window forget as well.
	m.look(t, 1.5)
	m.screen.SelectArea(valobj.Rect{})
	m.look(t, 1.5)

	assert.Equal(t, []float64{0, 4.5, 7.5}, m.maps.findAt)
	assert.Equal(t, []float64{0, 4.5, 7.5}, m.maps.readAt)

	m.screen.PickWindow(valobj.WindowMatch{ID: 7})
	m.look(t, 1.5)

	assert.Equal(t, []float64{0, 4.5, 7.5, 9}, m.maps.findAt)
	assert.Equal(t, []float64{0, 4.5, 7.5, 9}, m.maps.readAt)
	assert.Equal(t, []float64{0, 4.5, 7.5, 9}, m.jobs.readAt)

	// A frame of another size forgets too: the box is searched for in the
	// new picture.
	m.window.frame = gameFrame(t, 500, 320, bar1x, 250, 282)

	reading = m.look(t, 1.5)

	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, []float64{0, 4.5, 7.5, 9, 10.5}, m.maps.findAt)
	assert.Equal(t, valobj.Point{X: 500, Y: 320}, m.maps.sizes[4])
	assert.Equal(t, valobj.Rect{W: 200, H: 96}, m.maps.areas[4])
}

// The class is read every Rules.Screen.JobSeconds once it was read, and
// every JobRetrySeconds while it was not; the class last read is in every
// Reading.
func TestScreenJobIsReadOnceAMinute(t *testing.T) {
	m := newScreenMapTest(t)
	m.jobs.text = ""

	// Half a second apart, for half a minute: no class reads.
	for i := range 60 { // 0 to 29.5
		step := 0.5
		if i == 0 {
			step = 0
		}

		reading := m.look(t, step)

		require.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Empty(t, reading.Job, "at %v", m.at)
		assert.Empty(t, reading.PartErrs)
	}

	assert.Equal(t, []float64{0, 10, 20}, m.jobs.readAt)

	// It is asked about the place the EXP line gives: where the number
	// starts, on the line's centre, with its digit height, at the look's
	// time.
	lay := m.look(t, 0).Layout

	for i := range m.jobs.readAt {
		assert.Equal(t, valobj.PointF{X: float64(lay.Box.X), Y: lay.CenterY}, m.jobs.starts[i])
		assert.InDelta(t, lay.GlyphHeight, m.jobs.glyphs[i], 0)
		assert.Equal(t, valobj.Point{X: screenMapTestWidth, Y: screenMapTestHeight}, m.jobs.sizes[i])
		assert.Equal(t, m.when(m.jobs.readAt[i]), m.jobs.nows[i])
	}

	// The read at 30 gives the class: it is in that Reading and in every
	// one after it, and it is read again a minute later.
	m.jobs.text = "Cleric"

	for range 121 { // 30 to 90
		reading := m.look(t, 0.5)

		assert.Equal(t, "Cleric", reading.Job, "at %v", m.at)
	}

	assert.Equal(t, []float64{0, 10, 20, 30, 90}, m.jobs.readAt)

	// A job advance: the read at 150 gives the new class.
	m.jobs.text = "Priest"

	for range 120 { // 90.5 to 150
		reading := m.look(t, 0.5)

		if m.at < 150 {
			assert.Equal(t, "Cleric", reading.Job, "at %v", m.at)
		} else {
			assert.Equal(t, "Priest", reading.Job, "at %v", m.at)
		}
	}

	assert.Equal(t, []float64{0, 10, 20, 30, 90, 150}, m.jobs.readAt)

	// A read that gives none (a window over the status bar) keeps the
	// class known, and is tried again ten seconds later.
	m.jobs.text = ""

	for range 150 { // 150.5 to 225
		reading := m.look(t, 0.5)

		assert.Equal(t, "Priest", reading.Job, "at %v", m.at)
	}

	assert.Equal(t, []float64{0, 10, 20, 30, 90, 150, 210, 220}, m.jobs.readAt)
}

// Neither part runs at every look: on a game that does not change, the
// text recognizer is asked for the map name once and for the class once a
// minute.
func TestScreenMapAndJobNeverReadAtEveryLook(t *testing.T) {
	m := newScreenMapTest(t)

	// A hundred looks a second and a half apart: 0 to 148.5 seconds.
	for i := range 100 {
		step := 1.5
		if i == 0 {
			step = 0
		}

		reading := m.look(t, step)

		require.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Equal(t, "Cleric", reading.Job)
		assert.Empty(t, reading.MapNote)
		assert.Empty(t, reading.PartErrs)

		if i == 0 {
			assert.Equal(t, "Henesys Hunting Ground I", reading.Map)
		} else {
			assert.Empty(t, reading.Map)
		}
	}

	require.InDelta(t, 148.5, m.at, 0)

	// The map: its box found once and its name read once, at the first
	// look; the print, which asks nobody, at every look.
	assert.Equal(t, []float64{0}, m.maps.findAt)
	assert.Equal(t, []float64{0}, m.maps.readAt)
	assert.Len(t, m.maps.printAt, 100)
	assert.Len(t, m.maps.changedAt, 99)

	// The class: at the first look and every 60 s after a read that gave
	// it. 60 and 120 are looks (the 41st and the 81st); the next would be
	// due at 180, after the last look at 148.5. Three reads.
	assert.Equal(t, []float64{0, 60, 120}, m.jobs.readAt)
}

// Both parts need the EXP line (its digit height, and where its number
// starts), and neither runs on a frame that is not the game's exact area:
// what they look at is placed by the frame's size.
func TestScreenMapAndJobAreSkippedWithoutATrustedFrame(t *testing.T) {
	idle := func(t *testing.T, m *screenMapTest, reading *valobj.Reading, why string) {
		t.Helper()

		assert.Empty(t, m.maps.findAt, why)
		assert.Empty(t, m.maps.printAt, why)
		assert.Empty(t, m.maps.changedAt, why)
		assert.Empty(t, m.maps.readAt, why)
		assert.Empty(t, m.jobs.readAt, why)
		assert.Empty(t, reading.Map, why)
		assert.Empty(t, reading.MapNote, why)
		assert.True(t, reading.MapSeenAt.IsZero(), why)
		assert.Empty(t, reading.Job, why)
		assert.Empty(t, reading.PartErrs, why)
	}

	t.Run("no EXP line read yet", func(t *testing.T) {
		m := newScreenMapTest(t)
		m.window.frame = screenMapTestFrame(t, "")

		for range 8 {
			reading := m.look(t, 1.5)

			require.Equal(t, valobj.LookNotFound, reading.ExpStatus)
			idle(t, m, reading, "no line, no digit height")
		}

		// The line comes into sight: both run at that look.
		m.window.frame = screenMapTestFrame(t, bar1x)

		reading := m.look(t, 1.5)

		require.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Equal(t, "Henesys Hunting Ground I", reading.Map)
		assert.Equal(t, "Cleric", reading.Job)
		assert.Equal(t, []float64{13.5}, m.maps.readAt)
		assert.Equal(t, []float64{13.5}, m.jobs.readAt)

		// Once it was read, a look that cannot read it (a window over the
		// bar) still looks at the minimap: the place is known.
		m.window.frame = screenMapTestFrame(t, "")
		m.maps.print, m.maps.text = screenMapTestPrint(2), "Ellinia"

		reading = m.look(t, 1.5)
		require.Equal(t, valobj.LookNotFound, reading.ExpStatus)
		assert.Equal(t, m.now, reading.MapSeenAt)
		assert.Equal(t, "Cleric", reading.Job)

		reading = m.look(t, 1.5)
		require.Equal(t, valobj.LookNotFound, reading.ExpStatus)
		assert.Equal(t, "Ellinia", reading.Map)
		assert.Equal(t, []float64{13.5, 16.5}, m.maps.readAt)
	})

	t.Run("a frame of the wrong size", func(t *testing.T) {
		// The interface at 1.25x in a frame 300 rows tall: no UI size
		// gives that.
		m := newScreenMapTest(t)
		skewed := gameFrame(t, screenMapTestWidth, screenMapTestHeight, bar125, 150, 255)
		m.window.frame = skewed

		for range 4 {
			reading := m.look(t, 1.5)

			require.Equal(t, valobj.LookOK, reading.ExpStatus)
			require.Error(t, reading.FrameErr)
			idle(t, m, reading, "the frame is not the game's exact area")
		}

		// The line goes out of sight in the same frame: the look has no
		// frame error to show, and the frame is no more trusted for it.
		m.window.frame = screenMapTestFrame(t, "")

		for range 4 {
			reading := m.look(t, 1.5)

			require.NotEqual(t, valobj.LookOK, reading.ExpStatus)
			require.NoError(t, reading.FrameErr)
			idle(t, m, reading, "the last line read was not at a scale the frame allows")
		}

		// A line at a scale the frame allows: both run.
		m.window.frame = screenMapTestFrame(t, bar1x)

		reading := m.look(t, 1.5)

		require.Equal(t, valobj.LookOK, reading.ExpStatus)
		require.NoError(t, reading.FrameErr)
		assert.Equal(t, "Henesys Hunting Ground I", reading.Map)
		assert.Equal(t, "Cleric", reading.Job)
		assert.Len(t, m.maps.findAt, 1)
		assert.Len(t, m.jobs.readAt, 1)

		// And the frame of the wrong size again: they stop, the class
		// known stays in the Reading, and so does when the box was seen.
		seen := m.now
		m.window.frame = skewed

		for range 4 {
			reading = m.look(t, 1.5)

			require.Error(t, reading.FrameErr)
			assert.Empty(t, reading.Map)
			assert.Empty(t, reading.MapNote)
			assert.Equal(t, "Cleric", reading.Job)
			assert.Equal(t, seen, reading.MapSeenAt)
		}

		assert.Len(t, m.maps.findAt, 1)
		assert.Len(t, m.maps.printAt, 1)
		assert.Len(t, m.maps.readAt, 1)
		assert.Len(t, m.jobs.readAt, 1)
	})

	t.Run("no reader wired", func(t *testing.T) {
		s := newScreenUnderTest(t, screenMapTestFrame(t, bar1x))

		reading := s.look(t, 0)

		require.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Empty(t, reading.Map)
		assert.Empty(t, reading.MapNote)
		assert.True(t, reading.MapSeenAt.IsZero())
		assert.Empty(t, reading.Job)
		assert.Empty(t, reading.PartErrs)
	})
}

// The text recognizer failing is said once, in the Reading's PartErrs, and
// the part rests for Rules.Screen.PartPauseSeconds; a recognizer that is
// only resting after an earlier failure is not said again, and is asked
// when its rest is over.
func TestScreenMapAndJobWhenTheTextReaderFails(t *testing.T) {
	t.Run("the map name", func(t *testing.T) {
		m := newScreenMapTest(t)
		cause := &valobj.ErrTextFailed{Timeout: true}
		m.maps.err = cause

		reading := m.look(t, 0)

		require.Len(t, reading.PartErrs, 1)

		var failed *valobj.ErrPartFailed

		require.ErrorAs(t, reading.PartErrs[0], &failed)
		assert.Equal(t, PartMap, failed.Part)
		assert.Same(t, cause, failed.Err)
		assert.Empty(t, failed.Detail)
		assert.Empty(t, failed.Stack, "nothing panicked")
		assert.Equal(t, "reader part 'map name' failed: text recognition took too long", failed.Error())

		// The rest of the look is whole.
		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Equal(t, int64(68601), reading.Exp.Exp)
		assert.Empty(t, reading.Map)
		assert.Empty(t, reading.MapNote, "the box is in sight")
		assert.Equal(t, m.now, reading.MapSeenAt)
		assert.Equal(t, "Cleric", reading.Job)

		// A minute of rest for the read; the box is still watched.
		m.maps.err = nil

		for range 119 { // 0.5 to 59.5
			reading = m.look(t, 0.5)

			assert.Empty(t, reading.PartErrs, "at %v", m.at)
			assert.Empty(t, reading.Map, "at %v", m.at)
			assert.Equal(t, m.now, reading.MapSeenAt)
		}

		assert.Equal(t, []float64{0}, m.maps.readAt)
		assert.Len(t, m.maps.printAt, 120)

		reading = m.look(t, 0.5)

		assert.Equal(t, []float64{0, 60}, m.maps.readAt)
		assert.Equal(t, "Henesys Hunting Ground I", reading.Map)
		assert.Empty(t, reading.PartErrs)
	})

	t.Run("another map while the read rests", func(t *testing.T) {
		// The rest is for a name that was asked for and failed. The print
		// of the box is kept all the same, so a change of map right after
		// is noticed, and the new name is read as any changed name is.
		m := newScreenMapTest(t)
		m.maps.err = &valobj.ErrTextFailed{}

		reading := m.look(t, 0)

		require.Len(t, reading.PartErrs, 1)

		m.maps.err, m.maps.print, m.maps.text = nil, screenMapTestPrint(2), "Ellinia"

		reading = m.look(t, 0.5)

		assert.Empty(t, reading.Map)
		assert.Equal(t, []float64{0}, m.maps.readAt)
		assert.Equal(t, []float64{0.5}, m.maps.changedAt, "held against the print of the look whose read failed")

		m.look(t, 0.5)
		reading = m.look(t, 0.5)

		assert.Equal(t, []float64{0, 1.5}, m.maps.findAt)
		assert.Equal(t, []float64{0, 1.5}, m.maps.readAt)
		assert.Equal(t, "Ellinia", reading.Map)
		assert.Empty(t, reading.PartErrs)
	})

	t.Run("the map name, while the recognizer rests", func(t *testing.T) {
		m := newScreenMapTest(t)
		m.maps.err = &valobj.ErrTextPaused{Until: m.when(20)}

		reading := m.look(t, 0)

		assert.Empty(t, reading.PartErrs, "it was said when it failed")
		assert.Empty(t, reading.Map)
		assert.Equal(t, valobj.LookOK, reading.ExpStatus)

		for range 39 { // 0.5 to 19.5
			reading = m.look(t, 0.5)

			assert.Empty(t, reading.PartErrs)
			assert.Empty(t, reading.Map)
		}

		assert.Equal(t, []float64{0}, m.maps.readAt, "not after the five seconds of a name that did not read")

		// Its rest is over at 20; it is still resting, until 26 now.
		m.maps.err = &valobj.ErrTextPaused{Until: m.when(26)}

		for range 12 { // 20 to 25.5
			reading = m.look(t, 0.5)

			assert.Empty(t, reading.PartErrs)
		}

		assert.Equal(t, []float64{0, 20}, m.maps.readAt)

		m.maps.err = nil
		reading = m.look(t, 0.5)

		assert.Equal(t, []float64{0, 20, 26}, m.maps.readAt)
		assert.Equal(t, "Henesys Hunting Ground I", reading.Map)
	})

	t.Run("the class", func(t *testing.T) {
		m := newScreenMapTest(t)
		cause := &valobj.ErrTextFailed{Err: &valobj.ErrUnsupported{Feature: "text recognition"}}
		m.jobs.err = cause

		reading := m.look(t, 0)

		require.Len(t, reading.PartErrs, 1)

		var failed *valobj.ErrPartFailed

		require.ErrorAs(t, reading.PartErrs[0], &failed)
		assert.Equal(t, PartJob, failed.Part)
		assert.Same(t, cause, failed.Err)
		assert.Empty(t, failed.Stack)

		var unsupported *valobj.ErrUnsupported

		assert.ErrorAs(t, reading.PartErrs[0], &unsupported, "the cause is kept all the way down")

		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Equal(t, "Henesys Hunting Ground I", reading.Map, "the map name is read all the same")
		assert.Empty(t, reading.Job)

		m.jobs.err = nil

		for range 119 { // 0.5 to 59.5
			reading = m.look(t, 0.5)

			assert.Empty(t, reading.PartErrs, "at %v", m.at)
			assert.Empty(t, reading.Job)
		}

		assert.Equal(t, []float64{0}, m.jobs.readAt, "not after the ten seconds of a class that did not read")

		reading = m.look(t, 0.5)

		assert.Equal(t, []float64{0, 60}, m.jobs.readAt)
		assert.Equal(t, "Cleric", reading.Job)
	})

	t.Run("the class, while the recognizer rests", func(t *testing.T) {
		m := newScreenMapTest(t)

		// Until later than the ten seconds of a class that did not read.
		m.jobs.err = &valobj.ErrTextPaused{Until: m.when(20)}

		for i := range 40 { // 0 to 19.5
			step := 0.5
			if i == 0 {
				step = 0
			}

			reading := m.look(t, step)

			assert.Empty(t, reading.PartErrs)
			assert.Empty(t, reading.Job)
		}

		assert.Equal(t, []float64{0}, m.jobs.readAt)

		// And until sooner than them.
		m.jobs.err = &valobj.ErrTextPaused{Until: m.when(24)}

		for range 8 { // 20 to 23.5
			m.look(t, 0.5)
		}

		assert.Equal(t, []float64{0, 20}, m.jobs.readAt)

		m.jobs.err = nil
		reading := m.look(t, 0.5)

		assert.Equal(t, []float64{0, 20, 24}, m.jobs.readAt)
		assert.Equal(t, "Cleric", reading.Job)
		assert.Empty(t, reading.PartErrs)
	})

	t.Run("both at one look", func(t *testing.T) {
		m := newScreenMapTest(t)
		m.maps.err = &valobj.ErrTextFailed{}
		m.jobs.err = &valobj.ErrTextPaused{Until: m.when(30)}

		reading := m.look(t, 0)

		require.Len(t, reading.PartErrs, 1, "the first that asked says it; the second found the recognizer resting")

		var failed *valobj.ErrPartFailed

		require.ErrorAs(t, reading.PartErrs[0], &failed)
		assert.Equal(t, PartMap, failed.Part)
		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	})
}

// Each part runs under its own recover: a panic in the reader is named in
// the Reading once, the part rests for Rules.Screen.PartPauseSeconds
// without being run at all, and the EXP reading of that look is untouched.
func TestScreenMapAndJobRestAfterAPanic(t *testing.T) {
	t.Run("reading the map name", func(t *testing.T) {
		m := newScreenMapTest(t)

		whole := m.look(t, 0)

		require.Equal(t, valobj.LookOK, whole.ExpStatus)
		require.Equal(t, []float64{0}, m.maps.readAt)

		// Another map, and the read of its name breaks.
		m.maps.print = screenMapTestPrint(2)
		m.maps.panicRead = "the map reader broke"

		m.look(t, 0.5)
		m.look(t, 0.5)

		reading := m.look(t, 0.5) // 1.5: the box is found again, the read panics

		require.Len(t, reading.PartErrs, 1)

		var failed *valobj.ErrPartFailed

		require.ErrorAs(t, reading.PartErrs[0], &failed)
		assert.Equal(t, PartMap, failed.Part)
		assert.Equal(t, "the map reader broke", failed.Detail)
		assert.NoError(t, failed.Err)
		assert.Contains(t, failed.Stack, "fakeMapName")
		assert.Equal(t, []float64{0, 1.5}, m.maps.readAt)

		// The EXP reading is the one of a look where nothing broke.
		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.NoError(t, reading.ExpErr)
		assert.Equal(t, whole.Exp, reading.Exp)
		assert.Equal(t, whole.Layout, reading.Layout)
		assert.NotNil(t, reading.View)
		assert.Empty(t, reading.Map)
		assert.Equal(t, "Cleric", reading.Job)
		assert.True(t, reading.MapSeenAt.IsZero(), "a part that broke says nothing about the box: the session must not take the name for hidden")

		// It rests for a minute: not run at all, and nothing more said.
		prints, finds := len(m.maps.printAt), len(m.maps.findAt)
		m.maps.panicRead, m.maps.text = nil, "Ellinia"

		for range 119 { // 2 to 61
			reading = m.look(t, 0.5)

			assert.Empty(t, reading.PartErrs, "at %v", m.at)
			assert.Empty(t, reading.Map, "at %v", m.at)
			assert.Equal(t, valobj.LookOK, reading.ExpStatus)
			assert.True(t, reading.MapSeenAt.IsZero(), "at %v: resting, not blind", m.at)
		}

		assert.Equal(t, []float64{0, 1.5}, m.maps.readAt)
		assert.Len(t, m.maps.printAt, prints)
		assert.Len(t, m.maps.findAt, finds)

		// Then it carries on where it was: the name is still to be read.
		reading = m.look(t, 0.5)

		assert.Equal(t, []float64{0, 1.5, 61.5}, m.maps.readAt)
		assert.Equal(t, "Ellinia", reading.Map)
		assert.Empty(t, reading.PartErrs)
	})

	t.Run("searching for the box, with an error", func(t *testing.T) {
		m := newScreenMapTest(t)
		cause := &valobj.ErrUnclear{Part: PartMap}
		m.maps.panicFind = cause

		reading := m.look(t, 0)

		require.Len(t, reading.PartErrs, 1)

		var failed *valobj.ErrPartFailed

		require.ErrorAs(t, reading.PartErrs[0], &failed)
		assert.Equal(t, PartMap, failed.Part)
		assert.Same(t, cause, failed.Err, "a panic with an error wraps it")
		assert.NotEmpty(t, failed.Stack)
		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Equal(t, "Cleric", reading.Job, "the class is read all the same")

		m.maps.panicFind = nil

		for range 39 { // 1.5 to 58.5
			reading = m.look(t, 1.5)

			assert.Empty(t, reading.PartErrs)
			assert.Empty(t, reading.Map)
		}

		assert.Equal(t, []float64{0}, m.maps.findAt)
		assert.Empty(t, m.maps.printAt)

		reading = m.look(t, 1.5)

		assert.Equal(t, []float64{0, 60}, m.maps.findAt)
		assert.Equal(t, []float64{60}, m.maps.readAt)
		assert.Equal(t, "Henesys Hunting Ground I", reading.Map)
	})

	t.Run("taking the print", func(t *testing.T) {
		m := newScreenMapTest(t)
		m.maps.panicPrint = "the print broke"

		reading := m.look(t, 0)

		require.Len(t, reading.PartErrs, 1)

		var failed *valobj.ErrPartFailed

		require.ErrorAs(t, reading.PartErrs[0], &failed)
		assert.Equal(t, PartMap, failed.Part)
		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.True(t, reading.MapSeenAt.IsZero(), "no print was taken: the box was not seen")
		assert.Empty(t, m.maps.readAt)

		m.maps.panicPrint = nil

		for range 39 {
			reading = m.look(t, 1.5)
			assert.Empty(t, reading.PartErrs)
		}

		assert.Equal(t, []float64{0}, m.maps.printAt)

		reading = m.look(t, 1.5)

		assert.Equal(t, []float64{0, 60}, m.maps.printAt)
		assert.Equal(t, []float64{60}, m.maps.readAt)
		assert.Equal(t, "Henesys Hunting Ground I", reading.Map)
	})

	t.Run("reading the class", func(t *testing.T) {
		m := newScreenMapTest(t)

		whole := m.look(t, 0)

		require.Equal(t, "Cleric", whole.Job)

		for range 119 { // 0.5 to 59.5
			m.look(t, 0.5)
		}

		m.jobs.panicRead = "the class reader broke"

		reading := m.look(t, 0.5) // 60: the class is due

		require.Len(t, reading.PartErrs, 1)

		var failed *valobj.ErrPartFailed

		require.ErrorAs(t, reading.PartErrs[0], &failed)
		assert.Equal(t, PartJob, failed.Part)
		assert.Equal(t, "the class reader broke", failed.Detail)
		assert.Contains(t, failed.Stack, "fakeJobName")
		assert.Equal(t, []float64{0, 60}, m.jobs.readAt)

		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Equal(t, whole.Exp, reading.Exp)
		assert.Equal(t, whole.Layout, reading.Layout)
		assert.Equal(t, "Cleric", reading.Job, "the class known stays")
		assert.Empty(t, reading.MapNote)
		assert.Equal(t, m.now, reading.MapSeenAt, "the map part ran")

		// It rests for a minute at least: the reader is not called, and
		// nothing more is said.
		m.jobs.panicRead, m.jobs.text = nil, "Priest"

		for range 119 { // 60.5 to 119.5
			reading = m.look(t, 0.5)

			assert.Empty(t, reading.PartErrs, "at %v", m.at)
			assert.Equal(t, "Cleric", reading.Job, "at %v", m.at)
		}

		assert.Equal(t, []float64{0, 60}, m.jobs.readAt)

		// Then it is read again: at the first try that is due once the
		// rest is over. The tries come every Rules.Screen.JobRetrySeconds
		// (at 60, 70, ... 110, 120), so no later than that after it.
		retry := DefaultRules().Screen.JobRetrySeconds

		for range int(2*retry) + 1 { // 120 to 130
			reading = m.look(t, 0.5)
		}

		require.Len(t, m.jobs.readAt, 3)
		assert.GreaterOrEqual(t, m.jobs.readAt[2], 120.0)
		assert.LessOrEqual(t, m.jobs.readAt[2], 120.0+retry)
		assert.Equal(t, "Priest", reading.Job)
		assert.Empty(t, reading.PartErrs)
	})

	t.Run("both, and the EXP line stands", func(t *testing.T) {
		m := newScreenMapTest(t)
		m.maps.panicRead, m.jobs.panicRead = "the map reader broke", "the class reader broke"

		reading := m.look(t, 0)

		require.Len(t, reading.PartErrs, 2)

		var first, second *valobj.ErrPartFailed

		require.ErrorAs(t, reading.PartErrs[0], &first)
		require.ErrorAs(t, reading.PartErrs[1], &second)
		assert.Equal(t, PartMap, first.Part)
		assert.Equal(t, PartJob, second.Part)

		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Equal(t, int64(68601), reading.Exp.Exp)
		assert.InDelta(t, 71.68, reading.Exp.Percent, 1e-9)
		assert.NotNil(t, reading.View)

		// The spot of the line is kept: the next look reads it there.
		reading = m.look(t, 1.5)

		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Equal(t, []valobj.Rect{m.screen.box}, m.reader.finds)
		assert.Empty(t, reading.PartErrs)
	})
}
