package overlay

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// working is the hotkeys as they are while the game is in front.
func working(api *fakeAPI) {
	api.hotkeys = valobj.HotkeyStatus{Supported: true, Active: true}
}

func shift(key string) valobj.Hotkey {
	return valobj.Hotkey{Shift: true, Key: key}
}

// The hotkeys are switched off and on from the settings and from their
// panel, and every key is chosen, taken away and kept.
func TestUIHotkeysPanel(t *testing.T) {
	x := newUIUnderTest(t, working)

	x.click(idSettings)
	x.click(idHotkeysOn)
	assert.False(t, x.lastSaved().HotkeysOn)
	assert.Equal(t, "Switched off", labelWith(t, x.u.scene, "Switched off").Text)

	x.click(idHotkeysOn)
	assert.True(t, x.lastSaved().HotkeysOn)

	x.click(idHotkeys)
	require.Equal(t, ViewHotkeys, x.u.st.view)
	assert.True(t, toggleByID(t, x.u.scene, idHotkeysOn).On)

	actions := entity.HotkeyActions()
	for i := range actions {
		assert.Contains(t, x.d.IDs(), hotkeyPrefix+string(actions[i]))
	}

	assert.Equal(t, "Shift+1", buttonByID(t, x.u.scene, "hotkey:start").Text)
	assert.Equal(t, textHotkeyOff, buttonByID(t, x.u.scene, "hotkey:no_reset").Text)

	// A click waits for keys, and holds the hotkeys off meanwhile.
	saves := len(x.api.saved)
	x.click("hotkey:reset")
	assert.Equal(t, entity.HotkeyReset, x.u.st.choosing)
	assert.Equal(t, textHotkeyPress, buttonByID(t, x.u.scene, "hotkey:reset").Text)
	assert.Equal(t, []bool{true}, x.api.holds)

	// A plain letter is no hotkey: the word says what is.
	x.d.Press(valobj.Hotkey{Key: "R"})
	assert.Equal(t, hotkeyBadKeys("Option"), x.u.st.notice)
	assert.Equal(t, entity.HotkeyReset, x.u.st.choosing, "still waiting")

	// Keys that make one become the action's, and the hold ends.
	x.d.Press(valobj.Hotkey{Ctrl: true, Option: true, Key: "R"})
	assert.Equal(t, entity.HotkeyAction(""), x.u.st.choosing)
	assert.Empty(t, x.u.st.notice)
	assert.Equal(t, "Ctrl+Option+R", x.lastSaved().Hotkeys[entity.HotkeyReset])
	assert.Equal(t, "Ctrl+Option+R", buttonByID(t, x.u.scene, "hotkey:reset").Text)
	assert.Equal(t, []bool{true, false}, x.api.holds)
	assert.Len(t, x.api.saved, saves+1)

	// One key, one job: the key moves, and the action that had it has none.
	x.click("hotkey:no_reset")
	x.d.Press(shift("1"))
	assert.Equal(t, "Shift+1", x.lastSaved().Hotkeys[entity.HotkeyNoReset])
	assert.Empty(t, x.lastSaved().Hotkeys[entity.HotkeyStart])

	// Esc keeps the key; Backspace takes it away; a second click stops.
	x.click("hotkey:compact")
	saves = len(x.api.saved)
	x.d.Key(kit.KeyEscape)
	assert.Equal(t, entity.HotkeyAction(""), x.u.st.choosing)
	assert.Equal(t, ViewHotkeys, x.u.st.view, "Esc ends the wait, not the panel")
	assert.Len(t, x.api.saved, saves)

	x.click("hotkey:compact")
	x.click("hotkey:compact")
	assert.Equal(t, entity.HotkeyAction(""), x.u.st.choosing)
	assert.Len(t, x.api.saved, saves)

	x.click("hotkey:compact")
	x.d.Key(kit.KeyBackspace)
	assert.Empty(t, x.lastSaved().Hotkeys[entity.HotkeyLog])
	assert.Equal(t, textHotkeyOff, buttonByID(t, x.u.scene, "hotkey:compact").Text)

	// What was stored is what the next start reads.
	again := newUIUnderTest(t, func(api *fakeAPI) { api.settings = x.api.settings })
	assert.Equal(t, x.api.settings.Hotkeys, again.u.st.settings.Hotkeys)

	// Done goes back to the settings; so does Esc.
	x.click(idDone)
	assert.Equal(t, ViewSettings, x.u.st.view)
	x.click(idHotkeys)
	x.d.Key(kit.KeyEscape)
	assert.Equal(t, ViewSettings, x.u.st.view)
}

// A key another app has is marked on its row, and where there are no
// hotkeys the panel says so.
func TestUIHotkeysTakenAndMissing(t *testing.T) {
	x := newUIUnderTest(t, func(api *fakeAPI) {
		api.hotkeys = valobj.HotkeyStatus{Supported: true, Active: true, Failed: []string{"skip"}}
	})

	x.click(idSettings)
	x.click(idHotkeys)
	assert.Contains(t, labelTexts(x.u.scene), textHotkeyTaken)

	none := newUIUnderTest(t, nil)
	none.click(idSettings)
	none.click(idHotkeys)
	assert.Contains(t, labelTexts(none.u.scene), textHotkeysNone)
	assert.NotContains(t, none.d.IDs(), "hotkey:start")
}

// While a field has the keyboard the hotkeys are held off, so that "!"
// types.
func TestUIHoldsTheHotkeysWhileTyping(t *testing.T) {
	x := newUIUnderTest(t, working)

	x.click(idSettings)
	x.click(idGap)
	assert.Equal(t, []bool{true}, x.api.holds)

	x.d.Key(kit.KeyEnter)
	assert.Equal(t, []bool{true, false}, x.api.holds)
}

// Click-through is switched on in the settings only with a way back, shows
// the key that ends it on the card's top row in the buttons' place, and
// goes off with the hotkey it needs.
func TestUIClickThrough(t *testing.T) {
	x := newUIUnderTest(t, working)

	x.click(idSettings)
	x.click(idClickThrough)
	assert.True(t, x.lastSaved().ClickThrough)
	assert.Equal(t, ViewCard, x.u.st.view, "clicks pass through now, so the card shows")
	assert.True(t, x.u.st.clickingThrough())
	assert.Contains(t, labelTexts(x.u.scene), "Shift+6")
	assert.Empty(t, x.d.IDs(), "nothing to click")

	// The hotkey stores it off; the overlay reads that and the key goes.
	x.api.store(func(s *entity.Settings) { s.ClickThrough = false })
	x.idle()
	assert.False(t, x.u.st.clickingThrough())
	assert.NotContains(t, labelTexts(x.u.scene), "Shift+6")
	assert.Contains(t, x.d.IDs(), idStart)

	// The hotkey stores it on again, from the settings: the card shows.
	x.click(idSettings)
	x.api.store(func(s *entity.Settings) { s.ClickThrough = true })
	x.idle()
	assert.True(t, x.u.st.clickingThrough())
	assert.Equal(t, ViewCard, x.u.st.view)

	// Hotkeys switched off: no way back, so click-through goes off too.
	x.api.store(func(s *entity.Settings) { s.ClickThrough = false })
	x.idle()
	x.click(idSettings)
	x.api.store(func(s *entity.Settings) { s.ClickThrough = true })
	x.idle()
	assert.Empty(t, x.d.IDs(), "the card has nothing to click while clicks pass through")

	// The settings, opened all the same (the hotkeys' own way is not
	// there in a test).
	x.u.show(context.Background(), ViewSettings)
	x.u.layout()
	x.click(idHotkeysOn)
	assert.False(t, x.lastSaved().HotkeysOn)
	assert.False(t, x.lastSaved().ClickThrough)

	// Without hotkeys the switch is not there; the row says why.
	assert.NotContains(t, x.d.IDs(), idClickThrough)
	assert.Contains(t, labelTexts(x.u.scene), textThroughNeedKey)
}

// Click-through stays off at the start unless its hotkey is there, and goes
// off when another app has its hotkey.
func TestUIClickThroughAtTheStart(t *testing.T) {
	kept := newUIUnderTest(t, func(api *fakeAPI) {
		working(api)
		api.settings.ClickThrough = true
	})
	assert.True(t, kept.u.st.clickingThrough())
	assert.Empty(t, kept.api.saved)

	off := newUIUnderTest(t, func(api *fakeAPI) {
		working(api)
		api.settings.ClickThrough, api.settings.HotkeysOn = true, false
	})
	assert.False(t, off.lastSaved().ClickThrough)
	assert.False(t, off.u.st.clickingThrough())

	unbound := newUIUnderTest(t, func(api *fakeAPI) {
		working(api)
		api.settings.ClickThrough = true
		api.settings.Hotkeys = entity.DefaultHotkeys()
		api.settings.Hotkeys[entity.HotkeyClickThrough] = ""
	})
	assert.False(t, unbound.lastSaved().ClickThrough)

	// Its hotkey taken by another app once msct runs: off, and a word.
	taken := newUIUnderTest(t, func(api *fakeAPI) {
		working(api)
		api.settings.ClickThrough = true
	})
	taken.api.hotkeys.Failed = []string{string(entity.HotkeyClickThrough)}
	taken.idle()
	assert.False(t, taken.lastSaved().ClickThrough)
	assert.False(t, taken.u.st.clickingThrough())
	assert.Contains(t, taken.u.st.notice, "another app has its hotkey")

	// Taking away its key in the hotkeys panel turns it off with it.
	key := newUIUnderTest(t, func(api *fakeAPI) {
		working(api)
		api.settings.ClickThrough = true
	})
	key.api.store(func(s *entity.Settings) { s.ClickThrough = false })
	key.idle()
	key.click(idSettings)
	key.click(idHotkeys)
	key.click("hotkey:click_through")
	key.d.Key(kit.KeyDelete)
	assert.Empty(t, key.lastSaved().Hotkeys[entity.HotkeyClickThrough])
	assert.False(t, key.lastSaved().ClickThrough)
}

// A store by someone else (the log hotkey) opens and shuts the drawer
// without losing what is being typed. On a narrow card, which has no
// drawer, each store opens the full log or goes back to the card.
func TestUIReadsSettingsStoredElsewhere(t *testing.T) {
	x := newUIUnderTest(t, working)

	x.api.store(func(s *entity.Settings) { s.LogOpen = true })
	x.idle()
	assert.True(t, x.u.st.settings.LogOpen)
	assert.Contains(t, x.d.IDs(), idDrawerClose)

	x.click(idSettings)
	x.edit()
	x.d.Type("9")

	x.api.store(func(s *entity.Settings) { s.LogOpen, s.GapSeconds = false, 30 })
	x.idle()
	assert.False(t, x.u.st.settings.LogOpen)
	assert.Equal(t, "159", x.u.st.gapField.Text(), "the field being typed into keeps its text")

	x.d.Key(kit.KeyEnter)
	assert.Equal(t, 159, x.lastSaved().GapSeconds)
	assert.False(t, x.lastSaved().LogOpen, "the store from elsewhere is kept")

	x.click(idDone)

	narrow := someDock(112, 768)
	x.u.setDock(&narrow, false)
	assert.Contains(t, x.d.IDs(), idMore)
	assert.NotContains(t, x.d.IDs(), idDrawer, "no tab on a narrow card")

	x.api.store(func(s *entity.Settings) { s.LogOpen = !s.LogOpen })
	x.idle()
	assert.Equal(t, ViewLog, x.u.st.view)

	x.api.store(func(s *entity.Settings) { s.LogOpen = !s.LogOpen })
	x.idle()
	assert.Equal(t, ViewCard, x.u.st.view)

	// The narrow card's one button opens the settings.
	x.click(idMore)
	assert.Equal(t, ViewSettings, x.u.st.view)
}

func TestComboKeys(t *testing.T) {
	assert.Equal(t, "1", comboKey("Digit1"))
	assert.Equal(t, "A", comboKey("A"))
	assert.Equal(t, "F12", comboKey("F12"))
	assert.Empty(t, comboKey("Tab"))
	assert.Empty(t, comboKey("F13"))
	assert.True(t, modifierKey("ShiftLeft"))
	assert.True(t, modifierKey("MetaRight"))
	assert.False(t, modifierKey("S"))
}

// On Windows the Option modifier is Alt: every place that shows a key says
// so, and the settings keep storing it as Option.
func TestOptionKeyName(t *testing.T) {
	x := newUIUnderTest(t, func(api *fakeAPI) {
		working(api)
		api.settings.Hotkeys = entity.DefaultHotkeys()
		api.settings.Hotkeys[entity.HotkeyStart] = "Option+1"
		api.settings.Hotkeys[entity.HotkeyClickThrough] = "Ctrl+Option+T"
	})
	x.u.st.optionKey = "Alt"

	x.click(idSettings)
	assert.Contains(t, labelTexts(x.u.scene), "Alt+1 starts and pauses, and more")
	assert.Contains(t, labelTexts(x.u.scene), "Clicks pass through (Ctrl+Alt+T stops it)")

	x.click(idHotkeys)
	assert.Equal(t, "Alt+1", buttonByID(t, x.u.scene, "hotkey:start").Text)
	assert.Equal(t, "Ctrl+Alt+T", buttonByID(t, x.u.scene, "hotkey:click_through").Text)

	x.click("hotkey:reset")
	x.d.Press(valobj.Hotkey{Key: "R"})
	assert.Equal(t, "Use Ctrl, Alt or Shift with a number or a letter, or an F key.", x.u.st.notice)

	x.d.Press(valobj.Hotkey{Ctrl: true, Option: true, Shift: true, Key: "R"})
	assert.Equal(t, "Ctrl+Option+Shift+R", x.lastSaved().Hotkeys[entity.HotkeyReset], "stored as ever")
	assert.Equal(t, "Ctrl+Alt+Shift+R", buttonByID(t, x.u.scene, "hotkey:reset").Text)
}

// Without a name of its own the Option modifier is called Option, as on the
// Mac; NewOverlay starts with that name and WithOptionKeyName changes it.
func TestOptionKeyNameDefault(t *testing.T) {
	x := newUIUnderTest(t, working)

	x.click(idSettings)
	x.click(idHotkeys)
	x.click("hotkey:reset")
	x.d.Press(valobj.Hotkey{Key: "R"})
	assert.Equal(t, "Use Ctrl, Option or Shift with a number or a letter, or an F key.", x.u.st.notice)

	x.d.Press(valobj.Hotkey{Ctrl: true, Option: true, Key: "R"})
	assert.Equal(t, "Ctrl+Option+R", buttonByID(t, x.u.scene, "hotkey:reset").Text)

	assert.Equal(t, DefaultOptionKey, NewOverlay(newFakeAPI(), &fakeWindow{}, nil, quiet()).optionKey)
	assert.Equal(t, "Alt", NewOverlay(newFakeAPI(), &fakeWindow{}, nil, quiet(), WithOptionKeyName("Alt")).optionKey)
}

func TestShownHotkey(t *testing.T) {
	assert.Equal(t, "Ctrl+Alt+Shift+F12", shownHotkey("Ctrl+Option+Shift+F12", "Alt"))
	assert.Equal(t, "Alt+O", shownHotkey("Option+O", "Alt"), "the key O is not the modifier")
	assert.Equal(t, "Shift+1", shownHotkey("Shift+1", "Alt"))
	assert.Equal(t, "Ctrl+Option+R", shownHotkey("Ctrl+Option+R", DefaultOptionKey))
	assert.Equal(t, "Ctrl+Alt+R", shownHotkey("Option+Ctrl+R", "Alt"), "written in the usual order")
	assert.Equal(t, "not a key", shownHotkey("not a key", "Alt"))
	assert.Empty(t, shownHotkey("", "Alt"))
}
