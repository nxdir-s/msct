package entity

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	potionTablePath string = "../../../assets/potion_table.json"
	partyShapePath  string = "../../../assets/party_shapes.json"
)

func TestParsePotionTableReadsTheShippedTable(t *testing.T) {
	data, err := os.ReadFile(potionTablePath)
	require.NoError(t, err)

	table, err := ParsePotionTable(data)
	require.NoError(t, err)

	require.Len(t, table.Items, 97)

	kinds := map[PotionKind]int{}

	for i := range table.Items {
		it := &table.Items[i]
		kinds[it.Kind]++

		// The prices are not shipped (assets/NOTICE.md): every one is 0,
		// and stays 0 until the player types their own.
		assert.Zero(t, it.Price, it.Name)
		assert.Len(t, it.Fingerprint, PotionFingerprintLen, it.Name)
	}

	assert.Equal(t, map[PotionKind]int{PotionConsumable: 51, PotionSkill: 43, PotionOther: 3}, kinds)
	assert.Equal(t, "Warrior Potion", table.Items[0].Name)
	assert.Equal(t, map[string]string{"Roger's Apple": "Apple"}, table.Aliases)

	consumables := table.Consumables()
	assert.Len(t, consumables, 51)

	for i := range consumables {
		assert.Equal(t, PotionConsumable, consumables[i].Kind)
	}
}

func TestParsePotionTableRefusesABadTable(t *testing.T) {
	bad := map[string]string{
		"not JSON":               `{`,
		"no items":               `{"items": []}`,
		"an item without a name": `{"items": [{"kind": "consumable", "fingerprint": []}]}`,
		"an unknown kind":        `{"items": [{"name": "A", "kind": "drink"}]}`,
		"a short fingerprint":    `{"items": [{"name": "A", "kind": "consumable", "fingerprint": [0.5]}]}`,
	}

	for name, text := range bad {
		_, err := ParsePotionTable([]byte(text))

		var badAsset *ErrBadAsset

		assert.ErrorAs(t, err, &badAsset, name)
	}
}

func TestParsePartyShapeReadsTheBar(t *testing.T) {
	data, err := os.ReadFile(partyShapePath)
	require.NoError(t, err)

	shape, err := ParsePartyShape(data)
	require.NoError(t, err)

	assert.Equal(t, "party_bar", shape.Name)
	assert.InDelta(t, 17.0, shape.Pitch, 1e-9)
	assert.Equal(t, PartyPanel{Top: -5, Bottom: 14, Right: 72, FromLeftMin: 73, FromLeftMax: 118, Bullet: 7}, shape.Panel)
	assert.Len(t, shape.Dark, shape.Width*shape.Height)
	assert.Len(t, shape.Light, shape.Width*shape.Height)

	bad := []string{`{`, `{"name": "x", "bar": [1, 1], "frame": ["#"], "pitch": 1}`}

	for i := range bad {
		_, err := ParsePartyShape([]byte(bad[i]))

		var badAsset *ErrBadAsset

		assert.ErrorAs(t, err, &badAsset, bad[i])
	}
}
