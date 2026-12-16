package winhotkey

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestKeyCodes(t *testing.T) {
	keys := valobj.HotkeyKeys()
	codes := keyCodes()
	seen := map[uint32]string{}

	// Every key a hotkey may use has a code of its own.
	for i := range keys {
		code, ok := codes[keys[i]]
		require.True(t, ok, keys[i])

		other, taken := seen[code]
		assert.False(t, taken, "%s and %s share a code", keys[i], other)

		seen[code] = keys[i]
	}

	assert.Len(t, codes, len(keys))

	// The SDK's codes (WinUser.h).
	for key, code := range map[string]uint32{
		"0": 0x30, "1": 0x31, "9": 0x39,
		"A": 0x41, "K": 0x4B, "Z": 0x5A,
		"F1": 0x70, "F5": 0x74, "F10": 0x79, "F11": 0x7A, "F12": 0x7B,
	} {
		assert.Equal(t, code, codes[key], key)
	}
}

func TestModifiers(t *testing.T) {
	// The SDK's flags (WinUser.h).
	assert.Equal(t, uint32(0x0001), modAlt, "MOD_ALT")
	assert.Equal(t, uint32(0x0002), modControl, "MOD_CONTROL")
	assert.Equal(t, uint32(0x0004), modShift, "MOD_SHIFT")
	assert.Equal(t, uint32(0x4000), modNoRepeat, "MOD_NOREPEAT")

	got, ok := toWindows(valobj.Hotkey{Shift: true, Key: "1"})
	require.True(t, ok)
	assert.Equal(t, winKey{code: 0x31, modifiers: modShift | modNoRepeat, name: "Shift+1"}, got)

	got, ok = toWindows(valobj.Hotkey{Ctrl: true, Option: true, Key: "F12"})
	require.True(t, ok)
	assert.Equal(t, winKey{code: 0x7B, modifiers: modControl | modAlt | modNoRepeat, name: "Ctrl+Option+F12"}, got)

	got, ok = toWindows(valobj.Hotkey{Ctrl: true, Option: true, Shift: true, Key: "K"})
	require.True(t, ok)
	assert.Equal(t, uint32(0x4007), got.modifiers)

	got, ok = toWindows(valobj.Hotkey{Key: "F5"})
	require.True(t, ok, "an F key needs no modifier")
	assert.Equal(t, winKey{code: 0x74, modifiers: modNoRepeat, name: "F5"}, got)

	_, ok = toWindows(valobj.Hotkey{Key: "1"})
	assert.False(t, ok, "a plain number is no hotkey")

	_, ok = toWindows(valobj.Hotkey{Ctrl: true, Key: "Esc"})
	assert.False(t, ok, "a key the settings do not offer")
}
