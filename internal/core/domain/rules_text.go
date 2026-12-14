package domain

// The names the log gives a line that covers several maps, and one whose map
// was never read.
const (
	MapsJoin   string = "/"
	UnknownMap string = "Unknown map"
)

// TextRules is how free text is asked of the text recognizer.
type TextRules struct {
	// TimeoutSeconds bounds one batch of pictures. After a batch that failed
	// the recognizer is left alone for PauseSeconds (after any failure, not
	// only a timeout).
	TimeoutSeconds float64
	PauseSeconds   float64

	// A pixel is as white as its value above WhiteValFrom over
	// WhiteValSpan, times its saturation below WhiteSatUntil over
	// WhiteSatSpan, each held between 0 and 1 (OpenCV's 8-bit value and
	// saturation).
	WhiteValFrom  float64
	WhiteValSpan  float64
	WhiteSatUntil float64
	WhiteSatSpan  float64

	// Heights are the letter heights, in pixels, a line is enlarged to:
	// at each one it is given twice, once cut in two at Binary and once in
	// its greys. Border white pixels go round every picture.
	Heights []float64
	Binary  float64
	Border  int
}

// MapsRules is how a map name as read is held against the game's list.
type MapsRules struct {
	// A name on the list is taken for one read with at most Allowed
	// letters off, AllowedLong when its key has LongKey characters or
	// more. Only names whose keys differ in length by at most LengthSlack
	// are compared, and the second closest must be at least ClearBy
	// further off.
	Allowed     int
	AllowedLong int
	LongKey     int
	LengthSlack int
	ClearBy     int
	// MinName is the fewest characters a name has.
	MinName int
}

// MapNameRules is how the minimap's info box is found and its name line cut
// out. Hue, saturation and value are OpenCV's 8-bit ones. Lengths are in EXP
// digit heights unless said otherwise.
type MapNameRules struct {
	// A pixel is the box's light blue when its hue, saturation and value
	// are each within their Near of these.
	BoxHue  int
	HueNear int
	BoxSat  int
	SatNear int
	BoxVal  int
	ValNear int
	// The largest blob of that colour is the box when it is at least
	// BoxMinWidth wide and BoxMinHeight tall; only its top BoxMaxHeight
	// are the info box, the rest is the minimap.
	BoxMaxHeight float64
	BoxMinWidth  float64
	BoxMinHeight float64
	// IconSkip of the box's height, from its left, is the map's icon.
	IconSkip float64
	// A pixel is text when it is whiter than White. A blob of them is a
	// letter when it is GlyphMinHeight to GlyphMaxHeight tall and at most
	// GlyphMaxWidth wide; letters whose centres lie within LineNear of the
	// one before are one line, and a line has at least LineMin letters.
	// The lowest line is the name, cut out with Pad pixels round it.
	White          float64
	GlyphMinHeight float64
	GlyphMaxHeight float64
	GlyphMaxWidth  float64
	LineNear       float64
	LineMin        int
	Pad            int
	// MinVotes tries must give the name.
	MinVotes int

	// The print by which a change of map is noticed is the box's
	// whiteness shrunk to PrintWidth x PrintHeight and cut at PrintWhite;
	// two prints that differ in more than PrintChanged of their pixels
	// show different names.
	PrintWidth   int
	PrintHeight  int
	PrintWhite   float64
	PrintChanged float64
}

// JobRules is how the class name is found in the status bar. Lengths are in
// EXP digit heights; places across are counted from the left edge of the
// part looked at.
type JobRules struct {
	// The part looked at reaches from Left to Right before the EXP
	// number's first digit, and from Up above the bar's centre line to
	// Down below it.
	Left  float64
	Right float64
	Up    float64
	Down  float64
	// A pixel is text when it is whiter than White.
	White float64
	// The HP bar is a white blob BarMinWidth to BarMaxWidth wide and
	// BarMinHeight to BarMaxHeight tall whose left end is BarMinX to
	// BarMaxX into the part: the leftmost such.
	// When no blob of the letters' white is one, the bar alone is looked
	// for among the blobs whiter than BarWhite (msct's own: a smoothed
	// interface draws the bar's outline fainter than its letters). Zero
	// switches that off.
	BarWhite     float64
	BarMinWidth  float64
	BarMaxWidth  float64
	BarMinHeight float64
	BarMaxHeight float64
	BarMinX      float64
	BarMaxX      float64
	// Its label "HP" is the blobs that start from LabelBefore left of the
	// bar's left end to LabelAfter right of it, end no lower than
	// LabelBelow under the bar's top, and are LabelMinHeight to
	// LabelMaxHeight tall.
	LabelBefore    float64
	LabelAfter     float64
	LabelBelow     float64
	LabelMinHeight float64
	LabelMaxHeight float64
	// The class is on the label's line: the blobs that end at least
	// RowBefore left of the bar, start no higher than RowAbove over the
	// label's top, end no lower than RowBelow under its bottom and are at
	// least RowMinHeight tall. There must be RowMin of them. A gap wider
	// than WordGap starts a new word; the last word is the class, cut out
	// with Pad round it.
	RowBefore    float64
	RowAbove     float64
	RowBelow     float64
	RowMinHeight float64
	RowMin       int
	WordGap      float64
	Pad          float64
	// Letters taller than ReadHeight pixels are shrunk to it before they
	// are enlarged for the recognizer.
	ReadHeight float64
	// MinVotes tries must agree. The answer is the class of the list it
	// is most alike, when that is at least Alike (0 to 1); a name like
	// none of them is kept as read only when KeepVotes tries gave it. A
	// name has at least MinName characters.
	MinVotes  int
	Alike     float64
	KeepVotes int
	MinName   int
}

// JournalRules is how the farming log is kept.
type JournalRules struct {
	// BlockSeconds of non-stop EXP gain make one stretch.
	BlockSeconds float64
	// A stretch's mesos start at the last look at the mesos box no more
	// than MesoStartSeconds before the stretch began. The look that ends
	// a stretch starts the next one's when it is younger than
	// MesoKeepSeconds.
	MesoStartSeconds float64
	MesoKeepSeconds  float64
	// MaxMapLength is the longest name a line may have; a line over
	// several maps is cut to it.
	MaxMapLength int
	// MaxNoteLength is the longest note kept on a line.
	MaxNoteLength int
	// Alike is how alike (0 to 1) a name read must be to a name of the log
	// to be taken for it.
	Alike float64
	// FlushMinSeconds is the shortest open stretch written when msct stops:
	// the open stretch is kept (docs/plan.md), unless it is too short to say
	// anything.
	FlushMinSeconds float64
	// JustLoggedSeconds is how long the log's status says a line was just
	// written.
	JustLoggedSeconds float64
	// RetrySeconds is how long a write that failed waits before it is
	// tried again.
	RetrySeconds float64
	// SaveNoteSeconds is how long the log says what came of a "Save to
	// log".
	SaveNoteSeconds float64
}

func defaultTextRules() TextRules {
	return TextRules{
		TimeoutSeconds: 15,
		PauseSeconds:   60,

		WhiteValFrom:  150,
		WhiteValSpan:  90,
		WhiteSatUntil: 80,
		WhiteSatSpan:  50,

		Heights: []float64{36, 48, 60},
		Binary:  0.5,
		Border:  24,
	}
}

func defaultMapsRules() MapsRules {
	return MapsRules{
		Allowed:     1,
		AllowedLong: 2,
		LongKey:     24,
		LengthSlack: 2,
		ClearBy:     1,
		MinName:     3,
	}
}

func defaultMapNameRules() MapNameRules {
	return MapNameRules{
		BoxHue:  100,
		HueNear: 8,
		BoxSat:  64,
		SatNear: 30,
		BoxVal:  204,
		ValNear: 30,

		BoxMaxHeight: 7.3,
		BoxMinWidth:  10,
		BoxMinHeight: 4,
		IconSkip:     0.85,

		White:          0.5,
		GlyphMinHeight: 0.3,
		GlyphMaxHeight: 1.6,
		GlyphMaxWidth:  2.5,
		LineNear:       0.5,
		LineMin:        3,
		Pad:            2,
		MinVotes:       2,

		PrintWidth:   64,
		PrintHeight:  16,
		PrintWhite:   0.3,
		PrintChanged: 0.04,
	}
}

func defaultJobRules() JobRules {
	return JobRules{
		Left:  64,
		Right: 20,
		Up:    2.5,
		Down:  3,
		White: 0.3,

		BarWhite:     0.2,
		BarMinWidth:  9,
		BarMaxWidth:  20,
		BarMinHeight: 1.4,
		BarMaxHeight: 2.8,
		BarMinX:      24,
		BarMaxX:      39,

		LabelBefore:    0.5,
		LabelAfter:     3,
		LabelBelow:     0.2,
		LabelMinHeight: 0.6,
		LabelMaxHeight: 1.6,

		RowBefore:    1,
		RowAbove:     0.3,
		RowBelow:     0.4,
		RowMinHeight: 0.3,
		RowMin:       2,
		WordGap:      2,
		Pad:          0.4,

		ReadHeight: 10,
		MinVotes:   2,
		Alike:      0.72,
		KeepVotes:  3,
		MinName:    3,
	}
}

func defaultJournalRules() JournalRules {
	return JournalRules{
		BlockSeconds:      300,
		MesoStartSeconds:  2,
		MesoKeepSeconds:   10,
		MaxMapLength:      200,
		MaxNoteLength:     4000,
		Alike:             0.85,
		FlushMinSeconds:   60,
		JustLoggedSeconds: 8,
		RetrySeconds:      30,
		SaveNoteSeconds:   8,
	}
}
