package domain

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/internal/ports"
)

// What a look at the map name says when it gives none.
const (
	mapWhyNoBox     string = "the minimap's info box is not in the picture"
	mapWhyNoLine    string = "no line of text in the minimap's info box"
	mapWhyNoVotes   string = "the tries didn't agree on what it says"
	mapWhyNotListed string = "it isn't on the game's list of maps and the tries differ"
)

// MapName finds the minimap's info box by its colour and reads the map name
// in it: the lower line of white text, shown to the text recognizer in
// several versions whose answers are counted, then held against the game's
// list of maps. A name the list does not have is only taken when every try
// gave it: the recognizer drops a last "I" or swaps a letter in some tries,
// and the most common of those is a wrong name. It is never a guess.
//
// The list is injected (ports.Maps). With an empty list, as msct ships,
// every name is unlisted, so only names all tries agree on are read, and
// none is set right.
//
// It keeps nothing between calls but working memory; the text reader it
// holds keeps more, so one MapName belongs to the engine goroutine. It
// implements ports.MapName.
type MapName struct {
	rules MapNameRules
	lines textLines
	maps  ports.Maps
	// mask and work are FindBox's: the box's colour and its labelling.
	mask []uint8
	work pixel.Work
}

// NewMapName builds the reader from rules.Map and rules.Text, the text
// reader and the game's map list.
func NewMapName(rules Rules, text ports.TextReader, maps ports.Maps) *MapName {
	return &MapName{rules: rules.Map, lines: newTextLines(rules, text), maps: maps}
}

// FindBox is the minimap's info box inside area of the frame (an empty area
// is the whole frame): the largest patch of its light blue, cut to the info
// box's height, when it is as large as the box is. glyph is the EXP digit
// height. The box is in frame pixels.
func (m *MapName) FindBox(frame *valobj.Frame, area valobj.Rect, glyph float64) (valobj.Rect, bool) {
	if area.Empty() {
		area = valobj.Rect{W: frame.Width, H: frame.Height}
	}

	area = pixel.Clip(area, frame.Width, frame.Height)
	if area.Empty() || glyph <= 0 {
		return valobj.Rect{}, false
	}

	// Each pixel's HSV as HSVTable.HSV gives it, tested where it is made.
	mask := pixel.GrayIn(m.mask, area.W, area.H)
	m.mask = mask.Pix

	for y := range area.H {
		src := frame.Pix[(area.Y+y)*frame.Stride+area.X*4:]
		row := mask.Pix[y*area.W : (y+1)*area.W]

		for x := range row {
			c := m.lines.hsv.Of(src[x*4], src[x*4+1], src[x*4+2])

			if absInt(int(c.H)-m.rules.BoxHue) <= m.rules.HueNear &&
				absInt(int(c.S)-m.rules.BoxSat) <= m.rules.SatNear &&
				absInt(int(c.V)-m.rules.BoxVal) <= m.rules.ValNear {
				row[x] = 255
			}
		}
	}

	blobs := m.work.Label8(mask).Blobs
	if len(blobs) == 0 {
		return valobj.Rect{}, false
	}

	// The largest, the first of several as large.
	best := 0

	for i := range blobs {
		if blobs[i].Area > blobs[best].Area {
			best = i
		}
	}

	b := &blobs[best]
	// Just the info box, not the whole minimap.
	h := min(b.H, int(math.RoundToEven(m.rules.BoxMaxHeight*glyph)))

	if float64(b.W) < m.rules.BoxMinWidth*glyph || float64(h) < m.rules.BoxMinHeight*glyph {
		return valobj.Rect{}, false
	}

	return valobj.Rect{X: area.X + b.X, Y: area.Y + b.Y, W: b.W, H: h}, true
}

// Print is a rough picture of the text in box: its whiteness shrunk to a
// few pixels and cut in two. It is false when box lies outside the frame.
func (m *MapName) Print(frame *valobj.Frame, box valobj.Rect) (*valobj.MapPrint, bool) {
	box = pixel.Clip(box, frame.Width, frame.Height)
	if box.Empty() {
		return nil, false
	}

	small, ok := pixel.ResizeAreaAny(m.lines.white(frame, box), m.rules.PrintWidth, m.rules.PrintHeight)
	if !ok {
		return nil, false
	}

	print := &valobj.MapPrint{Width: small.Width, Height: small.Height, Pix: make([]uint8, small.Width*small.Height)}
	cut := float32(m.rules.PrintWhite)

	for y := range small.Height {
		for x := range small.Width {
			if small.Pix[y*small.Stride+x] > cut {
				print.Pix[y*small.Width+x] = 1
			}
		}
	}

	return print, true
}

// Changed is true when two prints show different text: more than
// Rules.Map.PrintChanged of their pixels differ. A missing print, or two
// of different sizes, are different.
func (m *MapName) Changed(a, b *valobj.MapPrint) bool {
	if a == nil || b == nil || len(a.Pix) != len(b.Pix) || len(a.Pix) == 0 {
		return true
	}

	differ := 0

	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			differ++
		}
	}

	return float64(differ)/float64(len(a.Pix)) > m.rules.PrintChanged
}

// Read reads the map name in box, the info box as FindBox gave it. glyph is
// the EXP digit height. The look's Text is the name, spelt as the game's
// list spells it when the list has it; it is empty, with the reason in Why,
// when no name is certain. The error is the text reader's: nothing could be
// asked.
func (m *MapName) Read(ctx context.Context, frame *valobj.Frame, box valobj.Rect, glyph float64, now time.Time) (valobj.TextLook, error) {
	box = pixel.Clip(box, frame.Width, frame.Height)

	// The map's icon is as wide as the box is tall: skipped.
	skip := int(m.rules.IconSkip * float64(box.H))
	text := valobj.Rect{X: box.X + skip, Y: box.Y, W: box.W - skip, H: box.H}

	if box.Empty() || text.Empty() || glyph <= 0 {
		return valobj.TextLook{Why: mapWhyNoBox}, nil
	}

	white := m.lines.white(frame, text)
	line := m.nameLine(pixel.Label8(above(white, m.rules.White)).Blobs, glyph)

	if len(line) == 0 {
		return valobj.TextLook{Why: mapWhyNoLine}, nil
	}

	x0, y0, x1, y1, tallest := line[0].X, line[0].Y, 0, 0, 0

	for i := range line {
		x0, y0 = min(x0, line[i].X), min(y0, line[i].Y)
		x1, y1 = max(x1, line[i].X+line[i].W), max(y1, line[i].Y+line[i].H)
		tallest = max(tallest, line[i].H)
	}

	pad := m.rules.Pad
	crop := pixel.Clip(valobj.Rect{X: max(0, x0-pad), Y: max(0, y0-pad), W: x1 + pad - max(0, x0-pad), H: y1 + pad - max(0, y0-pad)}, white.Width, white.Height)
	look := valobj.TextLook{Line: valobj.Rect{X: text.X + crop.X, Y: text.Y + crop.Y, W: crop.W, H: crop.H}}

	votes, err := m.lines.votes(ctx, cropPlane(white, crop), float64(tallest), now, m.maps.Clean)
	if err != nil {
		return look, err
	}

	voted := votes.best()
	name, n := voted.text, voted.n
	look.Votes, look.Tries = n, votes.total

	if n < m.rules.MinVotes {
		look.Why = mapWhyNoVotes

		return look, nil
	}

	listed, ok := m.maps.Find(name)

	switch {
	case ok:
		look.Text = listed.Name
	case n < votes.total:
		look.Why = mapWhyNotListed
	default:
		look.Text = name
	}

	return look, nil
}

// nameLine is the letters of the lowest line of text among blobs: the
// blobs of a letter's size, put into lines by the height of their centres,
// and of the lines with enough letters the last.
func (m *MapName) nameLine(blobs []pixel.Blob, glyph float64) []pixel.Blob {
	glyphs := make([]pixel.Blob, 0, len(blobs))

	for i := range blobs {
		h, w := float64(blobs[i].H), float64(blobs[i].W)

		if h >= m.rules.GlyphMinHeight*glyph && h <= m.rules.GlyphMaxHeight*glyph && w <= m.rules.GlyphMaxWidth*glyph {
			glyphs = append(glyphs, blobs[i])
		}
	}

	sort.SliceStable(glyphs, func(i, j int) bool { return blobCentre(&glyphs[i]) < blobCentre(&glyphs[j]) })

	var (
		best  []pixel.Blob
		start int
	)

	for i := 1; i <= len(glyphs); i++ {
		if i < len(glyphs) && math.Abs(blobCentre(&glyphs[i])-blobCentre(&glyphs[i-1])) <= m.rules.LineNear*glyph {
			continue
		}

		if i-start >= m.rules.LineMin {
			best = glyphs[start:i]
		}

		start = i
	}

	return best
}

// blobCentre is the height of a blob's centre.
func blobCentre(b *pixel.Blob) float64 {
	return float64(b.Y) + float64(b.H)/2
}
