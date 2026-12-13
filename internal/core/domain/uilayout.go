package domain

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// UILayout says where the game's interface sits in its window and how big it
// is drawn: one rule for every reader.
//
// The game lays its interface out on a 1024 x 768 design area, centred left
// to right on the window's bottom edge, and then draws it bigger:
//
//   - UI Size "Default": by window height / 768, never below 1x.
//   - UI Size "Ideal": in whole steps, 1x below 1440 pixels tall and 2x from
//     there up.
//
// msct cannot see that setting, so a reader tries Candidates and keeps what
// fits; the EXP digit height, when known, says which one it is
// (ModeFromGlyphHeight).
//
// Heights are in frame pixels, which on a Retina display are the display's
// backing pixels: the game draws at those, so a 1366 x 768 point window is
// 1536 pixels tall here and its interface is at 2x.
//
// UILayout holds no state and may be used from any goroutine.
type UILayout struct {
	rules LayoutRules
}

// NewUILayout builds the layout rule from rules.Layout.
func NewUILayout(rules Rules) *UILayout {
	return &UILayout{rules: rules.Layout}
}

// DefaultScale is the UI scale with UI Size "Default": frame pixels per
// design pixel.
func (u *UILayout) DefaultScale(height int) float64 {
	return math.Max(1.0, float64(height)/u.rules.DesignHeight)
}

// IdealStep is the whole step the interface is drawn at with UI Size
// "Ideal".
func (u *UILayout) IdealStep(height int) int {
	if height >= u.rules.IdealDoubleHeight {
		return 2
	}

	return 1
}

// Candidates is the scales worth trying for a window height pixels tall,
// most likely first: Default, then Ideal's step, then the other whole steps
// in case the step rule is off. Two that are the same scale are one entry,
// with mode UIModeUnknown when the modes differ.
func (u *UILayout) Candidates(height int) []valobj.UIScale {
	pairs := u.mainPairs(height)

	for step := 1; step <= u.rules.MaxStep; step++ {
		if step != u.IdealStep(height) {
			pairs = append(pairs, valobj.UIScale{Mode: valobj.UIModeIdeal, Scale: float64(step)})
		}
	}

	return u.merge(pairs)
}

// mainPairs is Default and Ideal's own step.
func (u *UILayout) mainPairs(height int) []valobj.UIScale {
	return []valobj.UIScale{
		{Mode: valobj.UIModeDefault, Scale: u.DefaultScale(height)},
		{Mode: valobj.UIModeIdeal, Scale: float64(u.IdealStep(height))},
	}
}

// merge makes pairs with the same scale one, first ones first.
func (u *UILayout) merge(pairs []valobj.UIScale) []valobj.UIScale {
	out := make([]valobj.UIScale, 0, len(pairs))

	for i := range pairs {
		same := -1

		for j := range out {
			if math.Abs(out[j].Scale-pairs[i].Scale) <= u.rules.SameScale*pairs[i].Scale {
				same = j

				break
			}
		}

		switch {
		case same < 0:
			out = append(out, pairs[i])
		case out[same].Mode != pairs[i].Mode:
			out[same].Mode = valobj.UIModeUnknown
		}
	}

	return out
}

// DefaultGlyphHeight is the EXP digit height expected in a window height
// pixels tall with UI Size "Default".
func (u *UILayout) DefaultGlyphHeight(height int) float64 {
	pts := u.rules.DefaultGlyphHeights
	if len(pts) == 0 {
		return 0
	}

	h := float64(height)
	if h <= pts[0].WindowHeight {
		return pts[0].Height * h / pts[0].WindowHeight
	}

	for i := 1; i < len(pts); i++ {
		if h <= pts[i].WindowHeight {
			return pts[i-1].Height + (pts[i].Height-pts[i-1].Height)*(h-pts[i-1].WindowHeight)/(pts[i].WindowHeight-pts[i-1].WindowHeight)
		}
	}

	last := pts[len(pts)-1]

	return last.Height * h / last.WindowHeight
}

// ModeFromGlyphHeight is the mode and scale the EXP digit height says is
// set. It is false when it cannot tell: no height, both modes fit, or
// neither does. It only says which: the scale itself comes from the window,
// never from the digit height.
func (u *UILayout) ModeFromGlyphHeight(glyphHeight float64, height int) (valobj.UIScale, bool) {
	if !(glyphHeight > 0) {
		return valobj.UIScale{}, false
	}

	// Default and Ideal's own step first. Only when neither fits, the
	// other step; it counts only if it alone fits.
	sets := [][]valobj.UIScale{u.merge(u.mainPairs(height)), u.Candidates(height)}

	for s := range sets {
		var fits []valobj.UIScale

		for i := range sets[s] {
			expected := u.rules.GlyphHeightPerStep * sets[s][i].Scale
			if sets[s][i].Mode == valobj.UIModeDefault {
				expected = u.DefaultGlyphHeight(height)
			}

			if math.Abs(glyphHeight-expected) <= u.rules.GlyphHeightNear {
				fits = append(fits, sets[s][i])
			}
		}

		if len(fits) == 0 {
			continue
		}

		if len(fits) == 1 && fits[0].Mode != valobj.UIModeUnknown {
			return fits[0], true
		}

		return valobj.UIScale{}, false
	}

	return valobj.UIScale{}, false
}

// ToWindow is where the design-area point p is in a width x height window at
// this UI scale.
func (u *UILayout) ToWindow(p valobj.PointF, width, height int, scale float64) valobj.PointF {
	return valobj.PointF{
		X: float64(width)/2 + (p.X-u.rules.DesignWidth/2)*scale,
		Y: float64(height) - (u.rules.DesignHeight-p.Y)*scale,
	}
}

// ToDesign is the design-area point at window point p: the other way round.
func (u *UILayout) ToDesign(p valobj.PointF, width, height int, scale float64) valobj.PointF {
	return valobj.PointF{
		X: (p.X-float64(width)/2)/scale + u.rules.DesignWidth/2,
		Y: u.rules.DesignHeight - (float64(height)-p.Y)/scale,
	}
}

// SearchStrip is the bottom part of a width x height frame where the EXP
// text is looked for first.
func (u *UILayout) SearchStrip(width, height int) valobj.Rect {
	top := int(float64(height) * (1 - u.rules.SearchStrip))

	return valobj.Rect{X: 0, Y: top, W: width, H: height - top}
}
