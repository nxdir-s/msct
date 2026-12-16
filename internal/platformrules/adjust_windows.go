//go:build windows

package platformrules

import "github.com/nxdir-s/msct/internal/core/domain"

// Adjust is r for Windows. The window list gives the game's client area
// (adapters/win32), which has no title bar above it: none is measured.
func Adjust(r domain.Rules) domain.Rules {
	r.Window.MaxTitleBar = 0

	return r
}
