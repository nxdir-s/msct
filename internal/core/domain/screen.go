package domain

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime/debug"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/internal/ports"
)

// The reader parts by name, for valobj.ErrUnclear and valobj.ErrPartFailed.
const (
	PartExp    string = "exp"
	PartFilter string = "filter"
	PartName   string = "name print"
	PartLevel  string = "level"
	PartMesos  string = "mesos"
	PartMap    string = "map name"
	PartJob    string = "class"
	PartParty  string = "party"
	PartPotion string = "potions"
	PartStars  string = "throwing stars"
)

// boxMesos is what the mesos box is called on a capture view
// (valobj.ViewBox.Kind).
const boxMesos string = "mesos"

// Which finder found the line a look read (valobj.Reading.Finder).
const (
	FinderColour string = "colour"
	FinderShape  string = "shape"
)

// partGuard is one reader part's last panic, and until when the part rests
// after it.
type partGuard struct {
	failed *valobj.ErrPartFailed
	rests  time.Time
}

// ScreenOption adds an optional reader part to a Screen.
type ScreenOption func(*Screen)

// WithLevelBadge adds the level badge and the name row: on a bar that shows
// only its percentage the level is read from the badge, and every few
// seconds the name row is pictured so that another character is noticed.
func WithLevelBadge(badge ports.LevelBadge) ScreenOption {
	return func(s *Screen) {
		s.badge = badge
	}
}

// WithMapName adds the reading of the map name from the minimap's info
// box. It asks the text recognizer, which is slow, so the name is only read
// when the box's text changed.
func WithMapName(reader ports.MapName) ScreenOption {
	return func(s *Screen) {
		s.mapName = reader
	}
}

// WithJobName adds the reading of the class from the status bar, once a
// minute.
func WithJobName(reader ports.JobName) ScreenOption {
	return func(s *Screen) {
		s.jobName = reader
	}
}

// WithFilterWatch adds the probe that tells whether the game's "Default
// Ratio (Filter Applied)" option is on, which the shape finder and the
// badge reader need to know.
func WithFilterWatch(filter ports.FilterWatch) ScreenOption {
	return func(s *Screen) {
		s.filter = filter
	}
}

// WithMesos adds the mesos part: the mesos box is looked for and read, and
// an open shop, storage or trade window is noticed.
func WithMesos(mesos ports.MesosReader) ScreenOption {
	return func(s *Screen) {
		s.mesos = mesos
	}
}

// WithParty adds the party part: the party list's HP bars are counted, as
// often as the whole frame is looked over for the mesos box.
func WithParty(party ports.PartyReader) ScreenOption {
	return func(s *Screen) {
		s.party = party
	}
}

// WithPotions adds the potion part: the potion bar is read every few
// seconds.
func WithPotions(potions ports.PotionReader) ScreenOption {
	return func(s *Screen) {
		s.potions = potions
	}
}

// WithStars adds the throwing stars part: the inventory's Use tab is read
// right after the mesos part read the inventory's own mesos box, at most
// every StarsSeconds.
func WithStars(stars ports.StarReader) ScreenOption {
	return func(s *Screen) {
		s.stars = stars
	}
}

// Screen takes one look at the game: one frame from the GameWindow, and
// every reader part on it. It implements ports.Screen.
//
// Reader v2 decides what the EXP line says: a number counts only when it
// fits a level of the EXP table, and a percentage alone only when the colour
// finder saw no number either.
//
// Where the line is looked for by its colours: at the spot it was last read
// at; after Rules.Screen.MissesToSearch looks that did not read it there, in
// the bottom strip of the frame (UILayout.SearchStrip); and when the strip
// has no line, in the whole frame, at most every WholeSearchSeconds. A frame
// of another size forgets the spot.
//
// When that gave no number, the line is looked for by its shape (reader
// v2's finder, which needs no colour): where it was read that way last,
// then where it should be at each UI scale the game might use, then in the
// bottom strip, at most every ShapeStripSeconds.
//
// The mesos part: the whole frame is looked over for the mesos box and for a
// shop, storage or trade window every few seconds (more often while such a
// window is open), and between two such scans the box is read on the small
// part of the frame round it. The reader is v2, the only one, as
// docs/plan.md decides. It never guesses whose box is whose: with two boxes
// in the picture, or a trade window open, the look has no number.
//
// The throwing stars part reads the inventory's Use tab, placed from the
// inventory's mesos box this look read, with no money window open, at most
// every StarsSeconds. It is always on here; the session honours the
// player's switch.
//
// Each part runs under a recover: a panic becomes *valobj.ErrPartFailed in
// the Reading, the part rests for Rules.Screen.PartPauseSeconds, and the
// rest of the look carries on.
//
// Screen holds state and belongs to the engine goroutine.
type Screen struct {
	rules ScreenRules
	// percentSign is how close to the line's right edge, in digit heights,
	// a cell is the percent sign and no digit (Rules.Digits).
	percentSign float64

	window ports.GameWindow
	exp    ports.ExpReader
	levels ports.Levels
	layout *UILayout
	client *ClientArea
	// badge, filter and mesos are the optional parts, nil when not wired.
	badge  ports.LevelBadge
	filter ports.FilterWatch
	mesos  ports.MesosReader

	// width and height are the size of the last picture read.
	width  int
	height int
	// pixelScale is the read picture's pixels per point at the last look
	// with a picture, and measured the last UI scale the EXP line matched
	// (Geometry).
	pixelScale float64
	measured   valobj.UIMeasure
	// repeat is how the last capture's pixels were repeated, and thin the
	// memory its thinned picture is kept in until the next look.
	repeat valobj.Repeat
	thin   []uint8
	// plain is the size of the last capture that was seen not to be
	// repeated, and repeatLooks how many captures of that size in a row
	// have looked repeated since.
	plain       valobj.Point
	repeatLooks int
	repeatAfter int
	// box is where the EXP line was last read, empty for nowhere, and
	// misses the looks in a row that did not read it there.
	box    valobj.Rect
	misses int
	// area is the part of the capture the user selected to read the line
	// from, in the capture's pixels, empty for none. While it is set
	// nothing else is searched. within is the same in the pixels of the
	// picture being read.
	area   valobj.Rect
	within valobj.Rect
	// wholeWidth is Rules.Screen.WholeViewWidth.
	wholeWidth int
	// lastWhole is when the whole frame was last searched.
	lastWhole    time.Time
	searchedOnce bool

	// shapeSpot is where the shape finder last read the line, empty for
	// nowhere, and shapeSeen whether it found the line at the last look.
	shapeSpot valobj.Rect
	shapeSeen bool
	// shapeStripAt is when the shape finder last searched the bottom
	// strip, and shapeSearchAt when it last searched at all while the
	// colour finder saw no bar.
	shapeStripAt  time.Time
	shapeStripped bool
	shapeSearchAt time.Time
	shapeSearched bool

	// anchor is where the EXP number starts on the bar's centre line and
	// glyph the EXP digit height, from the last line read; the status
	// bar's badge and name row are found from them. skewed is true when
	// that look's frame was not the game's exact area, so nothing that
	// takes its scale from the frame's height may run.
	anchor    valobj.PointF
	glyph     float64
	hasAnchor bool
	skewed    bool

	// level is the level read from the badge (seen twice), zero for none;
	// levelCandidate one seen once; levelFails the reads in a row that
	// gave none, levelWhy why the last one did not, and levelNext when
	// the badge is read next.
	level          int
	levelCandidate int
	levelFails     int
	levelWhy       string
	levelNext      time.Time
	// nameNext is when the name row is pictured next.
	nameNext time.Time

	// money is the shop, storage or trade window last seen and moneyUntil
	// until when it still counts as open.
	money      valobj.MoneyWindow
	moneyUntil time.Time
	// mesosBox is where the mesos box was last read, empty for nowhere,
	// and mesosSpot the reader's own note of it. mesosInWindow is true
	// when the box is a money window's and goes when the window does.
	mesosBox      valobj.Rect
	mesosSpot     valobj.MesosSpot
	mesosInWindow bool
	// mesosNext is when the whole frame is looked over next.
	mesosNext time.Time

	// mapName reads the minimap's map name and jobName the class; nil
	// for a screen without them.
	mapName ports.MapName
	jobName ports.JobName
	// mapBox is the minimap's info box, empty while it is not known, and
	// mapPrint the rough picture of its text at the last look. mapUnread
	// is true while the name in it still has to be read. mapSearchNext is
	// when the box is searched for next and mapReadNext when the name is
	// read next. mapSeenAt is when the box was last in sight.
	mapBox        valobj.Rect
	mapPrint      *valobj.MapPrint
	mapUnread     bool
	mapSearchNext time.Time
	mapReadNext   time.Time
	mapSeenAt     time.Time
	// job is the class last read, and jobNext when it is read next.
	job     string
	jobNext time.Time

	// The party part: the reader, its last look (its scale, the list's
	// box and a count held while the list is covered carry over) and
	// when the list is looked at next.
	party     ports.PartyReader
	partyLast valobj.PartyLook
	partyNext time.Time

	// The potion part: the reader, the bar of the last good look and the
	// count reader's runs of the last look by slot (tried first next
	// time), and when the bar is read next.
	potions    ports.PotionReader
	barLast    valobj.BarLook
	barRuns    map[int]valobj.GlyphRun
	potionNext time.Time

	// The throwing stars part: the reader, the mesos box line width it
	// reads beside (the inventory's) and when it reads next.
	stars     ports.StarReader
	starWidth int
	starsNext time.Time

	// The parts' guards.
	expGuard    partGuard
	filterGuard partGuard
	nameGuard   partGuard
	levelGuard  partGuard
	mesosGuard  partGuard
	mapGuard    partGuard
	jobGuard    partGuard
	partyGuard  partGuard
	potionGuard partGuard
	starsGuard  partGuard
}

// NewScreen builds the screen from rules over the game window, the EXP
// reader and the EXP table. The level badge and the filter probe are
// options: without them a bar that shows only its percentage is still read,
// but its level has to be typed in.
func NewScreen(rules Rules, window ports.GameWindow, exp ports.ExpReader, levels ports.Levels, opts ...ScreenOption) *Screen {
	s := &Screen{
		rules:       rules.Screen,
		percentSign: rules.Digits.PercentSignReach,
		wholeWidth:  rules.Screen.WholeViewWidth,
		window:      window,
		exp:         exp,
		levels:      levels,
		layout:      NewUILayout(rules),
		client:      NewClientArea(rules),
		repeatAfter: rules.Window.RepeatLooks,
		repeat:      valobj.Repeat{N: 1},
		starWidth:   rules.Stars.LineWidth,
	}

	for i := range opts {
		opts[i](s)
	}

	return s
}

// Forget drops where everything was, so the next look searches again. It
// does not bring the next search of the whole frame forward, and it keeps
// the level read from the badge: that is ForgetLevel's.
func (s *Screen) Forget() {
	s.box, s.misses = valobj.Rect{}, 0
	s.shapeSpot, s.shapeSeen = valobj.Rect{}, false
	s.anchor, s.glyph, s.hasAnchor, s.skewed = valobj.PointF{}, 0, false, false
	s.levelCandidate, s.levelNext = 0, time.Time{}
	s.expGuard = partGuard{}
	s.forgetMesos()

	// The minimap is found again and its name read; so is the class.
	s.mapBox, s.mapPrint = valobj.Rect{}, nil
	s.jobNext = time.Time{}
	s.RequestMap()

	// The party list is looked at again at once (its scan is the mesos
	// box's).
	s.partyNext = time.Time{}

	if s.filter != nil {
		s.filter.Reset()
	}
}

// RequestMap makes the next look read the map name, even if the minimap's
// text does not seem to have changed.
func (s *Screen) RequestMap() {
	s.mapSearchNext, s.mapReadNext, s.mapUnread = time.Time{}, time.Time{}, true
}

// forgetMesos drops where the mesos box was and which money window was
// open, and brings the next scan of the whole frame forward.
func (s *Screen) forgetMesos() {
	s.money, s.moneyUntil = valobj.MoneyNone, time.Time{}
	s.mesosBox, s.mesosSpot, s.mesosInWindow = valobj.Rect{}, valobj.MesosSpot{}, false
	s.mesosNext = time.Time{}
	s.starsNext = time.Time{}
}

// ForgetLevel drops the level read from the badge: it belongs to what was
// looked at before, another place, character or reset.
func (s *Screen) ForgetLevel() {
	s.level, s.levelFails, s.levelCandidate, s.levelWhy = 0, 0, 0, ""
	s.levelNext = time.Time{}
}

// RecheckLevel makes the next look read the badge: the percentage wrapped,
// so the level may have gone up. The level known so far stays until a new
// one has been seen twice.
//
// It keeps a level seen once. The session asks at every look while it waits
// on the badge, so a recheck that dropped the candidate would drop it
// between the two looks that have to agree, every time: the new level would
// never be seen twice, and the level-up never counted. Dropping it would
// only do where the reader runs on another thread than the one that asks;
// here one goroutine does both, and a candidate is always from the look
// before.
func (s *Screen) RecheckLevel() {
	s.levelNext = time.Time{}
}

// PickWindow changes which window is taken for the game, and forgets where
// things were in the old one and the level read there.
func (s *Screen) PickWindow(match valobj.WindowMatch) {
	s.window.Pick(match)
	s.Forget()
	s.ForgetLevel()
}

// SelectArea makes the looks search for the EXP line inside area only, in
// frame pixels (a part of the game's picture, not of the screen, so it
// follows the window, and the badge and the name row are still in the
// picture). An empty area goes back to searching the frame. The spot the
// line was read at and the level read from the badge are forgotten either
// way.
func (s *Screen) SelectArea(area valobj.Rect) {
	if area.Empty() {
		area = valobj.Rect{}
	}

	s.area = area
	s.Forget()
	s.ForgetLevel()
}

// Look takes one picture of the game and reads it. Without a picture it
// returns the GameWindow's error and no Reading. With one it returns a
// Reading and no error; what could not be read is said in the Reading.
//
// A capture whose pixels are repeated (a display with several pixels per
// point) is thinned to the game's own pixels first, once, and every part
// reads the thinned picture (ClientArea.Repeat). The Reading's positions are
// then in the thinned picture's pixels and its Repeat says so; the capture
// views, and the area the user selected, stay in the capture's.
func (s *Screen) Look(ctx context.Context, now time.Time) (*valobj.Reading, error) {
	capture, err := s.window.Frame(ctx)
	if err != nil {
		return nil, err
	}

	if !s.area.Empty() && pixel.Clip(s.area, capture.Width, capture.Height).Empty() {
		// The selected area lies outside this picture (the game's window
		// changed size since it was selected): it means nothing here.
		s.area = valobj.Rect{}
	}

	frame := s.thinned(capture)
	s.pixelScale = perPoint(frame)

	if frame.Width != s.width || frame.Height != s.height {
		// Resized: everything is found again.
		s.width, s.height = frame.Width, frame.Height
		s.Forget()
		// Where the potion bar and the party list were is in the old
		// picture's pixels.
		s.barLast, s.barRuns, s.partyLast = valobj.BarLook{}, nil, valobj.PartyLook{}
	}

	s.within = pixel.Clip(s.repeat.Thin(s.area), frame.Width, frame.Height)

	reading := &valobj.Reading{Width: frame.Width, Height: frame.Height, Repeat: s.repeat}

	s.lookAtExp(frame, now, reading)

	if reading.ExpStatus == valobj.LookOK {
		// Where the EXP number starts: the badge and the name are left of
		// it.
		s.anchor = valobj.PointF{X: float64(reading.Layout.Box.X), Y: reading.Layout.CenterY}
		s.glyph, s.hasAnchor = reading.Layout.GlyphHeight, true
		s.skewed = reading.FrameErr != nil
		s.measure(frame, reading)
	}

	s.lookAtFilter(frame, now, reading)
	s.lookAtName(frame, now, reading)
	s.lookAtLevel(frame, now, reading)
	s.lookAtMesos(frame, now, reading)
	s.lookAtStars(frame, now, reading)
	s.lookAtMap(ctx, frame, now, reading)
	s.lookAtJob(ctx, frame, now, reading)
	s.lookAtParty(frame, now, reading)
	s.lookAtPotions(frame, now, reading)

	if reading.View == nil && reading.ExpStatus != valobj.LookNone {
		// Nothing to show of the line: the whole picture instead, so the
		// player sees what msct sees and can select an area on it.
		reading.View = wholeView(frame, s.wholeWidth)
	}

	reading.View, reading.MesosView = s.grown(reading.View), s.grown(reading.MesosView)

	return reading, nil
}

// measure keeps the UI scale the EXP line was read at, when it is one the
// frame's height allows, for the overlay to dock by (Geometry). A look that
// measures nothing keeps the last one.
func (s *Screen) measure(frame *valobj.Frame, reading *valobj.Reading) {
	if reading.FrameErr != nil {
		return
	}

	if match, ok := s.matchScale(frame.Height, reading.Exp.Scale); ok {
		s.measured = valobj.UIMeasure{Scale: match.Scale, Height: float64(frame.Height) / perPoint(frame), Mode: match.Mode}
	}
}

// perPoint is a picture's pixels per point of the window: its Scale, or 1
// for a picture that does not say.
func perPoint(frame *valobj.Frame) float64 {
	if frame.Scale > 0 {
		return frame.Scale
	}

	return 1
}

// Geometry is the game's window and picture as the looks so far saw them:
// the GameWindow's window and bands, the readers' pixels per point at the
// last look with a picture, and the last UI scale they matched. Each is kept
// across looks that cannot say.
func (s *Screen) Geometry() valobj.GameGeometry {
	g := s.window.Geometry()
	g.PixelScale, g.Measured = s.pixelScale, s.measured

	return g
}

// thinned is the picture the look reads: the capture itself, or, when its
// pixels are repeated, one pixel of every block. A capture that cannot say
// (one colour all over) is read as the one before it was.
//
// A capture of a size that was seen not to be repeated is only taken for a
// repeated one once Rules.Window.RepeatLooks captures in a row look it: an
// interface the game draws at a whole step, over a game world gone black
// between two maps, is such a picture for a moment, and thinning it would
// move every remembered spot twice. The other way round there is nothing to
// wait for: a picture that is not repeated cannot be thinned.
func (s *Screen) thinned(capture *valobj.Frame) *valobj.Frame {
	size := valobj.Point{X: capture.Width, Y: capture.Height}
	found, ok := s.client.Repeat(capture, s.repeat)

	switch {
	case !ok:
	case !found.Repeated():
		s.repeat, s.plain, s.repeatLooks = found, size, 0
	case s.repeat.Repeated() || s.plain != size:
		s.repeat = found
	default:
		s.repeatLooks++

		if s.repeatLooks >= s.repeatAfter {
			s.repeat, s.plain, s.repeatLooks = found, valobj.Point{}, 0
		}
	}

	frame := Thinned(capture, s.repeat, s.thin)
	if frame == capture {
		s.repeat = valobj.Repeat{N: 1}

		return capture
	}

	s.thin = frame.Pix[:cap(frame.Pix)]

	return frame
}

// grown is a view of the picture read as a view of the capture: its place
// in the capture's pixels, and how many of them one of its pixels stands
// for. The picture itself stays as it is.
func (s *Screen) grown(view *valobj.CaptureView) *valobj.CaptureView {
	if view == nil || !s.repeat.Repeated() {
		return view
	}

	view.Origin = s.repeat.Grow(view.Origin)
	view.Shrink = max(view.Shrink, 1) * s.repeat.N

	return view
}

// runPart runs one reader part under its guard and is true when it ran
// through. A part that panicked rests for Rules.Screen.PartPauseSeconds:
// while it rests it is not run at all. The panic goes into the Reading's
// PartErrs at the look where it happened.
func (s *Screen) runPart(guard *partGuard, part string, now time.Time, reading *valobj.Reading, run func()) bool {
	if guard.failed != nil && now.Before(guard.rests) {
		return false
	}

	guard.failed = nil

	failed := guardPart(part, run)
	if failed == nil {
		return true
	}

	guard.failed = failed
	guard.rests = now.Add(time.Duration(s.rules.PartPauseSeconds * float64(time.Second)))
	reading.PartErrs = append(reading.PartErrs, failed)

	return false
}

// lookAtExp runs the EXP part under its guard.
func (s *Screen) lookAtExp(frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	if s.expGuard.failed != nil && now.Before(s.expGuard.rests) {
		reading.ExpStatus, reading.ExpErr = valobj.LookNone, s.expGuard.failed

		return
	}

	ran := s.runPart(&s.expGuard, PartExp, now, reading, func() {
		s.readExp(frame, now, reading)
		s.readShape(frame, now, reading)
	})
	if ran {
		return
	}

	// The part broke on this picture and may break on the next the same
	// way: it rests, and starts from nothing afterwards.
	failed, rests := s.expGuard.failed, s.expGuard.rests
	s.Forget()
	s.expGuard = partGuard{failed: failed, rests: rests}

	reading.Exp, reading.Layout, reading.View, reading.Finder = valobj.ExpReading{}, valobj.Layout{}, nil, ""
	reading.UI, reading.FrameErr = valobj.UIModeUnknown, nil
	reading.ExpStatus, reading.ExpErr = valobj.LookNone, failed
}

// filtered is true when the game's filter is known to be on.
func (s *Screen) filtered() bool {
	return s.filter != nil && s.filter.Filtered()
}

// lookAtFilter keeps the answer to "is the filtered UI on?" up to date: a
// probe of the status bar now and then, nothing at all where the interface
// is drawn 1:1. A frame that is not the game's exact area is not probed: the
// probe's place comes from the frame's height.
func (s *Screen) lookAtFilter(frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	if s.filter == nil {
		return
	}

	if !s.skewed {
		ran := s.runPart(&s.filterGuard, PartFilter, now, reading, func() {
			mode := valobj.UIModeUnknown

			if s.glyph > 0 {
				if known, ok := s.layout.ModeFromGlyphHeight(s.glyph, frame.Height); ok {
					mode = known.Mode
				}
			}

			reading.Filter = s.filter.Look(frame, mode, now)
		})
		if ran {
			return
		}
	}

	if s.filterGuard.failed != nil {
		// A probe that broke says nothing: unknown, never a guess.
		s.filter.Reset()
	}

	reading.Filter = valobj.FilterUnknown
	if s.filter.Filtered() {
		reading.Filter = valobj.FilterOn
	}
}

// lookAtMesos runs the mesos part under its guard. A frame that is not the
// game's exact area is not read: the scales the box is looked for at come
// from the frame's height.
func (s *Screen) lookAtMesos(frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	if s.mesos == nil || s.skewed || reading.FrameErr != nil {
		return
	}

	if s.runPart(&s.mesosGuard, PartMesos, now, reading, func() { s.readMesos(frame, now, reading) }) {
		return
	}

	// The part broke, or rests after it did: it says nothing, and starts
	// from nothing afterwards.
	s.forgetMesos()
	reading.Mesos, reading.Window, reading.MesosView = valobj.MesosLook{}, valobj.MoneyNone, nil
}

// lookAtStars runs the throwing stars part under its guard: only when this
// look read the inventory's own mesos box (the Use grid is placed from it)
// and no shop, storage or trade window is open, at most every
// StarsSeconds. It reads the picture the look reads, thinned already.
func (s *Screen) lookAtStars(frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	box := reading.Mesos.Spot

	switch {
	case s.stars == nil, reading.Mesos.Status != valobj.LookOK, box.LineWidth != s.starWidth:
		return
	case s.money != valobj.MoneyNone, reading.Window != valobj.MoneyNone, now.Before(s.starsNext):
		return
	}

	s.starsNext = now.Add(seconds(s.rules.StarsSeconds))

	if !s.runPart(&s.starsGuard, PartStars, now, reading, func() { reading.Stars = s.stars.Read(frame, box, s.filtered()) }) {
		reading.Stars = valobj.StarLook{}
	}
}

// seconds is n seconds as a duration.
func seconds(n float64) time.Duration {
	return time.Duration(n * float64(time.Second))
}

// readMesos is the mesos part of one look: the mesos box, read by reader v2,
// and the money windows.
//
// When a scan is due the whole frame is looked over: first for a shop,
// storage or trade window, then for the mesos box. Exactly one box that
// reads is the player's, and is where the box is read between scans. No
// box, a box that does not read or more than one, and the place is
// forgotten. In a trade the box is not read at all: the other player's
// mesos are shown beside the player's own.
//
// Between scans the box is read on the part of the frame round it, the
// reader trying the very spot it read last first.
func (s *Screen) readMesos(frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	if s.money != valobj.MoneyNone && now.After(s.moneyUntil) {
		// The window closed: its box went with it.
		s.money = valobj.MoneyNone

		if s.mesosInWindow {
			s.mesosBox, s.mesosSpot, s.mesosInWindow = valobj.Rect{}, valobj.MesosSpot{}, false
		}
	}

	scales := s.mesosScales(frame)

	switch {
	case !now.Before(s.mesosNext):
		wait := s.rules.MesosSearchSeconds
		if !s.mesosBox.Empty() {
			wait = s.rules.MesosScanSeconds
		}

		if open := s.mesos.Window(frame); open != valobj.MoneyNone {
			s.money, s.moneyUntil = open, now.Add(seconds(s.rules.MoneyGraceSeconds))
		}

		if s.money != valobj.MoneyNone {
			// Mesos change here: look often.
			wait = s.rules.MoneyScanSeconds
		}

		s.mesosNext = now.Add(seconds(wait))

		if s.money == valobj.MoneyTrade {
			s.mesosBox, s.mesosSpot, s.mesosInWindow = valobj.Rect{}, valobj.MesosSpot{}, false

			break
		}

		reading.Mesos = s.mesos.Read(frame, valobj.Rect{}, scales, nil, s.filtered())

		if reading.Mesos.Status == valobj.LookOK {
			s.mesosBox, s.mesosSpot = reading.Mesos.Spot.Rect, reading.Mesos.Spot
			s.mesosInWindow = s.money != valobj.MoneyNone
		} else {
			s.mesosBox, s.mesosSpot, s.mesosInWindow = valobj.Rect{}, valobj.MesosSpot{}, false
		}
	case !s.mesosBox.Empty() && s.money != valobj.MoneyTrade:
		reading.Mesos = s.mesos.Read(frame, s.mesosCrop(frame), scales, &s.mesosSpot, s.filtered())

		if reading.Mesos.Status == valobj.LookOK {
			// The box may have been dragged a little: it is followed.
			s.mesosBox, s.mesosSpot = reading.Mesos.Spot.Rect, reading.Mesos.Spot
		}
	}

	if now.After(s.moneyUntil) {
		reading.Window = valobj.MoneyNone
	} else {
		reading.Window = s.money
	}

	reading.MesosView = s.mesosView(frame)
}

// mesosScales is the UI scales the mesos box is looked for at: the one the
// EXP digits say first, when they say one, then the others a frame this tall
// allows.
func (s *Screen) mesosScales(frame *valobj.Frame) []float64 {
	candidates := s.layout.Candidates(frame.Height)
	scales := make([]float64, 0, len(candidates)+1)

	if s.glyph > 0 {
		if known, ok := s.layout.ModeFromGlyphHeight(s.glyph, frame.Height); ok {
			scales = append(scales, known.Scale)
		}
	}

	for i := range candidates {
		sc := candidates[i].Scale

		if len(scales) != 0 && math.Abs(sc-scales[0]) <= s.rules.MesosSameScale*sc {
			continue
		}

		scales = append(scales, sc)
	}

	return scales
}

// mesosCrop is the part of the frame the mesos box is read on between scans:
// the box with room round it.
func (s *Screen) mesosCrop(frame *valobj.Frame) valobj.Rect {
	box := s.mesosBox
	across, up := int(s.rules.MesosPadAcross*float64(box.H)), int(s.rules.MesosPadUp*float64(box.H))

	return pixel.Clip(valobj.Rect{X: box.X - across, Y: box.Y - up, W: box.W + 2*across, H: box.H + 2*up}, frame.Width, frame.Height)
}

// mesosView is the picture round the mesos box for "View capture", with
// the box marked. It is nil while no box is known.
func (s *Screen) mesosView(frame *valobj.Frame) *valobj.CaptureView {
	if s.mesosBox.Empty() {
		return nil
	}

	origin := s.mesosCrop(frame)

	part, ok := pixel.View(frame, origin)
	if !ok {
		return nil
	}

	box := s.mesosBox

	return &valobj.CaptureView{
		Image:  pixel.Copy(part),
		Origin: origin,
		Shrink: 1,
		Boxes:  []valobj.ViewBox{{Rect: valobj.Rect{X: box.X - origin.X, Y: box.Y - origin.Y, W: box.W, H: box.H}, Kind: boxMesos}},
	}
}

// lookAtName pictures the name row every Rules.Screen.NameSeconds: how
// another character is told from this one, because the level read for one is
// not another's. It is only a picture, kept in memory: the name is not read.
func (s *Screen) lookAtName(frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	if s.badge == nil || !s.hasAnchor || s.skewed || now.Before(s.nameNext) {
		return
	}

	s.nameNext = now.Add(time.Duration(s.rules.NameSeconds * float64(time.Second)))

	s.runPart(&s.nameGuard, PartName, now, reading, func() {
		print, ok := s.badge.NamePrint(frame, s.anchor, s.glyph)

		reading.NameSeen = true
		if ok {
			reading.Name = print
		}
	})
}

// The note a look gives when the minimap's info box is not in the picture.
const mapNoteHidden string = "Can't see the map name. Is the minimap open?"

// lookAtMap keeps the map name up to date. The minimap's info box is
// searched for in the top left of the frame now and then while it is not
// known; while it is, a rough picture of its text is taken at every look,
// which costs little, and the name is only read, by the text recognizer,
// when that picture changed, when a read gave no name (again after a few
// seconds) or when RequestMap asked for it. It needs the EXP digit height,
// so it waits for the EXP line, and it does not run on a frame that is not
// the game's exact area.
func (s *Screen) lookAtMap(ctx context.Context, frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	if s.mapName != nil && s.hasAnchor && !s.skewed && reading.FrameErr == nil {
		s.runPart(&s.mapGuard, PartMap, now, reading, func() { s.readMap(ctx, frame, now, reading) })
	}

	reading.MapSeenAt = s.mapSeenAt

	if s.mapGuard.failed != nil && now.Before(s.mapGuard.rests) {
		// The part broke and is resting: that the box was not seen says
		// nothing about the game, and must not pause a session for a
		// name that went out of view.
		reading.MapSeenAt = time.Time{}
	}
}

// readMap is the map part of one look.
func (s *Screen) readMap(ctx context.Context, frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	hidden := !s.mapSeenAt.IsZero() && now.Sub(s.mapSeenAt).Seconds() > s.rules.MapHiddenSeconds

	if s.mapBox.Empty() && !now.Before(s.mapSearchNext) {
		// It looks harder for a name that has gone missing.
		wait := s.rules.MapSearchSeconds
		if hidden {
			wait = s.rules.MapSearchHiddenSeconds
		}

		s.mapSearchNext = now.Add(seconds(wait))

		area := valobj.Rect{W: int(float64(frame.Width) * s.rules.MapSearchAcross), H: int(float64(frame.Height) * s.rules.MapSearchDown)}

		if box, ok := s.mapName.FindBox(frame, area, s.glyph); ok {
			s.mapBox, s.mapPrint, s.mapUnread = box, nil, true
		}
	}

	if s.mapBox.Empty() {
		reading.MapNote = mapNoteHidden

		return
	}

	print, ok := s.mapName.Print(frame, s.mapBox)
	if !ok {
		s.mapBox = valobj.Rect{}
		reading.MapNote = mapNoteHidden

		return
	}

	s.mapSeenAt = now

	switch {
	case s.mapPrint != nil && s.mapName.Changed(print, s.mapPrint):
		// Changed map: find the box again (its size can change), then
		// read it.
		s.mapBox, s.mapSearchNext = valobj.Rect{}, now.Add(seconds(s.rules.MapChangedSeconds))
		s.mapUnread, s.mapReadNext = true, time.Time{}
	case s.mapUnread && !now.Before(s.mapReadNext):
		// If unreadable, try again later. Set before the read, so that a
		// read that breaks is not started again at every look.
		wait := s.rules.MapReadSeconds
		if hidden {
			wait = s.rules.MapReadHiddenSeconds
		}

		s.mapReadNext = now.Add(seconds(wait))

		look, err := s.mapName.Read(ctx, frame, s.mapBox, s.glyph, now)
		if err != nil {
			s.mapReadNext = s.textFailed(PartMap, err, now, reading)

			break
		}

		s.mapUnread = len(look.Text) == 0
		reading.Map = look.Text
	}

	s.mapPrint = print
}

// lookAtJob reads the class from the status bar now and then: it only
// changes at a job advance. The class last read is in every Reading.
func (s *Screen) lookAtJob(ctx context.Context, frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	if s.jobName != nil && s.hasAnchor && !s.skewed && reading.FrameErr == nil && !now.Before(s.jobNext) {
		// Kept if the read breaks: it is not started again at every look.
		s.jobNext = now.Add(seconds(s.rules.JobRetrySeconds))

		s.runPart(&s.jobGuard, PartJob, now, reading, func() {
			look, err := s.jobName.Read(ctx, frame, s.anchor, s.glyph, now)
			if err != nil {
				s.jobNext = s.textFailed(PartJob, err, now, reading)

				return
			}

			if len(look.Text) != 0 {
				s.job = look.Text
				s.jobNext = now.Add(seconds(s.rules.JobSeconds))
			}
		})
	}

	reading.Job = s.job
}

// lookAtParty counts the party list's members, at every scan of the whole
// frame for the mesos box: every MesosSearchSeconds while no box is known,
// MesosScanSeconds while one is, MoneyScanSeconds at a shop, storage or
// trade window. It waits for the EXP line, and does not run on a frame that
// is not the game's exact area.
func (s *Screen) lookAtParty(frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	if s.party == nil || !s.hasAnchor || s.skewed || reading.FrameErr != nil || now.Before(s.partyNext) {
		return
	}

	wait := s.rules.MesosSearchSeconds

	switch {
	case s.money != valobj.MoneyNone:
		wait = s.rules.MoneyScanSeconds
	case !s.mesosBox.Empty():
		wait = s.rules.MesosScanSeconds
	}

	s.partyNext = now.Add(seconds(wait))

	s.runPart(&s.partyGuard, PartParty, now, reading, func() { reading.Party = s.readParty(frame, reading) })
}

// readParty is the party part of one look: the shape reader decides. While
// the game's filter is not known yet, a list it reads as none is looked for
// the filtered way too: a list found there is not "alone", and not read
// either. At a UI scale whose frame is too thin for the shape reader to tell
// an unclear list from none, an unclear list is counted by the bars' colours
// instead, never left without a size.
func (s *Screen) readParty(frame *valobj.Frame, reading *valobj.Reading) valobj.PartyLook {
	hint := valobj.UIScale{}
	if known, ok := s.layout.ModeFromGlyphHeight(s.glyph, frame.Height); ok {
		hint = known
	}

	look := s.party.Read(frame, hint, s.partyLast, s.filtered())

	if (s.filter == nil || reading.Filter == valobj.FilterUnknown) && look.Status == valobj.LookOK && look.Count == 1 {
		again := s.party.Read(frame, hint, valobj.PartyLook{}, true)
		if again.Status == valobj.LookUnclear || (again.Status == valobj.LookOK && again.Count >= 2) {
			look = valobj.PartyLook{Status: valobj.LookUnclear, Scale: again.Scale, Box: again.Box}
		}
	}

	s.partyLast = look

	if look.Status == valobj.LookUnclear && look.Scale > 0 && s.party.Weak(look.Scale) {
		count := max(1, s.party.ColourCount(frame, s.glyph))

		return valobj.PartyLook{Count: count, Status: valobj.LookOK, Scale: look.Scale, Box: look.Box, Fallback: true}
	}

	return look
}

// lookAtPotions reads the potion bar every PotionSeconds, every
// PotionNoBarSeconds after a look that saw none. It reads the part of the
// frame the bar can be in, round the last bar when there was one. It waits
// for the EXP line, and does not run on a frame that is not the game's exact
// area.
func (s *Screen) lookAtPotions(frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	if s.potions == nil || !s.hasAnchor || s.skewed || reading.FrameErr != nil || now.Before(s.potionNext) {
		return
	}

	s.potionNext = now.Add(seconds(s.rules.PotionSeconds))

	ran := s.runPart(&s.potionGuard, PartPotion, now, reading, func() { s.readPotions(frame, now, reading) })
	if !ran {
		s.barLast, s.barRuns = valobj.BarLook{}, nil
	}
}

// readPotions is the potion part of one look.
func (s *Screen) readPotions(frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	box := pixel.Clip(s.potions.GrabBox(frame.Width, frame.Height, s.barLast), frame.Width, frame.Height)

	part, ok := pixel.View(frame, box)
	if !ok {
		reading.Potions = valobj.PotionLook{Looked: true}
		s.potionNext = now.Add(seconds(s.rules.PotionNoBarSeconds))

		return
	}

	hint := valobj.PotionHint{Last: s.barLast, Runs: s.barRuns}
	if known, ok := s.layout.ModeFromGlyphHeight(s.glyph, frame.Height); ok {
		hint.Mode = known
	}

	pic := valobj.PotionPicture{Frame: part, At: valobj.Point{X: box.X, Y: box.Y}, Width: frame.Width, Height: frame.Height}
	look := s.potions.Read(pic, hint, s.filtered())
	reading.Potions = look

	s.barLast, _ = s.potions.BarFromLook(look, frame.Width, frame.Height)
	s.barRuns = map[int]valobj.GlyphRun{}

	for i := range look.Slots {
		if look.Slots[i].Run.Status == valobj.RunOK {
			s.barRuns[look.Slots[i].Index] = look.Slots[i].Run
		}
	}

	if !look.Seen {
		s.potionNext = now.Add(seconds(s.rules.PotionNoBarSeconds))
	}
}

// textFailed notes that the text recognizer could not be asked for a part
// and returns when the part may try again: after the rest every broken
// part takes. The failure is put in the Reading for the log, except when
// the recognizer is only resting after an earlier one, which was said
// then.
func (s *Screen) textFailed(part string, err error, now time.Time, reading *valobj.Reading) time.Time {
	var paused *valobj.ErrTextPaused

	if errors.As(err, &paused) {
		return paused.Until
	}

	reading.PartErrs = append(reading.PartErrs, &valobj.ErrPartFailed{Part: part, Err: err})

	return now.Add(seconds(s.rules.PartPauseSeconds))
}

// lookAtLevel reads the level from the badge while the bar shows no EXP
// number to tell it from, and puts what is known of it in the Reading. A
// level counts once two looks in a row agree. A read that fails backs off,
// so a covered or unreadable badge is not read at every look, and a known
// level is looked at again only now and then.
func (s *Screen) lookAtLevel(frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	if reading.ExpStatus != valobj.LookOK || !reading.Exp.PercentOnly {
		return
	}

	if s.badge != nil && s.hasAnchor && !s.skewed && !now.Before(s.levelNext) {
		said := len(reading.PartErrs)

		s.runPart(&s.levelGuard, PartLevel, now, reading, func() {
			s.readLevel(frame, now)
		})

		if len(reading.PartErrs) > said {
			// Anything unexpected is not a level: it counts as a read
			// that gave none.
			s.levelMissed(now, "the level read failed")
		}
	}

	reading.LevelFails, reading.LevelWhy = s.levelFails, s.levelWhy

	resting := s.levelGuard.failed != nil && now.Before(s.levelGuard.rests)

	if s.badge == nil || s.skewed || resting {
		// No badge that can be read at all, for now: typing the level in
		// is open at once.
		reading.LevelFails = max(reading.LevelFails, s.rules.LevelFailsSlow)
	}

	if s.level != 0 {
		reading.Level, reading.LevelStatus = s.level, valobj.LookOK
	} else {
		reading.LevelStatus = valobj.LookUnclear
	}
}

// readLevel is one read of the badge and what it does to the level held.
func (s *Screen) readLevel(frame *valobj.Frame, now time.Time) {
	candidates := s.layout.Candidates(frame.Height)
	scales := make([]float64, len(candidates))

	for i := range candidates {
		scales[i] = candidates[i].Scale
	}

	look, ok := s.badge.Read(frame, s.anchor, s.glyph, scales, s.filtered())

	switch {
	case !ok:
		s.levelMissed(now, look.Why)
	case look.Level == s.levelCandidate:
		// The second look agrees.
		s.level, s.levelFails, s.levelCandidate, s.levelWhy = look.Level, 0, 0, ""
		s.levelNext = now.Add(time.Duration(s.rules.LevelRecheckSeconds * float64(time.Second)))
	default:
		s.levelCandidate, s.levelFails, s.levelWhy = look.Level, 0, ""
		s.levelNext = now.Add(time.Duration(s.rules.LevelConfirmSeconds * float64(time.Second)))
	}
}

// levelMissed counts a badge read that gave no level and sets when the next
// one is due.
func (s *Screen) levelMissed(now time.Time, why string) {
	s.levelFails++
	s.levelCandidate, s.levelWhy = 0, why

	wait := s.rules.LevelRestSeconds

	switch {
	case s.levelFails < s.rules.LevelFailsSlow:
		wait = s.rules.LevelRetrySeconds
	case s.levelFails < s.rules.LevelFailsRest:
		wait = s.rules.LevelRetrySlowSeconds
	}

	s.levelNext = now.Add(time.Duration(wait * float64(time.Second)))
}

// guardPart runs one reader part and turns a panic in it into
// *valobj.ErrPartFailed. It is nil when the part ran through.
func guardPart(part string, run func()) (failed *valobj.ErrPartFailed) {
	defer func() {
		cause := recover()
		if cause == nil {
			return
		}

		failed = &valobj.ErrPartFailed{Part: part, Stack: string(debug.Stack())}

		if err, ok := cause.(error); ok {
			failed.Err = err
		} else {
			failed.Detail = fmt.Sprint(cause)
		}
	}()

	run()

	return nil
}

// readExp finds and reads the EXP line, inside the area the user selected
// when there is one.
func (s *Screen) readExp(frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	if !s.area.Empty() {
		// An area with nothing of it left in the picture read holds no
		// line (an empty area would mean the whole frame).
		lay, found := valobj.Layout{}, false
		if !s.within.Empty() {
			lay, found = s.exp.Find(frame, s.within)
		}

		if !found {
			reading.ExpStatus, reading.ExpErr = valobj.LookNotFound, &valobj.ErrBarNotFound{InArea: true}

			return
		}

		s.readAt(frame, lay, reading)

		return
	}

	if s.box.W > 0 && s.box.H > 0 {
		lay, found := s.exp.Find(frame, s.box)
		if found && s.readAt(frame, lay, reading) {
			s.misses = 0

			return
		}

		// It does not read cleanly here (a dialog in the way, or this
		// was the wrong spot): after a few tries the line is looked for
		// again.
		s.misses++

		if s.misses < s.rules.MissesToSearch {
			if !found {
				reading.ExpStatus, reading.ExpErr = valobj.LookNotFound, &valobj.ErrBarNotFound{}
			}

			return
		}

		s.box = valobj.Rect{}
		*reading = valobj.Reading{Width: reading.Width, Height: reading.Height, Repeat: reading.Repeat}
	}

	// The bottom of the window, and now and then the whole window.
	lay, found := s.exp.Find(frame, s.layout.SearchStrip(frame.Width, frame.Height))

	if !found && (!s.searchedOnce || now.Sub(s.lastWhole).Seconds() > s.rules.WholeSearchSeconds) {
		s.searchedOnce, s.lastWhole = true, now
		lay, found = s.exp.Find(frame, valobj.Rect{})
	}

	if !found {
		reading.ExpStatus, reading.ExpErr = valobj.LookNotFound, &valobj.ErrBarNotFound{}

		return
	}

	if !s.readAt(frame, lay, reading) {
		return
	}

	// Only a spot whose digits matched the game's font is remembered.
	s.box = s.spot(frame, lay)
	s.misses = 0
}

// readAt reads the line at lay into reading and is true when the reading can
// be trusted: the digits matched the game's font, and the number fits a
// level of the EXP table. A bar that shows only its percentage has no number
// to check.
func (s *Screen) readAt(frame *valobj.Frame, lay valobj.Layout, reading *valobj.Reading) bool {
	reading.Layout = lay
	reading.View = s.view(frame, lay)

	got, ok := s.exp.Read(frame, lay)
	reading.Exp = got

	if ok && !got.PercentOnly && !s.levels.Fits(got.Exp, got.Percent) {
		ok = false
	}

	if ok && (got.Percent < 0 || got.Percent > 100) {
		ok = false
	}

	if !ok {
		reading.ExpStatus, reading.ExpErr = valobj.LookUnclear, &valobj.ErrUnclear{Part: PartExp}

		return false
	}

	reading.ExpStatus, reading.ExpErr = valobj.LookOK, nil
	reading.UI, reading.FrameErr = s.checkScale(frame, got.Scale)
	reading.Finder = FinderColour

	return true
}

// trusted is true when a reading of the line can be trusted: the digits
// matched the game's font (ok), a number fits a level of the EXP table, and
// the percentage is one.
func (s *Screen) trusted(got valobj.ExpReading, ok bool) bool {
	if !ok || got.Percent < 0 || got.Percent > 100 {
		return false
	}

	return got.PercentOnly || s.levels.Fits(got.Exp, got.Percent)
}

// readShape looks for the line by its shape when the colour finder gave no
// number, and decides between the two.
//
// The shape finder's answer stands when it is a number that fits the EXP
// table. A percentage alone stands only when the colour finder saw a bar
// without a number too, or no bar at all: the shape finder missing the
// number on a normal bar (a window over its first digits) must not switch
// the tracker to estimating.
func (s *Screen) readShape(frame *valobj.Frame, now time.Time, reading *valobj.Reading) {
	if reading.ExpStatus == valobj.LookOK && !reading.Exp.PercentOnly {
		// The colour finder's number fits a level: the same digit reader
		// would read the same digits at the line the shape finder finds.
		return
	}

	colourFound := reading.ExpStatus == valobj.LookOK || reading.ExpStatus == valobj.LookUnclear
	filtered := s.filtered()
	strip := s.layout.SearchStrip(frame.Width, frame.Height)

	var lay valobj.Layout

	found, inBox, quick := false, false, false

	if !s.area.Empty() {
		if !s.within.Empty() {
			lay, found = s.exp.FindShape(frame, s.within, filtered)
		}
	} else {
		hinted := s.shapeSeen && !s.shapeSpot.Empty()

		if !colourFound && !hinted {
			// The colour finder sees no bar and there is no spot just
			// read: the strip is the slow part, so between two searches
			// only the cheap boxes where the bar should be are looked at.
			if s.shapeSearched && now.Sub(s.shapeSearchAt).Seconds() < s.rules.ShapeSearchSeconds {
				quick = true
			} else {
				s.shapeSearched, s.shapeSearchAt = true, now
			}
		}

		boxes := make([]valobj.Rect, 0, 4)
		if !s.shapeSpot.Empty() {
			boxes = append(boxes, s.shapeSpot)
		}

		boxes = append(boxes, s.exp.Spots(frame.Width, frame.Height)...)

		for i := range boxes {
			box := pixel.Clip(boxes[i], frame.Width, frame.Height)
			if box.Empty() {
				continue
			}

			if lay, found = s.exp.FindShape(frame, box, filtered); found {
				inBox = true

				break
			}
		}

		if !found && !quick && (!s.shapeStripped || now.Sub(s.shapeStripAt).Seconds() >= s.rules.ShapeStripSeconds) {
			s.shapeStripped, s.shapeStripAt = true, now
			lay, found = s.exp.FindShape(frame, strip, filtered)
		}
	}

	s.shapeSeen = found

	if !found {
		return
	}

	if reading.ExpStatus == valobj.LookOK && lay.PercentOnly && lay.Box == reading.Layout.Box {
		// The same bar without a number the colour finder read: nothing
		// to add.
		return
	}

	got, ok := s.exp.Read(frame, lay)
	ok = s.trusted(got, ok)

	if !ok && inBox && !quick {
		// A small box can judge contrast differently from the whole
		// picture: what a full search finds is read too.
		if whole, again := s.exp.FindShape(frame, strip, filtered); again {
			lay = whole
			got, ok = s.exp.Read(frame, lay)
			ok = s.trusted(got, ok)
		}
	}

	if !ok {
		return
	}

	if got.PercentOnly && colourFound && !reading.Layout.PercentOnly {
		// The colour finder sees a number on this bar: it is a normal bar
		// with something over its number, not one that shows no number.
		return
	}

	reading.Exp, reading.Layout, reading.View = got, lay, s.view(frame, lay)
	reading.ExpStatus, reading.ExpErr = valobj.LookOK, nil
	reading.UI, reading.FrameErr = s.checkScale(frame, got.Scale)
	reading.Finder = FinderShape

	// Where it was read is where it is looked for first next time.
	g := lay.GlyphHeight
	spot := around(frame, lay, s.rules.SpotLead*g, s.rules.SpotTail*g, s.rules.SpotHalfHeight*g)

	if s.shapeSpot.Empty() || moved(spot, s.shapeSpot) > s.rules.SpotMove {
		s.shapeSpot = spot
	}
}

// moved is the most any edge of a lies from the same edge of b, in pixels.
func moved(a, b valobj.Rect) int {
	return max(absInt(a.X-b.X), absInt(a.Y-b.Y), absInt(a.X+a.W-b.X-b.W), absInt(a.Y+a.H-b.Y-b.H))
}

// checkScale holds the scale the EXP digits were read at against the UI
// scales a frame this tall allows (UILayout.Candidates). The digit reader
// fits its own scale, so it reads the line whatever the frame is; the other
// readers take theirs from the frame's height and need it to be the exact
// client area. When no allowed scale is within Rules.Screen.ScaleTolerance
// the frame is not that, and the answer is *valobj.ErrFrameGeometry.
// Otherwise it is the mode of the scale that fits.
func (s *Screen) checkScale(frame *valobj.Frame, scale float64) (valobj.UIMode, error) {
	if match, ok := s.matchScale(frame.Height, scale); ok {
		return match.Mode, nil
	}

	candidates := s.layout.Candidates(frame.Height)
	nearest, off := 0.0, math.Inf(1)

	for i := range candidates {
		if d := math.Abs(scale-candidates[i].Scale) / candidates[i].Scale; d < off {
			nearest, off = candidates[i].Scale, d
		}
	}

	return valobj.UIModeUnknown, &valobj.ErrFrameGeometry{Width: frame.Width, Height: frame.Height, Scale: scale, Nearest: nearest}
}

// matchScale is the first of the UI scales a frame height pixels tall
// allows (UILayout.Candidates) that scale is within Rules.Screen.ScaleTolerance
// of. It is false when none is.
func (s *Screen) matchScale(height int, scale float64) (valobj.UIScale, bool) {
	candidates := s.layout.Candidates(height)

	for i := range candidates {
		if math.Abs(scale-candidates[i].Scale)/candidates[i].Scale <= s.rules.ScaleTolerance {
			return candidates[i], true
		}
	}

	return valobj.UIScale{}, false
}

// spot is the area the line is looked for in at the next look: its box with
// room around it.
func (s *Screen) spot(frame *valobj.Frame, lay valobj.Layout) valobj.Rect {
	g := lay.GlyphHeight

	lead := s.rules.BoxLead
	if len(lay.Exp) == 0 {
		// A bar without a number is found by its label, so the label
		// stays in the spot.
		lead = s.rules.BoxLeadPercentOnly
	}

	return around(frame, lay, lead*g, s.rules.BoxTail*g, s.rules.BoxHalfHeight*g)
}

// around is the layout's box with lead pixels to its left, tail to its
// right and half above and below its centre line, inside the frame.
func around(frame *valobj.Frame, lay valobj.Layout, lead, tail, half float64) valobj.Rect {
	x0 := max(0, int(float64(lay.Box.X)-lead))
	x1 := min(frame.Width, int(float64(lay.Box.X+lay.Box.W)+tail))
	y0 := max(0, int(lay.CenterY-half))
	y1 := min(frame.Height, int(lay.CenterY+half))

	if x1 <= x0 || y1 <= y0 {
		return valobj.Rect{}
	}

	return valobj.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// view is the picture behind "View capture": a copy of the frame around the
// line, and a box for every digit the layout found. It is nil when nothing
// of the line lies inside the frame.
func (s *Screen) view(frame *valobj.Frame, lay valobj.Layout) *valobj.CaptureView {
	g := lay.GlyphHeight
	origin := around(frame, lay, s.rules.ViewLead*g, s.rules.ViewTail*g, s.rules.ViewHalfHeight*g)

	part, ok := pixel.View(frame, origin)
	if !ok {
		return nil
	}

	view := &valobj.CaptureView{Image: pixel.Copy(part), Origin: origin, Shrink: 1}
	right := float64(lay.Box.X + lay.Box.W)

	for i := range lay.Exp {
		view.Boxes = append(view.Boxes, cellBox(lay.Exp[i], lay, origin, "exp"))
	}

	for i := range lay.Pct {
		// The percent sign right before the ']' is not a digit.
		if right-lay.Pct[i].CenterX > s.percentSign*g {
			view.Boxes = append(view.Boxes, cellBox(lay.Pct[i], lay, origin, "pct"))
		}
	}

	return view
}

// wholeView is the whole frame shrunk by a whole factor to at most width
// pixels across, each of its pixels the mean of the frame pixels it stands
// for. It is nil for an empty frame.
func wholeView(frame *valobj.Frame, width int) *valobj.CaptureView {
	if frame.Width <= 0 || frame.Height <= 0 || width <= 0 {
		return nil
	}

	k := max(1, (frame.Width+width-1)/width)
	w, h := frame.Width/k, frame.Height/k

	if w == 0 || h == 0 {
		return nil
	}

	out := pixel.NewFrame(w, h)
	out.Scale = frame.Scale / float64(k)
	n := k * k

	for y := range h {
		for x := range w {
			var b, g, r int

			for j := range k {
				at := (y*k+j)*frame.Stride + x*k*4

				for i := range k {
					b += int(frame.Pix[at+i*4])
					g += int(frame.Pix[at+i*4+1])
					r += int(frame.Pix[at+i*4+2])
				}
			}

			to := y*out.Stride + x*4
			out.Pix[to], out.Pix[to+1], out.Pix[to+2], out.Pix[to+3] = uint8(b/n), uint8(g/n), uint8(r/n), 255
		}
	}

	return &valobj.CaptureView{
		Image:  out,
		Origin: valobj.Rect{X: 0, Y: 0, W: w * k, H: h * k},
		Whole:  true,
		Shrink: k,
	}
}

// cellBox is one digit's box in a view whose top left corner is origin.
func cellBox(cell valobj.Cell, lay valobj.Layout, origin valobj.Rect, kind string) valobj.ViewBox {
	g := lay.GlyphHeight
	x0 := int(math.Round(cell.CenterX-cell.Width/2)) - origin.X
	x1 := int(math.Round(cell.CenterX+cell.Width/2)) - origin.X
	y0 := int(math.Round(lay.CenterY-g/2)) - origin.Y
	y1 := int(math.Round(lay.CenterY+g/2)) - origin.Y

	return valobj.ViewBox{Rect: valobj.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, Kind: kind}
}
