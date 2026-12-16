//go:build !darwin || !cgo

package carbon

import (
	"log/slog"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/hotkeys"
)

// newCarbon answers that there are no hotkeys here.
func newCarbon(*slog.Logger) (hotkeys.Registrar, error) {
	return nil, &valobj.ErrUnsupported{Feature: "hotkeys"}
}

func waitFor(done <-chan struct{}) {
	<-done
}

func pumpMain(d time.Duration) {
	time.Sleep(d)
}

func guiSession() bool {
	return false
}
