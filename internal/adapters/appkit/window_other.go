//go:build !darwin || !cgo

package appkit

import (
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func raise(int) (int, error) {
	return 0, &valobj.ErrUnsupported{Feature: "overlay window level"}
}

func place(valobj.PointF) error {
	return &valobj.ErrUnsupported{Feature: "overlay window place"}
}

func topLeft() (valobj.PointF, error) {
	return valobj.PointF{}, &valobj.ErrUnsupported{Feature: "overlay window place"}
}

func setActivation(bool) error {
	return &valobj.ErrUnsupported{Feature: "activation policy"}
}

func alert(string, string, time.Duration) error {
	return &valobj.ErrUnsupported{Feature: "alert"}
}
