//go:build !darwin || !cgo

package vision

import (
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func readLine(*valobj.Gray, time.Duration) (string, error) {
	return "", &valobj.ErrUnsupported{Feature: "text recognition"}
}
