//go:build windows

package overlay

import (
	"github.com/nxdir-s/msct/internal/wintest"
)

// guiSession reports whether this process can open a window: it opens a
// small test window and closes it. A process with no desktop (a service's
// session) cannot.
func guiSession() bool {
	w, err := wintest.New(wintest.Spec{Title: "msct overlay session probe", X: 0, Y: 0, Width: 8, Height: 8})
	if err != nil {
		return false
	}

	return w.Close() == nil
}
