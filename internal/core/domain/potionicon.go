package domain

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// iconRules is how an icon fingerprint is made and weighed: the potion
// bar's (PotionRules) or the inventory's stars' (StarRules). The slot is
// trimmed by Inset (left, top, right, bottom shares) and shrunk to Size x
// Size; the part above LabelY (a key label) and the count's corner (below
// DigitY, left of DigitX) are left out of the shape, coloured pixels count
// from ColourY down, and in the count's corner only when CountColour is
// true (bluish ones, the count's shadow, never). SatMin and ValMin make a
// pixel coloured, HueBins and BandCols cut the colours and the shape, and
// Shrink keeps few coloured pixels small. A slot holds an item when
// BackShare of it and RingShare (ControllerRingShare on the controller's
// cells) of its edge ring are light slot background; under EmptyInk
// beyond that it is empty. Distances weigh colour, the dark and grey
// shares, and shape.
type iconRules struct {
	Size        int
	Inset       [4]float64
	LabelY      float64
	ColourY     float64
	DigitY      float64
	DigitX      float64
	CountColour bool
	SatMin      float64
	ValMin      float64
	HueBins     int
	BandCols    int
	Shrink      float64

	BackShare           float64
	RingShare           float64
	ControllerRingShare float64
	EmptyInk            float64

	WeightColour float64
	WeightGrey   float64
	WeightShape  float64
}

// potionIconRules is the potion bar's fingerprint, as PotionRules sets it.
func potionIconRules(r PotionRules) iconRules {
	return iconRules{
		Size:        r.Size,
		Inset:       r.Inset,
		LabelY:      r.LabelY,
		ColourY:     r.ColourY,
		DigitY:      r.DigitY,
		DigitX:      r.DigitX,
		CountColour: true,
		SatMin:      r.SatMin,
		ValMin:      r.ValMin,
		HueBins:     r.HueBins,
		BandCols:    r.BandCols,
		Shrink:      r.Shrink,

		BackShare:           r.BackShare,
		RingShare:           r.RingShare,
		ControllerRingShare: r.ControllerRingShare,
		EmptyInk:            r.EmptyInk,

		WeightColour: r.WeightColour,
		WeightGrey:   r.WeightGrey,
		WeightShape:  r.WeightShape,
	}
}

// iconItem is what the icon prints need of a table's item: its fingerprint
// as drawn for a slot of this style (nil for none), and those measured on
// real slots of the style (filtered: those made for the game's filter,
// else its plain ones).
type iconItem interface {
	drawn(controller bool) []float32
	seenRows(controller, filtered bool) [][]float32
}

// iconPrints makes a slot's icon fingerprint, a few numbers about the
// icon's colours and shape (no game art is kept), and tells how far two
// are apart. It holds no state beyond its masks and a working row, and is
// used by one goroutine (the HSV table is shared read-only).
type iconPrints struct {
	rules iconRules
	hsv   *pixel.HSVTable
	// safe and colour mark the fingerprint's Size x Size cells that count
	// (out of the key label and the digits) and those whose colour counts;
	// cells is the shape cells (y0, y1, x0, x1).
	safe, colour []bool
	cells        [][4]int
	safeCount    int
	// diffs is distance's working row.
	diffs []float32
}

// newIconPrints builds the fingerprint maker.
func newIconPrints(rules iconRules) *iconPrints {
	n := rules.Size
	p := &iconPrints{rules: rules, hsv: pixel.NewHSVTable(), safe: make([]bool, n*n), colour: make([]bool, n*n)}

	label, digitY, digitX := roundHalfEven(rules.LabelY*float64(n)), roundHalfEven(rules.DigitY*float64(n)), roundHalfEven(rules.DigitX*float64(n))
	colourY := roundHalfEven(rules.ColourY * float64(n))

	for y := range n {
		for x := range n {
			corner := y >= digitY && x < digitX
			p.safe[y*n+x] = y >= label && !corner
			p.colour[y*n+x] = y >= colourY && (rules.CountColour || !corner)

			if p.safe[y*n+x] {
				p.safeCount++
			}
		}
	}

	mid := (label + digitY) / 2
	bands := [][2]int{{label, mid}, {mid, digitY}}

	for b := range bands {
		for c := range rules.BandCols {
			p.cells = append(p.cells, [4]int{bands[b][0], bands[b][1], c * n / rules.BandCols, (c + 1) * n / rules.BandCols})
		}
	}

	low := (digitY + n) / 2
	p.cells = append(p.cells, [4]int{digitY, low, digitX, n}, [4]int{low, n, digitX, n})

	return p
}

// potionIcons tells a potion bar slot's item by its icon: its fingerprint
// held against the potion table's. It holds no state beyond the table and
// the prints' working row, and is used by one goroutine.
type potionIcons struct {
	*iconPrints

	rules PotionRules
	// items is the table's items that have a fingerprint, in its order,
	// and prints the same as the prints take them.
	items   []entity.PotionItem
	prints  []potionPrint
	aliases map[string]string
}

// potionPrint is a potion table item as the icon prints take it.
type potionPrint struct {
	item *entity.PotionItem
}

// drawn is the item's icon drawn on a slot of this style: the
// controller's where the table has one, else the keyboard's.
func (p potionPrint) drawn(controller bool) []float32 {
	if controller && len(p.item.Controller) > 0 {
		return p.item.Controller
	}

	return p.item.Fingerprint
}

// seenRows is the item's fingerprints seen on real slots of this style:
// filtered, those made for the filter, or the plain ones where it has none.
func (p potionPrint) seenRows(controller, filtered bool) [][]float32 {
	plain, made := p.item.Seen, p.item.SeenFiltered
	if controller {
		plain, made = p.item.SeenController, p.item.SeenControllerFiltered
	}

	if filtered && len(made) > 0 {
		return made
	}

	return plain
}

// slotItem is what a slot holds: the item's name (empty when it cannot be
// told), its kind, how far its icon is from the item's, and whether its
// uses are counted (entity.PotionItem.Counted: every named item but
// skills and throwing stars), so that its count is read.
type slotItem struct {
	item    string
	kind    valobj.SlotKind
	dist    float64
	counted bool
}

// newPotionIcons builds the matcher over table.
func newPotionIcons(rules PotionRules, table *entity.PotionTable) *potionIcons {
	p := &potionIcons{iconPrints: newIconPrints(potionIconRules(rules)), rules: rules, aliases: table.Aliases}

	for i := range table.Items {
		if len(table.Items[i].Fingerprint) > 0 {
			p.items = append(p.items, table.Items[i])
		}
	}

	p.prints = make([]potionPrint, len(p.items))
	for i := range p.items {
		p.prints[i] = potionPrint{item: &p.items[i]}
	}

	return p
}

// roundHalfEven is v rounded to the nearest whole number, a half to the even
// one.
func roundHalfEven(v float64) int {
	return int(math.RoundToEven(v))
}

// normalise is the slot trimmed by Inset and shrunk to Size x Size, as
// cv2.resize with INTER_AREA does it.
func (p *iconPrints) normalise(f *valobj.Frame, slot valobj.Rect) (*valobj.Frame, bool) {
	in := p.rules.Inset
	w, h := float64(slot.W), float64(slot.H)
	x0, y0 := roundHalfEven(in[0]*w), roundHalfEven(in[1]*h)
	x1, y1 := slot.W-roundHalfEven(in[2]*w), slot.H-roundHalfEven(in[3]*h)

	if x1 <= x0 || y1 <= y0 {
		return nil, false
	}

	return pixel.ResizeAreaFrame(f, valobj.Rect{X: slot.X + x0, Y: slot.Y + y0, W: x1 - x0, H: y1 - y0}, p.rules.Size, p.rules.Size)
}

// background marks the light slot background (and white bodies): every
// channel above 205, and the channels less than 38 apart.
func (p *iconPrints) background(g *valobj.Frame) []bool {
	n := p.rules.Size
	bg := make([]bool, n*n)

	for y := range n {
		for x := range n {
			px := g.Pix[y*g.Stride+x*4:]
			lo, hi := min(px[0], px[1], px[2]), max(px[0], px[1], px[2])
			bg[y*n+x] = lo > 205 && int(hi)-int(lo) < 38
		}
	}

	return bg
}

// isItem is true when the slot has the light slot background along its edge
// (not the pink ATTACK tile, not the dark world).
func (p *iconPrints) isItem(bg []bool, controller bool) bool {
	n := p.rules.Size
	k := roundHalfEven(0.14 * float64(n))
	ring, ringBg, all := 0, 0, 0

	for y := range n {
		for x := range n {
			if bg[y*n+x] {
				all++
			}

			if y < k || y >= n-k || x < k || x >= n-k {
				ring++

				if bg[y*n+x] {
					ringBg++
				}
			}
		}
	}

	least := p.rules.RingShare
	if controller {
		least = p.rules.ControllerRingShare
	}

	return float64(ringBg)/float64(ring) >= least && float64(all)/float64(n*n) >= p.rules.BackShare
}

// slotPrint is a slot's fingerprint (fp), or, when fingerprint gives none,
// whether that is because the slot is bare (empty).
type slotPrint struct {
	fp    []float32
	empty bool
}

// fingerprint is the slot's fingerprint, and whether the slot holds an item
// at all: false with empty true for a bare slot, false with empty false for
// something that is no item slot. reference (a reference icon drawn on a
// plain slot, as the table's icons are) skips both checks.
func (p *iconPrints) fingerprint(f *valobj.Frame, slot valobj.Rect, controller, reference bool) (slotPrint, bool) {
	g, done := p.normalise(f, slot)
	if !done {
		return slotPrint{}, false
	}

	n := p.rules.Size
	bg := p.background(g)

	if !reference && !p.isItem(bg, controller) {
		return slotPrint{}, false
	}

	r := p.rules
	bins := r.HueBins
	digitY, digitX := roundHalfEven(r.DigitY*float64(n)), roundHalfEven(r.DigitX*float64(n))
	counts := make([]int, 2*bins)
	cm, darkSafe, greySafe, inkSafe := 0, 0, 0, 0
	notBg := make([]bool, n*n)

	for y := range n {
		for x := range n {
			i := y*n + x
			px := g.Pix[y*g.Stride+x*4:]
			hsv := p.hsv.Of(px[0], px[1], px[2])
			hue, sat, val := float64(hsv.H)*2, float64(hsv.S)/255, float64(hsv.V)/255
			hi := max(px[0], px[1], px[2])
			dark := hi < 75
			chrom := sat >= r.SatMin && val >= r.ValMin && !dark
			grey := !bg[i] && !dark && !chrom
			shadow := y >= digitY && x < digitX && hue > 185 && hue < 245 && val > 0.75 && sat < 0.70
			notBg[i] = !bg[i]

			if p.colour[i] && !shadow && chrom {
				cm++
				b := min(int(hue/(360.0/float64(bins))), bins-1)
				k := 2 * b

				if val >= 0.72 {
					k++
				}

				counts[k]++
			}

			if p.safe[i] {
				if dark {
					darkSafe++
				}

				if grey {
					greySafe++
				}

				if !bg[i] {
					inkSafe++
				}
			}
		}
	}

	denom := float64(cm) + r.Shrink*float64(n*n)
	safe := float64(p.safeCount)
	ink := float64(inkSafe) / safe

	if !reference && ink < r.EmptyInk && cm < 12 {
		return slotPrint{empty: true}, false
	}

	out := make([]float32, 0, entity.PotionFingerprintLen)
	for k := range counts {
		out = append(out, float32(float64(counts[k])/denom))
	}

	out = append(out, float32(float64(darkSafe)/safe), float32(float64(greySafe)/safe), float32(ink))

	for c := range p.cells {
		cell := p.cells[c]
		on := 0

		for y := cell[0]; y < cell[1]; y++ {
			for x := cell[2]; x < cell[3]; x++ {
				if notBg[y*n+x] {
					on++
				}
			}
		}

		out = append(out, float32(float64(on)/float64((cell[1]-cell[0])*(cell[3]-cell[2]))))
	}

	return slotPrint{fp: out}, true
}

// distance is how far fingerprint a is from b: colour, then the dark and
// grey shares and ink, then shape, weighed, summed in single precision as
// the recorded distances were.
func (p *iconPrints) distance(a, b []float32) float32 {
	n := 2 * p.rules.HueBins

	if cap(p.diffs) < len(a) {
		p.diffs = make([]float32, len(a))
	}

	diffs := p.diffs[:len(a)]

	for i := range a {
		diffs[i] = float32(math.Abs(float64(a[i] - b[i])))
	}

	col := pairwiseSum32(diffs[:n])
	ach := pairwiseSum32(diffs[n : n+3])
	shape := pairwiseSum32(diffs[n+3:]) / float32(len(diffs)-n-3)

	return float32(p.rules.WeightColour)*col + float32(p.rules.WeightGrey)*ach + float32(p.rules.WeightShape)*shape*4
}

// nearest is how far vec is from an item: from its drawing for this slot
// style, or from the closest of its fingerprints seen on real slots
// (filtered: those made for the game's filter, else its plain ones). An
// item with neither is infinitely far.
func (p *iconPrints) nearest(vec []float32, it iconItem, controller, filtered bool) float32 {
	d := float32(math.Inf(1))

	if drawn := it.drawn(controller); len(drawn) > 0 {
		d = p.distance(drawn, vec)
	}

	rows := it.seenRows(controller, filtered)
	for j := range rows {
		d = min(d, p.distance(rows[j], vec))
	}

	return d
}

// distances is how far vec is from every item.
func (p *potionIcons) distances(vec []float32, controller, filtered bool) []float32 {
	d := make([]float32, len(p.prints))

	for k := range p.prints {
		d[k] = p.nearest(vec, p.prints[k], controller, filtered)
	}

	return d
}

// iconMatch is the item a fingerprint is (its index in the table) and how
// far the fingerprint is from it.
type iconMatch struct {
	index int
	dist  float64
}

// identify is the item the fingerprint clearly is: close enough and clearly
// closer than any other (a skill near another skill is no doubt); false when
// it is not clearly one.
func (p *potionIcons) identify(vec []float32, controller, filtered bool) (iconMatch, bool) {
	if len(p.items) == 0 {
		return iconMatch{}, false
	}

	d := p.distances(vec, controller, filtered)
	best := 0

	for k := range d {
		if d[k] < d[best] {
			best = k
		}
	}

	second := float32(math.Inf(1))

	for k := range d {
		if k == best || (p.items[best].Kind == entity.PotionSkill && p.items[k].Kind == entity.PotionSkill) {
			continue
		}

		second = min(second, d[k])
	}

	seen := len(p.prints[best].seenRows(controller, filtered)) > 0
	if !filtered {
		if controller {
			seen = len(p.items[best].SeenController) > 0
		} else {
			seen = len(p.items[best].Seen) > 0
		}
	}

	most, ratio := p.rules.AcceptMax, p.rules.MinRatio
	if !seen {
		most, ratio = p.rules.UnseenMax, p.rules.UnseenRatio
	}

	if float64(d[best]) <= most && float64(second) >= ratio*float64(d[best]) {
		return iconMatch{index: best, dist: float64(d[best])}, true
	}

	return iconMatch{}, false
}

// slot is what one slot holds.
func (p *potionIcons) slot(f *valobj.Frame, rect valobj.Rect, controller, filtered bool) slotItem {
	printed, ok := p.fingerprint(f, rect, controller, false)
	if !ok {
		if printed.empty {
			return slotItem{kind: valobj.SlotEmpty, dist: 1}
		}

		return slotItem{dist: 1}
	}

	match, found := p.identify(printed.fp, controller, filtered)
	if !found {
		return slotItem{dist: 1}
	}

	k, dist := match.index, match.dist

	it := &p.items[k]

	switch it.Kind {
	case entity.PotionSkill:
		if dist <= p.rules.SkillMax {
			return slotItem{kind: valobj.SlotSkill, dist: dist}
		}

		return slotItem{dist: 1}
	case entity.PotionConsumable:
		return slotItem{item: p.alias(it.Name), kind: valobj.SlotConsumable, dist: dist, counted: it.Counted()}
	default:
		return slotItem{item: p.alias(it.Name), kind: valobj.SlotOther, dist: dist, counted: it.Counted()}
	}
}

// alias is the name an item is counted under.
func (p *potionIcons) alias(name string) string {
	if to, ok := p.aliases[name]; ok {
		return to
	}

	return name
}
