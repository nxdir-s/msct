//go:build (darwin && cgo) || windows

package overlay

import (
	"context"
	"fmt"
	"os"
	"os/exec"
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
	// smokeNoGraphics starts the line the overlay process prints when no
	// graphics driver could be made for the window: on Windows, a
	// transparent window needs OpenGL 3.2, which a machine with no GPU
	// driver (a CI runner) may lack.
	smokeNoGraphics string = "smoke: no graphics driver:"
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
		if noGraphics(err) {
			fmt.Println(smokeNoGraphics, err)
		} else {
			fmt.Println("run:", err)
		}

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

// noGraphics is true for the error Ebitengine gives when it could make no
// graphics driver for the window: none of its drivers ("failed to choose
// graphics drivers"), or GLFW without the OpenGL it asked for. Ebitengine
// has no typed error for it, so its words are read.
func noGraphics(err error) bool {
	text := err.Error()

	for _, words := range []string{"graphics driver", "OpenGL", "WGL", "pixel format"} {
		if strings.Contains(text, words) {
			return true
		}
	}

	return false
}

// The real window, against a fake API: it opens, is clicked through by a
// script, and closes by itself within a second or two. Where the window
// gets no graphics driver (Windows without OpenGL 3.2) the test is skipped.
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
	if strings.Contains(string(out), smokeNoGraphics) {
		t.Skip("no graphics driver for the window here:\n" + string(out))
	}

	require.NoError(t, err, "the overlay process failed:\n%s", out)
	assert.Contains(t, string(out), smokeOK)
}
