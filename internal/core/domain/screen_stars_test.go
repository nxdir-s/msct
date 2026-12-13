package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// fakeStars is a ports.StarReader that answers what it is told and notes
// when it was asked and with which box.
type fakeStars struct {
	now   *float64
	look  valobj.StarLook
	boxes []valobj.MesosSpot
	at    []float64
	// panicRead, when set, is what Read panics with.
	panicRead any
}

func (f *fakeStars) Read(_ *valobj.Frame, box valobj.MesosSpot, _ bool) valobj.StarLook {
	f.boxes = append(f.boxes, box)
	f.at = append(f.at, *f.now)

	if f.panicRead != nil {
		panic(f.panicRead)
	}

	return f.look
}

// starsUnderTest is a Screen with fake mesos and stars readers.
type starsUnderTest struct {
	*mesosUnderTest

	stars *fakeStars
}

func newStarsUnderTest(t testing.TB) *starsUnderTest {
	t.Helper()

	m := newMesosUnderTest(t, pctFrame(t))
	stars := &fakeStars{now: &m.at, look: valobj.StarLook{Status: valobj.LookOK, Total: 7342}}
	m.screen = NewScreen(DefaultRules(), m.window, m.reader, testLevels(), WithMesos(m.mesos), WithStars(stars))

	return &starsUnderTest{mesosUnderTest: m, stars: stars}
}

func TestScreenReadsTheStarsBesideTheInventoryBox(t *testing.T) {
	m := newStarsUnderTest(t)

	// No box: no stars.
	reading := m.look(t, 0)
	assert.Equal(t, valobj.LookNone, reading.Stars.Status)
	assert.Empty(t, m.stars.at)

	// The inventory's box is read at every look from now on: the stars
	// are read with it, at most every StarsSeconds (1).
	m.mesos.look = seen(281653)

	for range 8 {
		reading = m.look(t, 0.5)
		if reading.Stars.Status != valobj.LookNone {
			assert.Equal(t, 7342, reading.Stars.Total)
		}
	}

	require.NotEmpty(t, m.stars.at)

	for i := 1; i < len(m.stars.at); i++ {
		assert.GreaterOrEqual(t, m.stars.at[i]-m.stars.at[i-1], 1.0)
	}

	for i := range m.stars.boxes {
		assert.Equal(t, seen(281653).Spot, m.stars.boxes[i])
	}
}

func TestScreenReadsNoStarsBesideTheShopBox(t *testing.T) {
	m := newStarsUnderTest(t)

	shop := seen(281653)
	shop.Spot.LineWidth = shopLineWidth
	m.mesos.look = shop

	for range 6 {
		m.look(t, 1)
	}

	assert.Empty(t, m.stars.at)
}

func TestScreenReadsNoStarsWithAMoneyWindowOpen(t *testing.T) {
	m := newStarsUnderTest(t)

	m.mesos.look = seen(281653)
	m.mesos.window = valobj.MoneyShop

	for range 6 {
		reading := m.look(t, 1)
		assert.Equal(t, valobj.LookNone, reading.Stars.Status)
	}

	assert.Empty(t, m.stars.at)
}

func TestScreenRestsAStarsPartThatBreaks(t *testing.T) {
	m := newStarsUnderTest(t)

	m.mesos.look = seen(281653)
	m.stars.panicRead = "the stars reader broke"

	reading := m.look(t, 0)
	assert.Equal(t, valobj.LookNone, reading.Stars.Status)
	require.Len(t, reading.PartErrs, 1)
	var failed *valobj.ErrPartFailed
	require.ErrorAs(t, reading.PartErrs[0], &failed)
	assert.Equal(t, PartStars, failed.Part)

	// The other parts carry on.
	assert.Equal(t, valobj.LookOK, reading.Mesos.Status)
}

func TestScreenForgetsWhenTheStarsAreDue(t *testing.T) {
	m := newStarsUnderTest(t)

	m.mesos.look = seen(281653)
	m.look(t, 0)
	require.Len(t, m.stars.at, 1)

	// Forget brings the next read forward with the mesos box's.
	m.screen.Forget()
	m.look(t, 0.1)
	assert.Len(t, m.stars.at, 2)
}
