// Package gdi is the outbound adapter behind ports.Capture on Windows: one
// window's picture with PrintWindow (PW_CLIENTONLY|PW_RENDERFULLCONTENT)
// into a top-down 32-bit DIB section on a memory DC, copied into Go memory
// as a valobj.Frame of B, G, R, A rows, with every alpha set to 255.
//
// The Frame is the window's client area, as ports.Windows reports a
// window's frame on Windows (adapters/win32), so domain.Rules.Window
// .MaxTitleBar is 0 there (internal/platformrules). Frame.Scale is the
// client area's width in pixels at capture time over the window's width in
// points, which the adapter asks ports.Windows' Bounds for first. A
// minimised window, or one whose client area is empty, is
// *valobj.ErrPlatform without a PrintWindow, which domain.GameWindow reports
// as minimised (the window is listed off screen). A PrintWindow that
// answers FALSE is *valobj.ErrPlatform; a black picture is never taken for
// a failure.
//
// The picture is taken on a goroutine of its own, with its OS thread
// locked and, where user32 has the calls, in the window's own DPI awareness
// context (SetThreadDpiAwarenessContext with GetWindowDpiAwarenessContext),
// so that a DPI-virtualised window is pictured at its own size. The wait is
// bounded (DefaultTimeout, or the context's deadline when it comes sooner);
// a shot that answers late frees its own DC and bitmap, and only one shot
// runs at a time, so a window that never answers ties up one thread, not
// one per look.
//
// It is a platform pair: shooter_windows.go makes the system calls on
// Windows, and shooter_other.go answers *valobj.ErrUnsupported everywhere
// else. Every decision is plain Go in the untagged files, behind the small
// shooter interface, and is tested on every system with a fake.
package gdi

import (
	"context"
	"errors"
	"log/slog"
	"runtime"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

const (
	// DefaultTimeout bounds each shot.
	DefaultTimeout time.Duration = 3 * time.Second

	opCapture string = "window capture"
)

// Shot is one picture with what the system said about it. tools/doctor
// prints it; ports.Capture hands on only the Frame.
type Shot struct {
	Frame *valobj.Frame

	// WindowWidth and WindowHeight are the window's frame in points (its
	// client area), as ports.Windows' Bounds answered just before the
	// picture was taken.
	WindowWidth  float64
	WindowHeight float64
	// ClientWidth and ClientHeight are the client area in pixels when the
	// picture was taken, in the window's own DPI awareness.
	ClientWidth  int
	ClientHeight int
	// ClientOnly is true when the picture is the client area, false when
	// it is the whole window, frame included (WithClientOnly).
	ClientOnly bool

	// WindowDPI is the window's DPI (GetDpiForWindow) and MonitorDPI the
	// effective DPI of the display it is mostly on (GetDpiForMonitor),
	// each 0 when the system could not say.
	WindowDPI  uint32
	MonitorDPI uint32

	// Capture is the time the shot took, from asking for it to the pixels
	// in Go memory.
	Capture time.Duration
}

// Adapter implements ports.Capture over GDI's PrintWindow. It keeps no
// system object between shots. It may be called from several goroutines at
// once; the shots themselves are taken one at a time.
type Adapter struct {
	logger  *slog.Logger
	windows ports.Windows
	shoot   shooter

	timeout    time.Duration
	clientOnly bool

	// slot holds one token while a shot runs, so a shot the system has not
	// answered keeps the next ones waiting instead of starting a thread of
	// their own.
	slot chan struct{}
}

type Option func(a *Adapter)

// WithTimeout bounds each shot. The default is DefaultTimeout; a context
// deadline that comes sooner wins.
func WithTimeout(d time.Duration) Option {
	return func(a *Adapter) {
		if d > 0 {
			a.timeout = d
		}
	}
}

// WithClientOnly chooses the client area (true, the default, which is what
// ports.Capture promises on Windows) or the whole window, frame and title
// bar included (false, PrintWindow without PW_CLIENTONLY), which
// tools/doctor takes to compare. Frame.Scale comes from the client area
// either way.
func WithClientOnly(clientOnly bool) Option {
	return func(a *Adapter) {
		a.clientOnly = clientOnly
	}
}

// NewAdapter builds the adapter. windows answers each window's frame in
// points (Bounds), which Frame.Scale is measured against.
func NewAdapter(logger *slog.Logger, windows ports.Windows, opts ...Option) *Adapter {
	adapter := &Adapter{
		logger:     logger,
		windows:    windows,
		timeout:    DefaultTimeout,
		clientOnly: true,
		slot:       make(chan struct{}, 1),
	}

	for i := range opts {
		opts[i](adapter)
	}

	if adapter.shoot == nil {
		adapter.shoot = newShooter(logger)
	}

	return adapter
}

// Window returns window id's client area as a Frame. It returns
// *valobj.ErrNoWindow when id is gone, *valobj.ErrTimeout when the system
// does not answer in time, and *valobj.ErrPlatform for a minimised window,
// an empty client area or a call that fails.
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

	w, err := a.windows.Bounds(ctx, id)
	if err != nil {
		return nil, err
	}

	if !(w.Width > 0) || !(w.Height > 0) {
		return nil, &valobj.ErrPlatform{Op: opCapture, Detail: detailEmpty}
	}

	start := time.Now()

	pic, err := a.wait(ctx, handleOf(id))
	if err != nil {
		a.logger.DebugContext(ctx, "capture failed", slog.Uint64("window", uint64(id)), slog.String("error", err.Error()))

		return nil, err
	}

	frame, err := frameOf(pic.pix, int(pic.size.width), int(pic.size.height), scaleOf(pic.client.width, w.Width))
	if err != nil {
		return nil, err
	}

	shot := &Shot{
		Frame:        frame,
		WindowWidth:  w.Width,
		WindowHeight: w.Height,
		ClientWidth:  int(pic.client.width),
		ClientHeight: int(pic.client.height),
		ClientOnly:   a.clientOnly,
		WindowDPI:    pic.windowDPI,
		MonitorDPI:   pic.monitorDPI,
		Capture:      time.Since(start),
	}

	a.logger.DebugContext(ctx, "captured",
		slog.Uint64("window", uint64(id)),
		slog.Int("width", frame.Width),
		slog.Int("height", frame.Height),
		slog.Float64("scale", frame.Scale),
		slog.Duration("capture", shot.Capture),
	)

	return shot, nil
}

// Close frees what the adapter keeps between shots: nothing, as each shot
// makes and frees its own DC and bitmap. It is there so that the adapter
// stands where screencapturekit's does, and may be called more than once.
func (a *Adapter) Close() error {
	return nil
}

// answer is what a shot's goroutine hands back.
type answer struct {
	picture *picture
	err     error
}

// wait takes a picture of window h on a goroutine of its own and waits for
// it, for the adapter's timeout or until the context's deadline when that
// comes sooner. A shot still running from an earlier call is waited for
// first, within the same bound.
func (a *Adapter) wait(ctx context.Context, h uintptr) (*picture, error) {
	timeout := a.timeout

	if deadline, ok := ctx.Deadline(); ok {
		if left := time.Until(deadline); left < timeout {
			timeout = left
		}
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case a.slot <- struct{}{}:
	case <-timer.C:
		return nil, &valobj.ErrTimeout{Op: opCapture, After: timeout}
	case <-ctx.Done():
		return nil, stopped(ctx, timeout)
	}

	// The channel has room for the answer, so a shot that answers after
	// the wait gave up does not block: it lets the slot go and ends.
	done := make(chan answer, 1)

	go func() {
		pic, err := a.take(h)
		<-a.slot
		done <- answer{picture: pic, err: err}
	}()

	select {
	case got := <-done:
		return got.picture, got.err
	case <-timer.C:
		return nil, &valobj.ErrTimeout{Op: opCapture, After: timeout}
	case <-ctx.Done():
		return nil, stopped(ctx, timeout)
	}
}

// stopped is the error of a wait the context ended: *valobj.ErrTimeout at
// its deadline, its own error when it was cancelled.
func stopped(ctx context.Context, timeout time.Duration) error {
	err := ctx.Err()
	if errors.Is(err, context.DeadlineExceeded) {
		return &valobj.ErrTimeout{Op: opCapture, After: timeout}
	}

	return err
}

// take is one shot of window h, on the calling goroutine's OS thread, which
// it locks: the DPIs first, in this process's own awareness, then the
// picture in the window's (enterDPI). When the window's awareness cannot be
// taken on (user32 lacks the calls, or refuses), the picture is taken in the
// process's own, and the refusal is logged at debug level; a window that is
// gone is *valobj.ErrNoWindow.
func (a *Adapter) take(h uintptr) (*picture, error) {
	windowDPI := a.dpi("window", h, a.shoot.windowDPI)
	monitorDPI := a.dpi("display", h, a.shoot.monitorDPI)

	runtime.LockOSThread()

	pic, err := a.inWindowDPI(h)
	if err != nil {
		return nil, err
	}

	pic.windowDPI, pic.monitorDPI = windowDPI, monitorDPI

	return pic, nil
}

// inWindowDPI takes the picture (draw) in window h's DPI awareness, on the
// thread take locked, and unlocks the thread after it (leave).
func (a *Adapter) inWindowDPI(h uintptr) (*picture, error) {
	old, err := a.shoot.enterDPI(h)
	if err != nil {
		// The thread's awareness did not change, so it is simply let go.
		defer runtime.UnlockOSThread()

		var gone *valobj.ErrNoWindow
		if errors.As(err, &gone) {
			return nil, err
		}

		var unsupported *valobj.ErrUnsupported
		if !errors.As(err, &unsupported) {
			a.logger.Debug("the window's DPI awareness could not be taken on: pictured in the process's own",
				slog.String("error", err.Error()))
		}

		return a.draw(h)
	}

	defer a.leave(old)

	return a.draw(h)
}

// leave puts back the thread's DPI awareness context and unlocks the
// thread. When it cannot be put back the thread stays locked, so it ends
// with the goroutine and nothing else runs on it in the window's awareness;
// that is logged.
func (a *Adapter) leave(old uintptr) {
	if err := a.shoot.leaveDPI(old); err != nil {
		a.logger.Warn("the thread's DPI awareness could not be put back: the thread ends with the shot",
			slog.String("error", err.Error()))

		return
	}

	runtime.UnlockOSThread()
}

// draw is the picture itself: a minimised window or an empty client area
// is *valobj.ErrPlatform before PrintWindow is called.
func (a *Adapter) draw(h uintptr) (*picture, error) {
	if a.shoot.iconic(h) {
		return nil, &valobj.ErrPlatform{Op: opCapture, Detail: detailMinimised}
	}

	client, err := a.shoot.clientSize(h)
	if err != nil {
		return nil, err
	}

	if client.empty() {
		return nil, &valobj.ErrPlatform{Op: opCapture, Detail: detailEmpty}
	}

	area, flags := client, pwClientOnly|pwRenderFullContent

	if !a.clientOnly {
		area, err = a.shoot.windowSize(h)
		if err != nil {
			return nil, err
		}

		if area.empty() {
			return nil, &valobj.ErrPlatform{Op: opCapture, Detail: detailEmpty}
		}

		flags = pwRenderFullContent
	}

	pix, err := a.shoot.print(h, area, flags)
	if err != nil {
		return nil, err
	}

	return &picture{pix: pix, size: area, client: client}, nil
}

// dpi is one of the DPIs Shot reports, 0 when the system could not say
// (logged at debug level unless the call is missing).
func (a *Adapter) dpi(what string, h uintptr, read func(h uintptr) (uint32, error)) uint32 {
	dpi, err := read(h)
	if err != nil {
		var unsupported *valobj.ErrUnsupported
		if !errors.As(err, &unsupported) {
			a.logger.Debug("the "+what+" DPI is not known", slog.String("error", err.Error()))
		}

		return 0
	}

	return dpi
}
