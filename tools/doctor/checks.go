package main

import (
	"strconv"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// clientName is a client area's game resolution as text, such as
// "1366x768". The measuring itself is the domain's (domain.ClientArea), the
// one the look loop crops with.
func clientName(area valobj.ClientArea) string {
	return strconv.FormatFloat(area.Width, 'f', -1, 64) + "x" + strconv.FormatFloat(area.Height, 'f', -1, 64)
}

// doubled is the share of 2x2 pixel blocks of f that hold a single colour.
// A picture taken at two pixels per point of a game drawn at one pixel per
// point is made of such blocks only.
func doubled(f *valobj.Frame) float64 {
	blocks, same := 0, 0

	for y := 0; y+1 < f.Height; y += 2 {
		top := f.Pix[y*f.Stride:]
		bottom := f.Pix[(y+1)*f.Stride:]

		for x := 0; x+1 < f.Width; x += 2 {
			blocks++

			if sameColour(top[x*4:], top[x*4+4:]) && sameColour(top[x*4:], bottom[x*4:]) && sameColour(top[x*4:], bottom[x*4+4:]) {
				same++
			}
		}
	}

	if blocks == 0 {
		return 0
	}

	return float64(same) / float64(blocks)
}

func sameColour(a, b []uint8) bool {
	return a[0] == b[0] && a[1] == b[1] && a[2] == b[2]
}

// corners counts the corner pixels of f that are transparent.
func corners(f *valobj.Frame) int {
	if f.Width == 0 || f.Height == 0 {
		return 0
	}

	spots := []valobj.Point{
		{X: 0, Y: 0}, {X: f.Width - 1, Y: 0}, {X: 0, Y: f.Height - 1}, {X: f.Width - 1, Y: f.Height - 1},
	}

	clear := 0

	for i := range spots {
		if f.Pix[spots[i].Y*f.Stride+spots[i].X*4+3] < 0xff {
			clear++
		}
	}

	return clear
}
