// Package logs wraps a slog.Handler so attributes carried on a context are
// added to every record logged with that context.
package logs

import (
	"context"
	"log/slog"
)

// LogCtxKey is the context key the attributes are stored under.
type LogCtxKey struct{}

// ContextHandler adds the context's attributes to each record before handing
// it to the wrapped handler.
type ContextHandler struct {
	slog.Handler
}

func NewHandler(handler slog.Handler) *ContextHandler {
	return &ContextHandler{handler}
}

func (h *ContextHandler) Handle(ctx context.Context, r slog.Record) error {
	if attrs, ok := ctx.Value(LogCtxKey{}).([]slog.Attr); ok {
		for i := range attrs {
			r.AddAttrs(attrs[i])
		}
	}

	return h.Handler.Handle(ctx, r)
}

// AddCtxAttr returns a context that carries attr in addition to the
// attributes ctx already holds. The parent's list is copied, so two children
// of one context never share a backing array.
func AddCtxAttr(ctx context.Context, attr slog.Attr) context.Context {
	if attrs, ok := ctx.Value(LogCtxKey{}).([]slog.Attr); ok {
		next := make([]slog.Attr, len(attrs), len(attrs)+1)
		copy(next, attrs)
		next = append(next, attr)

		return context.WithValue(ctx, LogCtxKey{}, next)
	}

	return context.WithValue(ctx, LogCtxKey{}, []slog.Attr{attr})
}
