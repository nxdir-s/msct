//go:build !darwin || !cgo

package appkit

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestEveryCallIsUnsupportedHere(t *testing.T) {
	adapter := NewAdapter(slog.New(slog.NewTextHandler(io.Discard, nil)))

	var unsupported *valobj.ErrUnsupported

	require.ErrorAs(t, adapter.Raise(0), &unsupported)
	require.ErrorAs(t, adapter.SetActivation(true), &unsupported)
	require.ErrorAs(t, adapter.Place(valobj.PointF{X: 10, Y: 20}), &unsupported)

	_, err := adapter.TopLeft()
	require.ErrorAs(t, err, &unsupported)

	require.ErrorAs(t, adapter.SetText(context.Background(), "text"), &unsupported)
	require.ErrorAs(t, adapter.Open(context.Background(), t.TempDir()), &unsupported)
}
