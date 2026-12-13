package carbon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestWhatAPressDoes(t *testing.T) {
	tests := []struct {
		name   string
		snap   *valobj.Snapshot
		action entity.HotkeyAction
		want   []string
	}{
		{"start before the first look", nil, entity.HotkeyStart, []string{"start"}},
		{"start while stopped", &valobj.Snapshot{}, entity.HotkeyStart, []string{"start"}},
		{"pause while running", &valobj.Snapshot{Started: true}, entity.HotkeyStart, []string{"pause"}},
		{"reset", &valobj.Snapshot{Started: true}, entity.HotkeyReset, []string{"reset"}},
		{"don't log this run", &valobj.Snapshot{LogRun: true}, entity.HotkeySkip, []string{"log-run off"}},
		{"log this run again", &valobj.Snapshot{LogRun: false}, entity.HotkeySkip, []string{"log-run on"}},
		{"don't log, before the first look", nil, entity.HotkeySkip, []string{"log-run off"}},
		{"no reset on", &valobj.Snapshot{}, entity.HotkeyNoReset, []string{"no-reset on"}},
		{"no reset off", &valobj.Snapshot{NoReset: true}, entity.HotkeyNoReset, []string{"no-reset off"}},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			api := newFakeAPI()
			api.snap = tt.snap

			require.NoError(t, do(context.Background(), api, tt.action))
			assert.Equal(t, tt.want, api.noted())
		})
	}
}

func TestLogAndClickThroughAreStored(t *testing.T) {
	ctx := context.Background()
	api := newFakeAPI()
	api.settings.Opacity = 80

	// The log hotkey is the one that was the compact shape's: its key is
	// still stored under "compact", and Shift+4 is still its default.
	assert.Equal(t, entity.HotkeyAction("compact"), entity.HotkeyLog)
	assert.Equal(t, "Shift+4", entity.DefaultHotkeys()[entity.HotkeyLog])

	require.NoError(t, do(ctx, api, entity.HotkeyLog))
	assert.True(t, api.settings.LogOpen, "the drawer opens")
	assert.Equal(t, 80, api.settings.Opacity, "the other settings stay")

	require.NoError(t, do(ctx, api, entity.HotkeyLog))
	assert.False(t, api.settings.LogOpen, "and shuts")

	require.NoError(t, do(ctx, api, entity.HotkeyClickThrough))
	assert.True(t, api.settings.ClickThrough)

	require.NoError(t, do(ctx, api, entity.HotkeyClickThrough))
	assert.False(t, api.settings.ClickThrough)

	assert.Equal(t, uint64(4), api.version, "each was a store the overlay follows")

	var unknown *ErrUnknownAction

	require.ErrorAs(t, do(ctx, api, "dance"), &unknown)
	assert.Contains(t, unknown.Error(), "dance")

	// What the API refuses comes back.
	api.err = &valobj.ErrPlatform{Op: "database"}
	assert.Error(t, do(ctx, api, entity.HotkeyLog))
	assert.Error(t, do(ctx, api, entity.HotkeyReset))
}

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

func TestBindings(t *testing.T) {
	s := entity.DefaultSettings()

	got := bindings(&s)
	require.Len(t, got, 5, "No Reset has no key at first")
	assert.Equal(t, entity.HotkeyStart, got[0].action)
	assert.Equal(t, valobj.Hotkey{Shift: true, Key: "1"}, got[0].key)
	assert.Equal(t, entity.HotkeyClickThrough, got[4].action)

	s.HotkeysOn = false
	assert.Empty(t, bindings(&s))
	assert.Empty(t, bindings(nil))
}
