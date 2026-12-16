package winocr

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLineOfSortsByTheLeftEdge(t *testing.T) {
	words := []word{
		{left: 120.5, text: "Forest"},
		{left: 3, text: "Henesys"},
		{left: 60, text: "Hunting"},
	}

	assert.Equal(t, "Henesys Hunting Forest", lineOf(words))
	assert.Equal(t, "Forest", words[0].text, "the words given are not reordered")
}

func TestLineOfKeepsTheOrderOfTheSameEdge(t *testing.T) {
	assert.Equal(t, "a b c", lineOf([]word{{left: 5, text: "a"}, {left: 5, text: "b"}, {left: 5, text: "c"}}))
}

func TestLineOfLeavesOutEmptyWords(t *testing.T) {
	assert.Equal(t, "Ice Valley", lineOf([]word{{left: 9, text: " Valley "}, {left: 4, text: ""}, {left: 1, text: "Ice"}, {left: 2, text: "  "}}))
	assert.Empty(t, lineOf(nil))
	assert.Empty(t, lineOf([]word{{text: " "}}))
}
