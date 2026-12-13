//go:build !darwin || !cgo

package quartz

import (
	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

func listWindows(bool) ([]entity.Window, error) {
	return nil, &valobj.ErrUnsupported{Feature: "window list"}
}

func windowBounds(uint32) (*entity.Window, error) {
	return nil, &valobj.ErrUnsupported{Feature: "window bounds"}
}

func frontmostApp() (app, error) {
	return app{}, &valobj.ErrUnsupported{Feature: "frontmost application"}
}

func screenAccess(bool) (bool, error) {
	return false, &valobj.ErrUnsupported{Feature: "screen recording permission"}
}

func displayScale(*entity.Window) (float64, error) {
	return 0, &valobj.ErrUnsupported{Feature: "display scale"}
}
