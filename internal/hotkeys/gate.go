package hotkeys

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// DefaultEvery is how often the gate looks at what is in front: every
// 250 ms, so that a switch to or from the game is followed at once.
const DefaultEvery time.Duration = 250 * time.Millisecond

// Gate registers the hotkeys while msct or the game is the frontmost
// application and hands each press to ports.API. Start begins and Stop ends
// it; between the two it runs on a goroutine of its own. The system's side
// is a Registrar, made at Start by the factory the gate was given.
type Gate struct {
	logger  *slog.Logger
	api     ports.API
	windows ports.Windows

	// rule is the game window rule for the application the user picked
	// (empty: the usual rule).
	rule func(owner string) valobj.WindowMatch

	every time.Duration
	own   int32
	now   func() time.Time

	// newReg makes the registrar Start uses, logging to the logger it is
	// given.
	newReg func(logger *slog.Logger) (Registrar, error)
	// wait waits in Stop until the goroutine Start began has ended.
	wait func(done <-chan struct{})

	reg  Registrar
	stop context.CancelFunc
	done chan struct{}
	once sync.Once
}

// Option sets one optional part of a Gate.
type Option func(g *Gate)

// WithEvery sets how often the gate looks at what is in front.
func WithEvery(every time.Duration) Option {
	return func(g *Gate) {
		if every > 0 {
			g.every = every
		}
	}
}

// WithOwnPID sets the process that counts as msct. The default is this
// process.
func WithOwnPID(pid int32) Option {
	return func(g *Gate) {
		g.own = pid
	}
}

// WithRule sets how the game window rule is made for the application the
// user picked (empty for none). The default is valobj.DefaultWindowMatch
// whatever was picked.
func WithRule(rule func(owner string) valobj.WindowMatch) Option {
	return func(g *Gate) {
		if rule != nil {
			g.rule = rule
		}
	}
}

// WithWait sets how Stop waits for the gate's goroutine to end. The default
// simply waits; on macOS Stop may run on the main thread, which must keep
// its run loop turning meanwhile, so that a call the goroutine is waiting
// to have run there is run.
func WithWait(wait func(done <-chan struct{})) Option {
	return func(g *Gate) {
		if wait != nil {
			g.wait = wait
		}
	}
}

// NewGate returns the gate over the API it drives and the window list it
// asks what is in front. newReg makes the system's registrar at Start.
func NewGate(logger *slog.Logger, api ports.API, windows ports.Windows, newReg func(logger *slog.Logger) (Registrar, error),
	opts ...Option) *Gate {
	g := &Gate{
		logger:  logger,
		api:     api,
		windows: windows,
		rule:    func(string) valobj.WindowMatch { return valobj.DefaultWindowMatch() },
		every:   DefaultEvery,
		own:     int32(os.Getpid()),
		now:     time.Now,
		newReg:  newReg,
		wait:    func(done <-chan struct{}) { <-done },
	}

	for i := range opts {
		opts[i](g)
	}

	return g
}

// Start begins looking at what is in front, on a goroutine of its own, and
// returns at once. Where there are no hotkeys (the registrar cannot be
// made) it reports them unsupported through the API and answers the
// registrar's error, *valobj.ErrUnsupported on a system without them.
func (g *Gate) Start(ctx context.Context) error {
	if g.api == nil {
		return &valobj.ErrNilDomain{Domain: "api"}
	}

	if g.windows == nil {
		return &valobj.ErrNilDomain{Domain: "windows"}
	}

	if g.newReg == nil {
		return &valobj.ErrNilDomain{Domain: "registrar"}
	}

	reg, err := g.newReg(g.logger)
	if err != nil {
		if reportErr := g.api.ReportHotkeys(ctx, valobj.HotkeyStatus{}); reportErr != nil {
			g.logger.WarnContext(ctx, "could not report the hotkeys", slog.String("err", reportErr.Error()))
		}

		return err
	}

	g.reg = reg

	ctx, g.stop = context.WithCancel(ctx)
	g.done = make(chan struct{})

	go g.run(ctx)

	return nil
}

// Stop ends the looking, unregisters every hotkey and lets the system go.
// It is safe to call more than once, and before or without Start. It waits
// for the gate's goroutine as WithWait says.
func (g *Gate) Stop() error {
	var err error

	g.once.Do(func() {
		if g.stop == nil {
			return
		}

		g.stop()
		g.wait(g.done)

		err = g.reg.Close()
	})

	return err
}

// loop is the state of the goroutine Start began.
type loop struct {
	front front
	keys  *keys

	// seen is the settings' version last read, read false until they were
	// read once, and match the game window rule they gave.
	seen  uint64
	read  bool
	match valobj.WindowMatch
	// reported is the status last handed to the API, sent true once it
	// was.
	reported valobj.HotkeyStatus
	sent     bool
}

func (g *Gate) run(ctx context.Context) {
	defer close(g.done)

	l := &loop{front: front{windows: g.windows, own: g.own}, keys: newKeys(g.reg, g.logger)}

	ticker := time.NewTicker(g.every)
	defer ticker.Stop()

	g.look(ctx, l)

	for {
		select {
		case <-ctx.Done():
			l.keys.apply(false, false)
			g.report(context.WithoutCancel(ctx), l)

			return
		case <-ticker.C:
			g.look(ctx, l)
		case id := <-g.reg.Presses():
			g.press(ctx, l, id)
		}
	}
}

// look is one look at what is in front: the settings read again when they
// changed, and the hotkeys registered while msct or the game is in front,
// not held by the overlay and switched on, unregistered otherwise.
func (g *Gate) look(ctx context.Context, l *loop) {
	changed := g.refresh(ctx, l)

	held := false
	if status, err := g.api.Hotkeys(ctx); err == nil && status != nil {
		held = status.Held
	}

	// With nothing to register, or the keys held, nothing is in front
	// that matters: the window list is not asked.
	on := len(l.keys.wanted) != 0 && !held && l.front.inFront(ctx, g.now(), l.match)

	if l.keys.apply(on, changed) || !l.sent {
		g.report(ctx, l)
	}
}

// refresh reads the settings again when the API says they changed. It is
// true when the keys asked for changed.
func (g *Gate) refresh(ctx context.Context, l *loop) bool {
	version, err := g.api.SettingsVersion(ctx)
	if err != nil || (l.read && version == l.seen) {
		return false
	}

	stored, err := g.api.Settings(ctx)
	if err != nil {
		g.logger.WarnContext(ctx, "could not read the hotkeys", slog.String("err", err.Error()))

		return false
	}

	l.seen, l.read = version, true
	l.match = g.rule(stored.GameOwner)
	// The picked window may be another: what is in front is asked anew.
	l.front.forget()

	return l.keys.want(bindings(stored))
}

// report hands the API what is registered, when it changed.
func (g *Gate) report(ctx context.Context, l *loop) {
	status := l.keys.status()
	if l.sent && sameStatus(&status, &l.reported) {
		return
	}

	if err := g.api.ReportHotkeys(ctx, status); err != nil {
		return
	}

	l.reported, l.sent = status, true

	g.logger.DebugContext(ctx, "hotkeys", slog.Bool("registered", status.Active), slog.Int("keys", len(l.keys.active)))

	if len(status.Failed) != 0 {
		g.logger.InfoContext(ctx, "some hotkeys are taken by another application", slog.Any("actions", status.Failed))
	}
}

// sameStatus is true when two reports say the same.
func sameStatus(x, y *valobj.HotkeyStatus) bool {
	if x.Supported != y.Supported || x.Active != y.Active || len(x.Failed) != len(y.Failed) {
		return false
	}

	for i := range x.Failed {
		if x.Failed[i] != y.Failed[i] {
			return false
		}
	}

	return true
}

// press does what the key registered under id is for.
func (g *Gate) press(ctx context.Context, l *loop, id uint32) {
	action, ok := l.keys.action(id)
	if !ok {
		return
	}

	g.logger.DebugContext(ctx, "hotkey pressed", slog.String("action", string(action)))

	if err := do(ctx, g.api, action); err != nil {
		g.logger.WarnContext(ctx, "a hotkey could not do its work", slog.String("action", string(action)), slog.String("err", err.Error()))
	}
}
