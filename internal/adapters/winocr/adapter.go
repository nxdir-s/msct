package winocr

import (
	"context"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

const (
	// DefaultTimeout bounds the reading of one picture, as with
	// adapters/vision. The first one of a process loads the recognizer's
	// model and takes far longer than the rest.
	DefaultTimeout time.Duration = 15 * time.Second

	// DefaultLanguage is the language the recognizer is asked for first
	// (WithLanguage): the game's text is English.
	DefaultLanguage string = "en-US"

	// pollEvery is how often a recognition's status is asked for.
	pollEvery time.Duration = time.Millisecond

	opRead string = "text recognition"
)

// Adapter implements ports.TextRecognizer over Windows.Media.Ocr.
//
// The recognizer and the two factories each picture needs are made on the
// first ReadLines and kept until Close, under the process's multithreaded
// apartment, which the adapter keeps alive (CoIncrementMTAUsage) while it
// holds them. A recognizer that cannot be made is made again at the next
// call. ReadLines and Close may be called from any goroutine; one call runs
// at a time.
type Adapter struct {
	logger *slog.Logger
	sys    system

	timeout  time.Duration
	padding  int
	language string

	// now, sleep and every pace the polling of a recognition's status:
	// the clock, time.Sleep and pollEvery, fakes in the tests.
	now   func() time.Time
	sleep func(d time.Duration)
	every time.Duration

	// mu is held for the whole of a ReadLines or a Close, and guards live.
	mu sync.Mutex
	// live is what is kept between calls, nil before the first and after
	// Close.
	live *session
}

type Option func(a *Adapter)

// WithTimeout bounds the reading of one picture. The default is
// DefaultTimeout; a context deadline that comes sooner wins.
func WithTimeout(d time.Duration) Option {
	return func(a *Adapter) {
		if d > 0 {
			a.timeout = d
		}
	}
}

// WithPadding sets how many pixels of margin, of the picture's own edge
// colour, go round each picture before it is read. The default is
// DefaultPadding; 0 adds none, and a negative number is ignored.
func WithPadding(px int) Option {
	return func(a *Adapter) {
		if px >= 0 {
			a.padding = px
		}
	}
}

// WithLanguage sets the BCP-47 tag of the language the recognizer is asked
// for first, before the user's profile languages. The default is
// DefaultLanguage; an empty tag asks for the profile's languages only.
func WithLanguage(tag string) Option {
	return func(a *Adapter) {
		a.language = tag
	}
}

// withSystem has the adapter call sys in place of the Windows Runtime.
func withSystem(sys system) Option {
	return func(a *Adapter) {
		a.sys = sys
	}
}

// withClock paces the polling of a recognition's status with now and
// sleep, in place of the clock and time.Sleep.
func withClock(now func() time.Time, sleep func(d time.Duration)) Option {
	return func(a *Adapter) {
		a.now = now
		a.sleep = sleep
	}
}

func NewAdapter(logger *slog.Logger, opts ...Option) *Adapter {
	adapter := &Adapter{
		logger:   logger,
		timeout:  DefaultTimeout,
		padding:  DefaultPadding,
		language: DefaultLanguage,
		now:      time.Now,
		sleep:    time.Sleep,
		every:    pollEvery,
	}

	for i := range opts {
		opts[i](adapter)
	}

	if adapter.sys == nil {
		adapter.sys = newSystem(logger)
	}

	return adapter
}

// ReadLines returns one string per image, in order, empty where nothing was
// read. Each picture is taken for a single line of text; the words the
// recognizer finds are joined left to right with spaces. It returns
// *ErrBadImage for a malformed picture, *ErrNoLanguage when Windows has no
// OCR language to read with, *valobj.ErrTimeout when a recognition does not
// answer in time, and *valobj.ErrPlatform when the system refuses.
//
// Every system call of one ReadLines is made on the calling goroutine, with
// its OS thread locked until it returns.
func (a *Adapter) ReadLines(ctx context.Context, images []valobj.Gray) ([]string, error) {
	lines := make([]string, len(images))
	if len(images) == 0 {
		return lines, nil
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	for i := range images {
		if !valid(&images[i]) {
			return nil, &ErrBadImage{Index: i}
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	s, err := a.open()
	if err != nil {
		a.logger.DebugContext(ctx, "text recognition could not start", slog.String("err", err.Error()))

		return nil, err
	}

	for i := range images {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		line, err := a.read(ctx, s, &images[i], a.timeoutFor(ctx))
		if err != nil {
			a.logger.DebugContext(ctx, "text recognition failed", slog.Int("image", i), slog.String("err", err.Error()))

			return nil, err
		}

		lines[i] = line
	}

	return lines, nil
}

// Close lets go of the recognizer, the factories and the apartment. It may
// be called more than once, and before any ReadLines; a ReadLines after it
// makes them again.
func (a *Adapter) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.live == nil {
		return nil
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	s := a.live
	a.live = nil

	return a.end(s)
}

// timeoutFor is the time one picture may take: the adapter's timeout, or
// what is left before the context's deadline when that is less.
func (a *Adapter) timeoutFor(ctx context.Context) time.Duration {
	timeout := a.timeout

	if deadline, ok := ctx.Deadline(); ok {
		if left := time.Until(deadline); left < timeout {
			timeout = left
		}
	}

	return timeout
}

// cleanup is err after a cleanup that answered cleanupErr: the cleanup's
// error when it is the only one; when there are two, err, and the cleanup's
// is logged.
func (a *Adapter) cleanup(err, cleanupErr error) error {
	switch {
	case cleanupErr == nil:
		return err
	case err == nil:
		return cleanupErr
	default:
		a.logger.Warn("freeing a text recognition object failed", slog.String("err", cleanupErr.Error()))

		return err
	}
}
