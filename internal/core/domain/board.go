package domain

import (
	"sync/atomic"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// published is one Publish: the two values readers see together.
type published struct {
	snapshot *valobj.Snapshot
	capture  *valobj.CaptureView
}

// Board is the one place the UI thread reads the core: the latest Snapshot
// and the latest CaptureView, behind an atomic pointer. The engine goroutine
// publishes after every look and every command; any goroutine may read. It
// implements ports.Board.
//
// What is published is never changed afterwards, by the publisher or by a
// reader: a reader that wants to change a value copies it first.
type Board struct {
	latest atomic.Pointer[published]
}

// NewBoard builds an empty board: Snapshot and Capture return nil until the
// first Publish.
func NewBoard() *Board {
	return &Board{}
}

// Publish replaces both values at once. s and c must not be changed after
// the call.
func (b *Board) Publish(s *valobj.Snapshot, c *valobj.CaptureView) {
	b.latest.Store(&published{snapshot: s, capture: c})
}

// Snapshot returns the latest published Snapshot, or nil before the first.
func (b *Board) Snapshot() *valobj.Snapshot {
	if p := b.latest.Load(); p != nil {
		return p.snapshot
	}

	return nil
}

// Capture returns the latest published CaptureView, or nil when there is
// none yet.
func (b *Board) Capture() *valobj.CaptureView {
	if p := b.latest.Load(); p != nil {
		return p.capture
	}

	return nil
}
