package valobj

import "strings"

// Hotkey is one key with the modifiers held with it, as the settings write
// it: "Shift+1", "Ctrl+Option+K", "F5", with the Mac's names for the
// modifiers (Option, not Alt). Command is not taken, so that no hotkey can
// stand in for an application's own Command shortcut.
type Hotkey struct {
	Ctrl   bool
	Option bool
	Shift  bool
	// Key is "0" to "9", "A" to "Z" or "F1" to "F12".
	Key string
}

const (
	hotkeyCtrl   string = "Ctrl"
	hotkeyOption string = "Option"
	hotkeyShift  string = "Shift"
	hotkeyJoin   string = "+"
)

// HotkeyKeys lists every key a hotkey may use, in the order the settings
// offer them: the digits, the letters, then the F keys.
func HotkeyKeys() []string {
	keys := make([]string, 0, 10+26+12)

	for c := '0'; c <= '9'; c++ {
		keys = append(keys, string(c))
	}

	for c := 'A'; c <= 'Z'; c++ {
		keys = append(keys, string(c))
	}

	for n := 1; n <= 12; n++ {
		keys = append(keys, "F"+itoa(n))
	}

	return keys
}

// itoa writes a small whole number.
func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}

	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// isFunctionKey is true for "F1" to "F12".
func isFunctionKey(key string) bool {
	return len(key) >= 2 && key[0] == 'F' && key != "F"
}

// knownKey is true for a key a hotkey may use.
func knownKey(key string) bool {
	keys := HotkeyKeys()

	for i := range keys {
		if keys[i] == key {
			return true
		}
	}

	return false
}

// Valid is true for a hotkey msct takes: Ctrl, Option and/or Shift with a
// number or a letter, or an F key with or without them. A plain number or
// letter is never one, because it would stop that key being typed.
func (h Hotkey) Valid() bool {
	if !knownKey(h.Key) {
		return false
	}

	return h.Ctrl || h.Option || h.Shift || isFunctionKey(h.Key)
}

// String writes the hotkey as the settings store it, the modifiers in the
// order Ctrl, Option, Shift. It is empty for a hotkey that is not Valid.
func (h Hotkey) String() string {
	if !h.Valid() {
		return ""
	}

	parts := make([]string, 0, 4)

	if h.Ctrl {
		parts = append(parts, hotkeyCtrl)
	}

	if h.Option {
		parts = append(parts, hotkeyOption)
	}

	if h.Shift {
		parts = append(parts, hotkeyShift)
	}

	return strings.Join(append(parts, h.Key), hotkeyJoin)
}

// ParseHotkey reads a hotkey as String writes it. The modifiers may come in
// any order, each once. It is false for text that is not a Valid hotkey; an
// empty text, which the settings use for a hotkey switched off, is false
// too.
func ParseHotkey(text string) (Hotkey, bool) {
	if len(text) == 0 {
		return Hotkey{}, false
	}

	parts := strings.Split(text, hotkeyJoin)
	h := Hotkey{Key: parts[len(parts)-1]}

	for i := range parts[:len(parts)-1] {
		var seen *bool

		switch parts[i] {
		case hotkeyCtrl:
			seen = &h.Ctrl
		case hotkeyOption:
			seen = &h.Option
		case hotkeyShift:
			seen = &h.Shift
		default:
			return Hotkey{}, false
		}

		if *seen {
			return Hotkey{}, false
		}

		*seen = true
	}

	if !h.Valid() {
		return Hotkey{}, false
	}

	return h, true
}

// HotkeyStatus is what the hotkeys are doing, as the hotkey adapter reports
// it through ports.API and the overlay shows it.
type HotkeyStatus struct {
	// Supported is false where msct has no hotkeys (not macOS). The
	// overlay then says so instead of offering them.
	Supported bool
	// Active is true while the hotkeys are registered: the game or msct
	// is in front, they are switched on and not held.
	Active bool
	// Failed lists the actions whose key could not be registered the last
	// time they were, because another application has it.
	Failed []string
	// Held is true while the overlay holds the hotkeys off: one of its
	// text fields has the keyboard, or a new key is being chosen, so that
	// "!" can be typed and the chosen keys reach the overlay.
	Held bool
}

// HasFailed is true when action's key could not be registered.
func (s *HotkeyStatus) HasFailed(action string) bool {
	if s == nil {
		return false
	}

	for i := range s.Failed {
		if s.Failed[i] == action {
			return true
		}
	}

	return false
}
