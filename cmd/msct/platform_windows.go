//go:build windows

package main

import (
	"log/slog"
	"os"

	"github.com/nxdir-s/msct/internal/adapters/gdi"
	"github.com/nxdir-s/msct/internal/adapters/win32"
	"github.com/nxdir-s/msct/internal/adapters/winhotkey"
	"github.com/nxdir-s/msct/internal/adapters/winocr"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay"
	"github.com/nxdir-s/msct/internal/platformrules"
	"github.com/nxdir-s/msct/internal/ports"
)

// newPlatform is msct on Windows: the window list, the overlay's window,
// the clipboard and Explorer from win32, the capture from GDI over that
// window list, the text from Windows.Media.Ocr, and the hotkeys from
// RegisterHotKey. The window list is made first: it makes the process
// per-monitor DPI aware, which every answer after it relies on. The overlay
// calls the Option key Alt.
func newPlatform(logger *slog.Logger) *platform {
	pid := int32(os.Getpid())

	desktop := win32.NewAdapter(logger, win32.WithOwnPID(pid))

	var windows ports.Windows = desktop

	captureAdapter := gdi.NewAdapter(logger, windows)
	ocrAdapter := winocr.NewAdapter(logger)

	return &platform{
		windows:       windows,
		capture:       captureAdapter,
		recognizer:    ocrAdapter,
		overlayWindow: desktop,
		clipboard:     desktop,
		opener:        desktop,
		hotkeys: func(surface ports.API, rule func(owner string) valobj.WindowMatch) globalHotkeys {
			return winhotkey.NewAdapter(logger, surface, windows, winhotkey.WithRule(rule), winhotkey.WithOwnPID(pid))
		},
		rules:          platformrules.Adjust,
		overlayOptions: []overlay.Option{overlay.WithOptionKeyName("Alt")},
		closers:        []func() error{captureAdapter.Close, ocrAdapter.Close},
	}
}

// alert shows title and text in a system alert, which stays up for at most
// alertFor. It runs before any port is built: refused calls it when msct
// does not start.
func alert(logger *slog.Logger, title, text string) error {
	return win32.NewAdapter(logger).Alert(title, text, alertFor)
}
