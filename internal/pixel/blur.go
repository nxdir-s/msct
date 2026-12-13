package pixel

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// Border says what a filter reads beyond the edge of a picture.
type Border uint8

const (
	// BorderReplicate repeats the edge pixel: aaaaaa|abcdefgh|hhhhhhh
	// (OpenCV's BORDER_REPLICATE).
	BorderReplicate Border = iota
	// BorderReflect101 mirrors the picture about its edge pixel:
	// gfedcb|abcdefgh|gfedcba (OpenCV's default, BORDER_REFLECT_101).
	BorderReflect101
)

// GaussianBlur smooths src with a Gaussian of standard deviation sigma, as
// cv2.GaussianBlur(src, (0, 0), sigma, borderType=...) does for a float
// picture: the kernel is round(8 sigma + 1) wide, made odd, and applied
// across and then down. A sigma of zero or less returns a copy.
//
// The digit reader softens its drawings with BorderReplicate.
func GaussianBlur(src valobj.Plane, sigma float64, border Border) valobj.Plane {
	return gaussian(src, sigma, 4, border)
}

// GaussianBlurFrame smooths the colours of f as cv2.GaussianBlur(bgr, (0,
// 0), sigma) does for an 8-bit picture: a kernel round(6 sigma + 1) wide,
// made odd, BORDER_REFLECT_101, and OpenCV's fixed-point arithmetic (the
// kernel in 1/256ths that add up to one, the result rounded once at the
// end). Alpha is set to opaque. A sigma of zero or less returns a copy.
// Only the tests' picture variants use it.
func GaussianBlurFrame(f *valobj.Frame, sigma float64) *valobj.Frame {
	if sigma <= 0 || f.Width == 0 || f.Height == 0 {
		return Copy(f)
	}

	out := NewFrame(f.Width, f.Height)
	out.Scale = f.Scale

	kernel := gaussianKernelFixed(roundEven(sigma*3*2+1)|1, sigma)
	half := len(kernel) / 2
	w, h := f.Width, f.Height

	cols := make([]int, w+2*half)

	for i := range cols {
		cols[i] = borderIndex(i-half, w, BorderReflect101)
	}

	// Across: 8 bits times 1/256ths, kept whole.
	mid := make([]uint32, w*h*3)

	for y := range h {
		row := f.Pix[y*f.Stride:]
		dst := mid[y*w*3:]

		for x := range w {
			for k := range kernel {
				sx := cols[x+k]

				for c := range 3 {
					dst[x*3+c] += kernel[k] * uint32(row[sx*4+c])
				}
			}
		}
	}

	// Down, then one rounding from 1/65536ths.
	sum := make([]uint32, w*3)

	for y := range h {
		clear(sum)

		for k := range kernel {
			row := mid[borderIndex(y+k-half, h, BorderReflect101)*w*3:]

			for i := range sum {
				sum[i] += kernel[k] * row[i]
			}
		}

		dst := out.Pix[y*out.Stride:]

		for x := range w {
			for c := range 3 {
				dst[x*4+c] = uint8(min((sum[x*3+c]+(1<<15))>>16, 255))
			}

			dst[x*4+3] = 0xff
		}
	}

	return out
}

// gaussianKernelFixed is the Gaussian kernel in 1/256ths as OpenCV makes it
// for 8-bit pictures (getGaussianKernelFixedPoint_ED): each tap rounded, the
// rounding error carried to the next, and the middle tap taking what is left
// so that the taps add up to exactly 256.
func gaussianKernelFixed(n int, sigma float64) []uint32 {
	exact := gaussianKernelExact(n, sigma)
	kernel := make([]uint32, n)
	carry := 0.0
	sum := 0

	for i := range n / 2 {
		adjusted := exact[i]*256 + carry
		tap := roundEven(adjusted)
		carry = adjusted - float64(tap)
		kernel[i], kernel[n-1-i] = uint32(tap), uint32(tap)
		sum += 2 * tap
	}

	kernel[n/2] = uint32(256 - sum)

	return kernel
}

// gaussian blurs with a kernel round(2 reach sigma + 1) wide, made odd.
func gaussian(src valobj.Plane, sigma, reach float64, border Border) valobj.Plane {
	out := NewPlane(src.Width, src.Height)

	if src.Width == 0 || src.Height == 0 {
		return out
	}

	if sigma <= 0 {
		for y := range src.Height {
			copy(out.Pix[y*out.Stride:(y+1)*out.Stride], src.Pix[y*src.Stride:y*src.Stride+src.Width])
		}

		return out
	}

	kernel := gaussianKernel(roundEven(sigma*reach*2+1)|1, sigma)
	half := len(kernel) / 2
	w, h := src.Width, src.Height

	// Across.
	mid := NewPlane(w, h)
	cols := make([]int, w+2*half)

	for i := range cols {
		cols[i] = borderIndex(i-half, w, border)
	}

	for y := range h {
		row := src.Pix[y*src.Stride : y*src.Stride+w]
		dst := mid.Pix[y*w : (y+1)*w]

		for x := range w {
			sum := float32(kernel[half] * row[x])

			for k := 1; k <= half; k++ {
				sum += float32(kernel[half+k] * (row[cols[x+half-k]] + row[cols[x+half+k]]))
			}

			dst[x] = sum
		}
	}

	// Down.
	rows := make([]int, h+2*half)

	for i := range rows {
		rows[i] = borderIndex(i-half, h, border)
	}

	for y := range h {
		dst := out.Pix[y*w : (y+1)*w]
		centre := mid.Pix[y*w : (y+1)*w]

		for x := range w {
			dst[x] = float32(kernel[half] * centre[x])
		}

		for k := 1; k <= half; k++ {
			above := mid.Pix[rows[y+half-k]*w:]
			below := mid.Pix[rows[y+half+k]*w:]
			weight := kernel[half+k]

			for x := range w {
				dst[x] += float32(weight * (above[x] + below[x]))
			}
		}
	}

	return out
}

// gaussianKernel is cv2.getGaussianKernel(n, sigma) as float32.
func gaussianKernel(n int, sigma float64) []float32 {
	exact := gaussianKernelExact(n, sigma)
	kernel := make([]float32, n)

	for i := range exact {
		kernel[i] = float32(exact[i])
	}

	return kernel
}

// gaussianKernelExact is exp(-x^2 / (2 sigma^2)) at the n taps around the
// middle, scaled to sum to one.
func gaussianKernelExact(n int, sigma float64) []float64 {
	values := make([]float64, n)
	scale := -0.5 / (sigma * sigma)
	sum := 0.0

	for i := range values {
		x := float64(i) - float64(n-1)*0.5
		values[i] = math.Exp(scale * x * x)
		sum += values[i]
	}

	for i := range values {
		values[i] /= sum
	}

	return values
}

// borderIndex is the index inside 0..n-1 that position i stands for.
func borderIndex(i, n int, border Border) int {
	if i >= 0 && i < n {
		return i
	}

	if border == BorderReplicate || n == 1 {
		if i < 0 {
			return 0
		}

		return n - 1
	}

	for i < 0 || i >= n {
		if i < 0 {
			i = -i
		} else {
			i = 2*(n-1) - i
		}
	}

	return i
}
