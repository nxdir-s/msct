package main

import (
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// The debug picture: how tall a digit is drawn at least, and how far around
// the line it reaches, in digit heights. The reach to the left keeps the
// label "EXP." and stops short of the level and the name.
const (
	debugGlyph      float64 = 28
	debugReachLeft  float64 = 5.5
	debugReachRight float64 = 1
	debugReachY     float64 = 1.6
)

// bgr is a colour as the Frame stores it.
type bgr struct {
	b uint8
	g uint8
	r uint8
}

// debugPicture cuts the line out of frame, enlarges it pixel for pixel and
// draws what the reader worked from: the layout's box (yellow), the cells of
// the number (cyan) and of the percentage (magenta), and, when a fit was
// made, a white tick at the corner the fit put the first cell.
func debugPicture(frame *valobj.Frame, lay valobj.Layout, reading valobj.ExpReading) *valobj.Frame {
	gh := max(lay.GlyphHeight, 1)
	area := pixel.Clip(valobj.Rect{
		X: lay.Box.X - int(debugReachLeft*gh),
		Y: int(lay.CenterY - debugReachY*gh),
		W: lay.Box.W + int((debugReachLeft+debugReachRight)*gh),
		H: int(2 * debugReachY * gh),
	}, frame.Width, frame.Height)

	zoom := max(1, int(debugGlyph/gh+0.5))
	out := pixel.NewFrame(area.W*zoom, area.H*zoom)

	for y := range out.Height {
		src := frame.Pix[(area.Y+y/zoom)*frame.Stride+area.X*4:]
		dst := out.Pix[y*out.Stride:]

		for x := range out.Width {
			copy(dst[x*4:x*4+3], src[(x/zoom)*4:(x/zoom)*4+3])
			dst[x*4+3] = 0xff
		}
	}

	// to turns a frame position into one on the enlarged cut.
	tx := func(x float64) int { return int((x - float64(area.X)) * float64(zoom)) }
	ty := func(y float64) int { return int((y - float64(area.Y)) * float64(zoom)) }

	outline(out, tx(float64(lay.Box.X)), ty(float64(lay.Box.Y)), tx(float64(lay.Box.X+lay.Box.W)), ty(float64(lay.Box.Y+lay.Box.H)), bgr{0, 255, 255})

	top, bottom := ty(lay.CenterY-gh/2), ty(lay.CenterY+gh/2)

	for i := range lay.Exp {
		c := lay.Exp[i]
		outline(out, tx(c.CenterX-c.Width/2), top, tx(c.CenterX+c.Width/2), bottom, bgr{255, 255, 0})
	}

	for i := range lay.Pct {
		c := lay.Pct[i]
		outline(out, tx(c.CenterX-c.Width/2), top, tx(c.CenterX+c.Width/2), bottom, bgr{255, 0, 255})
	}

	if reading.Scale > 0 {
		x, y := tx(reading.OriginX), ty(reading.OriginY)
		outline(out, x-zoom, y, x+zoom, y, bgr{255, 255, 255})
		outline(out, x, y-zoom, x, y+zoom, bgr{255, 255, 255})
	}

	return out
}

// outline draws the edge of the rectangle from (x0, y0) to (x1, y1), one
// pixel thick, leaving out what falls outside f.
func outline(f *valobj.Frame, x0, y0, x1, y1 int, c bgr) {
	// One step outside is as good as any distance outside.
	x0, x1 = min(max(x0, -1), f.Width), min(max(x1, -1), f.Width)
	y0, y1 = min(max(y0, -1), f.Height), min(max(y1, -1), f.Height)

	for x := x0; x <= x1; x++ {
		dot(f, x, y0, c)
		dot(f, x, y1, c)
	}

	for y := y0; y <= y1; y++ {
		dot(f, x0, y, c)
		dot(f, x1, y, c)
	}
}

// dot sets one pixel, if it lies inside f.
func dot(f *valobj.Frame, x, y int, c bgr) {
	if x < 0 || y < 0 || x >= f.Width || y >= f.Height {
		return
	}

	at := y*f.Stride + x*4
	f.Pix[at], f.Pix[at+1], f.Pix[at+2], f.Pix[at+3] = c.b, c.g, c.r, 0xff
}
