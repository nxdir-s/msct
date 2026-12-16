// Package frames is what the tools share: writing a captured Frame as a PNG
// and reading one back, naming it by time, and cutting a grey line out of it
// for the text recogniser.
//
// Harvested frames show character and player names. They belong under
// ./frames/, which is git-ignored, and nowhere else.
package frames

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// stampLayout names a frame by local time to the millisecond.
const stampLayout string = "20060102-150405.000"

// ErrWrite is a PNG that could not be written.
type ErrWrite struct {
	Path string
	Err  error
}

func (e *ErrWrite) Error() string {
	return "writing " + e.Path + ": " + e.Err.Error()
}

func (e *ErrWrite) Unwrap() error {
	return e.Err
}

// ErrRead is a PNG that could not be read.
type ErrRead struct {
	Path string
	Err  error
}

func (e *ErrRead) Error() string {
	return "reading " + e.Path + ": " + e.Err.Error()
}

func (e *ErrRead) Unwrap() error {
	return e.Err
}

// Stamp is t as it appears in a frame's file name.
func Stamp(t time.Time) string {
	return t.Format(stampLayout)
}

// SavePNG writes f to path, creating the folder. The colours are stored
// untouched and every pixel opaque: a window's rounded corners come out
// black.
func SavePNG(path string, f *valobj.Frame) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return &ErrWrite{path, err}
	}

	img := image.NewNRGBA(image.Rect(0, 0, f.Width, f.Height))

	for y := range f.Height {
		src := f.Pix[y*f.Stride : y*f.Stride+f.Width*4]
		dst := img.Pix[y*img.Stride : y*img.Stride+f.Width*4]

		for x := range f.Width {
			dst[x*4+0] = src[x*4+2]
			dst[x*4+1] = src[x*4+1]
			dst[x*4+2] = src[x*4+0]
			dst[x*4+3] = 0xff
		}
	}

	file, err := os.Create(path)
	if err != nil {
		return &ErrWrite{path, err}
	}

	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(file, img); err != nil {
		// The package holds no logger: a close that fails too goes with
		// the cause, for the tool to report.
		if closeErr := file.Close(); closeErr != nil {
			return &valobj.ErrCleanup{Err: &ErrWrite{path, err}, Cleanup: &ErrWrite{path, closeErr}}
		}

		return &ErrWrite{path, err}
	}

	if err := file.Close(); err != nil {
		return &ErrWrite{path, err}
	}

	return nil
}

// LoadPNG reads the PNG at path as a Frame at capture scale 1: the colours
// as stored and every pixel opaque, which is what cv2.imread gives (a
// stored alpha is dropped, not multiplied in). A close that fails after
// another failure comes back with it in a *valobj.ErrCleanup.
func LoadPNG(path string) (frame *valobj.Frame, err error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, &ErrRead{path, err}
	}

	defer func() {
		closeErr := file.Close()
		if closeErr == nil {
			return
		}

		if err == nil {
			frame, err = nil, &ErrRead{path, closeErr}

			return
		}

		err = &valobj.ErrCleanup{Err: err, Cleanup: &ErrRead{path, closeErr}}
	}()

	img, err := png.Decode(file)
	if err != nil {
		return nil, &ErrRead{path, err}
	}

	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	f := &valobj.Frame{Pix: make([]uint8, w*h*4), Stride: w * 4, Width: w, Height: h, Scale: 1}

	// The two layouts PNGs of screens decode to are copied directly; any
	// other goes through the colour model.
	switch src := img.(type) {
	case *image.NRGBA:
		for y := range h {
			row := src.Pix[y*src.Stride:]
			dst := f.Pix[y*f.Stride:]

			for x := range w {
				dst[x*4+0], dst[x*4+1], dst[x*4+2], dst[x*4+3] = row[x*4+2], row[x*4+1], row[x*4+0], 0xff
			}
		}
	case *image.RGBA:
		// Decoded from a PNG without alpha, so nothing is premultiplied.
		for y := range h {
			row := src.Pix[y*src.Stride:]
			dst := f.Pix[y*f.Stride:]

			for x := range w {
				dst[x*4+0], dst[x*4+1], dst[x*4+2], dst[x*4+3] = row[x*4+2], row[x*4+1], row[x*4+0], 0xff
			}
		}
	default:
		for y := range h {
			dst := f.Pix[y*f.Stride:]

			for x := range w {
				c := color.NRGBAModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
				dst[x*4+0], dst[x*4+1], dst[x*4+2], dst[x*4+3] = c.B, c.G, c.R, 0xff
			}
		}
	}

	return f, nil
}

// Gray cuts r out of f as a grey picture (Rec. 601 luma), clipped to the
// frame. It is false when nothing of r lies inside f.
func Gray(f *valobj.Frame, r valobj.Rect) (valobj.Gray, bool) {
	x0, y0 := max(r.X, 0), max(r.Y, 0)
	x1, y1 := min(r.X+r.W, f.Width), min(r.Y+r.H, f.Height)

	if x1 <= x0 || y1 <= y0 {
		return valobj.Gray{}, false
	}

	w, h := x1-x0, y1-y0
	g := valobj.Gray{Pix: make([]uint8, w*h), Stride: w, Width: w, Height: h}

	for y := range h {
		src := f.Pix[(y0+y)*f.Stride+x0*4:]

		for x := range w {
			b, gr, rd := int(src[x*4]), int(src[x*4+1]), int(src[x*4+2])
			g.Pix[y*w+x] = uint8((114*b + 587*gr + 299*rd + 500) / 1000)
		}
	}

	return g, true
}

// Resize scales g to height pixels tall, keeping its shape, with bilinear
// sampling at pixel centres.
func Resize(g valobj.Gray, height int) valobj.Gray {
	if g.Height <= 0 || g.Width <= 0 || height <= 0 {
		return valobj.Gray{}
	}

	factor := float64(height) / float64(g.Height)
	width := max(1, int(float64(g.Width)*factor+0.5))
	out := valobj.Gray{Pix: make([]uint8, width*height), Stride: width, Width: width, Height: height}

	for y := range height {
		row := sampleAt((float64(y)+0.5)/factor-0.5, g.Height)

		for x := range width {
			col := sampleAt((float64(x)+0.5)/factor-0.5, g.Width)

			a := float64(g.Pix[row.at*g.Stride+col.at])
			b := float64(g.Pix[row.at*g.Stride+col.next])
			c := float64(g.Pix[row.next*g.Stride+col.at])
			d := float64(g.Pix[row.next*g.Stride+col.next])

			top := a + (b-a)*col.frac
			bottom := c + (d-c)*col.frac
			out.Pix[y*width+x] = uint8(top + (bottom-top)*row.frac + 0.5)
		}
	}

	return out
}

// sample is a position between two neighbouring pixels of one row or
// column: the pixel before it, the one after, and how far towards the
// latter it lies.
type sample struct {
	at   int
	next int
	frac float64
}

// sampleAt turns a position into a sample, clamped to 0..size-1.
func sampleAt(pos float64, size int) sample {
	if pos <= 0 {
		return sample{}
	}

	if pos >= float64(size-1) {
		return sample{at: size - 1, next: size - 1}
	}

	i := int(pos)

	return sample{at: i, next: i + 1, frac: pos - float64(i)}
}
