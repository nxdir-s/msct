// Package replay is an outbound adapter behind ports.Windows, ports.Capture
// and ports.Clock that serves a folder of timestamped PNGs instead of a
// live game: a session that was captured once is looked at again, as fast
// as the machine goes and the same way every time. tools/replay and the
// tests use it.
//
// The pictures are the ones tools/capture writes, whole-window captures
// named "frame-20060102-150405.000.png". They are served oldest first, one
// per capture; the clock says the time in the name of the picture the next
// capture will serve, so each look is stamped with the moment its picture
// was taken.
//
// A PNG does not say how many pixels a point of its window was. WithScale
// tells the adapter (2 for a capture from a Retina display), and the frames
// carry it, which is what lets domain.GameWindow measure the title bar.
//
// An Adapter is not safe for use from several goroutines: the engine
// goroutine owns it.
package replay

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

const (
	// WindowID is the number of the one window a replay has.
	WindowID uint32 = 1

	// prefix, stampLayout and suffix make up a frame's file name, as
	// tools/capture writes it.
	prefix      string = "frame-"
	stampLayout string = "20060102-150405.000"
	suffix      string = ".png"

	// owner and title are what the replayed window is called. The owner
	// is one domain.GameWindow's default rule takes for the game.
	owner string = "MapleStory (replay)"
	title string = "MapleStory"
)

// ErrNoFrames is a folder without a single frame to replay.
type ErrNoFrames struct {
	Dir string
}

func (e *ErrNoFrames) Error() string {
	return "no frame-<date>-<time>.png files in " + e.Dir
}

// ErrRead is a folder or a picture that could not be read.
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

// Frame is one picture of the folder: its file and the time in its name.
type Frame struct {
	Name string
	At   time.Time
}

// Adapter serves the frames of one folder.
type Adapter struct {
	logger *slog.Logger
	dir    string
	scale  float64
	limit  int

	frames []Frame
	// next is the frame the next capture serves.
	next int
	// window is the replayed window, sized by the first frame.
	window entity.Window
}

// Option sets one optional part of an Adapter.
type Option func(a *Adapter)

// WithScale says how many pixels a point of the captured window was: 1 for
// an ordinary display, 2 for a Retina one. Zero or less keeps 1.
func WithScale(scale float64) Option {
	return func(a *Adapter) {
		if scale > 0 {
			a.scale = scale
		}
	}
}

// WithLimit replays only the first n frames. Zero or less replays all.
func WithLimit(n int) Option {
	return func(a *Adapter) {
		a.limit = n
	}
}

// NewAdapter lists the frames of dir, oldest first. Files that are not
// named like a frame are left alone. It answers *ErrRead when the folder
// cannot be read and *ErrNoFrames when it holds no frame.
func NewAdapter(logger *slog.Logger, dir string, opts ...Option) (*Adapter, error) {
	a := &Adapter{logger: logger, dir: dir, scale: 1}

	for i := range opts {
		opts[i](a)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, &ErrRead{Path: dir, Err: err}
	}

	for i := range entries {
		name := entries[i].Name()

		if entries[i].IsDir() || !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
			continue
		}

		// The stamps are local times without a zone; read as UTC they
		// keep their distances, which is all a replay needs, and the
		// same folder replays the same way on any machine.
		at, err := time.ParseInLocation(stampLayout, name[len(prefix):len(name)-len(suffix)], time.UTC)
		if err != nil {
			continue
		}

		a.frames = append(a.frames, Frame{Name: name, At: at})
	}

	if len(a.frames) == 0 {
		return nil, &ErrNoFrames{Dir: dir}
	}

	sort.SliceStable(a.frames, func(i, j int) bool { return a.frames[i].At.Before(a.frames[j].At) })

	if a.limit > 0 && a.limit < len(a.frames) {
		a.frames = a.frames[:a.limit]
	}

	size, err := sizeOf(a.logger, filepath.Join(dir, a.frames[0].Name))
	if err != nil {
		return nil, err
	}

	a.window = entity.Window{
		ID:       WindowID,
		Owner:    owner,
		Title:    title,
		Width:    float64(size.Width) / a.scale,
		Height:   float64(size.Height) / a.scale,
		OnScreen: true,
	}

	return a, nil
}

// Frames is the frames to replay, oldest first.
func (a *Adapter) Frames() []Frame {
	return append([]Frame(nil), a.frames...)
}

// Size is the first frame's size in pixels.
func (a *Adapter) Size() image.Point {
	return image.Pt(int(a.window.Width*a.scale+0.5), int(a.window.Height*a.scale+0.5))
}

// Served is how many frames have been handed out.
func (a *Adapter) Served() int {
	return a.next
}

// Ended is true once every frame has been handed out.
func (a *Adapter) Ended() bool {
	return a.next >= len(a.frames)
}

// Now is the time the picture the next capture serves was taken, and after
// the last one, the time of the last.
func (a *Adapter) Now() time.Time {
	return a.frames[min(a.next, len(a.frames)-1)].At
}

// List is the one replayed window.
func (a *Adapter) List(context.Context) ([]entity.Window, error) {
	return []entity.Window{a.window}, nil
}

// Find is the replayed window, whatever the rule: a replay has no other.
// Only a match that names another window's number finds nothing.
func (a *Adapter) Find(_ context.Context, match valobj.WindowMatch) (*entity.Window, error) {
	if match.ID != 0 && match.ID != WindowID {
		return nil, &valobj.ErrNoWindow{}
	}

	w := a.window

	return &w, nil
}

// Bounds is the replayed window, when id is its number, and
// *valobj.ErrNoWindow for any other.
func (a *Adapter) Bounds(_ context.Context, id uint32) (*entity.Window, error) {
	if id != WindowID {
		return nil, &valobj.ErrNoWindow{}
	}

	w := a.window

	return &w, nil
}

// Frontmost is the replayed window.
func (a *Adapter) Frontmost(context.Context) (*entity.Window, error) {
	w := a.window

	return &w, nil
}

// ScreenAccess is always granted: nothing is captured.
func (a *Adapter) ScreenAccess(context.Context, bool) (bool, error) {
	return true, nil
}

// Window serves the next frame as a picture of the whole window, and moves
// on to the one after it, also when this one could not be read (*ErrRead).
// After the last frame it keeps answering *valobj.ErrNoWindow: the game is
// gone.
func (a *Adapter) Window(ctx context.Context, id uint32) (*valobj.Frame, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if id != WindowID || a.next >= len(a.frames) {
		return nil, &valobj.ErrNoWindow{}
	}

	path := filepath.Join(a.dir, a.frames[a.next].Name)
	a.next++

	frame, err := load(a.logger, path)
	if err != nil {
		a.logger.WarnContext(ctx, "frame skipped", slog.String("error", err.Error()))

		return nil, err
	}

	frame.Scale = a.scale

	return frame, nil
}

// sizeOf reads the size of the PNG at path from its header. A close that
// fails after another failure is logged to logger.
func sizeOf(logger *slog.Logger, path string) (cfg image.Config, err error) {
	file, err := os.Open(path)
	if err != nil {
		return image.Config{}, &ErrRead{Path: path, Err: err}
	}

	defer func() {
		err = closeFile(logger, file, path, err)
	}()

	cfg, err = png.DecodeConfig(file)
	if err != nil {
		return image.Config{}, &ErrRead{Path: path, Err: err}
	}

	return cfg, nil
}

// load reads the PNG at path as a Frame: the colours as stored and every
// pixel opaque, as the capture that wrote it had them. A close that fails
// after another failure is logged to logger.
func load(logger *slog.Logger, path string) (frame *valobj.Frame, err error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, &ErrRead{Path: path, Err: err}
	}

	defer func() {
		err = closeFile(logger, file, path, err)
		if err != nil {
			frame = nil
		}
	}()

	img, err := png.Decode(file)
	if err != nil {
		return nil, &ErrRead{Path: path, Err: err}
	}

	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	f := &valobj.Frame{Pix: make([]uint8, w*h*4), Stride: w * 4, Width: w, Height: h}

	// The layouts PNGs of screens decode to are copied directly (one
	// without alpha decodes to RGBA with nothing premultiplied); any other
	// goes through the colour model.
	var pix []uint8

	stride := 0

	switch src := img.(type) {
	case *image.NRGBA:
		pix, stride = src.Pix, src.Stride
	case *image.RGBA:
		pix, stride = src.Pix, src.Stride
	}

	for y := range h {
		dst := f.Pix[y*f.Stride:]

		if pix != nil {
			row := pix[y*stride:]

			for x := range w {
				dst[x*4+0], dst[x*4+1], dst[x*4+2], dst[x*4+3] = row[x*4+2], row[x*4+1], row[x*4+0], 0xff
			}

			continue
		}

		for x := range w {
			c := color.NRGBAModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			dst[x*4+0], dst[x*4+1], dst[x*4+2], dst[x*4+3] = c.B, c.G, c.R, 0xff
		}
	}

	return f, nil
}

// closeFile closes the picture read from path. err is the read's own
// error: when there is one, a close that fails too is logged and err is
// returned; otherwise the close's error is.
func closeFile(logger *slog.Logger, file *os.File, path string, err error) error {
	closeErr := file.Close()
	if closeErr == nil {
		return err
	}

	if err != nil {
		logger.Warn("closing a frame failed", slog.String("path", path), slog.String("error", closeErr.Error()))

		return err
	}

	return &ErrRead{Path: path, Err: closeErr}
}
