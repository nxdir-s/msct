package screencapturekit

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestNewAdapterOptions(t *testing.T) {
	a := NewAdapter(quietLogger())
	assert.Equal(t, DefaultTimeout, a.timeout)
	assert.Equal(t, ResolutionBest, a.resolution)
	assert.Equal(t, MethodScreenshot, a.method)

	a = NewAdapter(quietLogger(),
		WithTimeout(time.Second), WithTimeout(-1),
		WithResolution(ResolutionNominal), WithResolution(0),
		WithMethod(MethodWindowList), WithMethod(9),
	)
	assert.Equal(t, time.Second, a.timeout)
	assert.Equal(t, ResolutionNominal, a.resolution)
	assert.Equal(t, MethodWindowList, a.method)
}

func TestWindowStopsOnACancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	a := NewAdapter(quietLogger())

	_, err := a.Window(ctx, 1)
	assert.ErrorIs(t, err, context.Canceled)
	require.NoError(t, a.Close())
}
