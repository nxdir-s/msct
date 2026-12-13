//go:build darwin && cgo

package appkit

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#include <stdlib.h>
#include "shim_darwin.h"
*/
import "C"

import (
	"time"
	"unsafe"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

const (
	opRaise      string = "raising the overlay window"
	opPlace      string = "placing the overlay window"
	opTopLeft    string = "asking where the overlay window is"
	opState      string = "asking for the overlay window's state"
	opActivation string = "setting the activation policy"
	opAlert      string = "showing an alert"
)

// windowResult turns a shim's answer for a window call into an error.
func windowResult(code C.int, op string) error {
	switch code {
	case C.MSCT_WINDOW_OK:
		return nil
	case C.MSCT_WINDOW_NOT_MAIN_THREAD:
		return &ErrNotMainThread{Op: op}
	default:
		return &ErrNoOverlayWindow{}
	}
}

func place(topLeft valobj.PointF) error {
	return windowResult(C.msct_window_place(C.double(topLeft.X), C.double(topLeft.Y)), opPlace)
}

func topLeft() (valobj.PointF, error) {
	var x, y C.double

	if err := windowResult(C.msct_window_top_left(&x, &y), opTopLeft); err != nil {
		return valobj.PointF{}, err
	}

	return valobj.PointF{X: float64(x), Y: float64(y)}, nil
}

// windowState is what AppKit says of the overlay window. It is not part of
// a port: the tests check with it what the window calls did.
type windowState struct {
	Level     int
	Visible   bool
	Key       bool
	AppActive bool
	Frame     valobj.RectF
}

// overlayState reads the overlay window's state. Main thread only.
func overlayState() (windowState, error) {
	var st C.msct_overlay_state

	if err := windowResult(C.msct_window_state(&st), opState); err != nil {
		return windowState{}, err
	}

	return windowState{
		Level:     int(st.level),
		Visible:   st.visible != 0,
		Key:       st.key != 0,
		AppActive: st.app_active != 0,
		Frame:     valobj.RectF{X: float64(st.x), Y: float64(st.y), W: float64(st.width), H: float64(st.height)},
	}, nil
}

// raise sets the window level above aboveLayer and returns the level.
func raise(aboveLayer int) (int, error) {
	level := levelAbove(aboveLayer, int(C.msct_floating_level()))

	switch C.msct_window_raise(C.int(level)) {
	case C.MSCT_WINDOW_OK:
		return level, nil
	case C.MSCT_WINDOW_NOT_MAIN_THREAD:
		return 0, &ErrNotMainThread{Op: opRaise}
	default:
		return 0, &ErrNoOverlayWindow{}
	}
}

func setActivation(accessory bool) error {
	flag := C.int(0)
	if accessory {
		flag = 1
	}

	switch C.msct_set_activation(flag) {
	case C.MSCT_WINDOW_OK:
		return nil
	case C.MSCT_WINDOW_NOT_MAIN_THREAD:
		return &ErrNotMainThread{Op: opActivation}
	default:
		return &valobj.ErrPlatform{Op: opActivation, Detail: "AppKit refused the policy"}
	}
}

func alert(title, text string, wait time.Duration) error {
	ctitle := C.CString(title)
	defer C.free(unsafe.Pointer(ctitle))

	ctext := C.CString(text)
	defer C.free(unsafe.Pointer(ctext))

	switch C.msct_alert(ctitle, ctext, C.double(wait.Seconds())) {
	case C.MSCT_WINDOW_OK:
		return nil
	case C.MSCT_WINDOW_NOT_MAIN_THREAD:
		return &ErrNotMainThread{Op: opAlert}
	default:
		return &ErrBadText{}
	}
}
