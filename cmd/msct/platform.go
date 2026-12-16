package main

import (
	"context"
	"log/slog"

	"github.com/nxdir-s/msct/internal/core/domain"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay"
	"github.com/nxdir-s/msct/internal/ports"
)

// platform is what msct takes from the system it runs on: the six ports
// the domain and the overlay hold, the global hotkeys, the domain's rules
// for this system, the overlay's options for this system, and what is
// closed once the engine has stopped. newPlatform builds it, in one file
// per system (platform_mac.go everywhere but Windows, platform_windows.go
// on Windows); the database is the same everywhere and is opened by serve.
type platform struct {
	windows       ports.Windows
	capture       ports.Capture
	recognizer    ports.TextRecognizer
	overlayWindow ports.OverlayWindow
	clipboard     ports.Clipboard
	opener        ports.Opener

	// hotkeys builds the global hotkeys over the API; they find the
	// game's window by rule.
	hotkeys func(surface ports.API, rule func(owner string) valobj.WindowMatch) globalHotkeys
	// rules is the domain's rules as this system needs them.
	rules func(r domain.Rules) domain.Rules
	// overlayOptions are the overlay's options on this system, after the
	// ones every system gets: the Option key's name on Windows.
	overlayOptions []overlay.Option
	// closers are closed in order once the hotkeys are let go and the
	// engine has stopped and flushed, before the database.
	closers []func() error
}

// globalHotkeys is the global hotkeys as runOverlay uses them: started
// before the overlay, stopped after it.
type globalHotkeys interface {
	Start(ctx context.Context) error
	Stop() error
}

// close closes every closer in order. It is false when one failed; each
// failure is logged.
func (p *platform) close(logger *slog.Logger) bool {
	ok := true

	for i := range p.closers {
		if err := p.closers[i](); err != nil {
			logger.Error(err.Error())

			ok = false
		}
	}

	return ok
}
