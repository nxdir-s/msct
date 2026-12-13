package domain

import (
	"math"
	"sort"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// PotionBar reads the potion bar: finds it in the keyboard's layout or the
// controller's Cross-Style cluster at any UI size, tells each slot's item by
// its icon's fingerprint against the potion table, and reads the count under
// it with the game's count glyphs. The count is read through GlyphRun.
//
// A GlyphRun keeps the cells it drew, so a PotionBar belongs to one
// goroutine.
type PotionBar struct {
	rules  PotionRules
	layout *UILayout
	icons  *potionIcons
	counts *GlyphRun
	font   *entity.GlyphFont
	// grey and integral are crop's working memory: a crop lives until the
	// next one.
	grey     []uint8
	integral []float64
}

// NewPotionBar builds the reader over the potion table
// (entity.ParsePotionTable of assets/potion_table.json) and the count font
// (assets/fonts_v2/potion_count.json).
func NewPotionBar(rules Rules, table *entity.PotionTable, font *entity.GlyphFont) *PotionBar {
	return &PotionBar{
		rules:  rules.Potion,
		layout: NewUILayout(rules),
		icons:  newPotionIcons(rules.Potion, table),
		counts: NewGlyphRun(rules, font),
		font:   font,
	}
}

// potionFit is a layout's grid placed at one shift: its score, the shift,
// and its edge scores (the keyboard: each row's mean, NaN where a slot
// leaves the picture; the controller: the mean and the weakest of its best
// cells).
type potionFit struct {
	score float64
	shift valobj.Point
	edges []float64
}

// controller is true for the controller's layout.
func controllerLayout(layout string) bool {
	return layout == valobj.LayoutController
}

// findLayouts is the layouts the finder looks for ("Always Standard" with a
// controller is the keyboard bar).
func findLayouts() []string {
	return []string{valobj.LayoutKeyboard, valobj.LayoutController}
}

// KeyboardRects is the keyboard bar's 12 slots in window pixels, shifted by
// whole pixels.
func (b *PotionBar) KeyboardRects(width, height int, scale float64, shift valobj.Point) []valobj.Rect {
	r := b.rules
	w, h := roundHalfEven(r.KeyboardW*scale), roundHalfEven(r.KeyboardH*scale)
	out := make([]valobj.Rect, 12)

	for row := range 3 {
		for col := range 4 {
			x := float64(width)/2 + (r.KeyboardX0+r.KeyboardPitchX*float64(col))*scale
			y := float64(height) + (r.KeyboardY0+r.KeyboardPitchY*float64(row))*scale
			out[row*4+col] = valobj.Rect{X: roundHalfEven(x) + shift.X, Y: roundHalfEven(y) + shift.Y, W: w, H: h}
		}
	}

	return out
}

// ControllerRects is the Cross-Style cluster's 8 cells in window pixels, by
// index.
func (b *PotionBar) ControllerRects(width, height int, scale float64, shift valobj.Point) []valobj.Rect {
	r := b.rules
	w, h := roundHalfEven(r.ControllerW*scale), roundHalfEven(r.ControllerH*scale)
	out := make([]valobj.Rect, len(r.ControllerCells))

	for i := range r.ControllerCells {
		cell := r.ControllerCells[i]
		x := float64(width)/2 + (r.ControllerX0+r.ControllerPitchX*float64(cell[1]))*scale
		y := float64(height) + (r.ControllerY0+r.ControllerStepY*float64(cell[2]))*scale
		out[cell[0]] = valobj.Rect{X: roundHalfEven(x) + shift.X, Y: roundHalfEven(y) + shift.Y, W: w, H: h}
	}

	return out
}

// rects is a layout's slots.
func (b *PotionBar) rects(layout string, width, height int, scale float64, shift valobj.Point) []valobj.Rect {
	if controllerLayout(layout) {
		return b.ControllerRects(width, height, scale, shift)
	}

	return b.KeyboardRects(width, height, scale, shift)
}

// barBox is the window area a layout's bar covers with a margin, as
// (x0, y0, x1, y1).
func (b *PotionBar) barBox(width, height int, scale, margin float64, layout string) [4]int {
	r := b.rules
	cx := float64(width) / 2

	var x0, x1, y0 float64

	if controllerLayout(layout) {
		x0 = cx + (r.ControllerX0-1)*scale - margin
		x1 = cx + (r.ControllerX0+r.ControllerPitchX*5+r.ControllerW+1)*scale + margin
		y0 = float64(height) + (r.ControllerY0-r.ControllerStepY-1)*scale - margin
	} else {
		x0 = cx + (r.KeyboardX0-1)*scale - margin
		x1 = cx + (r.KeyboardX0+r.KeyboardPitchX*3+r.KeyboardW+1)*scale + margin
		y0 = float64(height) + (r.KeyboardY0-1)*scale - margin
	}

	return [4]int{int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x1)), height}
}

// GrabBox is the part of the window to look at for the bar: round the last
// good bar's scale (either layout: the UI can flip), else round every spot a
// candidate scale could put it.
func (b *PotionBar) GrabBox(width, height int, last valobj.BarLook) valobj.Rect {
	scales := b.scalesOf(height, last)
	x0, y0, x1 := math.MaxInt, math.MaxInt, math.MinInt

	layouts := findLayouts()
	for i := range scales {
		for j := range layouts {
			box := b.barBox(width, height, scales[i], b.rules.GrabMargin, layouts[j])
			x0, y0, x1 = min(x0, box[0]), min(y0, box[1]), max(x1, box[2])
		}
	}

	x0, y0 = max(x0, 0), max(y0, 0)

	return valobj.Rect{X: x0, Y: y0, W: x1 - x0, H: height - y0}
}

// scalesOf is the last bar's scale, or every candidate's.
func (b *PotionBar) scalesOf(height int, last valobj.BarLook) []float64 {
	if last.Layout != "" {
		return []float64{last.Scale}
	}

	pairs := b.layout.Candidates(height)
	out := make([]float64, len(pairs))

	for i := range pairs {
		out[i] = pairs[i].Scale
	}

	return out
}

// potionGray is a picture's grey levels and its integral, over area of the
// window (inside the picture): sum[(y) * (w + 1) + x] is the sum of the
// pixels above and left of (x, y).
type potionGray struct {
	at   valobj.Point
	w, h int
	sum  []float64
}

// crop is the part of the picture the bars can be in at these scales, as an
// integral picture; false when it is too small.
func (b *PotionBar) crop(pic valobj.PotionPicture, scales []float64) (potionGray, bool) {
	x0, y0, x1 := math.MaxInt, math.MaxInt, math.MinInt

	layouts := findLayouts()
	for i := range scales {
		for j := range layouts {
			box := b.barBox(pic.Width, pic.Height, scales[i], b.rules.FindMargin, layouts[j])
			x0, y0, x1 = min(x0, box[0]), min(y0, box[1]), max(x1, box[2])
		}
	}

	x0, y0 = max(x0, pic.At.X), max(y0, pic.At.Y)
	x1 = min(x1, pic.At.X+pic.Frame.Width)
	y1 := min(pic.Height, pic.At.Y+pic.Frame.Height)

	if x1-x0 < 40 || y1-y0 < 40 {
		return potionGray{}, false
	}

	gray := pixel.GrayOfInto(pic.Frame, valobj.Rect{X: x0 - pic.At.X, Y: y0 - pic.At.Y, W: x1 - x0, H: y1 - y0}, b.grey)
	b.grey = gray.Pix

	n := (gray.Width + 1) * (gray.Height + 1)
	if cap(b.integral) < n {
		b.integral = make([]float64, n)
	}

	b.integral = b.integral[:n]
	clear(b.integral)

	g := potionGray{at: valobj.Point{X: x0, Y: y0}, w: gray.Width, h: gray.Height, sum: b.integral}
	stride := gray.Width + 1

	for y := range gray.Height {
		row := 0.0

		for x := range gray.Width {
			row += float64(gray.Pix[y*gray.Stride+x])
			g.sum[(y+1)*stride+x+1] = g.sum[y*stride+x+1] + row
		}
	}

	return g, true
}

// box is the sum of the integral picture's pixels in [x0, x1) x [y0, y1).
func (g *potionGray) box(x0, y0, x1, y1 int) float64 {
	s := g.w + 1

	return g.sum[y1*s+x1] - g.sum[y0*s+x1] - g.sum[y1*s+x0] + g.sum[y0*s+x0]
}

// ring is how much brighter the inside of a slot's edge is than the outside
// of it (grey levels), NaN where the ring leaves the picture. (x, y) is the
// slot's corner in the integral picture.
func (g *potionGray) ring(x, y, w, h int) float64 {
	t := max(1, roundHalfEven(float64(min(w, h))/14))
	iw, ih := g.w, g.h

	if iw < w+2*t || ih < h+2*t {
		return math.NaN()
	}

	if !(x-t >= 0 && y-t >= 0 && x+w+t <= iw && y+h+t <= ih) {
		return math.NaN()
	}

	inner := g.box(x, y+t, x+w, y+2*t) + g.box(x, y+h-2*t, x+w, y+h-t) + g.box(x+t, y, x+2*t, y+h) + g.box(x+w-2*t, y, x+w-t, y+h)
	innerN := float64(2*w*t + 2*h*t)
	outer := g.box(x-t, y-t, x+w+t, y) + g.box(x-t, y+h, x+w+t, y+h+t) + g.box(x-t, y, x, y+h) + g.box(x+w, y, x+w+t, y+h)
	outerN := float64(2*(w+2*t)*t + 2*h*t)

	return inner/innerN - outer/outerN
}

// fit is the best of a layout's grid at this scale over the shifts; false
// when no shift fits inside the picture.
func (b *PotionBar) fit(g *potionGray, width, height int, scale float64, shifts []valobj.Point, layout string) (potionFit, bool) {
	rects := b.rects(layout, width, height, scale, valobj.Point{})
	best := potionFit{score: math.Inf(-1)}
	found := false
	r := make([]float64, len(rects))

	for s := range shifts {
		for i := range rects {
			r[i] = g.ring(rects[i].X-g.at.X+shifts[s].X, rects[i].Y-g.at.Y+shifts[s].Y, rects[i].W, rects[i].H)
		}

		var (
			score float64
			edges []float64
		)

		if controllerLayout(layout) {
			top := append([]float64(nil), r...)
			for i := range top {
				if math.IsNaN(top[i]) {
					top[i] = math.Inf(-1)
				}
			}

			sort.Sort(sort.Reverse(sort.Float64Slice(top)))
			top = top[:b.rules.CellsMin]
			mean, weakest := 0.0, math.Inf(1)

			for i := range top {
				mean += top[i]
				weakest = math.Min(weakest, top[i])
			}

			mean /= float64(len(top))
			score = mean

			if math.IsNaN(mean) || math.IsInf(mean, 0) {
				score = math.Inf(-1)
			}

			edges = []float64{mean, weakest}
		} else {
			rows := make([]float64, 3)
			for row := range 3 {
				rows[row] = (r[row*4] + r[row*4+1] + r[row*4+2] + r[row*4+3]) / 4
			}

			score = (rows[1] + rows[2]) / 2
			if math.IsNaN(rows[1]) || math.IsNaN(rows[2]) {
				score = math.Inf(-1)
			}

			edges = rows
		}

		if score > best.score {
			best = potionFit{score: score, shift: shifts[s], edges: edges}
			found = true
		}
	}

	if !found || math.IsInf(best.score, 0) {
		return potionFit{}, false
	}

	return best, true
}

// accepted is true when a fit stands out enough to be the bar.
func (b *PotionBar) accepted(f potionFit, layout string) bool {
	if controllerLayout(layout) {
		return f.score >= b.rules.ControllerBarMin && f.edges[1] >= b.rules.CellMin
	}

	return f.score >= b.rules.BarMin && math.Min(f.edges[1], f.edges[2]) >= b.rules.RowMin
}

// strength is how far above its own line a fit is.
func (b *PotionBar) strength(f potionFit, layout string) float64 {
	if controllerLayout(layout) {
		return f.score / b.rules.ControllerBarMin
	}

	return f.score / b.rules.BarMin
}

// shiftsAround is every whole-pixel shift within r of (cx, cy), rows of y
// outermost.
func shiftsAround(cx, cy, r int) []valobj.Point {
	out := make([]valobj.Point, 0, (2*r+1)*(2*r+1))

	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			out = append(out, valobj.Point{X: cx + dx, Y: cy + dy})
		}
	}

	return out
}

// find is the bar, or false: the last good spot first, then every candidate
// scale in both layouts.
func (b *PotionBar) find(pic valobj.PotionPicture, hint valobj.PotionHint) (valobj.BarLook, bool) {
	last := hint.Last
	if last.Layout != valobj.LayoutKeyboard && last.Layout != valobj.LayoutController {
		last = valobj.BarLook{}
	}

	if last.Layout != "" {
		if g, ok := b.crop(pic, []float64{last.Scale}); ok {
			nominal := b.rects(last.Layout, pic.Width, pic.Height, last.Scale, valobj.Point{})[0]
			shifts := shiftsAround(last.Origin.X-nominal.X, last.Origin.Y-nominal.Y, b.rules.HintShift)

			if f, ok := b.fit(&g, pic.Width, pic.Height, last.Scale, shifts, last.Layout); ok && b.accepted(f, last.Layout) {
				return b.look(f, last.Layout, last.Mode, last.Scale, pic.Width, pic.Height), true
			}
		}
	}

	pairs := b.layout.Candidates(pic.Height)

	if hint.Mode.Scale > 0 {
		first := []valobj.UIScale{hint.Mode}
		for i := range pairs {
			if math.Abs(pairs[i].Scale-hint.Mode.Scale) > 0.01*pairs[i].Scale {
				first = append(first, pairs[i])
			}
		}

		pairs = first
	}

	scales := make([]float64, len(pairs))
	for i := range pairs {
		scales[i] = pairs[i].Scale
	}

	g, ok := b.crop(pic, scales)
	if !ok {
		return valobj.BarLook{}, false
	}

	layouts := findLayouts()
	if last.Layout != "" && last.Layout != valobj.LayoutKeyboard {
		layouts = []string{layouts[1], layouts[0]}
	}

	var (
		best     potionFit
		bestPair valobj.UIScale
		bestLay  string
	)

	bestStrength, have := 0.0, false

	for i := range pairs {
		r := b.rules.ShiftNear
		if pairs[i].Scale > b.rules.ShiftFarScale {
			r = b.rules.ShiftFar
		}

		shifts := shiftsAround(0, 0, r)

		for j := range layouts {
			f, ok := b.fit(&g, pic.Width, pic.Height, pairs[i].Scale, shifts, layouts[j])
			if !ok || !b.accepted(f, layouts[j]) {
				continue
			}

			if st := b.strength(f, layouts[j]); !have || st > bestStrength {
				best, bestPair, bestLay, bestStrength, have = f, pairs[i], layouts[j], st, true
			}
		}
	}

	if !have {
		return valobj.BarLook{}, false
	}

	return b.look(best, bestLay, bestPair.Mode, bestPair.Scale, pic.Width, pic.Height), true
}

// look is the bar a fit says: every cell of the cluster; the keyboard's top
// row only when its edges stand out.
func (b *PotionBar) look(f potionFit, layout string, mode valobj.UIMode, scale float64, width, height int) valobj.BarLook {
	rects := b.rects(layout, width, height, scale, f.shift)
	bar := valobj.BarLook{Layout: layout, Mode: mode, Scale: scale, Origin: valobj.Point{X: rects[0].X, Y: rects[0].Y}}

	first := 0
	if !controllerLayout(layout) && !(f.edges[0] >= b.rules.RowMin) {
		first = 4
	}

	for i := first; i < len(rects); i++ {
		bar.Slots = append(bar.Slots, valobj.SlotSpot{Index: i, Rect: rects[i], Controller: controllerLayout(layout)})
	}

	return bar
}

// Read is what the potion bar shows on the picture. filtered: the game's
// "Default Ratio (Filter Applied)" is on: the counts are drawn sharpened and
// the icons told by the fingerprints made for it.
func (b *PotionBar) Read(pic valobj.PotionPicture, hint valobj.PotionHint, filtered bool) valobj.PotionLook {
	look := valobj.PotionLook{Looked: true}

	if pic.Frame == nil || pic.Frame.Width == 0 || pic.Frame.Height == 0 {
		return look
	}

	bar, ok := b.find(pic, hint)
	if !ok {
		return look
	}

	look.Seen = true
	look.Bar = bar

	var runs map[int]valobj.GlyphRun
	if hint.Last.Layout == "" || hint.Last.Layout == bar.Layout {
		runs = hint.Runs
	}

	for i := range bar.Slots {
		spot := bar.Slots[i]
		rect := valobj.Rect{X: spot.Rect.X - pic.At.X, Y: spot.Rect.Y - pic.At.Y, W: spot.Rect.W, H: spot.Rect.H}

		if rect.X < 0 || rect.Y < 0 || rect.X+rect.W > pic.Frame.Width || rect.Y+rect.H > pic.Frame.Height {
			continue
		}

		item := b.icons.slot(pic.Frame, rect, spot.Controller, filtered)
		read := valobj.SlotRead{Index: spot.Index, Rect: spot.Rect, Controller: spot.Controller, Item: item.item, Kind: item.kind, Dist: item.dist}

		if item.kind == valobj.SlotConsumable {
			var prev *valobj.GlyphRun
			if run, ok := runs[spot.Index]; ok {
				prev = &run
			}

			got, ok := b.count(pic.Frame, rect, bar.Scale, spot.Controller, prev, filtered)
			count := got.n
			read.Run = got.run

			if ok && count < 1000 && item.dist > b.rules.CountIconMax {
				ok, read.Run, read.Dropped = false, valobj.GlyphRun{}, true
			}

			read.Count, read.CountRead = count, ok
			if !ok {
				read.Count = 0
			}
		}

		look.Slots = append(look.Slots, read)
	}

	return look
}

// slotCount is the number read in a slot (n) and the run to hand back to
// the next look at it, which is there even when no number is.
type slotCount struct {
	n   int
	run valobj.GlyphRun
}

// count is the number at the bottom left of a slot, and the run to hand back
// next time; false when there is none or it is not certain: a count does not
// start with 0, and the slot's right edge must be there (a window over the
// slot can hide a last digit).
func (b *PotionBar) count(f *valobj.Frame, rect valobj.Rect, scale float64, controller bool, prev *valobj.GlyphRun, filtered bool) (slotCount, bool) {
	style := "keyboard"
	if controller {
		style = "controller"
	}

	origin, ok := b.font.Styles[style]
	if !ok {
		origin = b.font.Styles["keyboard"]
	}

	spot := valobj.GlyphSpot{
		Origin:   valobj.PointF{X: float64(rect.X) + origin.Origin[0]*scale, Y: float64(rect.Y+rect.H) + origin.Origin[1]*scale},
		Spread:   b.rules.Spread,
		Scale:    scale,
		MaxChars: b.rules.MaxDigits,
		Chars:    "0123456789",
		Hint:     prev,
		Filtered: filtered,
	}

	run := b.counts.Read(f, spot)
	if run.Status != valobj.RunOK || (len(run.Text) > 1 && run.Text[0] == '0') || !b.rimVisible(f, rect, scale) {
		failed := valobj.GlyphRun{Status: run.Status}
		if run.Status == valobj.RunOK {
			failed.Status = valobj.RunUnsure
		}

		return slotCount{run: failed}, false
	}

	n := 0
	for i := range len(run.Text) {
		n = n*10 + int(run.Text[i]-'0')
	}

	return slotCount{n: n, run: run}, true
}

// rimVisible is true when the slot's right edge is there: its plate lighter
// than what lies right of it by RimMin.
func (b *PotionBar) rimVisible(f *valobj.Frame, rect valobj.Rect, scale float64) bool {
	x, y, w, h := float64(rect.X), float64(rect.Y), float64(rect.W), float64(rect.H)
	x0, x1 := roundHalfEven(x+w-3.5*scale), roundHalfEven(x+w-1.5*scale)
	x2, x3 := roundHalfEven(x+w+0.5*scale), roundHalfEven(x+w+2.5*scale)
	y0, y1 := roundHalfEven(y+0.25*h), roundHalfEven(y+0.75*h)

	if x0 < 0 || y0 < 0 || x3 > f.Width || y1 > f.Height || x1 <= x0 || x3 <= x2 || y1 <= y0 {
		return false
	}

	return frameMean(f, x0, x1, y0, y1)-frameMean(f, x2, x3, y0, y1) >= b.rules.RimMin
}

// frameMean is the mean of every channel of f over [x0, x1) x [y0, y1).
func frameMean(f *valobj.Frame, x0, x1, y0, y1 int) float64 {
	sum := 0.0

	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			p := f.Pix[y*f.Stride+x*4:]
			sum += float64(p[0]) + float64(p[1]) + float64(p[2])
		}
	}

	return sum / float64(3*(x1-x0)*(y1-y0))
}

// BarFromLook is the bar a look came from, to hand back as the next hint;
// false when no bar was seen.
func (b *PotionBar) BarFromLook(look valobj.PotionLook, width, height int) (valobj.BarLook, bool) {
	if !look.Seen || len(look.Slots) == 0 || (look.Bar.Layout != valobj.LayoutKeyboard && look.Bar.Layout != valobj.LayoutController) {
		return valobj.BarLook{}, false
	}

	first := look.Slots[0]
	nominal := b.rects(look.Bar.Layout, width, height, look.Bar.Scale, valobj.Point{})
	shift := valobj.Point{X: first.Rect.X - nominal[first.Index].X, Y: first.Rect.Y - nominal[first.Index].Y}
	rects := b.rects(look.Bar.Layout, width, height, look.Bar.Scale, shift)

	bar := valobj.BarLook{Layout: look.Bar.Layout, Mode: look.Bar.Mode, Scale: look.Bar.Scale, Origin: valobj.Point{X: rects[0].X, Y: rects[0].Y}}
	for i := range look.Slots {
		s := look.Slots[i]
		bar.Slots = append(bar.Slots, valobj.SlotSpot{Index: s.Index, Rect: s.Rect, Controller: s.Controller})
	}

	return bar, true
}
