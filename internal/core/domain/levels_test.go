package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nxdir-s/msct/internal/core/entity"
)

func TestLevelsForReading(t *testing.T) {
	levels := NewLevels(DefaultRules(), entity.DefaultLevels())

	// The real bar, "68,601 [71.68%]": level 30 needs 95,700.
	assert.Equal(t, []int{30}, levels.ForReading(68601, 71.68))
	assert.True(t, levels.Fits(68601, 71.68))

	// A misread of the same bar fits no level.
	assert.Empty(t, levels.ForReading(1, 71.68))
	assert.False(t, levels.Fits(1, 71.68))
	assert.Empty(t, levels.ForReading(8601, 71.68))
	assert.Empty(t, levels.ForReading(68601, 11.68))

	// A percentage of zero (or less) fits none: there is nothing to divide by.
	assert.Nil(t, levels.ForReading(5, 0))
	assert.Nil(t, levels.ForReading(5, -3))

	// Under 0.2% there is too little EXP to tell, so anything fits.
	assert.True(t, levels.Fits(5, 0))
	assert.True(t, levels.Fits(123456, 0.19))
	assert.False(t, levels.Fits(123456, 0.2))
}

func TestLevelsEveryLevelFitsItself(t *testing.T) {
	table := entity.DefaultLevels()
	levels := NewLevels(DefaultRules(), table)

	// Half way through each level, written as the game writes it (two
	// decimals, cut off), the level itself is among the candidates.
	for i := range table {
		exp := table[i].Need / 2
		pct := float64(exp*10000/table[i].Need) / 100

		assert.Contains(t, levels.ForReading(exp, pct), table[i].Number, "level %d", table[i].Number)
		assert.True(t, levels.Fits(exp, pct), "level %d", table[i].Number)
	}
}

func TestLevelsNeverPastTheLevelsOwnNeed(t *testing.T) {
	levels := NewLevels(DefaultRules(), []entity.Level{{Number: 1, Need: 1000}})

	// 1000 of 1000 would be the next level: the EXP must be under the need.
	assert.Equal(t, []int{1}, levels.ForReading(999, 99.9))
	assert.Empty(t, levels.ForReading(1000, 100))

	// No table: nothing fits, and nothing panics.
	empty := NewLevels(DefaultRules(), nil)
	assert.Empty(t, empty.ForReading(999, 99.9))
	assert.False(t, empty.Fits(999, 99.9))
}
