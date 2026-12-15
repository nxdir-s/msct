package valobj

import "time"

import "fmt"

// LookStatus says how one part of a look went.
type LookStatus uint8

const (
	// LookNone: the part did not run this look.
	LookNone LookStatus = iota
	// LookOK: read.
	LookOK
	// LookNotFound: the thing to read is not in the picture.
	LookNotFound
	// LookUnclear: it is there, but no answer was certain enough.
	LookUnclear
	// LookHeld: the answer of a moment ago is kept while the part cannot
	// be read.
	LookHeld
)

// String is the status in a word or two, for a tool's output.
func (s LookStatus) String() string {
	switch s {
	case LookOK:
		return "ok"
	case LookNotFound:
		return "not found"
	case LookUnclear:
		return "unclear"
	case LookHeld:
		return "held"
	default:
		return "none"
	}
}

// ExpReading is the EXP line as read from one Frame.
//
// When an ExpReader's Read returns false the numbers are not to be used; the
// scores then describe its last try, for diagnosis.
type ExpReading struct {
	// Exp is the number before the brackets. It is not set when
	// PercentOnly is true.
	Exp int64
	// Percent is the number between the brackets, 0 to 100.
	Percent float64
	// PercentOnly is true when the bar shows only the percentage.
	PercentOnly bool
	// Digits holds the digits as they were read, those of the number
	// first, then those of the percentage.
	Digits string

	// Scale is the UI scale the digit fit settled on: frame pixels per
	// design pixel.
	Scale float64
	// Block is true when the line matched drawn block for block, every
	// design pixel a square of frame pixels, as the game draws its
	// interface at a whole scale. Scale is then that whole number.
	Block bool
	// OriginX and OriginY are where the fit put the top left corner of the
	// text's first cell, in frame pixels.
	OriginX float64
	OriginY float64

	// Score is the match of the whole drawn line with the picture, 0 to 1.
	Score float64
	// DigitScore is the match of the worst digit, and Lead how far the
	// least certain digit is ahead of its runner-up.
	DigitScore float64
	Lead       float64
	// LabelScore is the match of the label "EXP." before the number, or
	// of the opening bracket on a bar that shows only the percentage.
	LabelScore float64
	// Blur is the extra smoothing, in frame pixels, the font was drawn
	// with to match. Zero means the picture holds the game's exact pixels.
	Blur float64
}

// ExpCandidate is one guess at what the EXP line says, as a tracker takes
// it: the number and the percentage.
type ExpCandidate struct {
	Exp     int64
	Percent float64
}

// MesosBox is one mesos box found in a Frame.
type MesosBox struct {
	// Rect is the box inside its frame lines, in frame pixels.
	Rect Rect
	// Value is the amount shown. It is only meaningful when Read is true.
	Value int64
	Read  bool
}

// MesosSpot is where a mesos box was read, so that the next look can try
// the same place first.
type MesosSpot struct {
	// Rect is the box inside its frame lines, in frame pixels.
	Rect Rect
	// Scale is the UI scale the box was found at.
	Scale float64
	// LineWidth is the frame's width from line to line in design pixels,
	// which tells the inventory's box from the shop's shorter one.
	LineWidth int
	// Corner is the top left corner of the last digit's cell, in frame
	// pixels.
	Corner PointF
	// Block is true when the digits matched drawn block for block, as the
	// game draws its interface at a whole scale.
	Block bool
	// Comma is how many design pixels a comma took between two groups of
	// digits, zero when not known.
	Comma float64
	// Repeat is how many times every pixel of the picture was repeated
	// across and down (a display with several pixels per point), when the
	// box was read at the picture's own size for it; zero or one when it
	// was read as it is. Rect, Scale and Corner are in frame pixels either
	// way.
	Repeat int
}

// MesosLook is what a look at the mesos box saw: the inventory's, or the
// one a shop window shows.
type MesosLook struct {
	// Boxes holds every box found, each with its number when it read.
	Boxes []MesosBox
	// Value is the player's mesos. It is only meaningful when Status is
	// LookOK: exactly one box was there and it read. LookNotFound means no
	// box in the picture; LookUnclear a box that does not read, or more
	// than one box (whose is whose cannot be told).
	Value  int64
	Status LookStatus
	// Spot is where the number was read. It is only meaningful when
	// Status is LookOK.
	Spot MesosSpot
	// Fit is the error of the worst digit of the number read (0 is an
	// exact match) and Lead how far the least certain digit is ahead of
	// its runner-up. For diagnosis; only meaningful when Status is LookOK.
	Fit  float64
	Lead float64
}

// MoneyWindow is a window of the game at which mesos move without being
// earned.
type MoneyWindow uint8

const (
	// MoneyNone: no such window is open.
	MoneyNone MoneyWindow = iota
	// MoneyShop is an NPC shop.
	MoneyShop
	// MoneyStorage is the storage keeper's window.
	MoneyStorage
	// MoneyTrade is a trade with another player.
	MoneyTrade
)

// String is the window's name, empty for none.
func (w MoneyWindow) String() string {
	switch w {
	case MoneyShop:
		return "shop"
	case MoneyStorage:
		return "storage"
	case MoneyTrade:
		return "trade"
	default:
		return ""
	}
}

// RunStatus says how a GlyphRun's read went.
type RunStatus uint8

const (
	// RunNone: there is no text at the spot.
	RunNone RunStatus = iota
	// RunOK: read.
	RunOK
	// RunUnsure: something is there, but it does not explain itself.
	RunUnsure
	// RunEdge: the spot is cut off by the edge of the picture.
	RunEdge
)

// String is the status's name.
func (s RunStatus) String() string {
	switch s {
	case RunOK:
		return "ok"
	case RunUnsure:
		return "unsure"
	case RunEdge:
		return "edge"
	default:
		return "none"
	}
}

// GlyphSpot says where and how a GlyphRun is to be read.
type GlyphSpot struct {
	// Origin is where the first character's cell is expected: its top left
	// corner, in frame pixels. Spread is how far off that may be, in
	// design pixels.
	Origin PointF
	Spread float64
	// Scale is the UI scale: frame pixels per design pixel.
	Scale float64
	// MaxChars is the longest run read. A longer one is no answer.
	MaxChars int
	// Chars is the characters the run may hold; empty means every
	// character of the font.
	Chars string
	// Hint is what an earlier read of the same spot gave, or nil: it is
	// tried first and costs far less.
	Hint *GlyphRun
	// Filtered says the game's "Default Ratio (Filter Applied)" is known
	// to be on: the characters are then drawn sharpened the way it shows
	// them.
	Filtered bool
}

// GlyphRun is a short run of characters read off a Frame in one of the
// game's small bitmap fonts.
type GlyphRun struct {
	// Text is what was read. It is only meaningful when Status is RunOK.
	Text   string
	Status RunStatus
	// Corner is where the first character's cell was found, in frame
	// pixels, and Block whether the characters matched drawn block for
	// block. Both are only meaningful when Status is RunOK; a later read
	// of the same spot is given them as its hint.
	Corner PointF
	Block  bool
}

// PartyLook is what a look at the party list saw. It counts the HP bars of the list; it never reads a name.
type PartyLook struct {
	// Count is the number of members, 1 when playing alone. It is only
	// meaningful when Status is LookOK or LookHeld.
	Count int
	// Status is LookNone when the part did not look, LookOK for a count
	// read (or no list at all: alone), LookUnclear for something
	// list-like that cannot be counted, and LookHeld for the count of a
	// moment ago kept while the list cannot be read or is just gone.
	Status LookStatus
	// Scale is the UI scale the list was read at, zero for none. The next
	// look tries it first.
	Scale float64
	// Box is where the list was, empty when none was seen. The next look
	// searches round it first.
	Box Rect
	// Gone counts the looks in a row without a list since the last party
	// count (zero while a list is read).
	Gone int
	// Fallback is true when Count is the colour count's: the shape reader
	// could not tell at a UI scale whose frame is too thin for it.
	Fallback bool
}

// The potion bar's layouts: the keyboard's bar, and the controller's
// Cross-Style cluster.
const (
	LayoutKeyboard   string = "keyboard"
	LayoutController string = "controller-cross"
)

// SlotKind is what a potion bar slot holds, when it can be told.
type SlotKind uint8

const (
	// SlotUnknown: it cannot be told.
	SlotUnknown SlotKind = iota
	// SlotConsumable: a potion or food, whose uses are counted.
	SlotConsumable
	// SlotOther: an item that is not drunk (a scroll, pet food, stars):
	// its uses are counted like a consumable's, except a throwing star's,
	// which never has a count read (the Use tab counts stars).
	SlotOther
	// SlotSkill: a skill icon.
	SlotSkill
	// SlotEmpty: a bare slot.
	SlotEmpty
)

// String is the kind's name, empty for SlotUnknown.
func (k SlotKind) String() string {
	switch k {
	case SlotConsumable:
		return "consumable"
	case SlotOther:
		return "other"
	case SlotSkill:
		return "skill"
	case SlotEmpty:
		return "empty"
	default:
		return ""
	}
}

// SlotSpot is one slot of the potion bar where the finder put it.
type SlotSpot struct {
	// Index is the slot's number in its layout (keyboard: row * 4 +
	// column; the controller's cluster: 0 to 7).
	Index int
	Rect  Rect
	// Controller is true for a slot drawn the controller's way (dark and
	// rounded), false for the keyboard's (a key label and a light plate).
	Controller bool
}

// BarLook is where the potion bar is.
type BarLook struct {
	// Layout is LayoutKeyboard or LayoutController.
	Layout string
	// Mode is the UI size the bar was found at, UIModeUnknown when both
	// draw it the same.
	Mode UIMode
	// Scale is frame pixels per design pixel.
	Scale float64
	// Origin is the top left corner of the layout's first slot.
	Origin Point
	Slots  []SlotSpot
}

// SlotRead is one potion bar slot as read.
type SlotRead struct {
	Index      int
	Rect       Rect
	Controller bool
	// Item is the item's name, empty when it cannot be told.
	Item string
	Kind SlotKind
	// Count is the number shown. It is only meaningful when CountRead is
	// true; zero is a real count.
	Count     int
	CountRead bool
	// Run is the count reader's answer, handed back to the next look at
	// the same slot as its hint.
	Run GlyphRun
	// Dist is how far the slot's icon is from its item's fingerprint (0 is
	// the same), and Dropped true when a count was read but not kept
	// because the icon was not clearly the item's. For diagnosis.
	Dist    float64
	Dropped bool
}

// PotionHint is what a look at the bar may start from: the bar of the last good look (Layout empty for none), tried
// first; the UI size the EXP digit height says is set (Scale zero for
// none); and the count reader's runs of the last look, by slot.
type PotionHint struct {
	Last BarLook
	Mode UIScale
	Runs map[int]GlyphRun
}

// PotionPicture is a picture of the game window or of part of it: Frame's
// top left is at At in the window, which is Width x Height.
type PotionPicture struct {
	Frame  *Frame
	At     Point
	Width  int
	Height int
}

// PotionLook is what a look at the potion bar saw. Looked is false on a
// look that did not try. Seen false means there was no bar to read
// (covered, hidden, off screen); Seen true with no consumable slot means
// the bar is there and holds no potions.
type PotionLook struct {
	Looked bool
	Seen   bool
	Bar    BarLook
	Slots  []SlotRead
}

// StarSlot is one slot of the inventory's Use grid that holds throwing
// stars, as read.
type StarSlot struct {
	// Index is the slot's place in the visible grid: row * columns +
	// column, from the top left.
	Index int
	Rect  Rect
	// Kind is the star's name as the star table gives it.
	Kind string
	// Count is the number shown, 0 included.
	Count int
}

// StarLook is what a look at the inventory's Use tab saw of the throwing
// stars in it. Status is LookNone when the part did not run, LookOK when
// every slot was told with certainty, LookNotFound when there is no Use
// grid to read (another tab, a scrolled grid, a layout not found) and
// LookUnclear when some slot could not be told or counted. Slots and Total
// are only meaningful with LookOK.
type StarLook struct {
	Status LookStatus
	// Slots holds the star slots in the order of the grid, and Total the
	// sum of their counts.
	Slots []StarSlot
	Total int
	// Why says, in a few words, why there is no answer; empty with one.
	// For diagnosis.
	Why string
}

// FilterState is the game's "Default Ratio (Filter Applied)" display option
// as a look saw it. With the filter on the interface is smoothed, and the
// readers use sharpened glyphs.
type FilterState uint8

const (
	// FilterUnknown: not sure yet (just started, or the status bar cannot
	// be seen). A miss, never a guess: the readers work as for Default.
	FilterUnknown FilterState = iota
	// FilterOff: sure it is not on (measured, or the UI size is Ideal,
	// which has no filter).
	FilterOff
	// FilterOn: sure it is on. Only this state makes a reader use its
	// sharpened glyphs.
	FilterOn
	// FilterNoEffect: the interface is drawn 1:1, so the option changes
	// nothing.
	FilterNoEffect
)

// String is the state's name.
func (s FilterState) String() string {
	switch s {
	case FilterOff:
		return "off"
	case FilterOn:
		return "on"
	case FilterNoEffect:
		return "no effect"
	default:
		return "unknown"
	}
}

// ViewBox is one rectangle drawn over a capture view, with what it marks
// ("exp", "pct", "mesos", ...).
type ViewBox struct {
	Rect Rect
	Kind string
}

// CaptureView is the picture behind the overlay's "View capture" panel: the
// crop around what the last look read, and the boxes it found there. When a
// look found no EXP line it is the whole frame instead, shrunk, so that an
// area can be selected on it. A published CaptureView is never changed.
type CaptureView struct {
	// Image is the picture. Boxes are relative to its top left corner, in
	// its own pixels.
	Image *Frame
	// Origin is the part of the frame the picture shows, in frame pixels.
	Origin Rect
	Boxes  []ViewBox
	// Whole is true when the picture is the whole frame and not a crop
	// around the EXP line.
	Whole bool
	// Shrink is how many frame pixels one pixel of the picture stands
	// for: 1 for a crop, more for a whole frame shrunk for display.
	Shrink int
	// Mesos is the picture round the mesos box as it was last read, with
	// the box marked "mesos", or nil while no box was seen. It is a view
	// of its own (its Mesos is nil), shown under the first.
	Mesos *CaptureView
}

// FrameRect turns a rectangle on the picture, in the picture's pixels, into
// the rectangle of the frame it covers.
func (v *CaptureView) FrameRect(r Rect) Rect {
	k := max(v.Shrink, 1)

	return Rect{X: v.Origin.X + r.X*k, Y: v.Origin.Y + r.Y*k, W: r.W * k, H: r.H * k}
}

// Reading is everything one look at the game saw. Each part carries its own
// status, because a part that could not be read does not spoil the others.
type Reading struct {
	// Width and Height are the size of the picture the look read, and
	// every position in the Reading is in that picture's pixels. It is the
	// capture's client area, or, when the capture's pixels are repeated
	// (Repeat), that area thinned to the game's own pixels. A CaptureView
	// maps its picture back to the capture by itself (Origin, Shrink).
	Width  int
	Height int
	// Repeat is how the capture's pixels were repeated, and so how the
	// picture read was thinned from it. Its N is 1 when the capture was
	// read as it is.
	Repeat Repeat

	// Exp is only meaningful when ExpStatus is LookOK: the line was read
	// with certainty, and its number fits a level of the EXP table.
	Exp       ExpReading
	ExpStatus LookStatus
	// ExpErr says why the EXP line was not read: *ErrBarNotFound,
	// *ErrUnclear or *ErrPartFailed. It is nil when ExpStatus is LookOK.
	ExpErr error
	// FrameErr is *ErrFrameGeometry when the scale the EXP digits were
	// read at does not fit the frame's height, so the frame is not the
	// game's exact client area. The EXP reading itself still stands (its
	// reader fits its own scale); the readers that take their scale from
	// the frame's height must not run on this frame.
	FrameErr error
	// Layout is where the EXP text was found.
	Layout Layout

	// Level is the level read from the status bar's badge. It is only
	// meaningful when LevelStatus is LookOK: two looks in a row read the
	// same level. The badge is only read while the bar shows no EXP
	// number; LevelStatus is LookNone on every other look.
	Level       int
	LevelStatus LookStatus
	// LevelFails is how many badge reads in a row gave no level. From
	// Rules.Session.LevelFailsForFallback on, the level may be typed in.
	LevelFails int
	// LevelWhy says, in a few words, why the last badge read gave no
	// level. Empty when it gave one, or when none was tried.
	LevelWhy string

	// Name is the picture of the character's name row taken at this look,
	// or nil when the row was not in sight. NameSeen is true on the looks
	// that took one (every Rules.Screen.NameSeconds); on every other look
	// Name is nil and says nothing. The picture is only compared with
	// another of this run, to tell another character from this one: it is
	// never read as text, written to disk or logged (see NamePrint).
	Name     *NamePrint
	NameSeen bool

	// Finder says which finder found the line this look read: "colour"
	// (the line's bracket colour), "shape" (brightness and shape alone),
	// or empty when no line was read.
	Finder string

	// Mesos is what the look saw of the mesos box. Its Status is LookNone
	// on a look that did not try: no box known between two searches, a
	// trade window open, or the part resting.
	Mesos MesosLook
	// Window is the shop, storage or trade window that is open, or was
	// until a moment ago (Rules.Screen.MoneyGraceSeconds): mesos that move
	// there are not earned.
	Window MoneyWindow
	// MesosView is the picture round the mesos box, or nil when the look
	// knew of no box.
	MesosView *CaptureView

	// Party is what the look saw of the party list; its Status is
	// LookNone on a look that did not look (the list is looked at every
	// few seconds, as the mesos are).
	Party PartyLook
	// Potions is what the look saw of the potion bar; Looked is false on
	// a look that did not look (every few seconds).
	Potions PotionLook
	// Stars is what the look saw of the throwing stars in the inventory's
	// Use tab; its Status is LookNone on a look that did not look (no
	// inventory box read at this look, a money window open, or not yet
	// time).
	Stars StarLook

	// Map is the map name the minimap shows, set at the look that read it
	// and empty at every other: a name is read when the minimap's text
	// changed, not at every look. It is the name as the game's map list
	// spells it when the list knows it, else as read; MapRead keeps what
	// was read when a later step (the log's own names) changes Map.
	Map     string
	MapRead string
	// MapSeenAt is when the minimap's info box was last in sight, zero
	// before the first time and while the part that looks for it rests
	// after it broke. A map change shows there, so a box long out of
	// sight means the map is no longer known.
	MapSeenAt time.Time
	// MapNote says why no map name can be read ("Can't see the map name.
	// Is the minimap open?"), empty when nothing is wrong.
	MapNote string
	// Job is the class name the status bar shows, as last read; empty
	// until it was.
	Job string

	UI     UIMode
	Filter FilterState

	// View is the crop for "View capture", or nil.
	View *CaptureView

	// PartErrs holds a *ErrPartFailed for every reader part that broke at
	// this look (not for one that is resting after it broke earlier), for
	// the log. The look itself carries on without that part.
	PartErrs []error
}

// BadgeLook is what a look at the status bar's "LV." badge gave: the level,
// or why there is none.
type BadgeLook struct {
	// Level is the level read, 1 to 250. It is only meaningful when the
	// reader's Read returned true.
	Level int
	// Why says, in a few words, why no level was read. Empty when one was.
	Why string
}

// NameMatch is how a new picture of the character's name row compares with
// the one kept.
type NameMatch uint8

const (
	// NameSame: every part matches.
	NameSame NameMatch = iota + 1
	// NameAlike: what shows in the new picture matches, but some of the
	// old one's text does not show: something covers part of the name.
	NameAlike
	// NameDifferent: something that shows does not match.
	NameDifferent
	// NameHidden: there is no new picture, or so little of the name shows
	// that it cannot be told.
	NameHidden
)

// namePrintText is all a NamePrint ever says about itself.
const namePrintText string = "name print (not shown)"

// NamePrint is a small picture of the character's name row: the white of
// the text under the class, shrunk. It is how another character is told
// from this one, because a level read for one is not another's.
//
// It is only ever compared with another print of the same run. It lives in
// memory alone: nothing writes it to disk or to the log, and the name is
// never read as text. So that it cannot leak by accident, it formats as a
// fixed phrase under every verb of package fmt, in JSON and as text.
type NamePrint struct {
	// Pix holds Height rows of Width values, row by row.
	Pix    []float32
	Width  int
	Height int
}

// String hides the picture from %v and %s.
func (NamePrint) String() string {
	return namePrintText
}

// GoString hides the picture from %#v.
func (NamePrint) GoString() string {
	return namePrintText
}

// Format hides the picture from every verb of package fmt.
func (NamePrint) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte(namePrintText))
}

// MarshalJSON hides the picture from encoding/json.
func (NamePrint) MarshalJSON() ([]byte, error) {
	return []byte(`"` + namePrintText + `"`), nil
}

// MarshalText hides the picture from every text encoding.
func (NamePrint) MarshalText() ([]byte, error) {
	return []byte(namePrintText), nil
}
