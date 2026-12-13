//go:build darwin && cgo

package screencapturekit

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// missingWindow is a window id the window server has not handed out.
const missingWindow uint32 = 0xfffffff0

// TestWindowThatIsGone reaches the real shim. Without the Screen Recording
// permission the adapter answers *valobj.ErrNoPermission before it asks
// ScreenCaptureKit anything, and the test skips itself. The capture of a
// real window is tested in tools/doctor, which may use the window list.
func TestWindowThatIsGone(t *testing.T) {
	methods := []Method{MethodScreenshot, MethodWindowList}

	for i := range methods {
		adapter := NewAdapter(quietLogger(), WithMethod(methods[i]))

		_, err := adapter.Window(context.Background(), missingWindow)
		require.Error(t, err)

		var denied *valobj.ErrNoPermission
		if errors.As(err, &denied) {
			require.NoError(t, adapter.Close())
			t.Skip("no Screen Recording permission: " + err.Error())
		}

		var gone *valobj.ErrNoWindow
		require.ErrorAs(t, err, &gone)

		// Close may be called twice, and the adapter used again after it.
		require.NoError(t, adapter.Close())
		require.NoError(t, adapter.Close())

		_, err = adapter.Window(context.Background(), missingWindow)
		require.ErrorAs(t, err, &gone)
		require.NoError(t, adapter.Close())
	}
}
