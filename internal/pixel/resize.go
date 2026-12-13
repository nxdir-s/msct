package pixel

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

const (
	// resizeCoefBits is OpenCV's INTER_RESIZE_COEF_BITS: the fixed-point
	// precision of an 8-bit linear resize's weights.
	resizeCoefBits  int     = 11
	resizeCoefScale int     = 1 << resizeCoefBits
	cubicA          float32 = -0.75
	areaEdge        float64 = 1e-3
)

// areaTap is one source pixel's share of one resized pixel.
type areaTap struct {
	dst    int
	src    int
	weight float32
}

// ResizeArea shrinks the colours of f by the factors fx across and fy down,
// each pixel of the result averaging the source pixels it covers, as
// cv2.resize(bgr, None, fx=fx, fy=fy, interpolation=cv2.INTER_AREA) does.
// The result is round(Width fx) x round(Height fy) and opaque. It is false
// when a factor is not in (0, 1] or the result would be empty: INTER_AREA
// does not enlarge.
func ResizeArea(f *valobj.Frame, fx, fy float64) (*valobj.Frame, bool) {
	return ResizeAreaInto(f, fx, fy, nil)
}

// ResizeAreaInto is ResizeArea with the result in the memory of pix when
// pix can hold it (FrameIn).
func ResizeAreaInto(f *valobj.Frame, fx, fy float64, pix []uint8) (*valobj.Frame, bool) {
	if !(fx > 0 && fx <= 1 && fy > 0 && fy <= 1) {
		return nil, false
	}

	w, h := scaledSize(f.Width, fx), scaledSize(f.Height, fy)
	if w <= 0 || h <= 0 {
		return nil, false
	}

	out := FrameIn(pix, w, h)
	out.Scale = f.Scale
	scaleX, scaleY := 1/fx, 1/fy
	ix, iy := roundEven(scaleX), roundEven(scaleY)

	if math.Abs(scaleX-float64(ix)) >= epsilon() || math.Abs(scaleY-float64(iy)) >= epsilon() {
		areaFrame(f, out, scaleX, scaleY)

		return out, true
	}

	for c := range 3 {
		fast, _ := areaFast8(channel(f, c), w, h, scaleX, scaleY)
		setChannel(out, c, fast)
	}

	opaque(out)

	return out, true
}

// areaFrame is areaPlane for the three colours of a frame at once, rounded
// into out: the same shares and the same sums in the same order for each
// colour, read straight from the frame's bytes. A whole window is shrunk
// this way every few seconds, and one pass over it costs a third of three.
func areaFrame(f, out *valobj.Frame, scaleX, scaleY float64) {
	w := out.Width
	xtab := areaTable(f.Width, w, scaleX)
	ytab := areaTable(f.Height, out.Height, scaleY)
	buf := make([]float32, w*3)
	sum := make([]float32, w*3)
	prev := -1

	flush := func(y int) {
		dst := out.Pix[y*out.Stride : y*out.Stride+w*4]

		for x := range w {
			dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = saturate8(sum[x*3]), saturate8(sum[x*3+1]), saturate8(sum[x*3+2]), 0xff
		}
	}

	for j := range ytab {
		beta := ytab[j].weight

		// A source row that two resized rows share comes twice in a row:
		// its sums across are the ones just made.
		if j == 0 || ytab[j].src != ytab[j-1].src {
			row := f.Pix[ytab[j].src*f.Stride : ytab[j].src*f.Stride+f.Width*4]

			clear(buf)

			// The taps come resized pixel by resized pixel, each one's
			// source pixels left to right: each pixel's sums are made from
			// zero in that order, as adding into the cleared row would.
			for k := 0; k < len(xtab); {
				dst := xtab[k].dst

				var b, g, r float32

				for ; k < len(xtab) && xtab[k].dst == dst; k++ {
					tap := &xtab[k]
					px := row[tap.src*4 : tap.src*4+3 : tap.src*4+3]

					b += float32(float32(px[0]) * tap.weight)
					g += float32(float32(px[1]) * tap.weight)
					r += float32(float32(px[2]) * tap.weight)
				}

				to := buf[dst*3 : dst*3+3 : dst*3+3]
				to[0], to[1], to[2] = b, g, r
			}
		}

		if ytab[j].dst != prev {
			if prev >= 0 {
				flush(prev)
			}

			for i := range buf {
				sum[i] = float32(beta * buf[i])
			}

			prev = ytab[j].dst

			continue
		}

		for i := range buf {
			sum[i] += float32(beta * buf[i])
		}
	}

	if prev >= 0 {
		flush(prev)
	}
}

// ResizeAreaPlane shrinks src to w x h, each value of the result averaging
// the source values it covers, as cv2.resize(plane, (w, h),
// interpolation=cv2.INTER_AREA) does for a float picture. It is false when
// the result would be empty or larger than src in either direction.
func ResizeAreaPlane(src valobj.Plane, w, h int) (valobj.Plane, bool) {
	if w <= 0 || h <= 0 || w > src.Width || h > src.Height {
		return valobj.Plane{}, false
	}

	scaleX, scaleY := float64(src.Width)/float64(w), float64(src.Height)/float64(h)
	ix, iy := roundEven(scaleX), roundEven(scaleY)

	if math.Abs(scaleX-float64(ix)) < epsilon() && math.Abs(scaleY-float64(iy)) < epsilon() {
		return areaWhole(src, w, h, ix, iy, false, nil), true
	}

	return areaPlane(src, w, h, scaleX, scaleY, nil), true
}

// epsilon is DBL_EPSILON, the test OpenCV uses for "a whole number".
func epsilon() float64 {
	return math.Nextafter(1, 2) - 1
}

// areaFast8 is OpenCV's shortcut for an 8-bit area resize by whole numbers
// (ResizeAreaFast_Invoker). src holds 8-bit values. It is false when a
// scale is not whole.
func areaFast8(src valobj.Plane, w, h int, scaleX, scaleY float64) (valobj.Plane, bool) {
	ix, iy := roundEven(scaleX), roundEven(scaleY)
	if math.Abs(scaleX-float64(ix)) >= epsilon() || math.Abs(scaleY-float64(iy)) >= epsilon() {
		return valobj.Plane{}, false
	}

	return areaWhole(src, w, h, ix, iy, true, nil), true
}

// areaWhole averages whole ix x iy blocks. With eightBit set the values are
// 8-bit integers and the 2 x 2 case rounds as OpenCV's integer code does,
// (sum + 2) >> 2. Blocks cut by the right or bottom edge average what is
// there; blocks wholly outside are zero. The result is in the memory of pix
// when pix can hold it (PlaneIn).
func areaWhole(src valobj.Plane, w, h, ix, iy int, eightBit bool, pix []float32) valobj.Plane {
	out := PlaneIn(pix, w, h)
	full := min(w, src.Width/ix)
	scale := float32(1) / float32(ix*iy)

	for dy := range h {
		sy0 := dy * iy
		if sy0 >= src.Height {
			continue
		}

		dst := out.Pix[dy*out.Stride:]
		whole := sy0+iy <= src.Height
		done := 0

		if whole {
			done = full

			for dx := range full {
				sum := float32(0)

				for ky := range iy {
					row := src.Pix[(sy0+ky)*src.Stride+dx*ix:]

					for kx := range ix {
						sum += row[kx]
					}
				}

				if eightBit && ix == 2 && iy == 2 {
					dst[dx] = float32((int(sum) + 2) >> 2)
				} else {
					dst[dx] = float32(sum * scale)
				}
			}
		}

		for dx := done; dx < w; dx++ {
			sx0 := dx * ix
			if sx0 >= src.Width {
				continue
			}

			sum, count := float32(0), 0

			for ky := 0; ky < iy && sy0+ky < src.Height; ky++ {
				row := src.Pix[(sy0+ky)*src.Stride:]

				for kx := 0; kx < ix && sx0+kx < src.Width; kx++ {
					sum += row[sx0+kx]
					count++
				}
			}

			dst[dx] = sum / float32(count)
		}
	}

	return out
}

// areaPlane is OpenCV's general area resize (ResizeArea_Invoker): a table of
// shares along each axis, rows weighed into a running sum in float32. The
// result is in the memory of pix when pix can hold it (PlaneIn).
func areaPlane(src valobj.Plane, w, h int, scaleX, scaleY float64, pix []float32) valobj.Plane {
	out := PlaneIn(pix, w, h)
	xtab := areaTable(src.Width, w, scaleX)
	ytab := areaTable(src.Height, h, scaleY)
	buf := make([]float32, w)
	sum := make([]float32, w)
	prev := -1

	for j := range ytab {
		beta := ytab[j].weight

		// A source row that two resized rows share comes twice in a row:
		// its sums across are the ones just made (as in areaFrame).
		if j == 0 || ytab[j].src != ytab[j-1].src {
			row := src.Pix[ytab[j].src*src.Stride:]

			clear(buf)

			// Each resized value's sum made from zero, its sources left
			// to right, as adding into the cleared row would.
			for k := 0; k < len(xtab); {
				dst := xtab[k].dst
				acc := float32(0)

				for ; k < len(xtab) && xtab[k].dst == dst; k++ {
					acc += float32(row[xtab[k].src] * xtab[k].weight)
				}

				buf[dst] = acc
			}
		}

		if ytab[j].dst != prev {
			if prev >= 0 {
				copy(out.Pix[prev*out.Stride:prev*out.Stride+w], sum)
			}

			for dx := range buf {
				sum[dx] = float32(beta * buf[dx])
			}

			prev = ytab[j].dst

			continue
		}

		for dx := range buf {
			sum[dx] += float32(beta * buf[dx])
		}
	}

	if prev >= 0 {
		copy(out.Pix[prev*out.Stride:prev*out.Stride+w], sum)
	}

	return out
}

// areaTable is OpenCV's computeResizeAreaTab: for each resized pixel, the
// source pixels it covers and the share of each.
func areaTable(ssize, dsize int, scale float64) []areaTap {
	tab := make([]areaTap, 0, 2*ssize)

	for dx := range dsize {
		fsx1 := float64(dx) * scale
		fsx2 := fsx1 + scale
		cell := math.Min(scale, float64(ssize)-fsx1)

		sx1, sx2 := int(math.Ceil(fsx1)), int(math.Floor(fsx2))
		sx2 = min(sx2, ssize-1)
		sx1 = min(sx1, sx2)

		if float64(sx1)-fsx1 > areaEdge {
			tab = append(tab, areaTap{dx, sx1 - 1, float32((float64(sx1) - fsx1) / cell)})
		}

		for sx := sx1; sx < sx2; sx++ {
			tab = append(tab, areaTap{dx, sx, float32(1.0 / cell)})
		}

		if fsx2-float64(sx2) > areaEdge {
			tab = append(tab, areaTap{dx, sx2, float32(math.Min(math.Min(fsx2-float64(sx2), 1), cell) / cell)})
		}
	}

	return tab
}

// ResizeLinear resizes the colours of f by the factors fx across and fy
// down with bilinear filtering, as cv2.resize(bgr, None, fx=fx, fy=fy,
// interpolation=cv2.INTER_LINEAR) does for an 8-bit picture, in the same
// 11-bit fixed point. The result is round(Width fx) x round(Height fy) and
// opaque. It is false when a factor is not positive or the result would be
// empty.
func ResizeLinear(f *valobj.Frame, fx, fy float64) (*valobj.Frame, bool) {
	if !(fx > 0 && fy > 0) || f.Width == 0 || f.Height == 0 {
		return nil, false
	}

	w, h := scaledSize(f.Width, fx), scaledSize(f.Height, fy)
	if w <= 0 || h <= 0 {
		return nil, false
	}

	out := NewFrame(w, h)
	out.Scale = f.Scale

	xt := linearTaps(f.Width, w, 1/fx, true)
	yt := linearTaps(f.Height, h, 1/fy, false)

	// Across, for every source row, in fixed point.
	mid := make([]int32, f.Height*w*3)

	for y := range f.Height {
		src := f.Pix[y*f.Stride:]
		dst := mid[y*w*3:]

		for dx := range w {
			sx := xt.ofs[dx]
			a0, a1 := int32(xt.weights[dx*2]), int32(xt.weights[dx*2+1])
			sx1 := min(sx+1, f.Width-1)

			for c := range 3 {
				dst[dx*3+c] = int32(src[sx*4+c])*a0 + int32(src[sx1*4+c])*a1
			}
		}
	}

	// Down. A row off the picture is the edge row; its weight stays.
	for dy := range h {
		top := mid[min(max(yt.ofs[dy], 0), f.Height-1)*w*3:]
		bottom := mid[min(max(yt.ofs[dy]+1, 0), f.Height-1)*w*3:]
		b0, b1 := int32(yt.weights[dy*2]), int32(yt.weights[dy*2+1])
		dst := out.Pix[dy*out.Stride:]

		for dx := range w {
			for c := range 3 {
				v := (((b0 * (top[dx*3+c] >> 4)) >> 16) + ((b1 * (bottom[dx*3+c] >> 4)) >> 16) + 2) >> 2
				dst[dx*4+c] = uint8(min(max(v, 0), 255))
			}

			dst[dx*4+3] = 0xff
		}
	}

	return out, true
}

// linearTap holds, for every resized pixel, its left (or upper) source pixel
// and its two fixed-point weights.
type linearTap struct {
	ofs     []int
	weights []int16
}

// linearTaps is the left (or upper) source pixel of every resized pixel and
// its two fixed-point weights, as OpenCV's resize works them out. Across
// (clamp set) a position off the picture is moved onto its edge pixel; down
// it is not, and the caller clips the rows instead.
func linearTaps(ssize, dsize int, scale float64, clamp bool) linearTap {
	ofs := make([]int, dsize)
	weights := make([]int16, dsize*2)

	for d := range dsize {
		f := float32((float64(d)+0.5)*scale - 0.5)
		s := int(math.Floor(float64(f)))
		f -= float32(s)

		if clamp {
			if s < 0 {
				f, s = 0, 0
			}

			if s >= ssize-1 {
				f, s = 0, ssize-1
			}
		}

		ofs[d] = s
		weights[d*2] = int16(roundEven(float64(float32((1 - f) * float32(resizeCoefScale)))))
		weights[d*2+1] = int16(roundEven(float64(float32(f * float32(resizeCoefScale)))))
	}

	return linearTap{ofs: ofs, weights: weights}
}

// ResizeCubicPlane resizes src by the factors fx across and fy down with
// bicubic filtering (OpenCV's kernel, a = -0.75), as cv2.resize(plane, None,
// fx=fx, fy=fy, interpolation=cv2.INTER_CUBIC) does for a float picture.
// Values can overshoot the source's range. The result is round(Width fx) x
// round(Height fy). It is false when a factor is not positive or the result
// would be empty.
func ResizeCubicPlane(src valobj.Plane, fx, fy float64) (valobj.Plane, bool) {
	if !(fx > 0 && fy > 0) || src.Width == 0 || src.Height == 0 {
		return valobj.Plane{}, false
	}

	w, h := scaledSize(src.Width, fx), scaledSize(src.Height, fy)
	if w <= 0 || h <= 0 {
		return valobj.Plane{}, false
	}

	out := NewPlane(w, h)
	xt := cubicTaps(w, 1/fx)
	yt := cubicTaps(h, 1/fy)

	// Across, for every source row.
	mid := NewPlane(w, src.Height)

	for y := range src.Height {
		row := src.Pix[y*src.Stride : y*src.Stride+src.Width]
		dst := mid.Pix[y*w : (y+1)*w]

		for dx := range w {
			sum := float32(0)

			for k := range 4 {
				sx := min(max(xt.ofs[dx]-1+k, 0), src.Width-1)
				sum += float32(row[sx] * xt.weights[dx*4+k])
			}

			dst[dx] = sum
		}
	}

	// Down.
	for dy := range h {
		dst := out.Pix[dy*w : (dy+1)*w]

		for k := range 4 {
			sy := min(max(yt.ofs[dy]-1+k, 0), src.Height-1)
			row := mid.Pix[sy*w : (sy+1)*w]
			weight := yt.weights[dy*4+k]

			for dx := range w {
				dst[dx] += float32(row[dx] * weight)
			}
		}
	}

	return out, true
}

// cubicTap holds, for every resized pixel, the source pixel just before its
// position and the four weights of the pixels around it.
type cubicTap struct {
	ofs     []int
	weights []float32
}

// cubicTaps works the taps out as OpenCV's resize does (interpolateCubic).
func cubicTaps(dsize int, scale float64) cubicTap {
	ofs := make([]int, dsize)
	weights := make([]float32, dsize*4)

	for d := range dsize {
		f := float32((float64(d)+0.5)*scale - 0.5)
		s := int(math.Floor(float64(f)))
		f -= float32(s)

		ofs[d] = s
		weights[d*4] = ((cubicA*(f+1)-5*cubicA)*(f+1)+8*cubicA)*(f+1) - 4*cubicA
		weights[d*4+1] = ((cubicA+2)*f-(cubicA+3))*f*f + 1
		weights[d*4+2] = ((cubicA+2)*(1-f)-(cubicA+3))*(1-f)*(1-f) + 1
		weights[d*4+3] = 1 - weights[d*4] - weights[d*4+1] - weights[d*4+2]
	}

	return cubicTap{ofs: ofs, weights: weights}
}

// ResizeAreaAny resizes src to w x h as cv2.resize(plane, (w, h),
// interpolation=cv2.INTER_AREA) does for a float picture of any size. When
// neither side grows it is ResizeAreaPlane. When one does, OpenCV has no
// area to average and mixes the two nearest source values instead, with
// shares that keep each source pixel's weight even; that is what a reader
// gets when it squeezes a small blob to the "%" glyph's size or a short
// name row to its print. It is false when either picture is empty.
func ResizeAreaAny(src valobj.Plane, w, h int) (valobj.Plane, bool) {
	if w <= 0 || h <= 0 || src.Width <= 0 || src.Height <= 0 {
		return valobj.Plane{}, false
	}

	if w <= src.Width && h <= src.Height {
		return ResizeAreaPlane(src, w, h)
	}

	xs := areaLinearTaps(src.Width, w)
	ys := areaLinearTaps(src.Height, h)
	out := NewPlane(w, h)
	rows := NewPlane(w, src.Height)

	// Across, then down, as OpenCV's linear resize does.
	for y := range src.Height {
		row := src.Pix[y*src.Stride : y*src.Stride+src.Width]
		dst := rows.Pix[y*rows.Stride : y*rows.Stride+w]

		for x := range dst {
			tap := xs[x]
			if tap.src+1 >= src.Width {
				dst[x] = row[tap.src]

				continue
			}

			dst[x] = float32(row[tap.src]*(1-tap.weight)) + float32(row[tap.src+1]*tap.weight)
		}
	}

	for y := range h {
		tap := ys[y]
		top := rows.Pix[tap.src*rows.Stride : tap.src*rows.Stride+w]
		bottom := top

		if tap.src+1 < src.Height {
			bottom = rows.Pix[(tap.src+1)*rows.Stride : (tap.src+1)*rows.Stride+w]
		}

		dst := out.Pix[y*out.Stride : y*out.Stride+w]

		for x := range dst {
			dst[x] = float32(top[x]*(1-tap.weight)) + float32(bottom[x]*tap.weight)
		}
	}

	return out, true
}

// areaLinearTaps is, for each of dsize resized positions, the first of the
// two source positions it mixes and the share of the second: OpenCV's
// linear resize in its "area" mode (resize.cpp, the area_mode branch).
func areaLinearTaps(ssize, dsize int) []areaTap {
	inv := float64(dsize) / float64(ssize)
	scale := 1 / inv
	taps := make([]areaTap, dsize)

	for d := range taps {
		s := int(math.Floor(float64(d) * scale))
		share := float32(float64(d+1) - float64(s+1)*inv)

		if share <= 0 {
			share = 0
		} else {
			share -= float32(math.Floor(float64(share)))
		}

		if s >= ssize-1 {
			s, share = ssize-1, 0
		}

		taps[d] = areaTap{dst: d, src: s, weight: share}
	}

	return taps
}

// ResizeAreaGray shrinks an 8-bit picture to w x h as cv2.resize(grey, (w,
// h), interpolation=cv2.INTER_AREA) does: each pixel of the result the mean
// of the source pixels it covers, rounded. It is false when the result
// would be empty or larger than src in either direction.
func ResizeAreaGray(src valobj.Gray, w, h int) (valobj.Gray, bool) {
	if w <= 0 || h <= 0 || w > src.Width || h > src.Height {
		return valobj.Gray{}, false
	}

	plane := NewPlane(src.Width, src.Height)

	for y := range src.Height {
		row := src.Pix[y*src.Stride : y*src.Stride+src.Width]
		dst := plane.Pix[y*plane.Stride:]

		for x := range row {
			dst[x] = float32(row[x])
		}
	}

	scaleX, scaleY := float64(src.Width)/float64(w), float64(src.Height)/float64(h)

	small, ok := areaFast8(plane, w, h, scaleX, scaleY)
	if !ok {
		small = areaPlane(plane, w, h, scaleX, scaleY, nil)
	}

	out := NewGray(w, h)

	for i := range out.Pix {
		out.Pix[i] = saturate8(small.Pix[i])
	}

	return out, true
}

// GrayOf is the grey level of every pixel of f inside area (clipped to f),
// as cv2.cvtColor(bgr, cv2.COLOR_BGR2GRAY) gives it for an 8-bit picture:
// 0.299 red, 0.587 green and 0.114 blue in 1/32768ths, rounded.
func GrayOf(f *valobj.Frame, area valobj.Rect) valobj.Gray {
	return GrayOfInto(f, area, nil)
}

// GrayOfInto is GrayOf with the result in the memory of pix when pix can
// hold it (GrayIn).
func GrayOfInto(f *valobj.Frame, area valobj.Rect, pix []uint8) valobj.Gray {
	area = Clip(area, f.Width, f.Height)
	out := GrayIn(pix, area.W, area.H)

	const (
		blue  int = 3735
		green int = 19235
		red   int = 9798
		shift int = 15
	)

	for y := range area.H {
		src := f.Pix[(area.Y+y)*f.Stride+area.X*4:]
		dst := out.Pix[y*area.W : (y+1)*area.W]

		for x := range dst {
			dst[x] = uint8((int(src[x*4])*blue + int(src[x*4+1])*green + int(src[x*4+2])*red + 1<<(shift-1)) >> shift)
		}
	}

	return out
}
