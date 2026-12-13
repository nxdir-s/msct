package appkit

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLevelAbove(t *testing.T) {
	const floating = 3

	tests := []struct {
		name  string
		layer int
		want  int
	}{
		{"an ordinary window: the floating level is enough", 0, floating},
		{"a window just under the floating level", 2, floating},
		{"a floating window", 3, 4},
		{"Nexon's client, above the menu bar", 26, 27},
		{"a layer below zero", -5, floating},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, levelAbove(tt.layer, floating))
		})
	}
}
