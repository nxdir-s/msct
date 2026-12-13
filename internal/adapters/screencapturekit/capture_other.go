//go:build !darwin || !cgo

package screencapturekit

import (
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// session is empty where there is no ScreenCaptureKit.
type session struct{}

func (s *session) shot(uint32, Method, Resolution, time.Duration) (*Shot, error) {
	return nil, &valobj.ErrUnsupported{Feature: "screen capture"}
}

func (s *session) close() {}
