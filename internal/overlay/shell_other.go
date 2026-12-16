//go:build (!darwin || !cgo) && !windows

package overlay

import (
	"context"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func (o *Overlay) run(context.Context) error {
	return &valobj.ErrUnsupported{Feature: "overlay window"}
}
