//go:build !windows

package main

import (
	"log/slog"

	"github.com/nxdir-s/msct/internal/adapters/quartz"
	"github.com/nxdir-s/msct/internal/adapters/screencapturekit"
)

// newPlatform is the tool on macOS: the window list from quartz and the
// whole window through ScreenCaptureKit, at the -resolution asked for. It
// is the build for every system but Windows; elsewhere the adapters are
// their stubs.
func newPlatform(logger *slog.Logger, set *settings) (*platform, error) {
	res, err := parseResolution(set.resolution)
	if err != nil {
		return nil, err
	}

	shooter := screencapturekit.NewAdapter(logger, screencapturekit.WithResolution(res))

	return &platform{windows: quartz.NewAdapter(logger), capture: shooter, close: shooter.Close}, nil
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
