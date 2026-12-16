package carbon

import (
	"context"
	"log/slog"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/hotkeys"
	"github.com/nxdir-s/msct/internal/ports"
)

// Adapter registers the hotkeys with Carbon while msct or the game is the
// frontmost application and hands each press to ports.API. What decides is
// a hotkeys.Gate; the Adapter gives it Carbon's registrar and the wait Stop
// needs on the main thread. Start begins and Stop ends it.
type Adapter struct {
	gate *hotkeys.Gate

	// opts are the gate's options, newReg the registrar the gate makes at
	// Start: Carbon's, a fake in the tests.
	opts   []hotkeys.Option
	newReg func(logger *slog.Logger) (hotkeys.Registrar, error)
}

// Option sets one optional part of an Adapter.
type Option func(a *Adapter)

// WithEvery sets how often the adapter looks at what is in front
// (hotkeys.WithEvery). The default is hotkeys.DefaultEvery.
func WithEvery(every time.Duration) Option {
	return func(a *Adapter) {
		a.opts = append(a.opts, hotkeys.WithEvery(every))
	}
}

// WithOwnPID sets the process that counts as msct (hotkeys.WithOwnPID). The
// default is this process.
func WithOwnPID(pid int32) Option {
	return func(a *Adapter) {
		a.opts = append(a.opts, hotkeys.WithOwnPID(pid))
	}
}

// WithRule sets how the game window rule is made for the application the
// user picked (hotkeys.WithRule). The default is valobj.DefaultWindowMatch
// whatever was picked.
func WithRule(rule func(owner string) valobj.WindowMatch) Option {
	return func(a *Adapter) {
		a.opts = append(a.opts, hotkeys.WithRule(rule))
	}
}

// withRegistrar has Start use the registrar newReg makes, in place of
// Carbon's.
func withRegistrar(newReg func(logger *slog.Logger) (hotkeys.Registrar, error)) Option {
	return func(a *Adapter) {
		a.newReg = newReg
	}
}

// NewAdapter returns the adapter over the API it drives and the window list
// it asks what is in front.
func NewAdapter(logger *slog.Logger, api ports.API, windows ports.Windows, opts ...Option) *Adapter {
	a := &Adapter{newReg: newCarbon}

	for i := range opts {
		opts[i](a)
	}

	gateOpts := append([]hotkeys.Option{hotkeys.WithWait(waitFor)}, a.opts...)
	a.gate = hotkeys.NewGate(logger, api, windows, a.newReg, gateOpts...)

	return a
}

// Start begins looking at what is in front, on a goroutine of its own, and
// returns at once. Where there are no hotkeys (not macOS) it reports them
// unsupported through the API and answers *valobj.ErrUnsupported.
func (a *Adapter) Start(ctx context.Context) error {
	return a.gate.Start(ctx)
}

// Stop ends the looking, unregisters every hotkey and lets Carbon go. It is
// safe to call more than once, and before or without Start. On macOS it
// must be called on the main thread once the overlay has ended (cmd/msct
// does), or from any goroutine while the overlay still runs.
func (a *Adapter) Stop() error {
	return a.gate.Stop()
}
