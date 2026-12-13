package domain

import (
	"math"
	"sort"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// PartyBars counts the members of the game's party list by the exact shape
// of their HP-bar frames, at any UI size. It never reads text: the names are
// not looked at, kept or compared. The frame is drawn as the game draws it
// (partyshape.go), and at the UI scales where the frame is too thin to draw
// it falls back on the colour count (ColourCount).
//
// A look:
//
//  1. Find. A cheap first pass looks for the top edge of a bar: a dark run
//     with the light rim right under it, as long as a rim, with the bottom
//     edge at the right distance. Each such spot is checked exactly: the
//     frame is drawn as the game draws it at this scale and sub-pixel
//     position, and nearly every pixel that is surely frame or rim must
//     agree. The last good scale and the EXP bar's are tried first; the
//     last list's place is searched first, the whole frame only when that
//     finds nothing.
//  2. Count. The bars must stand in one column at the exact row pitch, the
//     panel's top line above the first row and bottom line below the last
//     must be seen, and nothing pure black may lie over the column. A gap,
//     a stray bar, more than six, a cover: unclear.
//  3. Hold. After a party of two or more an unclear look keeps the count
//     (held), and so does a look with no list, until HoldLooks of those in
//     a row.
//
// The state travels in the last PartyLook, which the caller hands back;
// PartyBars keeps only drawings and working memory, and is used by one
// goroutine.
type PartyBars struct {
	rules  PartyRules
	layout *UILayout
	paint  *partyPainter

	// Working memory, kept between looks so a look allocates little: the
	// picture's V, the first pass's marks and runs (the look's and the
	// side search's), the spots and their starts, endsDark's columns, and
	// the colour count's mask and labelling.
	val      []uint8
	marks    []bool
	runs     []partyRun
	sideRuns []partyRun
	spotsAt  [][2]float64
	starts   []float64
	ends     partyEnds
	mask     []uint8
	work     pixel.Work
}

// partyEnds is endsDark's working memory.
type partyEnds struct {
	out, ok, dark, near []bool
	left, right         []int
}

// NewPartyBars builds the reader for shape (entity.ParsePartyShape over
// assets/party_shapes.json).
func NewPartyBars(rules Rules, shape *entity.PartyShape) *PartyBars {
	return &PartyBars{rules: rules.Party, layout: NewUILayout(rules), paint: newPartyPainter(rules.Party, shape)}
}

// partyScale is one UI scale to try and the ways it may be drawn, the most
// likely first (true: block for block).
type partyScale struct {
	scale  float64
	blocks []bool
}

// partyRun is a dark-over-light run: its last dark row, and its columns
// [x0, x1).
type partyRun struct {
	y, x0, x1 int
}

// partyFit is a drawing placed on the picture: how well it agrees, where,
// which way it is drawn, and its mean error.
type partyFit struct {
	agree, judged int
	ox, oy        float64
	block         bool
	err           float64
}

// partyBar is a bar found: where its top left design pixel is, how well the
// drawing explains it, and which way it is drawn.
type partyBar struct {
	ox, oy float64
	share  float64
	block  bool
}

// partyAnswer is what a look at part of the picture says: a count, or
// unclear (something list-like), or nothing like a list.
type partyAnswer struct {
	count   int
	unclear bool
	box     valobj.Rect
	scale   float64
}

// Read is the party size on frame (the game window). hint is the UI size the
// EXP digit height says is set (Scale zero for none), last the look before
// (the zero PartyLook for none), filtered true while the game's "Default
// Ratio (Filter Applied)" is on: a blended frame pixel may then be darker or
// lighter than drawn.
func (p *PartyBars) Read(frame *valobj.Frame, hint valobj.UIScale, last valobj.PartyLook, filtered bool) valobj.PartyLook {
	val := partyValue(frame, p.val)
	p.val = val.Pix
	scales := p.scales(frame.Height, hint, last)

	prev := 0
	if (last.Status == valobj.LookOK || last.Status == valobj.LookHeld) && last.Count >= 2 {
		prev = last.Count
	}

	gone := last.Gone

	var ans partyAnswer

	found := false

	if region, ok := p.region(last, frame); ok {
		ans, found = p.look(frame, val, scales, region, true, filtered)
	}

	if !found {
		ans, found = p.look(frame, val, scales, valobj.Rect{W: frame.Width, H: frame.Height}, false, filtered)
	}

	if found && !ans.unclear {
		return valobj.PartyLook{Count: ans.count, Status: valobj.LookOK, Scale: ans.scale, Box: ans.box}
	}

	scale := ans.scale
	if scale == 0 {
		scale = last.Scale
	}

	if found {
		if prev > 0 {
			return valobj.PartyLook{Count: prev, Status: valobj.LookHeld, Scale: scale, Box: ans.box, Gone: gone}
		}

		return valobj.PartyLook{Status: valobj.LookUnclear, Scale: scale, Box: ans.box}
	}

	if prev > 0 && gone+1 < p.rules.HoldLooks {
		return valobj.PartyLook{Count: prev, Status: valobj.LookHeld, Scale: scale, Gone: gone + 1}
	}

	return valobj.PartyLook{Count: 1, Status: valobj.LookOK}
}

// Weak is true for a UI scale whose frame is too thin for the shape reader
// to tell "no list".
func (p *PartyBars) Weak(scale float64) bool {
	return scale >= p.rules.WeakLow && scale < p.rules.WeakHigh
}

// partyValue is every pixel's V (the largest channel), as
// cv2.cvtColor(bgr, COLOR_BGR2HSV)[..., 2] gives it, in the memory of pix
// when pix can hold it.
func partyValue(f *valobj.Frame, pix []uint8) valobj.Gray {
	out := pixel.GrayIn(pix, f.Width, f.Height)

	for y := range f.Height {
		src := f.Pix[y*f.Stride:]
		dst := out.Pix[y*out.Stride : y*out.Stride+f.Width]

		for x := range dst {
			dst[x] = max(src[x*4], src[x*4+1], src[x*4+2])
		}
	}

	return out
}

// scales is the UI scales to try, the most likely first: where the list was
// last time, what the EXP bar says, the window's candidates. A whole step
// may be copied block for block or smoothed; with UI Size "Ideal" block for
// block is tried first.
func (p *PartyBars) scales(height int, hint valobj.UIScale, last valobj.PartyLook) []partyScale {
	var order []float64

	if last.Scale > 0 {
		order = append(order, last.Scale)
	}

	if hint.Scale > 0 {
		order = append(order, hint.Scale)
	}

	candidates := p.layout.Candidates(height)
	for i := range candidates {
		order = append(order, candidates[i].Scale)
	}

	var out []partyScale

	for i := range order {
		same := false

		for j := range out {
			if math.Abs(order[i]-out[j].scale) <= p.layout.rules.SameScale*out[j].scale {
				same = true

				break
			}
		}

		if same {
			continue
		}

		blocks := glyphDrawings(order[i], 0.01)
		if hint.Mode == valobj.UIModeIdeal && len(blocks) == 2 {
			blocks = []bool{blocks[1], blocks[0]}
		}

		out = append(out, partyScale{scale: order[i], blocks: blocks})
	}

	return out
}

// darkFor and brightFor are the first pass's thresholds at scale s: a line
// under two pixels thick is smeared, so they loosen.
func (p *PartyBars) darkFor(s float64) int {
	if math.Abs(s-1.0) < 0.01 {
		return p.rules.Dark
	}

	return max(p.rules.Dark, int(255*p.rules.LooseShare/s))
}

func (p *PartyBars) brightFor(s float64) int {
	if math.Abs(s-1.0) < 0.01 {
		return p.rules.Bright
	}

	return min(p.rules.Bright, int(255*(1-p.rules.LooseShare/s)*p.rules.BrightShare))
}

// topRuns is the runs of at least minLen pixels where a dark pixel has a
// light one one or two rows under it, in area of val: a bar's top edge over
// its rim. The runs are in val's coordinates, appended to out[:0]; marks is
// working memory of at least area.W.
func topRuns(val valobj.Gray, area valobj.Rect, minLen, dark, bright int, marks []bool, out []partyRun) []partyRun {
	out = out[:0]
	t := marks[:area.W]

	for y := area.Y; y < area.Y+area.H-2; y++ {
		row := val.Pix[y*val.Stride+area.X : y*val.Stride+area.X+area.W]
		n := 0

		for x := range row {
			if int(row[x]) < dark {
				n++
			}
		}

		if n < minLen {
			continue
		}

		one := val.Pix[(y+1)*val.Stride+area.X : (y+1)*val.Stride+area.X+area.W]
		two := val.Pix[(y+2)*val.Stride+area.X : (y+2)*val.Stride+area.X+area.W]
		one, two, t = one[:len(row)], two[:len(row)], t[:len(row)]
		n = 0

		for x := range row {
			mark := int(row[x]) < dark && int(max(one[x], two[x])) >= bright
			t[x] = mark

			if mark {
				n++
			}
		}

		if n < minLen {
			continue
		}

		// An erosion by a 1 x minLen line anchored at its left end: x
		// stays when t holds from x to x + minLen - 1.
		run := 0

		for x := area.W - 1; x >= 0; x-- {
			if t[x] {
				run++
			} else {
				run = 0
			}

			t[x] = run >= minLen
		}

		for x := 0; x < area.W; {
			if !t[x] {
				x++

				continue
			}

			start := x
			for x < area.W && t[x] {
				x++
			}

			out = append(out, partyRun{y: y, x0: area.X + start, x1: area.X + x + minLen - 1})
		}
	}

	return out
}

// hasBottom is true when a bar's bottom edge (a dark row with a light one
// just above it) lies at a bar's distance under a top edge whose last dark
// row is y, over the columns x0 to x1.
func (p *PartyBars) hasBottom(val valobj.Gray, x0, x1, y int, s float64) bool {
	a, b := x0+int(0.1*float64(x1-x0)), x0+int(0.9*float64(x1-x0))
	a, b = max(a, 0), min(b, val.Width)
	dark, bright := p.darkFor(s), p.brightFor(s)

	for yb := int(float64(y) + 9*s - 1); yb < int(float64(y)+10*s+2.5); yb++ {
		if yb+1 > val.Height || yb-2 < 0 || b <= a {
			continue
		}

		size := b - a
		seg := val.Pix[yb*val.Stride+a : yb*val.Stride+b]
		n := 0

		for i := range seg {
			if int(seg[i]) < dark {
				n++
			}
		}

		if float64(n) < 0.9*float64(size) {
			continue
		}

		one := val.Pix[(yb-1)*val.Stride+a:]
		two := val.Pix[(yb-2)*val.Stride+a:]
		n = 0

		for i := range size {
			if int(max(one[i], two[i])) >= bright {
				n++
			}
		}

		if float64(n) >= 0.8*float64(size) {
			return true
		}
	}

	return false
}

// endsDark is, for bar left edges xs under a top edge whose last dark row is
// y, whether the frame's two sides (66 design pixels apart) are dark at mid
// height within a pixel.
//
// The answer lives in the reader's working memory until the next call.
func (p *PartyBars) endsDark(val valobj.Gray, y int, xs []float64, s float64) []bool {
	e := &p.ends
	out := boolsIn(&e.out, len(xs))
	ra := int(math.RoundToEven(float64(y) + 2.5*s))
	rb := max(ra+1, int(math.RoundToEven(float64(y)+6*s)))

	if ra < 0 || rb > val.Height || len(xs) == 0 {
		return out
	}

	w := val.Width
	left, right := intsIn(&e.left, len(xs)), intsIn(&e.right, len(xs))
	ok := boolsIn(&e.ok, len(xs))
	lo, hi := math.MaxInt, math.MinInt

	for i := range xs {
		left[i] = int(math.RoundToEven(xs[i]))
		right[i] = int(math.RoundToEven(xs[i] + 66*s))
		lo, hi = min(lo, left[i]-2), max(hi, right[i]+3)
		ok[i] = true
	}

	if lo < 0 || hi > w {
		any := false

		for i := range xs {
			ok[i] = left[i] >= 2 && right[i] <= w-3
			any = any || ok[i]
		}

		if !any {
			return out
		}

		lo, hi = max(lo, 0), min(hi, w)
	}

	thresh := p.darkFor(s)
	dark := boolsIn(&e.dark, hi-lo)

	for x := lo; x < hi; x++ {
		most := uint8(0)
		for r := ra; r < rb; r++ {
			most = max(most, val.Pix[r*val.Stride+x])
		}

		dark[x-lo] = int(most) < thresh
	}

	near := boolsIn(&e.near, max(0, len(dark)-2))
	for i := range near {
		near[i] = dark[i] || dark[i+1] || dark[i+2]
	}

	for i := range xs {
		li, ri := left[i]-lo-1, right[i]-lo-1
		if li >= 0 && ri < len(near) && ok[i] {
			out[i] = near[li] && near[ri]
		}
	}

	return out
}

// spots is where to check for a bar's top left design pixel at scale s. They
// live in the reader's working memory until the next call.
func (p *PartyBars) spots(runs []partyRun, val valobj.Gray, s float64) [][2]float64 {
	rim := p.rules.RimLength * s
	out := p.spotsAt[:0]

	for i := range runs {
		r := runs[i]
		ln := float64(r.x1 - r.x0)

		if ln < p.rules.RunShare*rim || ln > p.rules.RunMaxBars*float64(p.paint.shape.Width)*s {
			continue
		}

		starts := p.starts[:0]

		if ln <= 1.1*rim {
			starts = append(starts, float64(r.x0)-2*s)
		} else {
			stop := float64(r.x1) - 0.9*rim
			for k := 0; float64(r.x0)+float64(k) < stop; k++ {
				starts = append(starts, float64(r.x0)+float64(k)-2*s)
			}
		}

		p.starts = starts
		dark := p.endsDark(val, r.y, starts, s)
		tried := 0

		for j := range starts {
			if !dark[j] {
				continue
			}

			if tried >= p.rules.MaxStarts {
				break
			}

			tried++

			xb := starts[j]
			if p.hasBottom(val, int(xb+2*s), int(xb+2*s+rim), r.y, s) {
				out = append(out, [2]float64{xb, float64(r.y) + 1 - s})
			}
		}
	}

	p.spotsAt = out

	return out
}

// steps is numpy's arange(start, stop, step).
func steps(start, stop, step float64) []float64 {
	n := int(math.Ceil((stop - start) / step))
	out := make([]float64, max(n, 0))

	for i := range out {
		out[i] = start + float64(i)*step
	}

	return out
}

// search is the best drawing placed at x + dx, y + dy: y first, then x, then
// y again near its best at the better x; the best has the smallest mean
// error. It is false when nothing was judged, or the best agrees on less
// than early of its pixels after the first step.
func (p *PartyBars) search(f *valobj.Frame, x, y, s float64, block bool, xs, ys []float64, early float64, filtered bool) (partyFit, bool) {
	var top partyFit

	have := false

	try := func(ox, oy float64) {
		a, ok := p.paint.agree(f, ox, oy, s, block, filtered)
		if ok && a.judged > 0 && (!have || a.err < top.err) {
			top = partyFit{agree: a.agree, judged: a.judged, ox: ox, oy: oy, block: block, err: a.err}
			have = true
		}
	}

	for i := range ys {
		try(x, y+ys[i])
	}

	if !have || float64(top.agree) < early*float64(top.judged) {
		return partyFit{}, false
	}

	y = top.oy

	for i := range xs {
		try(x+xs[i], y)
	}

	x, y = top.ox, top.oy

	for i := range ys {
		if math.Abs(ys[i]) <= 0.26 && ys[i] != 0 {
			try(x, y+ys[i])
		}
	}

	return top, true
}

// fit is the best drawing near the estimate (x, y) of a bar's top left
// pixel, coarse then fine.
func (p *PartyBars) fit(f *valobj.Frame, x, y, s float64, blocks []bool, filtered bool) (partyFit, bool) {
	reach := math.Max(1.5, 0.6*s)
	coarseX, coarseY := steps(-reach, reach+0.01, 0.5), steps(-1.0, 1.01, 0.25)
	fine := steps(-0.25, 0.26, 0.125)

	var best partyFit

	have := false

	for i := range blocks {
		c, ok := p.search(f, x, y, s, blocks[i], coarseX, coarseY, 0.3, filtered)
		if !ok || float64(c.agree) < 0.6*float64(c.judged) {
			continue
		}

		fn, ok := p.search(f, c.ox, c.oy, s, blocks[i], fine, fine, 0, filtered)
		if !ok || fn.err > c.err {
			fn = c
		}

		if !have || fn.err < best.err {
			best, have = fn, true
		}

		if float64(best.agree) >= p.rules.ShareOK*float64(best.judged) && best.err < 20 {
			break
		}
	}

	return best, have
}

// fitNear is the same at a spot known to within a quarter pixel.
func (p *PartyBars) fitNear(f *valobj.Frame, ox, oy, s float64, block, filtered bool) (partyFit, bool) {
	return p.search(f, ox, oy, s, block, steps(-0.25, 0.26, 0.125), steps(-0.375, 0.376, 0.125), 0, filtered)
}

// barOf is the bar a fit says: a share of ShareOK or more only counts where
// the picture also follows the drawing's light and dark.
func (p *PartyBars) barOf(f *valobj.Frame, r partyFit, ok bool, s float64) (partyBar, bool) {
	if !ok || r.judged == 0 {
		return partyBar{}, false
	}

	share := float64(r.agree) / float64(r.judged)
	if share >= p.rules.ShareOK && p.paint.corr(f, r.ox, r.oy, s, r.block) < p.rules.CorrOK {
		share = p.rules.ShareOK - 0.01
	}

	return partyBar{ox: r.ox, oy: r.oy, share: share, block: r.block}, true
}

// partyFound is what findBars found at one scale: the bars the drawing
// explains, and how many near misses there were.
type partyFound struct {
	bars []partyBar
	near int
}

// findBars is every bar of scale s the drawing explains and how many near
// misses there were; false when there are too many spots to check.
func (p *PartyBars) findBars(f *valobj.Frame, val valobj.Gray, runs []partyRun, ps partyScale, filtered bool) (partyFound, bool) {
	s := ps.scale
	spots := p.spots(runs, val, s)

	if len(spots) > p.rules.MaxCandidates {
		return partyFound{}, false
	}

	sort.SliceStable(spots, func(i, j int) bool { return spots[i][1] < spots[j][1] })

	var bars []partyBar

	near := 0
	pitch := p.paint.shape.Pitch * s

	for i := range spots {
		x, y := spots[i][0], spots[i][1]
		same := false

		for j := range bars {
			if math.Abs(bars[j].ox-x) <= 2+s && math.Abs(bars[j].oy-y) <= 1.5+s {
				same = true

				break
			}
		}

		if same {
			continue
		}

		var (
			r  partyFit
			ok bool
		)

		if len(bars) > 0 && math.Abs(bars[0].ox-x) <= 2+s {
			ref := bars[0]
			k := math.RoundToEven((y - ref.oy) / pitch)

			if k != 0 && math.Abs(y-ref.oy-k*pitch) <= 1.5+s {
				r, ok = p.fitNear(f, ref.ox, ref.oy+k*pitch, s, ref.block, filtered)
			}
		}

		if !ok {
			r, ok = p.fit(f, x, y, s, ps.blocks, filtered)
		}

		b, ok := p.barOf(f, r, ok, s)
		if !ok {
			continue
		}

		switch {
		case b.share >= p.rules.ShareOK:
			bars = append(bars, b)
		case b.share >= p.rules.ShareLike:
			near++
		}
	}

	return partyFound{bars: bars, near: near}, true
}

// partyRows is a column of bars by row (the first is row 0), and how many
// bars or spots are outside it: for column the bars not in it, for extend
// the spots that match partly.
type partyRows struct {
	rows  map[int]partyBar
	other int
}

// column is the bars standing in the biggest evenly spaced column, by row
// (the first is row 0), and how many bars are not in it.
func (p *PartyBars) column(bars []partyBar, s float64) partyRows {
	pitch := p.paint.shape.Pitch * s
	tol := 0.75 + 0.25*s
	sorted := append([]partyBar(nil), bars...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].oy < sorted[j].oy })

	var best map[int]partyBar

	for i := range sorted {
		ref := sorted[i]
		col := map[int]partyBar{}

		for j := range sorted {
			b := sorted[j]
			k := int(math.RoundToEven((b.oy - ref.oy) / pitch))

			if _, taken := col[k]; taken {
				continue
			}

			if math.Abs(b.ox-ref.ox) <= tol && math.Abs(b.oy-ref.oy-float64(k)*pitch) <= tol {
				col[k] = b
			}
		}

		if len(col) > len(best) {
			best = col
		}
	}

	if len(best) == 0 {
		return partyRows{}
	}

	return partyRows{rows: renumber(best), other: len(bars) - len(best)}
}

// renumber is rows numbered from 0.
func renumber(rows map[int]partyBar) map[int]partyBar {
	lo := math.MaxInt
	for k := range rows {
		lo = min(lo, k)
	}

	out := make(map[int]partyBar, len(rows))
	for k, b := range rows {
		out[k-lo] = b
	}

	return out
}

// rowSpan and wholeRows are the screen rows [a, b) covers and the rows
// wholly inside it, as (first, last).
func rowSpan(a, b float64) [2]int {
	r0 := int(math.Floor(a + 1e-6))

	return [2]int{r0, max(r0, int(math.Ceil(b-1e-6))-1)}
}

func wholeRows(a, b float64) [2]int {
	r0 := int(math.Ceil(a - 1e-6))

	return [2]int{r0, max(r0, int(math.Floor(b+1e-6))-1)}
}

// edge is the share of the bar's width along which the panel's border is
// seen with its inner line's first row at y0: the inner line lighter than
// the outer one, standing out from the panel's inside or the outer line from
// what lies beyond, and the step from line to outside steady along the line.
func (p *PartyBars) edge(val valobj.Gray, ox, y0, s float64, top bool) float64 {
	x0, x1 := int(math.RoundToEven(ox+2*s)), int(math.RoundToEven(ox+65*s))
	rows := rowSpan
	if s >= p.rules.ThickScale {
		rows = wholeRows
	}

	inner := rows(y0, y0+s)

	var outer, inside, beyond [2]int

	if top {
		outer, inside, beyond = rows(y0-s, y0), rows(y0+s, y0+2*s), rows(y0-2*s, y0-s)
	} else {
		outer, inside, beyond = rows(y0+s, y0+2*s), rows(y0-2*s, y0-s), rows(y0+2*s, y0+3*s)
	}

	all := [][2]int{inner, outer, inside, beyond}
	lo, hi := math.MaxInt, math.MinInt

	for i := range all {
		lo, hi = min(lo, all[i][0]), max(hi, all[i][1])
	}

	if lo < 0 || hi >= val.Height || x0 < 0 || x1 > val.Width || x1 <= x0 {
		return 0
	}

	n := x1 - x0
	line, out := make([]float64, n), make([]float64, n)
	ins, far := make([]float64, n), make([]float64, n)

	for i := range n {
		x := x0 + i

		if s < p.rules.ThickScale {
			line[i], out[i] = 0, 255

			for r := inner[0]; r <= inner[1]; r++ {
				line[i] = math.Max(line[i], float64(val.Pix[r*val.Stride+x]))
			}

			for r := outer[0]; r <= outer[1]; r++ {
				out[i] = math.Min(out[i], float64(val.Pix[r*val.Stride+x]))
			}
		} else {
			line[i], out[i] = columnMean(val, x, inner), columnMean(val, x, outer)
		}

		ins[i], far[i] = columnMean(val, x, inside), columnMean(val, x, beyond)
	}

	steps := make([]float64, 0, n)
	for i := 1; i < n; i++ {
		steps = append(steps, math.Abs((line[i]-out[i])-(line[i-1]-out[i-1])))
	}

	if len(steps) > 0 && median(steps) > p.rules.EdgeRough {
		return 0
	}

	good := 0

	for i := range n {
		if line[i]-out[i] >= p.rules.EdgeDiff &&
			(line[i]-ins[i] >= p.rules.EdgeInside || math.Abs(out[i]-far[i]) >= p.rules.EdgeBeyond) {
			good++
		}
	}

	return float64(good) / float64(n)
}

// columnMean is the mean of val's column x over the rows (first, last).
func columnMean(val valobj.Gray, x int, rows [2]int) float64 {
	sum := 0.0
	for r := rows[0]; r <= rows[1]; r++ {
		sum += float64(val.Pix[r*val.Stride+x])
	}

	return sum / float64(rows[1]-rows[0]+1)
}

// median is numpy's median: the middle value, or the mean of the middle
// two.
func median(xs []float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)

	if len(s)%2 == 1 {
		return s[len(s)/2]
	}

	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

// covered is true when a pure-black block CoverSpan design pixels across
// lies inside the rectangle (the bar column inside the panel, never the
// names): the overlay's own window is blacked out in a grab.
func (p *PartyBars) covered(f *valobj.Frame, fx0, fy0, fx1, fy1, s float64) bool {
	x0, y0 := max(0, int(fx0)), max(0, int(fy0))
	x1, y1 := min(f.Width, int(fx1)), min(f.Height, int(fy1))

	if x1-x0 < 4 || y1-y0 < 4 {
		return false
	}

	k := max(3, int(math.RoundToEven(p.rules.CoverSpan*s)))
	if y1-y0 < k || x1-x0 < k {
		return false
	}

	// runs[x] is how many pixels in a row, ending at this row, are black
	// in column x; a k x k block is k columns side by side whose runs
	// reach k.
	runs := make([]int, x1-x0)

	for y := y0; y < y1; y++ {
		row := f.Pix[y*f.Stride:]
		wide := 0

		for x := x0; x < x1; x++ {
			if row[x*4] == 0 && row[x*4+1] == 0 && row[x*4+2] == 0 {
				runs[x-x0]++
			} else {
				runs[x-x0] = 0
			}

			if runs[x-x0] >= k {
				wide++
			} else {
				wide = 0
			}

			if wide >= k {
				return true
			}
		}
	}

	return false
}

// box is the list's box: from the widest left reach to the right line, a
// line above the top edge to one under the bottom.
func (p *PartyBars) box(rows map[int]partyBar, s float64) valobj.Rect {
	first, last := rows[0], rows[maxKey(rows)]
	top := first.oy - 6*s

	return valobj.Rect{
		X: int(math.RoundToEven(first.ox - p.rules.LeftMax*s)),
		Y: int(math.RoundToEven(top)),
		W: int(math.RoundToEven(p.rules.BoxWidth * s)),
		H: int(math.RoundToEven(last.oy + 15*s - top)),
	}
}

// maxKey is the largest row number.
func maxKey(rows map[int]partyBar) int {
	most := math.MinInt
	for k := range rows {
		most = max(most, k)
	}

	return most
}

// extend looks where the column's other rows would be (one above, one below,
// any gap) with the exact check: rows renumbered from 0, and how many of
// those spots match partly.
func (p *PartyBars) extend(f *valobj.Frame, rows map[int]partyBar, s float64, filtered bool) partyRows {
	ref := rows[0]
	pitch := p.paint.shape.Pitch * s

	type probed struct {
		bar partyBar
		ok  bool
	}

	cache := map[int]probed{}
	probe := func(k int) (partyBar, bool) {
		if got, ok := cache[k]; ok {
			return got.bar, got.ok
		}

		r, ok := p.fitNear(f, ref.ox, ref.oy+float64(k)*pitch, s, ref.block, filtered)
		b, ok := p.barOf(f, r, ok, s)
		cache[k] = probed{bar: b, ok: ok}

		return b, ok
	}

	open := func() []int {
		lo, hi := math.MaxInt, math.MinInt
		for k := range rows {
			lo, hi = min(lo, k), max(hi, k)
		}

		ks := []int{lo - 1, hi + 1}

		for k := lo + 1; k < hi; k++ {
			if _, ok := rows[k]; !ok {
				ks = append(ks, k)
			}
		}

		return ks
	}

	grown := true
	for grown && len(rows) <= p.rules.MaxMembers {
		grown = false
		ks := open()

		for i := range ks {
			b, ok := probe(ks[i])
			if _, in := rows[ks[i]]; !in && ok && b.share >= p.rules.ShareOK {
				rows[ks[i]] = b
				grown = true
			}
		}
	}

	near := 0
	ks := open()

	for i := range ks {
		if b, ok := probe(ks[i]); ok && b.share >= p.rules.ShareLike {
			near++
		}
	}

	return partyRows{rows: renumber(rows), other: near}
}

// readColumn is what a set of bars says: a count with its box when a whole
// list is seen, unclear when something list-like is there but cannot be
// trusted.
func (p *PartyBars) readColumn(f *valobj.Frame, val valobj.Gray, bars []partyBar, near int, s float64, filtered bool) partyAnswer {
	col := p.column(bars, s)
	if len(col.rows) == 0 {
		return partyAnswer{unclear: true, scale: s}
	}

	stray := col.other
	grown := p.extend(f, col.rows, s, filtered)
	rows, more := grown.rows, grown.other
	box := p.box(rows, s)
	n := maxKey(rows) + 1

	if stray > 0 || near > 0 || more > 0 || len(rows) != n || n > p.rules.MaxMembers || n < 2 {
		return partyAnswer{unclear: true, box: box, scale: s}
	}

	first, last := rows[0], rows[n-1]
	panel := p.paint.shape.Panel

	if p.edge(val, first.ox, first.oy+panel.Top*s, s, true) < p.rules.EdgeShare ||
		p.edge(val, last.ox, last.oy+panel.Bottom*s, s, false) < p.rules.EdgeShare {
		return partyAnswer{unclear: true, box: box, scale: s}
	}

	if p.covered(f, first.ox-3*s, first.oy-4*s, first.ox+70*s, last.oy+13*s, s) {
		return partyAnswer{unclear: true, box: box, scale: s}
	}

	return partyAnswer{count: n, box: box, scale: s}
}

// cutBarAt is true when the frame drawn near (x, y) explains the part of it
// inside the picture, and that part is at least CutShown of the frame.
func (p *PartyBars) cutBarAt(f *valobj.Frame, x, y, s float64, blocks []bool, filtered bool) bool {
	dys, dxs := steps(-1.0, 1.01, 0.25), steps(-1.5*s, 1.5*s+0.01, 0.25)

	for i := range blocks {
		for j := range dys {
			for k := range dxs {
				in := p.paint.agreeInside(f, x+dxs[k], y+dys[j], s, blocks[i], filtered)
				if float64(in.judged) >= p.rules.CutShown*float64(in.all) && float64(in.good) >= p.rules.ShareOK*float64(in.judged) {
					return true
				}
			}
		}
	}

	return false
}

// cutBySide is true when a bar is cut by the picture's left or right side
// (the list dragged partly off the window): then the list cannot be counted,
// but it is there.
func (p *PartyBars) cutBySide(f *valobj.Frame, val valobj.Gray, ps partyScale, filtered bool) bool {
	s := ps.scale
	h, w := val.Height, val.Width
	near := 2*(p.rules.PadPixels+int(math.Ceil(p.rules.Margin*s))) + int(2*s) + 4
	k := min(w, int(67*s+float64(2*near)+4))
	minLen := max(6, int(p.rules.CutMin*s))
	ra, rb := 2.5*s, 6*s
	dark, bright := p.darkFor(s), p.brightFor(s)

	for side := range 2 {
		intoRight := side == 1
		xOff := 0

		if intoRight {
			xOff = w - k
		}

		strip := valobj.Gray{Pix: val.Pix[xOff:], Stride: val.Stride, Width: k, Height: h}
		runs := topRuns(strip, valobj.Rect{W: k, H: h}, minLen, dark, bright, boolsIn(&p.marks, k), p.sideRuns)
		p.sideRuns = runs

		for i := range runs {
			y, x0, x1 := runs[i].y, runs[i].x0, runs[i].x1

			if float64(x1-x0) > 67*s || (intoRight && x1 < k-near) || (!intoRight && x0 > near) {
				continue
			}

			sideX := float64(x1 - 1)
			if intoRight {
				sideX = float64(x0) - 2*s
			}

			a, c := int(math.Floor(sideX)), int(math.Ceil(sideX+2*s))+1
			y0 := int(math.RoundToEven(float64(y) + ra))
			y1 := max(y0+1, int(math.RoundToEven(float64(y)+rb)))

			if a < 0 || c > k || y1 > h {
				continue
			}

			darkSide := false

			for x := a; x < c && !darkSide; x++ {
				most := uint8(0)
				for r := y0; r < y1; r++ {
					most = max(most, strip.Pix[r*strip.Stride+x])
				}

				darkSide = int(most) < dark
			}

			if !darkSide || !p.hasBottom(strip, x0, x1, y, s) {
				continue
			}

			left := float64(xOff) + float64(x1) + 2*s - 67*s
			if intoRight {
				left = float64(xOff) + float64(x0) - 2*s
			}

			if p.cutBarAt(f, left, float64(y)+1-s, s, ps.blocks, filtered) {
				return true
			}
		}
	}

	return false
}

// region is the part of the frame round the last list's box to look in
// first; false when there is none.
func (p *PartyBars) region(last valobj.PartyLook, f *valobj.Frame) (valobj.Rect, bool) {
	if last.Box.W == 0 || last.Box.H == 0 || last.Scale == 0 {
		return valobj.Rect{}, false
	}

	b, s := last.Box, last.Scale
	x0 := max(0, int(float64(b.X)-p.rules.Pad*s))
	y0 := max(0, int(float64(b.Y)-p.rules.Pad*s))
	x1 := min(f.Width, int(float64(b.X+b.W)+p.rules.Pad*s))
	y1 := min(f.Height, int(float64(b.Y+b.H)+2*p.rules.Pad*s))

	if float64(x1-x0) > 70*s && float64(y1-y0) > 11*s {
		return valobj.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, true
	}

	return valobj.Rect{}, false
}

// look is the best look in area: a count, unclear, or false for nothing
// list-like. The scales are tried in order; the first with a bar decides.
// inRegion: area is the last list's region, and a bar cut by the frame's
// side is not looked for.
func (p *PartyBars) look(f *valobj.Frame, val valobj.Gray, scales []partyScale, area valobj.Rect, inRegion, filtered bool) (partyAnswer, bool) {
	least, dark, bright := math.Inf(1), 0, 255

	for i := range scales {
		least = math.Min(least, scales[i].scale)
		dark, bright = max(dark, p.darkFor(scales[i].scale)), min(bright, p.brightFor(scales[i].scale))
	}

	minLen := max(6, int(p.rules.RunShare*p.rules.RimLength*least))
	runs := topRuns(val, area, minLen, dark, bright, boolsIn(&p.marks, area.W), p.runs)
	p.runs = runs
	like := 0.0

	for i := range scales {
		found, ok := p.findBars(f, val, runs, scales[i], filtered)
		bars, near := found.bars, found.near

		if !ok {
			return partyAnswer{unclear: true, scale: scales[i].scale}, true
		}

		if len(bars) > 0 {
			return p.readColumn(f, val, bars, near, scales[i].scale, filtered), true
		}

		if near > 0 && like == 0 {
			like = scales[i].scale
		}
	}

	weak := 0.0

	for i := range scales {
		if p.Weak(scales[i].scale) {
			weak = scales[i].scale

			break
		}
	}

	if like == 0 && !inRegion {
		for i := range scales {
			if p.cutBySide(f, val, scales[i], filtered) {
				like = scales[i].scale

				break
			}
		}
	}

	switch {
	case like > 0:
		return partyAnswer{unclear: true, scale: like}, true
	case weak > 0:
		return partyAnswer{unclear: true, scale: weak}, true
	default:
		return partyAnswer{}, false
	}
}

// ColourCount is how many party bars the colour count sees on frame at the
// EXP digit height glyph: the longest evenly spaced column of dark,
// bar-sized blobs, at least one. The party reader falls back on it where the
// shape reader cannot tell (a weak UI scale).
func (p *PartyBars) ColourCount(frame *valobj.Frame, glyph float64) int {
	return max(1, len(p.colourBars(frame, glyph)))
}

// colourBars is the colour count itself: the bars' boxes.
func (p *PartyBars) colourBars(frame *valobj.Frame, glyph float64) []valobj.Rect {
	r := p.rules
	mask := pixel.GrayIn(p.mask, frame.Width, frame.Height)
	p.mask = mask.Pix

	for y := range frame.Height {
		src := frame.Pix[y*frame.Stride:]
		dst := mask.Pix[y*mask.Stride : y*mask.Stride+frame.Width]

		for x := range dst {
			if max(src[x*4], src[x*4+1], src[x*4+2]) < r.ColourDark {
				dst[x] = 1
			}
		}
	}

	blobs := p.work.Label8(mask).Blobs

	var bars []valobj.Rect

	for i := range blobs {
		b := &blobs[i]
		w, h := float64(b.W), float64(b.H)

		if r.ColourWidth[0]*glyph <= w && w <= r.ColourWidth[1]*glyph && r.ColourHeight[0]*glyph <= h && h <= r.ColourHeight[1]*glyph {
			bars = append(bars, valobj.Rect{X: b.X, Y: b.Y, W: b.W, H: b.H})
		}
	}

	sort.SliceStable(bars, func(i, j int) bool { return bars[i].Y < bars[j].Y })

	var best []valobj.Rect

	for i := range bars {
		first := bars[i]

		var column []valobj.Rect

		column = append(column, first)
		pitch, havePitch := 0.0, false

		for j := i + 1; j < len(bars); j++ {
			b := bars[j]
			if math.Abs(float64(b.X-first.X)) > r.ColourSameX*glyph || math.Abs(float64(b.W-first.W)) > r.ColourSameW*glyph ||
				math.Abs(float64(b.H-first.H)) > r.ColourSameH*glyph {
				continue
			}

			step := float64(b.Y - column[len(column)-1].Y)
			if !havePitch && r.ColourPitch[0]*glyph <= step && step <= r.ColourPitch[1]*glyph {
				pitch, havePitch = step, true
			}

			if !havePitch || math.Abs(step-pitch) > r.ColourStep*glyph {
				break
			}

			column = append(column, b)
		}

		if len(column) > len(best) {
			best = column
		}
	}

	if len(best) >= 2 {
		return best
	}

	return best[:min(len(best), 1)]
}

// boolsIn is n false values in the memory *buf keeps, grown when it is too
// small.
func boolsIn(buf *[]bool, n int) []bool {
	if cap(*buf) < n {
		*buf = make([]bool, n)
	}

	*buf = (*buf)[:n]
	clear(*buf)

	return *buf
}

// intsIn is n zeros in the memory *buf keeps, as boolsIn.
func intsIn(buf *[]int, n int) []int {
	if cap(*buf) < n {
		*buf = make([]int, n)
	}

	*buf = (*buf)[:n]
	clear(*buf)

	return *buf
}
