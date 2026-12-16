//go:build !windows

package winhotkey

import (
	"log/slog"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/hotkeys"
)

// newWindows answers that there are no Windows hotkeys here.
func newWindows(*slog.Logger) (hotkeys.Registrar, error) {
	return nil, &valobj.ErrUnsupported{Feature: "hotkeys"}
}
