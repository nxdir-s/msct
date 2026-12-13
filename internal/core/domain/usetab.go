package domain

import (
	"math"
	"sort"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// UseTab reads the throwing stars in the inventory's Use tab: it places the
// slot grid from the inventory's mesos box, which the mesos part has just
// read, makes sure the Use tab is the open one and the grid is scrolled to
// the top, tells each slot's icon against the star table, and reads the
// count of every star slot with the potion counts' glyphs. It never
// guesses: a slot it cannot tell, or a star count it cannot read, makes the
// whole look unclear.
//
// It reads the picture the look reads (thinned already when the capture's
// pixels are repeated) and does not thin again. A GlyphRun keeps the cells
// it drew, and the reader keeps each slot's last count as the next read's
// hint, so a UseTab belongs to one goroutine. It implements
// ports.StarReader.
type UseTab struct {
	rules  StarRules
	icons  *iconPrints
	table  *entity.StarTable
	prints []starPrint
	counts *GlyphRun
	font   *entity.GlyphFont
	// runs is the count read at each slot at the last look, with the slot
	// it was read in, tried first the next time.
	runs map[int]starRun
}

// starRun is a count read in a slot, kept as the next read's hint.
type starRun struct {
	rect valobj.Rect
	run  valobj.GlyphRun
}

// starPrint is a star table item as the icon prints take it: it has no
// drawing, only rows of fingerprints, those seen on real slots and those
// made from its icon (Reference) together: plain is for a picture without
// the game's filter, filtered for one with it (the filtered seen prints, or
// the plain ones where it has none).
type starPrint struct {
	plain    [][]float32
	filtered [][]float32
}

// newStarPrint is item's rows as the icon prints take them.
func newStarPrint(item *entity.StarItem) starPrint {
	made := item.SeenFiltered
	if len(made) == 0 {
		made = item.Seen
	}

	return starPrint{
		plain:    concatRows(item.Seen, item.Reference),
		filtered: concatRows(made, item.Reference),
	}
}

// concatRows is a's rows, then b's, in a new slice.
func concatRows(a, b [][]float32) [][]float32 {
	out := make([][]float32, 0, len(a)+len(b))
	out = append(out, a...)

	return append(out, b...)
}

// drawn is nothing: the star table keeps no drawings.
func (p starPrint) drawn(bool) []float32 {
	return nil
}

// seenRows is the item's fingerprints, seen and made from its icon:
// filtered, those for the game's filter.
func (p starPrint) seenRows(_, filtered bool) [][]float32 {
	if filtered {
		return p.filtered
	}

	return p.plain
}

// starIconRules is the fingerprint the Use tab's slots are told by.
func starIconRules(r StarRules) iconRules {
	return iconRules{
		Size:     r.Size,
		Inset:    r.Inset,
		DigitY:   r.DigitY,
		DigitX:   r.DigitX,
		SatMin:   r.SatMin,
		ValMin:   r.ValMin,
		HueBins:  r.HueBins,
		BandCols: r.BandCols,
		Shrink:   r.Shrink,

		BackShare:           r.BackShare,
		RingShare:           r.RingShare,
		ControllerRingShare: r.RingShare,
		EmptyInk:            r.EmptyInk,

		WeightColour: r.WeightColour,
		WeightGrey:   r.WeightGrey,
		WeightShape:  r.WeightShape,
	}
}

// NewUseTab builds the reader over the star table
// (entity.ParseStarTable of assets/star_table.json) and the count font
// (assets/fonts_v2/potion_count.json, whose "inventory" style places the
// count in a slot).
func NewUseTab(rules Rules, table *entity.StarTable, font *entity.GlyphFont) *UseTab {
	counts := rules
	counts.Glyph.Agree = rules.Stars.CountAgree

	u := &UseTab{
		rules:  rules.Stars,
		icons:  newIconPrints(starIconRules(rules.Stars)),
		table:  table,
		counts: NewGlyphRun(counts, font),
		font:   font,
		runs:   map[int]starRun{},
	}

	u.prints = make([]starPrint, len(table.Items))
	for i := range table.Items {
		u.prints[i] = newStarPrint(&table.Items[i])
	}

	return u
}

// Why a Use tab look has no answer (valobj.StarLook.Why).
const (
	starWhyBox      string = "not the inventory's mesos box"
	starWhyGrid     string = "no Use grid where the mesos box puts it"
	starWhyTab      string = "another tab is open"
	starWhyScrolled string = "the grid is scrolled"
	starWhySlot     string = "a slot cannot be told"
	starWhyCount    string = "a star count cannot be read"
)

// Read is the stars the Use grid shows. box is the inventory's mesos box as
// this look read it, in frame pixels. filtered: the game's "Default Ratio
// (Filter Applied)" is on.
func (u *UseTab) Read(frame *valobj.Frame, box valobj.MesosSpot, filtered bool) valobj.StarLook {
	if frame == nil || box.LineWidth != u.rules.LineWidth || box.Scale <= 0 {
		return valobj.StarLook{Status: valobj.LookNotFound, Why: starWhyBox}
	}

	grid, ok := u.Grid(frame, box)
	if !ok {
		return valobj.StarLook{Status: valobj.LookNotFound, Why: starWhyGrid}
	}

	scale, origin := box.Scale, grid.Origin

	if !u.share(frame, origin, scale, u.rules.Tab, u.rules.TabShare, u.tabPink) {
		return valobj.StarLook{Status: valobj.LookNotFound, Why: starWhyTab}
	}

	if !u.share(frame, origin, scale, u.rules.Thumb, u.rules.ThumbShare, u.thumbBlue) {
		return valobj.StarLook{Status: valobj.LookNotFound, Why: starWhyScrolled}
	}

	// The grid and a margin for the counts, its colours brought to the
	// table's: every slot is read on it.
	part, ok := u.lit(frame, origin, scale, grid.Gain)
	if !ok {
		return valobj.StarLook{Status: valobj.LookNotFound, Why: starWhyGrid}
	}

	lit, at := part.frame, part.at

	shift := valobj.PointF{X: float64(at.X), Y: float64(at.Y)}
	look := valobj.StarLook{Status: valobj.LookOK}
	runs := map[int]starRun{}

	for i := range u.rules.Columns * u.rules.Rows {
		plate := u.plate(origin, scale, i)
		plate = valobj.PointF{X: plate.X - shift.X, Y: plate.Y - shift.Y}
		rect := u.SlotRect(valobj.PointF{X: origin.X - shift.X, Y: origin.Y - shift.Y}, scale, i)
		whole := valobj.Rect{X: rect.X + at.X, Y: rect.Y + at.Y, W: rect.W, H: rect.H}

		match, sure := u.match(lit, rect, scale, filtered)
		if !sure {
			u.runs = runs

			return valobj.StarLook{Status: valobj.LookUnclear, Why: starWhySlot}
		}

		if match.Index < 0 {
			continue
		}

		var hint *valobj.GlyphRun
		if last, ok := u.runs[i]; ok && last.rect == whole {
			moved := last.run
			moved.Corner = valobj.PointF{X: moved.Corner.X - shift.X, Y: moved.Corner.Y - shift.Y}
			hint = &moved
		}

		got, ok := u.count(lit, plate, rect, scale, hint, filtered)
		if !ok {
			u.runs = runs

			return valobj.StarLook{Status: valobj.LookUnclear, Why: starWhyCount}
		}

		kept := got.run
		kept.Corner = valobj.PointF{X: kept.Corner.X + shift.X, Y: kept.Corner.Y + shift.Y}
		runs[i] = starRun{rect: whole, run: kept}
		look.Slots = append(look.Slots, valobj.StarSlot{Index: i, Rect: whole, Kind: u.table.Items[match.Index].Name, Count: got.n})
		look.Total += got.n
	}

	u.runs = runs

	return look
}

// litGrid is a copy of the part of a frame the grid covers, its colours
// brought to the table's, and where that part lies in the frame.
type litGrid struct {
	frame *valobj.Frame
	at    valobj.Point
}

// lit is the part of the frame the grid whose first plate's top left is
// origin covers, with a margin for the counts drawn a little out of their
// plates, its colours multiplied by gain; false when the grid leaves the
// picture.
func (u *UseTab) lit(frame *valobj.Frame, origin valobj.PointF, scale, gain float64) (litGrid, bool) {
	r := u.rules
	pad := (r.Spread + 2) * scale
	x0, y0 := int(math.Floor(origin.X-pad)), int(math.Floor(origin.Y-pad))
	x1 := int(math.Ceil(origin.X + (float64(r.Columns-1)*r.PitchX+r.PitchX)*scale + pad))
	y1 := int(math.Ceil(origin.Y + (float64(r.Rows-1)*r.PitchY+r.SlotH)*scale + pad))

	if x0 < 0 || y0 < 0 || x1 > frame.Width || y1 > frame.Height {
		return litGrid{}, false
	}

	out, ok := brightened(frame, valobj.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, gain)

	return litGrid{frame: out, at: valobj.Point{X: x0, Y: y0}}, ok
}

// brightened is a copy of area of the frame with every colour multiplied by
// gain; false when area leaves the picture.
func brightened(frame *valobj.Frame, area valobj.Rect, gain float64) (*valobj.Frame, bool) {
	if area.X < 0 || area.Y < 0 || area.X+area.W > frame.Width || area.Y+area.H > frame.Height {
		return nil, false
	}

	part, ok := pixel.View(frame, area)
	if !ok {
		return nil, false
	}

	var levels [256]uint8
	for v := range levels {
		levels[v] = uint8(min(255, math.Round(float64(v)*gain)))
	}

	out := pixel.NewFrame(part.Width, part.Height)

	for y := range part.Height {
		src := part.Pix[y*part.Stride : y*part.Stride+part.Width*4]
		dst := out.Pix[y*out.Stride : y*out.Stride+part.Width*4]

		for x := 0; x < len(src); x += 4 {
			dst[x], dst[x+1], dst[x+2], dst[x+3] = levels[src[x]], levels[src[x+1]], levels[src[x+2]], 0xff
		}
	}

	return out, true
}

// UseGrid is where the Use grid is in a frame: the top left corner of its
// first plate, in frame pixels, and the gain that brings the picture's
// colours to the ones the fingerprints were measured at (the gutters'
// grey, GutterWhite, over theirs: a capture can be darker all over).
type UseGrid struct {
	Origin valobj.PointF
	Gain   float64
}

// Grid is where the grid is: where the mesos box puts it, moved to where the
// gutters are; false when there are no gutters near there.
func (u *UseTab) Grid(frame *valobj.Frame, box valobj.MesosSpot) (UseGrid, bool) {
	r := u.rules
	scale := box.Scale
	x0 := float64(box.Rect.X) + r.GridX*scale
	y0 := float64(box.Rect.Y) + r.GridY*scale
	reach := int(math.Ceil(r.Snap * scale))

	bestX, columns := u.snap(frame, x0, y0, scale, reach, true)
	bestY, rows := u.snap(frame, x0+float64(bestX), y0, scale, reach, false)

	if !columns || !rows {
		return UseGrid{}, false
	}

	origin := valobj.PointF{X: x0 + float64(bestX), Y: y0 + float64(bestY)}

	white, ok := u.gutterWhite(frame, origin, scale)
	if !ok {
		return UseGrid{}, false
	}

	return UseGrid{Origin: origin, Gain: r.GutterWhite / white}, true
}

// gutterWhite is the grey of the gutters between the columns: the median
// of their centre lines' pixels, which the selection frame round a slot
// does not move.
func (u *UseTab) gutterWhite(frame *valobj.Frame, origin valobj.PointF, scale float64) (float64, bool) {
	r := u.rules
	y0 := roundHalfEven(origin.Y)
	y1 := roundHalfEven(origin.Y + (float64(r.Rows-1)*r.PitchY+r.SlotH)*scale)

	var greys []float64

	for k := range r.Columns {
		x := roundHalfEven(origin.X + (float64(k)*r.PitchX+r.GutterX)*scale)

		for y := y0; y < y1; y++ {
			if x < 0 || y < 0 || x >= frame.Width || y >= frame.Height {
				continue
			}

			px := frame.Pix[y*frame.Stride+x*4:]
			greys = append(greys, (float64(px[0])+float64(px[1])+float64(px[2]))/3)
		}
	}

	if len(greys) == 0 {
		return 0, false
	}

	sort.Float64s(greys)
	white := greys[len(greys)/2]

	return white, white >= r.GutterMin
}

// snap is the whole-pixel shift, within reach, that puts the gutters
// between the columns (across true) or the rows where the picture is
// lightest, and whether the gutters there stand out from the plates.
func (u *UseTab) snap(frame *valobj.Frame, x0, y0, scale float64, reach int, across bool) (int, bool) {
	best, most := 0, gutterLight{light: math.Inf(-1)}

	for d := -reach; d <= reach; d++ {
		got, ok := u.gutters(frame, x0, y0, scale, float64(d), across)
		if ok && got.light > most.light {
			best, most = d, got
		}
	}

	return best, most.light >= u.rules.GutterMin && most.lead >= u.rules.GutterLead
}

// gutterLight is how light the gutters are where a grid puts them, and how
// much lighter than the plates' last line before them.
type gutterLight struct {
	light float64
	lead  float64
}

// gutters is how light the gutters between the columns (across) or the
// rows are with the grid shifted by d pixels: the mean of every pixel where
// a gutter should be, from one plate's edge to the next plate, so that a
// grid one pixel off loses a gutter column to a plate's. False where they
// leave the picture.
func (u *UseTab) gutters(frame *valobj.Frame, x0, y0, scale, d float64, across bool) (gutterLight, bool) {
	r := u.rules
	n, pitch, size := r.Columns, r.PitchX, r.SlotW
	start, span0, span1 := x0, y0, y0+(float64(r.Rows-1)*r.PitchY+r.SlotH)*scale

	if !across {
		n, pitch, size = r.Rows-1, r.PitchY, r.SlotH
		start, span0, span1 = y0, x0, x0+(float64(r.Columns-1)*r.PitchX+r.SlotW)*scale
	}

	a0, a1 := roundHalfEven(span0), roundHalfEven(span1)
	light, plate := 0.0, 0.0

	for k := range n {
		at := start + d + float64(k)*pitch*scale
		g0, g1 := roundHalfEven(at+size*scale), roundHalfEven(at+pitch*scale)
		edge := roundHalfEven(at + (size-1)*scale)
		g1 = max(g1, g0+1)

		var (
			g, p float64
			ok   bool
		)

		if across {
			g, ok = meanBox(frame, g0, g1, a0, a1)
			p, _ = meanBox(frame, edge, edge+1, a0, a1)
		} else {
			g, ok = meanBox(frame, a0, a1, g0, g1)
			p, _ = meanBox(frame, a0, a1, edge, edge+1)
		}

		if !ok {
			return gutterLight{}, false
		}

		light += g
		plate += p
	}

	return gutterLight{light: light / float64(n), lead: (light - plate) / float64(n)}, true
}

// meanBox is the mean of every channel of f over [x0, x1) x [y0, y1);
// false when that leaves the picture or is empty.
func meanBox(f *valobj.Frame, x0, x1, y0, y1 int) (float64, bool) {
	if x0 < 0 || y0 < 0 || x1 > f.Width || y1 > f.Height || x1 <= x0 || y1 <= y0 {
		return 0, false
	}

	return frameMean(f, x0, x1, y0, y1), true
}

// plate is the top left corner of slot i's plate in the grid whose first
// plate's top left is origin, in frame pixels.
func (u *UseTab) plate(origin valobj.PointF, scale float64, i int) valobj.PointF {
	r := u.rules
	col, row := i%r.Columns, i/r.Columns

	return valobj.PointF{X: origin.X + float64(col)*r.PitchX*scale, Y: origin.Y + float64(row)*r.PitchY*scale}
}

// SlotRect is slot i's plate in the grid whose first plate's top left is
// origin, in whole frame pixels.
func (u *UseTab) SlotRect(origin valobj.PointF, scale float64, i int) valobj.Rect {
	at := u.plate(origin, scale, i)

	return valobj.Rect{X: roundHalfEven(at.X), Y: roundHalfEven(at.Y), W: roundHalfEven(u.rules.SlotW * scale), H: roundHalfEven(u.rules.SlotH * scale)}
}

// share is true when at least need of area (x0, y0, x1, y1, design pixels
// from origin) passes test.
func (u *UseTab) share(frame *valobj.Frame, origin valobj.PointF, scale float64, area [4]float64, need float64, test func(px []uint8) bool) bool {
	x0, y0 := roundHalfEven(origin.X+area[0]*scale), roundHalfEven(origin.Y+area[1]*scale)
	x1, y1 := roundHalfEven(origin.X+area[2]*scale), roundHalfEven(origin.Y+area[3]*scale)

	if x0 < 0 || y0 < 0 || x1 > frame.Width || y1 > frame.Height || x1 <= x0 || y1 <= y0 {
		return false
	}

	hits := 0

	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if test(frame.Pix[y*frame.Stride+x*4:]) {
				hits++
			}
		}
	}

	return float64(hits) >= need*float64((x1-x0)*(y1-y0))
}

// tabPink is true for the active tab's pink-red (pixels are blue, green,
// red).
func (u *UseTab) tabPink(px []uint8) bool {
	g, r := float64(px[1]), float64(px[2])

	return r >= u.rules.TabRed && r-g >= u.rules.TabLead
}

// thumbBlue is true for the scroll thumb's blue.
func (u *UseTab) thumbBlue(px []uint8) bool {
	b, r := float64(px[0]), float64(px[2])

	return b-r >= u.rules.ThumbLead
}

// StarMatch is what a slot's icon was taken for: Index is the star table's
// star it is (-1 for no star), Star how far it is from the nearest star
// and Decoy from the nearest decoy (+Inf with none), Empty true for a bare
// slot.
type StarMatch struct {
	Index int
	Star  float64
	Decoy float64
	Empty bool
}

// Match tells a slot's icon against the star table: a star when it is
// StarMax close to one and a decoy is Lead farther; no star when it is
// StarFar from every star, or a bare slot; false when it is neither, or no
// fingerprint can be made (something covers the slot). gain is the grid's.
func (u *UseTab) Match(frame *valobj.Frame, rect valobj.Rect, scale, gain float64, filtered bool) (StarMatch, bool) {
	lit, ok := brightened(frame, rect, gain)
	if !ok {
		return StarMatch{Index: -1, Star: math.Inf(1), Decoy: math.Inf(1)}, false
	}

	return u.match(lit, valobj.Rect{W: rect.W, H: rect.H}, scale, filtered)
}

// match is Match on a picture whose colours are the table's already.
func (u *UseTab) match(lit *valobj.Frame, rect valobj.Rect, scale float64, filtered bool) (StarMatch, bool) {
	vec, ok := u.printOf(lit, rect, scale)
	if !ok {
		if vec.empty {
			return StarMatch{Index: -1, Star: math.Inf(1), Decoy: math.Inf(1), Empty: true}, true
		}

		return StarMatch{Index: -1, Star: math.Inf(1), Decoy: math.Inf(1)}, false
	}

	m := StarMatch{Index: -1, Star: math.Inf(1), Decoy: math.Inf(1)}
	nearest := -1

	for k := range u.prints {
		d := float64(u.icons.nearest(vec.fp, u.prints[k], false, filtered))

		switch u.table.Items[k].Kind {
		case entity.StarThrowing:
			if d < m.Star {
				m.Star, nearest = d, k
			}
		default:
			m.Decoy = min(m.Decoy, d)
		}
	}

	r := u.rules

	switch {
	case m.Star <= r.StarMax && m.Decoy-m.Star >= r.Lead:
		m.Index = nearest

		return m, true
	case m.Star > r.StarFar:
		return m, true
	default:
		return m, false
	}
}

// Print is a slot's fingerprint, its colours brought to the table's by
// gain first; false for a bare slot or something that is no slot
// (covered). It is what the star table's fingerprints are measured with.
func (u *UseTab) Print(frame *valobj.Frame, rect valobj.Rect, scale, gain float64) ([]float32, bool) {
	lit, ok := brightened(frame, rect, gain)
	if !ok {
		return nil, false
	}

	printed, ok := u.printOf(lit, valobj.Rect{W: rect.W, H: rect.H}, scale)

	return printed.fp, ok
}

// printOf is the fingerprint of the plate at rect of a picture whose
// colours are the table's already. The corner where the selection frame
// round a slot puts its marker is painted over with the plate's colour
// first, on every slot alike, so that a selected slot's icon is told as
// any other (Inset cuts the frame's sides off).
func (u *UseTab) printOf(lit *valobj.Frame, rect valobj.Rect, scale float64) (slotPrint, bool) {
	part, ok := pixel.View(lit, rect)
	if !ok || rect.X < 0 || rect.Y < 0 || rect.X+rect.W > lit.Width || rect.Y+rect.H > lit.Height {
		return slotPrint{}, false
	}

	plate := pixel.Copy(part)
	reach := u.rules.Marker * scale
	colour := u.rules.Plate

	for y := range plate.Height {
		for x := range plate.Width {
			if float64(x)+float64(y) >= reach {
				break
			}

			px := plate.Pix[y*plate.Stride+x*4:]
			px[0], px[1], px[2] = colour[0], colour[1], colour[2]
		}
	}

	return u.icons.fingerprint(plate, valobj.Rect{W: rect.W, H: rect.H}, false, false)
}

// count is the number at the bottom left of a star slot whose plate's top
// left is at (rect is the same in whole pixels), and the run to hand back
// next time; false when there is none or it is not certain: a
// count other than 0 does not start with 0, and the plate's right edge must
// be there (a window over the slot can hide a last digit).
func (u *UseTab) count(frame *valobj.Frame, at valobj.PointF, rect valobj.Rect, scale float64, hint *valobj.GlyphRun, filtered bool) (slotCount, bool) {
	style := u.font.Styles["inventory"]

	spot := valobj.GlyphSpot{
		Origin:   valobj.PointF{X: at.X + style.Origin[0]*scale, Y: at.Y + (u.rules.SlotH+style.Origin[1])*scale},
		Spread:   u.rules.Spread,
		Scale:    scale,
		MaxChars: u.rules.MaxDigits,
		Chars:    "0123456789",
		Hint:     hint,
		Filtered: filtered,
	}

	run := u.counts.Read(frame, spot)
	if run.Status != valobj.RunOK || (len(run.Text) > 1 && run.Text[0] == '0') || !u.rimVisible(frame, rect, scale) {
		return slotCount{}, false
	}

	n := 0
	for i := range len(run.Text) {
		n = n*10 + int(run.Text[i]-'0')
	}

	return slotCount{n: n, run: run}, true
}

// rimVisible is true when the plate's right edge is there: the lightest
// column of the gutter right of it light, and the plate's last columns
// darker than it by RimMin (ink on the plate only makes them darker). The
// lightest column, because the selection frame round the next slot lies in
// that gutter too. A window over the slot's right side, which could hide a
// last digit, is neither.
func (u *UseTab) rimVisible(f *valobj.Frame, rect valobj.Rect, scale float64) bool {
	r := u.rules
	x, y, w, h := float64(rect.X), float64(rect.Y), float64(rect.W), float64(rect.H)
	x0, x1 := roundHalfEven(x+w-3.0*scale), roundHalfEven(x+w-1.0*scale)
	g0, g1 := roundHalfEven(x+r.SlotW*scale+0.5), roundHalfEven(x+r.PitchX*scale-0.5)
	y0, y1 := roundHalfEven(y+0.1*h), roundHalfEven(y+0.9*h)

	plate, ok := meanBox(f, x0, x1, y0, y1)
	if !ok {
		return false
	}

	gap := math.Inf(-1)

	for c := g0; c < max(g1, g0+1); c++ {
		if light, ok := meanBox(f, c, c+1, y0, y1); ok {
			gap = max(gap, light)
		}
	}

	return gap >= r.GutterMin && gap-plate >= r.RimMin
}
