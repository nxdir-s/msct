//go:build !unix && !windows

package lockfile

import (
	"os"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func lock(*os.File) (bool, error) {
	return false, &valobj.ErrUnsupported{Feature: "single-instance lock"}
}

func unlock(*os.File) error {
	return &valobj.ErrUnsupported{Feature: "single-instance lock"}
}
