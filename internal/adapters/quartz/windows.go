//go:build darwin && cgo

package quartz

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation -framework AppKit
#include <stdlib.h>
#include "shim_darwin.h"
*/
import "C"

import (
	"unsafe"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// listWindows asks the window server for its windows: only those on screen,
// front to back, or all of them.
func listWindows(onScreenOnly bool) ([]entity.Window, error) {
	only := C.int(0)
	if onScreenOnly {
		only = 1
	}

	var raw *C.msct_window

	count := int(C.msct_window_list(only, &raw))
	if count < 0 {
		return nil, &valobj.ErrPlatform{Op: "window list"}
	}

	defer C.free(unsafe.Pointer(raw))

	list := unsafe.Slice(raw, count)
	windows := make([]entity.Window, 0, count)

	for i := range list {
		w := &list[i]

		windows = append(windows, entity.Window{
			ID:       uint32(w.id),
			PID:      int32(w.pid),
			Owner:    C.GoString(&w.owner[0]),
			Title:    C.GoString(&w.title[0]),
			Layer:    int(w.layer),
			X:        float64(w.x),
			Y:        float64(w.y),
			Width:    float64(w.width),
			Height:   float64(w.height),
			OnScreen: w.on_screen != 0,
		})
	}

	return windows, nil
}

// windowBounds asks the window server for window id alone.
func windowBounds(id uint32) (*entity.Window, error) {
	var w C.msct_window

	switch C.msct_window_bounds(C.uint32_t(id), &w) {
	case 1:
	case 0:
		return nil, &valobj.ErrNoWindow{}
	default:
		return nil, &valobj.ErrPlatform{Op: "window bounds"}
	}

	return &entity.Window{
		ID:       uint32(w.id),
		PID:      int32(w.pid),
		Layer:    int(w.layer),
		X:        float64(w.x),
		Y:        float64(w.y),
		Width:    float64(w.width),
		Height:   float64(w.height),
		OnScreen: w.on_screen != 0,
	}, nil
}

func frontmostApp() (app, error) {
	var name [C.MSCT_TEXT_BYTES]C.char

	pid := C.msct_frontmost(&name[0], C.MSCT_TEXT_BYTES)

	return app{pid: int32(pid), name: C.GoString(&name[0])}, nil
}

func screenAccess(request bool) (bool, error) {
	ask := C.int(0)
	if request {
		ask = 1
	}

	return C.msct_screen_access(ask) != 0, nil
}

func displayScale(w *entity.Window) (float64, error) {
	scale := float64(C.msct_display_scale(C.double(w.X), C.double(w.Y), C.double(w.Width), C.double(w.Height)))
	if scale == 0 {
		return 0, &valobj.ErrPlatform{Op: "display scale", Detail: "the window is on no display"}
	}

	return scale, nil
}
