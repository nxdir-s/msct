package pixel

import (
	"math"
	"sort"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// BoxBlur is the mean of the k x k pixels around every pixel of src, the
// edge pixel repeated beyond the picture, as cv2.blur(src, (k, k),
// borderType=cv2.BORDER_REPLICATE) gives it for an 8-bit picture: the sum
// over the window, divided and rounded to the nearest whole number. k is
// odd; an even k is taken one larger.
//
// The shape finder takes its local contrast from it.
func BoxBlur(src valobj.Gray, k int) valobj.Gray {
	out := NewGray(src.Width, src.Height)
	w, h := src.Width, src.Height

	if w == 0 || h == 0 {
		return out
	}

	k = max(k, 1) | 1
	half := k / 2

	// Across: the sum of k pixels for every pixel, by adding the one that
	// comes in and taking off the one that goes out.
	sums := make([]int32, w*h)

	for y := range h {
		row := src.Pix[y*src.Stride : y*src.Stride+w]
		dst := sums[y*w : (y+1)*w]
		sum := int32(0)

		for i := -half; i <= half; i++ {
			sum += int32(row[borderIndex(i, w, BorderReplicate)])
		}

		dst[0] = sum

		for x := 1; x < w; x++ {
			sum += int32(row[borderIndex(x+half, w, BorderReplicate)]) - int32(row[borderIndex(x-half-1, w, BorderReplicate)])
			dst[x] = sum
		}
	}

	// Down, the same way, a whole row at a time.
	col := make([]int32, w)

	for i := -half; i <= half; i++ {
		row := sums[borderIndex(i, h, BorderReplicate)*w:]

		for x := range w {
			col[x] += row[x]
		}
	}

	area := int32(k * k)

	for y := range h {
		if y > 0 {
			in := sums[borderIndex(y+half, h, BorderReplicate)*w:]
			gone := sums[borderIndex(y-half-1, h, BorderReplicate)*w:]

			for x := range w {
				col[x] += in[x] - gone[x]
			}
		}

		dst := out.Pix[y*w : (y+1)*w]

		// The window's size is odd, so a mean never lies half way between
		// two whole numbers: rounding to the nearest is all there is to it.
		for x := range w {
			dst[x] = uint8((2*col[x] + area) / (2 * area))
		}
	}

	return out
}

// Contrast is src less its BoxBlur over k x k pixels, never below zero: how
// much brighter each pixel is than its surroundings, as
// cv2.subtract(src, cv2.blur(src, (k, k), borderType=cv2.BORDER_REPLICATE))
// gives it.
func Contrast(src valobj.Gray, k int) valobj.Gray {
	out := BoxBlur(src, k)

	for y := range src.Height {
		row := src.Pix[y*src.Stride : y*src.Stride+src.Width]
		dst := out.Pix[y*out.Stride : y*out.Stride+out.Width]

		for x := range row {
			if row[x] > dst[x] {
				dst[x] = row[x] - dst[x]
			} else {
				dst[x] = 0
			}
		}
	}

	return out
}

// ShareLevel is the lowest level at which the share of pic's pixels of
// columns x0 to x1 (clipped to the picture) at or below it reaches share:
// np.searchsorted(cv2.calcHist(...).cumsum(), share * total), which is how
// the shape finder asks how bright text is. OpenCV's histogram and the
// product are single precision, and so are they here. It is 0 for an empty
// part.
func ShareLevel(pic valobj.Gray, x0, x1 int, share float64) int {
	x0, x1 = max(x0, 0), min(x1, pic.Width)

	var hist [256]int

	for y := range pic.Height {
		row := pic.Pix[y*pic.Stride:]

		for x := x0; x < x1; x++ {
			hist[row[x]]++
		}
	}

	total := 0

	for i := range hist {
		total += hist[i]
	}

	need := float32(share) * float32(total)
	sum := 0

	for i := range hist {
		sum += hist[i]

		if float32(sum) >= need {
			return i
		}
	}

	return len(hist)
}

// Close closes the gaps of mask (any pixel that is not zero is set) with a
// k x k square: every set pixel is spread over the square, then the spread
// is taken back, as cv2.morphologyEx(mask, cv2.MORPH_CLOSE, np.ones((k, k)))
// does. Set pixels of the result are 1.
//
// OpenCV anchors the square at k/2, so with an even k both steps reach one
// pixel further up and left than down and right, and what lies beyond the
// picture is left out of both. That is kept, because the level badge's
// boxes are measured on the result.
func Close(mask valobj.Gray, k int) valobj.Gray {
	var w Work

	return w.Close(mask, k)
}

// Percentile is the value below which q percent of values lie, taken as a
// straight line between the two nearest ones, as np.percentile(values, q)
// gives it. values is not changed. It is 0 for no values.
func Percentile(values []float32, q float64) float64 {
	if len(values) == 0 {
		return 0
	}

	sorted := make([]float32, len(values))
	copy(sorted, values)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	at := math.Min(math.Max(q, 0), 100) / 100 * float64(len(sorted)-1)
	low := int(math.Floor(at))
	high := min(low+1, len(sorted)-1)
	share := at - float64(low)

	return float64(sorted[low]) + (float64(sorted[high])-float64(sorted[low]))*share
}

// DrawScaled draws src scale times larger into a w x h picture, its top
// left corner at (tx, ty), smoothed bilinearly, with nothing around it: the
// picture pixel i reads the source position (i + 0.5 - t) / scale - 0.5. It
// is cv2.warpAffine(src, m, (w, h), flags=cv2.WARP_INVERSE_MAP |
// cv2.INTER_LINEAR, borderMode=cv2.BORDER_CONSTANT, borderValue=0) with m
// the single precision matrix [[1/scale, 0, 0.5/scale - 0.5 - tx/scale],
// [0, 1/scale, 0.5/scale - 0.5 - ty/scale]], which is how the level badge
// reader draws a digit at a scale that is not whole.
//
// Like OpenCV's warpAffine it works the source position out in whole
// 1/1024ths and keeps 1/32 of a pixel of it. That differs from SampleGrid
// only in how a position is rounded.
func DrawScaled(src valobj.Plane, scale, tx, ty float64, w, h int) valobj.Plane {
	return DrawScaledPart(src, scale, tx, ty, valobj.Rect{W: w, H: h})
}

// DrawScaledPart is the part of DrawScaled's picture inside area, pixel for
// pixel what the whole picture holds there, without drawing the rest. area
// may reach beyond the picture: it is drawn as far as it goes.
func DrawScaledPart(src valobj.Plane, scale, tx, ty float64, area valobj.Rect) valobj.Plane {
	out := NewPlane(area.W, area.H)

	if !(scale > 0) || src.Width == 0 || src.Height == 0 {
		return out
	}

	const (
		abBits  int = 10
		abScale int = 1 << abBits
	)

	step := float64(float32(1 / scale))
	offX := float64(float32(0.5/scale - 0.5 - tx/scale))
	offY := float64(float32(0.5/scale - 0.5 - ty/scale))
	round := abScale / interTab / 2

	ix := make([]int, out.Width)
	ax := make([]float32, out.Width)
	x0 := roundEven(offX*float64(abScale)) + round

	for x := range ix {
		q := (x0 + roundEven(step*float64(area.X+x)*float64(abScale))) >> (abBits - interBits)
		ix[x] = q >> interBits
		ax[x] = float32(q&(interTab-1)) / float32(interTab)
	}

	for y := range out.Height {
		q := (roundEven((step*float64(area.Y+y)+offY)*float64(abScale)) + round) >> (abBits - interBits)
		sy := q >> interBits
		ay := float32(q&(interTab-1)) / float32(interTab)

		if sy >= src.Height || sy+1 < 0 {
			continue
		}

		dst := out.Pix[y*out.Stride : y*out.Stride+out.Width]

		for x := range dst {
			sx := ix[x]
			if sx >= src.Width || sx+1 < 0 {
				continue
			}

			v0, v1 := at(src, sx, sy), at(src, sx+1, sy)
			v2, v3 := at(src, sx, sy+1), at(src, sx+1, sy+1)

			sum := float32(v0 * float32((1-ay)*(1-ax[x])))
			sum += float32(v1 * float32((1-ay)*ax[x]))
			sum += float32(v2 * float32(ay*(1-ax[x])))
			sum += float32(v3 * float32(ay*ax[x]))
			dst[x] = sum
		}
	}

	return out
}

// at is the value of p at (x, y), zero beyond the picture.
func at(p valobj.Plane, x, y int) float32 {
	if x < 0 || y < 0 || x >= p.Width || y >= p.Height {
		return 0
	}

	return p.Pix[y*p.Stride+x]
}
