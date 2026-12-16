package carbon

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// DefaultEvery is how often the adapter looks at what is in front: every
// 250 ms, so that a switch to or from the game is followed at once.
const DefaultEvery time.Duration = 250 * time.Millisecond

// Adapter registers the hotkeys while msct or the game is the frontmost
// application and hands each press to ports.API. Start begins and Stop ends
// it; between the two it runs on a goroutine of its own.
type Adapter struct {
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
	newReg func(logger *slog.Logger) (registrar, error)

	reg  registrar
	stop context.CancelFunc
	done chan struct{}
	once sync.Once
}

// Option sets one optional part of an Adapter.
type Option func(a *Adapter)

// WithEvery sets how often the adapter looks at what is in front.
func WithEvery(every time.Duration) Option {
	return func(a *Adapter) {
		if every > 0 {
			a.every = every
		}
	}
}

// WithOwnPID sets the process that counts as msct. The default is this
// process.
func WithOwnPID(pid int32) Option {
	return func(a *Adapter) {
		a.own = pid
	}
}

// WithRule sets how the game window rule is made for the application the
// user picked (empty for none). The default is valobj.DefaultWindowMatch
// whatever was picked.
func WithRule(rule func(owner string) valobj.WindowMatch) Option {
	return func(a *Adapter) {
		if rule != nil {
			a.rule = rule
		}
	}
}

// withRegistrar has Start use the registrar newReg makes, in place of
// Carbon's.
func withRegistrar(newReg func(logger *slog.Logger) (registrar, error)) Option {
	return func(a *Adapter) {
		a.newReg = newReg
	}
}

// NewAdapter returns the adapter over the API it drives and the window list
// it asks what is in front.
func NewAdapter(logger *slog.Logger, api ports.API, windows ports.Windows, opts ...Option) *Adapter {
	a := &Adapter{
		logger:  logger,
		api:     api,
		windows: windows,
		rule:    func(string) valobj.WindowMatch { return valobj.DefaultWindowMatch() },
		every:   DefaultEvery,
		own:     int32(os.Getpid()),
		now:     time.Now,
		newReg:  newCarbon,
	}

	for i := range opts {
		opts[i](a)
	}

	return a
}

// Start begins looking at what is in front, on a goroutine of its own, and
// returns at once. Where there are no hotkeys (not macOS) it reports them
// unsupported through the API and answers *valobj.ErrUnsupported.
func (a *Adapter) Start(ctx context.Context) error {
	if a.api == nil {
		return &valobj.ErrNilDomain{Domain: "api"}
	}

	if a.windows == nil {
		return &valobj.ErrNilDomain{Domain: "windows"}
	}

	reg, err := a.newReg(a.logger)
	if err != nil {
		if reportErr := a.api.ReportHotkeys(ctx, valobj.HotkeyStatus{}); reportErr != nil {
			a.logger.WarnContext(ctx, "could not report the hotkeys", slog.String("err", reportErr.Error()))
		}

		return err
	}

	a.reg = reg

	ctx, a.stop = context.WithCancel(ctx)
	a.done = make(chan struct{})

	go a.run(ctx)

	return nil
}

// Stop ends the looking, unregisters every hotkey and lets the system go.
// It is safe to call more than once, and before or without Start. On macOS
// it must be called on the main thread once the overlay has ended (cmd/msct
// does), or from any goroutine while the overlay still runs.
func (a *Adapter) Stop() error {
	var err error

	a.once.Do(func() {
		if a.stop == nil {
			return
		}

		a.stop()
		waitFor(a.done)

		err = a.reg.Close()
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

func (a *Adapter) run(ctx context.Context) {
	defer close(a.done)

	l := &loop{front: front{windows: a.windows, own: a.own}, keys: newKeys(a.reg, a.logger)}

	ticker := time.NewTicker(a.every)
	defer ticker.Stop()

	a.look(ctx, l)

	for {
		select {
		case <-ctx.Done():
			l.keys.apply(false, false)
			a.report(context.WithoutCancel(ctx), l)

			return
		case <-ticker.C:
			a.look(ctx, l)
		case id := <-a.reg.Presses():
			a.press(ctx, l, id)
		}
	}
}

// look is one look at what is in front: the settings read again when they
// changed, and the hotkeys registered while msct or the game is in front,
// not held by the overlay and switched on, unregistered otherwise.
func (a *Adapter) look(ctx context.Context, l *loop) {
	changed := a.refresh(ctx, l)

	held := false
	if status, err := a.api.Hotkeys(ctx); err == nil && status != nil {
		held = status.Held
	}

	// With nothing to register, or the keys held, nothing is in front
	// that matters: the window list is not asked.
	on := len(l.keys.wanted) != 0 && !held && l.front.inFront(ctx, a.now(), l.match)

	if l.keys.apply(on, changed) || !l.sent {
		a.report(ctx, l)
	}
}

// refresh reads the settings again when the API says they changed. It is
// true when the keys asked for changed.
func (a *Adapter) refresh(ctx context.Context, l *loop) bool {
	version, err := a.api.SettingsVersion(ctx)
	if err != nil || (l.read && version == l.seen) {
		return false
	}

	stored, err := a.api.Settings(ctx)
	if err != nil {
		a.logger.WarnContext(ctx, "could not read the hotkeys", slog.String("err", err.Error()))

		return false
	}

	l.seen, l.read = version, true
	l.match = a.rule(stored.GameOwner)
	// The picked window may be another: what is in front is asked anew.
	l.front.forget()

	return l.keys.want(bindings(stored))
}

// report hands the API what is registered, when it changed.
func (a *Adapter) report(ctx context.Context, l *loop) {
	status := l.keys.status()
	if l.sent && sameStatus(&status, &l.reported) {
		return
	}

	if err := a.api.ReportHotkeys(ctx, status); err != nil {
		return
	}

	l.reported, l.sent = status, true

	a.logger.DebugContext(ctx, "hotkeys", slog.Bool("registered", status.Active), slog.Int("keys", len(l.keys.active)))

	if len(status.Failed) != 0 {
		a.logger.InfoContext(ctx, "some hotkeys are taken by another application", slog.Any("actions", status.Failed))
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
func (a *Adapter) press(ctx context.Context, l *loop, id uint32) {
	action, ok := l.keys.action(id)
	if !ok {
		return
	}

	a.logger.DebugContext(ctx, "hotkey pressed", slog.String("action", string(action)))

	if err := do(ctx, a.api, action); err != nil {
		a.logger.WarnContext(ctx, "a hotkey could not do its work", slog.String("action", string(action)), slog.String("err", err.Error()))
	}
}
