package overlay

import (
	"context"
	"maps"
	"strings"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// The hotkeys panel (Settings > Hotkeys): the switch, and each action's
// key, which is changed by a click on it and a press of the new keys; Esc
// keeps the key it had and Backspace takes it away. While a key is chosen
// the hotkeys are held off, so that the keys pressed reach the overlay.
const (
	// hotkeyPrefix starts the ID of an action's key button:
	// "hotkey:start".
	hotkeyPrefix string = "hotkey:"

	idHotkeys      string = "hotkeys"
	idHotkeysOn    string = "hotkeys-on"
	idClickThrough string = "click-through"

	// hotkeyBtnW is the width of a key button.
	hotkeyBtnW float64 = 112

	textHotkeysHint    string = "Click one, then press the keys you want. Backspace turns it off."
	textHotkeysAbout   string = "They work while MapleStory or msct is in front, so the same keys type as usual in every other app."
	textHotkeysNone    string = "Hotkeys are not available here: use the buttons."
	textHotkeyTaken    string = "taken"
	textHotkeysTaken   string = "A key marked taken is used by another app, so it does nothing here. Click it to choose another."
	textHotkeyOff      string = "Off"
	textHotkeyPress    string = "Press keys…"
	textThroughNeedKey string = "needs its hotkey"
)

// hotkeyBadKeys is what the panel says of keys that make no hotkey, with
// the Option modifier called option.
func hotkeyBadKeys(option string) string {
	return "Use Ctrl, " + option + " or Shift with a number or a letter, or an F key."
}

// optionName is what the Option modifier is called on screen.
func (st *state) optionName() string {
	if len(st.optionKey) == 0 {
		return DefaultOptionKey
	}

	return st.optionKey
}

// shownHotkey is a hotkey as the settings store it ("Ctrl+Option+R") as the
// overlay shows it, with the Option modifier called option ("Ctrl+Alt+R" on
// Windows). Text that is no hotkey is shown as it is.
func shownHotkey(stored, option string) string {
	key, ok := valobj.ParseHotkey(stored)
	if !ok {
		return stored
	}

	// String writes the modifiers first, each followed by the join, and
	// no key is called Option, so the one "Option+" is the modifier.
	return strings.Replace(key.String(), DefaultOptionKey+"+", option+"+", 1)
}

// keyText is a stored hotkey as this layout shows it.
func (b *builder) keyText(stored string) string {
	return shownHotkey(stored, b.st.optionName())
}

// hotkeyName is what the panel calls an action.
func hotkeyName(action entity.HotkeyAction) string {
	switch action {
	case entity.HotkeyStart:
		return "Start / Pause"
	case entity.HotkeySave:
		return "Save to log"
	case entity.HotkeyReset:
		return "Reset"
	case entity.HotkeySkip:
		return "Don't log this run"
	case entity.HotkeyLog:
		return "Map log"
	case entity.HotkeyNoReset:
		return "No Reset"
	case entity.HotkeyClickThrough:
		return "Click-through"
	default:
		return string(action)
	}
}

// choosingHint is what the panel says while the keys for action are waited
// for.
func choosingHint(action entity.HotkeyAction) string {
	return "Press the keys for " + hotkeyName(action) + ". Click it again or press Esc to keep the one it has."
}

// throughKey is the key that switches click-through off, as the settings
// store it, empty when it has none or the hotkeys are off.
func throughKey(s *entity.Settings) string {
	if !s.HotkeysOn {
		return ""
	}

	key, ok := valobj.ParseHotkey(s.Hotkey(entity.HotkeyClickThrough))
	if !ok {
		return ""
	}

	return key.String()
}

// canClickThrough is true when click-through may be on: there must be a way
// back, a hotkey that is switched on, has its key and was not refused by
// the system.
func canClickThrough(s *entity.Settings, status *valobj.HotkeyStatus) bool {
	return len(throughKey(s)) != 0 && status.Supported && !status.HasFailed(string(entity.HotkeyClickThrough))
}

// clickingThrough is true while clicks pass through the overlay. The pill
// always takes clicks: with no game in front the hotkey that would end
// click-through cannot be pressed.
func (st *state) clickingThrough() bool {
	return st.settings.ClickThrough && canClickThrough(&st.settings, &st.hotkeys) && !st.pill
}

// hotkeysSection puts the settings' hotkey rows on the scene with their
// heading at y: the switch, and a row that says the keys with the way to
// change them. It returns the y under them.
func (b *builder) hotkeysSection(y float64) float64 {
	head := b.label(side+2, y, "HOTKEYS", kit.Font{Weight: kit.SemiBold, Size: 9}, b.theme.Dim)
	b.put(head)
	y = max(y+16, head.Rect.Bottom()+3)

	b.panel(kit.Rect{X: side, Y: y, W: inner, H: 2 * settingsH}, 14)
	b.hairline(side+16, y+settingsH, side+inner-16, y+settingsH)

	mid := b.settingRow(y, "Hotkeys while the game is in front")
	b.scene.Toggles = append(b.scene.Toggles, kit.Toggle{Rect: kit.Rect{X: side + inner - 12 - 44, Y: mid - 12, W: 44, H: 24}, ID: idHotkeysOn,
		On: b.st.settings.HotkeysOn})

	fnt := kit.Font{Weight: kit.SemiBold, Size: 12}
	w := b.width("Keys", fnt) + 28
	x := side + inner - 12 - w
	mid = b.settingRowTo(y+settingsH, hotkeySummary(&b.st.settings, b.st.optionName()), x-8)
	b.button(kit.Button{Rect: kit.Rect{X: x, Y: mid - 15, W: w, H: 30}, ID: idHotkeys, Text: "Keys", Font: fnt, Radius: 10})

	return y + 2*settingsH + 12
}

// hotkeySummary is the row that says the keys in a few words, with the
// Option modifier called option.
func hotkeySummary(s *entity.Settings, option string) string {
	if !s.HotkeysOn {
		return "Switched off"
	}

	start, ok := valobj.ParseHotkey(s.Hotkey(entity.HotkeyStart))
	if !ok {
		return "Which key does what"
	}

	return shownHotkey(start.String(), option) + " starts and pauses, and more"
}

// throughRow puts the click-through row on the scene at y: its switch, or,
// while there is no way back, the words that say why there is none.
func (b *builder) throughRow(y float64) {
	key := b.keyText(throughKey(&b.st.settings))

	name := "Let clicks pass through to the game"
	if len(key) != 0 {
		name = "Clicks pass through (" + key + " stops it)"
	}

	if canClickThrough(&b.st.settings, &b.st.hotkeys) {
		mid := b.settingRow(y, name)
		b.scene.Toggles = append(b.scene.Toggles, kit.Toggle{Rect: kit.Rect{X: side + inner - 12 - 44, Y: mid - 12, W: 44, H: 24},
			ID: idClickThrough, On: b.st.settings.ClickThrough})

		return
	}

	fnt := kit.Font{Weight: kit.Regular, Size: 11}
	note := b.label(0, 0, textThroughNeedKey, fnt, b.theme.Faint).RightAligned(side + inner - 14)
	mid := b.settingRowTo(y, "Clicks pass through", note.Rect.X-8)
	b.put(note.Centered(mid))
}

// hotkeysPanel lays out the hotkeys: the switch, every action with its key,
// and what to do.
func (b *builder) hotkeysPanel() {
	s := &b.st.settings
	b.scene.W = panelW
	b.title(panelW, "Hotkeys")

	y := b.paragraph(side+3, headH, inner-6, textHotkeysAbout, b.theme.Faint) + 6

	if !b.st.hotkeys.Supported {
		b.panel(kit.Rect{X: side, Y: y, W: inner, H: 2 * listRowH}, 10)
		b.paragraph(side+16, y+20, inner-32, textHotkeysNone, b.theme.Dim)
		b.scene.H = y + 2*listRowH + side

		return
	}

	actions := entity.HotkeyActions()
	rows := 1 + float64(len(actions))

	b.panel(kit.Rect{X: side, Y: y, W: inner, H: rows * settingsH}, 14)

	for i := 1; i < int(rows); i++ {
		b.hairline(side+16, y+float64(i)*settingsH, side+inner-16, y+float64(i)*settingsH)
	}

	mid := b.settingRow(y, "Hotkeys on")
	b.scene.Toggles = append(b.scene.Toggles, kit.Toggle{Rect: kit.Rect{X: side + inner - 12 - 44, Y: mid - 12, W: 44, H: 24}, ID: idHotkeysOn,
		On: s.HotkeysOn})

	fnt := kit.Font{Weight: kit.SemiBold, Size: 12}
	noteFont := kit.Font{Weight: kit.SemiBold, Size: 10.5}
	x := side + inner - 12 - hotkeyBtnW

	for i := range actions {
		row := y + float64(i+1)*settingsH
		right := x - 8

		if b.st.hotkeys.HasFailed(string(actions[i])) && len(s.Hotkey(actions[i])) != 0 {
			note := b.label(0, 0, textHotkeyTaken, noteFont, b.theme.Bad).RightAligned(right)
			b.put(note.Centered(row + settingsH/2))
			right = note.Rect.X - 8
		}

		mid = b.settingRowTo(row, hotkeyName(actions[i]), right)

		text, kind := s.Hotkey(actions[i]), kit.ButtonSecondary

		switch {
		case b.st.choosing == actions[i]:
			text, kind = textHotkeyPress, kit.ButtonPrimary
		case len(text) == 0:
			text = textHotkeyOff
		default:
			text = b.keyText(text)
		}

		b.button(kit.Button{Rect: kit.Rect{X: x, Y: mid - 15, W: hotkeyBtnW, H: 30}, ID: hotkeyPrefix + string(actions[i]),
			Text: b.elide(text, fnt, hotkeyBtnW-12), Kind: kind, Font: fnt, Radius: 10})
	}

	y += rows*settingsH + 10

	hint := textHotkeysHint

	switch {
	case len(b.st.choosing) != 0:
		hint = choosingHint(b.st.choosing)
	case len(b.st.hotkeys.Failed) != 0 && s.HotkeysOn:
		hint = textHotkeysTaken
	}

	y = b.paragraph(side+3, y, inner-6, hint, b.theme.Faint)

	if len(b.st.notice) != 0 {
		y = b.paragraph(side+3, y+4, inner-6, b.st.notice, b.theme.Warn)
	}

	b.scene.H = y + side
}

// hotkeyAction is the action whose key button is called id, false for any
// other ID.
func hotkeyAction(id string) (entity.HotkeyAction, bool) {
	rest, ok := strings.CutPrefix(id, hotkeyPrefix)
	if !ok {
		return "", false
	}

	actions := entity.HotkeyActions()

	for i := range actions {
		if string(actions[i]) == rest {
			return actions[i], true
		}
	}

	return "", false
}

// choose starts waiting for the keys of action, or stops when it was
// already being waited for.
func (u *ui) choose(action entity.HotkeyAction) {
	if u.st.choosing == action {
		u.st.choosing = ""
	} else {
		u.st.choosing = action
	}

	u.st.notice = ""
	u.stale = true
}

// chosen takes what was pressed while a key was waited for: Escape keeps
// the key the action has, Backspace or Delete takes it away, and keys that
// make a hotkey become its key, taken from any other action that had them
// (one key, one job). Keys that make no hotkey are turned down with a word.
// It is true when the press was taken.
func (u *ui) chosen(ctx context.Context, in Input) bool {
	action := u.st.choosing
	if len(action) == 0 {
		return false
	}

	for i := range in.Keys {
		switch in.Keys[i] {
		case kit.KeyEscape:
			u.st.choosing = ""
			u.stale = true

			return true
		case kit.KeyBackspace, kit.KeyDelete:
			u.setHotkey(ctx, action, "")

			return true
		}
	}

	for i := range in.Combos {
		key := in.Combos[i]
		if !key.Valid() {
			u.st.notice = hotkeyBadKeys(u.st.optionName())
			u.stale = true

			continue
		}

		u.setHotkey(ctx, action, key.String())

		return true
	}

	return len(in.Keys) != 0 || len(in.Chars) != 0
}

// setHotkey stores key as action's, and stops waiting.
func (u *ui) setHotkey(ctx context.Context, action entity.HotkeyAction, key string) {
	u.st.choosing = ""
	u.st.notice = ""

	u.save(ctx, func(s *entity.Settings) {
		keys := maps.Clone(s.Hotkeys)
		if keys == nil {
			keys = entity.DefaultHotkeys()
		}

		if len(key) != 0 {
			for other, k := range keys {
				if k == key && other != action {
					keys[other] = ""
				}
			}
		}

		keys[action] = key
		s.Hotkeys = keys

		if action == entity.HotkeyClickThrough && len(key) == 0 {
			// No key, no way back.
			s.ClickThrough = false
		}
	})
}

// comboKey is a hotkey's name for the key Ebitengine calls name ("A",
// "Digit1", "F5"), empty for a key no hotkey may use.
func comboKey(name string) string {
	name = strings.TrimPrefix(name, "Digit")
	keys := valobj.HotkeyKeys()

	for i := range keys {
		if keys[i] == name {
			return name
		}
	}

	return ""
}

// modifierKey is true for the keys Ebitengine calls name that only change
// another key: a hotkey being chosen waits for the key they go with.
func modifierKey(name string) bool {
	return strings.HasPrefix(name, "Shift") || strings.HasPrefix(name, "Control") || strings.HasPrefix(name, "Alt") ||
		strings.HasPrefix(name, "Meta")
}
