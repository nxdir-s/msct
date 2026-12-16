//go:build !windows

package platformrules

import "github.com/nxdir-s/msct/internal/core/domain"

// Adjust is r for this system: unchanged.
func Adjust(r domain.Rules) domain.Rules {
	return r
}
