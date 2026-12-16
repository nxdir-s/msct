package winhotkey

import (
	"strconv"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The RegisterHotKey modifier flags (WinUser.h: MOD_ALT, MOD_CONTROL,
// MOD_SHIFT, MOD_NOREPEAT). Option is the Mac's name for Alt.
const (
	modAlt      uint32 = 0x0001
	modControl  uint32 = 0x0002
	modShift    uint32 = 0x0004
	modNoRepeat uint32 = 0x4000
)

// The virtual-key codes the table is built from (WinUser.h): VK_0 to VK_9
// and VK_A to VK_Z are the characters' own codes, 0x30 to 0x39 and 0x41 to
// 0x5A, and VK_F1 to VK_F12 run from 0x70 to 0x7B.
const (
	vk0  uint32 = 0x30
	vkA  uint32 = 0x41
	vkF1 uint32 = 0x70
)

// winKey is a hotkey as RegisterHotKey takes it: the virtual-key code and
// the modifier flags. name is the hotkey as the settings write it, for the
// error of a key another application has.
type winKey struct {
	code      uint32
	modifiers uint32
	name      string
}

// keyCodes is the virtual-key code of every key a hotkey may use. A
// virtual-key code names the key, not its place on the keyboard, so on a
// layout other than the American one a letter's hotkey follows the letter.
func keyCodes() map[string]uint32 {
	codes := make(map[string]uint32, 10+26+12)

	for n := range uint32(10) {
		codes[strconv.Itoa(int(n))] = vk0 + n
	}

	for n := range uint32(26) {
		codes[string(rune('A'+n))] = vkA + n
	}

	for n := range uint32(12) {
		codes["F"+strconv.Itoa(int(n)+1)] = vkF1 + n
	}

	return codes
}

// toWindows is h as RegisterHotKey takes it, always with MOD_NOREPEAT, so a
// key held down is one press. It is false for a hotkey that is not valid.
func toWindows(h valobj.Hotkey) (winKey, bool) {
	if !h.Valid() {
		return winKey{}, false
	}

	code, ok := keyCodes()[h.Key]
	if !ok {
		return winKey{}, false
	}

	key := winKey{code: code, modifiers: modNoRepeat, name: h.String()}

	if h.Ctrl {
		key.modifiers |= modControl
	}

	if h.Option {
		key.modifiers |= modAlt
	}

	if h.Shift {
		key.modifiers |= modShift
	}

	return key, true
}
