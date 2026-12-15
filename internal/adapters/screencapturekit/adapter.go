// Package screencapturekit is the outbound adapter behind ports.Capture on
// macOS: one window alone, without the windows above it
// (SCContentFilter desktopIndependentWindow with SCScreenshotManager), with
// no cursor, no shadow, sRGB, BGRA and an explicit capture resolution and
// size, so the frame is the window's own pixels and nothing is resampled.
//
// It is a platform pair: capture.go with shim_darwin.{h,m} on macOS, and
// capture_other.go, which answers *valobj.ErrUnsupported, everywhere else.
// CGWindowListCreateImage, which the SDK marks obsoleted, is kept as
// MethodWindowList, found at run time, for comparison (tools/doctor
// -legacy). It is used only when asked for with WithMethod: the adapter
// never falls back to it by itself.
package screencapturekit

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

const (
	// DefaultTimeout bounds each wait for a completion handler.
	DefaultTimeout time.Duration = 3 * time.Second

	opCapture  string = "window capture"
	permission string = "Screen Recording"
)

// Resolution is the size the picture is asked for.
type Resolution uint8

const (
	// ResolutionNominal is one pixel per point of the window.
	ResolutionNominal Resolution = iota + 1
	// ResolutionBest is the display's backing pixels: two per point on a
	// Retina display.
	ResolutionBest
)

// Method is the system call that takes the picture.
type Method uint8

const (
	// MethodScreenshot is ScreenCaptureKit's SCScreenshotManager.
	MethodScreenshot Method = iota + 1
	// MethodWindowList is CGWindowListCreateImage, found with dlsym.
	MethodWindowList
)

// Shot is one picture with what the system said about it. tools/doctor
// prints it; ports.Capture hands on only the Frame.
type Shot struct {
	Frame *valobj.Frame

	// WindowWidth and WindowHeight are the window's frame in points when
	// the picture was taken.
	WindowWidth  float64
	WindowHeight float64
	// DisplayScale is the backing pixels per point of the window's
	// display as ScreenCaptureKit reports it, zero with MethodWindowList.
	DisplayScale float64

	// ColorSpace names the colour space the system delivered. Converted
	// is true when the picture had to be redrawn into BGRA sRGB.
	ColorSpace string
	Converted  bool

	// Lookup is the time spent finding the window (zero when it was
	// remembered) and Capture the time the screenshot itself took.
	Lookup  time.Duration
	Capture time.Duration
}

// Adapter implements ports.Capture over ScreenCaptureKit. It remembers the
// window it last pictured, so Close must be called when it is done with.
type Adapter struct {
	logger     *slog.Logger
	timeout    time.Duration
	resolution Resolution
	method     Method

	// mu guards session: the system calls are made one at a time.
	mu      sync.Mutex
	session session
}

type Option func(a *Adapter)

// WithTimeout bounds each wait for the system. The default is
// DefaultTimeout; a context deadline that comes sooner wins.
func WithTimeout(d time.Duration) Option {
	return func(a *Adapter) {
		if d > 0 {
			a.timeout = d
		}
	}
}

// WithResolution chooses points or backing pixels. The default is
// ResolutionBest: measured with tools/doctor, Nexon's client draws the game
// at the display's backing pixels (a 1366x768 window on a Retina display is
// 2732x1536 game pixels), so a nominal picture is a blurred half-size copy.
func WithResolution(r Resolution) Option {
	return func(a *Adapter) {
		if r == ResolutionNominal || r == ResolutionBest {
			a.resolution = r
		}
	}
}

// WithMethod chooses the system call. The default is MethodScreenshot.
func WithMethod(m Method) Option {
	return func(a *Adapter) {
		if m == MethodScreenshot || m == MethodWindowList {
			a.method = m
		}
	}
}

func NewAdapter(logger *slog.Logger, opts ...Option) *Adapter {
	adapter := &Adapter{
		logger:     logger,
		timeout:    DefaultTimeout,
		resolution: ResolutionBest,
		method:     MethodScreenshot,
	}

	for i := range opts {
		opts[i](adapter)
	}

	return adapter
}

// Window returns the whole window id as a Frame: title bar included, no
// shadow, no cursor, nothing that sits above it. It returns
// *valobj.ErrNoPermission without the Screen Recording permission,
// *valobj.ErrNoWindow when id is gone, *valobj.ErrTimeout when the system
// does not answer and *valobj.ErrPlatform for any other refusal.
func (a *Adapter) Window(ctx context.Context, id uint32) (*valobj.Frame, error) {
	shot, err := a.Shot(ctx, id)
	if err != nil {
		return nil, err
	}

	return shot.Frame, nil
}

// Shot is Window with the system's details kept.
func (a *Adapter) Shot(ctx context.Context, id uint32) (*Shot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	timeout := a.timeout

	if deadline, ok := ctx.Deadline(); ok {
		if left := time.Until(deadline); left < timeout {
			timeout = left
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	shot, err := a.session.shot(id, a.method, a.resolution, timeout)
	if err != nil {
		a.logger.DebugContext(ctx, "capture failed", slog.Uint64("window", uint64(id)), slog.String("err", err.Error()))

		return nil, err
	}

	a.logger.DebugContext(ctx, "captured",
		slog.Uint64("window", uint64(id)),
		slog.Int("width", shot.Frame.Width),
		slog.Int("height", shot.Frame.Height),
		slog.Float64("scale", shot.Frame.Scale),
		slog.Duration("lookup", shot.Lookup),
		slog.Duration("capture", shot.Capture),
	)

	return shot, nil
}

// Close forgets the remembered window. The Adapter may be used again.
func (a *Adapter) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.session.close()

	return nil
}
