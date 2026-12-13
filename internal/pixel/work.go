package pixel

import (
	"encoding/binary"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// Work is working memory for Label8 and Close, kept by a caller that labels
// or closes many pictures, so that a call allocates nothing once the memory
// is large enough. What a call returns lives in the Work until the next
// call of the same method: the Components of Label8 until the next Label8,
// the picture of Close until the next Close. One belongs to one goroutine.
//
// The answers are the package functions' own, to the bit: the package
// functions are these methods on fresh memory.
type Work struct {
	labels []int32
	stack  []valobj.Point
	blobs  []Blob

	mid, grown, closed []uint8
}

// Label8 is the package's Label8 in w's memory.
//
// Which pixels a component has, its box and its size do not depend on the
// order its pixels are visited in, only its number does, and that is given
// when the scan meets its first block: the scan is the one Label8 promises,
// the filling of each component any order.
func (w *Work) Label8(mask valobj.Gray) Components {
	width, h := mask.Width, mask.Height

	if cap(w.labels) < width*h {
		w.labels = make([]int32, width*h)
	}

	labels := w.labels[:width*h]
	clear(labels)

	out := Components{Labels: labels, Width: width, Height: h, Blobs: w.blobs[:0]}

	if width == 0 || h == 0 {
		return out
	}

	stack := w.stack[:0]

	for by := 0; by < h; by += 2 {
		// The block's two rows; a last row of one is its own second.
		top := mask.Pix[by*mask.Stride : by*mask.Stride+width]
		under := top

		if by+1 < h {
			under = mask.Pix[(by+1)*mask.Stride : (by+1)*mask.Stride+width]
		}

		for bx := 0; bx < width; bx += 2 {
			// Four blocks with no pixel set in either row start nothing:
			// they are passed over eight bytes at a time.
			if bx+8 <= width && binary.LittleEndian.Uint64(top[bx:])|binary.LittleEndian.Uint64(under[bx:]) == 0 {
				bx += 6

				continue
			}

			for dy := range 2 {
				for dx := range 2 {
					x, y := bx+dx, by+dy
					if x >= width || y >= h || mask.Pix[y*mask.Stride+x] == 0 || labels[y*width+x] != 0 {
						continue
					}

					label := int32(len(out.Blobs) + 1)
					blob := Blob{Label: label}
					x0, y0, x1, y1 := x, y, x, y

					// The component is filled span by span: a seed's row
					// as far as it is set and not yet labelled either way,
					// then a seed for every such stretch of the rows above
					// and below that touches the span, corners included.
					stack = append(stack[:0], valobj.Point{X: x, Y: y})

					for len(stack) > 0 {
						p := stack[len(stack)-1]
						stack = stack[:len(stack)-1]

						src := mask.Pix[p.Y*mask.Stride : p.Y*mask.Stride+width]
						lab := labels[p.Y*width : (p.Y+1)*width]

						if lab[p.X] != 0 {
							continue
						}

						l, r := p.X, p.X

						for l > 0 && src[l-1] != 0 && lab[l-1] == 0 {
							l--
						}

						for r < width-1 && src[r+1] != 0 && lab[r+1] == 0 {
							r++
						}

						for i := l; i <= r; i++ {
							lab[i] = label
						}

						blob.Area += r - l + 1
						x0, y0, x1, y1 = min(x0, l), min(y0, p.Y), max(x1, r), max(y1, p.Y)

						for ny := max(p.Y-1, 0); ny <= min(p.Y+1, h-1); ny++ {
							if ny == p.Y {
								continue
							}

							nsrc := mask.Pix[ny*mask.Stride : ny*mask.Stride+width]
							nlab := labels[ny*width : (ny+1)*width]
							open := false

							for nx := max(l-1, 0); nx <= min(r+1, width-1); nx++ {
								if nsrc[nx] == 0 || nlab[nx] != 0 {
									open = false

									continue
								}

								if !open {
									stack = append(stack, valobj.Point{X: nx, Y: ny})
									open = true
								}
							}
						}
					}

					blob.X, blob.Y, blob.W, blob.H = x0, y0, x1-x0+1, y1-y0+1
					out.Blobs = append(out.Blobs, blob)
				}
			}
		}
	}

	w.stack, w.blobs = stack, out.Blobs

	return out
}

// Close is the package's Close in w's memory.
func (w *Work) Close(mask valobj.Gray, k int) valobj.Gray {
	if k <= 1 {
		out := GrayIn(w.closed, mask.Width, mask.Height)
		w.closed = out.Pix

		for y := range mask.Height {
			for x := range mask.Width {
				if mask.Pix[y*mask.Stride+x] != 0 {
					out.Pix[y*out.Stride+x] = 1
				}
			}
		}

		return out
	}

	grown := w.morph(mask, k, true, w.grown)
	w.grown = grown.Pix

	closed := w.morph(grown, k, false, w.closed)
	w.closed = closed.Pix

	return closed
}

// morph is one step of Close: with grow, a pixel is set when any pixel of
// the square over it is; without, when all of them are. Pixels beyond the
// picture do not count either way. The square over pixel x reaches from
// x - k/2 to x + k - 1 - k/2, each way. The result is in pix's memory when
// it can hold it.
//
// It goes across, then down (a square is a row of columns), and visits
// only the set pixels: both results start black, a set pixel grows into
// the pixels whose square holds it, and a pixel can only stay set when the
// square over it, itself among them, is all set. A mask of a few specks
// over a large picture costs its specks.
func (w *Work) morph(mask valobj.Gray, k int, grow bool, pix []uint8) valobj.Gray {
	width, h := mask.Width, mask.Height
	before, after := k/2, k-1-k/2

	mid := GrayIn(w.mid, width, h)
	w.mid = mid.Pix

	for y := range h {
		row := mask.Pix[y*mask.Stride : y*mask.Stride+width]
		dst := mid.Pix[y*width : (y+1)*width]

		if grow {
			growRow(dst, row, before, after)
		} else {
			shrinkRow(dst, row, before, after)
		}
	}

	out := GrayIn(pix, width, h)

	for r := range h {
		row := mid.Pix[r*width : (r+1)*width]

		for x := nextSet(row, 0); x < width; x = nextSet(row, x+1) {
			if grow {
				// Pixel (x, r) is in the square over the rows r - after
				// to r + before.
				for y := max(r-after, 0); y <= min(r+before, h-1); y++ {
					out.Pix[y*width+x] = 1
				}

				continue
			}

			all := true

			for y := max(r-before, 0); y <= min(r+after, h-1) && all; y++ {
				all = mid.Pix[y*width+x] != 0
			}

			if all {
				out.Pix[r*width+x] = 1
			}
		}
	}

	return out
}

// growRow sets, in the black row dst, every pixel whose stretch from x -
// before to x + after holds a set pixel of row: pixel c is in the stretches
// of c - after to c + before.
func growRow(dst, row []uint8, before, after int) {
	width := len(row)

	for c := nextSet(row, 0); c < width; c = nextSet(row, c+1) {
		for x := max(c-after, 0); x <= min(c+before, width-1); x++ {
			dst[x] = 1
		}
	}
}

// shrinkRow sets, in the black row dst, every pixel whose stretch from x -
// before to x + after, inside the row, is all set in row: a pixel of a run
// of set pixels from a to b - 1 whose stretch stays inside the run.
func shrinkRow(dst, row []uint8, before, after int) {
	width := len(row)

	for a := nextSet(row, 0); a < width; a = nextSet(row, a+1) {
		b := a
		for b < width && row[b] != 0 {
			b++
		}

		for x := a; x < b; x++ {
			if max(x-before, 0) >= a && min(x+after, width-1) < b {
				dst[x] = 1
			}
		}

		a = b
	}
}

// nextSet is the first pixel from x on that row has set, or len(row): runs
// of black are passed over eight bytes at a time.
func nextSet(row []uint8, x int) int {
	for x < len(row) {
		if x+8 <= len(row) && binary.LittleEndian.Uint64(row[x:]) == 0 {
			x += 8

			continue
		}

		if row[x] != 0 {
			return x
		}

		x++
	}

	return len(row)
}
