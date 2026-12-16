package main

import (
	"image"
	"path/filepath"
	"strconv"
	"strings"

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

// black is the share of the pixels of f that are pure black (0, 0, 0). A
// capture that is (almost) all black did not get the window's pixels: GDI's
// PrintWindow gives such a picture of a window it cannot draw.
func black(f *valobj.Frame) float64 {
	if f.Width == 0 || f.Height == 0 {
		return 0
	}

	dark := 0

	for y := range f.Height {
		row := f.Pix[y*f.Stride:]

		for x := range f.Width {
			if p := row[x*4:]; p[0] == 0 && p[1] == 0 && p[2] == 0 {
				dark++
			}
		}
	}

	return float64(dark) / float64(f.Width*f.Height)
}

// beside is path with suffix put before its extension:
// "frames/doctor.png" and "-window" give "frames/doctor-window.png".
func beside(path, suffix string) string {
	ext := filepath.Ext(path)

	return strings.TrimSuffix(path, ext) + suffix + ext
}

// pixels is a rectangle of screen pixels as text: "-8,0 1382x807".
func pixels(r image.Rectangle) string {
	return strconv.Itoa(r.Min.X) + "," + strconv.Itoa(r.Min.Y) + " " + strconv.Itoa(r.Dx()) + "x" + strconv.Itoa(r.Dy())
}

// dpiText is a DPI the system gave, as text with its scale, or says it gave
// none (0).
func dpiText(dpi uint32) string {
	if dpi == 0 {
		return "DPI unknown"
	}

	return strconv.FormatUint(uint64(dpi), 10) + " DPI (" + strconv.FormatFloat(float64(dpi)/96, 'f', -1, 64) + "x)"
}
