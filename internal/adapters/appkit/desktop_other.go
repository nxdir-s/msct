//go:build !darwin || !cgo

package appkit

import (
	"github.com/nxdir-s/msct/internal/core/valobj"
)

func setPasteboard(string, string) error {
	return &valobj.ErrUnsupported{Feature: "clipboard"}
}

func openFolder(string) error {
	return &valobj.ErrUnsupported{Feature: "opening a folder"}
}
