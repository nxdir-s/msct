//go:build !darwin || !cgo

package vision

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestReadLinesIsUnsupportedHere(t *testing.T) {
	img := valobj.Gray{Pix: make([]uint8, 16), Stride: 4, Width: 4, Height: 4}

	_, err := NewAdapter(quietLogger()).ReadLines(context.Background(), []valobj.Gray{img})

	var unsupported *valobj.ErrUnsupported
	require.ErrorAs(t, err, &unsupported)
}
