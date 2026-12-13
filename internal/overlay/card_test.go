package overlay

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// someDock is a game docked on as domain.Desktop measures it: a client
// area height points high whose interface is drawn at height/768 points a
// design pixel, wide enough to leave a strip strip points wide right of the
// interface, at (100, 128) on the main display. A strip under 80 points is
// lifted, as domain.LayoutRules.StripMin has it.
func someDock(strip, height float64) valobj.Dock {
	scale := height / 768
	client := valobj.RectF{X: 100, Y: 128, W: 2 * (strip + 400*scale), H: height}
	anchor := valobj.PointF{X: client.X + client.W, Y: client.Y + client.H}

	return valobj.Dock{
		Found:    true,
		OnScreen: true,
		Layer:    26,
		Window:   valobj.RectF{X: client.X, Y: client.Y - 28, W: client.W, H: client.H + 28},
		Client:   client,
		Scale:    scale,
		Anchor:   anchor,
		Strip:    strip,
		Lift:     valobj.PointF{X: anchor.X, Y: anchor.Y - 172.6*scale},
		Lifted:   strip < 80,
	}
}

// someDrawer is n of today's maps for the drawer, newest first, the
// second the map the card is on (hunting's), and a name longer than its
// column.
func someDrawer(n int) []drawerRow {
	rows := make([]drawerRow, n)

	for i := range rows {
		rows[i] = drawerRow{Map: "Map " + strconv.Itoa(i), Time: strconv.Itoa(5+i) + "m", Exp: "1.24M", Mesos: "412K"}
	}

	if n > 1 {
		rows[1].Map = "Mushroom Meadow II"
	}

	if n > 2 {
		rows[2].Map = "The Forest of Patience Step 4 And A Name That Goes On"
		rows[2].Exp, rows[2].Mesos = "≈987.65K", "?"
	}

	return rows
}

// cardScene lays the card out for snap on a dock at the Size scale, with
// st's settings changed by change.
func cardScene(t *testing.T, snap *valobj.Snapshot, dock valobj.Dock, scale int, change func(st *state)) *Scene {
	t.Helper()

	st := state{card: NewCard(snap), settings: entity.DefaultSettings(), dock: dock}
	st.settings.UIScale = scale
	st.levelField = kit.TextField{Max: levelDigits, Digits: true}

	if change != nil {
		change(&st)
	}

	return Layout(testFonts(t), kit.DefaultTheme(), &st)
}

func hasLabel(scene *Scene, text string) bool {
	for i := range scene.Labels {
		if scene.Labels[i].Text == text {
			return true
		}
	}

	return false
}

// The card at the board's widths, at every Size it is tried with: as wide
// as the strip less its margins, never wider than the strip; the class the
// width makes; and every widget apart and inside.
func TestCardAtEveryWidthAndSize(t *testing.T) {
	fonts := testFonts(t)
	strips := []float64{112, 283, 372, 560}
	widths := []float64{92, 263, 352, 540}
	scales := []int{60, 100, 200}

	for i := range strips {
		for j := range scales {
			name := strconv.Itoa(int(strips[i])) + "/" + strconv.Itoa(scales[j])

			t.Run(name, func(t *testing.T) {
				dock := someDock(strips[i], 768)
				card := dockCard(&dock, scales[j])
				scene := cardScene(t, hunting(), dock, scales[j], nil)
				checkScene(t, fonts, scene)

				// Laid out at K, as wide as the strip less 10 a side at K.
				assert.LessOrEqual(t, card.K, sizeOf(scales[j]))
				assert.InDelta(t, strips[i]-2*dockSide*card.K, scene.W, 0.01)
				assert.GreaterOrEqual(t, card.W, narrowMin)

				if scales[j] == 100 {
					assert.InDelta(t, widths[i], card.W, 0.01)
				}

				// Bottom-right corner 10 in and 6 up, at K.
				assert.InDelta(t, dock.Anchor.X-dockSide*card.K, card.Corner.X, 1e-9)
				assert.InDelta(t, dock.Anchor.Y-dockBottom*card.K, card.Corner.Y, 1e-9)

				ids := scene.IDs()
				narrow := classOf(card.W) == classNarrow

				if narrow {
					assert.ElementsMatch(t, []string{idMore}, ids)
					model := NewCard(hunting())
					assert.False(t, hasLabel(scene, model.Level+" · "+model.Percent), "no bottom line on a narrow card")
				} else {
					assert.ElementsMatch(t, []string{idStart, idReset, idSettings, idDrawer}, ids)
				}
			})
		}
	}

	// The strip a narrow card is too wide for at a big Size shrinks the
	// card, never below half.
	dock := someDock(112, 768)
	assert.InDelta(t, 1.0, dockCard(&dock, 200).K, 1e-9)
	assert.InDelta(t, 0.6, dockCard(&dock, 60).K, 1e-9)

	dock = someDock(80, 768)
	assert.InDelta(t, 80.0/112, dockCard(&dock, 100).K, 1e-9)
	assert.InDelta(t, narrowMin, dockCard(&dock, 100).W, 1e-9)
}

// The regular card as the board has it: the map with the dot and the three
// buttons, the rate with its unit and the time to the next level beside
// it, the bar, and the level, the mesos and the net on the bottom line.
func TestRegularCard(t *testing.T) {
	snap := hunting()
	snap.Mesos, snap.MesosKnown, snap.MesosStarted, snap.PotionsOn = 1, true, true, true
	snap.MesosPerHour, snap.MesosPerHourKnown = 412000, true
	snap.Net, snap.NetKnown = 1_234_000, true
	snap.NetPerHour, snap.NetPerHourKnown = 368000, true

	scene := cardScene(t, snap, someDock(283, 768), 100, func(st *state) { st.drawer = someDrawer(4) })
	card := NewCard(snap)
	th := kit.DefaultTheme()

	assert.Equal(t, 263.0, scene.W)
	assert.Subset(t, labelTexts(scene), []string{card.Map, card.RateShort, "EXP/h", card.ToLevel, card.ToLevelCaption,
		card.Level + " · " + card.Percent, card.Mesos + " mesos/h", "net " + card.Net})

	rate := labelWith(t, scene, card.RateShort)
	assert.Equal(t, th.Accent, rate.Color)
	assert.Equal(t, 20.0, rate.Font.Size)
	assert.Equal(t, kit.ExtraBold, rate.Font.Weight)

	// The unit and the time stand on the rate's baseline.
	unit := labelWith(t, scene, "EXP/h")
	eta := labelWith(t, scene, card.ToLevel)
	assert.Greater(t, unit.Rect.X, rate.Rect.Right())
	assert.Greater(t, eta.Rect.X, unit.Rect.Right())
	assert.Equal(t, th.Eta, eta.Color)
	assert.InDelta(t, scene.W-cardPadSide, labelWith(t, scene, card.ToLevelCaption).Rect.Right(), 0.01)

	assert.Equal(t, "+1.23M", card.Net, "a total, signed")
	assert.Equal(t, th.Good, labelWith(t, scene, "net "+card.Net).Color)
	assert.Equal(t, th.Text, labelWith(t, scene, card.Mesos+" mesos/h").Color)

	// The buttons are the small raised ones, play or pause, reset, gear.
	start := buttonByID(t, scene, idStart)
	assert.Equal(t, kit.Rect{X: scene.W - cardPadSide - 3*toolW - 2*toolGap, Y: tabH + cardPadTop, W: toolW, H: toolH}, start.Rect)
	assert.Equal(t, kit.IconPause, start.Icon)
	assert.Equal(t, kit.ButtonTool, start.Kind)
	assert.Equal(t, kit.IconGear, buttonByID(t, scene, idSettings).Icon)

	// The bar under the numbers, as full as the level is.
	require.Len(t, scene.Bars, 1)
	assert.InDelta(t, snap.Percent/100, scene.Bars[0].Fraction, 1e-9)
	assert.Equal(t, barH, scene.Bars[0].Rect.H)
	assert.Equal(t, th.Fill, scene.Bars[0].Color)

	// The tab over the card, and the card's own ground under it.
	tab := buttonByID(t, scene, idDrawer)
	assert.Equal(t, "Log · 4 maps", tab.Text)
	assert.Equal(t, kit.IconChevronUp, tab.Icon)
	assert.Equal(t, kit.Rect{X: tabInset, Y: 0, W: tab.Rect.W, H: tabH}, tab.Rect)

	ground := cardGround(t, scene)
	assert.Equal(t, kit.Rect{Y: tabH, W: scene.W, H: scene.H - tabH}, ground.Rect)
	assert.Equal(t, cardRadius, ground.Radius)
	assert.False(t, ground.SquareTop)

	// A loss is red, and the mesos not read ask for the inventory.
	snap.Net, snap.NetPerHour = -97240, -232000
	assert.Equal(t, th.Bad, labelWith(t, cardScene(t, snap, someDock(283, 768), 100, nil), "net -97.2K").Color)

	asked := cardScene(t, tracking(), someDock(283, 768), 100, nil)
	assert.Contains(t, labelTexts(asked), textInventoryShort)
	assert.NotContains(t, labelTexts(asked), "mesos/h")

	// The count read before Start: no count since, so still asked.
	snap.MesosStarted = false
	early := cardScene(t, snap, someDock(283, 768), 100, nil)
	assert.Contains(t, labelTexts(early), textInventoryShort)
	assert.NotContains(t, labelTexts(early), card.Mesos+" mesos/h")
}

// cardGround is the card's own panel: the one that reaches the bottom of
// the window.
func cardGround(t *testing.T, scene *Scene) kit.Panel {
	t.Helper()

	for i := range scene.Panels {
		if scene.Panels[i].Rect.Bottom() >= scene.H-0.01 && scene.Panels[i].Rect.W == scene.W {
			return scene.Panels[i]
		}
	}

	require.Fail(t, "no card ground")

	return kit.Panel{}
}

// Paused: the map says so, and the numbers and the bar go quiet.
func TestPausedCard(t *testing.T) {
	snap := hunting()
	snap.State, snap.Status, snap.Started = valobj.StatePaused, "Paused", false
	snap.Net, snap.NetKnown = 1_234_000, true
	snap.NetPerHour, snap.NetPerHourKnown = 368000, true
	snap.Mesos, snap.MesosKnown, snap.PotionsOn = 1, true, true
	snap.MesosPerHour, snap.MesosPerHourKnown = 412000, true

	scene := cardScene(t, snap, someDock(283, 768), 100, nil)
	card := NewCard(snap)
	th := kit.DefaultTheme()

	assert.Contains(t, labelWith(t, scene, "Paused · ").Text, "Paused · Mushroom")
	assert.Equal(t, th.Faint, labelWith(t, scene, card.RateShort).Color)
	assert.Equal(t, th.Faint, labelWith(t, scene, card.ToLevel).Color)
	assert.Equal(t, th.Faint, labelWith(t, scene, "net "+card.Net).Color)
	assert.Equal(t, th.Faint, labelWith(t, scene, card.Mesos+" mesos/h").Color)
	assert.Equal(t, th.Ghost, scene.Bars[0].Color)
	assert.Equal(t, kit.IconPlay, buttonByID(t, scene, idStart).Icon)
}

// The narrow card: the one button, the rate at 16, the time to the next
// level under it, no bottom line, no tab.
func TestNarrowCard(t *testing.T) {
	snap := hunting()
	snap.MesosPerHour, snap.MesosPerHourKnown = 412000, true

	scene := cardScene(t, snap, someDock(112, 768), 100, func(st *state) {
		st.settings.LogOpen, st.drawer = true, someDrawer(4)
	})
	card := NewCard(snap)

	assert.Equal(t, narrowMin, scene.W)
	more := buttonByID(t, scene, idMore)
	assert.Equal(t, kit.IconMore, more.Icon)
	assert.Equal(t, moreH, more.Rect.H)
	assert.Equal(t, []string{idMore}, scene.IDs(), "no drawer either, open or not")

	rate := labelWith(t, scene, card.RateShort)
	assert.LessOrEqual(t, rate.Font.Size, 16.0)

	eta := labelWith(t, scene, card.ToLevel)
	assert.Greater(t, eta.Rect.Y, rate.Rect.Bottom()-0.01, "under the rate")
	assert.NotContains(t, labelTexts(scene), card.Mesos+" mesos/h")
}

// Clicks passing through: no buttons, no tab, no drawer, and the key that
// ends it on the top row.
func TestCardClickingThrough(t *testing.T) {
	strips := []float64{112, 283, 560}

	for i := range strips {
		scene := cardScene(t, hunting(), someDock(strips[i], 768), 100, func(st *state) {
			st.settings.ClickThrough, st.settings.LogOpen = true, true
			st.hotkeys = valobj.HotkeyStatus{Supported: true, Active: true}
			st.drawer = someDrawer(3)
		})

		assert.Empty(t, scene.IDs(), "%v", strips[i])
		key := labelWith(t, scene, entity.DefaultHotkeys()[entity.HotkeyClickThrough])
		assert.Equal(t, kit.DefaultTheme().Faint, key.Color)
		assert.InDelta(t, scene.W-cardPadSide, key.Rect.Right(), 0.01)
		assert.Equal(t, 0.0, cardGround(t, scene).Rect.Y, "no tab over it")
	}
}

// The drawer: over the card, as wide, with its heading, the columns, today's
// maps newest first with the current one lit, and the way to the full log;
// the mesos column only on a wide card; the card's top corners square under
// it.
func TestDrawer(t *testing.T) {
	th := kit.DefaultTheme()
	open := func(st *state) { st.settings.LogOpen, st.drawer = true, someDrawer(4) }

	scene := cardScene(t, hunting(), someDock(283, 768), 100, open)
	checkScene(t, testFonts(t), scene)

	assert.ElementsMatch(t, []string{idDrawerClose, idLog, idStart, idReset, idSettings}, scene.IDs())
	assert.Subset(t, labelTexts(scene), []string{"Map log", "today · 4 maps", "MAP", "TIME", "EXP/H", "Map 0", "Mushroom Meadow II", "5m", "1.24M"})
	assert.NotContains(t, labelTexts(scene), "MESO/H")
	assert.Equal(t, kit.IconChevronDown, buttonByID(t, scene, idDrawerClose).Icon)

	link := buttonByID(t, scene, idLog)
	assert.Equal(t, textOpenLog, link.Text)
	assert.Equal(t, kit.ButtonLink, link.Kind)

	// The drawer's ground at the top, the card's under it with square
	// top corners.
	require.NotEmpty(t, scene.Panels)
	drawer := scene.Panels[0]
	assert.Equal(t, 0.0, drawer.Rect.Y)
	assert.Equal(t, scene.W, drawer.Rect.W)
	assert.Equal(t, kit.Alpha(th.Ink, drawerInk), drawer.Fill)

	ground := cardGround(t, scene)
	assert.True(t, ground.SquareTop)
	assert.InDelta(t, drawer.Rect.Bottom(), ground.Rect.Y, 0.01)
	assert.Less(t, link.Rect.Bottom(), ground.Rect.Y)

	// The current map's row is lit, its name white; the others' soft.
	assert.Equal(t, th.Text, labelWith(t, scene, "Mushroom Meadow II").Color)
	assert.Equal(t, th.Soft, labelWith(t, scene, "Map 0").Color)

	lit := 0

	for i := range scene.Panels {
		if scene.Panels[i].Fill == kit.Alpha(th.Accent, 0.1) {
			lit++
		}
	}

	assert.Equal(t, 1, lit)

	// Newest first: the first row above the second.
	assert.Less(t, labelWith(t, scene, "Map 0").Rect.Y, labelWith(t, scene, "Mushroom Meadow II").Rect.Y)

	// Wide: the mesos column too.
	wide := cardScene(t, hunting(), someDock(560, 768), 100, open)
	checkScene(t, testFonts(t), wide)
	assert.Subset(t, labelTexts(wide), []string{"MESO/H", "412K"})

	// Nothing today: said.
	empty := cardScene(t, hunting(), someDock(283, 768), 100, func(st *state) { st.settings.LogOpen = true })
	assert.Contains(t, labelTexts(empty), textNoMaps)
	assert.Contains(t, labelTexts(empty), "today · 0 maps")
}

// The drawer never reaches over the top of the game's picture: on a game
// too short for every row it lists fewer, the rest being in the full log.
func TestDrawerKeepsToTheGame(t *testing.T) {
	heights := []float64{768, 720, 600, 300, 200}
	open := func(st *state) { st.settings.LogOpen, st.drawer = true, someDrawer(drawerMost) }

	scales := []int{60, 100, 200}

	for i := range heights {
		for j := range scales {
			scale := scales[j]
			dock := someDock(283, heights[i])
			card := dockCard(&dock, scale)
			scene := cardScene(t, hunting(), dock, scale, open)
			checkScene(t, testFonts(t), scene)

			// The window's top, in global points, within the client.
			top := card.Corner.Y - scene.H
			assert.GreaterOrEqual(t, top, dock.Client.Y-0.01, "height %v at %d%%: %v over the top", heights[i], scale, dock.Client.Y-top)
		}
	}

	// A tall game lists every row; a short one fewer.
	tall := someDock(283, 768)
	assert.Contains(t, labelTexts(cardScene(t, hunting(), tall, 100, open)), "Map "+strconv.Itoa(drawerMost-1))

	short := someDock(283, 300)
	assert.NotContains(t, labelTexts(cardScene(t, hunting(), short, 100, open)), "Map "+strconv.Itoa(drawerMost-1))
}

// The pill: the dot, the status, Pick window and Quit; and the notice in
// the status's place.
func TestPill(t *testing.T) {
	th := kit.DefaultTheme()
	snap := &valobj.Snapshot{State: valobj.StateWaiting, Status: "No game window", GameMissing: true}

	scene := cardScene(t, snap, valobj.Dock{}, 100, func(st *state) { st.pill = true })
	checkScene(t, testFonts(t), scene)

	assert.Equal(t, []string{idPick, idQuit}, scene.IDs())
	assert.Equal(t, []string{"No game window"}, labelTexts(scene))
	assert.Equal(t, kit.ButtonPrimary, buttonByID(t, scene, idPick).Kind)
	assert.Equal(t, textPickWindow, buttonByID(t, scene, idPick).Text)
	assert.Equal(t, kit.IconClose, buttonByID(t, scene, idQuit).Icon)
	require.Len(t, scene.Dots, 1)
	assert.Equal(t, th.Faint, scene.Dots[0].Color)
	assert.Equal(t, kit.Rect{W: scene.W, H: scene.H}, scene.Panels[0].Rect)
	assert.Equal(t, kit.Alpha(th.Ink, pillInk), scene.Panels[0].Fill)
	assert.InDelta(t, pillRowH+2*pillPadY, scene.H, 1e-9)

	said := cardScene(t, snap, valobj.Dock{}, 200, func(st *state) { st.pill, st.notice = true, "Could not take that window." })
	assert.Equal(t, th.Warn, labelWith(t, said, "Could not take that window.").Color)
	assert.InDelta(t, 2*(pillRowH+2*pillPadY), said.H, 1e-9)

	// The pill takes clicks even with click-through on.
	through := cardScene(t, snap, valobj.Dock{}, 100, func(st *state) {
		st.pill, st.settings.ClickThrough = true, true
		st.hotkeys = valobj.HotkeyStatus{Supported: true, Active: true}
	})
	assert.Equal(t, []string{idPick, idQuit}, through.IDs())
}

// Something wrong is said on the card at every width, and the level row
// is there when the level is asked for.
func TestCardSaysWhatIsWrong(t *testing.T) {
	alert := &valobj.Snapshot{State: valobj.StateAlert, Status: "Needs Screen Recording", Detail: "msct can't see the game."}
	strips := []float64{112, 283, 560}

	for i := range strips {
		scene := cardScene(t, alert, someDock(strips[i], 768), 100, nil)
		assert.Contains(t, strings.Join(labelTexts(scene), " "), "msct can't see the game.", "%v", strips[i])

		asked := cardScene(t, levelNeeded(), someDock(strips[i], 768), 100, nil)
		field, ok := asked.Find(idLevel)
		require.True(t, ok, "%v", strips[i])
		use := buttonByID(t, asked, idLevelSet)
		assert.Equal(t, textUse, use.Text)
		assert.Greater(t, use.Rect.X, field.Rect.Right())
		assert.LessOrEqual(t, use.Rect.Right(), asked.W-cardPadSide+0.01)

		_, ok = cardScene(t, percentOnly(), someDock(strips[i], 768), 100, nil).Find(idLevel)
		assert.False(t, ok)
	}

	notice := cardScene(t, hunting(), someDock(283, 768), 100, func(st *state) { st.notice = "Could not save your settings." })
	assert.Equal(t, kit.DefaultTheme().Warn, labelWith(t, notice, "Could not save your settings.").Color)
}
