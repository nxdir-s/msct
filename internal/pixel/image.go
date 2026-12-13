package pixel

import (
	"bytes"
	"encoding/binary"
	"math"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// NewGray is a black w x h picture.
func NewGray(w, h int) valobj.Gray {
	w, h = max(w, 0), max(h, 0)

	return valobj.Gray{Pix: make([]uint8, w*h), Stride: w, Width: w, Height: h}
}

// NewPlane is a w x h plane of zeros.
func NewPlane(w, h int) valobj.Plane {
	w, h = max(w, 0), max(h, 0)

	return valobj.Plane{Pix: make([]float32, w*h), Stride: w, Width: w, Height: h}
}

// NewFrame is a w x h frame, black and fully transparent, at capture scale 1.
func NewFrame(w, h int) *valobj.Frame {
	w, h = max(w, 0), max(h, 0)

	return &valobj.Frame{Pix: make([]uint8, w*h*4), Stride: w * 4, Width: w, Height: h, Scale: 1}
}

// GrayIn is NewGray in the memory of pix when pix can hold it, else in new
// memory: black all the same. A caller that keeps the result's Pix and
// hands it back next time allocates once.
func GrayIn(pix []uint8, w, h int) valobj.Gray {
	w, h = max(w, 0), max(h, 0)

	if pix == nil || cap(pix) < w*h {
		return NewGray(w, h)
	}

	pix = pix[:w*h]
	clear(pix)

	return valobj.Gray{Pix: pix, Stride: w, Width: w, Height: h}
}

// PlaneIn is NewPlane in the memory of pix when pix can hold it, as GrayIn.
func PlaneIn(pix []float32, w, h int) valobj.Plane {
	w, h = max(w, 0), max(h, 0)

	if pix == nil || cap(pix) < w*h {
		return NewPlane(w, h)
	}

	pix = pix[:w*h]
	clear(pix)

	return valobj.Plane{Pix: pix, Stride: w, Width: w, Height: h}
}

// FrameIn is NewFrame in the memory of pix when pix can hold it, as GrayIn.
func FrameIn(pix []uint8, w, h int) *valobj.Frame {
	w, h = max(w, 0), max(h, 0)

	if pix == nil || cap(pix) < w*h*4 {
		return NewFrame(w, h)
	}

	pix = pix[:w*h*4]
	clear(pix)

	return &valobj.Frame{Pix: pix, Stride: w * 4, Width: w, Height: h, Scale: 1}
}

// Clip is the part of r that lies inside a w x h picture. The result is
// empty (zero W and H) when nothing does, or when r has no size.
func Clip(r valobj.Rect, w, h int) valobj.Rect {
	if r.W <= 0 || r.H <= 0 || r.X >= w || r.Y >= h {
		return valobj.Rect{}
	}

	x0, y0 := max(r.X, 0), max(r.Y, 0)
	x1, y1 := clipEnd(r.X, r.W, w), clipEnd(r.Y, r.H, h)

	if x1 <= x0 || y1 <= y0 {
		return valobj.Rect{}
	}

	return valobj.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// clipEnd is where a span of size pixels from start ends on a side of limit
// pixels, for a start below limit and a size above zero. It never adds two
// numbers that could overflow.
func clipEnd(start, size, limit int) int {
	if start < 0 {
		return min(start+size, limit)
	}

	if size < limit-start {
		return start + size
	}

	return limit
}

// View is the part of f inside r as a Frame that shares f's pixels: nothing
// is copied, so writing to one writes to the other. It is false when r lies
// outside f.
func View(f *valobj.Frame, r valobj.Rect) (*valobj.Frame, bool) {
	r = Clip(r, f.Width, f.Height)
	if r.W == 0 {
		return nil, false
	}

	start := r.Y*f.Stride + r.X*4
	end := (r.Y+r.H-1)*f.Stride + (r.X+r.W)*4

	return &valobj.Frame{Pix: f.Pix[start:end], Stride: f.Stride, Width: r.W, Height: r.H, Scale: f.Scale}, true
}

// Copy is f with its own pixels, rows packed (Stride = Width*4).
func Copy(f *valobj.Frame) *valobj.Frame {
	out := NewFrame(f.Width, f.Height)
	out.Scale = f.Scale

	for y := range f.Height {
		copy(out.Pix[y*out.Stride:(y+1)*out.Stride], f.Pix[y*f.Stride:y*f.Stride+f.Width*4])
	}

	return out
}

// roundEven is OpenCV's cvRound: to the nearest integer, halves to the even
// one.
func roundEven(v float64) int {
	return int(math.RoundToEven(v))
}

// saturate8 is OpenCV's saturate_cast<uchar> of a float: rounded as cvRound
// does and held to 0..255.
func saturate8(v float32) uint8 {
	n := roundEven(float64(v))
	if n < 0 {
		return 0
	}

	if n > 255 {
		return 255
	}

	return uint8(n)
}

// scaledSize is the size cv2.resize gives a side of n pixels resized by
// factor: saturate_cast<int>(n * factor).
func scaledSize(n int, factor float64) int {
	return roundEven(float64(n) * factor)
}

// channel copies channel c (0 blue, 1 green, 2 red) of f into a Plane.
func channel(f *valobj.Frame, c int) valobj.Plane {
	out := NewPlane(f.Width, f.Height)

	for y := range f.Height {
		src := f.Pix[y*f.Stride:]
		dst := out.Pix[y*out.Stride:]

		for x := range f.Width {
			dst[x] = float32(src[x*4+c])
		}
	}

	return out
}

// setChannel writes p, rounded and saturated, into channel c of f.
func setChannel(f *valobj.Frame, c int, p valobj.Plane) {
	for y := range f.Height {
		src := p.Pix[y*p.Stride:]
		dst := f.Pix[y*f.Stride:]

		for x := range f.Width {
			dst[x*4+c] = saturate8(src[x])
		}
	}
}

// opaque sets every pixel's alpha to 255.
func opaque(f *valobj.Frame) {
	for y := range f.Height {
		row := f.Pix[y*f.Stride:]

		for x := range f.Width {
			row[x*4+3] = 0xff
		}
	}
}

// Repeated is true when every pixel of f inside r is repeated n times
// across and n times down: r is made of n x n blocks of one colour each,
// counted from r's corner. A display with several pixels per point shows a
// picture drawn one pixel per point that way. It is false for an n below 2,
// for an r that does not lie inside f, and for an r that is not a whole
// number of blocks.
//
// One row of blocks in sixteen is looked at first: a picture that is not
// repeated, or not from this corner, is nearly always told by those, at a
// sixteenth of the cost of going through it all.
func Repeated(f *valobj.Frame, r valobj.Rect, n int) bool {
	if n < 2 || r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > f.Width || r.Y+r.H > f.Height {
		return false
	}

	if r.W%n != 0 || r.H%n != 0 {
		return false
	}

	const sparse = 16

	for y := 0; y < r.H; y += n * sparse {
		if !repeatedRow(f, r, n, y) {
			return false
		}
	}

	for y := 0; y < r.H; y += n {
		if y%(n*sparse) != 0 && !repeatedRow(f, r, n, y) {
			return false
		}
	}

	return true
}

// repeatedRow is Repeated for the one row of blocks that starts y rows
// under r's top.
func repeatedRow(f *valobj.Frame, r valobj.Rect, n, y int) bool {
	wide := r.W * 4
	first := f.Pix[(r.Y+y)*f.Stride+r.X*4 : (r.Y+y)*f.Stride+r.X*4+wide]

	// Down: the block's other rows equal its first.
	for k := 1; k < n; k++ {
		row := f.Pix[(r.Y+y+k)*f.Stride+r.X*4 : (r.Y+y+k)*f.Stride+r.X*4+wide]

		if !bytes.Equal(row, first) {
			return false
		}
	}

	// Across: every pixel of the block's first row equals the block's
	// first pixel, four bytes at a time (two pixels at once for blocks of
	// two).
	if n == 2 {
		for x := 0; x < wide; x += 8 {
			pair := binary.LittleEndian.Uint64(first[x:])
			if uint32(pair) != uint32(pair>>32) {
				return false
			}
		}

		return true
	}

	for x := 0; x < wide; x += 4 * n {
		block := first[x : x+4*n : x+4*n]
		colour := binary.LittleEndian.Uint32(block)

		for k := 4; k < len(block); k += 4 {
			if binary.LittleEndian.Uint32(block[k:]) != colour {
				return false
			}
		}
	}

	return true
}

// Thin writes every n-th pixel of f inside r into dst, across and down,
// from r's corner: a picture whose pixels are Repeated n times, at its own
// size. dst must be r.W/n x r.H/n; it is false when it is not, or when r
// does not lie inside f.
func Thin(dst, f *valobj.Frame, r valobj.Rect, n int) bool {
	if n < 1 || r.X < 0 || r.Y < 0 || r.X+r.W > f.Width || r.Y+r.H > f.Height {
		return false
	}

	if dst.Width != r.W/n || dst.Height != r.H/n || dst.Width <= 0 || dst.Height <= 0 {
		return false
	}

	for y := range dst.Height {
		src := f.Pix[(r.Y+y*n)*f.Stride+r.X*4:]
		out := dst.Pix[y*dst.Stride : y*dst.Stride+dst.Width*4]

		x := 0

		if n == 2 {
			// Two pixels at a time: the first of each of two blocks.
			for ; x+2 <= dst.Width; x += 2 {
				a, b := binary.LittleEndian.Uint64(src[x*8:]), binary.LittleEndian.Uint64(src[x*8+8:])
				binary.LittleEndian.PutUint64(out[x*4:], a&0xffffffff|b<<32)
			}
		}

		for ; x < dst.Width; x++ {
			binary.LittleEndian.PutUint32(out[x*4:], binary.LittleEndian.Uint32(src[x*n*4:]))
		}
	}

	return true
}
