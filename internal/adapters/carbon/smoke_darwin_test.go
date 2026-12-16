//go:build darwin && cgo

package carbon

import (
	"errors"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/hotkeys"
)

// The main goroutine keeps the main thread, so that TestMain can serve the
// main dispatch queue the shim hands Carbon's calls to.
func init() {
	runtime.LockOSThread()
}

// TestMain runs the tests on another goroutine and keeps the main run loop
// turning meanwhile: a hotkey is registered on the main thread, as in the
// overlay, where Ebitengine's event loop turns it.
func TestMain(m *testing.M) {
	code := make(chan int, 1)

	go func() {
		code <- m.Run()
	}()

	for {
		select {
		case c := <-code:
			os.Exit(c)
		default:
			pumpMain(20 * time.Millisecond)
		}
	}
}

// TestCarbonRegistersAndUnregisters reaches the real Carbon: a hotkey no
// one uses (Ctrl+Option+Shift+F12) is registered, registered again under
// the same id, and let go, from a goroutine that is not the main thread, as
// the adapter does. No key is pressed or sent.
func TestCarbonRegistersAndUnregisters(t *testing.T) {
	if !guiSession() {
		t.Skip("no window server session to register a hotkey in")
	}

	reg, err := newCarbon(quiet())
	require.NoError(t, err)

	key := valobj.Hotkey{Ctrl: true, Option: true, Shift: true, Key: "F12"}

	err = reg.Register(1, key)

	var taken *hotkeys.ErrTaken
	if errors.As(err, &taken) {
		require.NoError(t, reg.Close())
		t.Skip("another application has " + key.String())
	}

	require.NoError(t, err)
	require.NoError(t, reg.Register(1, key), "registering under the same id replaces it")
	require.NoError(t, reg.Unregister(1))

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, reg.Unregister(1), &platform, "it is gone")
	require.ErrorAs(t, reg.Register(maxID+1, key), &platform, "no room past the last id")

	require.NoError(t, reg.Register(2, key))
	require.NoError(t, reg.Close(), "close lets every hotkey go")
	assert.Empty(t, reg.(*carbonRegistrar).ids)
}
