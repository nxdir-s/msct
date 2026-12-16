//go:build windows

package winhotkey

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/hotkeys"
)

// smokeKey is a hotkey no one uses. No key is pressed or sent by these
// tests.
func smokeKey() valobj.Hotkey {
	return valobj.Hotkey{Ctrl: true, Option: true, Shift: true, Key: "F11"}
}

// onTheSystem starts a registrar over the system, or skips the test where
// its thread cannot start. It is closed at the end of the test.
func onTheSystem(t *testing.T) *registrar {
	t.Helper()

	r, err := newRegistrar(quiet(), newSystem(), waitFor)
	if err != nil {
		t.Skip("the hotkey thread cannot start here: " + err.Error())
	}

	t.Cleanup(func() {
		assert.NoError(t, r.Close())
	})

	return r
}

// registerOrSkip registers the smoke key under id, or skips the test when
// another application has it.
func registerOrSkip(t *testing.T, r *registrar, id uint32) {
	t.Helper()

	err := r.Register(id, smokeKey())

	var taken *hotkeys.ErrTaken
	if errors.As(err, &taken) {
		t.Skip("another application has " + smokeKey().String())
	}

	require.NoError(t, err)
}

// TestRegistersReplacesAndUnregisters reaches the real RegisterHotKey: the
// key is registered, registered again under the same id, and let go, from
// the test's goroutine, as the gate does.
func TestRegistersReplacesAndUnregisters(t *testing.T) {
	r := onTheSystem(t)

	registerOrSkip(t, r, 1)
	require.NoError(t, r.Register(1, smokeKey()), "registering under the same id replaces it")
	require.NoError(t, r.Unregister(1))

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, r.Unregister(1), &platform, "it is gone")
	require.ErrorAs(t, r.Register(maxID+1, smokeKey()), &platform, "no room past the last id")
}

// TestASecondRegistrarFindsTheKeyTaken: a hotkey is the whole system's,
// so a second registrar, on a thread of its own, cannot have the key the
// first has.
func TestASecondRegistrarFindsTheKeyTaken(t *testing.T) {
	first := onTheSystem(t)
	registerOrSkip(t, first, 1)

	second := onTheSystem(t)

	var taken *hotkeys.ErrTaken

	require.ErrorAs(t, second.Register(1, smokeKey()), &taken)
	assert.Equal(t, smokeKey().String(), taken.Key)

	require.NoError(t, first.Unregister(1))
	require.NoError(t, second.Register(1, smokeKey()), "free once the first let it go")
}

// TestAPostedPressArrivesOnPresses posts a WM_HOTKEY to the registrar's thread,
// as the system does for a press.
func TestAPostedPressArrivesOnPresses(t *testing.T) {
	r := onTheSystem(t)
	registerOrSkip(t, r, 3)

	require.NoError(t, r.sys.post(r.thread, message{kind: wmHotkey, wParam: 3}))

	select {
	case id := <-r.Presses():
		assert.Equal(t, uint32(3), id)
	case <-time.After(waitFor):
		t.Fatal("the press did not come")
	}
}

// TestCloseEndsTheThread: Close lets the key go and ends the thread, after
// which the key is free and nothing more can be registered.
func TestCloseEndsTheThread(t *testing.T) {
	r, err := newRegistrar(quiet(), newSystem(), waitFor)
	if err != nil {
		t.Skip("the hotkey thread cannot start here: " + err.Error())
	}

	err = r.Register(1, smokeKey())

	var taken *hotkeys.ErrTaken
	if errors.As(err, &taken) {
		require.NoError(t, r.Close())
		t.Skip("another application has " + smokeKey().String())
	}

	require.NoError(t, err)
	require.NoError(t, r.Close())
	assert.True(t, ended(r))

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, r.Register(1, smokeKey()), &platform)
	assert.Equal(t, detailEnded, platform.Detail)

	// The key is free: another registrar can have it.
	other := onTheSystem(t)
	require.NoError(t, other.Register(1, smokeKey()))
}
