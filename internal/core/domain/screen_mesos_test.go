package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// mesosCall is one call of fakeMesos.Read: when, on which part of the
// frame (empty: all of it), at which scales and with which spot.
type mesosCall struct {
	at     float64
	area   valobj.Rect
	scales []float64
	last   *valobj.MesosSpot
}

// fakeMesos is a ports.MesosReader that answers what it is told and notes
// when it was asked.
type fakeMesos struct {
	// now is the seconds since the first look, set by the test.
	now float64

	// look is what Read answers and window what Window answers.
	look   valobj.MesosLook
	window valobj.MoneyWindow
	// panicRead, when set, is what Read panics with.
	panicRead any

	reads   []mesosCall
	windows []float64
}

func (f *fakeMesos) Read(_ *valobj.Frame, area valobj.Rect, scales []float64, last *valobj.MesosSpot, _ bool) valobj.MesosLook {
	call := mesosCall{at: f.now, area: area, scales: append([]float64(nil), scales...)}

	if last != nil {
		spot := *last
		call.last = &spot
	}

	f.reads = append(f.reads, call)

	if f.panicRead != nil {
		panic(f.panicRead)
	}

	return f.look
}

func (f *fakeMesos) Window(*valobj.Frame) valobj.MoneyWindow {
	f.windows = append(f.windows, f.now)

	return f.window
}

// scans is when the whole frame was read, and crops when a part of it was.
func (f *fakeMesos) scans() []float64 {
	var out []float64

	for i := range f.reads {
		if f.reads[i].area.Empty() {
			out = append(out, f.reads[i].at)
		}
	}

	return out
}

func (f *fakeMesos) crops() []float64 {
	var out []float64

	for i := range f.reads {
		if !f.reads[i].area.Empty() {
			out = append(out, f.reads[i].at)
		}
	}

	return out
}

// mesosUnderTest is a Screen with a fake mesos reader beside its real EXP
// reader.
type mesosUnderTest struct {
	*screenUnderTest

	mesos *fakeMesos
	at    float64
}

func newMesosUnderTest(t testing.TB, frame *valobj.Frame) *mesosUnderTest {
	t.Helper()

	window := &fakeGameWindow{frame: frame}
	reader := &spyReader{inner: testReader(t)}
	mesos := &fakeMesos{look: valobj.MesosLook{Status: valobj.LookNotFound}}

	return &mesosUnderTest{
		screenUnderTest: &screenUnderTest{
			screen: NewScreen(DefaultRules(), window, reader, testLevels(), WithMesos(mesos)),
			window: window,
			reader: reader,
			now:    testTime(),
		},
		mesos: mesos,
	}
}

// look takes one look seconds after the last.
func (m *mesosUnderTest) look(t testing.TB, seconds float64) *valobj.Reading {
	t.Helper()

	m.at += seconds
	m.mesos.now = m.at

	return m.screenUnderTest.look(t, seconds)
}

// seen is a look that read value in the inventory's box at a 1x interface.
func seen(value int64) valobj.MesosLook {
	rect := valobj.Rect{X: 700, Y: 400, W: 143, H: 14}

	return valobj.MesosLook{
		Boxes:  []valobj.MesosBox{{Rect: rect, Value: value, Read: true}},
		Value:  value,
		Status: valobj.LookOK,
		Spot:   valobj.MesosSpot{Rect: rect, Scale: 1, LineWidth: 144, Corner: valobj.PointF{X: 834, Y: 403}, Comma: 4},
		Fit:    0.1,
		Lead:   0.4,
	}
}

// The cadence: while no box is known the whole frame is searched every two
// seconds; once one is, it is searched every four, and between two searches
// the box is read on the part of the frame round it, with the spot it was
// read at.
func TestScreenReadsTheMesosAtItsPace(t *testing.T) {
	m := newMesosUnderTest(t, pctFrame(t))

	// Half a second apart, for eight seconds: no box.
	for i := range 17 {
		step := 0.5
		if i == 0 {
			step = 0
		}

		reading := m.look(t, step)

		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Empty(t, reading.PartErrs)
		assert.Nil(t, reading.MesosView)
		assert.Equal(t, valobj.MoneyNone, reading.Window)

		if m.at == 0 || m.at == 2 || m.at == 4 || m.at == 6 || m.at == 8 {
			assert.Equal(t, valobj.LookNotFound, reading.Mesos.Status, "at %v", m.at)
		} else {
			assert.Equal(t, valobj.LookNone, reading.Mesos.Status, "at %v: a look that did not try", m.at)
		}
	}

	assert.Equal(t, []float64{0, 2, 4, 6, 8}, m.mesos.scans())
	assert.Equal(t, []float64{0, 2, 4, 6, 8}, m.mesos.windows, "the money windows are looked for with every search")
	assert.Empty(t, m.mesos.crops())

	// The whole frame is searched at the scale the frame's height says: a
	// 768 row frame is the interface at 1x.
	require.NotEmpty(t, m.mesos.reads[0].scales)
	assert.InDelta(t, 1.0, m.mesos.reads[0].scales[0], 1e-9)
	assert.Nil(t, m.mesos.reads[0].last)

	// The inventory opens. The search at 10 finds the box; from then on it
	// is searched every four seconds and read on its crop in between.
	m.mesos.look = seen(1234)
	m.mesos.reads, m.mesos.windows = nil, nil

	for range 20 {
		reading := m.look(t, 0.5)

		if m.at < 10 {
			assert.Equal(t, valobj.LookNone, reading.Mesos.Status)

			continue
		}

		require.Equal(t, valobj.LookOK, reading.Mesos.Status, "at %v", m.at)
		assert.Equal(t, int64(1234), reading.Mesos.Value)

		// The picture for "View capture": the crop, with the box marked.
		require.NotNil(t, reading.MesosView)
		assert.Equal(t, valobj.Rect{X: 672, Y: 386, W: 199, H: 42}, reading.MesosView.Origin)
		assert.Equal(t, 199, reading.MesosView.Image.Width)
		assert.Equal(t, 42, reading.MesosView.Image.Height)
		assert.Equal(t, []valobj.ViewBox{{Rect: valobj.Rect{X: 28, Y: 14, W: 143, H: 14}, Kind: "mesos"}}, reading.MesosView.Boxes)
	}

	// The search at 10 was due two seconds after the one at 8; the box it
	// found makes the next one due four seconds after the one at 12.
	assert.Equal(t, []float64{10, 12, 16}, m.mesos.scans())
	assert.Equal(t, []float64{10, 12, 16}, m.mesos.windows)
	assert.Equal(t, []float64{10.5, 11, 11.5, 12.5, 13, 13.5, 14, 14.5, 15, 15.5, 16.5, 17, 17.5, 18}, m.mesos.crops())

	// The crop is the box with twice its height either side and its height
	// above and below, read with the spot of the last read.
	crop := m.mesos.reads[1]
	assert.Equal(t, valobj.Rect{X: 672, Y: 386, W: 199, H: 42}, crop.area)
	require.NotNil(t, crop.last)
	assert.Equal(t, seen(1234).Spot, *crop.last)

	// A crop that does not read keeps the place: the number may be covered
	// for a moment.
	m.mesos.look = valobj.MesosLook{Status: valobj.LookUnclear}
	m.mesos.reads = nil

	reading := m.look(t, 0.5)
	assert.Equal(t, valobj.LookUnclear, reading.Mesos.Status)
	assert.NotNil(t, reading.MesosView)
	assert.Equal(t, []float64{18.5}, m.mesos.crops())

	// A search that does not read forgets it: nothing is read in between
	// any more. How long until the next search is settled before a search,
	// so the one after the search at 20 comes four seconds later, and from
	// then on every two.
	m.look(t, 1.5)
	m.mesos.reads = nil

	for range 12 {
		reading = m.look(t, 0.5)
		assert.Nil(t, reading.MesosView)
	}

	assert.Equal(t, []float64{24, 26}, m.mesos.scans())
	assert.Empty(t, m.mesos.crops())
}

// The scale the EXP digits give comes first, the others a frame that tall
// allows after it.
func TestScreenSearchesTheMesosAtTheScaleOfTheExpLineFirst(t *testing.T) {
	// A frame 1080 rows tall shows the interface at 1.41x, or at one of the
	// whole steps: here at 2x, as the EXP line's digits say.
	m := newMesosUnderTest(t, ownPixels(gameFrame(t, 1400, 1080, bar2x, 700, 1010)))

	// The first look reads the line; the mesos search of the same look
	// already knows its glyph height.
	reading := m.look(t, 0)
	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	require.NoError(t, reading.FrameErr)

	require.Len(t, m.mesos.reads, 1)
	scales := m.mesos.reads[0].scales
	require.GreaterOrEqual(t, len(scales), 2)
	assert.InDelta(t, 2.0, scales[0], 1e-9)
	assert.Contains(t, scales, 1080.0/768.0)

	for i := 1; i < len(scales); i++ {
		assert.Greater(t, mathAbs(scales[i]-scales[0]), 0.02, "no scale twice")
	}
}

// mathAbs is the size of v.
func mathAbs(v float64) float64 {
	if v < 0 {
		return -v
	}

	return v
}

// A shop or storage window is reported while it is open and for four
// seconds after (a grace: a window covered for a moment is still open),
// the frame is searched every second meanwhile, and a box found in such a
// window is dropped with it.
func TestScreenReportsAnOpenMoneyWindow(t *testing.T) {
	m := newMesosUnderTest(t, pctFrame(t))
	m.mesos.look = seen(500)

	reading := m.look(t, 0)
	assert.Equal(t, valobj.MoneyNone, reading.Window)
	assert.Equal(t, int64(500), reading.Mesos.Value)

	// The shop opens; the next search, at 2, sees it (the first search was
	// made without a box, so the second is due two seconds later).
	m.mesos.window = valobj.MoneyShop
	m.mesos.reads, m.mesos.windows = nil, nil

	for range 16 {
		reading = m.look(t, 0.5)

		if m.at < 2 {
			assert.Equal(t, valobj.MoneyNone, reading.Window, "at %v", m.at)
		} else {
			assert.Equal(t, valobj.MoneyShop, reading.Window, "at %v", m.at)
		}

		assert.Equal(t, valobj.LookOK, reading.Mesos.Status)
	}

	assert.Equal(t, []float64{2, 3, 4, 5, 6, 7, 8}, m.mesos.scans(), "every second while the window is open")
	assert.Equal(t, []float64{0.5, 1, 1.5, 2.5, 3.5, 4.5, 5.5, 6.5, 7.5}, m.mesos.crops())

	// It closes at 8.5. Until four seconds after it was last seen it
	// counts as open; then it is gone, and the box read in it with it.
	m.mesos.window = valobj.MoneyNone
	m.mesos.look = valobj.MesosLook{Status: valobj.LookNotFound}
	m.mesos.reads, m.mesos.windows = nil, nil

	for range 10 {
		reading = m.look(t, 0.5)

		if m.at <= 12 {
			assert.Equal(t, valobj.MoneyShop, reading.Window, "at %v", m.at)
		} else {
			assert.Equal(t, valobj.MoneyNone, reading.Window, "at %v", m.at)
		}
	}

	assert.Equal(t, []float64{9, 10, 11, 12, 13}, m.mesos.scans())
	assert.Equal(t, []float64{8.5}, m.mesos.crops(), "the search at 9 found no box: nothing to read in between after it")
}

// In a trade the other player's mesos stand beside the player's own, so
// nothing is read at all while one is open.
func TestScreenReadsNoMesosInATrade(t *testing.T) {
	m := newMesosUnderTest(t, pctFrame(t))
	m.mesos.look = seen(500)

	m.look(t, 0)
	m.look(t, 1)

	m.mesos.window = valobj.MoneyTrade
	m.mesos.reads, m.mesos.windows = nil, nil

	for range 8 {
		reading := m.look(t, 0.5)

		if m.at < 2 {
			assert.Equal(t, valobj.LookOK, reading.Mesos.Status)

			continue
		}

		assert.Equal(t, valobj.MoneyTrade, reading.Window)
		assert.Equal(t, valobj.LookNone, reading.Mesos.Status, "at %v", m.at)
		assert.Zero(t, reading.Mesos.Value)
		assert.Nil(t, reading.MesosView)
	}

	assert.Empty(t, m.mesos.scans(), "the trade was seen before the frame was read")
	assert.Equal(t, []float64{1.5}, m.mesos.crops())
	assert.Equal(t, []float64{2, 3, 4, 5}, m.mesos.windows, "every second while it is open")
}

// More than one box, or a box that does not read, is no answer, and no
// place to read between searches.
func TestScreenKeepsNoPlaceForMesosItCannotTell(t *testing.T) {
	m := newMesosUnderTest(t, pctFrame(t))
	m.mesos.look = valobj.MesosLook{
		Status: valobj.LookUnclear,
		Boxes: []valobj.MesosBox{
			{Rect: valobj.Rect{X: 700, Y: 400, W: 143, H: 14}, Value: 500, Read: true},
			{Rect: valobj.Rect{X: 300, Y: 200, W: 91, H: 14}, Value: 800, Read: true},
		},
	}

	for i := range 5 {
		step := 0.5
		if i == 0 {
			step = 0
		}

		reading := m.look(t, step)

		assert.Zero(t, reading.Mesos.Value)
		assert.Nil(t, reading.MesosView)

		if m.at == 0 || m.at == 2 {
			assert.Equal(t, valobj.LookUnclear, reading.Mesos.Status)
			assert.Len(t, reading.Mesos.Boxes, 2, "what was found is still told")
		} else {
			assert.Equal(t, valobj.LookNone, reading.Mesos.Status)
		}
	}

	assert.Equal(t, []float64{0, 2}, m.mesos.scans())
	assert.Empty(t, m.mesos.crops())
}

// The mesos part breaks alone: the look goes on with the rest, the part
// rests for a minute and starts from nothing afterwards.
func TestScreenRestsAMesosPartThatBreaks(t *testing.T) {
	m := newMesosUnderTest(t, pctFrame(t))
	m.mesos.look = seen(500)

	reading := m.look(t, 0)
	require.Equal(t, valobj.LookOK, reading.Mesos.Status)

	m.mesos.panicRead = "the mesos reader broke"
	m.mesos.reads = nil

	reading = m.look(t, 1.5)

	require.Len(t, reading.PartErrs, 1)

	var failed *valobj.ErrPartFailed

	require.ErrorAs(t, reading.PartErrs[0], &failed)
	assert.Equal(t, PartMesos, failed.Part)
	assert.Equal(t, "the mesos reader broke", failed.Detail)
	assert.NotEmpty(t, failed.Stack)

	// The rest of the look is whole, and the mesos say nothing.
	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.InDelta(t, 36.62, reading.Exp.Percent, 1e-9)
	assert.Equal(t, valobj.LookNone, reading.Mesos.Status)
	assert.Zero(t, reading.Mesos.Value)
	assert.Nil(t, reading.MesosView)
	assert.Equal(t, valobj.MoneyNone, reading.Window)

	// A minute of rest.
	m.mesos.panicRead = nil

	for range 39 {
		reading = m.look(t, 1.5)

		assert.Empty(t, reading.PartErrs)
		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Equal(t, valobj.LookNone, reading.Mesos.Status)
	}

	assert.Equal(t, []float64{1.5}, m.mesos.crops(), "the read that broke")
	assert.Empty(t, m.mesos.scans())

	// Then it starts over with a search of the whole frame.
	reading = m.look(t, 1.5)

	assert.Equal(t, []float64{61.5}, m.mesos.scans())
	assert.Equal(t, valobj.LookOK, reading.Mesos.Status)
	assert.Equal(t, int64(500), reading.Mesos.Value)
	assert.Empty(t, reading.PartErrs)
}

// A frame that is not the game's client area (its height gives no UI size
// the EXP line fits) is not searched for mesos: every scale would be wrong.
func TestScreenReadsNoMesosOnAFrameOfTheWrongSize(t *testing.T) {
	m := newMesosUnderTest(t, gameFrame(t, 1024, 768, "bar_1.2500_smooth_06.png", 500, 725))
	m.mesos.look = seen(500)
	m.mesos.window = valobj.MoneyShop

	for range 4 {
		reading := m.look(t, 1.5)

		require.Error(t, reading.FrameErr)
		assert.Equal(t, valobj.LookNone, reading.Mesos.Status)
		assert.Zero(t, reading.Mesos.Value)
		assert.Equal(t, valobj.MoneyNone, reading.Window)
		assert.Nil(t, reading.MesosView)
		assert.Empty(t, reading.PartErrs)
	}

	assert.Empty(t, m.mesos.reads)
	assert.Empty(t, m.mesos.windows)
}

// Forget (the window was lost, another character) drops the box too: the
// next look searches the whole frame.
func TestScreenForgetsTheMesosBox(t *testing.T) {
	m := newMesosUnderTest(t, pctFrame(t))
	m.mesos.look = seen(500)

	m.look(t, 0)
	m.look(t, 1)
	assert.Equal(t, []float64{1}, m.mesos.crops())

	m.screen.Forget()

	m.look(t, 1)
	assert.Equal(t, []float64{0, 2}, m.mesos.scans())
	assert.Equal(t, []float64{1}, m.mesos.crops())
}

// Without a mesos reader the look says nothing about mesos.
func TestScreenWithoutAMesosReader(t *testing.T) {
	s := newScreenUnderTest(t, pctFrame(t))

	reading := s.look(t, 0)

	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, valobj.LookNone, reading.Mesos.Status)
	assert.Nil(t, reading.MesosView)
	assert.Equal(t, valobj.MoneyNone, reading.Window)
}
