package domain

import (
	"math"
	"sort"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// ExpFinder locates the EXP text "EXP. 38,849 [61.02%]" in a picture by its
// colours: green brackets and white digits.
//
// It pairs a '[' with a ']' on one line, takes the white blobs between them
// for the percentage, and walks left from the '[' for the number. A bar that
// shows only the percentage ("EXP. [58.47%]", past about a million EXP) is
// told from the HP and MP bars by the dot of the label "EXP.". Of all the
// lines found, the lowest is the status bar, and the rightmost value on it
// is the EXP.
//
// ExpFinder holds its rules, a conversion table and working memory kept
// between calls (the masks and their labelling), so it belongs to one
// goroutine, as the ExpReader or ExpShape that holds it.
type ExpFinder struct {
	rules ExpFinderRules
	hsv   *pixel.HSVTable

	green, white         []uint8
	greenWork, whiteWork pixel.Work
}

// NewExpFinder builds the colour finder from rules.Finder.
func NewExpFinder(rules Rules) *ExpFinder {
	return &ExpFinder{rules: rules.Finder, hsv: pixel.NewHSVTable()}
}

// Find looks for the EXP text inside area of frame (clipped to the frame;
// an empty area means the whole frame). The layout it returns is in frame
// pixels. It is false when no line is found.
func (f *ExpFinder) Find(frame *valobj.Frame, area valobj.Rect) (valobj.Layout, bool) {
	if frame == nil {
		return valobj.Layout{}, false
	}

	if area.W == 0 || area.H == 0 {
		area = valobj.Rect{W: frame.Width, H: frame.Height}
	}

	area = pixel.Clip(area, frame.Width, frame.Height)
	if area.W == 0 {
		return valobj.Layout{}, false
	}

	green, white := pixel.GrayIn(f.green, area.W, area.H), pixel.GrayIn(f.white, area.W, area.H)
	f.green, f.white = green.Pix, white.Pix
	r := f.rules

	for y := range area.H {
		src := frame.Pix[(area.Y+y)*frame.Stride+area.X*4:]
		grow := green.Pix[y*area.W : (y+1)*area.W]
		wrow := white.Pix[y*area.W : (y+1)*area.W]

		for x := range area.W {
			c := f.hsv.Of(src[x*4], src[x*4+1], src[x*4+2])

			if c.S >= r.GreenMinSat && c.V >= r.GreenMinVal && c.H >= r.GreenMinHue && c.H <= r.GreenMaxHue {
				grow[x] = 1
			}

			if c.S < r.WhiteMaxSat && c.V >= r.WhiteMinVal {
				wrow[x] = 1
			}
		}
	}

	greens := f.greenWork.Label8(green)
	wblobs := f.whiteWork.Label8(white).Blobs

	// Brackets: tall thin green blobs, left to right.
	var brackets []pixel.Blob

	for i := range greens.Blobs {
		b := greens.Blobs[i]
		if b.H >= r.BracketMinHeight && float64(b.W) <= r.BracketMaxWidth*float64(b.H) {
			brackets = append(brackets, b)
		}
	}

	sort.SliceStable(brackets, func(i, j int) bool { return brackets[i].X < brackets[j].X })

	var found []valobj.Layout

	for i := range brackets {
		lay, ok := f.lineAt(greens, wblobs, brackets, brackets[i])
		if ok {
			found = append(found, lay)
		}
	}

	if len(found) == 0 {
		return valobj.Layout{}, false
	}

	// The status bar is the lowest line found; EXP is the rightmost value
	// on it.
	low := found[0].CenterY

	for i := range found {
		low = math.Max(low, found[i].CenterY)
	}

	best := -1

	for i := range found {
		if found[i].CenterY < low-r.LowestLine*found[i].GlyphHeight {
			continue
		}

		if best < 0 || found[i].Box.X > found[best].Box.X {
			best = i
		}
	}

	return shiftLayout(found[best], area.X, area.Y), true
}

// lineAt tries the bracket open as the '[' of an EXP line: the body of
// Find's loop over brackets. The layout is in the searched area's own
// pixels.
func (f *ExpFinder) lineAt(greens pixel.Components, wblobs, brackets []pixel.Blob, open pixel.Blob) (valobj.Layout, bool) {
	r := f.rules
	bh := float64(open.H)
	cy := float64(open.Y) + bh/2

	onLine := func(b pixel.Blob) bool {
		return math.Abs(float64(b.Y)+float64(b.H)/2-cy) <= r.LineTolerance*bh
	}

	if open.W >= r.BracketSureWidth && !leftHeavy(greens, open) {
		return valobj.Layout{}, false // clearly a ']'
	}

	// The first bracket to the right, on the line and as tall, closes it.
	closing := -1

	for i := range brackets {
		c := brackets[i]
		if c.X > open.X+open.W && float64(c.X-open.X) <= r.PairMaxDistance*bh && onLine(c) &&
			math.Abs(float64(c.H)-bh) <= r.PairHeightTolerance*bh {
			closing = i

			break
		}
	}

	if closing < 0 {
		return valobj.Layout{}, false
	}

	closeB := brackets[closing]
	if closeB.W >= r.BracketSureWidth && leftHeavy(greens, closeB) {
		return valobj.Layout{}, false // clearly another '['
	}

	// White text on the line.
	var line []pixel.Blob

	for i := range wblobs {
		if onLine(wblobs[i]) && float64(wblobs[i].H) >= r.TextMinHeight*bh {
			line = append(line, wblobs[i])
		}
	}

	var inside []pixel.Blob

	for i := range line {
		if line[i].X >= open.X+open.W && line[i].X+line[i].W <= closeB.X {
			inside = append(inside, line[i])
		}
	}

	sort.SliceStable(inside, func(i, j int) bool { return inside[i].X < inside[j].X })

	if len(inside) < r.InsideMin {
		return valobj.Layout{}, false
	}

	for i := range inside {
		if float64(inside[i].H) > r.TextMaxHeight*bh {
			return valobj.Layout{}, false
		}
	}

	// The EXP number ends right before '['; walk left until a gap or the
	// taller label. Digit height comes from the % digits (same font): a
	// single digit can be shorter when the game scales its font by an odd
	// amount (a '1' was 9 px next to 11 px digits).
	dh := medianHeight(inside)

	var before []pixel.Blob

	for i := range line {
		if line[i].X+line[i].W <= open.X {
			before = append(before, line[i])
		}
	}

	sort.SliceStable(before, func(i, j int) bool { return before[i].X > before[j].X })

	var run []pixel.Blob

	edge := open.X

	for i := range before {
		b := before[i]
		if float64(edge-(b.X+b.W)) > r.NumberMaxGap*bh || float64(b.H) > r.TextMaxHeight*bh || float64(b.H) > r.NumberMaxHeight*dh {
			break
		}

		run = append(run, b)
		edge = b.X
	}

	top, bottom := int(cy-bh), int(cy+bh)
	right := closeB.X + closeB.W

	if len(run) == 0 {
		// No number: the game shows only "EXP. [58.47%]" once the EXP is
		// big. Only the label "EXP." tells that from HP/MP, so no label
		// means this isn't the EXP bar.
		dot, ok := f.labelDot(wblobs, open, bh)
		if !ok {
			return valobj.Layout{}, false
		}

		gh := f.glyphHeight(inside, bh)
		// The box starts where the number would (the class is read left
		// of it): a bit right of the dot.
		left := int(float64(dot.X) + r.LabelLead*gh)

		return valobj.Layout{
			GlyphHeight: gh,
			CenterY:     cy,
			Pct:         f.cells(inside, gh),
			Box:         valobj.Rect{X: left, Y: top, W: right - left, H: bottom - top},
			PercentOnly: true,
		}, true
	}

	// Left to right again.
	for i, j := 0, len(run)-1; i < j; i, j = i+1, j-1 {
		run[i], run[j] = run[j], run[i]
	}

	gh := f.glyphHeight(append(append([]pixel.Blob{}, run...), inside...), bh)

	return valobj.Layout{
		GlyphHeight: gh,
		CenterY:     cy,
		Exp:         f.cells(run, gh),
		Pct:         f.cells(inside, gh),
		Box:         valobj.Rect{X: run[0].X, Y: top, W: right - run[0].X, H: bottom - top},
	}, true
}

// glyphHeight is the median height of the blobs that are clearly narrower
// than tall (single digits), or the bracket's height when there is none.
func (f *ExpFinder) glyphHeight(blobs []pixel.Blob, bracketHeight float64) float64 {
	var narrow []pixel.Blob

	for i := range blobs {
		if float64(blobs[i].W) <= f.rules.NarrowBlob*float64(blobs[i].H) {
			narrow = append(narrow, blobs[i])
		}
	}

	if len(narrow) == 0 {
		return bracketHeight
	}

	return medianHeight(narrow)
}

// cells turns blobs into digit positions. A blob as wide as several digits
// (touching digits) is split evenly; a blob about as wide as tall is the
// percent sign.
func (f *ExpFinder) cells(blobs []pixel.Blob, gh float64) []valobj.Cell {
	pitch := f.rules.CellPitch * gh
	out := make([]valobj.Cell, 0, len(blobs))

	for i := range blobs {
		x, w, h := float64(blobs[i].X), float64(blobs[i].W), float64(blobs[i].H)

		if f.rules.WideMinWidth*h < w && w < f.rules.WideMaxWidth*gh {
			out = append(out, valobj.Cell{CenterX: x + w/2, Width: w, Wide: true})

			continue
		}

		n := max(1, int(math.RoundToEven((w+f.rules.CellSlack*gh)/pitch)))

		for k := range n {
			out = append(out, valobj.Cell{CenterX: x + (float64(k)+0.5)*w/float64(n), Width: w / float64(n)})
		}
	}

	return out
}

// labelDot finds the '.' of the label "EXP." just left of the bracket. The
// dot sits low, under the right side of the P, and two taller letters come
// before it. "HP" and "MP" have no such dot, and this holds at any size
// because it only compares the blobs with the bracket's height.
func (f *ExpFinder) labelDot(wblobs []pixel.Blob, bracket pixel.Blob, bh float64) (pixel.Blob, bool) {
	r := f.rules
	base := float64(bracket.Y + bracket.H)

	onBase := func(b pixel.Blob) bool {
		return math.Abs(float64(b.Y+b.H)-base) <= r.Baseline*bh
	}

	tall := func(b pixel.Blob) bool {
		return r.LetterMinHeight*bh <= float64(b.H) && float64(b.H) <= r.LetterMaxHeight*bh && onBase(b)
	}

	var dots []pixel.Blob

	for i := range wblobs {
		b := wblobs[i]
		if b.X+b.W <= bracket.X && float64(bracket.X-b.X) <= r.DotMaxDistance*bh &&
			float64(b.H) <= r.DotMaxSize*bh && float64(b.W) <= r.DotMaxSize*bh && onBase(b) {
			dots = append(dots, b)
		}
	}

	// Nearest to the bracket first.
	sort.SliceStable(dots, func(i, j int) bool { return dots[i].X > dots[j].X })

	for d := range dots {
		dot := dots[d]
		under := -1

		for i := range wblobs {
			p := wblobs[i]
			if tall(p) && float64(p.X)+r.DotUnderFrom*float64(p.W) <= float64(dot.X) && dot.X+dot.W <= p.X+p.W+1 &&
				float64(dot.Y) >= float64(p.Y)+r.DotLow*float64(p.H) {
				under = i

				break
			}
		}

		if under < 0 {
			continue
		}

		p := wblobs[under]

		// Two or more letters come before the dot: separate blobs, or
		// touching ones in one wide blob.
		if float64(p.W) >= r.LettersWide*bh {
			return dot, true
		}

		for i := range wblobs {
			e := wblobs[i]
			if tall(e) && float64(p.X-(e.X+e.W)) <= r.LetterGap*bh && e.X+e.W <= p.X+1 {
				return dot, true
			}
		}
	}

	return pixel.Blob{}, false
}

// leftHeavy is true for '[' (its stroke on the left) and false for ']': it
// compares the ink in the two halves of the blob's box.
func leftHeavy(c pixel.Components, b pixel.Blob) bool {
	half := max(1, b.W/2)
	left, right := 0, 0

	for y := b.Y; y < b.Y+b.H; y++ {
		row := c.Labels[y*c.Width+b.X : y*c.Width+b.X+b.W]

		for x := range half {
			if row[x] == b.Label {
				left++
			}

			if row[b.W-half+x] == b.Label {
				right++
			}
		}
	}

	return left > right
}

// medianHeight is the median of the blobs' heights (the mean of the middle
// two for an even count, as numpy's median), zero for none.
func medianHeight(blobs []pixel.Blob) float64 {
	if len(blobs) == 0 {
		return 0
	}

	heights := make([]int, len(blobs))

	for i := range blobs {
		heights[i] = blobs[i].H
	}

	sort.Ints(heights)

	mid := len(heights) / 2
	if len(heights)%2 == 1 {
		return float64(heights[mid])
	}

	return float64(heights[mid-1]+heights[mid]) / 2
}

// shiftLayout moves a layout by (dx, dy): from the searched area's pixels to
// the frame's.
func shiftLayout(lay valobj.Layout, dx, dy int) valobj.Layout {
	lay.CenterY += float64(dy)
	lay.Box.X += dx
	lay.Box.Y += dy

	for i := range lay.Exp {
		lay.Exp[i].CenterX += float64(dx)
	}

	for i := range lay.Pct {
		lay.Pct[i].CenterX += float64(dx)
	}

	return lay
}
