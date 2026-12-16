// Command doctor says what msct can see of the game on this machine: every
// window that could be the game with what the matching rule made of it, and
// captures of the window it picks, with their size, their timing and the
// checks that show whether the picture is the game's own pixels.
//
//	GOOS=darwin go run ./tools/doctor [-o FILE.png] [-n 20] [-resolution best|nominal] [-legacy]
//	                                  [-window ID] [-all] [-request] [-no-capture] [-ocr X,Y,W,H]
//	go run ./tools/doctor [-o FILE.png] [-n 20] [-window ID] [-all] [-no-capture] [-ocr X,Y,W,H]   (on Windows)
//
// On macOS (doctor_mac.go) it starts with the Screen Recording permission
// and takes one capture through ScreenCaptureKit. On Windows
// (doctor_windows.go) it starts with the process's DPI awareness, describes
// each window as the system sees it, and takes two captures through GDI:
// the client area, which is what msct reads, and the whole window, to
// compare. -resolution, -legacy and -request are macOS only, and say so on
// Windows.
//
// It is a plain command line process: no window, no run loop. The captures
// are saved under ./frames/ by default, which is git-ignored, because they
// show character and player names.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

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

// options is the command line.
type options struct {
	out        string
	shots      int
	resolution string
	legacy     bool
	window     uint
	all        bool
	request    bool
	noCapture  bool
	ocr        string

	// given holds the name of every flag the command line set.
	given map[string]bool
}

func main() {
	opt := options{given: make(map[string]bool)}

	flag.StringVar(&opt.out, "o", "", "PNG to save the capture as (default: frames/doctor-<time>.png; "+
		"on Windows the whole window goes beside it as <name>-window.png)")
	flag.IntVar(&opt.shots, "n", 20, "number of captures to time")
	flag.StringVar(&opt.resolution, "resolution", "best", "macOS only: best (the display's backing pixels) or nominal (one pixel per point)")
	flag.BoolVar(&opt.legacy, "legacy", false, "macOS only: capture with CGWindowListCreateImage instead of ScreenCaptureKit")
	flag.UintVar(&opt.window, "window", 0, "window id to take for the game instead of the one the rule picks")
	flag.BoolVar(&opt.all, "all", false, "list every window, not only those named like the game")
	flag.BoolVar(&opt.request, "request", false, "macOS only: ask for the Screen Recording permission when it is missing")
	flag.BoolVar(&opt.noCapture, "no-capture", false, "stop after the window list")
	flag.StringVar(&opt.ocr, "ocr", "", "X,Y,W,H in capture pixels: read that line of text with the system's OCR "+
		"(Vision on macOS, Windows.Media.Ocr on Windows) at 36, 48 and 60 px")
	flag.Parse()

	flag.Visit(func(f *flag.Flag) { opt.given[f.Name] = true })

	if err := run(context.Background(), &opt); err != nil {
		fmt.Fprintln(os.Stderr, "doctor: "+err.Error())
		os.Exit(1)
	}
}

// readText reads the line of text in area at three sizes with reader: the
// crop msct's text reader makes, resized as its tries are.
func readText(ctx context.Context, reader ports.TextRecognizer, f *valobj.Frame, area valobj.Rect) error {
	line, ok := frames.Gray(f, area)
	if !ok {
		fmt.Println("ocr: the area lies outside the picture")

		return nil
	}

	heights := []int{36, 48, 60}
	images := make([]valobj.Gray, len(heights))

	for i := range heights {
		images[i] = frames.Resize(line, heights[i])
	}

	start := time.Now()

	texts, err := reader.ReadLines(ctx, images)
	if err != nil {
		return err
	}

	fmt.Printf("ocr:     area %d,%d %dx%d read in %.0f ms\n", area.X, area.Y, area.W, area.H, ms(time.Since(start)))

	for i := range heights {
		fmt.Printf("  %d px tall: %q\n", heights[i], texts[i])
	}

	return nil
}

func ms(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}

// parseRect reads "X,Y,W,H". An empty string is the empty rectangle.
func parseRect(text string) (valobj.Rect, error) {
	if len(text) == 0 {
		return valobj.Rect{}, nil
	}

	fields := strings.Split(text, ",")
	if len(fields) != 4 {
		return valobj.Rect{}, &ErrBadFlag{Flag: "ocr", Value: text}
	}

	var n [4]int

	for i := range fields {
		v, err := strconv.Atoi(strings.TrimSpace(fields[i]))
		if err != nil || v < 0 {
			return valobj.Rect{}, &ErrBadFlag{Flag: "ocr", Value: text}
		}

		n[i] = v
	}

	if n[2] == 0 || n[3] == 0 {
		return valobj.Rect{}, &ErrBadFlag{Flag: "ocr", Value: text}
	}

	return valobj.Rect{X: n[0], Y: n[1], W: n[2], H: n[3]}, nil
}
