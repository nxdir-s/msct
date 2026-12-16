//go:build !windows

package winocr

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestReadLinesIsUnsupportedHere(t *testing.T) {
	img := valobj.Gray{Pix: make([]uint8, 16), Stride: 4, Width: 4, Height: 4}
	adapter := NewAdapter(quiet())

	_, err := adapter.ReadLines(context.Background(), []valobj.Gray{img})

	var unsupported *valobj.ErrUnsupported
	require.ErrorAs(t, err, &unsupported)
	assert.NoError(t, adapter.Close(), "nothing was kept")
}
