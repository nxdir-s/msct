//go:build darwin && cgo

package appkit

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"io"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

const (
	// envSmoke makes the test binary open a window instead of running its
	// tests: Ebitengine needs the main thread, which a test never has, so
	// the spike runs the binary again with this set (the overlay's smoke
	// test does the same).
	envSmoke string = "MSCT_OVERLAY_SMOKE"

	spikeOK string = "spike ok"
)

// TestMain runs the tests, or, in the process the spike starts, the spike
// itself on the main thread.
func TestMain(m *testing.M) {
	if os.Getenv(envSmoke) == "1" {
		os.Exit(spike())
	}

	os.Exit(m.Run())
}

// guiSession reports whether this process can open a window: someone is
// logged in at the Mac as this user (as the overlay's smoke test asks).
func guiSession() bool {
	out, err := exec.Command("/bin/launchctl", "managername").Output()
	if err == nil && strings.TrimSpace(string(out)) == "Aqua" {
		return true
	}

	return exec.Command("/bin/launchctl", "print", "gui/"+strconv.Itoa(os.Getuid())).Run() == nil
}

// TestOverlayVisibilitySpike answers the question Phase 10 of docs/plan.md
// asks before the overlay hides itself while the game's window moves: does
// ebiten.SetWindowVisible(false) keep Update running (also idle, woken by
// ebiten.ScheduleFrame), keep the level Raise set, and show the window
// again without taking the focus? It does, so the overlay hides itself
// that way and ports.OverlayWindow has no SetShown of its own. It also
// checks Place and TopLeft on a real window. It opens a small window for
// about four seconds.
func TestOverlayVisibilitySpike(t *testing.T) {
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
	t.Logf("spike:\n%s", out)
	require.NoError(t, err, "the spike failed")
	assert.Contains(t, string(out), spikeOK)
}

// The places the spike puts the window at, in global points.
const (
	spikeX0 float64 = 200
	spikeY0 float64 = 150
	spikeX1 float64 = 260
	spikeY1 float64 = 180
)

// spikeGame is the window the spike drives through its phases, one check
// list per phase.
type spikeGame struct {
	adapter *Adapter

	phase   int
	at      time.Time
	updates int
	begun   time.Time

	stop   chan struct{}
	lines  []string
	failed bool
}

// spike opens the window, runs the phases and prints what each check saw.
// It returns the process's exit code.
func spike() int {
	g := &spikeGame{adapter: NewAdapter(slog.New(slog.NewTextHandler(io.Discard, nil))), stop: make(chan struct{})}

	ebiten.SetWindowTitle("msct spike")
	ebiten.SetWindowSize(200, 80)
	ebiten.SetWindowDecorated(false)
	ebiten.SetWindowFloating(true)
	ebiten.SetRunnableOnUnfocused(true)
	ebiten.SetTPS(30)
	// The overlay starts hidden and shows itself once it is placed.
	ebiten.SetWindowVisible(false)

	err := ebiten.RunGameWithOptions(g, &ebiten.RunGameOptions{InitUnfocused: true, ScreenTransparent: true})

	close(g.stop)

	for i := range g.lines {
		fmt.Println(g.lines[i])
	}

	if err != nil && !errors.Is(err, ebiten.Termination) {
		fmt.Println("run:", err)

		return 1
	}

	if g.failed || g.phase != spikeDone {
		fmt.Println("the spike did not pass, phase", g.phase)

		return 1
	}

	fmt.Println(spikeOK)

	return 0
}

const spikeDone int = 7

// check notes one check.
func (g *spikeGame) check(ok bool, format string, args ...any) {
	line := fmt.Sprintf(format, args...)

	if ok {
		g.lines = append(g.lines, "ok   "+line)

		return
	}

	g.failed = true
	g.lines = append(g.lines, "FAIL "+line)
}

// info notes what was seen, without judging it.
func (g *spikeGame) info(format string, args ...any) {
	g.lines = append(g.lines, "info "+fmt.Sprintf(format, args...))
}

// onMain runs f on the main thread, where AppKit may be touched.
func (g *spikeGame) onMain(f func()) {
	ebiten.RunOnMainThread(f)
}

// state is what AppKit says of the window.
func (g *spikeGame) state() windowState {
	var (
		st  windowState
		err error
	)

	g.onMain(func() { st, err = overlayState() })
	g.check(err == nil, "the window's state: %v", err)

	return st
}

// near is true when the window's top left is at (x, y), to the point.
func near(at valobj.PointF, x, y float64) bool {
	return math.Abs(at.X-x) <= 1 && math.Abs(at.Y-y) <= 1
}

// next starts the next phase.
func (g *spikeGame) next(now time.Time) {
	g.phase++
	g.at, g.updates = now, 0
}

// wake asks for a frame ten times a second, as the overlay's dock poller
// will while the window is hidden and idle.
func wake(stop <-chan struct{}) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			ebiten.ScheduleFrame()
		}
	}
}

func (g *spikeGame) Update() error {
	now := time.Now()
	if g.begun.IsZero() {
		g.begun, g.at = now, now
	}

	g.updates++
	elapsed := now.Sub(g.at)

	if now.Sub(g.begun) > 20*time.Second {
		g.check(false, "phase %d did not end", g.phase)

		return ebiten.Termination
	}

	var err error

	switch g.phase {
	case 0:
		g.onMain(func() {
			err = errors.Join(g.adapter.SetActivation(true), g.adapter.Raise(26), g.adapter.Place(valobj.PointF{X: spikeX0, Y: spikeY0}))
		})
		g.check(err == nil, "activation, Raise(26) and Place before the first show: %v", err)
		g.next(now)
	case 1:
		if elapsed < 500*time.Millisecond {
			return nil
		}

		st := g.state()
		g.check(g.updates >= 5, "Update runs before the first show: %d in %v", g.updates, elapsed.Round(time.Millisecond))
		g.check(!st.Visible, "not visible before the first show")
		g.check(st.Level == 27, "level 27 before the first show: %d", st.Level)

		// Ebitengine gives the window its size after the first Update, and
		// AppKit keeps a window's bottom-left corner when its size
		// changes: what was placed before that has moved, so the overlay
		// places itself again after every change of size.
		var at valobj.PointF

		g.onMain(func() { at, err = g.adapter.TopLeft() })
		g.info("placed at the first Update, before Ebitengine sized the window: now at %v %v", at, err)

		g.onMain(func() {
			err = g.adapter.Place(valobj.PointF{X: spikeX0, Y: spikeY0})

			if err == nil {
				at, err = g.adapter.TopLeft()
			}
		})
		g.check(err == nil && near(at, spikeX0, spikeY0), "TopLeft is where Place put it: %v %v", at, err)

		ebiten.SetWindowVisible(true)
		g.next(now)
	case 2:
		if elapsed < 500*time.Millisecond {
			return nil
		}

		st := g.state()
		g.check(st.Visible, "visible after SetWindowVisible(true)")
		g.check(st.Level == 27, "level 27 after the first show: %d", st.Level)
		g.check(!st.Key && !st.AppActive, "not focused after the first show: key window %t, application active %t", st.Key, st.AppActive)
		g.check(near(valobj.PointF{X: st.Frame.X, Y: st.Frame.Y}, spikeX0, spikeY0), "still placed after the show: %v", st.Frame)

		ebiten.SetWindowVisible(false)
		g.next(now)
	case 3:
		if elapsed < time.Second {
			return nil
		}

		st := g.state()
		g.check(!st.Visible, "hidden by SetWindowVisible(false)")
		g.check(st.Level == 27, "level 27 while hidden: %d", st.Level)
		g.check(g.updates >= 15, "Update runs while hidden, at 30 ticks a second: %d in %v", g.updates, elapsed.Round(time.Millisecond))

		// Idle, as the overlay is when nobody uses it: Update only when
		// woken.
		ebiten.SetTPS(ebiten.SyncWithFPS)
		ebiten.SetFPSMode(ebiten.FPSModeVsyncOffMinimum) //nolint:staticcheck // the event-driven mode the overlay idles in

		go wake(g.stop)

		g.next(now)
	case 4:
		if elapsed < time.Second {
			return nil
		}

		g.check(g.updates >= 5, "Update runs while hidden and idle, woken by ScheduleFrame: %d in %v", g.updates, elapsed.Round(time.Millisecond))

		g.onMain(func() {
			err = errors.Join(g.adapter.Raise(30), g.adapter.Place(valobj.PointF{X: spikeX1, Y: spikeY1}))
		})

		st := g.state()
		g.check(err == nil && st.Level == 31, "Raise(30) while hidden: level %d %v", st.Level, err)
		g.check(near(valobj.PointF{X: st.Frame.X, Y: st.Frame.Y}, spikeX1, spikeY1), "Place while hidden: %v", st.Frame)

		// A change of size while hidden, as the overlay's fit makes.
		ebiten.SetWindowSize(240, 100)
		g.next(now)
	case 5:
		if elapsed < 300*time.Millisecond {
			return nil
		}

		st := g.state()
		g.info("SetWindowSize(240, 100) while hidden: the frame is now %v", st.Frame)

		g.onMain(func() { err = g.adapter.Place(valobj.PointF{X: spikeX1, Y: spikeY1}) })
		g.check(err == nil, "Place again after the resize: %v", err)

		ebiten.SetWindowVisible(true)
		g.next(now)
	case 6:
		if elapsed < 500*time.Millisecond {
			return nil
		}

		st := g.state()
		g.check(st.Visible, "visible again")
		g.check(st.Level == 31, "level 31 after showing again: %d", st.Level)
		g.check(!st.Key && !st.AppActive, "not focused after showing again: key window %t, application active %t", st.Key, st.AppActive)
		g.check(near(valobj.PointF{X: st.Frame.X, Y: st.Frame.Y}, spikeX1, spikeY1), "placed after showing again: %v", st.Frame)

		g.next(now)

		return ebiten.Termination
	}

	return nil
}

func (g *spikeGame) Draw(screen *ebiten.Image) {
	screen.Fill(color.RGBA{R: 40, G: 44, B: 60, A: 255})
}

func (g *spikeGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	return outsideWidth, outsideHeight
}
