package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// partyCall is one call of fakeParty.Read.
type partyCall struct {
	at       float64
	hint     valobj.UIScale
	last     valobj.PartyLook
	filtered bool
}

// fakeParty is a ports.PartyReader that answers what it is told.
type fakeParty struct {
	now float64

	// look is what Read answers, filtered what it answers when asked the
	// filtered way (look when zero); colours is what ColourCount answers.
	look      valobj.PartyLook
	filtered  valobj.PartyLook
	colours   int
	panicRead any

	reads   []partyCall
	counted int
}

func (f *fakeParty) Read(_ *valobj.Frame, hint valobj.UIScale, last valobj.PartyLook, filtered bool) valobj.PartyLook {
	f.reads = append(f.reads, partyCall{at: f.now, hint: hint, last: last, filtered: filtered})

	if f.panicRead != nil {
		panic(f.panicRead)
	}

	if filtered && f.filtered.Status != valobj.LookNone {
		return f.filtered
	}

	return f.look
}

func (f *fakeParty) Weak(scale float64) bool {
	return scale >= 1.01 && scale < 1.35
}

func (f *fakeParty) ColourCount(*valobj.Frame, float64) int {
	f.counted++

	return f.colours
}

// times is when Read was asked the plain way.
func (f *fakeParty) times() []float64 {
	var out []float64

	for i := range f.reads {
		if !f.reads[i].filtered {
			out = append(out, f.reads[i].at)
		}
	}

	return out
}

// potionCall is one call of fakePotions.Read.
type potionCall struct {
	at   float64
	pic  valobj.PotionPicture
	hint valobj.PotionHint
}

// fakePotions is a ports.PotionReader that answers what it is told.
type fakePotions struct {
	now float64

	look      valobj.PotionLook
	grab      valobj.Rect
	panicRead any

	reads []potionCall
	grabs []valobj.BarLook
}

func (f *fakePotions) GrabBox(_, _ int, last valobj.BarLook) valobj.Rect {
	f.grabs = append(f.grabs, last)

	return f.grab
}

func (f *fakePotions) Read(pic valobj.PotionPicture, hint valobj.PotionHint, _ bool) valobj.PotionLook {
	f.reads = append(f.reads, potionCall{at: f.now, pic: pic, hint: hint})

	if f.panicRead != nil {
		panic(f.panicRead)
	}

	return f.look
}

func (f *fakePotions) BarFromLook(look valobj.PotionLook, _, _ int) (valobj.BarLook, bool) {
	if !look.Seen {
		return valobj.BarLook{}, false
	}

	return look.Bar, true
}

func (f *fakePotions) times() []float64 {
	out := make([]float64, len(f.reads))
	for i := range f.reads {
		out[i] = f.reads[i].at
	}

	return out
}

// partyUnderTest is a Screen with fake party, potion and mesos readers
// beside its real EXP reader.
type partyUnderTest struct {
	*screenUnderTest

	party   *fakeParty
	potions *fakePotions
	mesos   *fakeMesos
	at      float64
}

func newPartyUnderTest(t testing.TB, frame *valobj.Frame, opts ...ScreenOption) *partyUnderTest {
	t.Helper()

	window := &fakeGameWindow{frame: frame}
	reader := &spyReader{inner: testReader(t)}
	party := &fakeParty{look: valobj.PartyLook{Count: 1, Status: valobj.LookOK}}
	potions := &fakePotions{grab: valobj.Rect{X: 600, Y: 600, W: 424, H: 168}, look: valobj.PotionLook{Looked: true}}
	mesos := &fakeMesos{look: valobj.MesosLook{Status: valobj.LookNotFound}}

	opts = append([]ScreenOption{WithParty(party), WithPotions(potions), WithMesos(mesos)}, opts...)

	return &partyUnderTest{
		screenUnderTest: &screenUnderTest{
			screen: NewScreen(DefaultRules(), window, reader, testLevels(), opts...),
			window: window,
			reader: reader,
			now:    testTime(),
		},
		party:   party,
		potions: potions,
		mesos:   mesos,
	}
}

func (p *partyUnderTest) look(t testing.TB, seconds float64) *valobj.Reading {
	t.Helper()

	p.at += seconds
	p.party.now, p.potions.now, p.mesos.now = p.at, p.at, p.at

	return p.screenUnderTest.look(t, seconds)
}

// The party list is looked at with every scan of the whole frame for the
// mesos box: every two seconds while no box is known, every four while one
// is. The potion bar every three seconds, every nine after a look that saw
// none.
func TestScreenLooksAtThePartyAndThePotionsAtTheirPace(t *testing.T) {
	p := newPartyUnderTest(t, pctFrame(t))
	bar := valobj.BarLook{Layout: valobj.LayoutKeyboard, Mode: valobj.UIModeDefault, Scale: 1, Origin: valobj.Point{X: 800, Y: 700}}
	p.potions.look = valobj.PotionLook{Looked: true, Seen: true, Bar: bar}

	for i := range 17 {
		step := 0.5
		if i == 0 {
			step = 0
		}

		reading := p.look(t, step)
		require.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Empty(t, reading.PartErrs)

		if p.at == 0 || p.at == 2 || p.at == 4 || p.at == 6 || p.at == 8 {
			assert.Equal(t, valobj.PartyLook{Count: 1, Status: valobj.LookOK}, reading.Party, "at %v", p.at)
		} else {
			assert.Equal(t, valobj.LookNone, reading.Party.Status, "at %v: a look that did not look", p.at)
		}

		assert.Equal(t, p.at == 0 || p.at == 3 || p.at == 6, reading.Potions.Looked, "at %v", p.at)
	}

	assert.Equal(t, []float64{0, 2, 4, 6, 8}, p.party.times())
	assert.Equal(t, []float64{0, 3, 6}, p.potions.times())

	// The bar was read on its part of the frame, which is where the
	// picture's corner is; the next look starts from the bar.
	first := p.potions.reads[0]
	assert.Equal(t, valobj.Point{X: 600, Y: 600}, first.pic.At)
	assert.Equal(t, 424, first.pic.Frame.Width)
	assert.Equal(t, 168, first.pic.Frame.Height)
	assert.Equal(t, 1024, first.pic.Width)
	assert.Equal(t, 768, first.pic.Height)
	assert.Empty(t, first.hint.Last.Layout)
	assert.Zero(t, first.hint.Mode.Scale, "at 1x both UI sizes draw the same: no hint")
	assert.Equal(t, bar, p.potions.reads[1].hint.Last)
	assert.Equal(t, bar, p.potions.grabs[1])

	// No bar: the next look is nine seconds later.
	p.potions.look = valobj.PotionLook{Looked: true}
	p.potions.reads = nil

	for range 20 {
		p.look(t, 0.5)
	}

	assert.Equal(t, []float64{9, 18}, p.potions.times())
	assert.Empty(t, p.potions.reads[1].hint.Last.Layout, "nothing to start from")

	// A mesos box known: the party list every four seconds.
	p.mesos.look = seen(1234)
	p.party.reads = nil

	for range 20 {
		p.look(t, 0.5)
	}

	assert.Equal(t, []float64{20, 24, 28}, p.party.times())
}

// The count reader's runs go back to it with the next look, by slot, the
// ones that read only.
func TestScreenHandsThePotionCountsBack(t *testing.T) {
	p := newPartyUnderTest(t, pctFrame(t))
	ok := valobj.GlyphRun{Status: valobj.RunOK, Text: "12", Corner: valobj.PointF{X: 810, Y: 730}}
	p.potions.look = valobj.PotionLook{
		Looked: true, Seen: true, Bar: valobj.BarLook{Layout: valobj.LayoutKeyboard, Scale: 1},
		Slots: []valobj.SlotRead{
			{Index: 4, Item: "Red Potion", Kind: valobj.SlotConsumable, Count: 12, CountRead: true, Run: ok},
			{Index: 5, Item: "Blue Potion", Kind: valobj.SlotConsumable, Run: valobj.GlyphRun{Status: valobj.RunUnsure}},
		},
	}

	reading := p.look(t, 0)
	assert.Equal(t, p.potions.look, reading.Potions)

	p.look(t, 3)
	require.Len(t, p.potions.reads, 2)
	assert.Nil(t, p.potions.reads[0].hint.Runs)
	assert.Equal(t, map[int]valobj.GlyphRun{4: ok}, p.potions.reads[1].hint.Runs)
}

// While the game's filter is not known, a list the plain reading takes for
// none is looked for the filtered way too: found there, it is not "alone",
// and not read either.
func TestScreenDoesNotTakeAFilteredListForAlone(t *testing.T) {
	p := newPartyUnderTest(t, pctFrame(t))
	p.party.filtered = valobj.PartyLook{Count: 3, Status: valobj.LookOK, Scale: 1, Box: valobj.Rect{X: 10, Y: 100, W: 60, H: 90}}

	reading := p.look(t, 0)
	assert.Equal(t, valobj.PartyLook{Status: valobj.LookUnclear, Scale: 1, Box: valobj.Rect{X: 10, Y: 100, W: 60, H: 90}}, reading.Party)
	require.Len(t, p.party.reads, 2)
	assert.True(t, p.party.reads[1].filtered)
	assert.Equal(t, valobj.PartyLook{}, p.party.reads[1].last, "the second reading starts from nothing")

	// The look carries over to the next one.
	p.look(t, 2)
	assert.Equal(t, reading.Party, p.party.reads[2].last)

	// Alone the filtered way too: alone.
	p.party.filtered = valobj.PartyLook{Count: 1, Status: valobj.LookOK}
	reading = p.look(t, 2)
	assert.Equal(t, valobj.PartyLook{Count: 1, Status: valobj.LookOK}, reading.Party)

	// A party read the plain way is not read again.
	p.party.look = valobj.PartyLook{Count: 4, Status: valobj.LookOK}
	p.party.reads = nil
	reading = p.look(t, 2)
	assert.Equal(t, 4, reading.Party.Count)
	assert.Len(t, p.party.reads, 1)
}

// An unclear list at a UI scale too thin for the shape reader is counted by
// the bars' colours, never left without a size; at any other scale
// unclear stays unclear.
func TestScreenCountsAnUnclearListByItsColoursAtAWeakScale(t *testing.T) {
	p := newPartyUnderTest(t, pctFrame(t))
	p.party.look = valobj.PartyLook{Status: valobj.LookUnclear, Scale: 1.32, Box: valobj.Rect{X: 5, Y: 90, W: 80, H: 120}}
	p.party.colours = 3

	reading := p.look(t, 0)
	assert.Equal(t, valobj.PartyLook{Count: 3, Status: valobj.LookOK, Scale: 1.32, Box: valobj.Rect{X: 5, Y: 90, W: 80, H: 120}, Fallback: true}, reading.Party)

	p.party.colours = 0
	reading = p.look(t, 2)
	assert.Equal(t, 1, reading.Party.Count, "no column of bars: alone")
	assert.True(t, reading.Party.Fallback)

	p.party.look.Scale = 1.40625
	reading = p.look(t, 2)
	assert.Equal(t, valobj.LookUnclear, reading.Party.Status)
	assert.Equal(t, 2, p.party.counted, "the colours are counted only at a weak scale")
}

// A reader part that breaks rests for a minute; the rest of the look is
// whole.
func TestScreenRestsAPartyOrPotionPartThatBreaks(t *testing.T) {
	p := newPartyUnderTest(t, pctFrame(t))
	p.party.panicRead = "the party reader broke"
	p.potions.panicRead = "the potion reader broke"

	reading := p.look(t, 0)
	require.Len(t, reading.PartErrs, 2)

	parts := []string{}

	for i := range reading.PartErrs {
		var failed *valobj.ErrPartFailed

		require.ErrorAs(t, reading.PartErrs[i], &failed)
		parts = append(parts, failed.Part)
	}

	assert.Equal(t, []string{PartParty, PartPotion}, parts)
	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, valobj.LookNone, reading.Party.Status)
	assert.False(t, reading.Potions.Looked)

	p.party.panicRead, p.potions.panicRead = nil, nil
	p.party.reads, p.potions.reads = nil, nil

	for range 39 {
		reading = p.look(t, 1.5)
		assert.Empty(t, reading.PartErrs)
	}

	assert.Empty(t, p.party.reads, "resting")
	assert.Empty(t, p.potions.reads, "resting")

	reading = p.look(t, 1.5)
	assert.Equal(t, valobj.LookOK, reading.Party.Status)
	assert.True(t, reading.Potions.Looked)
}

// A frame that is not the game's client area is not read for the party or
// the potions, and nothing is read before the EXP line is.
func TestScreenReadsNoPartyOrPotionsOnAFrameOfTheWrongSize(t *testing.T) {
	p := newPartyUnderTest(t, gameFrame(t, 1024, 768, "bar_1.2500_smooth_06.png", 500, 725))

	for range 4 {
		reading := p.look(t, 3)
		require.Error(t, reading.FrameErr)
		assert.Equal(t, valobj.LookNone, reading.Party.Status)
		assert.False(t, reading.Potions.Looked)
	}

	assert.Empty(t, p.party.reads)
	assert.Empty(t, p.potions.reads)
}
