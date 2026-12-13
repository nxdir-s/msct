package assets

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io/fs"
	"path"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEmbeddedFiles(t *testing.T) {
	want := []string{
		"NOTICE.md",
		"exp_font.json",
		"filter_bar.bar.png",
		"fonts/Manrope.ttf",
		"fonts/ManropeBold.ttf",
		"fonts/ManropeExtraBold.ttf",
		"fonts/ManropeSemiBold.ttf",
		"fonts/OFL.txt",
		"fonts_v2/badge.json",
		"fonts_v2/mesos.json",
		"fonts_v2/potion_count.json",
		"party_shapes.json",
		"potion_table.json",
		"star_table.json",
	}

	got := []string{}

	err := fs.WalkDir(FS, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return nil
		}

		got = append(got, name)

		data, err := FS.ReadFile(name)
		require.NoError(t, err)
		assert.NotEmpty(t, data, name)

		if path.Ext(name) == ".json" {
			assert.True(t, json.Valid(data), "%s must be valid JSON", name)
		}

		return nil
	})
	require.NoError(t, err)

	sort.Strings(got)
	assert.Equal(t, want, got)
}

func TestFilterBarPicture(t *testing.T) {
	data, err := FS.ReadFile("filter_bar.bar.png")
	require.NoError(t, err)

	img, err := png.Decode(bytes.NewReader(data))
	require.NoError(t, err)

	gray, ok := img.(*image.Gray)
	require.True(t, ok, "the filter bar must be an 8-bit grey picture")
	assert.Equal(t, image.Rect(0, 0, 820, 46), gray.Rect)
}

// TestPotionTableShipsNoPrices pins the decision recorded in NOTICE.md: the
// table's prices are not redistributed, so every price is zero and the user
// types in their own.
func TestPotionTableShipsNoPrices(t *testing.T) {
	data, err := FS.ReadFile("potion_table.json")
	require.NoError(t, err)

	var table struct {
		Items []struct {
			Name  string `json:"name"`
			Price int64  `json:"price"`
		} `json:"items"`
	}
	require.NoError(t, json.Unmarshal(data, &table))
	require.Len(t, table.Items, 97)

	for i := range table.Items {
		assert.Zero(t, table.Items[i].Price, table.Items[i].Name)
	}
}
