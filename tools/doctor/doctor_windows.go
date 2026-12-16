//go:build windows

package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/nxdir-s/msct/internal/adapters/gdi"
	"github.com/nxdir-s/msct/internal/adapters/win32"
	"github.com/nxdir-s/msct/internal/adapters/winocr"
	"github.com/nxdir-s/msct/internal/core/domain"
	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/platformrules"
	"github.com/nxdir-s/msct/internal/windowmatch"
	"github.com/nxdir-s/msct/tools/internal/frames"
)

// blackShare is the share of pure-black pixels above which a capture is
// taken for one that did not get the window's pixels.
const blackShare float64 = 0.9

// run is the doctor on Windows: the process's DPI awareness, every window
// that could be the game as the system describes it, the pick, then two
// captures of it through GDI, the client area (what msct reads) and the
// whole window, each with its checks, its timing and its PNG.
func run(ctx context.Context, opt *options) (err error) {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	// The window list first: it makes the process per-monitor DPI aware,
	// as msct is, so every answer after it is in real pixels.
	windows := win32.NewAdapter(logger)

	area, err := parseRect(opt.ocr)
	if err != nil {
		return err
	}

	for _, name := range []string{"resolution", "legacy", "request"} {
		if opt.given[name] {
			fmt.Printf("-%s is macOS only: it means nothing on Windows and is ignored\n", name)
		}
	}

	// The rule msct itself starts with on this system.
	match := domain.GameRule(platformrules.Adjust(domain.DefaultRules()), "", uint32(opt.window))

	candidates, err := windows.Candidates(ctx, match)
	if err != nil {
		return err
	}

	fmt.Println("== Process")
	fmt.Println("DPI awareness: " + awareness(ctx, windows, candidates))
	fmt.Println("Screen capture: Windows asks no permission")

	fmt.Println()
	fmt.Println("== Windows")

	var picked *entity.Window

	for i := range candidates {
		c := &candidates[i]
		if c.Picked {
			picked = &c.Window
		}

		if !opt.all && !c.Accepted && !c.Named {
			continue
		}

		candidate(ctx, windows, c)
	}

	fmt.Println()
	fmt.Println("== Pick")

	// Windows named like the game only in their title (a note, a browser
	// tab) are seen and not taken.
	for i := range candidates {
		if c := &candidates[i]; c.TitleOnly {
			fmt.Printf("seen, not taken: id=%d owner=%q (its title names the game, its owner does not; -window %d or Pick window in msct takes it)\n",
				c.Window.ID, c.Window.Owner, c.Window.ID)
		}
	}

	if picked == nil {
		fmt.Println("no window passes the rule: " + (&valobj.ErrNoWindow{}).Error())

		return nil
	}

	describePick(ctx, windows, picked, candidates)

	if opt.noCapture {
		return nil
	}

	path := opt.out
	if len(path) == 0 {
		path = filepath.Join("frames", "doctor-"+frames.Stamp(time.Now())+".png")
	}

	fmt.Println()
	fmt.Println("== Capture: the client area (PrintWindow, PW_CLIENTONLY), what msct reads")

	client, err := shoot(ctx, logger, windows, picked.ID, true, opt.shots, path)
	if err != nil {
		return err
	}

	fmt.Println()
	fmt.Println("== Capture: the whole window (PrintWindow), to compare")

	if _, err := shoot(ctx, logger, windows, picked.ID, false, opt.shots, beside(path, "-window")); err != nil {
		return err
	}

	if area.W == 0 {
		return nil
	}

	fmt.Println()
	fmt.Println("== Text (Windows.Media.Ocr)")

	if client == nil {
		fmt.Println("skipped: no picture of the client area")

		return nil
	}

	return readWindowsText(ctx, logger, client.Frame, area)
}

// awareness is this process's DPI awareness, as the first window that can
// be described says it, or why it is not known.
func awareness(ctx context.Context, windows *win32.Adapter, candidates []windowmatch.Candidate) string {
	why := "no window to ask through"

	for i := range candidates {
		d, err := windows.Describe(ctx, candidates[i].Window.ID)
		if err != nil {
			why = err.Error()

			continue
		}

		return d.Awareness
	}

	return "unknown: " + why
}

// candidate prints one window: what the rule made of it, and what the
// system says of it.
func candidate(ctx context.Context, windows *win32.Adapter, c *windowmatch.Candidate) {
	mark := "   "
	if c.Picked {
		mark = "-> "
	} else if c.Accepted {
		mark = " + "
	}

	w := &c.Window
	fmt.Printf("%sid=%d pid=%d owner=%q title=%q layer=%d bounds=(%.0f,%.0f %.0fx%.0f points) on-screen=%t: %s\n",
		mark, w.ID, w.PID, w.Owner, w.Title, w.Layer, w.X, w.Y, w.Width, w.Height, w.OnScreen, c.Reason)

	d, err := windows.Describe(ctx, w.ID)
	if err != nil {
		fmt.Println("     not described: " + err.Error())

		return
	}

	fmt.Printf("     description=%q exe=%q class=%q\n", d.Description, d.Exe, d.Class)
	fmt.Printf("     topmost=%t cloaked=%t visible=%t minimised=%t\n", d.Topmost, d.Cloaked, d.Visible, d.Iconic)
	fmt.Printf("     window %s, client %s (screen pixels)\n", pixels(d.Window), pixels(d.Client))
	fmt.Printf("     display: %s at %gx (%.0f DPI); DPI awareness: the window's %s, the doctor's %s\n",
		pixels(d.Monitor), d.Scale, d.Scale*96, d.WindowAwareness, d.Awareness)
}

// describePick prints the picked window and why it won.
func describePick(ctx context.Context, windows *win32.Adapter, w *entity.Window, candidates []windowmatch.Candidate) {
	accepted := 0
	reason := ""

	for i := range candidates {
		if candidates[i].Accepted {
			accepted++
		}

		if candidates[i].Picked {
			reason = candidates[i].Reason
		}
	}

	fmt.Printf("window id=%d owner=%q title=%q layer=%d\n", w.ID, w.Owner, w.Title, w.Layer)
	fmt.Printf("  why: %s; the largest of %d accepted window(s)", reason, accepted)

	if w.OnScreen {
		fmt.Println(" on screen")
	} else {
		fmt.Println(", none of which is on screen (the game is minimised or cloaked)")
	}

	fmt.Printf("  client area: %.0f,%.0f  %.0fx%.0f points\n", w.X, w.Y, w.Width, w.Height)

	if scale, err := windows.DisplayScale(ctx, w); err != nil {
		fmt.Println("  display: scale unknown: " + err.Error())
	} else {
		fmt.Printf("  display: %gx scale (%.0fx%.0f pixels)\n", scale, w.Width*scale, w.Height*scale)
	}

	d, err := windows.Describe(ctx, w.ID)
	if err != nil {
		fmt.Println("  not described: " + err.Error())
	} else if d.Iconic {
		fmt.Printf("  minimised: it comes back at %s; msct waits for it, and these captures fail\n", pixels(d.Restored))
	}

	if area, ok := domain.NewClientArea(platformrules.Adjust(domain.DefaultRules())).Measure(w.Width, w.Height); ok {
		fmt.Printf("  game resolution: %s (no title bar: on Windows the frame is the client area)\n", clientName(area))
	} else {
		fmt.Println("  game resolution: no standard game resolution fits this client area")
	}

	if w.Layer > 0 {
		fmt.Println("  the game is topmost: the overlay must stay topmost above it")
	}
}

// shoot takes one capture of window id, client area only or the whole
// window, prints its checks, times n more and saves the first as path. A
// capture the system refuses is printed, not returned, so the other kind
// is still taken: the shot is nil then. The error is the save's, the
// timing's or the close's.
func shoot(ctx context.Context, logger *slog.Logger, windows *win32.Adapter, id uint32, clientOnly bool, n int,
	path string) (first *gdi.Shot, err error) {
	capture := gdi.NewAdapter(logger, windows, gdi.WithClientOnly(clientOnly))

	// A close that fails is the error when nothing else failed, and is
	// logged when something did.
	defer func() {
		closeErr := capture.Close()
		if closeErr == nil {
			return
		}

		if err == nil {
			err = closeErr

			return
		}

		logger.WarnContext(ctx, "closing the capture failed", slog.String("error", closeErr.Error()))
	}()

	first, err = capture.Shot(ctx, id)
	if err != nil {
		fmt.Println("failed: " + err.Error())

		return nil, nil
	}

	f := first.Frame
	fmt.Printf("picture: %dx%d pixels\n", f.Width, f.Height)
	fmt.Printf("client:  %dx%d pixels, in the window's own DPI awareness\n", first.ClientWidth, first.ClientHeight)
	fmt.Printf("window:  %.0fx%.0f points (its client area)\n", first.WindowWidth, first.WindowHeight)
	fmt.Printf("scale:   %.4f pixels per point (window %s, display %s)\n", f.Scale, dpiText(first.WindowDPI), dpiText(first.MonitorDPI))

	share := black(f)
	fmt.Printf("black:   %.2f%% of the pixels are pure black\n", share*100)

	if share > blackShare {
		fmt.Println("  WARNING: (almost) all black: PrintWindow did not get the window's pixels. Send this back.")
	}

	fmt.Printf("first capture: %.1f ms\n", ms(first.Capture))

	if err := timeShots(ctx, capture, id, n); err != nil {
		return nil, err
	}

	if err := frames.SavePNG(path, f); err != nil {
		return nil, err
	}

	fmt.Println("saved: " + path + " (shows names: keep it under ./frames/)")

	return first, nil
}

// timeShots takes n more captures and prints the median and the worst.
func timeShots(ctx context.Context, capture *gdi.Adapter, id uint32, n int) error {
	if n <= 0 {
		return nil
	}

	took := make([]float64, 0, n)

	for range n {
		start := time.Now()

		if _, err := capture.Shot(ctx, id); err != nil {
			return err
		}

		took = append(took, ms(time.Since(start)))
	}

	sort.Float64s(took)

	fmt.Printf("timing:  %d captures, median %.1f ms, worst %.1f ms, best %.1f ms (target: about 100 ms)\n",
		n, took[len(took)/2], took[len(took)-1], took[0])

	return nil
}

// readWindowsText reads area of f with Windows.Media.Ocr, then lets the
// recognizer go.
func readWindowsText(ctx context.Context, logger *slog.Logger, f *valobj.Frame, area valobj.Rect) (err error) {
	reader := winocr.NewAdapter(logger)

	// A close that fails is the error when nothing else failed, and is
	// logged when something did.
	defer func() {
		closeErr := reader.Close()
		if closeErr == nil {
			return
		}

		if err == nil {
			err = closeErr

			return
		}

		logger.WarnContext(ctx, "closing the recognizer failed", slog.String("error", closeErr.Error()))
	}()

	return readText(ctx, reader, f, area)
}
