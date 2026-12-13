package entity

import (
	"encoding/json"
)

// badgeFontAsset is the file ParseBadgeFont reads, for its errors.
const badgeFontAsset string = "fonts_v2/badge.json"

// badgeFontDigits is every character a BadgeFont must have.
const badgeFontDigits string = "0123456789"

// BadgeFont is the digits of the status bar's "LV." badge
// (assets/fonts_v2/badge.json): white digits on orange tiles, one tile per
// digit, as the game draws them on its 1024 x 768 design area. The level
// badge reader draws each at the window's scale and compares it with the
// tile's pixels.
type BadgeFont struct {
	// TileWidth and TileHeight are the size of one digit's picture in
	// design pixels (11 x 15: the orange tile and two rows of shade under
	// it).
	TileWidth  int
	TileHeight int
	// Digits holds the picture of each digit, 0 to 9: TileHeight rows of
	// TileWidth values, 1 where the digit is white and 0 elsewhere.
	Digits [10][][]float32
}

// badgeFontFile mirrors the JSON of assets/fonts_v2/badge.json.
type badgeFontFile struct {
	Tile   []int `json:"tile"`
	Glyphs map[string]struct {
		Rows []string `json:"rows"`
	} `json:"glyphs"`
}

// ParseBadgeFont reads the bytes of assets/fonts_v2/badge.json. It returns
// *ErrBadAsset when the file does not parse, a digit is missing, or a
// picture does not have the tile's size: the badge reader indexes these
// pictures without checking again.
func ParseBadgeFont(data []byte) (*BadgeFont, error) {
	var file badgeFontFile

	if err := json.Unmarshal(data, &file); err != nil {
		return nil, &ErrBadAsset{Asset: badgeFontAsset, Reason: "not valid JSON", Err: err}
	}

	if len(file.Tile) != 2 || file.Tile[0] <= 0 || file.Tile[1] <= 0 {
		return nil, &ErrBadAsset{Asset: badgeFontAsset, Reason: "tile must be a width and a height"}
	}

	font := &BadgeFont{TileWidth: file.Tile[0], TileHeight: file.Tile[1]}

	for i, ch := range badgeFontDigits {
		g, ok := file.Glyphs[string(ch)]
		if !ok {
			return nil, &ErrBadAsset{Asset: badgeFontAsset, Reason: "no glyph '" + string(ch) + "'"}
		}

		if len(g.Rows) != font.TileHeight {
			return nil, &ErrBadAsset{Asset: badgeFontAsset, Reason: "glyph '" + string(ch) + "' has the wrong shape"}
		}

		rows := make([][]float32, len(g.Rows))

		for y := range g.Rows {
			if len(g.Rows[y]) != font.TileWidth {
				return nil, &ErrBadAsset{Asset: badgeFontAsset, Reason: "glyph '" + string(ch) + "' has the wrong shape"}
			}

			rows[y] = make([]float32, font.TileWidth)

			for x := range len(g.Rows[y]) {
				if g.Rows[y][x] == 'X' {
					rows[y][x] = 1
				}
			}
		}

		font.Digits[i] = rows
	}

	return font, nil
}
