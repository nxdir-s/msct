//go:build windows

package main

import (
	"fmt"
	"log/slog"

	"github.com/nxdir-s/msct/internal/adapters/gdi"
	"github.com/nxdir-s/msct/internal/adapters/win32"
)

// newPlatform is the tool on Windows: the window list from win32 and the
// client area through GDI, as msct takes them. The window list is made
// first: it makes the process per-monitor DPI aware, as msct is.
// -resolution means nothing here, and says so when given.
func newPlatform(logger *slog.Logger, set *settings) (*platform, error) {
	if set.resolutionGiven {
		fmt.Println("-resolution is macOS only: it means nothing on Windows and is ignored")
	}

	windows := win32.NewAdapter(logger)
	shooter := gdi.NewAdapter(logger, windows)

	return &platform{windows: windows, capture: shooter, close: shooter.Close}, nil
}
