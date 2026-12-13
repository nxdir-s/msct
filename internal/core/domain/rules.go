package domain

import "github.com/nxdir-s/msct/internal/core/valobj"

// Rules holds every tunable of the domain: each threshold a reader or a
// tracker decides by is a field here, with the value production runs with in
// DefaultRules. Every domain constructor takes its Rules first. Phase 2 of
// docs/plan.md filled in the EXP reader's, Phase 3 the tracker's, the
// session's, the game window's and the screen's; later phases add theirs.
// What the user may choose (entity.Settings) is bounded by entity's own
// constants, which the overlay shares.
type Rules struct {
	Layout  LayoutRules
	Finder  ExpFinderRules
	Digits  ExpDigitsRules
	Levels  LevelRules
	Tracker TrackerRules
	Session SessionRules
	Window  WindowRules
	Screen  ScreenRules
	Shape   ShapeRules
	Badge   BadgeRules
	Name    NameRules
	Filter  FilterRules
	Glyph   GlyphRules
	Mesos   MesosRules
	Money   MoneyRules
	Meso    MesoRules
	Text    TextRules
	Maps    MapsRules
	Map     MapNameRules
	Job     JobRules
	Journal JournalRules
	Party   PartyRules
	Potion  PotionRules
	Potions PotionTrackerRules
	// Stars reads the inventory's Use tab and StarTrack counts the
	// throwing stars used (Phase 14).
	Stars     StarRules
	StarTrack StarTrackerRules
}

// GlyphHeightAt is one measurement of the EXP digit height: digits Height
// frame pixels tall in a window WindowHeight pixels tall.
type GlyphHeightAt struct {
	WindowHeight float64
	Height       float64
}

// LayoutRules is where the game's interface sits in its window and how big
// it is drawn.
type LayoutRules struct {
	// DesignWidth and DesignHeight are the area the game lays its
	// interface out on, before scaling it to the window.
	DesignWidth  float64
	DesignHeight float64
	// IdealDoubleHeight is the window height from which UI Size "Ideal"
	// draws the interface at 2x.
	IdealDoubleHeight int
	// MaxStep is the largest whole step tried for "Ideal".
	MaxStep int
	// SameScale is how close two scales must be, as a share, to count as
	// one.
	SameScale float64
	// DefaultGlyphHeights is the EXP digit height measured with UI Size
	// "Default" at a few window heights, ascending; in between it is taken
	// as a straight line.
	DefaultGlyphHeights []GlyphHeightAt
	// GlyphHeightPerStep is the digit height of one whole step.
	GlyphHeightPerStep float64
	// GlyphHeightNear is how close a measured digit height must be to a
	// mode's expected one to fit that mode.
	GlyphHeightNear float64
	// SearchStrip is the share of the window, from the bottom, that is
	// searched for the EXP text.
	SearchStrip float64

	// HUDRight and HUDTop are the right and the top edge of the game's
	// interface along the window's bottom (the status bar and the quick
	// slots), in design pixels from the window's bottom centre: right of
	// it, and above it, the overlay may dock without hiding it. They are in
	// PotionRules' convention and cover both of its layouts: the keyboard's
	// quick slots end at KeyboardX0 + 3 KeyboardPitchX + KeyboardW = +394
	// and the controller's cluster at ControllerX0 + 5 ControllerPitchX +
	// ControllerW = +398.4; the keyboard's top row starts KeyboardY0 =
	// 172.6 above the bottom, higher than the controller's (133.6) and the
	// status bar. msct's own (Desktop.Dock).
	HUDRight float64
	HUDTop   float64
	// StripMin is the narrowest strip right of the interface, in points,
	// the card docks in. Below it the card docks above the interface, at
	// valobj.Dock.Lift: a window 800 points wide has no strip at all.
	StripMin float64
	// MeasuredSlack is how far, in points, the client area may be from
	// the height the UI scale was measured at for that scale to still
	// hold: a thinned picture may lose a row to its blocks. The game's
	// heights lie at least 48 points apart.
	MeasuredSlack float64
}

// ExpFinderRules is the colour finder's thresholds. Hue, saturation and
// value are OpenCV's 8-bit ones: hue 0 to 179, the others 0 to 255. Lengths
// are shares of the height of the opening bracket unless said otherwise.
type ExpFinderRules struct {
	// A pixel is bracket green when its saturation and value are at least
	// GreenMinSat and GreenMinVal and its hue is GreenMinHue to
	// GreenMaxHue.
	GreenMinSat uint8
	GreenMinVal uint8
	GreenMinHue uint8
	GreenMaxHue uint8
	// A pixel is digit white when its saturation is below WhiteMaxSat and
	// its value at least WhiteMinVal.
	WhiteMaxSat uint8
	WhiteMinVal uint8

	// A green blob is a bracket when it is at least BracketMinHeight
	// pixels tall and no wider than BracketMaxWidth of its height.
	BracketMinHeight int
	BracketMaxWidth  float64
	// From BracketSureWidth pixels wide a bracket shows which way it
	// faces, and one facing the wrong way is dropped.
	BracketSureWidth int

	// The closing bracket starts no further than PairMaxDistance from the
	// opening one, sits on its line (centres within LineTolerance) and is
	// as tall (within PairHeightTolerance).
	PairMaxDistance     float64
	LineTolerance       float64
	PairHeightTolerance float64

	// White text on the line is at least TextMinHeight tall; a blob taller
	// than TextMaxHeight is not a digit.
	TextMinHeight float64
	TextMaxHeight float64
	// InsideMin is the fewest white blobs between the brackets.
	InsideMin int
	// Walking left from the opening bracket, the number ends at a gap wider
	// than NumberMaxGap or at a blob taller than NumberMaxHeight times the
	// percentage's digits (the label).
	NumberMaxGap    float64
	NumberMaxHeight float64
	// The digit height is the median height of the blobs no wider than
	// NarrowBlob of their own height.
	NarrowBlob float64

	// CellPitch is the distance from one digit to the next, as a share of
	// the digit height; a blob that wide or wider is split evenly, with
	// CellSlack of the digit height added before rounding.
	CellPitch float64
	CellSlack float64
	// A blob wider than WideMinWidth of its own height and narrower than
	// WideMaxWidth of the digit height is the percent sign.
	WideMinWidth float64
	WideMaxWidth float64

	// The dot of the label "EXP." lies within DotMaxDistance left of the
	// opening bracket, is no larger than DotMaxSize either way, and its
	// bottom is within Baseline of the bracket's.
	DotMaxDistance float64
	DotMaxSize     float64
	Baseline       float64
	// A letter of the label is LetterMinHeight to LetterMaxHeight tall.
	LetterMinHeight float64
	LetterMaxHeight float64
	// The dot sits under the right side of the P: it starts no further
	// left than DotUnderFrom of the letter's width, and no higher than
	// DotLow of its height.
	DotUnderFrom float64
	DotLow       float64
	// Two letters come before the dot: one blob at least LettersWide wide,
	// or another letter ending within LetterGap of the P.
	LettersWide float64
	LetterGap   float64
	// On a bar without a number, the number would start LabelLead digit
	// heights right of the dot.
	LabelLead float64

	// Of several lines found, those within LowestLine digit heights of the
	// lowest are the status bar; the rightmost of them is the EXP.
	LowestLine float64
}

// ExpDigitsRules is the digit reader's thresholds.
type ExpDigitsRules struct {
	// ScaleStep is the ratio between two scales that are tried: the fit
	// moves on this grid, so drawn digits can be reused between looks.
	ScaleStep float64
	// MinScore is the correlation each digit needs with the digit it was
	// read as, and MinLead how far ahead of the runner-up it must be.
	MinScore float64
	MinLead  float64
	// MinLine is the correlation the whole drawn line needs with the
	// picture.
	MinLine float64
	// MinLabel is the correlation the label "EXP." needs (it tells when a
	// first digit was lost), and MinOpen that of the opening bracket on a
	// bar that shows only the percentage.
	MinLabel float64
	MinOpen  float64
	// MaxExpDigits is the longest number read; the percentage has
	// MinPctDigits to MaxPctDigits digits.
	MaxExpDigits int
	MinPctDigits int
	MaxPctDigits int
	// Blurs is the extra smoothing, in frame pixels, to draw the font
	// with: tried in order until one reads.
	Blurs []float64
	// MaxBanks is how many sets of drawn digits are kept before the lot
	// is dropped.
	MaxBanks int

	// PercentSignReach: a cell closer to the line's right edge than this
	// many digit heights is the percent sign, not a digit.
	PercentSignReach float64
	// GlyphHeightAtOne is the layout's digit height at scale 1 (a little
	// over the font's 7 rows, for the smoothing), from which a bar that
	// shows only the percentage gets its first scale.
	GlyphHeightAtOne float64
	// NumberSpan and NumberStride say which scale steps around the first
	// guess are tried on a bar with a number; PercentSpan and
	// PercentStride on one without.
	NumberSpan    int
	NumberStride  int
	PercentSpan   int
	PercentStride int
	// FirstShift and FinestShift are the steps, in frame pixels, by which
	// the fit moves the line; MinGain is what a move must add to the score
	// to be kept.
	FirstShift  float64
	FinestShift float64
	MinGain     float64
	// BlockNear is how close, as a share, the fitted scale must be to a
	// whole number for the line to be drawn block for block as well, and
	// BlockMinScale the smallest whole scale that is. This drawing is
	// msct's own (see ExpDigits); it is judged by the thresholds above.
	BlockNear     float64
	BlockMinScale int
}

// LevelRules is how a reading is matched to the EXP table.
type LevelRules struct {
	// Tolerance is how far, as a share, the requirement worked out from a
	// reading may be from a level's, before the rounding of the percentage
	// is allowed for.
	Tolerance float64
	// PercentStep is the smallest step of the percentage shown (two
	// decimals): it adds PercentStep / percent to the tolerance.
	PercentStep float64
	// MinPercent is the percentage under which a reading holds too little
	// EXP to tell a level, so it is not held against the table.
	MinPercent float64
	// Match is how close, as a share, an EXP requirement must be to a
	// level's to be that level's.
	Match float64
}

// TrackerRules is how the EXP tracker turns readings into gains. Shares are
// of the level's EXP requirement unless said otherwise; "reads" are readings
// fed to the tracker.
type TrackerRules struct {
	// A reading tells something about the requirement from LearnMinPercent
	// up. Its estimate, EXP / percent, is trusted to within ReqTolerance
	// plus PercentStep / percent, because the percentage is shown with two
	// decimals.
	LearnMinPercent float64
	ReqTolerance    float64
	PercentStep     float64
	// ConfidentWeight is what a reading that matched the game's font
	// counts for when the requirement is learned, PlainWeight any other.
	// At most MaxSeen different readings are kept per level.
	ConfidentWeight int
	PlainWeight     int
	MaxSeen         int
	// MinWeight is the support a requirement needs before it is believed.
	// Two estimates within SameReq of each other are one value. A value
	// is locked in when it has RivalRatio times the support of its best
	// rival.
	MinWeight  int
	SameReq    float64
	RivalRatio float64
	// CurrentTolerance gathers the estimates that back the requirement in
	// use. Another value replaces it only with more than SwitchRatio times
	// that support plus SwitchExtra.
	CurrentTolerance float64
	SwitchRatio      float64
	SwitchExtra      float64
	// After a level-up the new requirement is NextLevelMin to NextLevelMax
	// times the old one.
	NextLevelMin float64
	NextLevelMax float64
	// TableMinPercent is the percentage from which a clean reading may
	// name its level in the EXP table; TableReads clean readings in a row
	// naming the same single level lock its requirement in.
	TableMinPercent float64
	TableReads      int
	// A reading fits the requirement when EXP / requirement, in percent,
	// is within ConsistBase + ConsistPerPercent * percent of the
	// percentage shown.
	ConsistBase       float64
	ConsistPerPercent float64
	// MisfitsToRelearn readings in a row that fit no more make a
	// requirement taken from the table be worked out again.
	MisfitsToRelearn int

	// A drop of DeathMin to BigChange is a death (dying costs up to about
	// a tenth of the level), once ConfirmReads readings within Near of
	// each other show it.
	DeathMin     float64
	BigChange    float64
	Near         float64
	ConfirmReads int
	// RecentReads is how many reads back a number still counts as "a
	// moment ago", and RecentKept how many trusted readings are kept to
	// ask that of.
	RecentReads int
	RecentKept  int
	// DropReads is how often a drop bigger than BigChange must show up
	// before the tracker carries on from it, without counting it.
	DropReads int

	// A reading is a level-up candidate when the percentage fell by more
	// than LevelUpPercentDrop points and the EXP went down. With the next
	// level's requirement known from the table LevelUpReadsKnown readings
	// in a row confirm it, otherwise LevelUpReadsUnknown.
	LevelUpPercentDrop  float64
	LevelUpReadsKnown   int
	LevelUpReadsUnknown int
	// On a bar that shows only its percentage a fall of more than
	// LevelUpPercentDrop points is a wrap: a level-up, or a misread. The
	// next level read from the badge PercentLevelUpReads times in a row
	// makes it a level-up. After WrapWaitReads readings (about a minute)
	// that nothing explained, the level is unknown again.
	PercentLevelUpReads int
	WrapWaitReads       int

	// RollingSeconds is the window of the "last 5 min" rate, which needs
	// gains RollingMinSeconds apart; the session rate needs
	// RateMinSeconds of counted time.
	RollingSeconds    float64
	RollingMinSeconds float64
	RateMinSeconds    float64
}

// SessionRules is when a session pauses by itself and what it says.
type SessionRules struct {
	// GapSeconds without an EXP gain pause the session; the clock goes back
	// to the last gain.
	GapSeconds float64
	// AlertRejections readings in a row that the tracker turned down make
	// the status say so; after LookAgainRejections the EXP bar is searched
	// for again.
	AlertRejections     int
	LookAgainRejections int
	// LevelUpNoteSeconds and DiedNoteSeconds are how long the status line
	// speaks of a level-up and of a death. LevelHintSeconds after the bar
	// was found the status stops saying the level is being worked out and
	// says it shows after the next gain.
	LevelUpNoteSeconds float64
	DiedNoteSeconds    float64
	LevelHintSeconds   float64
	// MaxToLevelHours is the longest time to the next level worth showing.
	MaxToLevelHours float64
	// LevelFailsForFallback badge reads in a row that gave no level open the
	// field to type it in.
	LevelFailsForFallback int
	// CharacterLooks pictures of the name row in a row that differ from the
	// one kept make it another character. For StaleLevelSeconds after that a
	// reading that still carries the old level is not believed, and for
	// OtherCharacterNoteSeconds the status line says the session started
	// over.
	CharacterLooks            int
	StaleLevelSeconds         float64
	OtherCharacterNoteSeconds float64
	// With the minimap's name out of sight for MapHiddenSeconds the status
	// line says so and the log holds back; after MapBlindSeconds the session
	// pauses, because the map may have changed unnoticed. When the name is
	// back the status line says so for MapBackNoteSeconds. What switching No
	// Reset did is said for NoResetNoteSeconds.
	MapHiddenSeconds   float64
	MapBlindSeconds    float64
	MapBackNoteSeconds float64
	NoResetNoteSeconds float64
}

// Resolution is a size of the game's picture, in points.
type Resolution struct {
	Width  float64
	Height float64
}

// WindowRules is how the game's window is found and what of its picture is
// the game (the client area is cut out, because the readers take the UI
// scale from its height).
type WindowRules struct {
	// Match is the rule that tells the game's window from the others
	// until Pick replaces it.
	Match valobj.WindowMatch
	// Resolutions are the client sizes the game offers. A window as wide
	// as one of them (within SizeSlack points) and up to MaxTitleBar
	// points taller has a title bar on top; anything else is taken to be
	// all game.
	Resolutions []Resolution
	MaxTitleBar float64
	SizeSlack   float64
	// InsetTop, when zero or more, is the number of pixel rows to cut off
	// the top of every capture instead of measuring it (for replayed
	// captures whose window size is not known). Negative: measure.
	InsetTop int
	// BandMin is the fewest pure black rows at the bottom of a capture
	// that holds no known resolution for them to be the band of a
	// full-screen game on a taller display, cut off with the band above
	// (ClientArea.Bands). Zero: never cut.
	BandMin int
	// BlankGrid is how many points per side are probed to tell a capture
	// with nothing in it (every probed pixel fully transparent).
	BlankGrid int
	// Repeats is how many times the pixels of a capture may be repeated
	// across and down (a display with several pixels per point), the
	// largest first. Only a picture at least RepeatMin blocks wide and
	// tall is looked at for it, and its outermost RepeatEdge blocks are
	// not asked, because a window's border, the shadow of its title bar
	// and its rounded corners are drawn over them (ClientArea.Repeat).
	Repeats    []int
	RepeatMin  int
	RepeatEdge int
	// RepeatLooks captures in a row must look repeated before a capture of
	// a size that was seen not to be is read thinned (Screen.Look).
	RepeatLooks int
}

// ScreenRules is where one look searches for the EXP line and what it
// remembers between looks. Lengths are in EXP digit heights.
type ScreenRules struct {
	// MissesToSearch looks in a row that do not read the line at the
	// remembered spot make the look search for it again.
	MissesToSearch int
	// WholeSearchSeconds is the least time between two searches of the
	// whole frame, which only run when the bottom strip has no line.
	WholeSearchSeconds float64
	// The remembered spot is the line's box with BoxLead to its left
	// (BoxLeadPercentOnly on a bar without a number, so the label stays
	// in it), BoxTail to its right and BoxHalfHeight above and below its
	// centre.
	BoxLead            float64
	BoxLeadPercentOnly float64
	BoxTail            float64
	BoxHalfHeight      float64
	// The picture for "View capture" is the line's box with ViewLead to
	// its left, ViewTail to its right and ViewHalfHeight above and below.
	ViewLead       float64
	ViewTail       float64
	ViewHalfHeight float64
	// ScaleTolerance is how far, as a share, the scale the EXP digits were
	// read at may be from the nearest UI scale the frame's height allows.
	// The digit reader's scales lie ExpDigitsRules.ScaleStep apart, so it
	// must be more than half a step plus what the fit wanders.
	ScaleTolerance float64
	// PartPauseSeconds is how long a reader part rests after it panicked.
	PartPauseSeconds float64
	// WholeViewWidth is the width, in pixels, the whole frame is shrunk to
	// at most for "View capture" when a look found no EXP line, so an area
	// can be selected on it. The frame is shrunk by a whole factor.
	WholeViewWidth int

	// The shape finder runs when the colour finder did not give a number. It
	// looks where it read the line last and where the line should be; the
	// bottom strip it searches at most every ShapeStripSeconds, and while
	// the colour finder sees no bar at all, only every ShapeSearchSeconds.
	ShapeStripSeconds  float64
	ShapeSearchSeconds float64
	// The spot the shape finder remembers is the line's box with SpotLead to
	// its left, SpotTail to its right and SpotHalfHeight above and below its
	// centre, in digit heights; it is only replaced when it moved by more
	// than SpotMove pixels.
	SpotLead       float64
	SpotTail       float64
	SpotHalfHeight float64
	SpotMove       int

	// NameSeconds is how often the name row is pictured.
	NameSeconds float64
	// The badge is read again LevelConfirmSeconds after a level seen once
	// and LevelRecheckSeconds after one seen twice. A read that failed waits
	// LevelRetrySeconds; from LevelFailsSlow failures in a row
	// LevelRetrySlowSeconds, and from LevelFailsRest LevelRestSeconds.
	LevelConfirmSeconds   float64
	LevelRecheckSeconds   float64
	LevelRetrySeconds     float64
	LevelRetrySlowSeconds float64
	LevelRestSeconds      float64
	LevelFailsSlow        int
	LevelFailsRest        int

	// The whole frame is looked over for the mesos box and for an open shop,
	// storage or trade window every MesosScanSeconds while a box is known,
	// every MesosSearchSeconds while none is, and every MoneyScanSeconds
	// while such a window is open (mesos change there). A window counts as
	// open for MoneyGraceSeconds after it was last seen.
	MesosScanSeconds   float64
	MesosSearchSeconds float64
	MoneyScanSeconds   float64
	MoneyGraceSeconds  float64
	// Between scans the box is read on the part of the frame round it:
	// MesosPadAcross box heights left and right of it and MesosPadUp above
	// and below.
	MesosPadAcross float64
	MesosPadUp     float64
	// MesosSameScale: a UI scale this near the one the EXP digits say, as a
	// part of itself, is the same scale and not tried twice.
	MesosSameScale float64

	// The minimap's info box is looked for in the top left of the frame,
	// MapSearchAcross of its width and MapSearchDown of its height, every
	// MapSearchSeconds while it is not known (MapSearchHiddenSeconds once
	// its name has been out of sight for MapHiddenSeconds), and
	// MapChangedSeconds after its text changed. A name that did not read is
	// tried again after MapReadSeconds (MapReadHiddenSeconds while hidden).
	MapSearchAcross        float64
	MapSearchDown          float64
	MapSearchSeconds       float64
	MapSearchHiddenSeconds float64
	MapChangedSeconds      float64
	MapReadSeconds         float64
	MapReadHiddenSeconds   float64
	MapHiddenSeconds       float64
	// The class is read again JobSeconds after it was read and
	// JobRetrySeconds after a try that gave none.
	JobSeconds      float64
	JobRetrySeconds float64
	// The party list is looked for with the mesos box's whole-frame scan
	// (its cadence: MesosScanSeconds, MesosSearchSeconds, MoneyScanSeconds).
	// The potion bar is looked at every PotionSeconds, every
	// PotionNoBarSeconds while there was no bar at the last look.
	PotionSeconds      float64
	PotionNoBarSeconds float64
	// The inventory's Use tab is read for throwing stars at most every
	// StarsSeconds, at a look that read the inventory's mesos box with no
	// shop, storage or trade window open.
	StarsSeconds float64
}

// DefaultRules is the values production runs with.
func DefaultRules() Rules {
	return Rules{
		Layout: LayoutRules{
			DesignWidth:       1024,
			DesignHeight:      768,
			IdealDoubleHeight: 1440,
			MaxStep:           2,
			SameScale:         0.01,
			DefaultGlyphHeights: []GlyphHeightAt{
				{600, 7.0}, {768, 7.0}, {1080, 11.0}, {1200, 11.0}, {1440, 14.0}, {1536, 14.0}, {1600, 15.0},
				{2160, 20.0}, {2880, 26.0},
			},
			GlyphHeightPerStep: 7.0,
			GlyphHeightNear:    1.5,
			SearchStrip:        0.22,

			HUDRight:      400,
			HUDTop:        172.6,
			StripMin:      80,
			MeasuredSlack: 1.5,
		},
		Finder: ExpFinderRules{
			GreenMinSat: 90,
			GreenMinVal: 110,
			GreenMinHue: 26,
			GreenMaxHue: 50,
			WhiteMaxSat: 70,
			WhiteMinVal: 140,

			BracketMinHeight: 5,
			BracketMaxWidth:  0.6,
			BracketSureWidth: 6,

			PairMaxDistance:     9,
			LineTolerance:       0.3,
			PairHeightTolerance: 0.25,

			TextMinHeight:   0.6,
			TextMaxHeight:   1.25,
			InsideMin:       2,
			NumberMaxGap:    2.0,
			NumberMaxHeight: 1.15,
			NarrowBlob:      0.85,

			CellPitch:    0.84,
			CellSlack:    0.1,
			WideMinWidth: 0.95,
			WideMaxWidth: 1.25,

			DotMaxDistance:  3.0,
			DotMaxSize:      0.45,
			Baseline:        0.35,
			LetterMinHeight: 1.15,
			LetterMaxHeight: 1.9,
			DotUnderFrom:    0.4,
			DotLow:          0.6,
			LettersWide:     1.8,
			LetterGap:       0.6,
			LabelLead:       0.84,

			LowestLine: 0.5,
		},
		Digits: ExpDigitsRules{
			ScaleStep:    1.005,
			MinScore:     0.80,
			MinLead:      0.025,
			MinLine:      0.85,
			MinLabel:     0.80,
			MinOpen:      0.70,
			MaxExpDigits: 12,
			MinPctDigits: 3,
			MaxPctDigits: 5,
			Blurs:        []float64{0.0, 0.7, 1.2},
			MaxBanks:     3000,

			PercentSignReach: 1.5,
			GlyphHeightAtOne: 7.4,
			NumberSpan:       2,
			NumberStride:     2,
			PercentSpan:      16,
			PercentStride:    4,
			FirstShift:       0.5,
			FinestShift:      0.25,
			MinGain:          1e-6,
			BlockNear:        0.005,
			BlockMinScale:    2,
		},
		Levels: LevelRules{
			Tolerance:   0.002,
			PercentStep: 0.01,
			MinPercent:  0.2,
			Match:       0.005,
		},
		Tracker: TrackerRules{
			LearnMinPercent: 0.2,
			ReqTolerance:    0.002,
			PercentStep:     0.01,
			ConfidentWeight: 2,
			PlainWeight:     1,
			MaxSeen:         60,

			MinWeight:  3,
			SameReq:    0.01,
			RivalRatio: 2,

			CurrentTolerance: 0.003,
			SwitchRatio:      1.5,
			SwitchExtra:      1,

			NextLevelMin: 0.98,
			NextLevelMax: 2.5,

			TableMinPercent: 0.5,
			TableReads:      2,

			ConsistBase:       0.02,
			ConsistPerPercent: 0.003,
			MisfitsToRelearn:  30,

			DeathMin:     0.01,
			BigChange:    0.15,
			Near:         0.005,
			ConfirmReads: 2,
			RecentReads:  40,
			RecentKept:   40,
			DropReads:    8,

			LevelUpPercentDrop:  30,
			LevelUpReadsKnown:   2,
			LevelUpReadsUnknown: 5,
			PercentLevelUpReads: 2,
			WrapWaitReads:       40,

			RollingSeconds:    300,
			RollingMinSeconds: 30,
			RateMinSeconds:    10,
		},
		Session: SessionRules{
			GapSeconds:          15,
			AlertRejections:     5,
			LookAgainRejections: 10,
			LevelUpNoteSeconds:  6,
			DiedNoteSeconds:     30,
			LevelHintSeconds:    8,
			MaxToLevelHours:     100,

			LevelFailsForFallback:     3,
			CharacterLooks:            2,
			StaleLevelSeconds:         6,
			OtherCharacterNoteSeconds: 8,

			MapHiddenSeconds:   3,
			MapBlindSeconds:    45,
			MapBackNoteSeconds: 6,
			NoResetNoteSeconds: 8,
		},
		Window: WindowRules{
			Match: valobj.DefaultWindowMatch(),
			// The client sizes the game offers, by common knowledge of
			// its settings (measured on the owner's machine: 1366x768
			// under a 28 point title bar).
			Resolutions: []Resolution{
				{800, 600}, {1024, 768}, {1280, 720}, {1280, 960}, {1366, 768}, {1600, 900}, {1600, 1200},
				{1920, 1080}, {1920, 1200}, {2560, 1440},
			},
			MaxTitleBar: 60,
			SizeSlack:   0.5,
			InsetTop:    -1,
			BandMin:     8,
			BlankGrid:   16,
			Repeats:     []int{3, 2},
			RepeatMin:   64,
			RepeatEdge:  8,
			RepeatLooks: 8,
		},
		Screen: ScreenRules{
			MissesToSearch:     3,
			WholeSearchSeconds: 10,

			BoxLead:            1.0,
			BoxLeadPercentOnly: 5.5,
			BoxTail:            6.0,
			BoxHalfHeight:      1.4,

			ViewLead:       2.0,
			ViewTail:       1.0,
			ViewHalfHeight: 1.2,

			ScaleTolerance:   0.0075,
			PartPauseSeconds: 60,
			WholeViewWidth:   640,

			ShapeStripSeconds:  10,
			ShapeSearchSeconds: 15,
			SpotLead:           6,
			SpotTail:           3,
			SpotHalfHeight:     2,
			SpotMove:           3,

			NameSeconds:           5,
			LevelConfirmSeconds:   1.5,
			LevelRecheckSeconds:   30,
			LevelRetrySeconds:     2,
			LevelRetrySlowSeconds: 5,
			LevelRestSeconds:      30,
			LevelFailsSlow:        3,
			LevelFailsRest:        6,

			MesosScanSeconds:   4,
			MesosSearchSeconds: 2,
			MoneyScanSeconds:   1,
			MoneyGraceSeconds:  4,
			MesosPadAcross:     2,
			MesosPadUp:         1,
			MesosSameScale:     0.01,

			MapSearchAcross:        0.4,
			MapSearchDown:          0.3,
			MapSearchSeconds:       3,
			MapSearchHiddenSeconds: 1,
			MapChangedSeconds:      1,
			MapReadSeconds:         5,
			MapReadHiddenSeconds:   2,
			MapHiddenSeconds:       3,
			JobSeconds:             60,
			JobRetrySeconds:        10,
			PotionSeconds:          3,
			PotionNoBarSeconds:     9,
			StarsSeconds:           1,
		},
		Shape:  defaultShapeRules(),
		Badge:  defaultBadgeRules(),
		Name:   defaultNameRules(),
		Filter: defaultFilterRules(),
		Glyph:  defaultGlyphRules(),
		Mesos:  defaultMesosRules(),
		Money:  defaultMoneyRules(),
		Meso:   defaultMesoRules(),

		Text:    defaultTextRules(),
		Maps:    defaultMapsRules(),
		Map:     defaultMapNameRules(),
		Job:     defaultJobRules(),
		Journal: defaultJournalRules(),
		Party:   defaultPartyRules(),
		Potion:  defaultPotionRules(),
		Potions: defaultPotionTrackerRules(),

		Stars:     defaultStarRules(),
		StarTrack: defaultStarTrackerRules(),
	}
}
