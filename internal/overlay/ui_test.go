package overlay

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// uiUnderTest is a ui over a fake API, driven the way a script drives it.
type uiUnderTest struct {
	t   *testing.T
	api *fakeAPI
	u   *ui
	d   *Director
	// mains counts the calls handed to the main thread.
	mains int
}

func newUIUnderTest(t *testing.T, prepare func(api *fakeAPI)) *uiUnderTest {
	t.Helper()

	api := newFakeAPI()
	api.snap = tracking()

	if prepare != nil {
		prepare(api)
	}

	x := &uiUnderTest{t: t, api: api}
	x.u = newUI(context.Background(), api, testFonts(t), kit.DefaultTheme(), quiet())
	x.u.onMain = func(f func()) {
		x.mains++
		f()
	}
	x.d = &Director{ctx: context.Background(), u: x.u}
	x.u.takeRedraw()

	return x
}

// click presses and releases the widget called id, which must be there.
func (x *uiUnderTest) click(id string) {
	x.t.Helper()

	require.True(x.t, x.d.Click(id), "nothing called %q on screen; there is %v", id, x.d.IDs())
}

// edit clicks the pause-after field and puts the caret at the end of its
// text (the click itself puts it where it landed).
func (x *uiUnderTest) edit() {
	x.t.Helper()

	x.click(idGap)
	x.d.Key(kit.KeyEnd)
}

// idle is one tick with the cursor away from the window.
func (x *uiUnderTest) idle() {
	x.u.Step(context.Background(), Input{Cursor: kit.Point{X: -1, Y: -1}})
}

func (x *uiUnderTest) lastSaved() entity.Settings {
	x.t.Helper()

	require.NotEmpty(x.t, x.api.saved, "nothing was saved")

	return x.api.saved[len(x.api.saved)-1]
}

func TestUIStartsFromTheStoredSettings(t *testing.T) {
	x := newUIUnderTest(t, func(api *fakeAPI) {
		api.settings.LogOpen, api.settings.GapSeconds, api.settings.UIScale = true, 40, 125
	})

	assert.True(t, x.u.st.settings.LogOpen)
	assert.Contains(t, x.d.IDs(), idDrawerClose, "the drawer is open as it was left")
	assert.Equal(t, "40", x.u.st.gapField.Text())
	assert.InDelta(t, cardRegular*1.25, x.u.scene.W, 0.01)
	assert.Equal(t, "15,429", x.u.st.card.Rate, "the first Snapshot is there before the first tick")
	assert.Empty(t, x.api.calls, "starting writes nothing")

	// Settings that cannot be read: the usual ones, and a word about it.
	bad := newUIUnderTest(t, func(api *fakeAPI) { api.readErr = &valobj.ErrPlatform{Op: "read"} })
	assert.Equal(t, entity.DefaultSettings(), bad.u.st.settings)
	assert.Contains(t, bad.u.st.notice, "Could not read your settings")
	assert.Contains(t, labelTexts(bad.u.scene), "Could not read your settings; using the usual ones.")
}

// The start button sends what its word says.
func TestUIStartPauseAndReset(t *testing.T) {
	x := newUIUnderTest(t, nil)

	x.click(idStart)
	assert.Equal(t, []string{"pause"}, x.api.calls, "the session runs, so the button pauses")

	paused := tracking()
	paused.Started, paused.State = false, valobj.StatePaused
	x.api.snap = paused
	x.idle()
	assert.Equal(t, kit.IconPlay, buttonByID(t, x.u.scene, idStart).Icon)

	x.click(idStart)
	x.click(idReset)
	assert.Equal(t, []string{"pause", "start", "reset"}, x.api.calls)

	// A write the engine refuses is said, and the next one that works
	// takes the word back.
	x.api.err = &valobj.ErrPlatform{Op: "stopped"}
	x.click(idReset)
	assert.Equal(t, "Could not reset.", x.u.st.notice)
	assert.Contains(t, labelTexts(x.u.scene), "Could not reset.")

	x.api.err = nil
	x.click(idReset)
	assert.Equal(t, "", x.u.st.notice)
}

// A click is a press and a release on the same widget.
func TestUIAClickNeedsBothEnds(t *testing.T) {
	x := newUIUnderTest(t, nil)
	ctx := context.Background()
	start := buttonByID(t, x.u.scene, idStart).Rect
	on := kit.Point{X: start.X + 10, Y: start.Y + 10}
	off := kit.Point{X: 100, Y: 100}

	// Pressed on the button, let go next to it.
	x.u.Step(ctx, Input{Cursor: on, Pressed: true})
	assert.True(t, buttonByID(t, x.u.scene, idStart).Down)
	assert.False(t, x.u.grab, "a press on a button does not take hold of the window")

	x.u.Step(ctx, Input{Cursor: off, Pressed: true})
	x.u.Step(ctx, Input{Cursor: off})
	assert.Empty(t, x.api.calls)
	assert.False(t, buttonByID(t, x.u.scene, idStart).Down)

	// Pressed next to it, let go on it.
	x.u.Step(ctx, Input{Cursor: off, Pressed: true})
	assert.True(t, x.u.grab, "a press on the background takes hold of the window")

	x.u.Step(ctx, Input{Cursor: on, Pressed: true})
	x.u.Step(ctx, Input{Cursor: on})
	assert.Empty(t, x.api.calls)
	assert.False(t, x.u.grab)

	// The button under the cursor is lit, and not when it has left.
	assert.True(t, buttonByID(t, x.u.scene, idStart).Hover)
	x.idle()
	assert.False(t, buttonByID(t, x.u.scene, idStart).Hover)
}

// Nothing is laid out or drawn again while what is shown stays the same.
func TestUIRedrawsOnlyWhenSomethingChanged(t *testing.T) {
	x := newUIUnderTest(t, nil)

	x.idle()
	assert.False(t, x.u.takeRedraw(), "nothing happened")

	// The engine publishes a new Snapshot every look; one that reads the
	// same is nothing to draw.
	again := tracking()
	again.ExpPerHour += 0.01
	x.api.snap = again
	x.idle()
	assert.False(t, x.u.takeRedraw())

	later := tracking()
	later.Elapsed += time.Second
	x.api.snap = later
	x.idle()
	assert.True(t, x.u.takeRedraw(), "the clock moved")
	assert.False(t, x.u.takeRedraw(), "and is drawn once")

	// The cursor coming onto a button lights it.
	start := buttonByID(t, x.u.scene, idStart).Rect
	x.u.Step(context.Background(), Input{Cursor: kit.Point{X: start.X + 5, Y: start.Y + 5}})
	assert.True(t, x.u.takeRedraw())
	x.u.Step(context.Background(), Input{Cursor: kit.Point{X: start.X + 6, Y: start.Y + 5}})
	assert.False(t, x.u.takeRedraw(), "moving on the same button changes nothing")

	// The capture is only asked for while its panel is open.
	x.api.capture = someCapture(400, 44, false)
	x.idle()
	assert.Nil(t, x.u.st.capture)
}

// The tab opens the log's drawer and its button shuts it, both stored,
// and what the engine side stored in the meantime is kept. The drawer's
// link opens the full log.
func TestUIDrawer(t *testing.T) {
	x := newUIUnderTest(t, nil)

	// The API stored a picked window and an area behind the ui's back.
	x.api.settings.GameOwner = "Some Client"
	x.api.settings.AreaW, x.api.settings.AreaH = 300, 40

	assert.NotContains(t, x.d.IDs(), idDrawerClose)
	x.click(idDrawer)
	assert.True(t, x.lastSaved().LogOpen)
	assert.Equal(t, "Some Client", x.lastSaved().GameOwner, "what the API stored is not overwritten")
	assert.Equal(t, 300, x.lastSaved().AreaW)
	assert.Equal(t, cardRegular, x.u.scene.W)
	assert.Contains(t, x.d.IDs(), idDrawerClose)
	assert.NotContains(t, x.d.IDs(), idDrawer, "no tab over an open drawer")

	x.click(idLog)
	assert.Equal(t, ViewLog, x.u.st.view)
	x.click(idDone)
	assert.Equal(t, ViewCard, x.u.st.view)
	assert.Contains(t, x.d.IDs(), idDrawerClose, "still open")

	x.click(idDrawerClose)
	assert.False(t, x.lastSaved().LogOpen)
	assert.Contains(t, x.d.IDs(), idDrawer)

	// Today's maps from the log, newest first.
	assert.Equal(t, drawerRows(x.u.entries, x.u.now().Format("2006-01-02")), x.u.st.drawer)
}

func TestUISettingsSteppersAndToggle(t *testing.T) {
	x := newUIUnderTest(t, nil)
	x.click(idSettings)

	// Transparency goes up in steps to 40% and no further.
	for range 10 {
		x.click(idOpacityUp)
	}

	assert.Equal(t, entity.MinOpacity, x.lastSaved().Opacity)
	assert.Contains(t, labelTexts(x.u.scene), "40%")

	x.click(idOpacityDown)
	assert.Equal(t, 65, x.lastSaved().Opacity)

	for range 10 {
		x.click(idOpacityDown)
	}

	assert.Equal(t, entity.MaxOpacity, x.lastSaved().Opacity)

	// Size steps through the sizes on offer.
	x.click(idScaleUp)
	assert.Equal(t, 110, x.lastSaved().UIScale)
	assert.InDelta(t, panelW*1.1, x.u.scene.W, 0.01)

	x.click(idScaleUp)
	assert.Equal(t, 125, x.lastSaved().UIScale)

	for range 12 {
		x.click(idScaleDown)
	}

	assert.Equal(t, 60, x.lastSaved().UIScale)

	for range 12 {
		x.click(idScaleUp)
	}

	assert.Equal(t, 200, x.lastSaved().UIScale)

	assert.Equal(t, 90, scaleStep(100, -1))
	assert.Equal(t, 90, scaleStep(95, 0), "a size that is not on offer counts as the one below it")
	assert.Equal(t, 60, scaleStep(10, -1))
}

// The pause-after field: typing, Enter to store, Escape to take it back,
// and a click elsewhere stores too.
func TestUIGapField(t *testing.T) {
	x := newUIUnderTest(t, nil)
	x.click(idSettings)

	x.edit()
	require.True(t, x.u.st.gapField.Focused())
	assert.True(t, x.u.scene.Fields[0].Focused())

	x.d.Key(kit.KeyBackspace)
	x.d.Key(kit.KeyBackspace)
	x.d.Type("45x")
	assert.Equal(t, "45", x.u.scene.Fields[0].Text(), "digits only")
	assert.Empty(t, x.api.saved, "nothing is stored while typing")

	x.d.Key(kit.KeyEnter)
	assert.Equal(t, 45, x.lastSaved().GapSeconds)
	assert.False(t, x.u.st.gapField.Focused())
	assert.Equal(t, ViewSettings, x.u.st.view)

	// Escape puts the stored value back and keeps the panel open.
	x.edit()
	x.d.Type("9")
	x.d.Key(kit.KeyEscape)
	assert.Equal(t, "45", x.u.st.gapField.Text())
	assert.Len(t, x.api.saved, 1)
	assert.Equal(t, ViewSettings, x.u.st.view)

	// Out of range is brought into range.
	x.edit()
	x.d.Key(kit.KeyBackspace)
	x.d.Key(kit.KeyBackspace)
	x.d.Type("0")
	x.d.Key(kit.KeyEnter)
	assert.Equal(t, entity.MinGapSeconds, x.lastSaved().GapSeconds)
	assert.Equal(t, "1", x.u.st.gapField.Text())

	x.edit()
	x.d.Key(kit.KeyBackspace)
	x.d.Type("99999")
	assert.Equal(t, "9999", x.u.st.gapField.Text(), "four digits at most")
	x.d.Key(kit.KeyEnter)
	assert.Equal(t, entity.MaxGapSeconds, x.lastSaved().GapSeconds)
	assert.Equal(t, "3600", x.u.st.gapField.Text())

	// Emptied: the stored value comes back and nothing is written.
	saves := len(x.api.saved)
	x.edit()
	for range 4 {
		x.d.Key(kit.KeyBackspace)
	}
	x.d.Key(kit.KeyEnter)
	assert.Equal(t, "3600", x.u.st.gapField.Text())
	assert.Len(t, x.api.saved, saves)

	// A click elsewhere takes what was typed.
	x.edit()
	for range 4 {
		x.d.Key(kit.KeyBackspace)
	}
	x.d.Type("30")
	x.click(idOpacityDown)
	assert.Equal(t, 30, x.api.settings.GapSeconds)
	assert.False(t, x.u.st.gapField.Focused())

	// And so does leaving the panel.
	x.edit()
	x.d.Key(kit.KeyBackspace)
	x.d.Type("5")
	x.click(idDone)
	assert.Equal(t, 35, x.api.settings.GapSeconds)

	// A click in the field puts the caret where it landed.
	x.click(idSettings)
	field := x.u.scene.Fields[0]
	x.u.Step(context.Background(), Input{Cursor: kit.Point{X: field.TextX() - 1, Y: field.Rect.Y + 5}, Pressed: true})
	x.u.Step(context.Background(), Input{Cursor: kit.Point{X: field.TextX() - 1, Y: field.Rect.Y + 5}})
	assert.Equal(t, 0, x.u.st.gapField.Caret())
	x.d.Type("1")
	assert.Equal(t, "135", x.u.st.gapField.Text())
}

func TestUIDataFolderQuitAndEscape(t *testing.T) {
	x := newUIUnderTest(t, nil)
	x.click(idSettings)

	x.click(idData)
	assert.Equal(t, []string{"open-data-folder"}, x.api.calls)
	assert.Equal(t, 1, x.mains, "the Finder is reached on the main thread")

	x.api.err = &valobj.ErrUnsupported{Feature: "opening a folder"}
	x.click(idData)
	assert.Contains(t, labelTexts(x.u.scene), "Could not open the data folder.")
	x.api.err = nil

	// Escape leaves a panel, and does nothing on the card.
	x.d.Key(kit.KeyEscape)
	assert.Equal(t, ViewCard, x.u.st.view)
	x.d.Key(kit.KeyEscape)
	assert.Equal(t, ViewCard, x.u.st.view)
	assert.False(t, x.u.quit)

	x.click(idSettings)
	x.click(idQuit)
	assert.True(t, x.u.quit)
}

// The capture panel: the picture follows the engine, and a drag on it
// becomes the area the EXP bar is read from.
func TestUICaptureAndSelectArea(t *testing.T) {
	x := newUIUnderTest(t, func(api *fakeAPI) { api.capture = someCapture(546, 307, true) })

	x.click(idSettings)
	x.click(idCapture)
	assert.Equal(t, ViewCapture, x.u.st.view)
	require.NotNil(t, x.u.scene.Picture)
	assert.Same(t, x.api.capture, x.u.scene.Picture.View)

	// A new capture is shown at the next tick.
	x.api.capture = someCapture(546, 307, true)
	x.idle()
	assert.Same(t, x.api.capture, x.u.scene.Picture.View)

	// Without Select area a press on the picture moves the window.
	pic := x.u.scene.Picture.Rect
	x.u.Step(context.Background(), Input{Cursor: kit.Point{X: pic.X + 10, Y: pic.Y + 10}, Pressed: true})
	assert.True(t, x.u.grab)
	x.idle()

	x.click(idSelect)
	assert.True(t, x.u.st.selecting)

	// Half way through the drag the rectangle is on screen and the
	// picture under it stays the one the drag began on.
	shown := x.api.capture
	require.True(t, x.d.Drag(kit.Point{X: 0.25, Y: 0.5}, kit.Point{X: 0.75, Y: 0.6}, false))
	assert.False(t, x.u.grab, "a drag on the picture does not move the window")
	assert.False(t, x.u.scene.Picture.Selection.Empty())

	x.api.capture = someCapture(546, 307, true)
	x.u.Step(context.Background(), Input{Cursor: kit.Point{X: pic.X + pic.W*0.75, Y: pic.Y + pic.H*0.6}, Pressed: true})
	assert.Same(t, shown, x.u.scene.Picture.View)
	assert.Empty(t, x.api.areas, "nothing is sent before the button comes up")

	x.d.Release()

	// The picture is the frame shrunk five times, so the area is five
	// times the drag.
	require.Len(t, x.api.areas, 1)
	area := x.api.areas[0]
	assert.InDelta(t, 546*5/4, area.X, 6)
	assert.InDelta(t, 307*5/2, area.Y, 6)
	assert.InDelta(t, 546*5/2, area.W, 6)
	assert.InDelta(t, 307*5/10, area.H, 6)
	assert.False(t, x.u.st.selecting)
	assert.True(t, x.u.st.settings.HasArea(), "the area the API stored is known")
	assert.Contains(t, x.d.IDs(), idFollow)

	// Follow game goes back to searching.
	x.click(idFollow)
	require.Len(t, x.api.areas, 2)
	assert.True(t, x.api.areas[1].Empty())
	assert.False(t, x.u.st.settings.HasArea())
	assert.NotContains(t, x.d.IDs(), idFollow)

	// A slip of the hand is no area.
	x.click(idSelect)
	require.True(t, x.d.Drag(kit.Point{X: 0.5, Y: 0.5}, kit.Point{X: 0.501, Y: 0.501}, true))
	assert.Len(t, x.api.areas, 2)
	assert.Contains(t, x.u.st.notice, "too small")
	assert.True(t, x.u.st.selecting, "and the user can try again")

	// Escape and Cancel both leave the selection, not the panel.
	x.d.Key(kit.KeyEscape)
	assert.False(t, x.u.st.selecting)
	assert.Equal(t, ViewCapture, x.u.st.view)

	x.click(idSelect)
	x.click(idCancelSelect)
	assert.False(t, x.u.st.selecting)

	// An area the API refuses is said.
	x.click(idSelect)
	x.api.err = &valobj.ErrPlatform{Op: "stopped"}
	require.True(t, x.d.Drag(kit.Point{X: 0.1, Y: 0.1}, kit.Point{X: 0.9, Y: 0.9}, true))
	assert.Equal(t, "Could not use that area.", x.u.st.notice)
	x.api.err = nil

	x.click(idDone)
	assert.Equal(t, ViewCard, x.u.st.view)
	assert.False(t, x.u.st.selecting)
	assert.False(t, x.d.Drag(kit.Point{}, kit.Point{X: 1, Y: 1}, true), "no picture on the card")
}

// A drag on a crop is turned into frame pixels by the crop's origin.
func TestUISelectAreaOnACrop(t *testing.T) {
	x := newUIUnderTest(t, func(api *fakeAPI) { api.capture = someCapture(400, 44, false) })

	x.click(idSettings)
	x.click(idCapture)
	x.click(idSelect)
	require.True(t, x.d.Drag(kit.Point{X: 0, Y: 0}, kit.Point{X: 1, Y: 1}, true))

	require.Len(t, x.api.areas, 1)
	assert.Equal(t, valobj.Rect{X: 1100, Y: 1470, W: 400, H: 44}, x.api.areas[0])
}

// The window list: offered on the pill while the game is missing, a click
// picks.
func TestUIPickWindow(t *testing.T) {
	x := newUIUnderTest(t, func(api *fakeAPI) {
		api.snap = &valobj.Snapshot{State: valobj.StateWaiting, Status: "Looking for the game", GameMissing: true}
		api.windows = someWindows(14)
	})
	x.u.setDock(&valobj.Dock{}, true)
	assert.Equal(t, []string{idPick, idQuit}, x.d.IDs())

	x.click(idPick)
	assert.Equal(t, ViewPick, x.u.st.view)
	require.Len(t, x.u.scene.Lists, 1)
	assert.Len(t, x.u.scene.Lists[0].Rows, 14)
	assert.Equal(t, []string{"windows"}, x.api.calls)

	// The wheel scrolls the list, and not past its ends.
	list := x.u.scene.Lists[0].Rect
	over := kit.Point{X: list.X + 20, Y: list.Y + 20}

	x.u.Step(context.Background(), Input{Cursor: over, Wheel: -2})
	assert.Equal(t, 2*wheelStep, x.u.scene.Lists[0].Offset)

	x.u.Step(context.Background(), Input{Cursor: over, Wheel: -1000})
	assert.Equal(t, 8*listRowH, x.u.scene.Lists[0].Offset)

	x.u.Step(context.Background(), Input{Cursor: over, Wheel: 1000})
	assert.Zero(t, x.u.scene.Lists[0].Offset)

	// The row under the cursor is lit, from the tick after the rows moved.
	x.u.Step(context.Background(), Input{Cursor: over})
	assert.Equal(t, 0, x.u.scene.Lists[0].Hover)

	x.click("row:2")
	require.Len(t, x.api.picked, 1)
	assert.Equal(t, uint32(102), x.api.picked[0].ID)
	assert.Equal(t, "Application 2", x.api.picked[0].Owner)
	assert.Equal(t, ViewCard, x.u.st.view, "picked: back to the card")
	assert.Equal(t, "Application 2", x.u.st.settings.GameOwner)

	// Refresh asks again; Find automatically picks no window at all.
	x.click(idPick)
	x.api.windows = someWindows(2)
	x.click(idRefresh)
	assert.Len(t, x.u.scene.Lists[0].Rows, 2)

	x.click(idAuto)
	require.Len(t, x.api.picked, 2)
	assert.Equal(t, entity.Window{}, x.api.picked[1])
	assert.Equal(t, "", x.u.st.settings.GameOwner)
	assert.Equal(t, ViewCard, x.u.st.view)

	// A list that cannot be read, and a pick that is refused, are said.
	x.api.readErr = &valobj.ErrPlatform{Op: "window list"}
	x.click(idPick)
	assert.Empty(t, x.u.scene.Lists)
	assert.Contains(t, labelTexts(x.u.scene), "Could not list the windows.")

	x.api.readErr, x.api.windows = nil, someWindows(3)
	x.click(idRefresh)
	x.api.err = &valobj.ErrPlatform{Op: "stopped"}
	x.click("row:0")
	assert.Equal(t, ViewPick, x.u.st.view)
	assert.Equal(t, "Could not take that window.", x.u.st.notice)
}

// A setting that cannot be stored is said, and still shown as chosen.
func TestUISaveFailures(t *testing.T) {
	x := newUIUnderTest(t, nil)

	x.api.err = &valobj.ErrBadSetting{Key: "log_open", Value: "?"}
	x.click(idDrawer)
	assert.Equal(t, "Could not save your settings.", x.u.st.notice)
	assert.Empty(t, x.api.saved)

	x.api.err, x.api.readErr = nil, &valobj.ErrPlatform{Op: "read"}
	x.click(idDrawerClose)
	assert.Equal(t, "Could not save your settings.", x.u.st.notice)
	assert.Equal(t, []string{"save-settings"}, x.api.calls, "not written over settings that could not be read")
}

// The stored position is used again only when the window would be on the
// monitor.
func TestUIPlace(t *testing.T) {
	tests := []struct {
		name   string
		x, y   int
		placed bool
		ok     bool
	}{
		{"never placed", 0, 0, false, false},
		{"on the monitor", 300, 200, true, true},
		{"at its top left", 0, 0, true, true},
		{"mostly off the left edge", -200, 200, true, true},
		{"off the left edge", -230, 200, true, false},
		{"off the right edge", 1425, 200, true, false},
		{"its edge still on the right", 1390, 200, true, true},
		{"under the bottom edge", 300, 880, true, false},
		{"above the top edge", 300, -1, true, false},
		{"a monitor that is gone", 4000, 300, true, false},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			x := newUIUnderTest(t, func(api *fakeAPI) {
				api.settings.X, api.settings.Y, api.settings.Placed = tt.x, tt.y, tt.placed
			})

			at, ok := x.u.place(1440, 900)
			assert.Equal(t, tt.ok, ok)

			if ok {
				assert.Equal(t, kit.Point{X: float64(tt.x), Y: float64(tt.y)}, at)
			}
		})
	}
}

// The position is stored when the window is let go somewhere new, and at
// close.
func TestUIMovedAndClosing(t *testing.T) {
	x := newUIUnderTest(t, nil)
	ctx := context.Background()

	x.u.moved(ctx, 120, 340)
	assert.Equal(t, []int{120, 340}, []int{x.lastSaved().X, x.lastSaved().Y})
	assert.True(t, x.lastSaved().Placed)

	x.u.moved(ctx, 120, 340)
	assert.Len(t, x.api.saved, 1, "the same place is not stored twice")

	x.u.moved(ctx, 9_000_000, 0)
	assert.Len(t, x.api.saved, 1, "a place off the map is not stored")

	// Closing stores what is in the field and where the window is, even
	// when the window closes because the context was cancelled.
	x.click(idSettings)
	x.edit()
	x.d.Type("0")

	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	x.u.closing(cancelled, 500, 60, true)
	assert.Equal(t, 150, x.api.settings.GapSeconds)
	assert.Equal(t, 500, x.api.settings.X)

	saves := len(x.api.saved)
	x.u.closing(cancelled, 0, 0, false)
	assert.Len(t, x.api.saved, saves, "a position that was never seen is not stored")
}

// An idle tick looks at the engine and at nothing else: a held drag stays
// held.
func TestUIIdleLeavesTheInputAlone(t *testing.T) {
	x := newUIUnderTest(t, func(api *fakeAPI) { api.capture = someCapture(546, 307, true) })

	x.click(idSettings)
	x.click(idCapture)
	x.click(idSelect)
	require.True(t, x.d.Drag(kit.Point{X: 0.2, Y: 0.2}, kit.Point{X: 0.6, Y: 0.6}, false))
	x.u.takeRedraw()

	x.u.Idle(context.Background())
	assert.False(t, x.u.takeRedraw())
	assert.False(t, x.u.scene.Picture.Selection.Empty(), "the drag is still held")
	assert.Empty(t, x.api.areas)

	later := tracking()
	later.Elapsed += time.Minute
	x.api.snap = later
	x.u.Idle(context.Background())
	assert.Equal(t, "0:26:07", x.u.st.card.Elapsed)

	x.d.Release()
	assert.Len(t, x.api.areas, 1)
}

func TestDirector(t *testing.T) {
	x := newUIUnderTest(t, nil)

	assert.False(t, x.d.Click("no such thing"))
	assert.Equal(t, kit.Point{X: x.u.scene.W, Y: x.u.scene.H}, x.d.Size())
	assert.Contains(t, x.d.IDs(), idStart)

	// A click leaves nothing lit behind.
	x.click(idSettings)

	for i := range x.u.scene.Buttons {
		assert.False(t, x.u.scene.Buttons[i].Hover)
		assert.False(t, x.u.scene.Buttons[i].Down)
	}
}

// asksForLevel is a ui whose session asks for the level, its card docked
// in a strip strip points wide (none at zero).
func asksForLevel(t *testing.T, strip float64) *uiUnderTest {
	t.Helper()

	x := newUIUnderTest(t, func(api *fakeAPI) {
		api.snap = levelNeeded()
	})

	if strip > 0 {
		dock := someDock(strip, 768)
		x.u.setDock(&dock, false)
	}

	return x
}

// The level field: shown while the session asks for the level, digits
// only, handed over with Enter or with its button, and gone once the level
// is known.
func TestUILevelField(t *testing.T) {
	x := asksForLevel(t, 0)

	require.Contains(t, x.d.IDs(), idLevel)
	require.Contains(t, x.d.IDs(), idLevelSet)

	// Nothing typed: nothing to hand over.
	x.click(idLevelSet)
	assert.Empty(t, x.api.levels)

	x.click(idLevel)
	require.True(t, x.u.st.levelField.Focused())
	assert.False(t, x.u.st.gapField.Focused())

	x.d.Type("5x8")
	assert.Equal(t, "58", x.u.st.levelField.Text(), "digits only")
	assert.Empty(t, x.api.levels, "nothing is handed over while typing")

	x.d.Type("123")
	assert.Equal(t, "581", x.u.st.levelField.Text(), "three digits at most")
	x.d.Key(kit.KeyBackspace)

	// Enter hands it over. The field keeps the text until the session
	// has answered.
	x.d.Key(kit.KeyEnter)
	assert.Equal(t, []int{58}, x.api.levels)
	assert.False(t, x.u.st.levelField.Focused())
	assert.Equal(t, "58", x.u.st.levelField.Text())
	assert.Empty(t, x.u.st.notice)

	// The session took it: the row goes, and the field is empty for the
	// next time.
	x.api.snap = percentOnly()
	x.idle()

	assert.NotContains(t, x.d.IDs(), idLevel)
	assert.NotContains(t, x.d.IDs(), idLevelSet)
	assert.Empty(t, x.u.st.levelField.Text())

	// Asked again (another character): the button hands it over too.
	x.api.snap = levelNeeded()
	x.idle()
	x.click(idLevel)
	x.d.Type("120")
	x.click(idLevelSet)

	assert.Equal(t, []int{58, 120}, x.api.levels)
	assert.False(t, x.u.st.levelField.Focused())

	// A click somewhere else takes the keyboard away and hands nothing
	// over; Escape puts back what was there.
	x.click(idLevel)
	x.d.Key(kit.KeyEnd)
	x.d.Key(kit.KeyBackspace)
	x.click(idDrawer)

	assert.Equal(t, []int{58, 120}, x.api.levels)
	assert.False(t, x.u.st.levelField.Focused())
	assert.Equal(t, "12", x.u.st.levelField.Text())

	x.click(idLevel)
	x.d.Type("9")
	x.d.Key(kit.KeyEscape)
	assert.Equal(t, "12", x.u.st.levelField.Text())
	assert.Equal(t, ViewCard, x.u.st.view)

	// Zero is no level.
	x.click(idLevel)
	x.d.Key(kit.KeyEnd)
	x.d.Key(kit.KeyBackspace)
	x.d.Key(kit.KeyBackspace)
	x.d.Type("0")
	x.d.Key(kit.KeyEnter)

	assert.Equal(t, []int{58, 120}, x.api.levels)
	assert.Empty(t, x.u.st.levelField.Text())

	// The API cannot take it: said, and the text stays to try again.
	x.api.err = &valobj.ErrTimeout{}
	x.click(idLevel)
	x.d.Type("77")
	x.d.Key(kit.KeyEnter)

	assert.Equal(t, "Could not set the level.", x.u.st.notice)
	assert.Equal(t, "77", x.u.st.levelField.Text())
	assert.Equal(t, []int{58, 120}, x.api.levels)

	// Opening a panel leaves the field, and the settings' own field
	// still works beside it.
	x.api.err = nil
	x.click(idLevel)
	x.click(idSettings)
	assert.False(t, x.u.st.levelField.Focused())

	x.edit()
	require.True(t, x.u.st.gapField.Focused())
	x.d.Key(kit.KeyBackspace)
	x.d.Key(kit.KeyBackspace)
	x.d.Type("30")
	x.d.Key(kit.KeyEnter)

	assert.Equal(t, 30, x.lastSaved().GapSeconds)
	assert.Equal(t, "77", x.u.st.levelField.Text(), "typing in one field leaves the other alone")
}

// The level can be typed on the card at every width it docks at.
func TestUILevelFieldAtEveryWidth(t *testing.T) {
	strips := []float64{112, 283, 372, 560}

	for i := range strips {
		x := asksForLevel(t, strips[i])

		x.click(idLevel)
		x.d.Type("41")
		x.click(idLevelSet)

		assert.Equal(t, []int{41}, x.api.levels, "%v", strips[i])
	}
}
