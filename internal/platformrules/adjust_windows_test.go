//go:build windows

package platformrules

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nxdir-s/msct/internal/core/domain"
)

// On Windows the frame is the client area: no title bar is measured, and
// nothing else changes.
func TestAdjustTakesNoTitleBar(t *testing.T) {
	got := Adjust(domain.DefaultRules())
	assert.Zero(t, got.Window.MaxTitleBar)

	want := domain.DefaultRules()
	want.Window.MaxTitleBar = 0
	assert.Equal(t, want, got)
	assert.NotZero(t, domain.DefaultRules().Window.MaxTitleBar, "the domain's own rules are not changed")
}
