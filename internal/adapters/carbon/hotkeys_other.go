//go:build !darwin || !cgo

package carbon

import (
	"log/slog"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// newCarbon answers that there are no hotkeys here.
func newCarbon(*slog.Logger) (registrar, error) {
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
