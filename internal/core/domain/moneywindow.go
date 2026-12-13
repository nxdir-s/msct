package domain

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// Window says which shop, storage or trade window is open in the frame, if
// any: mesos move at these windows without being earned. They are told apart
// by their buttons. Each has a column of same-sized buttons: a shop's green
// LEAVE STORE over the orange BUY ITEM; storage the same with a blue
// ORGANIZE ITEM under it; a trade's orange TRADE over the green CANCEL.
// Orange chat lines and lone buttons do not count.
func (m *MesosBox) Window(frame *valobj.Frame) valobj.MoneyWindow {
	if frame == nil || frame.Width <= 0 || frame.Height <= 0 {
		return valobj.MoneyNone
	}

	r := m.money
	pic := frame

	// A picture whose pixels are repeated is looked at at its own size:
	// the buttons are as big a part of it, and there is a quarter or a
	// ninth of it to look through.
	if rep := m.repeat(frame, valobj.Rect{W: frame.Width, H: frame.Height}); rep.n > 1 {
		pic = m.thinned(frame, rep.whole, rep.n)
	}

	// The window is looked at no bigger than LookWidth: the buttons stay
	// ten and more pixels tall.
	if scale := min(1.0, float64(r.LookWidth)/float64(pic.Width)); scale < 1 {
		small, ok := pixel.ResizeAreaInto(pic, scale, scale, m.look)
		if !ok {
			return valobj.MoneyNone
		}

		pic, m.look = small, small.Pix
	}

	colours := [3]ButtonColour{r.Orange, r.Green, r.Blue}
	boxes := m.paint(pic, colours)

	// Every window has an orange button with a green one above or below
	// it, so without either colour there is nothing to tell.
	orange := m.buttons(pic, 0, boxes[0])
	if len(orange) == 0 {
		return valobj.MoneyNone
	}

	green := m.buttons(pic, 1, boxes[1])
	if len(green) == 0 {
		return valobj.MoneyNone
	}

	var (
		blue             []pixel.Blob
		blueDone         bool
		shop, storage    bool
		trade, greenOver bool
	)

	for i := range orange {
		greenOver = false

		for j := range green {
			if m.below(green[j], orange[i]) {
				greenOver = true

				break
			}
		}

		if greenOver {
			if !blueDone {
				blue, blueDone = m.buttons(pic, 2, boxes[2]), true
			}

			under := false

			for j := range blue {
				if m.below(orange[i], blue[j]) {
					under = true

					break
				}
			}

			storage = storage || under
			shop = shop || !under

			continue
		}

		for j := range green {
			if m.below(orange[i], green[j]) {
				trade = true

				break
			}
		}
	}

	switch {
	case storage:
		return valobj.MoneyStorage
	case shop:
		return valobj.MoneyShop
	case trade:
		return valobj.MoneyTrade
	default:
		return valobj.MoneyNone
	}
}

// paint marks, for each of three button colours, the pixels of pic that
// have it, in the masks kept between looks, and which rows hold any. It
// returns the box round each colour's pixels (empty when it has none).
func (m *MesosBox) paint(pic *valobj.Frame, colours [3]ButtonColour) [3]valobj.Rect {
	w, h := pic.Width, pic.Height

	for c := range m.masks {
		if cap(m.masks[c]) < w*h {
			m.masks[c] = make([]uint8, w*h)
		}

		if cap(m.marked[c]) < h {
			m.marked[c] = make([]bool, h)
		}

		m.masks[c], m.marked[c] = m.masks[c][:w*h], m.marked[c][:h]
		clear(m.masks[c])
		clear(m.marked[c])
	}

	// No colour is duller than this, so a pixel that is needs no
	// conversion: most of a scene is told apart by two comparisons. (One
	// less than the saturation asked for, to stay clear of the
	// conversion's rounding.)
	minVal, minSat := int(colours[0].MinVal), int(colours[0].MinSat)

	for c := range colours {
		minVal, minSat = min(minVal, int(colours[c].MinVal)), min(minSat, int(colours[c].MinSat))
	}

	minSat = max(minSat-1, 0)

	var first, last [3]valobj.Point

	for c := range first {
		first[c], last[c] = valobj.Point{X: w, Y: h}, valobj.Point{X: -1, Y: -1}
	}

	for y := range h {
		row := pic.Pix[y*pic.Stride : y*pic.Stride+w*4]

		for x := range w {
			b, g, red := row[x*4], row[x*4+1], row[x*4+2]
			top := int(max(b, g, red))

			if top < minVal || (top-int(min(b, g, red)))*255 < minSat*top {
				continue
			}

			at := m.hsv.Of(b, g, red)

			for c := range colours {
				k := colours[c]
				if at.H < k.MinHue || at.H > k.MaxHue || at.S < k.MinSat || at.V < k.MinVal {
					continue
				}

				m.masks[c][y*w+x] = 1
				m.marked[c][y] = true
				first[c].X, first[c].Y = min(first[c].X, x), min(first[c].Y, y)
				last[c].X, last[c].Y = max(last[c].X, x), max(last[c].Y, y)
			}
		}
	}

	var boxes [3]valobj.Rect

	for c := range boxes {
		if last[c].X >= 0 {
			boxes[c] = valobj.Rect{X: first[c].X, Y: first[c].Y, W: last[c].X - first[c].X + 1, H: last[c].Y - first[c].Y + 1}
		}
	}

	return boxes
}

// buttons is every blob of button colour c that has a button's shape, in
// no particular order. box is the box round the colour's pixels.
//
// The buttons are the blobs left once the colour's gaps are closed over the
// whole picture. Closing reaches no further than half its square, so pixels
// with enough empty rows or columns between them cannot become one blob, and
// a blob is never taller or wider than the pixels it came from. So the
// picture is cut along its empty rows, each band along its empty columns,
// and only a piece large enough to hold a button is closed and looked at:
// the buttons found are the same, and a scene's scattered specks of orange
// cost nothing.
func (m *MesosBox) buttons(pic *valobj.Frame, c int, box valobj.Rect) []pixel.Blob {
	if box.Empty() {
		return nil
	}

	r := m.money
	reach := max(r.Close/2, r.Close-1-r.Close/2)
	apart := 2*reach + 1
	minWide := int(math.Ceil(r.MinAspect * float64(r.MinHeight)))
	mask := m.masks[c]

	var out []pixel.Blob

	if cap(m.filled) < box.W {
		m.filled = make([]bool, box.W)
	}

	filled := m.filled[:box.W]

	m.runs(m.marked[c][box.Y:box.Y+box.H], apart, func(from, to int) {
		if to-from < r.MinHeight {
			return
		}

		ya, yb := box.Y+from, box.Y+to
		clear(filled)

		for y := ya; y < yb; y++ {
			row := mask[y*pic.Width+box.X : y*pic.Width+box.X+box.W]

			for x := range row {
				if row[x] != 0 {
					filled[x] = true
				}
			}
		}

		m.runs(filled, apart, func(from, to int) {
			if to-from < minWide {
				return
			}

			out = append(out, m.shaped(pic, mask, valobj.Rect{X: box.X + from, Y: ya, W: to - from, H: yb - ya}, 2*reach)...)
		})
	})

	return out
}

// runs calls each for every stretch of set from its first true value to
// just past its last, where stretches with fewer than apart false values
// between them are one.
func (m *MesosBox) runs(set []bool, apart int, each func(from, to int)) {
	from, last := -1, -1

	for i := range set {
		if !set[i] {
			continue
		}

		if from >= 0 && i-last > apart {
			each(from, last+1)

			from = -1
		}

		if from < 0 {
			from = i
		}

		last = i
	}

	if from >= 0 {
		each(from, last+1)
	}
}

// shaped is the blobs with a button's shape among the mask's pixels inside
// piece, closed with room pixels round them (or the picture's edge).
func (m *MesosBox) shaped(pic *valobj.Frame, mask []uint8, piece valobj.Rect, room int) []pixel.Blob {
	r := m.money
	x0, y0 := max(piece.X-room, 0), max(piece.Y-room, 0)
	x1, y1 := min(piece.X+piece.W+room, pic.Width), min(piece.Y+piece.H+room, pic.Height)
	part := valobj.Gray{Pix: mask[y0*pic.Width+x0:], Stride: pic.Width, Width: x1 - x0, Height: y1 - y0}

	blobs := m.work.Label8(m.work.Close(part, r.Close)).Blobs

	var out []pixel.Blob

	for i := range blobs {
		b := blobs[i]
		w, h := float64(b.W), float64(b.H)

		if b.H >= r.MinHeight && r.MinAspect*h <= w && w <= r.MaxAspect*h && float64(b.Area) >= r.MinFill*w*h {
			b.X += x0
			b.Y += y0
			out = append(out, b)
		}
	}

	return out
}

// below is true when b is the next button down from a: the same left edge
// and width, and a little gap.
func (m *MesosBox) below(a, b pixel.Blob) bool {
	r := m.money
	w, h := float64(a.W), float64(a.H)
	gap := float64(b.Y - a.Y - a.H)

	return math.Abs(float64(a.X-b.X)) <= r.LeftTolerance*w && math.Abs(float64(a.W-b.W)) <= r.WidthTolerance*w && gap >= 0 && gap <= r.MaxGap*h
}
