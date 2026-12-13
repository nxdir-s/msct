package entity

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPotionsUsedIsEmptyWithoutCounts(t *testing.T) {
	none := Entry{}
	assert.Empty(t, none.PotionsUsed())

	empty := Entry{Potions: map[string]int{}}
	assert.Empty(t, empty.PotionsUsed())
}

func TestPotionsUsedDropsACountOfZero(t *testing.T) {
	e := Entry{Potions: map[string]int{"Red Potion": 0, "Blue Potion": 3}}

	assert.Equal(t, []PotionCount{{Item: "Blue Potion", Count: 3}}, e.PotionsUsed())
}

func TestPotionsUsedIsInNameOrder(t *testing.T) {
	e := Entry{Potions: map[string]int{
		"White Potion":  2,
		"Blue Potion":   12,
		"Red Potion":    1204,
		"Orange Potion": 7,
	}}

	assert.Equal(t, []PotionCount{
		{Item: "Blue Potion", Count: 12},
		{Item: "Orange Potion", Count: 7},
		{Item: "Red Potion", Count: 1204},
		{Item: "White Potion", Count: 2},
	}, e.PotionsUsed())
}
