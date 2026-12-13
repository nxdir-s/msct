package domain

import (
	"context"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/internal/ports"
)

// textLines is what the readers of white text (the map name, the class)
// share: how white a picture is, and the reading of one line by vote.
type textLines struct {
	rules TextRules
	text  ports.TextReader
	hsv   *pixel.HSVTable
}

// newTextLines builds the helper from rules.Text.
func newTextLines(rules Rules, text ports.TextReader) textLines {
	return textLines{rules: rules.Text, text: text, hsv: pixel.NewHSVTable()}
}

// white is how white each pixel of the part of f inside area is, 0 to 1:
// bright and without colour. The plane is as large as area clipped to f.
func (l *textLines) white(f *valobj.Frame, area valobj.Rect) valobj.Plane {
	hsv := l.hsv.HSV(f, area)
	out := pixel.NewPlane(hsv.V.Width, hsv.V.Height)

	valFrom, valSpan := float32(l.rules.WhiteValFrom), float32(l.rules.WhiteValSpan)
	satUntil, satSpan := float32(l.rules.WhiteSatUntil), float32(l.rules.WhiteSatSpan)

	for y := range out.Height {
		vs := hsv.V.Pix[y*hsv.V.Stride : y*hsv.V.Stride+out.Width]
		ss := hsv.S.Pix[y*hsv.S.Stride : y*hsv.S.Stride+out.Width]
		row := out.Pix[y*out.Stride : y*out.Stride+out.Width]

		for x := range row {
			row[x] = unit32((float32(vs[x])-valFrom)/valSpan) * unit32((satUntil-float32(ss[x]))/satSpan)
		}
	}

	return out
}

// unit32 is v held between 0 and 1.
func unit32(v float32) float32 {
	return min(max(v, 0), 1)
}

// above is the mask of the values of p greater than level.
func above(p valobj.Plane, level float64) valobj.Gray {
	mask := pixel.NewGray(p.Width, p.Height)
	cut := float32(level)

	for y := range p.Height {
		row := p.Pix[y*p.Stride : y*p.Stride+p.Width]
		out := mask.Pix[y*mask.Stride : y*mask.Stride+p.Width]

		for x := range row {
			if row[x] > cut {
				out[x] = 255
			}
		}
	}

	return mask
}

// cropPlane is the part of p inside r, clipped to p, with its own values.
func cropPlane(p valobj.Plane, r valobj.Rect) valobj.Plane {
	r = pixel.Clip(r, p.Width, p.Height)
	out := pixel.NewPlane(r.W, r.H)

	for y := range r.H {
		copy(out.Pix[y*out.Stride:y*out.Stride+r.W], p.Pix[(r.Y+y)*p.Stride+r.X:(r.Y+y)*p.Stride+r.X+r.W])
	}

	return out
}

// variants is one line of white text as the text recognizer is shown it:
// enlarged so its letters are each of Rules.Text.Heights pixels tall, and at
// every size once cut in two (text or not) and once in its greys, dark on
// white with a white border. glyph is the height of the line's letters in
// white's pixels.
func (l *textLines) variants(white valobj.Plane, glyph float64) []valobj.Gray {
	if white.Width == 0 || white.Height == 0 || glyph <= 0 {
		return nil
	}

	out := make([]valobj.Gray, 0, 2*len(l.rules.Heights))
	cut := float32(l.rules.Binary)
	border := l.rules.Border

	for i := range l.rules.Heights {
		s := l.rules.Heights[i] / glyph

		big, ok := pixel.ResizeCubicPlane(white, s, s)
		if !ok {
			continue
		}

		binary := pixel.NewGray(big.Width+2*border, big.Height+2*border)
		greys := pixel.NewGray(big.Width+2*border, big.Height+2*border)

		for j := range binary.Pix {
			binary.Pix[j], greys.Pix[j] = 255, 255
		}

		for y := range big.Height {
			row := big.Pix[y*big.Stride : y*big.Stride+big.Width]
			at := (y+border)*binary.Stride + border

			for x := range row {
				if row[x] > cut {
					binary.Pix[at+x] = 0
				}

				// 255 less the text, cut off below the point (a float to
				// uint8 conversion truncates).
				greys.Pix[at+x] = uint8(255 - unit32(row[x])*255)
			}
		}

		out = append(out, binary, greys)
	}

	return out
}

// textVotes is the answers of the tries at one line, counted. Answers stay
// in the order they first came in, which settles a tie: the earlier one
// wins.
type textVotes struct {
	texts  []string
	counts []int
	total  int
}

// add counts one answer.
func (v *textVotes) add(text string) {
	v.total++

	for i := range v.texts {
		if v.texts[i] == text {
			v.counts[i]++

			return
		}
	}

	v.texts = append(v.texts, text)
	v.counts = append(v.counts, 1)
}

// textVote is one answer and how many tries gave it.
type textVote struct {
	text string
	n    int
}

// best is the answer most tries gave, and how many.
func (v *textVotes) best() textVote {
	var top textVote

	for i := range v.texts {
		if v.counts[i] > top.n {
			top = textVote{text: v.texts[i], n: v.counts[i]}
		}
	}

	return top
}

// votes shows the line's variants to the text reader, all in one batch,
// and counts the answers that clean leaves something of.
func (l *textLines) votes(ctx context.Context, white valobj.Plane, glyph float64, now time.Time, clean func(string) string) (textVotes, error) {
	var votes textVotes

	if l.text == nil {
		return votes, &valobj.ErrUnsupported{Feature: "text recognition"}
	}

	lines, err := l.text.ReadLines(ctx, l.variants(white, glyph), now)
	if err != nil {
		return votes, err
	}

	for i := range lines {
		if text := clean(lines[i]); len(text) != 0 {
			votes.add(text)
		}
	}

	return votes, nil
}
