// Command capture harvests frames of the game window for the readers'
// tests: one PNG of the whole window every interval, named by time.
//
//	GOOS=darwin go run ./tools/capture [-o DIR] [-every 1.5s] [-n N] [-resolution best|nominal] [-window ID]
//
// The frames show character and player names. DIR defaults to ./frames,
// which is git-ignored; black out the name strips before a frame becomes a
// fixture under testdata/.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/nxdir-s/msct/internal/adapters/quartz"
	"github.com/nxdir-s/msct/internal/adapters/screencapturekit"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
	"github.com/nxdir-s/msct/tools/internal/frames"
)

// ErrBadFlag is a flag value the tool does not know.
type ErrBadFlag struct {
	Flag  string
	Value string
}

func (e *ErrBadFlag) Error() string {
	return "unknown value '" + e.Value + "' for -" + e.Flag
}

func main() {
	out := flag.String("o", "frames", "folder to write the PNGs to")
	every := flag.Duration("every", 1500*time.Millisecond, "time between two frames")
	count := flag.Int("n", 20, "number of frames to take (0: until interrupted)")
	resolution := flag.String("resolution", "best", "best (the display's backing pixels) or nominal (one pixel per point)")
	window := flag.Uint("window", 0, "window id to capture instead of the one the rule picks")
	flag.Parse()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	err := run(ctx, *out, *every, *count, *resolution, uint32(*window))

	cancel()

	if err != nil {
		fmt.Fprintln(os.Stderr, "capture: "+err.Error())
		os.Exit(1)
	}
}

func run(ctx context.Context, dir string, every time.Duration, count int, resolution string, id uint32) (err error) {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

	res, err := parseResolution(resolution)
	if err != nil {
		return err
	}

	shooter := screencapturekit.NewAdapter(logger, screencapturekit.WithResolution(res))

	// A close that fails is the error when nothing else failed, and is
	// logged when something did.
	defer func() {
		closeErr := shooter.Close()
		if closeErr == nil {
			return
		}

		if err == nil {
			err = closeErr

			return
		}

		logger.WarnContext(ctx, "closing the capture failed", slog.String("error", closeErr.Error()))
	}()

	var windows ports.Windows = quartz.NewAdapter(logger)
	var capture ports.Capture = shooter

	match := valobj.DefaultWindowMatch()
	match.ID = id

	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for taken := 0; count == 0 || taken < count; taken++ {
		if taken > 0 {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
			}
		}

		game, err := windows.Find(ctx, match)
		if err != nil {
			return err
		}

		start := time.Now()

		frame, err := capture.Window(ctx, game.ID)
		if err != nil {
			return err
		}

		took := time.Since(start)
		path := filepath.Join(dir, "frame-"+frames.Stamp(start)+".png")

		if err := frames.SavePNG(path, frame); err != nil {
			return err
		}

		fmt.Printf("%s  %dx%d  %.0f ms\n", path, frame.Width, frame.Height, float64(took.Microseconds())/1000)
	}

	return nil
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
