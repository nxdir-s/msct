package entity

import (
	"encoding/json"
	"strconv"
)

// expFontAsset is the file ParseExpFont reads, for its errors.
const expFontAsset string = "exp_font.json"

// ExpGlyph is one character of the EXP bar's font at design size: a small
// picture of coverage (0 nothing, 255 full) and where it sits in its cell.
type ExpGlyph struct {
	// W and H are the size of the picture in design pixels.
	W int
	H int
	// X0 is how far into its cell the picture starts, and Y0 where its
	// top row sits against the baseline row (-6 for a full-height glyph of
	// a 7-row font, 0 for the dot).
	X0 int
	Y0 int
	// Adv is the cell's width: where the next character's cell starts.
	Adv int
	// Rows holds the picture, H rows of W values.
	Rows [][]uint8
}

// ExpLabel is the picture of the label "EXP." that stands before the
// number, in grey levels, and where it sits against the first digit's cell.
type ExpLabel struct {
	// DX and DY are the label's top left corner against the top left
	// corner of the first digit's cell, in design pixels.
	DX int
	DY int
	W  int
	H  int
	// Rows holds the picture, H rows of W values (0 to 255).
	Rows [][]uint8
}

// ExpFont is the game's own EXP bar font (assets/exp_font.json), measured
// from 1x recordings. The game draws the bar text with it on a 1024 x 768
// design area and scales the picture bilinearly to the window, so the digit
// reader can draw any text exactly as it appears on screen.
type ExpFont struct {
	// DigitHeight is the height of a digit in design pixels (7).
	DigitHeight int
	// Glyphs holds the ten digits, the comma, the dot, the two brackets
	// and the percent sign.
	Glyphs map[rune]ExpGlyph
	// BracketBGR is the colour of the brackets as blue, green, red.
	BracketBGR [3]uint8
	// Label is the "EXP." before the number.
	Label ExpLabel
	// DesignWidth and DesignHeight are the design area (1024 x 768).
	DesignWidth  int
	DesignHeight int
	// OriginX and OriginY are where the first digit's cell starts on the
	// design area.
	OriginX float64
	OriginY float64
}

// expFontChars is every character an ExpFont must have.
const expFontChars string = "0123456789,.[]%"

// expFontFile mirrors the JSON of assets/exp_font.json.
type expFontFile struct {
	DigitHeight int `json:"digit_height"`
	Glyphs      map[string]struct {
		W    int       `json:"w"`
		H    int       `json:"h"`
		Y0   int       `json:"y0"`
		X0   int       `json:"x0"`
		Adv  int       `json:"adv"`
		Rows [][]uint8 `json:"rows"`
	} `json:"glyphs"`
	BracketBGR []uint8 `json:"bracket_bgr"`
	Label      struct {
		DX   int       `json:"dx"`
		DY   int       `json:"dy"`
		W    int       `json:"w"`
		H    int       `json:"h"`
		Rows [][]uint8 `json:"rows"`
	} `json:"label"`
	Scale struct {
		Design []int `json:"design"`
		Origin struct {
			X float64 `json:"x"`
			Y float64 `json:"y"`
		} `json:"origin"`
	} `json:"scale"`
}

// ParseExpFont reads the bytes of assets/exp_font.json. It returns
// *ErrBadAsset when the file does not parse, a character is missing, or a
// picture does not have the size it says: the digit reader indexes these
// pictures without checking again.
func ParseExpFont(data []byte) (*ExpFont, error) {
	var file expFontFile

	if err := json.Unmarshal(data, &file); err != nil {
		return nil, &ErrBadAsset{Asset: expFontAsset, Reason: "not valid JSON", Err: err}
	}

	if file.DigitHeight <= 0 {
		return nil, &ErrBadAsset{Asset: expFontAsset, Reason: "digit_height must be positive"}
	}

	font := &ExpFont{DigitHeight: file.DigitHeight, Glyphs: make(map[rune]ExpGlyph, len(expFontChars))}

	for _, ch := range expFontChars {
		g, ok := file.Glyphs[string(ch)]
		if !ok {
			return nil, &ErrBadAsset{Asset: expFontAsset, Reason: "no glyph '" + string(ch) + "'"}
		}

		if !rowsFit(g.Rows, g.W, g.H) || g.Adv <= 0 || g.X0 < 0 {
			return nil, &ErrBadAsset{Asset: expFontAsset, Reason: "glyph '" + string(ch) + "' has the wrong shape"}
		}

		// The glyph must lie inside the font's rows.
		top := g.Y0 + file.DigitHeight - 1
		if top < 0 || top+g.H > file.DigitHeight {
			return nil, &ErrBadAsset{Asset: expFontAsset, Reason: "glyph '" + string(ch) + "' does not fit " + strconv.Itoa(file.DigitHeight) + " rows"}
		}

		font.Glyphs[ch] = ExpGlyph{W: g.W, H: g.H, X0: g.X0, Y0: g.Y0, Adv: g.Adv, Rows: g.Rows}
	}

	if len(file.BracketBGR) != 3 {
		return nil, &ErrBadAsset{Asset: expFontAsset, Reason: "bracket_bgr must have three values"}
	}

	copy(font.BracketBGR[:], file.BracketBGR)

	if !rowsFit(file.Label.Rows, file.Label.W, file.Label.H) {
		return nil, &ErrBadAsset{Asset: expFontAsset, Reason: "label has the wrong shape"}
	}

	font.Label = ExpLabel{DX: file.Label.DX, DY: file.Label.DY, W: file.Label.W, H: file.Label.H, Rows: file.Label.Rows}

	if len(file.Scale.Design) != 2 || file.Scale.Design[0] <= 0 || file.Scale.Design[1] <= 0 {
		return nil, &ErrBadAsset{Asset: expFontAsset, Reason: "scale.design must be a width and a height"}
	}

	font.DesignWidth, font.DesignHeight = file.Scale.Design[0], file.Scale.Design[1]
	font.OriginX, font.OriginY = file.Scale.Origin.X, file.Scale.Origin.Y

	return font, nil
}

// rowsFit is true when rows is a picture of h rows of w values, not empty.
func rowsFit(rows [][]uint8, w, h int) bool {
	if w <= 0 || h <= 0 || len(rows) != h {
		return false
	}

	for i := range rows {
		if len(rows[i]) != w {
			return false
		}
	}

	return true
}
