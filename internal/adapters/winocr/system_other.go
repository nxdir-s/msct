//go:build !windows

package winocr

import (
	"log/slog"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// newSystem is the system of a system that is not Windows: every call that
// can fail is *valobj.ErrUnsupported.
func newSystem(*slog.Logger) system {
	return unsupported{}
}

// unsupported is the system everywhere but on Windows.
type unsupported struct{}

func (unsupported) enterMTA() (uintptr, error) {
	return 0, &valobj.ErrUnsupported{Feature: "text recognition"}
}

func (unsupported) leaveMTA(uintptr) error {
	return &valobj.ErrUnsupported{Feature: "text recognition"}
}

func (unsupported) factory(string, string) (uintptr, error) {
	return 0, &valobj.ErrUnsupported{Feature: "text recognition"}
}

func (unsupported) query(uintptr, string) (uintptr, error) {
	return 0, &valobj.ErrUnsupported{Feature: "text recognition"}
}

func (unsupported) release(uintptr) {}

func (unsupported) call(string, uintptr, int, ...uintptr) error {
	return &valobj.ErrUnsupported{Feature: "text recognition"}
}

func (unsupported) get(string, uintptr, int, ...uintptr) (uintptr, error) {
	return 0, &valobj.ErrUnsupported{Feature: "text recognition"}
}

func (unsupported) rect(string, uintptr, int) (bounds, error) {
	return bounds{}, &valobj.ErrUnsupported{Feature: "text recognition"}
}

func (unsupported) newString(string) (uintptr, error) {
	return 0, &valobj.ErrUnsupported{Feature: "text recognition"}
}

func (unsupported) deleteString(uintptr) error {
	return &valobj.ErrUnsupported{Feature: "text recognition"}
}

func (unsupported) stringOf(uintptr) string {
	return ""
}

func (unsupported) write(uintptr, []byte) {}
