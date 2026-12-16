//go:build !windows

package gdi

import (
	"log/slog"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// newShooter is the shooter of a system that is not Windows: every call is
// *valobj.ErrUnsupported.
func newShooter(*slog.Logger) shooter {
	return unsupported{}
}

// unsupported is the shooter everywhere but on Windows.
type unsupported struct{}

func (unsupported) iconic(uintptr) bool {
	return false
}

func (unsupported) clientSize(uintptr) (size, error) {
	return size{}, &valobj.ErrUnsupported{Feature: "screen capture"}
}

func (unsupported) windowSize(uintptr) (size, error) {
	return size{}, &valobj.ErrUnsupported{Feature: "screen capture"}
}

func (unsupported) print(uintptr, size, uint32) ([]uint8, error) {
	return nil, &valobj.ErrUnsupported{Feature: "screen capture"}
}

func (unsupported) enterDPI(uintptr) (uintptr, error) {
	return 0, &valobj.ErrUnsupported{Feature: "DPI awareness"}
}

func (unsupported) leaveDPI(uintptr) error {
	return &valobj.ErrUnsupported{Feature: "DPI awareness"}
}

func (unsupported) windowDPI(uintptr) (uint32, error) {
	return 0, &valobj.ErrUnsupported{Feature: "window DPI"}
}

func (unsupported) monitorDPI(uintptr) (uint32, error) {
	return 0, &valobj.ErrUnsupported{Feature: "display DPI"}
}
