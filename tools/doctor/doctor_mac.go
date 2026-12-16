//go:build !windows

package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/nxdir-s/msct/internal/adapters/quartz"
	"github.com/nxdir-s/msct/internal/adapters/screencapturekit"
	"github.com/nxdir-s/msct/internal/adapters/vision"
	"github.com/nxdir-s/msct/internal/core/domain"
	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/platformrules"
	"github.com/nxdir-s/msct/internal/windowmatch"
	"github.com/nxdir-s/msct/tools/internal/frames"
)

// run is the doctor on macOS: the Screen Recording permission, the window
// list from quartz, and one capture through ScreenCaptureKit. It is the
// build for every system but Windows; elsewhere the adapters are their
// stubs.
func run(ctx context.Context, opt *options) (err error) {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	windows := quartz.NewAdapter(logger)

	resolution, err := parseResolution(opt.resolution)
	if err != nil {
		return err
	}

	area, err := parseRect(opt.ocr)
	if err != nil {
		return err
	}

	fmt.Println("== Permission")

	allowed, err := windows.ScreenAccess(ctx, opt.request)
	if err != nil {
		return err
	}

	if allowed {
		fmt.Println("Screen Recording: granted")
	} else {
		fmt.Println("Screen Recording: NOT granted (window titles are blank and nothing can be captured)")
		fmt.Println("  Allow the terminal in System Settings > Privacy & Security > Screen & System Audio Recording,")
		fmt.Println("  then restart the terminal: a grant reaches only processes started after it.")
	}

	// The rule msct itself starts with on this system.
	match := domain.GameRule(platformrules.Adjust(domain.DefaultRules()), "", uint32(opt.window))

	candidates, err := windows.Candidates(ctx, match)
	if err != nil {
		return err
	}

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

		mark := "   "
		if c.Picked {
			mark = "-> "
		} else if c.Accepted {
			mark = " + "
		}

		scale, err := windows.DisplayScale(ctx, &c.Window)
		scaleText := strconv.FormatFloat(scale, 'f', -1, 64) + "x"

		if err != nil {
			scaleText = "off-display"
		}

		w := &c.Window
		fmt.Printf("%sid=%d pid=%d owner=%q title=%q layer=%d bounds=(%.0f,%.0f %.0fx%.0f) on-screen=%t scale=%s: %s\n",
			mark, w.ID, w.PID, w.Owner, w.Title, w.Layer, w.X, w.Y, w.Width, w.Height, w.OnScreen, scaleText, c.Reason)
	}

	fmt.Println()
	fmt.Println("== Pick")

	// Windows named like the game only in their title (a note, a browser
	// tab, a Windows layer) are seen and not taken.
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

	describe(ctx, windows, picked, candidates)

	if opt.noCapture {
		return nil
	}

	fmt.Println()
	fmt.Println("== Capture")

	if !allowed {
		fmt.Println("skipped: no Screen Recording permission")

		return nil
	}

	method := screencapturekit.MethodScreenshot
	if opt.legacy {
		method = screencapturekit.MethodWindowList
	}

	capture := screencapturekit.NewAdapter(logger,
		screencapturekit.WithResolution(resolution),
		screencapturekit.WithMethod(method),
	)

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

	first, err := capture.Shot(ctx, picked.ID)
	if err != nil {
		return err
	}

	report(first, opt, picked)

	if err := timing(ctx, capture, picked.ID, opt.shots); err != nil {
		return err
	}

	path := opt.out
	if len(path) == 0 {
		path = filepath.Join("frames", "doctor-"+frames.Stamp(time.Now())+".png")
	}

	if err := frames.SavePNG(path, first.Frame); err != nil {
		return err
	}

	fmt.Println("saved: " + path + " (shows names: keep it under ./frames/)")

	if area.W > 0 {
		return readText(ctx, vision.NewAdapter(logger), first.Frame, area)
	}

	return nil
}

// describe prints the picked window and why it won.
func describe(ctx context.Context, windows *quartz.Adapter, w *entity.Window, candidates []windowmatch.Candidate) {
	accepted := 0

	for i := range candidates {
		if candidates[i].Accepted {
			accepted++
		}
	}

	reason := ""

	for i := range candidates {
		if candidates[i].Picked {
			reason = candidates[i].Reason
		}
	}

	fmt.Printf("window id=%d owner=%q title=%q layer=%d\n", w.ID, w.Owner, w.Title, w.Layer)
	fmt.Printf("  why: %s; the largest of %d accepted window(s)", reason, accepted)

	if w.OnScreen {
		fmt.Println(" on screen")
	} else {
		fmt.Println(", none of which is on screen (the game is minimised, hidden or on another Space)")
	}

	fmt.Printf("  bounds: %.0f,%.0f  %.0fx%.0f points\n", w.X, w.Y, w.Width, w.Height)

	if scale, err := windows.DisplayScale(ctx, w); err != nil {
		fmt.Println("  display: backing scale unknown: " + err.Error())
	} else {
		fmt.Printf("  display: %gx backing scale (%.0fx%.0f backing pixels)\n", scale, w.Width*scale, w.Height*scale)
	}

	if area, ok := domain.NewClientArea(platformrules.Adjust(domain.DefaultRules())).Measure(w.Width, w.Height); ok {
		fmt.Printf("  client area: %s with a %.0f point title bar above it\n", clientName(area), area.Top)
	} else {
		fmt.Println("  client area: no standard game resolution fits this window; measure the title bar from the PNG")
	}

	if w.Layer > 0 {
		fmt.Printf("  layer %d is above ordinary windows: the overlay must be raised to layer %d or higher\n", w.Layer, w.Layer+1)
	}
}

// report prints what one capture says about pixel fidelity.
func report(shot *Shot, opt *options, w *entity.Window) {
	f := shot.Frame

	fmt.Printf("method: %s, resolution: %s\n", methodName(opt.legacy), opt.resolution)
	fmt.Printf("picture: %dx%d pixels\n", f.Width, f.Height)
	fmt.Printf("window:  %.0fx%.0f points\n", shot.WindowWidth, shot.WindowHeight)
	fmt.Printf("ratio:   %.4f x %.4f pixels per point (display backing scale %g)\n",
		float64(f.Width)/shot.WindowWidth, float64(f.Height)/shot.WindowHeight, shot.DisplayScale)

	ratio := float64(f.Width) / shot.WindowWidth
	whole := ratio == float64(int(ratio)) && float64(f.Height) == shot.WindowHeight*ratio

	if whole {
		fmt.Println("  ok: a whole number of pixels per point in both directions, so the system resampled nothing")
	} else {
		fmt.Println("  WARNING: not a whole number of pixels per point: the picture was resampled or clipped")
	}

	fmt.Printf("colour:  %s, %s\n", shot.ColorSpace, convertedText(shot.Converted))
	fmt.Printf("first capture: %.1f ms finding the window + %.1f ms for the picture\n", ms(shot.Lookup), ms(shot.Capture))

	if f.Width%2 == 0 && f.Height%2 == 0 && ratio == 2 {
		share := doubled(f)
		fmt.Printf("pixel doubling: %.2f%% of 2x2 blocks hold one colour\n", share*100)

		if share > doubledShare {
			fmt.Println("  the game draws at POINTS and the display doubles it: -resolution nominal loses nothing")
		} else {
			fmt.Println("  the game draws at BACKING pixels: this picture is its own pixels, a nominal one is a blurred half")
		}
	} else if ratio == 1 && shot.DisplayScale > 1 {
		fmt.Printf("pixel doubling: not measurable at one pixel per point on a %gx display;\n", shot.DisplayScale)
		fmt.Println("  WARNING: if the game draws at backing pixels this picture is a blurred half: use -resolution best")
	}

	clear := corners(f)
	fmt.Printf("corners: %d of 4 are transparent (a rounded window corner, black in the PNG)\n", clear)

	// The crop the look loop makes, by the domain's own measure.
	client := domain.NewClientArea(platformrules.Adjust(domain.DefaultRules()))

	if area, ok := client.Measure(w.Width, w.Height); ok {
		top := client.InsetTop(f)

		fmt.Printf("crop:    the client area is rows %d.. of the picture: %dx%d pixels (%s points under a %.0f point title bar)\n",
			top, f.Width, f.Height-top, clientName(area), area.Top)
	}
}

// timing takes n more captures and prints the median and the worst.
func timing(ctx context.Context, capture *screencapturekit.Adapter, id uint32, n int) error {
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

// doubledShare is the share of single-colour 2x2 blocks above which a
// picture at two pixels per point is taken for a pixel-doubled one.
const doubledShare float64 = 0.995

// Shot is the capture adapter's picture with its details.
type Shot = screencapturekit.Shot

func methodName(legacy bool) string {
	if legacy {
		return "CGWindowListCreateImage (dlsym)"
	}

	return "SCScreenshotManager"
}

func convertedText(converted bool) string {
	if converted {
		return "redrawn into BGRA sRGB"
	}

	return "the system's own BGRA bytes"
}

func parseResolution(name string) (screencapturekit.Resolution, error) {
	switch name {
	case "nominal":
		return screencapturekit.ResolutionNominal, nil
	case "best":
		return screencapturekit.ResolutionBest, nil
	default:
		return 0, &ErrBadFlag{Flag: "resolution", Value: name}
	}
}
