//go:build windows

package wintest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestAWindowOpensAndCloses(t *testing.T) {
	w, err := New(Spec{Title: "msct wintest", X: 100, Y: 100, Width: 240, Height: 160, Color: 0x000000FF})
	if err != nil {
		t.Skip("no window can be opened here: " + err.Error())
	}

	h := windows.HWND(w.Handle())
	assert.True(t, windows.IsWindow(h))
	assert.True(t, windows.IsWindowVisible(h))
	assert.Equal(t, uint32(w.Handle()), w.ID())

	require.NoError(t, w.Minimize())
	require.NoError(t, w.Restore())

	require.NoError(t, w.Close())
	assert.False(t, windows.IsWindow(h))
	assert.NoError(t, w.Close(), "closing again answers what the first close did")
}
