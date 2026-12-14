package overlay

import (
	"image/color"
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
					assert.False(t, hasLabel(scene, textFiveMin), "no row of the last five minutes on a narrow card")
				} else {
					assert.ElementsMatch(t, []string{idStart, idReset, idSettings, idDrawer}, ids)
					assert.True(t, hasLabel(scene, textFiveMin), "the row of the last five minutes")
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
	snap.Net = -97240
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

// The bottom line at the regular 283-point strip with the longest strings it
// takes in play (a level that was not read, three digits of it, the percent,
// and mesos and net in the millions) still has room for the net.
func TestRegularCardFitsTheNet(t *testing.T) {
	snap := hunting()
	snap.Level, snap.LevelEstimated, snap.Percent = 199, true, 99.99
	snap.Mesos, snap.MesosKnown, snap.MesosStarted = 1, true, true
	snap.MesosPerHour, snap.MesosPerHourKnown = 12_345_678, true
	snap.Net, snap.NetKnown = -12_345_678, true

	card := NewCard(snap)
	require.Equal(t, "LV ≈199 · 99.99%", card.Level+" · "+card.Percent)
	require.Equal(t, "12.3M mesos/h", card.Mesos+" mesos/h")
	require.Equal(t, "net -12.3M", "net "+card.Net)

	scene := cardScene(t, snap, someDock(283, 768), 100, nil)
	assert.Equal(t, 263.0, scene.W)
	assert.Subset(t, labelTexts(scene), []string{card.Level + " · " + card.Percent, card.Mesos + " mesos/h", "net " + card.Net},
		"the level, the mesos and the net all fit")

	net := labelWith(t, scene, "net "+card.Net)
	assert.Equal(t, kit.DefaultTheme().Bad, net.Color)
	assert.LessOrEqual(t, net.Rect.Right(), scene.W-cardPadSide+0.01, "inside the card")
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

	assert.ElementsMatch(t, []string{idSaveLog, idDrawerClose, idLog, idStart, idReset, idSettings}, scene.IDs())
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

// The drawer's "Save to log": a text button as tall as the close button,
// left of it, at the narrowest card the drawer is shown on and at the usual
// one. Beside the title the few words take what room is left, and are left
// out where there is too little; a save's note takes their place.
func TestDrawerSaveButton(t *testing.T) {
	open := func(st *state) { st.settings.LogOpen, st.drawer = true, someDrawer(4) }

	// Strips of 190 and 283: cards 170 and 263 wide.
	strips := []float64{narrowBelow + 2*dockSide, 283}

	for i := range strips {
		scene := cardScene(t, hunting(), someDock(strips[i], 768), 100, open)
		checkScene(t, testFonts(t), scene)

		save := buttonByID(t, scene, idSaveLog)
		closer := buttonByID(t, scene, idDrawerClose)

		assert.Equal(t, textSaveShort, save.Text, "%v", strips[i])
		assert.Equal(t, kit.ButtonSecondary, save.Kind)
		assert.InDelta(t, toolH, save.Rect.H, 1e-9)
		assert.InDelta(t, closer.Rect.Y, save.Rect.Y, 1e-9)
		assert.Less(t, save.Rect.Right(), closer.Rect.X)
		assert.Greater(t, save.Rect.X, labelWith(t, scene, "Map log").Rect.Right())
	}

	// At 170 the few words do not fit: left out, not cut to nothing.
	narrow := cardScene(t, hunting(), someDock(narrowBelow+2*dockSide, 768), 100, open)
	assert.InDelta(t, narrowBelow, narrow.W, 1e-9)

	for i := range narrow.Labels {
		assert.NotContains(t, narrow.Labels[i].Text, "today", "%q", narrow.Labels[i].Text)
		assert.NotEqual(t, "…", narrow.Labels[i].Text)
	}

	// At 263 they do, and a save's note takes their place.
	regular := cardScene(t, hunting(), someDock(283, 768), 100, open)
	assert.Contains(t, labelTexts(regular), "today · 4 maps")

	noted := cardScene(t, hunting(), someDock(283, 768), 100, func(st *state) {
		open(st)
		st.card.LogNote = "Saved to the log. Press Start to track again."
	})
	checkScene(t, testFonts(t), noted)
	assert.NotContains(t, labelTexts(noted), "today · 4 maps")

	note := labelWith(t, noted, "Saved")
	assert.Less(t, note.Rect.Right(), buttonByID(t, noted, idSaveLog).Rect.X)

	// A narrow card has no drawer: the button is in the full log.
	assert.NotContains(t, cardScene(t, hunting(), someDock(150, 768), 100, open).IDs(), idSaveLog)
}

// A save's note is said on the card for its few seconds, in Ready and in
// Tracking, where Detail would only be said when something is wrong.
func TestCardSaysTheLogNote(t *testing.T) {
	const said = "Saved to the log. Press Start to track again."

	snaps := []*valobj.Snapshot{
		{State: valobj.StateReady, Status: "Ready", Detail: "Press Start to begin.", LogRun: true},
		hunting(),
	}

	for i := range snaps {
		quiet := cardScene(t, snaps[i], someDock(283, 768), 100, nil)
		assert.False(t, hasLabel(quiet, snaps[i].Detail), "%v: nothing wrong, nothing said", snaps[i].State)

		scene := cardScene(t, snaps[i], someDock(283, 768), 100, func(st *state) { st.card.LogNote = said })
		checkScene(t, testFonts(t), scene)

		note := labelWith(t, scene, "Saved to the log.")
		assert.Equal(t, kit.DefaultTheme().Dim, note.Color, "%v", snaps[i].State)
		assert.False(t, hasLabel(scene, snaps[i].Detail), "in Detail's place")
		assert.Greater(t, scene.H, quiet.H)
	}

	// From the Snapshot.
	snap := hunting()
	snap.Journal.Note = said
	assert.Equal(t, said, NewCard(snap).LogNote)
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

// labelsWith are the labels whose text holds part, in the order they were
// put on the scene.
func labelsWith(scene *Scene, part string) []kit.Label {
	out := []kit.Label{}

	for i := range scene.Labels {
		if strings.Contains(scene.Labels[i].Text, part) {
			out = append(out, scene.Labels[i])
		}
	}

	return out
}

// The row of the last five minutes, as the RecentRate board's row A has it:
// between the rate row and the bar, "LAST 5 MIN", the rate, "EXP/h" and the
// trend, left to right on one baseline.
func TestRecentRow(t *testing.T) {
	fonts := testFonts(t)
	th := kit.DefaultTheme()
	strips := []float64{283, 560}

	for i := range strips {
		snap := hunting()
		scene := cardScene(t, snap, someDock(strips[i], 768), 100, nil)
		checkScene(t, fonts, scene)
		card := NewCard(snap)

		require.Equal(t, "17.3K", card.RecentShort)
		require.Equal(t, "▲ 12%", card.RecentTrendText)

		head := labelWith(t, scene, textFiveMin)
		value := labelWith(t, scene, card.RecentShort)
		units := labelsWith(scene, "EXP/h")
		require.Len(t, units, 2, "the rate row's unit and the row's own")
		unit := units[1]
		trend := labelWith(t, scene, card.RecentTrendText)

		assert.Equal(t, kit.Font{Weight: kit.ExtraBold, Size: 9}, head.Font)
		assert.Equal(t, th.Dim, head.Color)
		assert.Equal(t, kit.Font{Weight: kit.ExtraBold, Size: 11}, value.Font)
		assert.Equal(t, th.Text, value.Color)
		assert.Equal(t, kit.Font{Weight: kit.ExtraBold, Size: 10}, unit.Font)
		assert.Equal(t, th.Dim, unit.Color)
		assert.Equal(t, kit.Font{Weight: kit.ExtraBold, Size: 10}, trend.Font)
		assert.Equal(t, th.Good, trend.Color)

		// Left to right, from the card's left edge.
		assert.InDelta(t, cardPadSide, head.Rect.X, 0.01)
		assert.Greater(t, value.Rect.X, head.Rect.Right())
		assert.Greater(t, unit.Rect.X, value.Rect.Right())
		assert.Greater(t, trend.Rect.X, unit.Rect.Right())

		// One baseline.
		base := head.Rect.Y + fonts.Ascent(head.Font)
		assert.InDelta(t, base, value.Rect.Y+fonts.Ascent(value.Font), 0.01)
		assert.InDelta(t, base, unit.Rect.Y+fonts.Ascent(unit.Font), 0.01)
		assert.InDelta(t, base, trend.Rect.Y+fonts.Ascent(trend.Font), 0.01)

		// Under the rate row, over the bar.
		rate := labelWith(t, scene, card.RateShort)
		eta := labelWith(t, scene, card.ToLevel)
		assert.GreaterOrEqual(t, value.Rect.Y, max(rate.Rect.Bottom(), eta.Rect.Bottom(), units[0].Rect.Bottom()))
		require.Len(t, scene.Bars, 1)
		assert.Less(t, max(head.Rect.Bottom(), value.Rect.Bottom(), unit.Rect.Bottom(), trend.Rect.Bottom()), scene.Bars[0].Rect.Y)
	}

	// Narrow: no row.
	narrow := cardScene(t, hunting(), someDock(112, 768), 100, nil)
	assert.False(t, hasLabel(narrow, textFiveMin))
	assert.NotContains(t, labelTexts(narrow), NewCard(hunting()).RecentShort)
}

// The trend's colours: rising Good, falling Down, steady Dim; and none at
// all while the session rate is not known.
func TestRecentRowTrend(t *testing.T) {
	th := kit.DefaultTheme()

	tests := []struct {
		name   string
		recent float64
		text   string
		clr    color.NRGBA
	}{
		{"falling", 9000, "▼ 42%", th.Down},
		{"steady", 15430, textSteady, th.Dim},
		{"rising", 30000, "▲ 94%", th.Good},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			snap := hunting()
			snap.ExpPerHourRecent = tt.recent
			scene := cardScene(t, snap, someDock(283, 768), 100, nil)
			checkScene(t, testFonts(t), scene)

			trend := labelWith(t, scene, tt.text)
			assert.Equal(t, tt.text, trend.Text)
			assert.Equal(t, tt.clr, trend.Color)
		})
	}

	// Nothing gained lately: "0" and no trend.
	snap := hunting()
	snap.ExpPerHourRecent = 0
	scene := cardScene(t, snap, someDock(283, 768), 100, nil)
	require.True(t, hasLabel(scene, "0"), "have %v", labelTexts(scene))

	for i := range scene.Labels {
		if scene.Labels[i].Text == "0" {
			assert.Equal(t, th.Text, scene.Labels[i].Color, "a reading, not a dash")
		}
	}

	assert.Len(t, labelsWith(scene, "EXP/h"), 2)
	assert.Empty(t, labelsWith(scene, "▲"))
	assert.Empty(t, labelsWith(scene, "▼"))
	assert.Empty(t, labelsWith(scene, textSteady))
}

// Not known yet: "LAST 5 MIN" and a dash in Ghost, no unit and no trend.
func TestRecentRowUnknown(t *testing.T) {
	th := kit.DefaultTheme()
	snap := hunting()
	snap.ExpPerHourRecentKnown = false

	scene := cardScene(t, snap, someDock(283, 768), 100, nil)
	checkScene(t, testFonts(t), scene)

	assert.Equal(t, th.Dim, labelWith(t, scene, textFiveMin).Color)

	dashes := labelsWith(scene, dash)
	require.Len(t, dashes, 1)
	assert.Equal(t, th.Ghost, dashes[0].Color)
	assert.Equal(t, kit.Font{Weight: kit.ExtraBold, Size: 11}, dashes[0].Font)
	assert.Len(t, labelsWith(scene, "EXP/h"), 1, "the rate row's alone")
	assert.Empty(t, labelsWith(scene, "▲"))
	assert.Empty(t, labelsWith(scene, textSteady))

	// Paused while not known: still Ghost.
	snap.State, snap.Status, snap.Started = valobj.StatePaused, "Paused", false
	paused := cardScene(t, snap, someDock(283, 768), 100, nil)
	assert.Equal(t, th.Ghost, labelsWith(paused, dash)[0].Color)
}

// Paused: the held rate and its trend go Faint; the words stay Dim.
func TestRecentRowPaused(t *testing.T) {
	th := kit.DefaultTheme()
	snap := hunting()
	snap.State, snap.Status, snap.Started = valobj.StatePaused, "Paused", false

	scene := cardScene(t, snap, someDock(283, 768), 100, nil)
	checkScene(t, testFonts(t), scene)
	card := NewCard(snap)

	assert.Equal(t, th.Faint, labelWith(t, scene, card.RecentShort).Color)
	assert.Equal(t, th.Faint, labelWith(t, scene, card.RecentTrendText).Color)
	assert.Equal(t, th.Dim, labelWith(t, scene, textFiveMin).Color)
	assert.Equal(t, th.Dim, labelsWith(scene, "EXP/h")[1].Color)

	snap.ExpPerHourRecent = 15430
	steady := cardScene(t, snap, someDock(283, 768), 100, nil)
	assert.Equal(t, th.Faint, labelWith(t, steady, textSteady).Color)
}

// Short of room the row loses its trend first, then its unit; the words
// and the rate stay.
func TestRecentRowCutFromTheEnd(t *testing.T) {
	fonts := testFonts(t)
	snap := hunting()
	st := state{card: NewCard(snap), settings: entity.DefaultSettings()}
	card := &st.card

	build := func(room float64) *Scene {
		b := &builder{fonts: fonts, theme: kit.DefaultTheme(), k: 1, st: &st, scene: &Scene{}}
		b.recentRow(0, 0, room)

		return b.scene
	}

	head := fonts.Width(kit.Font{Weight: kit.ExtraBold, Size: 9}, textFiveMin)
	value := fonts.Width(kit.Font{Weight: kit.ExtraBold, Size: 11}, card.RecentShort)
	unit := fonts.Width(kit.Font{Weight: kit.ExtraBold, Size: 10}, "EXP/h")
	trend := fonts.Width(kit.Font{Weight: kit.ExtraBold, Size: 10}, card.RecentTrendText)
	full := head + value + unit + trend + 3*recentGap

	all := build(full)
	assert.Equal(t, []string{textFiveMin, card.RecentShort, "EXP/h", card.RecentTrendText}, labelTexts(all))

	noTrend := build(full - 1)
	assert.Equal(t, []string{textFiveMin, card.RecentShort, "EXP/h"}, labelTexts(noTrend))

	noUnit := build(head + value + unit + 2*recentGap - 1)
	assert.Equal(t, []string{textFiveMin, card.RecentShort}, labelTexts(noUnit))

	for i := range noUnit.Labels {
		assert.LessOrEqual(t, noUnit.Labels[i].Rect.Right(), head+value+unit+2*recentGap-1+0.01)
	}
}
