//go:build !windows

package gdi

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestWindowIsUnsupportedHere(t *testing.T) {
	adapter := NewAdapter(quiet(), oneWindow(1, 800, 600))

	_, err := adapter.Window(context.Background(), 1)

	var unsupported *valobj.ErrUnsupported
	require.ErrorAs(t, err, &unsupported)

	_, err = NewAdapter(quiet(), oneWindow(1, 800, 600), WithClientOnly(false)).Shot(context.Background(), 1)
	require.ErrorAs(t, err, &unsupported)

	require.NoError(t, adapter.Close())
}
