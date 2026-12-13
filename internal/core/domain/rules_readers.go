package domain

// The rules of the readers Phase 5 of docs/plan.md added: the shape finder,
// the level badge, the name row and the filter watch. They are fields of
// Rules like the others; they live in this file only to keep rules.go
// readable.

// ShapeRules is the shape finder's thresholds. Lengths are shares of the
// height of the opening bracket unless said otherwise; what it shares with
// the colour finder (the cells, the label's dot, the digit height) is read
// from ExpFinderRules.
type ShapeRules struct {
	// The local average a pixel is held against is taken over a square
	// BlurShare of the picture's width across, at least BlurMin and at most
	// BlurMax pixels, made odd.
	BlurShare float64
	BlurMin   int
	BlurMax   int
	// "How bright text is" is the level TopShare of the contrast picture's
	// pixels lie at or under; under MinTop nothing in the picture is text.
	TopShare float64
	MinTop   int
	// Text is at least TextShare of that level above its surroundings, the
	// paler brackets FaintShare (half of it when the picture is judged a
	// stretch at a time).
	TextShare  float64
	FaintShare float64
	// Tile is the width, in pixels, of a stretch of a very wide strip whose
	// text brightness is judged on its own. A strip WideWidth pixels wide
	// or more is also tried with the smallest blur.
	Tile      int
	WideWidth int

	// A bracket is a blob at least BracketMinHeight pixels tall and no
	// wider than BracketMaxWidth of its height, with a partner PairMin to
	// PairMax heights to its right, on its line (tops within LineTolerance)
	// and as tall (within PairHeightTolerance).
	BracketMinHeight    int
	BracketMaxWidth     float64
	PairMin             float64
	PairMax             float64
	LineTolerance       float64
	PairHeightTolerance float64
	// A bracket found in the softer mask within SameBracket pixels of one
	// already found is the same one.
	SameBracket int
	// Its stroke fills StrokeMin of its height in one half and at most
	// StrokeOther in the other, which says which way it faces.
	StrokeMin   float64
	StrokeOther float64
	// The feet: the brightness of the top and bottom FeetShare of the
	// stroke (at least FeetMinRows rows) is FeetRatio times that of its
	// middle, looked at Side pixels to either side of it, SideFiltered
	// with the game's filter on.
	FeetShare    float64
	FeetMinRows  int
	FeetRatio    float64
	Side         int
	SideFiltered int

	// Blobs within NearLine of the line, from NearLeft left of the opening
	// bracket, are looked at. Pieces no taller than PieceMaxHeight are
	// joined into one glyph when they overlap by MergeOverlap of the
	// narrower one (or by a pixel, when both are MergeTall tall) and the
	// whole is no taller than MergeMaxHeight and no wider than
	// MergeMaxWidth.
	NearLine       float64
	NearLeft       float64
	PieceMaxHeight float64
	MergeOverlap   float64
	MergeTall      float64
	MergeMaxHeight float64
	MergeMaxWidth  float64
	// Text on the line is at least TextMinHeight tall; a blob between the
	// brackets taller than TextMaxHeight is no digit. InsideMin is the
	// fewest blobs between the brackets.
	TextMinHeight float64
	TextMaxHeight float64
	InsideMin     int
	// The last blob before the closing bracket is the percent sign: it is
	// PercentMinWidth to PercentMaxWidth wide and its mask, squeezed to the
	// glyph's size, matches the font's "%" by PercentMatch (correlation).
	PercentMinWidth float64
	PercentMaxWidth float64
	PercentMatch    float64
	// Walking left from the opening bracket, the number ends at a gap wider
	// than NumberMaxGap, at a blob taller than TextMaxHeight or than
	// NumberMaxHeight times the percentage's digits, or at a sliver
	// narrower than SliverWidth of those digits.
	NumberMaxGap    float64
	NumberMaxHeight float64
	SliverWidth     float64
	// A line with a number has digits MinGlyph to MaxGlyph pixels tall.
	MinGlyph float64
	MaxGlyph float64
	// Of several lines found, those within LowestLine digit heights of the
	// lowest are the status bar; the leftmost of them is the EXP.
	LowestLine float64

	// MinBox is the size, in pixels, a box must exceed either way to be
	// searched.
	MinBox int
	// The expected spot at one UI scale reaches SpotLeft design pixels left
	// of where the first digit is drawn, SpotRight right of it, SpotUp above
	// and SpotDown below.
	SpotLeft  float64
	SpotRight float64
	SpotUp    float64
	SpotDown  float64
}

// BadgeRules is the level badge reader's thresholds. Lengths in "digit
// heights" are multiples of the EXP line's digit height; "design pixels" are
// pixels of the game's 1024 x 768 design area.
type BadgeRules struct {
	// MinGlyph is the smallest EXP digit height the badge is looked for at.
	MinGlyph float64
	// The badge is looked for in a box that starts AreaLeft digit heights
	// left of where the EXP number starts and ends AreaRight left of it,
	// from AreaUp above the line to AreaDown below it. The box must be
	// AreaMinHeight tall and AreaMinWidth wide.
	AreaLeft      float64
	AreaRight     float64
	AreaUp        float64
	AreaDown      float64
	AreaMinHeight float64
	AreaMinWidth  float64
	// A pixel is badge orange when its hue is OrangeMinHue to OrangeMaxHue
	// and its saturation and value are at least OrangeMinSat and
	// OrangeMinVal.
	OrangeMinHue uint8
	OrangeMaxHue uint8
	OrangeMinSat uint8
	OrangeMinVal uint8
	// The orange is closed with a square CloseShare digit heights across,
	// at least CloseMin pixels.
	CloseShare float64
	CloseMin   int
	// The badge's box is BoxMinHeight to BoxMaxHeight tall, BoxMinWidth to
	// BoxMaxWidth wide and at least BoxFill orange.
	BoxMinHeight float64
	BoxMaxHeight float64
	BoxMinWidth  float64
	BoxMaxWidth  float64
	BoxFill      float64
	// The row kept around the box reaches RowLeft digit heights left of it
	// (the label), RowRight right of it and RowPad above and below, at
	// least one pixel.
	RowLeft  float64
	RowRight float64
	RowPad   float64

	// A pixel of the label "LV" is white when its saturation is below
	// LabelMaxSat and its value at least LabelMinVal; the white is closed
	// with a square of LabelClose pixels. A letter is LetterMinHeight to
	// LetterMaxHeight tall and at most LetterMaxWidth wide, and they are
	// looked for up to LabelGap left of the box. The letters must span
	// LabelMinSpan digit heights.
	LabelMaxSat     uint8
	LabelMinVal     uint8
	LabelClose      int
	LetterMinHeight float64
	LetterMaxHeight float64
	LetterMaxWidth  float64
	LabelGap        float64
	LabelMinSpan    float64

	// TileStep is how far the next digit's tile starts, BoxHeight the
	// orange tile's height and TileRows the first row of the tile that is
	// compared, all in design pixels. A box fits a scale when its size is
	// within SizeTolerance pixels of what that many tiles make.
	TileStep      int
	BoxHeight     int
	TileTop       int
	SizeTolerance float64
	MaxTiles      int
	// With two tiles the first starts GapTwo design pixels right of the
	// letters, TileShift further left for each tile more, within GapTol.
	GapTwo    float64
	TileShift float64
	GapTol    float64
	// Side design pixels right of the badge (at least SideMin pixels) must
	// be plain panel: no row of it varying by more than SideFlat,
	// SideFlatFiltered with the game's filter on.
	Side             float64
	SideMin          int
	SideFlat         float64
	SideFlatFiltered float64
	// The tile's white is the LowPercentile and HighPercentile of its blue
	// channel, and must be MinRange brighter than its orange.
	LowPercentile  float64
	HighPercentile float64
	MinRange       float64
	// A digit is read when its mean squared error is at most MaxError and
	// the runner-up's is at least ErrorRatio times it and ErrorGap more.
	MaxError   float64
	ErrorRatio float64
	ErrorGap   float64
	// Where the tile may sit against the box found, in pixels: first Coarse
	// (CoarseWhole at a whole scale, which stops there), then Fine around
	// the best of them.
	Coarse      []float64
	CoarseWhole []float64
	Fine        []float64
	// WholeNear is how close a scale must be to a whole number to be drawn
	// block for block.
	WholeNear float64
	// With the game's filter on the drawn tile is sharpened: SharpAmount
	// times its difference from a copy blurred by SharpSigma UI scales.
	SharpSigma  float64
	SharpAmount float64
	// MaxLevel is the highest level a badge can show.
	MaxLevel int
}

// NameRules is how the name row under the class is pictured and compared.
// The picture is only ever held in memory and compared; the name is never
// read.
type NameRules struct {
	// MinGlyph is the smallest EXP digit height the row is looked for at.
	MinGlyph float64
	// The row lies from Left to Right digit heights left of where the EXP
	// number starts and from Top to Bottom below the line, and must be
	// MinWidth wide.
	//
	// Left is not 50.5: on the game's 1024 x 768 family of layouts the class
	// and the name start 381 design pixels (54.4 digit heights) left of the
	// number, as real status bars at 1x and 1.57x and the owner's game at 2x
	// show, so a box from 50.5 misses the first four or five letters of
	// every name there and a short name altogether. Only on the 1280 x 720
	// layout do they start at 50.5 (357 design pixels). 55.1875 is 386
	// design pixels: clear of the badge's right edge at 397 on the
	// 1024 x 768 layouts, and as many columns of the print further left
	// than a box from 50.5 as three of the parts the prints are compared by
	// (see Width and Chunk), so the parts of a row from 50.5 stay the parts
	// they are there.
	Left     float64
	Right    float64
	Top      float64
	Bottom   float64
	MinWidth float64
	// On the 1280 x 720 layout the level badge lies inside a row that wide,
	// and its white digits must not be taken for a part of the name. A
	// column of the row's left half with at least BadgeMin digit heights of
	// the badge's orange in it is the badge's: everything up to BadgePad
	// digit heights right of the last such column is left out of the print.
	// A negative BadgePad switches this off.
	BadgeMin float64
	BadgePad float64
	// A pixel of the name is white when its saturation is below MaxSat and
	// its value at least MinVal.
	MaxSat uint8
	MinVal uint8
	// The white is shrunk to Width x Height and multiplied by Gain; a row
	// with less than MinInk in all is not there. Width is 96 (a row from
	// 50.5) and 36 more for the wider row, so a letter stays as many columns
	// of the print as it is in a row from 50.5.
	Width  int
	Height int
	Gain   float64
	MinInk float64
	// Two prints are compared Chunk columns at a time, shifted by up to
	// MaxShift columns; a part with less than PartInk in it holds no text.
	// Parts must match by Same (correlation). MinParts matching parts are
	// needed to tell, and a part that does not match is let off when it
	// lies within CoverReach parts of a hidden one.
	Chunk      int
	MaxShift   int
	PartInk    float64
	Same       float64
	MinParts   int
	CoverReach int
}

// FilterRules is how the game's "Default Ratio (Filter Applied)" option is
// told.
type FilterRules struct {
	// The probe is the part of the status bar at ProbeX, ProbeY on the
	// design area, ProbeWidth x ProbeHeight design pixels.
	ProbeX      float64
	ProbeY      float64
	ProbeWidth  float64
	ProbeHeight float64
	// MinScale is the UI scale under which the interface is drawn 1:1 and
	// the filter changes nothing.
	MinScale float64
	// A probe is the bar when it matches the stored bar by MatchMin; it is
	// filtered when more than BrightSplit of its pixels are BrightLevel or
	// brighter.
	MatchMin    float64
	BrightLevel uint8
	BrightSplit float64
	// Votes agreeing probes in a row, no more than RunSeconds apart, set
	// the state. A probe is taken every EverySeconds.
	Votes        int
	EverySeconds float64
	RunSeconds   float64
	// A probe that would vote "on" votes "off" when the bar is drawn block
	// for block at a whole scale, which the filter (a sharpened enlargement)
	// never is. It is when at least BlockShare of the places where
	// neighbouring pixels differ lie on the block grid, across and down,
	// with at least BlockEdges such places each way. The scale counts as
	// whole by Rules.Digits.BlockNear and BlockMinScale, as for the EXP
	// digits.
	BlockShare float64
	BlockEdges int
}

// defaultShapeRules is the shape finder's thresholds.
func defaultShapeRules() ShapeRules {
	return ShapeRules{
		BlurShare:  0.0165,
		BlurMin:    31,
		BlurMax:    63,
		TopShare:   0.997,
		MinTop:     25,
		TextShare:  0.12,
		FaintShare: 0.07,
		Tile:       128,
		WideWidth:  2200,

		BracketMinHeight:    5,
		BracketMaxWidth:     0.6,
		PairMin:             3,
		PairMax:             9,
		LineTolerance:       0.3,
		PairHeightTolerance: 0.25,
		SameBracket:         2,
		StrokeMin:           0.7,
		StrokeOther:         0.5,
		FeetShare:           0.2,
		FeetMinRows:         2,
		FeetRatio:           1.12,
		Side:                2,
		SideFiltered:        1,

		NearLine:       0.8,
		NearLeft:       12,
		PieceMaxHeight: 1.3,
		MergeOverlap:   0.5,
		MergeTall:      0.6,
		MergeMaxHeight: 1.2,
		MergeMaxWidth:  1.4,
		TextMinHeight:  0.6,
		TextMaxHeight:  1.25,
		InsideMin:      3,

		PercentMinWidth: 0.9,
		PercentMaxWidth: 1.4,
		PercentMatch:    0.5,

		NumberMaxGap:    2.0,
		NumberMaxHeight: 1.15,
		SliverWidth:     0.2,
		MinGlyph:        5,
		MaxGlyph:        34,
		LowestLine:      0.5,

		MinBox:    8,
		SpotLeft:  70,
		SpotRight: 150,
		SpotUp:    6,
		SpotDown:  14,
	}
}

// defaultBadgeRules is the level badge reader's thresholds.
func defaultBadgeRules() BadgeRules {
	return BadgeRules{
		MinGlyph:      5,
		AreaLeft:      72,
		AreaRight:     38,
		AreaUp:        1.6,
		AreaDown:      3.6,
		AreaMinHeight: 3,
		AreaMinWidth:  6,

		OrangeMinHue: 4,
		OrangeMaxHue: 35,
		OrangeMinSat: 100,
		OrangeMinVal: 130,
		CloseShare:   0.5,
		CloseMin:     2,

		BoxMinHeight: 1.2,
		BoxMaxHeight: 2.7,
		BoxMinWidth:  0.6,
		BoxMaxWidth:  6,
		BoxFill:      0.3,
		RowLeft:      7,
		RowRight:     0.7,
		RowPad:       0.35,

		LabelMaxSat:     100,
		LabelMinVal:     170,
		LabelClose:      2,
		LetterMinHeight: 0.9,
		LetterMaxHeight: 2.2,
		LetterMaxWidth:  2.5,
		LabelGap:        0.25,
		LabelMinSpan:    2.0,

		TileStep:      12,
		BoxHeight:     13,
		TileTop:       2,
		SizeTolerance: 1.5,
		MaxTiles:      3,
		GapTwo:        15.0,
		TileShift:     6,
		GapTol:        2.0,

		Side:             3,
		SideMin:          2,
		SideFlat:         10,
		SideFlatFiltered: 45,

		LowPercentile:  10,
		HighPercentile: 99.5,
		MinRange:       120,
		MaxError:       0.006,
		ErrorRatio:     3.0,
		ErrorGap:       0.012,

		Coarse:      []float64{-1.0, -0.5, 0.0, 0.5, 1.0},
		CoarseWhole: []float64{-2.0, -1.0, 0.0, 1.0, 2.0},
		Fine:        []float64{-0.25, -0.125, 0.0, 0.125, 0.25},
		WholeNear:   0.01,

		SharpSigma:  0.55,
		SharpAmount: 1.1,
		MaxLevel:    250,
	}
}

// defaultNameRules is how the name row is pictured and compared.
func defaultNameRules() NameRules {
	return NameRules{
		MinGlyph: 5,
		Left:     55.1875,
		Right:    38,
		Top:      0.9,
		Bottom:   2.6,
		MinWidth: 4,
		BadgeMin: 0.3,
		BadgePad: 0.5,
		MaxSat:   90,
		MinVal:   170,

		Width:  132,
		Height: 12,
		Gain:   4,
		MinInk: 8.0,

		Chunk:      12,
		MaxShift:   2,
		PartInk:    1.0,
		Same:       0.75,
		MinParts:   3,
		CoverReach: 2,
	}
}

// defaultFilterRules is the filter watch's thresholds.
func defaultFilterRules() FilterRules {
	return FilterRules{
		ProbeX:      80,
		ProbeY:      722,
		ProbeWidth:  820,
		ProbeHeight: 46,
		MinScale:    1.05,

		MatchMin:    0.72,
		BrightLevel: 250,
		BrightSplit: 0.088,

		Votes:        3,
		EverySeconds: 2.0,
		RunSeconds:   30.0,

		BlockShare: 0.98,
		BlockEdges: 200,
	}
}
