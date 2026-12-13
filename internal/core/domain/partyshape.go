package domain

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// partyFrame is the trusted pixels of the party bar's frame drawn at one
// scale, way and sub-pixel position, in a canvas h x w that starts off
// pixels before the bar's top left design pixel: pixel i is at
// (xs[i], ys[i]) and is expected to be expect[i].
type partyFrame struct {
	ys     []int32
	xs     []int32
	expect []float32
	h, w   int
	off    int
}

// partyFrameKey names one drawing.
type partyFrameKey struct {
	scale  float64
	block  bool
	qx, qy int
}

// partyAgreement is how well a drawing explains a picture: how many trusted
// pixels agree, how many were judged, and their mean error (each held at
// 120 at most).
type partyAgreement struct {
	agree  int
	judged int
	err    float64
}

// partyPainter draws the party bar's frame as the game shows it and holds it
// against a picture. It keeps the drawings it made (its bank) and is used by
// one goroutine.
type partyPainter struct {
	rules PartyRules
	shape *entity.PartyShape
	// dark and light are the frame and rim at design size with Margin
	// design pixels of nothing round them, row by row.
	dark, light []float32
	ph, pw      int
	bank        map[partyFrameKey]*partyFrame
	pen         glyphPen
	// across and down are reused tap rows, errs a reused row of errors.
	across, down []glyphTap
	errs         []float32
}

// newPartyPainter is a painter for shape.
func newPartyPainter(rules PartyRules, shape *entity.PartyShape) *partyPainter {
	m := int(rules.Margin)
	p := &partyPainter{
		rules: rules,
		shape: shape,
		ph:    shape.Height + 2*m,
		pw:    shape.Width + 2*m,
		bank:  map[partyFrameKey]*partyFrame{},
	}

	p.dark = make([]float32, p.ph*p.pw)
	p.light = make([]float32, p.ph*p.pw)

	for y := range shape.Height {
		for x := range shape.Width {
			p.dark[(y+m)*p.pw+x+m] = float32(shape.Dark[y*shape.Width+x])
			p.light[(y+m)*p.pw+x+m] = float32(shape.Light[y*shape.Width+x])
		}
	}

	return p
}

// frame is the drawing at sub-pixel position (qx, qy) / Quarter: the bar's
// top left design pixel lies off + q / Quarter pixels into the canvas. The
// sums are done as single precision matrix products do them (glyphMix).
func (p *partyPainter) frame(scale float64, block bool, qx, qy int) *partyFrame {
	key := partyFrameKey{scale: math.Round(scale*1e4) / 1e4, block: block, qx: qx, qy: qy}
	if got, ok := p.bank[key]; ok {
		return got
	}

	if len(p.bank) > p.rules.Bank {
		clear(p.bank)
	}

	off := p.rules.PadPixels + int(math.Ceil(p.rules.Margin*scale))
	h := int(math.Ceil(float64(p.shape.Height)*scale)) + 2*off + 1
	w := int(math.Ceil(float64(p.shape.Width)*scale)) + 2*off + 1
	q := float64(p.rules.Quarter)
	tx := float64(off) + float64(qx)/q
	ty := float64(off) + float64(qy)/q

	if cap(p.across) < w {
		p.across = make([]glyphTap, w)
	}

	if cap(p.down) < h {
		p.down = make([]glyphTap, h)
	}

	across, down := p.across[:w], p.down[:h]
	p.pen.taps(across, scale, tx-p.rules.Margin*scale, p.pw, block, true)
	p.pen.taps(down, scale, ty-p.rules.Margin*scale, p.ph, block, true)

	dark := p.paint(p.dark, across, down)
	light := p.paint(p.light, across, down)

	fr := &partyFrame{h: h, w: w, off: off}
	trust := float32(p.rules.Trust)

	for i := range dark {
		known := dark[i] + light[i]
		if known >= trust {
			fr.ys = append(fr.ys, int32(i/w))
			fr.xs = append(fr.xs, int32(i%w))
			fr.expect = append(fr.expect, float32(255)*light[i]/known)
		}
	}

	p.bank[key] = fr

	return fr
}

// paint is one plane drawn through the taps: its rows mixed first, then its
// columns, each mix two single precision products summed the way a matrix
// product sums them.
func (p *partyPainter) paint(plane []float32, across, down []glyphTap) []float32 {
	out := make([]float32, len(across)*len(down))
	mixed := make([]float32, p.pw)

	for y := range down {
		tap := down[y]
		if tap.firstShare == 0 && tap.secondShare == 0 {
			continue
		}

		first := plane[tap.first*p.pw : (tap.first+1)*p.pw]
		second := plane[tap.second*p.pw : (tap.second+1)*p.pw]

		for i := range mixed {
			mixed[i] = glyphMix(tap.firstShare, first[i], tap.secondShare, second[i])
		}

		row := out[y*len(across) : (y+1)*len(across)]

		for x := range row {
			row[x] = glyphMix(across[x].firstShare, mixed[across[x].first], across[x].secondShare, mixed[across[x].second])
		}
	}

	return out
}

// partyPlaced is a bar's drawing and the picture's pixel its canvas
// starts at.
type partyPlaced struct {
	fr *partyFrame
	at valobj.Point
}

// at is the drawing for a bar whose top left design pixel is at (ox, oy),
// and the picture's pixel its canvas starts at.
func (p *partyPainter) at(ox, oy, scale float64, block bool) partyPlaced {
	fx, fy := math.Floor(ox), math.Floor(oy)
	q := float64(p.rules.Quarter)
	fr := p.frame(scale, block, int(math.RoundToEven((ox-fx)*q)), int(math.RoundToEven((oy-fy)*q)))

	return partyPlaced{fr: fr, at: valobj.Point{X: int(fx) - fr.off, Y: int(fy) - fr.off}}
}

// deviation is how far the picture's pixel at i is off the value e: the
// largest channel difference. filtered: only a difference toward the middle
// counts.
func partyDeviation(pix []uint8, i int, e float32, filtered bool) float32 {
	most := float32(0)

	for c := range 3 {
		v := float32(pix[i+c])

		var d float32

		switch {
		case !filtered:
			d = float32(math.Abs(float64(v - e)))
		case e <= 127.5:
			d = max(v-e, 0)
		default:
			d = max(e-v, 0)
		}

		most = max(most, d)
	}

	return most
}

// agree is how well the frame drawn with its top left design pixel at
// (ox, oy) explains the picture; false when the drawing leaves it.
func (p *partyPainter) agree(f *valobj.Frame, ox, oy, scale float64, block, filtered bool) (partyAgreement, bool) {
	placed := p.at(ox, oy, scale, block)
	fr, at := placed.fr, placed.at
	if at.X < 0 || at.Y < 0 || at.Y+fr.h > f.Height || at.X+fr.w > f.Width {
		return partyAgreement{}, false
	}

	tol := float32(p.rules.Tolerance)

	if cap(p.errs) < len(fr.ys) {
		p.errs = make([]float32, len(fr.ys))
	}

	errs := p.errs[:len(fr.ys)]
	good := 0

	for i := range fr.ys {
		d := partyDeviation(f.Pix, (at.Y+int(fr.ys[i]))*f.Stride+(at.X+int(fr.xs[i]))*4, fr.expect[i], filtered)
		if d <= tol {
			good++
		}

		errs[i] = min(d, 120)
	}

	mean := float64(0)
	if len(errs) > 0 {
		mean = float64(pairwiseSum32(errs) / float32(len(errs)))
	}

	return partyAgreement{agree: good, judged: len(fr.ys), err: mean}, true
}

// partyInside is what agreeInside counts: the trusted pixels inside the
// picture that agree (good) and are judged, and all the drawing's.
type partyInside struct {
	good, judged, all int
}

// agreeInside is agree for a drawing that may leave the picture: the trusted
// pixels inside it agree and judged, all the drawing's.
func (p *partyPainter) agreeInside(f *valobj.Frame, ox, oy, scale float64, block, filtered bool) partyInside {
	placed := p.at(ox, oy, scale, block)
	fr, at := placed.fr, placed.at
	tol := float32(p.rules.Tolerance)
	in := partyInside{all: len(fr.ys)}

	for i := range fr.ys {
		x, y := at.X+int(fr.xs[i]), at.Y+int(fr.ys[i])
		if x < 0 || y < 0 || x >= f.Width || y >= f.Height {
			continue
		}

		in.judged++

		if partyDeviation(f.Pix, y*f.Stride+x*4, fr.expect[i], filtered) <= tol {
			in.good++
		}
	}

	return in
}

// corr is how well the picture follows the drawing's light and dark over the
// trusted pixels: Pearson's correlation of each pixel's mean channel with
// the drawing, 0 for a flat patch.
func (p *partyPainter) corr(f *valobj.Frame, ox, oy, scale float64, block bool) float64 {
	placed := p.at(ox, oy, scale, block)
	fr, at := placed.fr, placed.at
	if at.X < 0 || at.Y < 0 || at.Y+fr.h > f.Height || at.X+fr.w > f.Width || len(fr.ys) < 2 {
		return 0
	}

	n := float64(len(fr.ys))
	real := make([]float64, len(fr.ys))

	var mr, me float64

	for i := range fr.ys {
		k := (at.Y+int(fr.ys[i]))*f.Stride + (at.X+int(fr.xs[i]))*4
		real[i] = (float64(f.Pix[k]) + float64(f.Pix[k+1]) + float64(f.Pix[k+2])) / 3
		mr += real[i]
		me += float64(fr.expect[i])
	}

	mr /= n
	me /= n

	var sr, se, sre float64

	for i := range real {
		dr, de := real[i]-mr, float64(fr.expect[i])-me
		sr += dr * dr
		se += de * de
		sre += dr * de
	}

	if math.Sqrt(sr/n) < 1e-6 || math.Sqrt(se/n) < 1e-6 {
		return 0
	}

	return sre / math.Sqrt(sr*se)
}

// pairwiseSum32 sums xs in single precision the way numpy's add.reduce does
// (pairwise, eight running sums in blocks of up to 128), so that a mean
// error compares with another exactly as in the recorded answers.
func pairwiseSum32(xs []float32) float32 {
	n := len(xs)

	if n < 8 {
		s := float32(0)

		for i := range xs {
			s += xs[i]
		}

		return s
	}

	if n <= 128 {
		var r [8]float32

		copy(r[:], xs[:8])

		i := 8
		for ; i < n-n%8; i += 8 {
			for j := range r {
				r[j] += xs[i+j]
			}
		}

		s := ((r[0] + r[1]) + (r[2] + r[3])) + ((r[4] + r[5]) + (r[6] + r[7]))

		for ; i < n; i++ {
			s += xs[i]
		}

		return s
	}

	half := n / 2
	half -= half % 8

	return pairwiseSum32(xs[:half]) + pairwiseSum32(xs[half:])
}
