//go:build !windows

package platformrules

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nxdir-s/msct/internal/core/domain"
)

// Outside Windows the rules are the domain's own.
func TestAdjustLeavesTheRules(t *testing.T) {
	assert.Equal(t, domain.DefaultRules(), Adjust(domain.DefaultRules()))
}
