//go:build !windows

package win32

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestEveryCallIsUnsupportedHere(t *testing.T) {
	ctx := context.Background()
	adapter := NewAdapter(quiet())

	var unsupported *valobj.ErrUnsupported

	_, err := adapter.List(ctx)
	require.ErrorAs(t, err, &unsupported)

	_, err = adapter.Find(ctx, valobj.DefaultWindowMatch())
	require.ErrorAs(t, err, &unsupported)

	_, err = adapter.Candidates(ctx, valobj.DefaultWindowMatch())
	require.ErrorAs(t, err, &unsupported)

	_, err = adapter.Frontmost(ctx)
	require.ErrorAs(t, err, &unsupported)

	_, err = adapter.Bounds(ctx, 7)
	require.ErrorAs(t, err, &unsupported)

	_, err = adapter.Describe(ctx, 7)
	require.ErrorAs(t, err, &unsupported)

	_, err = adapter.ScreenAccess(ctx, false)
	require.ErrorAs(t, err, &unsupported)

	_, err = adapter.DisplayScale(ctx, &entity.Window{Width: 100, Height: 100})
	require.ErrorAs(t, err, &unsupported)

	require.ErrorAs(t, adapter.Raise(0), &unsupported)
	require.ErrorAs(t, adapter.Place(valobj.PointF{X: 10, Y: 10}), &unsupported)
	require.ErrorAs(t, adapter.SetActivation(true), &unsupported)

	_, err = adapter.TopLeft()
	require.ErrorAs(t, err, &unsupported)

	require.ErrorAs(t, adapter.SetText(ctx, "x"), &unsupported)
	require.ErrorAs(t, adapter.Open(ctx, t.TempDir()), &unsupported)
	require.ErrorAs(t, adapter.Alert("msct", "text", time.Second), &unsupported)
}
