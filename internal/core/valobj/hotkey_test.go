package valobj

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseHotkey(t *testing.T) {
	tests := []struct {
		text string
		want Hotkey
		ok   bool
		// back is what String writes; empty for text that does not parse.
		back string
	}{
		{"Shift+1", Hotkey{Shift: true, Key: "1"}, true, "Shift+1"},
		{"Ctrl+Option+Shift+Z", Hotkey{Ctrl: true, Option: true, Shift: true, Key: "Z"}, true, "Ctrl+Option+Shift+Z"},
		{"Shift+Ctrl+K", Hotkey{Ctrl: true, Shift: true, Key: "K"}, true, "Ctrl+Shift+K"},
		{"F5", Hotkey{Key: "F5"}, true, "F5"},
		{"F12", Hotkey{Key: "F12"}, true, "F12"},
		{"Option+F1", Hotkey{Option: true, Key: "F1"}, true, "Option+F1"},
		// A plain number or letter would stop it being typed anywhere.
		{"1", Hotkey{}, false, ""},
		{"F", Hotkey{}, false, ""},
		{"", Hotkey{}, false, ""},
		{"Shift+Shift+1", Hotkey{}, false, ""},
		{"Cmd+1", Hotkey{}, false, ""},
		{"Alt+1", Hotkey{}, false, ""},
		{"Shift+", Hotkey{}, false, ""},
		{"Shift+F13", Hotkey{}, false, ""},
		{"Shift+a", Hotkey{}, false, ""},
		{"shift+1", Hotkey{}, false, ""},
		{"Shift+10", Hotkey{}, false, ""},
	}

	for i := range tests {
		tt := &tests[i]

		got, ok := ParseHotkey(tt.text)
		assert.Equal(t, tt.ok, ok, tt.text)
		assert.Equal(t, tt.want, got, tt.text)
		assert.Equal(t, tt.back, got.String(), tt.text)
	}
}

func TestHotkeyKeys(t *testing.T) {
	keys := HotkeyKeys()

	assert.Len(t, keys, 10+26+12)
	assert.Equal(t, "0", keys[0])
	assert.Equal(t, "A", keys[10])
	assert.Equal(t, "F1", keys[36])
	assert.Equal(t, "F12", keys[len(keys)-1])
}

func TestHotkeyStatusHasFailed(t *testing.T) {
	var none *HotkeyStatus

	assert.False(t, none.HasFailed("start"))

	status := &HotkeyStatus{Failed: []string{"reset"}}
	assert.True(t, status.HasFailed("reset"))
	assert.False(t, status.HasFailed("start"))
}
