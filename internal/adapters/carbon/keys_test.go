package carbon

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

	got, ok := toCarbon(valobj.Hotkey{Shift: true, Key: "1"})
	require.True(t, ok)
	assert.Equal(t, carbonKey{code: 0x12, modifiers: modShift}, got)

	got, ok = toCarbon(valobj.Hotkey{Ctrl: true, Option: true, Key: "F12"})
	require.True(t, ok)
	assert.Equal(t, carbonKey{code: 0x6F, modifiers: modControl | modOption}, got)

	_, ok = toCarbon(valobj.Hotkey{Key: "1"})
	assert.False(t, ok, "a plain number is no hotkey")
}
