package watcher

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeWatch is a ports.Watch that notes its calls and answers with err.
type fakeWatch struct {
	err error

	calls []string
	times []time.Time
	cmds  []valobj.Command
}

func (f *fakeWatch) HandleLook(_ context.Context, now time.Time) error {
	f.calls, f.times = append(f.calls, "look"), append(f.times, now)

	return f.err
}

func (f *fakeWatch) HandleCommand(_ context.Context, cmd valobj.Command, now time.Time) error {
	f.calls, f.times, f.cmds = append(f.calls, "command"), append(f.times, now), append(f.cmds, cmd)

	return f.err
}

func (f *fakeWatch) HandleStop(_ context.Context, now time.Time) error {
	f.calls, f.times = append(f.calls, "stop"), append(f.times, now)

	return f.err
}

func TestAdapterWithoutAWatch(t *testing.T) {
	var watcher ports.Watcher = NewAdapter(slog.New(slog.DiscardHandler))

	calls := []error{
		watcher.ProcessLook(context.Background(), time.Time{}),
		watcher.ProcessCommand(context.Background(), valobj.Command{Kind: valobj.CommandStart}, time.Time{}),
		watcher.ProcessStop(context.Background(), time.Time{}),
	}

	for i := range calls {
		var missing *valobj.ErrNilDomain

		require.ErrorAs(t, calls[i], &missing)
		assert.Equal(t, "watch", missing.Domain)
	}
}

func TestAdapterPassesEveryCallOn(t *testing.T) {
	watch := &fakeWatch{}

	var watcher ports.Watcher = NewAdapter(slog.New(slog.DiscardHandler), WithWatch(watch))

	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cmd := valobj.Command{Kind: valobj.CommandPickWindow, Match: valobj.WindowMatch{ID: 12}}

	require.NoError(t, watcher.ProcessLook(context.Background(), t0))
	require.NoError(t, watcher.ProcessCommand(context.Background(), cmd, t0.Add(time.Second)))
	require.NoError(t, watcher.ProcessStop(context.Background(), t0.Add(2*time.Second)))

	assert.Equal(t, []string{"look", "command", "stop"}, watch.calls)
	assert.Equal(t, []time.Time{t0, t0.Add(time.Second), t0.Add(2 * time.Second)}, watch.times)
	assert.Equal(t, []valobj.Command{cmd}, watch.cmds)

	// What the Watch answers is what the engine hears.
	watch.err = &valobj.ErrBadCommand{Kind: valobj.CommandSetLevel}

	assert.Same(t, watch.err, watcher.ProcessLook(context.Background(), t0))
	assert.Same(t, watch.err, watcher.ProcessCommand(context.Background(), cmd, t0))
	assert.Same(t, watch.err, watcher.ProcessStop(context.Background(), t0))
}
