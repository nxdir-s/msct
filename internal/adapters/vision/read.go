//go:build darwin && cgo

package vision

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Vision -framework CoreGraphics -framework CoreFoundation -framework Foundation
#include <stdlib.h>
#include "shim_darwin.h"
*/
import "C"

import (
	"strings"
	"time"
	"unsafe"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// readLine reads the one line of text in img.
func readLine(img *valobj.Gray, timeout time.Duration) (string, error) {
	// The shim wants whole rows; the last row of a Gray may stop at Width.
	pix := img.Pix
	if need := img.Stride * img.Height; len(pix) < need {
		pix = make([]uint8, need)
		copy(pix, img.Pix)
	}

	var raw C.msct_reading

	C.msct_read_line((*C.uint8_t)(unsafe.Pointer(&pix[0])), C.int(img.Width), C.int(img.Height), C.int(img.Stride),
		C.double(timeout.Seconds()), &raw)

	switch raw.status {
	case C.MSCT_READ_OK:
	case C.MSCT_READ_TIMEOUT:
		return "", &valobj.ErrTimeout{Op: opRead, After: timeout}
	default:
		return "", &valobj.ErrPlatform{Op: opRead, Code: int(raw.code), Detail: C.GoString(&raw.detail[0])}
	}

	defer C.free(unsafe.Pointer(raw.text))

	return strings.TrimSpace(C.GoString(raw.text)), nil
}
