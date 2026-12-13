package engine

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// call is one thing the engine asked the fake watcher.
type call struct {
	what string // "look", "command" or "stop"
	cmd  valobj.Command
	now  time.Time
	at   time.Time // the machine's time when it began
	// live is whether the context was still good when the call began.
	live bool
}

// fakeWatcher is a ports.Watcher that notes every call. The engine promises
// to call it from one goroutine only; inside counts the calls in progress so
// a second one at the same time is caught even without the race detector.
type fakeWatcher struct {
	mu     sync.Mutex
	calls  []call
	inside atomic.Int32
	// overlapped is set when two calls ran at once.
	overlapped atomic.Bool

	// onLook, onCommand and onStop, when set, run inside the call, after
	// it was noted. n is the number of that kind of call, from 1.
	onLook    func(ctx context.Context, n int) error
	onCommand func(ctx context.Context, cmd valobj.Command) error
	onStop    func(ctx context.Context) error

	// seen gets a value after every call, for tests that wait for one.
	seen chan string
}

func newFakeWatcher() *fakeWatcher {
	return &fakeWatcher{seen: make(chan string, 4096)}
}

func (f *fakeWatcher) enter(ctx context.Context, what string, cmd valobj.Command, now time.Time) int {
	if f.inside.Add(1) != 1 {
		f.overlapped.Store(true)
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call{what: what, cmd: cmd, now: now, at: time.Now(), live: ctx.Err() == nil})

	n := 0

	for i := range f.calls {
		if f.calls[i].what == what {
			n++
		}
	}

	return n
}

func (f *fakeWatcher) leave(what string) {
	f.inside.Add(-1)

	select {
	case f.seen <- what:
	default:
	}
}

func (f *fakeWatcher) ProcessLook(ctx context.Context, now time.Time) error {
	n := f.enter(ctx, "look", valobj.Command{}, now)
	defer f.leave("look")

	if f.onLook != nil {
		return f.onLook(ctx, n)
	}

	return nil
}

func (f *fakeWatcher) ProcessCommand(ctx context.Context, cmd valobj.Command, now time.Time) error {
	f.enter(ctx, "command", cmd, now)
	defer f.leave("command")

	if f.onCommand != nil {
		return f.onCommand(ctx, cmd)
	}

	return nil
}

func (f *fakeWatcher) ProcessStop(ctx context.Context, now time.Time) error {
	f.enter(ctx, "stop", valobj.Command{}, now)
	defer f.leave("stop")

	if f.onStop != nil {
		return f.onStop(ctx)
	}

	return nil
}

// log is a copy of the calls so far.
func (f *fakeWatcher) log() []call {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]call(nil), f.calls...)
}

// count is how many calls of one kind there were.
func (f *fakeWatcher) count(what string) int {
	calls, n := f.log(), 0

	for i := range calls {
		if calls[i].what == what {
			n++
		}
	}

	return n
}

// await waits until a call of the kind what has finished.
func (f *fakeWatcher) await(t *testing.T, what string) {
	t.Helper()

	deadline := time.After(5 * time.Second)

	for {
		select {
		case got := <-f.seen:
			if got == what {
				return
			}
		case <-deadline:
			require.FailNow(t, "the engine never finished a "+what)
		}
	}
}

// fakeClock is a ports.Clock a test sets by hand.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *fakeClock) set(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = now
}

// lockedBuffer is a log sink the engine and the test may use at once.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// running is an engine started on its own goroutine.
type running struct {
	engine *LookEngine
	cancel context.CancelFunc
	done   chan error
	logs   *lockedBuffer
}

func start(watcher ports.Watcher, opts ...Option) *running {
	logs := &lockedBuffer{}
	ctx, cancel := context.WithCancel(context.Background())

	r := &running{
		engine: NewLookEngine(watcher, slog.New(slog.NewTextHandler(logs, nil)), opts...),
		cancel: cancel,
		done:   make(chan error, 1),
		logs:   logs,
	}

	go func() { r.done <- r.engine.Run(ctx) }()

	return r
}

// stop cancels the engine's context and waits for Run to return.
func (r *running) stop(t *testing.T) error {
	t.Helper()

	r.cancel()

	select {
	case err := <-r.done:
		return err
	case <-time.After(5 * time.Second):
		require.FailNow(t, "Run did not return after its context was cancelled")

		return nil
	}
}

// whats is the kinds of the calls, in order.
func whats(calls []call) []string {
	out := make([]string, 0, len(calls))

	for i := range calls {
		out = append(out, calls[i].what)
	}

	return out
}

func TestEngineIsTheMailbox(t *testing.T) {
	var mailbox ports.Mailbox = NewLookEngine(newFakeWatcher(), slog.New(slog.DiscardHandler))

	assert.NotNil(t, mailbox)

	var clock ports.Clock = NewSystemClock()

	assert.WithinDuration(t, time.Now(), clock.Now(), time.Second)
}

func TestEngineDefaults(t *testing.T) {
	e := NewLookEngine(newFakeWatcher(), slog.New(slog.DiscardHandler))

	assert.Equal(t, 1500*time.Millisecond, e.tick)
	assert.Equal(t, 5*time.Second, e.retry)
	assert.True(t, e.paced)
	assert.IsType(t, &SystemClock{}, e.clock)

	// Values that mean nothing keep the defaults.
	e = NewLookEngine(newFakeWatcher(), slog.New(slog.DiscardHandler), WithTick(0), WithRetry(-time.Second), WithClock(nil))

	assert.Equal(t, DefaultTick, e.tick)
	assert.Equal(t, DefaultRetry, e.retry)
	assert.NotNil(t, e.clock)

	clock := &fakeClock{}
	e = NewLookEngine(newFakeWatcher(), slog.New(slog.DiscardHandler), WithTick(time.Second), WithRetry(time.Minute), WithClock(clock), WithoutPacing())

	assert.Equal(t, time.Second, e.tick)
	assert.Equal(t, time.Minute, e.retry)
	assert.Same(t, clock, e.clock)
	assert.False(t, e.paced)
}

// The pause after a look: what is left of the tick, a tenth of a second at
// the least, and the retry pause after a panic.
func TestEnginePauseAfterALook(t *testing.T) {
	e := NewLookEngine(newFakeWatcher(), slog.New(slog.DiscardHandler))

	quick := e.pauseAfter(false, time.Now().Add(-20*time.Millisecond))
	assert.InDelta(t, float64(1480*time.Millisecond), float64(quick), float64(15*time.Millisecond))

	slow := e.pauseAfter(false, time.Now().Add(-3*time.Second))
	assert.Equal(t, MinPause, slow)

	assert.Equal(t, 5*time.Second, e.pauseAfter(true, time.Now()))

	// A tick shorter than the least pause is its own least pause.
	e = NewLookEngine(newFakeWatcher(), slog.New(slog.DiscardHandler), WithTick(10*time.Millisecond))
	assert.Equal(t, 10*time.Millisecond, e.pauseAfter(false, time.Now().Add(-time.Second)))

	e = NewLookEngine(newFakeWatcher(), slog.New(slog.DiscardHandler), WithoutPacing())
	assert.Zero(t, e.pauseAfter(false, time.Now()))
	assert.Zero(t, e.pauseAfter(true, time.Now()))
}

func TestEngineLooksAtEveryTickAndFlushesOnceOnStop(t *testing.T) {
	watcher := newFakeWatcher()
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := &fakeClock{now: t0}

	r := start(watcher, WithTick(5*time.Millisecond), WithClock(clock))

	for range 4 {
		watcher.await(t, "look")
	}

	require.NoError(t, r.stop(t))

	calls := watcher.log()
	kinds := whats(calls)

	require.GreaterOrEqual(t, len(calls), 5)
	assert.Equal(t, "stop", kinds[len(kinds)-1], "the flush is the last thing asked")
	assert.Equal(t, 1, watcher.count("stop"), "exactly one flush")
	assert.NotContains(t, kinds[:len(kinds)-1], "stop")

	last := calls[len(calls)-1]
	assert.True(t, last.live, "the flush gets a context that is not cancelled")

	for i := range calls {
		assert.Equal(t, t0, calls[i].now, "every call is stamped by the engine's clock")
	}

	// The looks are a tick apart, not as fast as they can go.
	for i := 1; i < len(calls)-1; i++ {
		assert.GreaterOrEqual(t, calls[i].at.Sub(calls[i-1].at), 4*time.Millisecond)
	}

	assert.False(t, watcher.overlapped.Load())
}

// Commands sent while a look is going on wait for it, then run in the order
// they were sent, before the next look.
func TestEngineRunsCommandsBetweenLooksInOrder(t *testing.T) {
	watcher := newFakeWatcher()
	inLook := make(chan struct{})
	release := make(chan struct{})

	watcher.onLook = func(_ context.Context, n int) error {
		if n == 2 {
			close(inLook)
			<-release
		}

		return nil
	}

	r := start(watcher, WithTick(time.Millisecond))

	<-inLook

	sent := []valobj.Command{
		{Kind: valobj.CommandStart},
		{Kind: valobj.CommandPickWindow, Match: valobj.WindowMatch{ID: 12}},
		{Kind: valobj.CommandPause},
		{Kind: valobj.CommandReset},
		{Kind: valobj.CommandStart},
	}

	for i := range sent {
		require.NoError(t, r.engine.Submit(context.Background(), sent[i]))
	}

	// The look is still going on: nothing was run.
	time.Sleep(20 * time.Millisecond)
	assert.Zero(t, watcher.count("command"))

	close(release)

	for range sent {
		watcher.await(t, "command")
	}

	watcher.await(t, "look")
	require.NoError(t, r.stop(t))

	calls := watcher.log()
	kinds := whats(calls)

	require.GreaterOrEqual(t, len(kinds), 8)
	assert.Equal(t, []string{"look", "look", "command", "command", "command", "command", "command", "look"}, kinds[:8])

	for i := range sent {
		assert.Equal(t, sent[i], calls[2+i].cmd, "command %d", i)
	}

	assert.False(t, watcher.overlapped.Load(), "one goroutine, one call at a time")
}

// A command does not wait for the tick: with an hour between looks it is
// run at once, stamped with the engine's clock.
func TestEngineRunsACommandPromptly(t *testing.T) {
	watcher := newFakeWatcher()
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := &fakeClock{now: t0}

	r := start(watcher, WithTick(time.Hour), WithClock(clock))

	watcher.await(t, "look")

	clock.set(t0.Add(40 * time.Second))
	sent := time.Now()

	require.NoError(t, r.engine.Submit(context.Background(), valobj.Command{Kind: valobj.CommandPause}))
	watcher.await(t, "command")

	assert.Less(t, time.Since(sent), time.Second)

	clock.set(t0.Add(50 * time.Second))
	require.NoError(t, r.engine.Submit(context.Background(), valobj.Command{Kind: valobj.CommandStart}))
	watcher.await(t, "command")

	clock.set(t0.Add(60 * time.Second))
	require.NoError(t, r.stop(t))

	calls := watcher.log()

	require.Equal(t, []string{"look", "command", "command", "stop"}, whats(calls), "no second look came in between")
	assert.Equal(t, t0, calls[0].now)
	assert.Equal(t, t0.Add(40*time.Second), calls[1].now)
	assert.Equal(t, valobj.CommandPause, calls[1].cmd.Kind)
	assert.Equal(t, t0.Add(50*time.Second), calls[2].now)
	assert.Equal(t, t0.Add(60*time.Second), calls[3].now, "the flush is stamped too")
}

func TestEngineRecoversFromAPanicInALook(t *testing.T) {
	watcher := newFakeWatcher()

	watcher.onLook = func(_ context.Context, n int) error {
		if n == 2 {
			var none []int

			_ = none[n] // index out of range
		}

		return nil
	}

	r := start(watcher, WithTick(time.Millisecond), WithRetry(60*time.Millisecond))

	for range 5 {
		watcher.await(t, "look")
	}

	require.NoError(t, r.stop(t))

	calls := watcher.log()

	require.Equal(t, []string{"look", "look", "look", "look", "look"}, whats(calls)[:5], "the loop went on after the panic")
	assert.GreaterOrEqual(t, calls[2].at.Sub(calls[1].at), 60*time.Millisecond, "it waited before trying again")
	assert.Less(t, calls[1].at.Sub(calls[0].at), 50*time.Millisecond)
	assert.Less(t, calls[3].at.Sub(calls[2].at), 50*time.Millisecond, "and then went back to the tick")
	assert.Equal(t, 1, watcher.count("stop"))

	logs := r.logs.String()
	assert.Equal(t, 1, strings.Count(logs, "the look panicked"))
	assert.Contains(t, logs, "index out of range")
	assert.Contains(t, logs, "engine_test.go", "the stack says where")
}

// While the engine waits after a panic it still runs commands, and still
// stops.
func TestEngineTakesCommandsWhileItWaitsAfterAPanic(t *testing.T) {
	watcher := newFakeWatcher()
	watcher.onLook = func(context.Context, int) error { panic("the reader broke") }

	r := start(watcher, WithTick(time.Millisecond), WithRetry(time.Hour))

	watcher.await(t, "look")

	require.NoError(t, r.engine.Submit(context.Background(), valobj.Command{Kind: valobj.CommandPause}))
	watcher.await(t, "command")

	require.NoError(t, r.stop(t))

	assert.Equal(t, []string{"look", "command", "stop"}, whats(watcher.log()))
	assert.Contains(t, r.logs.String(), "the reader broke")
}

func TestEngineRecoversFromAPanicInACommand(t *testing.T) {
	watcher := newFakeWatcher()

	watcher.onCommand = func(_ context.Context, cmd valobj.Command) error {
		switch cmd.Kind {
		case valobj.CommandReset:
			panic("reset broke")
		case valobj.CommandSetLevel:
			return &valobj.ErrBadCommand{Kind: cmd.Kind}
		default:
			return nil
		}
	}

	r := start(watcher, WithTick(time.Hour))

	watcher.await(t, "look")

	kinds := []valobj.CommandKind{valobj.CommandReset, valobj.CommandSetLevel, valobj.CommandStart}

	for i := range kinds {
		require.NoError(t, r.engine.Submit(context.Background(), valobj.Command{Kind: kinds[i]}))
		watcher.await(t, "command")
	}

	require.NoError(t, r.stop(t))

	assert.Equal(t, []string{"look", "command", "command", "command", "stop"}, whats(watcher.log()))

	logs := r.logs.String()
	assert.Contains(t, logs, "the command panicked")
	assert.Contains(t, logs, "reset broke")
	assert.Contains(t, logs, "the command failed")
	assert.Contains(t, logs, "command 'set-level' cannot be run")
}

// However the engine is stopped, the flush comes exactly once, last, with a
// context that still works, after the commands that were waiting.
func TestEngineFlushesExactlyOnce(t *testing.T) {
	t.Run("cancelled before it ran", func(t *testing.T) {
		watcher := newFakeWatcher()
		engine := NewLookEngine(watcher, slog.New(slog.DiscardHandler))

		require.NoError(t, engine.Submit(context.Background(), valobj.Command{Kind: valobj.CommandStart}))

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		require.NoError(t, engine.Run(ctx))

		calls := watcher.log()

		// The command that was waiting is run; no look is taken.
		require.Equal(t, []string{"command", "stop"}, whats(calls))
		assert.True(t, calls[1].live)
	})

	t.Run("cancelled in the middle of a look", func(t *testing.T) {
		watcher := newFakeWatcher()
		inLook := make(chan struct{})

		watcher.onLook = func(ctx context.Context, _ int) error {
			close(inLook)
			<-ctx.Done()

			return ctx.Err()
		}

		r := start(watcher, WithTick(time.Millisecond))

		<-inLook

		require.NoError(t, r.engine.Submit(context.Background(), valobj.Command{Kind: valobj.CommandPause}))
		require.NoError(t, r.stop(t))

		calls := watcher.log()

		require.Equal(t, []string{"look", "command", "stop"}, whats(calls))
		assert.True(t, calls[1].live, "the last commands get a context that works")
		assert.True(t, calls[2].live)
		assert.NotContains(t, r.logs.String(), "the look failed", "a look cut short by shutdown is nothing to log")
	})

	t.Run("cancelled while waiting for the tick", func(t *testing.T) {
		watcher := newFakeWatcher()
		r := start(watcher, WithTick(time.Hour))

		watcher.await(t, "look")
		require.NoError(t, r.stop(t))

		assert.Equal(t, []string{"look", "stop"}, whats(watcher.log()))
	})

	t.Run("cancelled while waiting after a panic", func(t *testing.T) {
		watcher := newFakeWatcher()
		watcher.onLook = func(context.Context, int) error { panic("broke") }

		r := start(watcher, WithRetry(time.Hour))

		watcher.await(t, "look")
		require.NoError(t, r.stop(t))

		assert.Equal(t, []string{"look", "stop"}, whats(watcher.log()))
	})

	t.Run("the flush fails", func(t *testing.T) {
		watcher := newFakeWatcher()
		failure := &valobj.ErrPlatform{Op: "write log", Code: 13}
		watcher.onStop = func(context.Context) error { return failure }

		r := start(watcher, WithTick(time.Hour))

		watcher.await(t, "look")

		assert.Same(t, failure, r.stop(t))
		assert.Equal(t, 1, watcher.count("stop"))
		assert.Contains(t, r.logs.String(), "the last flush failed")
	})

	t.Run("the flush panics", func(t *testing.T) {
		watcher := newFakeWatcher()
		watcher.onStop = func(context.Context) error { panic("disk gone") }

		r := start(watcher, WithTick(time.Hour))

		watcher.await(t, "look")

		var panicked *ErrStopPanicked

		require.ErrorAs(t, r.stop(t), &panicked)
		assert.Equal(t, "the last flush panicked: disk gone", panicked.Error())
		assert.Equal(t, 1, watcher.count("stop"))
	})
}

func TestEngineAfterItStopped(t *testing.T) {
	watcher := newFakeWatcher()
	r := start(watcher, WithTick(time.Hour))

	watcher.await(t, "look")
	require.NoError(t, r.stop(t))

	var stopped *ErrStopped

	err := r.engine.Submit(context.Background(), valobj.Command{Kind: valobj.CommandStart})
	require.ErrorAs(t, err, &stopped)
	assert.Equal(t, "the engine has stopped", err.Error())

	// It does not run a second time.
	var again *ErrAlreadyRun

	require.ErrorAs(t, r.engine.Run(context.Background()), &again)
	assert.Equal(t, 1, watcher.count("stop"))
	assert.Equal(t, 1, watcher.count("look"))
}

// A full mailbox makes Submit wait, and it gives up with its context.
func TestEngineSubmitGivesUpWithItsContext(t *testing.T) {
	engine := NewLookEngine(newFakeWatcher(), slog.New(slog.DiscardHandler))

	for range mailboxSize {
		require.NoError(t, engine.Submit(context.Background(), valobj.Command{Kind: valobj.CommandStart}))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	require.ErrorIs(t, engine.Submit(ctx, valobj.Command{Kind: valobj.CommandStart}), context.DeadlineExceeded)
}

// A look that fails the same way at every tick is logged once, and once
// more when it works again.
func TestEngineLogsARepeatedLookErrorOnce(t *testing.T) {
	watcher := newFakeWatcher()

	watcher.onLook = func(_ context.Context, n int) error {
		switch {
		case n <= 4:
			return &valobj.ErrPlatform{Op: "window capture", Code: -3801}
		case n <= 6:
			return nil
		case n <= 8:
			return &valobj.ErrTimeout{Op: "window capture", After: 3 * time.Second}
		default:
			return nil
		}
	}

	r := start(watcher, WithTick(time.Millisecond))

	for range 10 {
		watcher.await(t, "look")
	}

	require.NoError(t, r.stop(t))

	logs := r.logs.String()
	assert.Equal(t, 2, strings.Count(logs, "the look failed"), logs)
	assert.Equal(t, 1, strings.Count(logs, "code -3801"))
	assert.Equal(t, 1, strings.Count(logs, "did not answer"))
	assert.Equal(t, 2, strings.Count(logs, "looking works again"))
}

// Without pacing the looks follow each other at once: a replay of a
// thousand frames takes no time, and its length is exact.
func TestEngineWithoutPacing(t *testing.T) {
	watcher := newFakeWatcher()
	ctx, cancel := context.WithCancel(context.Background())

	watcher.onLook = func(_ context.Context, n int) error {
		if n%100 == 0 && n < 1000 {
			panic("a frame that breaks the reader")
		}

		if n == 1000 {
			cancel()
		}

		return nil
	}

	engine := NewLookEngine(watcher, slog.New(slog.DiscardHandler), WithoutPacing())
	began := time.Now()

	require.NoError(t, engine.Run(ctx))

	assert.Less(t, time.Since(began), 2*time.Second)
	assert.Equal(t, 1000, watcher.count("look"), "the look that ended it is the last")
	assert.Equal(t, 1, watcher.count("stop"))
}

// Many goroutines send commands while the engine looks: every command is
// run once, each sender's in its own order, never two calls at a time. Run
// with -race.
func TestEngineTakesCommandsFromManyGoroutines(t *testing.T) {
	watcher := newFakeWatcher()
	r := start(watcher, WithTick(time.Millisecond))

	const (
		senders = 8
		each    = 50
	)

	var sending sync.WaitGroup

	for s := range senders {
		sending.Add(1)

		go func() {
			defer sending.Done()

			for i := range each {
				// The sender and its count ride in the window match.
				cmd := valobj.Command{Kind: valobj.CommandPickWindow, Match: valobj.WindowMatch{ID: uint32(s*1000 + i)}}

				if err := r.engine.Submit(context.Background(), cmd); err != nil {
					assert.NoError(t, err)

					return
				}
			}
		}()
	}

	sending.Wait()
	require.NoError(t, r.stop(t))

	calls := watcher.log()
	next := make([]int, senders)
	commands := 0

	for i := range calls {
		if calls[i].what != "command" {
			continue
		}

		commands++

		id := int(calls[i].cmd.Match.ID)
		sender, n := id/1000, id%1000

		assert.Equal(t, next[sender], n, "sender %d", sender)
		next[sender] = n + 1
	}

	assert.Equal(t, senders*each, commands, "every command that was queued is run, the last ones before the flush")
	assert.Equal(t, "stop", calls[len(calls)-1].what)
	assert.Equal(t, 1, watcher.count("stop"))
	assert.False(t, watcher.overlapped.Load())
}
