package overlay

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// look is one step of a sequence: the dock seen ms milliseconds in, and
// what the machine is to say.
type look struct {
	ms   int
	dock *valobj.Dock
	want dockStep
}

// replay steps a fresh machine through looks, as the poller's ticks would.
func replay(t *testing.T, looks []look) {
	t.Helper()

	d := newDocker(settleFor)
	start := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

	for i := range looks {
		got := d.Step(start.Add(time.Duration(looks[i].ms)*time.Millisecond), looks[i].dock)
		assert.Equal(t, looks[i].want, got, "look %d at %d ms", i, looks[i].ms)
	}
}

// moved is dock with its window moved by dx.
func moved(dock valobj.Dock, dx float64) *valobj.Dock {
	dock.Window.X += dx
	dock.Client.X += dx
	dock.Anchor.X += dx
	dock.Lift.X += dx

	return &dock
}

// A still game: hidden until it has kept still for the settle, then placed
// and shown once, and nothing after.
func TestDockerStill(t *testing.T) {
	game := someDock(283, 768)

	replay(t, []look{
		{0, &game, dockStep{}},
		{100, &game, dockStep{}},
		{200, &game, dockStep{}},
		{300, &game, dockStep{Place: true, Show: true}},
		{400, &game, dockStep{}},
		{500, &game, dockStep{}},
	})
}

// A game being dragged: hidden at the first move, kept hidden while it
// moves, and back within a tick of keeping still for the settle.
func TestDockerMoving(t *testing.T) {
	game := someDock(283, 768)

	replay(t, []look{
		{0, &game, dockStep{}},
		{300, &game, dockStep{Place: true, Show: true}},
		{400, moved(game, 10), dockStep{Hide: true}},
		{500, moved(game, 20), dockStep{}},
		{600, moved(game, 30), dockStep{}},
		{700, moved(game, 30), dockStep{}},
		{800, moved(game, 30), dockStep{}},
		{900, moved(game, 30), dockStep{Place: true, Show: true}},
		{1000, moved(game, 30), dockStep{}},
	})
}

// The settle ends at the first tick 300 ms after the last move, however
// the ticks fall: never more than a tick late.
func TestDockerSettlesWithinATick(t *testing.T) {
	game := someDock(283, 768)

	offsets := []int{0, 1, 37, 99}

	for i := range offsets {
		offset := offsets[i]
		d := newDocker(settleFor)
		start := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
		d.Step(start, &game)

		shown := -1

		for ms := offset; ms <= 1000; ms += 100 {
			if d.Step(start.Add(time.Duration(ms)*time.Millisecond), &game).Show {
				shown = ms

				break
			}
		}

		require.NotEqual(t, -1, shown, "offset %d", offset)
		assert.GreaterOrEqual(t, shown, 300, "offset %d", offset)
		assert.Less(t, shown, 300+int(dockEvery/time.Millisecond), "offset %d", offset)
		assert.False(t, d.Settling(), "offset %d", offset)
	}
}

// Where to dock changes while the window keeps still (the UI scale measured
// anew, a band found): placed again at once, never hidden.
func TestDockerGeometryOnly(t *testing.T) {
	game := someDock(283, 768)

	rescaled := game
	rescaled.Scale, rescaled.Strip, rescaled.Lift.Y = 1.2, 203, game.Lift.Y-30

	replay(t, []look{
		{0, &game, dockStep{}},
		{300, &game, dockStep{Place: true, Show: true}},
		{400, &rescaled, dockStep{Place: true}},
		{500, &rescaled, dockStep{}},
	})

	// While still settling, a geometry change waits for the settle.
	replay(t, []look{
		{0, &game, dockStep{}},
		{100, &rescaled, dockStep{}},
		{300, &rescaled, dockStep{Place: true, Show: true}},
	})
}

// A game minimised or on another Space: hidden now; back on screen, it
// settles first.
func TestDockerOffScreen(t *testing.T) {
	game := someDock(283, 768)
	away := game
	away.OnScreen = false

	replay(t, []look{
		{0, &game, dockStep{}},
		{300, &game, dockStep{Place: true, Show: true}},
		{400, &away, dockStep{Hide: true}},
		{500, &away, dockStep{}},
		{900, &away, dockStep{}},
		{1000, &game, dockStep{}},
		{1200, &game, dockStep{}},
		{1300, &game, dockStep{Place: true, Show: true}},
	})

	// Off screen from the start: never shown until it is back.
	replay(t, []look{
		{0, &away, dockStep{}},
		{400, &away, dockStep{}},
		{500, &game, dockStep{}},
		{800, &game, dockStep{Place: true, Show: true}},
	})
}

// No game: the pill, shown after the same settle; the game closing turns
// the card into the pill, the pill hidden until placed; and back.
func TestDockerMissingAndPill(t *testing.T) {
	game := someDock(283, 768)
	gone := &valobj.Dock{}
	pill := dockStep{Pill: true}

	replay(t, []look{
		{0, nil, pill},
		{100, gone, pill},
		{300, gone, dockStep{Pill: true, Place: true, Show: true}},
		{400, gone, pill},
		// The game opens: hidden, then the card once it keeps still.
		{500, &game, dockStep{Hide: true}},
		{600, &game, dockStep{}},
		{800, &game, dockStep{Place: true, Show: true}},
		// It closes: the pill, hidden until it is placed.
		{900, gone, dockStep{Pill: true, Hide: true}},
		{1000, gone, pill},
		{1200, gone, dockStep{Pill: true, Place: true, Show: true}},
	})

	// A dock that says found but not where is the pill too, and a game
	// whose Found goes away with nothing else known is the same.
	replay(t, []look{
		{0, &valobj.Dock{Found: false, OnScreen: true, Layer: 3}, pill},
	})
}

// The card's corner and size on a lifted dock: cardRegular wide at the Size
// setting, on the interface's top line, 2 points above it.
func TestDockCardLifted(t *testing.T) {
	dock := someDock(40, 600)
	require.True(t, dock.Lifted)

	scales := []int{60, 100, 200}

	for i := range scales {
		card := dockCard(&dock, scales[i])
		k := sizeOf(scales[i])

		assert.InDelta(t, k, card.K, 1e-9)
		assert.InDelta(t, cardRegular, card.W, 1e-9)
		assert.InDelta(t, dock.Lift.X-dockSide*k, card.Corner.X, 1e-9)
		assert.InDelta(t, dock.Lift.Y-liftGap, card.Corner.Y, 1e-9)
		assert.InDelta(t, (card.Corner.Y-dock.Client.Y)/k, card.MaxH, 1e-9)
	}

	// No dock: the regular card at the Size, docked nowhere.
	none := dockCard(nil, 125)
	assert.Equal(t, cardDock{K: 1.25, W: cardRegular}, none)
	assert.Equal(t, none, dockCard(&valobj.Dock{}, 125))

	_, ok := panelCorner(nil, 100)
	assert.False(t, ok)
}

// topLeft keeps a window inside the client: a window too tall slides down,
// one too wide is kept off the left edge, and an empty client keeps
// nothing.
func TestTopLeft(t *testing.T) {
	client := valobj.RectF{X: 100, Y: 128, W: 1366, H: 768}
	corner := valobj.PointF{X: 1456, Y: 724}

	assert.Equal(t, valobj.PointF{X: 1096, Y: 424}, topLeft(corner, 360, 300, client))
	assert.Equal(t, valobj.PointF{X: 1096, Y: 128}, topLeft(corner, 360, 900, client))
	assert.Equal(t, valobj.PointF{X: 100, Y: 424}, topLeft(corner, 2000, 300, client))
	assert.Equal(t, valobj.PointF{X: 1096, Y: -176}, topLeft(corner, 360, 900, valobj.RectF{}))
}

// Every panel stands on the interface's top line, bottom-right 10 in from
// the client's right edge and 2 above the line, and never reaches over the
// top of the client, on games 768, 720 and 600 points high, lifted or not,
// at every Size.
func TestPanelsLiftedOnEveryGame(t *testing.T) {
	fonts := testFonts(t)
	views := []View{ViewSettings, ViewCapture, ViewPick, ViewLog, ViewPrices, ViewHotkeys}
	heights := []float64{768, 720, 600}
	strips := []float64{40, 283}
	scales := []int{60, 100, 200}

	for i := range views {
		for j := range heights {
			for s := range strips {
				for k := range scales {
					dock := someDock(strips[s], heights[j])
					st := state{view: views[i], card: NewCard(hunting()), settings: entity.DefaultSettings(), dock: dock}
					st.settings.UIScale = scales[k]
					st.log = logOf(someEntries(40), nil)
					st.windows = someWindows(14)
					st.prices = somePrices(20)
					st.capture = someCapture(546, 307, true)

					scene := Layout(fonts, kit.DefaultTheme(), &st)
					corner, ok := panelCorner(&dock, scales[k])
					require.True(t, ok)

					at := topLeft(corner, scene.W, scene.H, dock.Client)
					name := strconv.Itoa(int(views[i])) + "/" + strconv.Itoa(int(heights[j])) + "/" + strconv.Itoa(int(strips[s])) + "/" + strconv.Itoa(scales[k])

					assert.GreaterOrEqual(t, at.Y, dock.Client.Y, name)
					assert.InDelta(t, dock.Lift.X-dockSide*sizeOf(scales[k]), corner.X, 1e-9, name)
					assert.InDelta(t, dock.Lift.Y-liftGap, corner.Y, 1e-9, name)

					if scene.H <= corner.Y-dock.Client.Y {
						assert.InDelta(t, corner.Y, at.Y+scene.H, 1e-9, "%s: bottom on the line when there is room", name)
					}

					if scene.W <= corner.X-dock.Client.X {
						assert.InDelta(t, corner.X, at.X+scene.W, 1e-9, "%s: right-aligned when there is room", name)
					}
				}
			}
		}
	}
}

func TestWidthClasses(t *testing.T) {
	assert.Equal(t, classNarrow, classOf(92))
	assert.Equal(t, classNarrow, classOf(169.9))
	assert.Equal(t, classRegular, classOf(170))
	assert.Equal(t, classRegular, classOf(263))
	assert.Equal(t, classRegular, classOf(352))
	assert.Equal(t, classWide, classOf(400))
	assert.Equal(t, classWide, classOf(540))
}
