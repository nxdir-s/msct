package vision

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestNewAdapterOptions(t *testing.T) {
	a := NewAdapter(quietLogger())
	assert.Equal(t, DefaultTimeout, a.timeout)

	a = NewAdapter(quietLogger(), WithTimeout(2*time.Second), WithTimeout(0))
	assert.Equal(t, 2*time.Second, a.timeout)
}

func TestReadLinesOfNothingIsNothing(t *testing.T) {
	lines, err := NewAdapter(quietLogger()).ReadLines(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, lines)
}

func TestReadLinesRefusesAMalformedImage(t *testing.T) {
	tests := []struct {
		name string
		img  valobj.Gray
	}{
		{"empty", valobj.Gray{}},
		{"stride below width", valobj.Gray{Pix: make([]uint8, 16), Stride: 2, Width: 4, Height: 4}},
		{"too few pixels", valobj.Gray{Pix: make([]uint8, 15), Stride: 4, Width: 4, Height: 4}},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			_, err := NewAdapter(quietLogger()).ReadLines(context.Background(), []valobj.Gray{tt.img})

			var bad *ErrBadImage
			require.ErrorAs(t, err, &bad)
			assert.Equal(t, 0, bad.Index)
		})
	}
}

func TestReadLinesStopsOnACancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	img := valobj.Gray{Pix: make([]uint8, 16), Stride: 4, Width: 4, Height: 4}

	_, err := NewAdapter(quietLogger()).ReadLines(ctx, []valobj.Gray{img})
	assert.ErrorIs(t, err, context.Canceled)
}
