package gdi

import (
	"strconv"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// frameOf makes a shot's pixels a Frame: rows of width*4 bytes with no
// padding, B, G, R, A, the top row first, as screencapturekit's are. Every
// alpha is set to 255 in place: PrintWindow leaves it 0 for most windows,
// and domain.GameWindow would take a transparent picture for an empty one.
// pix must hold exactly width*height*4 bytes; anything else is
// *valobj.ErrPlatform.
func frameOf(pix []uint8, width, height int, scale float64) (*valobj.Frame, error) {
	if width <= 0 || height <= 0 || len(pix) != width*height*4 {
		return nil, &valobj.ErrPlatform{
			Op:     opCapture,
			Detail: strconv.Itoa(len(pix)) + " bytes are not a picture of " + strconv.Itoa(width) + "x" + strconv.Itoa(height),
		}
	}

	for i := 3; i < len(pix); i += 4 {
		pix[i] = 255
	}

	return &valobj.Frame{Pix: pix, Stride: width * 4, Width: width, Height: height, Scale: scale}, nil
}

// scaleOf is Frame.Scale: the client area's width in pixels over the
// window's width in points. A DPI-aware window on a display at 150% is 1.5;
// a DPI-virtualised one, pictured in its own awareness, is 1.
func scaleOf(pixels int32, points float64) float64 {
	return float64(pixels) / points
}
