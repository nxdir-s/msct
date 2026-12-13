package domain

// The rules Phase 14 of docs/plan.md added: the inventory's Use tab reader
// and the star tracker. They are fields of Rules like the others; they live
// in this file only to keep rules.go readable.

// StarRules is how the inventory's Use tab is read for throwing stars.
// Lengths are design pixels (the game's 1024 x 768 design area) unless said
// otherwise. They were measured on the owner's frames of the inventory open
// on the Use tab (Phase 14), where the game draws its interface at 1.32.
type StarRules struct {
	// LineWidth is the mesos box of the inventory (MesosRules.LineWidths):
	// only that box anchors the grid, never a shop's.
	LineWidth int

	// The grid: Columns x Rows slots, the first plate's top left GridX
	// and GridY from the mesos box's top left (MesosSpot.Rect), the
	// plates PitchX and PitchY apart and SlotW x SlotH big. The box is
	// only good to about a design pixel, so the grid is moved, up to Snap
	// either way, to where the white gutters between the plates are
	// lightest. The gutters must then be GutterMin grey at least and
	// GutterLead lighter than the plates' edge beside them, or there is no
	// grid there. A vertical gutter's centre lies GutterX right of a
	// plate's left edge.
	// GutterWhite is the gutters' grey on the frames the fingerprints were
	// measured on: a slot's colours are brought to them before it is told
	// (a capture can be darker all over).
	Columns     int
	Rows        int
	GridX       float64
	GridY       float64
	PitchX      float64
	PitchY      float64
	SlotW       float64
	SlotH       float64
	Snap        float64
	GutterX     float64
	GutterMin   float64
	GutterLead  float64
	GutterWhite float64

	// The Use tab is the active one when TabShare of Tab (x0, y0, x1, y1
	// from the first plate's top left) is its pink-red: red at least
	// TabRed and TabLead above green. The grid is scrolled to the top when
	// ThumbShare of Thumb, just under the scroll bar's up arrow, is the
	// thumb's blue: blue ThumbLead above red.
	Tab        [4]float64
	TabRed     float64
	TabLead    float64
	TabShare   float64
	Thumb      [4]float64
	ThumbLead  float64
	ThumbShare float64

	// The icon fingerprint (iconRules): the potion bar's kind, made over
	// the whole plate, which has no key label, the count's corner left
	// out of the colours too. Inset cuts off the sides of the selection
	// frame round a slot; the corner its marker sits in (x + y under
	// Marker, from the plate's top left) is painted over with Plate (blue,
	// green, red) on every slot first.
	Marker       float64
	Plate        [3]uint8
	Size         int
	Inset        [4]float64
	DigitY       float64
	DigitX       float64
	SatMin       float64
	ValMin       float64
	HueBins      int
	BandCols     int
	Shrink       float64
	BackShare    float64
	RingShare    float64
	EmptyInk     float64
	WeightColour float64
	WeightGrey   float64
	WeightShape  float64

	// A slot holds stars when its icon is StarMax close to a star of the
	// table and a decoy is Lead farther than that star; it holds no stars
	// when it is StarFar from every star. In between nobody can tell, and
	// the look is unclear: an unknown star kind never drops out of the
	// total unnoticed.
	StarMax float64
	Lead    float64
	StarFar float64

	// The count: read within Spread design pixels of where the font's
	// "inventory" style puts it, MaxDigits at most; the plate's right edge
	// is there when the plate is RimMin grey levels darker than the gutter
	// right of it (the reverse of the potion bar's slots).
	Spread    float64
	MaxDigits int
	RimMin    float64
	// CountAgree is the glyph reader's Agree (GlyphRules) for the counts:
	// the selection frame round a slot covers the first digit's left
	// edge.
	CountAgree float64
}

// StarTrackerRules is how throwing stars used are counted from the Use
// tab's counts.
type StarTrackerRules struct {
	// ConfirmLooks is how many looks in a row must show the same star
	// slots with the same counts before they are believed.
	ConfirmLooks int
	// A drop is at most MaxPerSecond stars a second since the last look
	// believed, plus Slack.
	MaxPerSecond float64
	Slack        int
}

// The mesos boxes' widths from line to line (MesosRules.LineWidths): the
// inventory's and a shop's.
const (
	inventoryLineWidth int = 144
	shopLineWidth      int = 92
)

func defaultStarRules() StarRules {
	return StarRules{
		LineWidth: inventoryLineWidth,

		Columns:     5,
		Rows:        6,
		GridX:       -16.94,
		GridY:       -218.18,
		PitchX:      35.9,
		PitchY:      33.95,
		SlotW:       32.3,
		SlotH:       32.5,
		Snap:        2,
		GutterX:     34.1,
		GutterMin:   180,
		GutterLead:  10,
		GutterWhite: 246,

		Tab:        [4]float64{34.5, -22.5, 59.0, -9.5},
		TabRed:     180,
		TabLead:    60,
		TabShare:   0.5,
		Thumb:      [4]float64{184.5, 17.5, 191.0, 34.0},
		ThumbLead:  40,
		ThumbShare: 0.6,

		Size:         40,
		Marker:       14,
		Plate:        [3]uint8{213, 223, 225},
		Inset:        [4]float64{0.08, 0.08, 0.04, 0.045},
		DigitY:       0.62,
		DigitX:       0.86,
		SatMin:       0.35,
		ValMin:       0.28,
		HueBins:      12,
		BandCols:     8,
		Shrink:       0.04,
		BackShare:    0.10,
		RingShare:    0.20,
		EmptyInk:     0.03,
		WeightColour: 1.0,
		WeightGrey:   1.0,
		WeightShape:  0.5,

		StarMax: 0.30,
		Lead:    0.30,
		StarFar: 0.80,

		Spread:     3.0,
		MaxDigits:  4,
		RimMin:     10,
		CountAgree: 0.94,
	}
}

func defaultStarTrackerRules() StarTrackerRules {
	return StarTrackerRules{
		ConfirmLooks: 2,
		MaxPerSecond: 6,
		Slack:        20,
	}
}
