//go:build !windows

package win32

import (
	"log/slog"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// newDesktop is the desktop of a system that is not Windows: every call is
// *valobj.ErrUnsupported.
func newDesktop(*slog.Logger) desktop {
	return unsupported{}
}

// unsupported is the desktop everywhere but on Windows.
type unsupported struct{}

func (unsupported) windows() ([]uintptr, error) {
	return nil, &valobj.ErrUnsupported{Feature: "window list"}
}

func (unsupported) shell() (uintptr, error) {
	return 0, &valobj.ErrUnsupported{Feature: "shell window"}
}

func (unsupported) foreground() (uintptr, error) {
	return 0, &valobj.ErrUnsupported{Feature: "foreground window"}
}

func (unsupported) visible(uintptr) bool {
	return false
}

func (unsupported) window(uintptr) (windowFacts, error) {
	return windowFacts{}, &valobj.ErrUnsupported{Feature: "window bounds"}
}

func (unsupported) exePath(uint32) (string, error) {
	return "", &valobj.ErrUnsupported{Feature: "process path"}
}

func (unsupported) versionInfo(string) ([]byte, error) {
	return nil, &valobj.ErrUnsupported{Feature: "version resource"}
}

func (unsupported) monitors() ([]monitorFacts, error) {
	return nil, &valobj.ErrUnsupported{Feature: "display list"}
}

func (unsupported) awareness(uintptr) (awareness, error) {
	return awareness{}, &valobj.ErrUnsupported{Feature: "DPI awareness"}
}

func (unsupported) setAwareness() error {
	return &valobj.ErrUnsupported{Feature: "DPI awareness"}
}

func screenAccess() (bool, error) {
	return false, &valobj.ErrUnsupported{Feature: "screen access"}
}
