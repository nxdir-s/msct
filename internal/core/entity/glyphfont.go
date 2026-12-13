package entity

import (
	"encoding/json"
	"sort"
)

// glyphFontAsset names the kind of file ParseGlyphFont reads, for the
// errors of a file that does not say its own name.
const glyphFontAsset string = "fonts_v2 glyph font"

// GlyphOutline is how a GlyphFont's characters are outlined.
type GlyphOutline uint8

const (
	// OutlineNone: the characters have no outline (the mesos digits).
	OutlineNone GlyphOutline = iota
	// OutlineCross: every pixel left of, right of, above or below a fill
	// pixel is outline (the potion counts).
	OutlineCross
)

// Glyph is one character of a GlyphFont.
type Glyph struct {
	// Rows holds the fill pixels: one row per row of the font, Width
	// values to a row, 1 where the character is drawn and 0 elsewhere.
	Rows [][]uint8
	// Width is how many pixels wide the bitmap is.
	Width int
	// Advance is how far right of this character's cell the next cell
	// starts, in design pixels.
	Advance int
}

// GlyphStyle is where a part's text sits in the part's box.
type GlyphStyle struct {
	// Origin is the first cell's top left corner, in design pixels from a
	// corner of the box that the part itself names.
	Origin [2]float64
}

// GlyphFont is a small bitmap font as the game draws it on its 1024 x 768
// design area (assets/fonts_v2/mesos.json, potion_count.json): a bitmap of
// fill pixels per character, every row of it drawn in its own colour, and
// an outline round the fill. A character's cell starts one pixel left of
// and one pixel above its fill. A reader draws the characters at the
// window's scale and compares them with the picture.
type GlyphFont struct {
	// Name is the font's name, as the asset gives it.
	Name string
	// Fill is the colour of each bitmap row as blue, green, red.
	Fill [][3]float32
	// Outline is the outline's colour as blue, green, red, and Rule which
	// pixels are outline.
	Outline [3]float32
	Rule    GlyphOutline
	// Glyphs holds the characters.
	Glyphs map[rune]Glyph
	// Styles holds where parts put their text, by the part's own names.
	Styles map[string]GlyphStyle
}

// Rows is how many pixel rows a character's bitmap has.
func (f *GlyphFont) Rows() int {
	return len(f.Fill)
}

// Height is how many pixel rows a character's cell has: the bitmap and an
// outline row above and below it.
func (f *GlyphFont) Height() int {
	return len(f.Fill) + 2
}

// Chars is every character of the font, in order.
func (f *GlyphFont) Chars() string {
	chars := make([]rune, 0, len(f.Glyphs))

	for ch := range f.Glyphs {
		chars = append(chars, ch)
	}

	sort.Slice(chars, func(i, j int) bool { return chars[i] < chars[j] })

	return string(chars)
}

// MaxAdvance is the largest Advance of the font's characters.
func (f *GlyphFont) MaxAdvance() int {
	most := 0

	for _, g := range f.Glyphs {
		most = max(most, g.Advance)
	}

	return most
}

// glyphFontFile mirrors the JSON of a glyph font asset.
type glyphFontFile struct {
	Name    string      `json:"name"`
	Fill    [][]float32 `json:"fill"`
	Outline struct {
		Rule  string    `json:"rule"`
		Color []float32 `json:"color"`
	} `json:"outline"`
	Glyphs map[string]struct {
		Rows []string `json:"rows"`
		Adv  int      `json:"adv"`
	} `json:"glyphs"`
	Styles map[string]struct {
		Origin []float64 `json:"origin"`
	} `json:"styles"`
}

// ParseGlyphFont reads the bytes of a glyph font asset
// (assets/fonts_v2/mesos.json or potion_count.json). It returns
// *ErrBadAsset when the file does not parse, has no name, no rows or no
// characters, names an outline rule this program does not draw, or holds a
// character whose bitmap does not have the font's rows: the readers index
// these bitmaps without checking again.
func ParseGlyphFont(data []byte) (*GlyphFont, error) {
	var file glyphFontFile

	if err := json.Unmarshal(data, &file); err != nil {
		return nil, &ErrBadAsset{Asset: glyphFontAsset, Reason: "not valid JSON", Err: err}
	}

	if len(file.Name) == 0 {
		return nil, &ErrBadAsset{Asset: glyphFontAsset, Reason: "no name"}
	}

	asset := "fonts_v2/" + file.Name + ".json"

	if len(file.Fill) == 0 {
		return nil, &ErrBadAsset{Asset: asset, Reason: "no fill rows"}
	}

	font := &GlyphFont{
		Name:   file.Name,
		Fill:   make([][3]float32, len(file.Fill)),
		Glyphs: make(map[rune]Glyph, len(file.Glyphs)),
		Styles: make(map[string]GlyphStyle, len(file.Styles)),
	}

	for y := range file.Fill {
		if len(file.Fill[y]) != 3 {
			return nil, &ErrBadAsset{Asset: asset, Reason: "a fill row must be blue, green, red"}
		}

		font.Fill[y] = [3]float32{file.Fill[y][0], file.Fill[y][1], file.Fill[y][2]}
	}

	switch file.Outline.Rule {
	case "none":
		font.Rule = OutlineNone
	case "cross":
		font.Rule = OutlineCross
	default:
		return nil, &ErrBadAsset{Asset: asset, Reason: "unknown outline rule '" + file.Outline.Rule + "'"}
	}

	if len(file.Outline.Color) != 3 {
		return nil, &ErrBadAsset{Asset: asset, Reason: "the outline colour must be blue, green, red"}
	}

	font.Outline = [3]float32{file.Outline.Color[0], file.Outline.Color[1], file.Outline.Color[2]}

	if len(file.Glyphs) == 0 {
		return nil, &ErrBadAsset{Asset: asset, Reason: "no glyphs"}
	}

	for name, g := range file.Glyphs {
		chars := []rune(name)
		if len(chars) != 1 {
			return nil, &ErrBadAsset{Asset: asset, Reason: "glyph '" + name + "' is not one character"}
		}

		if len(g.Rows) != len(font.Fill) || len(g.Rows[0]) == 0 || g.Adv <= 0 {
			return nil, &ErrBadAsset{Asset: asset, Reason: "glyph '" + name + "' has the wrong shape"}
		}

		glyph := Glyph{Rows: make([][]uint8, len(g.Rows)), Width: len(g.Rows[0]), Advance: g.Adv}

		for y := range g.Rows {
			if len(g.Rows[y]) != glyph.Width {
				return nil, &ErrBadAsset{Asset: asset, Reason: "glyph '" + name + "' has the wrong shape"}
			}

			glyph.Rows[y] = make([]uint8, glyph.Width)

			for x := range len(g.Rows[y]) {
				switch g.Rows[y][x] {
				case 'X':
					glyph.Rows[y][x] = 1
				case '.':
				default:
					return nil, &ErrBadAsset{Asset: asset, Reason: "glyph '" + name + "' holds something other than X and ."}
				}
			}
		}

		font.Glyphs[chars[0]] = glyph
	}

	for name, s := range file.Styles {
		if len(s.Origin) != 2 {
			return nil, &ErrBadAsset{Asset: asset, Reason: "style '" + name + "' needs an origin of two numbers"}
		}

		font.Styles[name] = GlyphStyle{Origin: [2]float64{s.Origin[0], s.Origin[1]}}
	}

	return font, nil
}
