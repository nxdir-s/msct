package pixel

import (
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// Blob is one connected component: its label, its bounding box and how many
// pixels it has.
type Blob struct {
	Label int32
	X     int
	Y     int
	W     int
	H     int
	Area  int
}

// Components is a labelled mask. Labels holds one label per pixel, row by
// row, Width to a row: 0 for the background and Blobs[i].Label == i+1 for
// the pixels of Blobs[i].
type Components struct {
	Labels []int32
	Width  int
	Height int
	Blobs  []Blob
}

// Label8 labels the 8-connected components of mask (any pixel that is not
// zero belongs to one), as
// cv2.connectedComponentsWithStats(mask, connectivity=8) does.
//
// The blobs come in OpenCV's order. Its labelling scans the picture in
// 2 x 2 blocks, row of blocks by row of blocks, and numbers a component
// when it meets its first block, so a component is numbered by the first
// block (in that order) that holds one of its pixels. The readers break
// ties by this order, so it is part of the contract.
func Label8(mask valobj.Gray) Components {
	var w Work

	return w.Label8(mask)
}
