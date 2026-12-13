package pixel

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// ResizeAreaFrame resizes the colours of f inside area to w x h as
// cv2.resize(bgr, (w, h), interpolation=cv2.INTER_AREA) does for an 8-bit
// picture. Where neither side grows it is ResizeAreaGray, channel by
// channel. Where one does, OpenCV mixes the two nearest source values with
// its "area" weights (ResizeAreaAny), in fixed point: weights in 1/2048ths
// (rounded), the rows mixed in whole numbers, the columns of those mixed as
// its vector code for ARM and x86 does it, ((a >> 4) b >> 16 + (c >> 4) d >>
// 16 + 2) >> 2 (VResizeLinearVec_32s8u), which is what the potion
// fingerprints were made with. The result is opaque; it is false when area
// or the result is empty.
func ResizeAreaFrame(f *valobj.Frame, area valobj.Rect, w, h int) (*valobj.Frame, bool) {
	area = Clip(area, f.Width, f.Height)
	if w <= 0 || h <= 0 || area.W <= 0 || area.H <= 0 {
		return nil, false
	}

	out := NewFrame(w, h)

	for c := range 3 {
		ch := NewGray(area.W, area.H)

		for y := range area.H {
			src := f.Pix[(area.Y+y)*f.Stride+area.X*4:]
			dst := ch.Pix[y*ch.Stride : y*ch.Stride+area.W]

			for x := range dst {
				dst[x] = src[x*4+c]
			}
		}

		var (
			small valobj.Gray
			ok    bool
		)

		if w <= area.W && h <= area.H {
			small, ok = ResizeAreaGray(ch, w, h)
		} else {
			small, ok = growArea8(ch, w, h), true
		}

		if !ok {
			return nil, false
		}

		for y := range h {
			for x := range w {
				out.Pix[y*out.Stride+x*4+c] = small.Pix[y*small.Stride+x]
			}
		}
	}

	opaque(out)

	return out, true
}

// fixedTap is one resized position: the first of the two source positions
// it mixes, and their weights in 1/2048ths.
type fixedTap struct {
	src    int
	first  int32
	second int32
	// alone: past the last pair (OpenCV's xmax), the source value is
	// taken whole.
	alone bool
}

// fixedTaps is areaLinearTaps with OpenCV's fixed-point weights:
// saturate_cast<short>(weight * 2048) of each.
func fixedTaps(ssize, dsize int) []fixedTap {
	taps := areaLinearTaps(ssize, dsize)
	out := make([]fixedTap, dsize)
	one := float32(resizeCoefScale)

	for i := range taps {
		share := taps[i].weight
		out[i] = fixedTap{
			src:    taps[i].src,
			first:  int32(math.RoundToEven(float64((1 - share) * one))),
			second: int32(math.RoundToEven(float64(share * one))),
			alone:  taps[i].src+1 >= ssize,
		}
	}

	return out
}

// growArea8 is cv2.resize's linear "area" mode on an 8-bit plane, in
// OpenCV's fixed point (see ResizeAreaFrame).
func growArea8(src valobj.Gray, w, h int) valobj.Gray {
	xs, ys := fixedTaps(src.Width, w), fixedTaps(src.Height, h)
	rows := make([]int32, w*src.Height)
	one := int32(resizeCoefScale)

	for y := range src.Height {
		row := src.Pix[y*src.Stride : y*src.Stride+src.Width]
		dst := rows[y*w : (y+1)*w]

		for x := range dst {
			tap := xs[x]
			if tap.alone {
				dst[x] = int32(row[tap.src]) * one

				continue
			}

			dst[x] = int32(row[tap.src])*tap.first + int32(row[tap.src+1])*tap.second
		}
	}

	out := NewGray(w, h)

	for y := range h {
		tap := ys[y]
		top := rows[tap.src*w : (tap.src+1)*w]
		bottom := top

		if tap.src+1 < src.Height {
			bottom = rows[(tap.src+1)*w : (tap.src+2)*w]
		}

		dst := out.Pix[y*out.Stride : y*out.Stride+w]

		for x := range dst {
			v := (((top[x] >> 4) * tap.first) >> 16) + (((bottom[x] >> 4) * tap.second) >> 16)
			v = (v + 2) >> 2
			dst[x] = uint8(min(max(v, 0), 255))
		}
	}

	return out
}
