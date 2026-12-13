package entity

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const starTablePath string = "../../../assets/star_table.json"

func TestParseStarTableReadsTheShippedTable(t *testing.T) {
	data, err := os.ReadFile(starTablePath)
	require.NoError(t, err)

	table, err := ParseStarTable(data)
	require.NoError(t, err)

	stars, decoys := 0, 0
	names := map[string]bool{}
	ids := map[int]string{}

	for i := range table.Items {
		it := &table.Items[i]

		assert.False(t, names[it.Name], "%s twice", it.Name)
		names[it.Name] = true

		switch it.Kind {
		case StarThrowing:
			stars++

			assert.NotEmpty(t, it.Reference, "%s has no reference print", it.Name)
			assert.Empty(t, ids[it.ItemID], "item ID %d twice", it.ItemID)
			ids[it.ItemID] = it.Name
		case StarDecoy:
			decoys++

			assert.NotEmpty(t, it.Seen, it.Name)
			assert.Empty(t, it.Reference, it.Name)
			assert.Zero(t, it.ItemID, "%s: no decoy's item number is known for sure", it.Name)
		}
	}

	assert.Equal(t, 11, stars)
	assert.Equal(t, 11, decoys)

	want := map[int]string{
		2070000: "Subi Throwing Stars",
		2070001: "Wolbi Throwing Stars",
		2070002: "Mokbi Throwing Stars",
		2070003: "Kumbi Throwing Stars",
		2070004: "Tobi Throwing Stars",
		2070005: "Steely Throwing Knives",
		2070006: "Ilbi Throwing Stars",
		2070007: "Hwabi Throwing Stars",
		2070008: "Snowball",
		2070009: "Wooden Top",
		2070010: "Icicle",
	}
	assert.Equal(t, want, ids)

	// The four kinds measured on the owner's frames keep their seen prints.
	seen := []string{"Kumbi Throwing Stars", "Tobi Throwing Stars", "Mokbi Throwing Stars", "Wolbi Throwing Stars"}
	for i := range table.Items {
		for k := range seen {
			if table.Items[i].Name == seen[k] {
				assert.NotEmpty(t, table.Items[i].Seen, seen[k])
			}
		}
	}

	assert.Equal(t, StarThrowing, table.Items[0].Kind, "the stars come first")
}

// fingerprint is a row of n numbers as the table writes it.
func fingerprint(n int) string {
	return "[" + strings.TrimSuffix(strings.Repeat("0.5,", n), ",") + "]"
}

func TestParseStarTableRefusesABadAsset(t *testing.T) {
	good := fingerprint(PotionFingerprintLen)

	tests := []struct {
		name string
		data string
	}{
		{"not JSON", "{"},
		{"no star", `{"items": [{"name": "Meat", "kind": "decoy", "seen": [` + good + `]}]}`},
		{"no items", `{"items": []}`},
		{"no name", `{"items": [{"name": "", "kind": "star", "seen": [` + good + `]}]}`},
		{"unknown kind", `{"items": [{"name": "A", "kind": "arrow", "seen": [` + good + `]}]}`},
		{"no fingerprint", `{"items": [{"name": "A", "kind": "star", "seen": [], "seen_filtered": []}]}`},
		{"short fingerprint", `{"items": [{"name": "A", "kind": "star", "seen": [` + fingerprint(PotionFingerprintLen-1) + `]}]}`},
		{"short filtered fingerprint", `{"items": [{"name": "A", "kind": "star", "seen": [` + good + `], "seen_filtered": [[1]]}]}`},
		{"short reference", `{"items": [{"name": "A", "kind": "star", "reference": [` + fingerprint(PotionFingerprintLen+1) + `]}]}`},
		{"no fingerprint of any sort", `{"items": [{"name": "A", "kind": "star", "seen": [], "seen_filtered": [], "reference": []}]}`},
		{"negative item ID", `{"items": [{"name": "A", "item_id": -1, "kind": "star", "seen": [` + good + `]}]}`},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			table, err := ParseStarTable([]byte(tt.data))
			assert.Nil(t, table)

			var bad *ErrBadAsset
			require.ErrorAs(t, err, &bad)
			assert.Equal(t, "star_table.json", bad.Asset)
		})
	}
}

func TestParseStarTableTakesFilteredPrintsAlone(t *testing.T) {
	good := fingerprint(PotionFingerprintLen)

	table, err := ParseStarTable([]byte(`{"items": [{"name": "A", "item_id": 2070000, "kind": "star", "seen_filtered": [` + good + `]}]}`))
	require.NoError(t, err)
	require.Len(t, table.Items, 1)
	assert.Equal(t, 2070000, table.Items[0].ItemID)
	assert.Empty(t, table.Items[0].Seen)
	assert.Len(t, table.Items[0].SeenFiltered, 1)
}

func TestParseStarTableTakesReferencePrintsAlone(t *testing.T) {
	good := fingerprint(PotionFingerprintLen)

	table, err := ParseStarTable([]byte(`{"items": [{"name": "Subi Throwing Stars", "item_id": 2070000, "kind": "star", "seen": [], "seen_filtered": [], "reference": [` + good + `,` + good + `]}]}`))
	require.NoError(t, err)
	require.Len(t, table.Items, 1)
	assert.Equal(t, 2070000, table.Items[0].ItemID)
	assert.Empty(t, table.Items[0].Seen)
	assert.Len(t, table.Items[0].Reference, 2)
}
