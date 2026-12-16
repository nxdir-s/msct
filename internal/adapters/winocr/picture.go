package winocr

import "github.com/nxdir-s/msct/internal/core/valobj"

// DefaultPadding is how many pixels of margin go round each picture before
// it is read (WithPadding).
const DefaultPadding int = 8

// pixels is one picture as the SoftwareBitmap is made from it: rows of B,
// G, R, A, width*4 bytes each with no gap, the top row first.
type pixels struct {
	pix    []uint8
	width  int
	height int
}

// bgraOf is the grey picture img with pad pixels of margin on every side,
// as Bgra8 pixels: each grey is written to B, G and R, and every alpha is
// 255. The margin is the picture's own edge colour (edgeOf), so a picture
// that already has a background, such as the white border the domain draws
// round every line, is only made larger, and a crop with a dark background
// gets no bright frame that the recognizer could take for a stroke. img must
// be valid (see valid).
func bgraOf(img *valobj.Gray, pad int) pixels {
	pad = max(pad, 0)
	out := pixels{width: img.Width + 2*pad, height: img.Height + 2*pad}
	out.pix = make([]uint8, out.width*out.height*4)

	edge := edgeOf(img)

	for i := 0; i < len(out.pix); i += 4 {
		out.pix[i], out.pix[i+1], out.pix[i+2], out.pix[i+3] = edge, edge, edge, 255
	}

	for y := range img.Height {
		row := img.Pix[y*img.Stride : y*img.Stride+img.Width]
		at := ((y+pad)*out.width + pad) * 4

		for x := range row {
			g := row[x]
			out.pix[at], out.pix[at+1], out.pix[at+2] = g, g, g
			at += 4
		}
	}

	return out
}

// edgeOf is the picture's edge colour: the median grey of its outermost
// pixels (the top and bottom rows and the left and right columns), the
// lower of the two middle values when there is an even number of them. A
// median, not a mean, so that a letter that touches the edge does not
// darken the margin.
func edgeOf(img *valobj.Gray) uint8 {
	var counts [256]int

	n := 0

	for y := range img.Height {
		row := img.Pix[y*img.Stride : y*img.Stride+img.Width]

		if y == 0 || y == img.Height-1 {
			for x := range row {
				counts[row[x]]++
			}

			n += len(row)

			continue
		}

		counts[row[0]]++
		n++

		if len(row) > 1 {
			counts[row[len(row)-1]]++
			n++
		}
	}

	seen := 0

	for v := range counts {
		seen += counts[v]
		if 2*seen >= n {
			return uint8(v)
		}
	}

	return 255
}

// valid is true when img's size and pixels agree: a width and a height, a
// stride no shorter than a row, and pixels for every row, the last of which
// may stop at the width, as a sub-image's does.
func valid(img *valobj.Gray) bool {
	return img.Width > 0 && img.Height > 0 && img.Stride >= img.Width &&
		len(img.Pix) >= img.Stride*(img.Height-1)+img.Width
}
