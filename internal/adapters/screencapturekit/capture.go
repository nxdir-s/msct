//go:build darwin && cgo

package screencapturekit

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework ScreenCaptureKit -framework CoreGraphics -framework CoreVideo -framework CoreFoundation -framework Foundation -framework QuartzCore
#include "shim_darwin.h"
*/
import "C"

import (
	"time"
	"unsafe"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// session holds the shim's capturer, which remembers the last window.
type session struct {
	capturer unsafe.Pointer
}

func (s *session) shot(id uint32, method Method, resolution Resolution, timeout time.Duration) (*Shot, error) {
	if s.capturer == nil {
		s.capturer = C.msct_capturer_new()
	}

	var raw C.msct_shot

	C.msct_capture(s.capturer, C.uint32_t(id), C.int(method), C.int(resolution), C.double(timeout.Seconds()), &raw)
	defer C.msct_shot_free(&raw)

	switch raw.status {
	case C.MSCT_SHOT_OK:
	case C.MSCT_SHOT_NO_PERMISSION:
		return nil, &valobj.ErrNoPermission{Permission: permission}
	case C.MSCT_SHOT_NO_WINDOW:
		return nil, &valobj.ErrNoWindow{}
	case C.MSCT_SHOT_TIMEOUT:
		return nil, &valobj.ErrTimeout{Op: opCapture, After: timeout}
	default:
		return nil, &valobj.ErrPlatform{Op: opCapture, Code: int(raw.code), Detail: C.GoString(&raw.detail[0])}
	}

	width, height, stride := int(raw.width), int(raw.height), int(raw.stride)

	// The rows are packed on the way over: the system's stride may hold
	// padding, a Frame of this adapter never does.
	src := unsafe.Slice((*uint8)(unsafe.Pointer(raw.pix)), stride*(height-1)+width*4)
	pix := make([]uint8, width*height*4)

	for y := range height {
		copy(pix[y*width*4:(y+1)*width*4], src[y*stride:y*stride+width*4])
	}

	return &Shot{
		Frame: &valobj.Frame{
			Pix:    pix,
			Stride: width * 4,
			Width:  width,
			Height: height,
			Scale:  float64(width) / float64(raw.window_width),
		},
		WindowWidth:  float64(raw.window_width),
		WindowHeight: float64(raw.window_height),
		DisplayScale: float64(raw.display_scale),
		ColorSpace:   C.GoString(&raw.color_space[0]),
		Converted:    raw.converted != 0,
		Lookup:       time.Duration(float64(raw.lookup_ms) * float64(time.Millisecond)),
		Capture:      time.Duration(float64(raw.capture_ms) * float64(time.Millisecond)),
	}, nil
}

func (s *session) close() {
	if s.capturer != nil {
		C.msct_capturer_free(s.capturer)
		s.capturer = nil
	}
}
