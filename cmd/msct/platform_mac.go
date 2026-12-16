//go:build !windows

package main

import (
	"log/slog"

	"github.com/nxdir-s/msct/internal/adapters/appkit"
	"github.com/nxdir-s/msct/internal/adapters/carbon"
	"github.com/nxdir-s/msct/internal/adapters/quartz"
	"github.com/nxdir-s/msct/internal/adapters/screencapturekit"
	"github.com/nxdir-s/msct/internal/adapters/vision"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/platformrules"
	"github.com/nxdir-s/msct/internal/ports"
)

// newPlatform is msct on macOS: the window list from quartz, the capture
// from ScreenCaptureKit, the text from Vision, the overlay's window, the
// clipboard and Finder from AppKit, and Carbon's hotkeys. It is the build
// for every system but Windows: elsewhere (Linux, or macOS without cgo)
// each port is its adapter's stub, *valobj.ErrUnsupported.
func newPlatform(logger *slog.Logger) *platform {
	captureAdapter := screencapturekit.NewAdapter(logger)
	appkitAdapter := appkit.NewAdapter(logger)

	var windows ports.Windows = quartz.NewAdapter(logger)

	return &platform{
		windows:       windows,
		capture:       captureAdapter,
		recognizer:    vision.NewAdapter(logger),
		overlayWindow: appkitAdapter,
		clipboard:     appkitAdapter,
		opener:        appkitAdapter,
		hotkeys: func(surface ports.API, rule func(owner string) valobj.WindowMatch) globalHotkeys {
			return carbon.NewAdapter(logger, surface, windows, carbon.WithRule(rule))
		},
		rules:   platformrules.Adjust,
		closers: []func() error{captureAdapter.Close},
	}
}

// alert shows title and text in a system alert, which stays up for at most
// alertFor. It runs before any port is built: refused calls it when msct
// does not start.
func alert(logger *slog.Logger, title, text string) error {
	return appkit.NewAdapter(logger).Alert(title, text, alertFor)
}
