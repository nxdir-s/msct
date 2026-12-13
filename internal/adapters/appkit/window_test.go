//go:build darwin && cgo

package appkit

import (
	"errors"
	"io"
	"log/slog"
	"runtime"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// onTwoThreads makes call on two goroutines that each hold a thread of
// their own at the same moment, so at most one of them is the main thread:
// the Go runtime may well run a test on it.
func onTwoThreads(call func() error) []error {
	errs := make([]error, 2)
	release := make(chan struct{})

	var held, done sync.WaitGroup

	held.Add(len(errs))
	done.Add(len(errs))

	for i := range errs {
		go func() {
			defer done.Done()

			runtime.LockOSThread()
			defer runtime.UnlockOSThread()

			held.Done()
			<-release

			errs[i] = call()
		}()
	}

	held.Wait()
	close(release)
	done.Wait()

	return errs
}

// TestCallsOffTheMainThreadAreRefused reaches the real shim. Off the main
// thread both calls must come back with the typed error and leave AppKit
// untouched. On the main thread, where one of the two goroutines may land,
// the test process has no window to raise, and becoming an accessory
// application shows nothing. What the calls do to a real window is seen by
// running the overlay: `msct -exit-after 5s`, and `doctor -all` for the
// window's layer.
func TestCallsOffTheMainThreadAreRefused(t *testing.T) {
	adapter := NewAdapter(slog.New(slog.NewTextHandler(io.Discard, nil)))

	raised := onTwoThreads(func() error { return adapter.Raise(0) })
	refused := 0

	for i := range raised {
		var wrong *ErrNotMainThread
		var none *ErrNoOverlayWindow

		switch {
		case errors.As(raised[i], &wrong):
			refused++
		case errors.As(raised[i], &none):
		default:
			t.Errorf("Raise: unexpected result %v", raised[i])
		}
	}

	assert.GreaterOrEqual(t, refused, 1, "Raise off the main thread")

	policy := onTwoThreads(func() error { return adapter.SetActivation(true) })
	refused = 0

	for i := range policy {
		var wrong *ErrNotMainThread
		var platform *valobj.ErrPlatform

		switch {
		case errors.As(policy[i], &wrong):
			refused++
		case policy[i] == nil, errors.As(policy[i], &platform):
		default:
			t.Errorf("SetActivation: unexpected result %v", policy[i])
		}
	}

	assert.GreaterOrEqual(t, refused, 1, "SetActivation off the main thread")
}
