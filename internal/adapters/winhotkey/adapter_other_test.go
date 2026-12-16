//go:build !windows

package winhotkey

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// TestStartIsUnsupportedHere: off Windows there are no hotkeys to register;
// Start says so through the API and answers *valobj.ErrUnsupported.
func TestStartIsUnsupportedHere(t *testing.T) {
	api := &fakeAPI{settings: entity.DefaultSettings(), status: valobj.HotkeyStatus{Supported: true}}
	adapter := NewAdapter(quiet(), api, &fakeWindows{})

	var unsupported *valobj.ErrUnsupported

	require.ErrorAs(t, adapter.Start(context.Background()), &unsupported)
	assert.Equal(t, valobj.HotkeyStatus{}, api.reported(), "reported unsupported")
	require.NoError(t, adapter.Stop(), "nothing was started")
}
