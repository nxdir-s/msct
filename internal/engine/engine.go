// Package engine is the look loop. One goroutine, the one inside Run, owns
// every stateful domain object: it asks ports.Watcher to look at the game,
// and between looks it runs the commands waiting in its mailbox, stamped
// with its own clock. It implements ports.Mailbox, recovers from a panic in
// a look and tries again five seconds later, and on shutdown flushes the
// open log stretch through Watcher.ProcessStop, once.
//
// The loop looks, then waits what is left of the tick, but never less than a
// tenth of a second; after a look that broke, it waits five seconds.
// Commands do not wait for the tick, and stopping is a cancelled context.
package engine

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

const (
	// DefaultTick is the time from the start of one look to the start of
	// the next.
	DefaultTick time.Duration = 1500 * time.Millisecond

	// DefaultRetry is the pause after a look that panicked.
	DefaultRetry time.Duration = 5 * time.Second

	// MinPause is the least time between two looks, however long a look
	// took.
	MinPause time.Duration = 100 * time.Millisecond

	// StopTimeout is how long the last flush may take once the context is
	// cancelled.
	StopTimeout time.Duration = 5 * time.Second

	// mailboxSize is how many commands may wait for the engine. A click
	// is run within moments, so this is never near full; Submit waits when
	// it is.
	mailboxSize int = 64
)

// ErrStopped is a command sent to an engine that has stopped: nothing will
// run it.
type ErrStopped struct{}

func (e *ErrStopped) Error() string {
	return "the engine has stopped"
}

// ErrAlreadyRun is a second Run of the same engine. An engine runs once: its
// domain objects have one owner.
type ErrAlreadyRun struct{}

func (e *ErrAlreadyRun) Error() string {
	return "the engine was already run"
}

// SystemClock is the ports.Clock of production: the machine's time.
type SystemClock struct{}

// NewSystemClock returns the machine's clock.
func NewSystemClock() *SystemClock {
	return &SystemClock{}
}

// Now is the time on the machine's clock.
func (c *SystemClock) Now() time.Time {
	return time.Now()
}

// LookEngine is the look loop and its mailbox.
type LookEngine struct {
	watcher ports.Watcher
	logger  *slog.Logger
	clock   ports.Clock

	tick  time.Duration
	retry time.Duration
	paced bool

	mailbox chan valobj.Command
	// stopped is closed when Run is over: after that Submit refuses.
	stopped chan struct{}
	ran     atomic.Bool

	// lookErr is the last look's error as text, so one that repeats at
	// every tick is logged once. Only Run's goroutine touches it.
	lookErr string
}

// Option sets one optional part of a LookEngine.
type Option func(e *LookEngine)

// WithTick sets the time from one look to the next. Zero or less keeps the
// default.
func WithTick(d time.Duration) Option {
	return func(e *LookEngine) {
		if d > 0 {
			e.tick = d
		}
	}
}

// WithClock sets the clock every look and command is stamped with. A replay
// passes one that follows its frames.
func WithClock(c ports.Clock) Option {
	return func(e *LookEngine) {
		if c != nil {
			e.clock = c
		}
	}
}

// WithRetry sets the pause after a look that panicked. Zero or less keeps
// the default.
func WithRetry(d time.Duration) Option {
	return func(e *LookEngine) {
		if d > 0 {
			e.retry = d
		}
	}
}

// WithoutPacing makes the engine take one look straight after the other,
// for a replay, whose clock is not the machine's. A look that panicked is
// not waited for either.
func WithoutPacing() Option {
	return func(e *LookEngine) {
		e.paced = false
	}
}

// NewLookEngine returns an engine that drives watcher. Nothing runs until
// Run.
func NewLookEngine(watcher ports.Watcher, logger *slog.Logger, opts ...Option) *LookEngine {
	e := &LookEngine{
		watcher: watcher,
		logger:  logger,
		clock:   NewSystemClock(),
		tick:    DefaultTick,
		retry:   DefaultRetry,
		paced:   true,
		mailbox: make(chan valobj.Command, mailboxSize),
		stopped: make(chan struct{}),
	}

	for i := range opts {
		opts[i](e)
	}

	return e
}

// Submit queues cmd for the engine goroutine, which runs it between two
// looks. It is safe from any goroutine and returns once the command is
// queued; it answers *ErrStopped once the engine has stopped, and ctx's
// error when ctx ends while the mailbox is full.
func (e *LookEngine) Submit(ctx context.Context, cmd valobj.Command) error {
	select {
	case <-e.stopped:
		return &ErrStopped{}
	default:
	}

	select {
	case e.mailbox <- cmd:
		return nil
	case <-e.stopped:
		return &ErrStopped{}
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Run is the loop: it runs the waiting commands, takes a look, and waits
// for the next tick, running each command that arrives meanwhile at once.
// It returns after ctx is cancelled, having run the commands still waiting
// and then Watcher.ProcessStop, exactly once; the error is ProcessStop's.
//
// Everything the Watcher is asked happens on the goroutine that called Run.
func (e *LookEngine) Run(ctx context.Context) error {
	if e.ran.Swap(true) {
		return &ErrAlreadyRun{}
	}

	defer close(e.stopped)

	for {
		e.runWaiting(ctx)

		if ctx.Err() != nil {
			break
		}

		began := time.Now()
		pause := e.pauseAfter(e.look(ctx), began)

		if !e.wait(ctx, pause) {
			break
		}
	}

	// The context is cancelled, and the last flush must still go through.
	last, cancel := context.WithTimeout(context.WithoutCancel(ctx), StopTimeout)
	defer cancel()

	e.runWaiting(last)

	return e.stop(last)
}

// pauseAfter is how long to wait after a look that began at began: what is
// left of the tick, or the retry pause when the look panicked.
func (e *LookEngine) pauseAfter(panicked bool, began time.Time) time.Duration {
	switch {
	case !e.paced:
		return 0
	case panicked:
		return e.retry
	default:
		return max(e.tick-time.Since(began), min(MinPause, e.tick))
	}
}

// look takes one look, and is true when it panicked. A panic is logged with
// its stack; an error is logged when it is not the one the look before gave.
func (e *LookEngine) look(ctx context.Context) (panicked bool) {
	defer func() {
		cause := recover()
		if cause == nil {
			return
		}

		panicked = true
		e.lookErr = ""

		e.logger.ErrorContext(ctx, "the look panicked",
			slog.String("panic", fmt.Sprint(cause)),
			slog.String("stack", string(debug.Stack())),
		)
	}()

	err := e.watcher.ProcessLook(ctx, e.clock.Now())

	switch {
	case err == nil:
		if len(e.lookErr) != 0 {
			e.logger.InfoContext(ctx, "looking works again")
		}

		e.lookErr = ""
	case ctx.Err() != nil:
		// Cut short by shutdown: nothing to say.
	case err.Error() != e.lookErr:
		e.lookErr = err.Error()
		e.logger.WarnContext(ctx, "the look failed", slog.String("error", e.lookErr))
	}

	return false
}

// wait runs commands as they arrive until d has passed, and is false when
// ctx ended first. With nothing to wait for it only checks ctx.
func (e *LookEngine) wait(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}

	timer := time.NewTimer(d)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return false
		case cmd := <-e.mailbox:
			e.command(ctx, cmd)
		case <-timer.C:
			return true
		}
	}
}

// runWaiting runs every command already in the mailbox, in the order they
// were sent.
func (e *LookEngine) runWaiting(ctx context.Context) {
	for {
		select {
		case cmd := <-e.mailbox:
			e.command(ctx, cmd)
		default:
			return
		}
	}
}

// command runs one command, stamped with the engine's clock. A command that
// fails or panics is logged and the loop goes on.
func (e *LookEngine) command(ctx context.Context, cmd valobj.Command) {
	defer func() {
		cause := recover()
		if cause == nil {
			return
		}

		e.logger.ErrorContext(ctx, "the command panicked",
			slog.String("command", cmd.Kind.String()),
			slog.String("panic", fmt.Sprint(cause)),
			slog.String("stack", string(debug.Stack())),
		)
	}()

	if ctx.Err() != nil {
		// Shutdown began while this command was being taken from the
		// mailbox. It is still run, with a context that works.
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), StopTimeout)
		defer cancel()
	}

	if err := e.watcher.ProcessCommand(ctx, cmd, e.clock.Now()); err != nil {
		e.logger.WarnContext(ctx, "the command failed",
			slog.String("command", cmd.Kind.String()),
			slog.String("error", err.Error()),
		)
	}
}

// stop asks the Watcher to flush. A panic there is logged; Run still
// returns.
func (e *LookEngine) stop(ctx context.Context) (err error) {
	defer func() {
		cause := recover()
		if cause == nil {
			return
		}

		e.logger.ErrorContext(ctx, "the last flush panicked",
			slog.String("panic", fmt.Sprint(cause)),
			slog.String("stack", string(debug.Stack())),
		)

		err = &ErrStopPanicked{Cause: fmt.Sprint(cause)}
	}()

	err = e.watcher.ProcessStop(ctx, e.clock.Now())
	if err != nil {
		e.logger.ErrorContext(ctx, "the last flush failed", slog.String("error", err.Error()))
	}

	return err
}

// ErrStopPanicked is the last flush having panicked: the open log stretch
// may not have been written.
type ErrStopPanicked struct {
	Cause string
}

func (e *ErrStopPanicked) Error() string {
	return "the last flush panicked: " + e.Cause
}
