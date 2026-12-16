//go:build darwin && cgo

package carbon

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Carbon -framework CoreGraphics -framework Foundation
#include <stdint.h>
#include "shim_darwin.h"
*/
import "C"

import (
	"log/slog"
	"runtime/cgo"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/hotkeys"
)

const (
	opInstall    string = "installing the hotkey handler"
	opRegister   string = "registering a hotkey"
	opUnregister string = "unregistering a hotkey"

	// pressQueue is how many presses wait for the adapter before more are
	// dropped.
	pressQueue int = 8
	// pumpFor is how long one turn of the main run loop lasts while Stop
	// waits on the main thread.
	pumpFor float64 = 0.01

	// maxID is the highest id a hotkey can be registered under.
	maxID uint32 = C.MSCT_HOTKEY_MAX
)

// carbonRegistrar registers hotkeys with Carbon (RegisterEventHotKey). Its
// presses come from the shim's event handler, on the main thread, through
// msctCarbonPressed.
type carbonRegistrar struct {
	logger  *slog.Logger
	handle  cgo.Handle
	presses chan uint32
	ids     map[uint32]bool
}

// newCarbon installs the event handler. Without a window server session
// there is nothing to register hotkeys with: *valobj.ErrUnsupported. Close
// logs to logger what fails after its first failure.
func newCarbon(logger *slog.Logger) (hotkeys.Registrar, error) {
	if C.msct_gui_session() == 0 {
		return nil, &valobj.ErrUnsupported{Feature: "hotkeys without a window server session"}
	}

	r := &carbonRegistrar{logger: logger, presses: make(chan uint32, pressQueue), ids: map[uint32]bool{}}
	r.handle = cgo.NewHandle(r)

	if err := shimError(C.msct_hotkey_install(C.uintptr_t(r.handle)), opInstall, ""); err != nil {
		r.handle.Delete()

		return nil, err
	}

	return r, nil
}

// shimError is the shim's answer as an error, nil for MSCT_HOTKEY_OK.
func shimError(code C.int, op, key string) error {
	switch code {
	case C.MSCT_HOTKEY_OK:
		return nil
	case C.MSCT_HOTKEY_TAKEN:
		return &hotkeys.ErrTaken{Key: key}
	case C.MSCT_HOTKEY_TIMEOUT:
		return &valobj.ErrTimeout{Op: op, After: time.Duration(C.MSCT_HOTKEY_WAIT_MS) * time.Millisecond}
	case C.MSCT_HOTKEY_UNKNOWN:
		return &valobj.ErrPlatform{Op: op, Detail: "no such hotkey"}
	default:
		return &valobj.ErrPlatform{Op: op, Detail: "Carbon refused " + key}
	}
}

func (r *carbonRegistrar) Register(id uint32, key valobj.Hotkey) error {
	code, ok := toCarbon(key)
	if !ok {
		return &valobj.ErrPlatform{Op: opRegister, Detail: "no key code for " + key.String()}
	}

	err := shimError(C.msct_hotkey_register(C.uint32_t(id), C.uint32_t(code.code), C.uint32_t(code.modifiers)), opRegister, key.String())
	if err != nil {
		return err
	}

	r.ids[id] = true

	return nil
}

func (r *carbonRegistrar) Unregister(id uint32) error {
	delete(r.ids, id)

	return shimError(C.msct_hotkey_unregister(C.uint32_t(id)), opUnregister, "")
}

func (r *carbonRegistrar) Presses() <-chan uint32 {
	return r.presses
}

// Close unregisters every hotkey this registrar registered, removes the
// event handler and lets the handle go. A hotkey whose registration timed
// out may have been registered after all, so every id is let go; an id
// with nothing registered under it is no failure. It returns the first
// failure and logs the ones after it.
func (r *carbonRegistrar) Close() error {
	var first error

	for id := uint32(1); id <= maxID; id++ {
		code := C.msct_hotkey_unregister(C.uint32_t(id))
		if code == C.MSCT_HOTKEY_UNKNOWN {
			continue
		}

		if err := shimError(code, opUnregister, ""); err != nil {
			first = r.failed(first, err)
		}
	}

	clear(r.ids)

	if err := shimError(C.msct_hotkey_remove(), opInstall, ""); err != nil {
		first = r.failed(first, err)
	}

	r.handle.Delete()

	return first
}

// failed is the first of Close's failures: err when there was none before,
// and otherwise first, with err logged.
func (r *carbonRegistrar) failed(first, err error) error {
	if first == nil {
		return err
	}

	r.logger.Warn("closing the hotkeys failed", slog.String("err", err.Error()))

	return first
}

//export msctCarbonPressed
func msctCarbonPressed(owner C.uintptr_t, id C.uint32_t) {
	r, ok := cgo.Handle(owner).Value().(*carbonRegistrar)
	if !ok {
		return
	}

	// The main thread never waits: a press the adapter has no room for
	// is dropped.
	select {
	case r.presses <- uint32(id):
	default:
	}
}

// waitFor waits until done is closed. On the main thread it keeps the main
// run loop turning meanwhile, so that a call the goroutine is waiting to
// have run there is run, and the goroutine can end.
func waitFor(done <-chan struct{}) {
	if C.msct_on_main_thread() == 0 {
		<-done

		return
	}

	for {
		select {
		case <-done:
			return
		default:
			C.msct_pump_main(C.double(pumpFor))
		}
	}
}

// pumpMain keeps the main run loop turning for d: what the tests of this
// package do on the main thread while their hotkeys are registered from
// another goroutine.
func pumpMain(d time.Duration) {
	until := time.Now().Add(d)

	for time.Now().Before(until) {
		C.msct_pump_main(C.double(pumpFor))
	}
}

// guiSession is true when the process has a window server session.
func guiSession() bool {
	return C.msct_gui_session() != 0
}
