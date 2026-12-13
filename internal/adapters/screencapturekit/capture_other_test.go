//go:build !darwin || !cgo

package screencapturekit

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestWindowIsUnsupportedHere(t *testing.T) {
	adapter := NewAdapter(quietLogger())

	_, err := adapter.Window(context.Background(), 1)

	var unsupported *valobj.ErrUnsupported
	require.ErrorAs(t, err, &unsupported)
	require.NoError(t, adapter.Close())
}
