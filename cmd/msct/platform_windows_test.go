//go:build windows

package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/domain"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// msct on Windows builds every port, the hotkeys, the rules and the
// overlay's options from the Windows adapters. Nothing is started: the only
// system call is win32's, which makes this test process per-monitor DPI
// aware. The closers have nothing to free yet.
func TestTheWindowsPlatformBuildsEveryPort(t *testing.T) {
	plat := newPlatform(quiet())

	assert.NotNil(t, plat.windows)
	assert.NotNil(t, plat.capture)
	assert.NotNil(t, plat.recognizer)
	assert.NotNil(t, plat.overlayWindow)
	assert.NotNil(t, plat.clipboard)
	assert.NotNil(t, plat.opener)

	require.NotNil(t, plat.hotkeys)
	assert.NotNil(t, plat.hotkeys(nil, func(string) valobj.WindowMatch { return valobj.DefaultWindowMatch() }))

	require.NotNil(t, plat.rules)
	assert.Zero(t, plat.rules(domain.DefaultRules()).Window.MaxTitleBar, "the frame is the client area")

	assert.Len(t, plat.overlayOptions, 1, "the Option key is called Alt")
	assert.Len(t, plat.closers, 2, "the capture, then the text")
	assert.True(t, plat.close(quiet()))
}

// The test's own streams (pipes or files from go test) write somewhere, so
// they are left as they are.
func TestUseConsoleLeavesUsableStreams(t *testing.T) {
	out, errs := os.Stdout, os.Stderr

	useConsole()

	assert.Same(t, out, os.Stdout)
	assert.Same(t, errs, os.Stderr)

	assert.True(t, newConsole().usable(out.Fd()))
}
