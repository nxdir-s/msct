package pixel

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

const (
	// interBits is OpenCV's INTER_BITS: remap keeps 5 bits of a
	// coordinate's fraction, so a sampling position is rounded to 1/32 of
	// a source pixel.
	interBits int = 5
	interTab  int = 1 << interBits
)

// SampleGrid samples src bilinearly at every crossing of the source columns
// xs and the source rows ys (coordinates of pixel centres, as OpenCV counts
// them: 0 is the middle of the first pixel), treating everything outside src
// as 0. The result is len(xs) wide and len(ys) tall.
//
// It is cv2.remap(src, mx, my, cv2.INTER_LINEAR,
// borderMode=cv2.BORDER_CONSTANT, borderValue=0) with mx, my the meshgrid
// of xs and ys, which is how the digit reader draws the game's font. Like
// OpenCV's remap it rounds each coordinate to 1/32 of a pixel (half to
// even) before it weighs the four neighbours.
func SampleGrid(src valobj.Plane, xs, ys []float32) valobj.Plane {
	out := NewPlane(len(xs), len(ys))

	ix := make([]int, len(xs))
	ax := make([]float32, len(xs))

	for i := range xs {
		q := fixedCoord(xs[i])
		ix[i] = q >> interBits
		ax[i] = float32(q&(interTab-1)) / float32(interTab)
	}

	for j := range ys {
		q := fixedCoord(ys[j])
		sy := q >> interBits
		ay := float32(q&(interTab-1)) / float32(interTab)
		dst := out.Pix[j*out.Stride : j*out.Stride+len(xs)]

		if sy >= src.Height || sy+1 < 0 {
			continue
		}

		var top, bottom []float32

		if sy >= 0 {
			top = src.Pix[sy*src.Stride : sy*src.Stride+src.Width]
		}

		if sy+1 < src.Height {
			bottom = src.Pix[(sy+1)*src.Stride : (sy+1)*src.Stride+src.Width]
		}

		for i := range xs {
			sx := ix[i]
			if sx >= src.Width || sx+1 < 0 {
				continue
			}

			var v0, v1, v2, v3 float32

			if sx >= 0 {
				if top != nil {
					v0 = top[sx]
				}

				if bottom != nil {
					v2 = bottom[sx]
				}
			}

			if sx+1 < src.Width {
				if top != nil {
					v1 = top[sx+1]
				}

				if bottom != nil {
					v3 = bottom[sx+1]
				}
			}

			// OpenCV's table of weights is float: (1-ay)(1-ax),
			// (1-ay)ax, ay(1-ax), ay ax. The conversions keep
			// the compiler from fusing a multiply and an add.
			w0 := float32((1 - ay) * (1 - ax[i]))
			w1 := float32((1 - ay) * ax[i])
			w2 := float32(ay * (1 - ax[i]))
			w3 := float32(ay * ax[i])

			sum := float32(v0 * w0)
			sum += float32(v1 * w1)
			sum += float32(v2 * w2)
			sum += float32(v3 * w3)
			dst[i] = sum
		}
	}

	return out
}

// fixedCoord is a source coordinate in 1/32 pixels, as remap rounds it:
// cvRound(v * INTER_TAB_SIZE), held to what its 16-bit pixel index can
// carry.
func fixedCoord(v float32) int {
	limit := float64(math.MaxInt16) * float64(interTab)
	scaled := math.RoundToEven(float64(v * float32(interTab)))

	if !(scaled > -limit) {
		return -int(limit)
	}

	if scaled > limit {
		return int(limit)
	}

	return int(scaled)
}
