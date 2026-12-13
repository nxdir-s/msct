// Package watcher is the inbound adapter behind ports.Watcher, called only
// by internal/engine: ProcessLook, ProcessCommand and ProcessStop over
// ports.Watch. It holds no state of its own; the Watch behind it is owned by
// the one engine goroutine that calls it.
package watcher

import (
	"context"
	"log/slog"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// Adapter is the ports.Watcher over a ports.Watch.
type Adapter struct {
	logger *slog.Logger
	watch  ports.Watch
}

// Option sets one optional part of an Adapter.
type Option func(a *Adapter)

// WithWatch gives the adapter the Watch it drives. Without one every call
// answers *valobj.ErrNilDomain.
func WithWatch(watch ports.Watch) Option {
	return func(a *Adapter) {
		a.watch = watch
	}
}

// NewAdapter returns the adapter.
func NewAdapter(logger *slog.Logger, opts ...Option) *Adapter {
	a := &Adapter{logger: logger}

	for i := range opts {
		opts[i](a)
	}

	return a
}

// ProcessLook takes one look at the game.
func (a *Adapter) ProcessLook(ctx context.Context, now time.Time) error {
	if a.watch == nil {
		return &valobj.ErrNilDomain{Domain: "watch"}
	}

	return a.watch.HandleLook(ctx, now)
}

// ProcessCommand runs one command from the overlay or a hotkey.
func (a *Adapter) ProcessCommand(ctx context.Context, cmd valobj.Command, now time.Time) error {
	if a.watch == nil {
		return &valobj.ErrNilDomain{Domain: "watch"}
	}

	a.logger.DebugContext(ctx, "command", slog.String("kind", cmd.Kind.String()))

	return a.watch.HandleCommand(ctx, cmd, now)
}

// ProcessStop flushes the open log stretch before shutdown.
func (a *Adapter) ProcessStop(ctx context.Context, now time.Time) error {
	if a.watch == nil {
		return &valobj.ErrNilDomain{Domain: "watch"}
	}

	return a.watch.HandleStop(ctx, now)
}
