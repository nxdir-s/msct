//go:build darwin && cgo

package overlay

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// envSmoke makes the test binary open the overlay instead of running
	// its tests: Ebitengine needs the main thread, which a test never
	// has, so the smoke test runs the binary again with this set.
	envSmoke string = "MSCT_OVERLAY_SMOKE"

	smokeOK string = "smoke ok"
)

// TestMain runs the tests, or, in the process the smoke test starts, the
// overlay itself on the main thread.
func TestMain(m *testing.M) {
	if os.Getenv(envSmoke) == "1" {
		os.Exit(smoke())
	}

	os.Exit(m.Run())
}

// smoke opens the overlay against a fake API, clicks through its panels
// with a script, and closes it. It returns the process's exit code.
func smoke() int {
	fonts, err := loadFonts()
	if err != nil {
		fmt.Println("fonts:", err)

		return 1
	}

	api := newFakeAPI()
	api.snap = tracking()
	api.windows = someWindows(3)
	api.capture = someCapture(400, 44, false)
	api.layer = 26

	window := &fakeWindow{}
	steps := []string{idSettings, idCapture, idDone, idDrawer, idDrawerClose, idDrawer, idSettings, idPick, idDone}
	at := 0
	missed := ""

	script := func(_ context.Context, d *Director) bool {
		if at >= len(steps) {
			return false
		}

		if !d.Click(steps[at]) {
			missed = steps[at]

			return false
		}

		at++

		return true
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if err := NewOverlay(api, window, fonts, quiet(), WithAccessory(true), WithScript(script, 3)).Run(ctx); err != nil {
		fmt.Println("run:", err)

		return 1
	}

	switch {
	case len(missed) != 0:
		fmt.Println("nothing to click called", missed)
	case ctx.Err() != nil:
		fmt.Println("the script did not end the overlay")
	case len(window.accessory) != 1 || !window.accessory[0]:
		fmt.Println("the activation policy was not set once:", window.accessory)
	case len(window.raised) == 0 || window.raised[0] != 26:
		fmt.Println("the window was not raised above the game's layer:", window.raised)
	case !api.settings.LogOpen:
		fmt.Println("the log's drawer was not stored open")
	case api.settings.Placed:
		fmt.Println("the docked card's position was stored: only the pill's is")
	case len(window.placed) == 0:
		fmt.Println("the window was never placed on the game")
	default:
		fmt.Println(smokeOK)

		return 0
	}

	return 1
}

// guiSession reports whether this process can open a window: someone is
// logged in at the Mac as this user. launchd says so in two ways: the
// process's own session is the login session ("Aqua"), or, for a process
// started from a background session of the same user (an agent, ssh), the
// user's GUI domain exists.
func guiSession() bool {
	out, err := exec.Command("/bin/launchctl", "managername").Output()
	if err == nil && strings.TrimSpace(string(out)) == "Aqua" {
		return true
	}

	return exec.Command("/bin/launchctl", "print", "gui/"+strconv.Itoa(os.Getuid())).Run() == nil
}

// The real window, against a fake API: it opens, is clicked through by a
// script, and closes by itself within a second or two.
func TestOverlayOpensAndCloses(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}

	if !guiSession() {
		t.Skip("no GUI session to open a window in")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), envSmoke+"=1")

	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "the overlay process failed:\n%s", out)
	assert.Contains(t, string(out), smokeOK)
}
