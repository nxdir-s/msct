package domain

// PartyRules is how the party list's members are counted by the shape of
// their HP-bar frames, and, at the UI scales where that frame is too thin to
// draw, by the colour count. Lengths are in design pixels unless said
// otherwise; values are OpenCV's 8-bit V (the largest of a pixel's three
// channels).
type PartyRules struct {
	// HoldLooks is how many looks in a row without a list a party count is
	// kept for; MaxMembers the most a list holds.
	HoldLooks  int
	MaxMembers int

	// A frame pixel of the first pass is darker than Dark and the rim just
	// inside it lighter than Bright, both looser where a line is thinner
	// than two pixels: Dark is at least LooseShare of white over the scale,
	// Bright at most (1 - LooseShare / scale) of white times BrightShare.
	Dark        int
	Bright      int
	LooseShare  float64
	BrightShare float64
	// A dark-over-light run is at least RunShare of the rim's length
	// (RimLength) long and at most RunMaxBars bars wide; at most
	// MaxStarts spots are tried along one run, and at most MaxCandidates
	// per scale (more: unclear).
	RunShare      float64
	RimLength     float64
	RunMaxBars    float64
	MaxStarts     int
	MaxCandidates int

	// A bar is found when ShareOK of its trusted pixels agree with the
	// drawing and the picture follows its light and dark with a
	// correlation of CorrOK; a partial match of ShareLike is list-like.
	ShareOK   float64
	ShareLike float64
	CorrOK    float64

	// The panel's border: its inner line is EdgeDiff lighter than the
	// outer one, and EdgeInside lighter than the panel's inside or the
	// outer line differs from what lies beyond by EdgeBeyond, the
	// line-to-outside step changes by at most EdgeRough from pixel to
	// pixel (median), along EdgeShare of the bar's width. Under ThickScale
	// a line is smeared over two rows.
	EdgeDiff   float64
	EdgeInside float64
	EdgeBeyond float64
	EdgeRough  float64
	EdgeShare  float64
	ThickScale float64

	// The bar column lies LeftMax right of the panel's left line at most;
	// a list's box is BoxWidth wide; Pad is added round the last box
	// when it is looked at first.
	LeftMax  float64
	BoxWidth float64
	Pad      float64

	// At UI scales from WeakLow up to WeakHigh the frame is under about
	// 1.35 pixels thick: the shape reader says unclear rather than "no
	// list", and the colour count answers instead.
	WeakLow  float64
	WeakHigh float64
	// A bar cut by the picture's side counts as list-like when at least
	// CutMin of its top edge shows and the drawing explains CutShown of
	// its frame.
	CutShown float64
	CutMin   float64
	// A pure-black block CoverSpan across over the column is a cover.
	CoverSpan float64

	// The drawing: a pixel is trusted when Trust of it is frame or rim, and
	// agrees when no channel is further off than Tolerance. Margin design
	// pixels round the bar are drawn, Quarter sub-pixel positions per pixel
	// kept, PadPixels spare screen pixels round a drawing, at most Bank
	// drawings kept.
	Trust     float64
	Tolerance float64
	Margin    float64
	Quarter   int
	PadPixels int
	Bank      int

	// The colour count: a member's bar is a connected set of pixels with V
	// under ColourDark whose box is ColourWidth wide and ColourHeight tall,
	// in EXP digit heights; the bars of a column stand ColourSameX apart
	// across and are ColourSameW and ColourSameH alike in size, ColourPitch
	// apart down, each step within ColourStep of the first.
	ColourDark   uint8
	ColourWidth  [2]float64
	ColourHeight [2]float64
	ColourSameX  float64
	ColourSameW  float64
	ColourSameH  float64
	ColourPitch  [2]float64
	ColourStep   float64
}

// PotionRules is how the potion bar is found and its slots read.
type PotionRules struct {
	// The keyboard's bar: 4 columns, 3 rows, KeyboardX0 and KeyboardY0
	// from the window's bottom centre to the first slot's top left,
	// KeyboardPitchX and KeyboardPitchY apart, each KeyboardW by
	// KeyboardH (design pixels).
	KeyboardX0     float64
	KeyboardY0     float64
	KeyboardPitchX float64
	KeyboardPitchY float64
	KeyboardW      float64
	KeyboardH      float64
	// The controller's Cross-Style cluster: 8 cells in 6 columns
	// (ControllerCells: index, column, row step).
	ControllerX0     float64
	ControllerY0     float64
	ControllerPitchX float64
	ControllerStepY  float64
	ControllerW      float64
	ControllerH      float64
	ControllerCells  [][3]int

	// A keyboard row counts as there when its slots' edges stand out
	// RowMin grey levels, the bottom two rows together BarMin; the
	// cluster's best CellsMin cells ControllerBarMin on average and the
	// weakest of them CellMin. The last good spot is tried HintShift
	// pixels round; a fresh search ShiftNear round, ShiftFar above
	// ShiftFarScale. The finder looks within FindMargin of the bar, and
	// a grab is GrabMargin bigger.
	RowMin           float64
	BarMin           float64
	ControllerBarMin float64
	CellMin          float64
	CellsMin         int
	HintShift        int
	ShiftNear        int
	ShiftFar         int
	ShiftFarScale    float64
	FindMargin       float64
	GrabMargin       float64

	// A slot is called a skill only SkillMax close to one; a count under
	// 1000 is kept only from a slot whose icon is CountIconMax close to
	// its item.
	SkillMax     float64
	CountIconMax float64

	// The icon fingerprint: the slot is trimmed by Inset (left, top, right,
	// bottom shares) and shrunk to Size x Size; the key label above LabelY,
	// the digits below DigitY and left of DigitX are left out, coloured
	// pixels count from ColourY down; SatMin and ValMin make a pixel
	// coloured, HueBins and BandCols cut the colours and the shape; Shrink
	// keeps few coloured pixels small.
	Size     int
	Inset    [4]float64
	LabelY   float64
	ColourY  float64
	DigitY   float64
	DigitX   float64
	SatMin   float64
	ValMin   float64
	HueBins  int
	BandCols int
	Shrink   float64
	// A slot holds an item when BackShare of it and RingShare (the
	// controller: ControllerRingShare) of its edge ring are light slot
	// background; under EmptyInk beyond that it is empty.
	BackShare           float64
	RingShare           float64
	ControllerRingShare float64
	EmptyInk            float64
	// Distances weigh colour, the dark and grey shares, and shape; the
	// best item counts when it is AcceptMax close and the runner-up
	// MinRatio times farther (an item never recorded on a real slot:
	// UnseenMax and UnseenRatio).
	WeightColour float64
	WeightGrey   float64
	WeightShape  float64
	AcceptMax    float64
	MinRatio     float64
	UnseenMax    float64
	UnseenRatio  float64

	// The count: read within Spread design pixels of where the font puts
	// it, MaxDigits at most; the slot's right edge stands out RimMin grey
	// levels from what lies beyond it.
	Spread    float64
	MaxDigits int
	RimMin    float64
}

// PotionTrackerRules is how uses are counted from the potion bar's counts.
type PotionTrackerRules struct {
	// A drop bigger than MaxStep must be seen twice; a stack loses at
	// most DrinkRate a second, judged over at least RateMinSeconds and at
	// most RateMaxSeconds; no look for LookGapSeconds starts every stack
	// over.
	MaxStep        int
	DrinkRate      float64
	RateMinSeconds float64
	RateMaxSeconds float64
	LookGapSeconds float64
	// UnseenSeconds of counting without a look at the bar and the cost says
	// so.
	UnseenSeconds float64
}

func defaultPartyRules() PartyRules {
	return PartyRules{
		HoldLooks:  5,
		MaxMembers: 6,

		Dark:        80,
		Bright:      140,
		LooseShare:  0.55,
		BrightShare: 0.9,

		RunShare:      0.7,
		RimLength:     63,
		RunMaxBars:    3,
		MaxStarts:     24,
		MaxCandidates: 400,

		ShareOK:   0.95,
		ShareLike: 0.75,
		CorrOK:    0.85,

		EdgeDiff:   30,
		EdgeInside: 4,
		EdgeBeyond: 8,
		EdgeRough:  25,
		EdgeShare:  0.75,
		ThickScale: 2.0,

		LeftMax:  118,
		BoxWidth: 190,
		Pad:      20,

		WeakLow:   1.01,
		WeakHigh:  1.35,
		CutShown:  0.15,
		CutMin:    12,
		CoverSpan: 3.0,

		Trust:     0.97,
		Tolerance: 28,
		Margin:    2,
		Quarter:   8,
		PadPixels: 2,
		Bank:      4000,

		ColourDark:   70,
		ColourWidth:  [2]float64{7.5, 10.5},
		ColourHeight: [2]float64{1.3, 1.85},
		ColourSameX:  0.5,
		ColourSameW:  0.5,
		ColourSameH:  0.3,
		ColourPitch:  [2]float64{1.8, 3.0},
		ColourStep:   0.3,
	}
}

func defaultPotionRules() PotionRules {
	return PotionRules{
		KeyboardX0:     257.0,
		KeyboardY0:     -172.6,
		KeyboardPitchX: 34.93,
		KeyboardPitchY: 34.13,
		KeyboardW:      32.2,
		KeyboardH:      30.9,

		ControllerX0:     194.6,
		ControllerY0:     -117.2,
		ControllerPitchX: 34.4,
		ControllerStepY:  16.4,
		ControllerW:      31.8,
		ControllerH:      29.9,
		ControllerCells:  [][3]int{{0, 0, 0}, {1, 1, -1}, {2, 1, 1}, {3, 2, 0}, {4, 3, 0}, {5, 4, -1}, {6, 4, 1}, {7, 5, 0}},

		RowMin:           22,
		BarMin:           30,
		ControllerBarMin: 60,
		CellMin:          40,
		CellsMin:         6,
		HintShift:        1,
		ShiftNear:        2,
		ShiftFar:         3,
		ShiftFarScale:    2.5,
		FindMargin:       12,
		GrabMargin:       8,

		SkillMax:     0.20,
		CountIconMax: 0.40,

		Size:     40,
		Inset:    [4]float64{0.08, 0.04, 0.08, 0.16},
		LabelY:   0.48,
		ColourY:  0.40,
		DigitY:   0.62,
		DigitX:   0.86,
		SatMin:   0.35,
		ValMin:   0.28,
		HueBins:  12,
		BandCols: 8,
		Shrink:   0.04,

		BackShare:           0.12,
		RingShare:           0.35,
		ControllerRingShare: 0.25,
		EmptyInk:            0.03,

		WeightColour: 1.0,
		WeightGrey:   1.0,
		WeightShape:  0.5,
		AcceptMax:    0.60,
		MinRatio:     1.5,
		UnseenMax:    0.30,
		UnseenRatio:  3.0,

		Spread:    3.0,
		MaxDigits: 4,
		RimMin:    40,
	}
}

func defaultPotionTrackerRules() PotionTrackerRules {
	return PotionTrackerRules{
		MaxStep:        10,
		DrinkRate:      4,
		RateMinSeconds: 1,
		RateMaxSeconds: 60,
		LookGapSeconds: 60,
		UnseenSeconds:  60,
	}
}
