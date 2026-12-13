package pixel

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// DilateEllipse is, for every value of src, the largest value within an
// ellipse 2r+1 across around it, as cv2.dilate(src,
// cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (2r+1, 2r+1))) gives it for
// a float picture. What lies beyond the picture is left out. An r of zero
// or less returns a copy.
//
// OpenCV's ellipse reaches round(sqrt(r r - dy dy)) values left and right
// of the centre on the row dy away from it (halves to the even number).
// The mesos reader takes "what lies behind the digits" from it.
func DilateEllipse(src valobj.Plane, r int) valobj.Plane {
	w, h := src.Width, src.Height
	out := NewPlane(w, h)

	if w == 0 || h == 0 {
		return out
	}

	if r <= 0 {
		for y := range h {
			copy(out.Pix[y*out.Stride:(y+1)*out.Stride], src.Pix[y*src.Stride:y*src.Stride+w])
		}

		return out
	}

	// reach[dy] is how far the ellipse goes across on the rows dy above
	// and below the centre.
	reach := make([]int, r+1)

	for dy := range reach {
		reach[dy] = roundEven(float64(r) * math.Sqrt(float64(r*r-dy*dy)/float64(r*r)))
	}

	for y := range h {
		dst := out.Pix[y*out.Stride : y*out.Stride+w]

		for x := range dst {
			dst[x] = float32(math.Inf(-1))
		}
	}

	// A row's running maximum is the same for every row offset with the
	// same reach, so it is worked out once per reach and then spread to
	// the rows that far above and below.
	wide := NewPlane(w, h)
	from := 0

	for from <= r {
		to := from
		for to+1 <= r && reach[to+1] == reach[from] {
			to++
		}

		rowMax(src, wide, reach[from])

		for y := range h {
			dst := out.Pix[y*out.Stride : y*out.Stride+w]

			for dy := from; dy <= to; dy++ {
				if y-dy >= 0 {
					raise(dst, wide.Pix[(y-dy)*wide.Stride:])
				}

				if dy > 0 && y+dy < h {
					raise(dst, wide.Pix[(y+dy)*wide.Stride:])
				}
			}
		}

		from = to + 1
	}

	return out
}

// raise lifts every value of dst to the one of src at its place, where that
// is larger.
func raise(dst, src []float32) {
	for x := range dst {
		if src[x] > dst[x] {
			dst[x] = src[x]
		}
	}
}

// rowMax writes, for every value of src, the largest value up to reach
// places left or right of it on its row into dst (van Herk's two running
// maxima over blocks of 2 reach + 1).
func rowMax(src, dst valobj.Plane, reach int) {
	w := src.Width
	k := 2*reach + 1
	low := float32(math.Inf(-1))

	// The row with reach places of "nothing" either side, so every window
	// lies inside it.
	n := w + 2*reach
	padded := make([]float32, n)
	ahead := make([]float32, n)
	behind := make([]float32, n)

	for y := range src.Height {
		for i := range padded {
			padded[i] = low
		}

		copy(padded[reach:], src.Pix[y*src.Stride:y*src.Stride+w])

		for i := range padded {
			if i%k == 0 {
				ahead[i] = padded[i]
			} else {
				ahead[i] = max(ahead[i-1], padded[i])
			}
		}

		for i := n - 1; i >= 0; i-- {
			if i == n-1 || (i+1)%k == 0 {
				behind[i] = padded[i]
			} else {
				behind[i] = max(behind[i+1], padded[i])
			}
		}

		row := dst.Pix[y*dst.Stride : y*dst.Stride+w]

		for x := range row {
			row[x] = max(behind[x], ahead[x+k-1])
		}
	}
}

// ShrinkPlane shrinks src by the factors fx across and fy down, each value
// of the result averaging the source values it covers, as cv2.resize(plane,
// None, fx=fx, fy=fy, interpolation=cv2.INTER_AREA) does for a float
// picture. The result is round(Width fx) x round(Height fy). It is false
// when a factor is not in (0, 1] or the result would be empty: INTER_AREA
// does not enlarge.
//
// Unlike ResizeAreaPlane, which is told the size and takes the factor from
// it, the factor here is the one given, so the last column and row may
// cover less than a whole step of the source.
func ShrinkPlane(src valobj.Plane, fx, fy float64) (valobj.Plane, bool) {
	return ShrinkPlaneInto(src, fx, fy, nil)
}

// ShrinkPlaneInto is ShrinkPlane with the result in the memory of pix when
// pix can hold it (PlaneIn).
func ShrinkPlaneInto(src valobj.Plane, fx, fy float64, pix []float32) (valobj.Plane, bool) {
	if !(fx > 0 && fx <= 1 && fy > 0 && fy <= 1) {
		return valobj.Plane{}, false
	}

	w, h := scaledSize(src.Width, fx), scaledSize(src.Height, fy)
	if w <= 0 || h <= 0 {
		return valobj.Plane{}, false
	}

	scaleX, scaleY := 1/fx, 1/fy
	ix, iy := roundEven(scaleX), roundEven(scaleY)

	if math.Abs(scaleX-float64(ix)) < epsilon() && math.Abs(scaleY-float64(iy)) < epsilon() {
		return areaWhole(src, w, h, ix, iy, false, pix), true
	}

	return areaPlane(src, w, h, scaleX, scaleY, pix), true
}

// CrossCorr is, for every place a template fits on a picture, the sum of
// the picture's values times the template's: cv2.matchTemplate(pic, tpl,
// cv2.TM_CCORR). The result is (pic.Width - tpl.Width + 1) x (pic.Height -
// tpl.Height + 1), and the value at (x, y) is for the template's top left
// corner on the picture's (x, y). It is false when the template is empty
// or does not fit.
//
// OpenCV works the sums out through a Fourier transform; these are the
// plain sums, so the two agree to rounding and not bit for bit. The readers
// only pick the best place from them and then fit it exactly.
func CrossCorr(pic, tpl valobj.Plane) (valobj.Plane, bool) {
	return match(pic, tpl, false)
}

// SquareDiff is CrossCorr with the squared difference of the two in place
// of their product: cv2.matchTemplate(pic, tpl, cv2.TM_SQDIFF).
func SquareDiff(pic, tpl valobj.Plane) (valobj.Plane, bool) {
	return match(pic, tpl, true)
}

// match is CrossCorr (the products) or SquareDiff (the squared
// differences).
func match(pic, tpl valobj.Plane, diff bool) (valobj.Plane, bool) {
	if tpl.Width <= 0 || tpl.Height <= 0 || tpl.Width > pic.Width || tpl.Height > pic.Height {
		return valobj.Plane{}, false
	}

	out := NewPlane(pic.Width-tpl.Width+1, pic.Height-tpl.Height+1)

	for y := range out.Height {
		dst := out.Pix[y*out.Stride : y*out.Stride+out.Width]

		for x := range dst {
			sum := float64(0)

			for ty := range tpl.Height {
				a := pic.Pix[(y+ty)*pic.Stride+x : (y+ty)*pic.Stride+x+tpl.Width]
				b := tpl.Pix[ty*tpl.Stride : ty*tpl.Stride+tpl.Width]

				if diff {
					for i := range b {
						d := float64(a[i]) - float64(b[i])
						sum += d * d
					}

					continue
				}

				for i := range b {
					sum += float64(a[i]) * float64(b[i])
				}
			}

			dst[x] = float32(sum)
		}
	}

	return out, true
}

// GaussianBlurOpen is GaussianBlur with nothing beyond the edge of the
// picture: what a filter reads there is zero, as cv2.GaussianBlur(src, (0,
// 0), sigma, borderType=cv2.BORDER_CONSTANT) has it. The glyph reader blurs
// a drawn character this way, where "beyond the edge" is "no ink".
func GaussianBlurOpen(src valobj.Plane, sigma float64) valobj.Plane {
	if sigma <= 0 || src.Width == 0 || src.Height == 0 {
		return gaussian(src, sigma, 4, BorderReplicate)
	}

	// With the kernel's reach of zeros around it, the border rule is never
	// asked for anything but a zero.
	pad := (roundEven(sigma*4*2+1) | 1) / 2
	padded := NewPlane(src.Width+2*pad, src.Height+2*pad)

	for y := range src.Height {
		copy(padded.Pix[(y+pad)*padded.Stride+pad:], src.Pix[y*src.Stride:y*src.Stride+src.Width])
	}

	blurred := gaussian(padded, sigma, 4, BorderReplicate)
	out := NewPlane(src.Width, src.Height)

	for y := range src.Height {
		copy(out.Pix[y*out.Stride:(y+1)*out.Stride], blurred.Pix[(y+pad)*blurred.Stride+pad:])
	}

	return out
}
