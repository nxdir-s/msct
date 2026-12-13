package main

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// The made-up game the pictures painted off screen are put on: its world,
// its interface (the status bar and the quick slots) with the line along
// its top, and a plain desktop for the pill. Colours are BGRA.
const (
	// stageLeft and stageTop are how much of the game is shown left of
	// and above what the overlay shows, in points; stageMargin is the
	// desktop round the pill.
	stageLeft   float64 = 160
	stageTop    float64 = 40
	stageMargin float64 = 24
)

func worldColor() [4]uint8   { return [4]uint8{0x5a, 0x40, 0x34, 0xff} }
func hudColor() [4]uint8     { return [4]uint8{0x2d, 0x26, 0x23, 0xff} }
func hudLine() [4]uint8      { return [4]uint8{0x9a, 0x8f, 0x8a, 0xff} }
func desktopColor() [4]uint8 { return [4]uint8{0x70, 0x61, 0x5a, 0xff} }

// staged is pic, whose top-left corner the overlay put at at (in global
// points), on a picture of the part of dock's game round it: the game's
// bottom-right corner, its interface left of the strip, and the overlay
// where it stands on them. With no game it is pic on a plain desktop.
func staged(pic *valobj.Frame, at valobj.PointF, dock *valobj.Dock) *valobj.Frame {
	scale := pic.Scale
	if scale <= 0 {
		scale = 1
	}

	picW, picH := float64(pic.Width)/scale, float64(pic.Height)/scale

	if dock == nil || !dock.Found {
		out := newStage(picW+2*stageMargin, picH+2*stageMargin, scale, desktopColor())
		blend(out, pic, int(math.Round(stageMargin*scale)), int(math.Round(stageMargin*scale)))

		return out
	}

	client := dock.Client
	right, bottom := client.X+client.W, client.Y+client.H
	hudRight := dock.Anchor.X - dock.Strip

	left := max(client.X, min(at.X, hudRight)-stageLeft)
	top := max(client.Y, min(at.Y, dock.Lift.Y)-stageTop)

	out := newStage(right-left, bottom-top, scale, worldColor())

	// The interface: from the game's left edge to its right edge, its
	// top on the line the dock measured.
	fill(out, scale, valobj.RectF{X: 0, Y: dock.Lift.Y - top, W: hudRight - left, H: bottom - dock.Lift.Y}, hudColor())
	fill(out, scale, valobj.RectF{X: 0, Y: dock.Lift.Y - top, W: hudRight - left, H: 1}, hudLine())

	blend(out, pic, int(math.Round((at.X-left)*scale)), int(math.Round((at.Y-top)*scale)))

	return out
}

// newStage is a picture w x h points at scale pixels a point, all clr.
func newStage(w, h, scale float64, clr [4]uint8) *valobj.Frame {
	pw, ph := max(1, int(math.Ceil(w*scale))), max(1, int(math.Ceil(h*scale)))
	out := &valobj.Frame{Pix: make([]uint8, pw*ph*4), Stride: pw * 4, Width: pw, Height: ph, Scale: scale}

	for i := 0; i < len(out.Pix); i += 4 {
		copy(out.Pix[i:i+4], clr[:])
	}

	return out
}

// fill paints r, in points, clr.
func fill(f *valobj.Frame, scale float64, r valobj.RectF, clr [4]uint8) {
	x0, y0 := max(0, int(r.X*scale)), max(0, int(r.Y*scale))
	x1, y1 := min(f.Width, int(math.Ceil((r.X+r.W)*scale))), min(f.Height, int(math.Ceil((r.Y+r.H)*scale)))

	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			copy(f.Pix[y*f.Stride+x*4:y*f.Stride+x*4+4], clr[:])
		}
	}
}

// blend lays pic, whose colours are multiplied by their alpha, over f with
// its top-left corner at (x, y) pixels. What falls outside f is left out.
func blend(f, pic *valobj.Frame, x, y int) {
	for py := range pic.Height {
		fy := y + py
		if fy < 0 || fy >= f.Height {
			continue
		}

		for px := range pic.Width {
			fx := x + px
			if fx < 0 || fx >= f.Width {
				continue
			}

			src := pic.Pix[py*pic.Stride+px*4 : py*pic.Stride+px*4+4]
			dst := f.Pix[fy*f.Stride+fx*4 : fy*f.Stride+fx*4+4]
			keep := 255 - int(src[3])

			for c := range 3 {
				dst[c] = uint8(min(255, int(src[c])+int(dst[c])*keep/255))
			}
		}
	}
}
