package pixel

import (
	"github.com/nxdir-s/msct/internal/core/valobj"
)

const (
	// hsvShift is the fixed-point precision of OpenCV's 8-bit BGR to HSV,
	// and hsvHalf what is added before the shift to round.
	hsvShift int   = 12
	hsvHalf  int32 = 1 << (hsvShift - 1)
)

// HSVPlanes is a picture as hue, saturation and value, 8 bits each, the way
// OpenCV stores them: hue in 0..179 (half degrees), saturation and value in
// 0..255.
type HSVPlanes struct {
	H valobj.Gray
	S valobj.Gray
	V valobj.Gray
}

// HSVTable holds the two division tables of OpenCV's 8-bit BGR to HSV
// conversion. Build one with NewHSVTable and keep it: it never changes.
type HSVTable struct {
	sdiv [256]int32
	hdiv [256]int32
}

// NewHSVTable builds the tables (color_hsv.simd.hpp, RGB2HSV_b): 255/i and
// 180/(6 i) in 12-bit fixed point, rounded half to even.
func NewHSVTable() *HSVTable {
	t := &HSVTable{}

	for i := 1; i < 256; i++ {
		t.sdiv[i] = int32(roundEven(float64(255<<hsvShift) / float64(i)))
		t.hdiv[i] = int32(roundEven(float64(180<<hsvShift) / (6 * float64(i))))
	}

	return t
}

// HSVColor is one colour as hue (0..179), saturation and value (0..255).
type HSVColor struct {
	H uint8
	S uint8
	V uint8
}

// Of converts one colour. It is OpenCV's portable 8-bit routine (RGB2HSV_b
// in color_hsv.simd.hpp), in the same integer arithmetic:
//
//	v = max(b, g, r), d = v - min(b, g, r)
//	s = (d * sdiv[v] + 2048) >> 12
//	h = (n * hdiv[d] + 2048) >> 12, plus 180 when negative
//
// with n = g - b when red is the brightest, b - r + 2d when green is, and
// r - g + 4d when blue is.
func (t *HSVTable) Of(b, g, r uint8) HSVColor {
	bi, gi, ri := int32(b), int32(g), int32(r)
	v := max(bi, gi, ri)
	diff := v - min(bi, gi, ri)

	var h int32

	switch {
	case v == ri:
		h = gi - bi
	case v == gi:
		h = bi - ri + 2*diff
	default:
		h = ri - gi + 4*diff
	}

	h = (h*t.hdiv[diff] + hsvHalf) >> hsvShift
	if h < 0 {
		h += 180
	}

	return HSVColor{H: uint8(h), S: uint8((diff*t.sdiv[v] + hsvHalf) >> hsvShift), V: uint8(v)}
}

// HSV converts the part of f inside area (clipped to f) as
// cv2.cvtColor(bgr, cv2.COLOR_BGR2HSV) does for 8-bit pictures. The planes
// are area-sized; they are empty when area lies outside f.
func (t *HSVTable) HSV(f *valobj.Frame, area valobj.Rect) HSVPlanes {
	area = Clip(area, f.Width, f.Height)
	out := HSVPlanes{H: NewGray(area.W, area.H), S: NewGray(area.W, area.H), V: NewGray(area.W, area.H)}

	for y := range area.H {
		src := f.Pix[(area.Y+y)*f.Stride+area.X*4:]
		hrow := out.H.Pix[y*area.W : (y+1)*area.W]
		srow := out.S.Pix[y*area.W : (y+1)*area.W]
		vrow := out.V.Pix[y*area.W : (y+1)*area.W]

		for x := range area.W {
			c := t.Of(src[x*4], src[x*4+1], src[x*4+2])
			hrow[x], srow[x], vrow[x] = c.H, c.S, c.V
		}
	}

	return out
}

// Value is the brightest of blue, green and red for every pixel of f inside
// area (clipped to f): HSV's value plane without the other two.
func Value(f *valobj.Frame, area valobj.Rect) valobj.Gray {
	area = Clip(area, f.Width, f.Height)
	out := NewGray(area.W, area.H)

	for y := range area.H {
		src := f.Pix[(area.Y+y)*f.Stride+area.X*4:]
		dst := out.Pix[y*area.W : (y+1)*area.W]

		for x := range area.W {
			dst[x] = max(src[x*4], src[x*4+1], src[x*4+2])
		}
	}

	return out
}
