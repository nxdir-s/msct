//go:build !darwin || !cgo

package quartz

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestEveryCallIsUnsupportedHere(t *testing.T) {
	ctx := context.Background()
	adapter := NewAdapter(slog.New(slog.NewTextHandler(io.Discard, nil)))

	var unsupported *valobj.ErrUnsupported

	_, err := adapter.List(ctx)
	require.ErrorAs(t, err, &unsupported)

	_, err = adapter.Find(ctx, valobj.DefaultWindowMatch())
	require.ErrorAs(t, err, &unsupported)

	_, err = adapter.Frontmost(ctx)
	require.ErrorAs(t, err, &unsupported)

	_, err = adapter.Bounds(ctx, 7)
	require.ErrorAs(t, err, &unsupported)

	_, err = adapter.ScreenAccess(ctx, false)
	require.ErrorAs(t, err, &unsupported)

	_, err = adapter.DisplayScale(ctx, &entity.Window{})
	require.ErrorAs(t, err, &unsupported)
}
