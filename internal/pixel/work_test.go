package pixel_test

import (
	"math/rand"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// plainLabel8 is Label8 as it was before it kept working memory and passed
// over empty blocks: the plain scan of OpenCV's 2 x 2 blocks, kept here to
// hold the faster one to.
func plainLabel8(mask valobj.Gray) pixel.Components {
	w, h := mask.Width, mask.Height
	out := pixel.Components{Labels: make([]int32, w*h), Width: w, Height: h}

	var stack []int32

	for by := 0; by < h; by += 2 {
		for bx := 0; bx < w; bx += 2 {
			for dy := range 2 {
				for dx := range 2 {
					x, y := bx+dx, by+dy
					if x >= w || y >= h || mask.Pix[y*mask.Stride+x] == 0 || out.Labels[y*w+x] != 0 {
						continue
					}

					label := int32(len(out.Blobs) + 1)
					blob := pixel.Blob{Label: label}
					x0, y0, x1, y1 := x, y, x, y

					out.Labels[y*w+x] = label
					stack = append(stack[:0], int32(y*w+x))

					for len(stack) > 0 {
						at := int(stack[len(stack)-1])
						stack = stack[:len(stack)-1]
						px, py := at%w, at/w
						blob.Area++
						x0, y0, x1, y1 = min(x0, px), min(y0, py), max(x1, px), max(y1, py)

						for ny := max(py-1, 0); ny <= min(py+1, h-1); ny++ {
							for nx := max(px-1, 0); nx <= min(px+1, w-1); nx++ {
								if mask.Pix[ny*mask.Stride+nx] == 0 || out.Labels[ny*w+nx] != 0 {
									continue
								}

								out.Labels[ny*w+nx] = label
								stack = append(stack, int32(ny*w+nx))
							}
						}
					}

					blob.X, blob.Y, blob.W, blob.H = x0, y0, x1-x0+1, y1-y0+1
					out.Blobs = append(out.Blobs, blob)
				}
			}
		}
	}

	return out
}

// plainClose is Close as it was before it visited only the set pixels: the
// counts of set pixels in reach, across and then down, for every pixel.
func plainClose(mask valobj.Gray, k int) valobj.Gray {
	if k <= 1 {
		out := pixel.NewGray(mask.Width, mask.Height)

		for y := range mask.Height {
			for x := range mask.Width {
				if mask.Pix[y*mask.Stride+x] != 0 {
					out.Pix[y*out.Stride+x] = 1
				}
			}
		}

		return out
	}

	return plainMorph(plainMorph(mask, k, true), k, false)
}

func plainMorph(mask valobj.Gray, k int, grow bool) valobj.Gray {
	w, h := mask.Width, mask.Height
	before, after := k/2, k-1-k/2
	reached := func(set, size int) uint8 {
		if (grow && set > 0) || (!grow && set == size) {
			return 1
		}

		return 0
	}

	mid := pixel.NewGray(w, h)
	counts := make([]int32, max(w, h)+1)

	for y := range h {
		row := mask.Pix[y*mask.Stride : y*mask.Stride+w]

		for x := range row {
			counts[x+1] = counts[x]

			if row[x] != 0 {
				counts[x+1]++
			}
		}

		for x := range w {
			from, to := max(x-before, 0), min(x+after, w-1)
			mid.Pix[y*w+x] = reached(int(counts[to+1]-counts[from]), to-from+1)
		}
	}

	out := pixel.NewGray(w, h)

	for y := range h {
		from, to := max(y-before, 0), min(y+after, h-1)

		for x := range w {
			set := 0
			for r := from; r <= to; r++ {
				set += int(mid.Pix[r*w+x])
			}

			out.Pix[y*w+x] = reached(set, to-from+1)
		}
	}

	return out
}

// randomMask is a w x h mask with a share of its pixels set (to 1 or to
// 255), in a picture whose rows are pad pixels wider than the mask, specks
// and runs both.
func randomMask(rng *rand.Rand, w, h, pad int, share float64) valobj.Gray {
	stride := w + pad
	mask := valobj.Gray{Pix: make([]uint8, stride*h), Stride: stride, Width: w, Height: h}

	for i := range mask.Pix {
		if rng.Float64() < share {
			mask.Pix[i] = 1 + uint8(rng.Intn(2))*254
		}
	}

	// A few solid runs and blocks, as buttons are.
	for range rng.Intn(4) {
		if w == 0 || h == 0 {
			break
		}

		x0, y0 := rng.Intn(w), rng.Intn(h)
		x1, y1 := min(w, x0+1+rng.Intn(24)), min(h, y0+1+rng.Intn(9))

		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				mask.Pix[y*stride+x] = 1
			}
		}
	}

	return mask
}

// The Work's labelling and closing give the plain ones' answers to the
// bit, on masks sparse and dense, of every small size and shape, with one
// Work reused across all of them as the readers reuse theirs.
func TestWorkIsThePlainLabellingAndClosing(t *testing.T) {
	rng := rand.New(rand.NewSource(9))

	var work pixel.Work

	shares := []float64{0, 0.003, 0.02, 0.1, 0.4, 0.8, 1}

	for n := range 600 {
		w, h := rng.Intn(41), rng.Intn(23)
		if n%50 == 0 {
			w, h = 200+rng.Intn(100), 60+rng.Intn(30)
		}

		mask := randomMask(rng, w, h, rng.Intn(3), shares[n%len(shares)])

		want := plainLabel8(mask)
		got := work.Label8(mask)
		require.Equal(t, want.Blobs, append([]pixel.Blob(nil), got.Blobs...), "%d: %d x %d", n, w, h)
		require.Equal(t, want.Labels, append([]int32{}, got.Labels...), "%d: %d x %d", n, w, h)
		require.Equal(t, want.Blobs, pixel.Label8(mask).Blobs, "%d", n)

		for k := 1; k <= 6; k++ {
			wantClosed := plainClose(mask, k)
			gotClosed := work.Close(mask, k)

			require.Equal(t, wantClosed.Width, gotClosed.Width)
			require.Equal(t, wantClosed.Height, gotClosed.Height)
			require.Equal(t, wantClosed.Pix, append([]uint8{}, gotClosed.Pix...), "%d: %d x %d, k %d", n, w, h, k)
			require.Equal(t, wantClosed.Pix, append([]uint8{}, pixel.Close(mask, k).Pix...), "%d, k %d", n, k)
		}
	}
}
