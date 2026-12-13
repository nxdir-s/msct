package domain

// The rules Phase 6 of docs/plan.md added: the glyph run reader, the mesos
// box reader, the money windows and the mesos tracker. They are fields of
// Rules like the others; they live in this file only to keep rules.go
// readable.

// GlyphRules is the glyph run reader's thresholds. "Design pixels" are
// pixels of the game's 1024 x 768 design area.
type GlyphRules struct {
	// A pixel agrees with a drawn character when no channel is further off
	// than Tolerance; a difference counts for at most ErrorCap in the mean
	// error a fit is judged by.
	Tolerance float64
	ErrorCap  float64
	// A pixel of a drawn cell is "sure ink" when the character covers
	// SureInk of it; a drawing needs MinSure such pixels to be judged.
	SureInk float64
	MinSure int
	// A character fits when Agree of its sure-ink pixels agree. A cell
	// after the text in which some character reaches Weak holds something
	// that does not read: no answer.
	Agree float64
	Weak  float64
	// Margin is how many more pixels a character must explain than the
	// next one that also fits.
	Margin int
	// The quick way takes the FirstTries best characters of the cheap look
	// at design size and tries each at Grid design pixels either side of
	// where it was found; the slow way tries every character at WideGrid
	// either side of the spot expected. The Descents best of them are
	// moved to where they fit best.
	FirstTries int
	Grid       []float64
	WideGrid   []float64
	Descents   int
	// The cheap look takes a character's ink for flat, and so for no
	// match, when its variance under the character is below FlatVariance
	// per ink pixel.
	FlatVariance float64
	// A cell is moved in steps of DescentCoarse of the scale (at least
	// DescentCoarseMin pixels), then DescentFine (at least
	// DescentFineMin), then one sub-pixel position, each at most
	// DescentTries times, and only to a place better by DescentGain.
	DescentCoarse    float64
	DescentCoarseMin float64
	DescentFine      float64
	DescentFineMin   float64
	DescentTries     int
	DescentGain      float64

	// SubPixels is how many positions per pixel cells are drawn at ahead
	// of time, and Pad the spare pixels round a drawn cell.
	SubPixels int
	Pad       int
	// The bank of drawn cells starts again when it holds more than
	// BankCells cells or BankBytes bytes.
	BankCells int
	BankBytes int
	// With the game's filter on, a drawn cell's colours are sharpened: each
	// pixel's ink colour plus SharpAmount times its difference from the ink
	// colour around it, blurred by SharpSigma UI scales.
	SharpSigma  float64
	SharpAmount float64
	// WholeScale is how close a scale must be to a whole number to count
	// as one (drawn block for block).
	WholeScale float64
}

// MesosRules is the mesos box reader's thresholds. Lengths are design pixels
// unless said otherwise.
type MesosRules struct {
	// InnerHeight is the box's height inside its frame, and LineWidths the
	// frame's width from line to line: the inventory's box, the shop's.
	InnerHeight int
	LineWidths  []int
	// FrameMin is how much darker (grey levels, mean along it) a frame line
	// is than the rows beside it.
	FrameMin float64
	// MaxBoxes is how many frames one picture may hold; more are not looked
	// at. PeakTries is how many places are tried for them, per line width.
	MaxBoxes  int
	PeakTries int
	// A frame found pushes out what lies within PeakPad design pixels left
	// and right of it.
	PeakPad int

	// The gold coin left of the box: a pixel is gold when its hue is
	// CoinMinHue to CoinMaxHue and its saturation and value are at least
	// CoinMinSat and CoinMinVal. The coin lies CoinLeft to CoinRight from
	// the box's inside corner across and CoinTop to CoinBottom down. Gold
	// must fill CoinShare of that spot and at most CoinAround of the
	// CoinMargin round it.
	CoinMinHue uint8
	CoinMaxHue uint8
	CoinMinSat uint8
	CoinMinVal uint8
	CoinLeft   float64
	CoinRight  float64
	CoinTop    float64
	CoinBottom float64
	CoinMargin float64
	CoinShare  float64
	CoinAround float64

	// "How much of a pixel is ink" is how much darker it is than the
	// lightest pixel within BehindReach of it, as a share of that (at least
	// BehindFloor grey levels), at most InkCap.
	BehindReach float64
	BehindFloor float64
	InkCap      float64
	// The strip above the text holds only what lies behind it: its mean
	// plus NoiseSpread deviations (at most NoiseCap) is dropped from the
	// ink, and the rest stretched so the level PeakShare percent of the
	// text's pixels lie under (at least PeakFloor above the noise) is 1, at
	// most CleanCap. A strip of fewer than NoiseMinPixels says nothing.
	NoiseSpread    float64
	NoiseCap       float64
	NoiseMinPixels int
	PeakShare      float64
	PeakFloor      float64
	CleanCap       float64

	// A character's error is the share of its own ink that is missing or
	// has something extra beside it, with the picture's ink brought to the
	// drawing's mass by a factor of MassMin to MassMax. A drawing lighter
	// than InkMin (CommaInkMin for a comma) is not judged.
	MassMin     float64
	MassMax     float64
	InkMin      float64
	CommaInkMin float64
	// CommaRooms is how many design pixels a comma takes between two groups
	// of digits, on top of the digits' own pitch: the values to try, in
	// order. The font and the recorded scenes have 4; the owner's game (full
	// screen, UI scale 1.32, 2026-12-12) measured 3.
	CommaRooms []float64
	// Repeats is how many times a picture's pixels may be repeated across
	// and down for it to be read at its own size instead, the largest
	// first. Only a picture at least RepeatMin blocks wide and tall is
	// looked at for it, and its outermost RepeatEdge blocks are not asked
	// (a window's border, shadow and rounded corners are drawn over them).
	Repeats    []int
	RepeatMin  int
	RepeatEdge int
	// A character fits at an error of FitOK or less, a comma at FitComma;
	// the next best character must be FitGap worse. A cell that fits this
	// well where the grid puts it (FitFirst) is not moved.
	FitOK    float64
	FitFirst float64
	FitGap   float64
	FitComma float64
	// A part of the box is empty when its mean ink is below Empty and no
	// pixel of it is above Solid. A cell that still fits some digit better
	// than FitBlank holds a faded digit, not the number's end.
	Empty    float64
	Solid    float64
	FitBlank float64
	// A cell is moved Steps design pixels at a time to where its character
	// fits best (NearSteps for a cell the grid already placed), each step
	// at most StepTries times and only to a place better by StepGain.
	Steps     []float64
	NearSteps []float64
	StepTries int
	StepGain  float64
	// MaxDigits is the longest number read.
	MaxDigits int
	// The number never reaches TextLeft from the box's left edge (the
	// coin). The picture read is the box and Pad round it. The last digit's
	// cell is nominally LastRight from the right edge and LastTop from the
	// top; the Spots best places of the cheap look are tried, and one
	// within SameSpot of a place already tried is not tried again.
	TextLeft  float64
	Pad       float64
	LastRight float64
	LastTop   float64
	Spots     int
	SameSpot  float64

	// A box found before is still there when its coin is and each of its
	// four frame lines is FrameMin times StillShare darker than its inside,
	// or darker than StillDark.
	StillShare float64
	StillDark  float64
}

// MoneyRules is how an open shop, storage or trade window is told by its
// buttons.
type MoneyRules struct {
	// LookWidth is the widest the picture is looked at; a wider one is
	// shrunk to it.
	LookWidth int
	// A button's colour: hue Min to Max, saturation and value at least Sat
	// and Val. Orange is TAKE OUT, BUY ITEM, TRADE; green EXIT, LEAVE
	// STORE, CANCEL; blue ORGANIZE ITEM.
	Orange ButtonColour
	Green  ButtonColour
	Blue   ButtonColour
	// The colour is closed with a square Close pixels across.
	Close int
	// A button is at least MinHeight pixels tall, MinAspect to MaxAspect
	// times as wide, and filled to MinFill.
	MinHeight int
	MinAspect float64
	MaxAspect float64
	MinFill   float64
	// The next button down has the same left edge (within LeftTolerance of
	// the width) and width (within WidthTolerance) and starts at most
	// MaxGap of a button's height below.
	LeftTolerance  float64
	WidthTolerance float64
	MaxGap         float64
}

// ButtonColour is a range of colours in OpenCV's 8-bit HSV: hue 0 to 179,
// saturation and value 0 to 255.
type ButtonColour struct {
	MinHue uint8
	MaxHue uint8
	MinSat uint8
	MinVal uint8
}

// MesoRules is the mesos tracker's rules.
type MesoRules struct {
	// GapSeconds: not looked at for longer than this, a big rise is
	// believed to be mesos earned.
	GapSeconds float64
	// RollingSeconds is the stretch the recent rate covers.
	RollingSeconds float64
	// Two readings could both be right when they have as many digits and
	// differ by at most AgreeFloor, or AgreeShare of the earlier one.
	AgreeFloor float64
	AgreeShare float64
	// A change by more than JumpShare of the larger count, or by more than
	// JumpShareDigits when the number of digits changed, is a jump: a shop
	// visit or a corrected misread, not mesos picked up.
	JumpShare       float64
	JumpShareDigits float64
	// A change is big when it is more than BigFloor and more than BigShare
	// of the larger count.
	BigFloor float64
	BigShare float64
	// A new count needs Confirm readings in a row that agree, ConfirmBig
	// for a big change. The first count, a jump and a digit change need the
	// very same number ConfirmSame times, ConfirmTenfold when the count
	// went to TenfoldMin to TenfoldMax times the old one, or to TenthMin
	// to TenthMax of it (almost always a digit read too many, or lost).
	Confirm        int
	ConfirmBig     int
	ConfirmSame    int
	ConfirmTenfold int
	TenfoldMin     float64
	TenfoldMax     float64
	TenthMin       float64
	TenthMax       float64
	// The rate per hour is shown once RateSeconds are counted, the recent
	// one once RecentSeconds are.
	RateSeconds   float64
	RecentSeconds float64
	// The note that asks for the inventory comes StaleNoteSeconds after
	// tracking carried on with a stale count; right after a pause it comes
	// once the count is SaveNoteSeconds old. Why a change was left out is
	// said for IgnoredNoteSeconds.
	StaleNoteSeconds   float64
	SaveNoteSeconds    float64
	IgnoredNoteSeconds float64
	// MisreadsKept is how many counts later proven wrong are remembered.
	MisreadsKept int
}

// defaultGlyphRules is the glyph run reader's thresholds.
func defaultGlyphRules() GlyphRules {
	return GlyphRules{
		Tolerance: 40,
		ErrorCap:  120,
		SureInk:   0.97,
		MinSure:   12,
		Agree:     0.97,
		Weak:      0.45,
		Margin:    6,

		FirstTries:   3,
		Grid:         []float64{-1.0, -0.5, 0.0, 0.5, 1.0},
		WideGrid:     []float64{-1.5, -1.0, -0.5, 0.0, 0.5, 1.0, 1.5},
		Descents:     2,
		FlatVariance: 4.0,

		DescentCoarse:    0.35,
		DescentCoarseMin: 0.5,
		DescentFine:      0.15,
		DescentFineMin:   0.25,
		DescentTries:     6,
		DescentGain:      1e-3,

		SubPixels:   8,
		Pad:         2,
		BankCells:   30000,
		BankBytes:   96 << 20,
		SharpSigma:  0.55,
		SharpAmount: 1.1,
		WholeScale:  0.01,
	}
}

// defaultMesosRules is the mesos box reader's thresholds.
func defaultMesosRules() MesosRules {
	return MesosRules{
		InnerHeight: 14,
		LineWidths:  []int{inventoryLineWidth, shopLineWidth},
		FrameMin:    10,
		MaxBoxes:    4,
		PeakTries:   12,
		PeakPad:     8,

		CoinMinHue: 12,
		CoinMaxHue: 35,
		CoinMinSat: 70,
		CoinMinVal: 100,
		CoinLeft:   -15.5,
		CoinRight:  -5.0,
		CoinTop:    1.0,
		CoinBottom: 11.5,
		CoinMargin: 3,
		CoinShare:  0.30,
		CoinAround: 0.10,

		BehindReach: 2.5,
		BehindFloor: 25,
		InkCap:      1.5,

		NoiseSpread:    2.0,
		NoiseCap:       0.45,
		NoiseMinPixels: 8,
		PeakShare:      99.5,
		PeakFloor:      0.25,
		CleanCap:       1.2,

		MassMin:     0.7,
		MassMax:     1.6,
		InkMin:      8,
		CommaInkMin: 3,

		CommaRooms: []float64{4, 3},
		Repeats:    []int{3, 2},
		RepeatMin:  8,
		RepeatEdge: 8,

		FitOK:    0.45,
		FitFirst: 0.30,
		FitGap:   0.12,
		FitComma: 0.65,
		Empty:    0.06,
		Solid:    0.6,
		FitBlank: 0.8,

		Steps:     []float64{0.5, 0.25, 0.125},
		NearSteps: []float64{0.25, 0.125},
		StepTries: 8,
		StepGain:  1e-4,
		MaxDigits: 12,

		TextLeft:  14.0,
		Pad:       4,
		LastRight: 9.0,
		LastTop:   2.0,
		Spots:     3,
		SameSpot:  0.3,

		StillShare: 0.6,
		StillDark:  100,
	}
}

// defaultMoneyRules is the shop, storage and trade window finder's numbers.
func defaultMoneyRules() MoneyRules {
	return MoneyRules{
		LookWidth: 1600,
		Orange:    ButtonColour{MinHue: 6, MaxHue: 16, MinSat: 150, MinVal: 170},
		Green:     ButtonColour{MinHue: 28, MaxHue: 50, MinSat: 60, MinVal: 140},
		Blue:      ButtonColour{MinHue: 92, MaxHue: 110, MinSat: 100, MinVal: 140},
		Close:     3,

		MinHeight: 8,
		MinAspect: 2.5,
		MaxAspect: 7,
		MinFill:   0.6,

		LeftTolerance:  0.08,
		WidthTolerance: 0.1,
		MaxGap:         0.8,
	}
}

// defaultMesoRules is the mesos tracker's numbers.
func defaultMesoRules() MesoRules {
	return MesoRules{
		GapSeconds:     120,
		RollingSeconds: 300,

		AgreeFloor:      1000,
		AgreeShare:      0.02,
		JumpShare:       0.5,
		JumpShareDigits: 0.1,
		BigFloor:        10000,
		BigShare:        0.05,

		Confirm:        2,
		ConfirmBig:     3,
		ConfirmSame:    3,
		ConfirmTenfold: 8,
		TenfoldMin:     9,
		TenfoldMax:     11,
		TenthMin:       0.09,
		TenthMax:       0.11,

		RateSeconds:   30,
		RecentSeconds: 60,

		StaleNoteSeconds:   5,
		SaveNoteSeconds:    8,
		IgnoredNoteSeconds: 30,

		MisreadsKept: 50,
	}
}
