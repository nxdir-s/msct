package kit

import (
	"math"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Weight is one of the four weights of the typeface.
type Weight uint8

const (
	Regular Weight = iota
	SemiBold
	Bold
	ExtraBold

	weights int = 4
)

// String names the weight.
func (w Weight) String() string {
	switch w {
	case SemiBold:
		return "semibold"
	case Bold:
		return "bold"
	case ExtraBold:
		return "extrabold"
	default:
		return "regular"
	}
}

const (
	// MinTextSize is the smallest text drawn, in points: below it the
	// letters are no longer readable.
	MinTextSize float64 = 8

	// quarter is the step sizes are rounded to, so that a few faces serve
	// every text.
	quarter float64 = 4

	// Ellipsis ends a text that was cut to fit.
	Ellipsis string = "…"

	// SignClosed, SignOpen and SignNote are the marks of the log's table
	// ("▸", "▾" and "✎"): a row that can be opened,
	// one that is open, and a line with a note. SignUp and SignDown ("▲"
	// and "▼") are the card's arrows: the last five minutes faster or
	// slower than the session. The typeface has no glyph for them, so the
	// canvas draws them itself, each signEm of the text's size wide.
	SignClosed rune = '▸'
	SignOpen   rune = '▾'
	SignNote   rune = '✎'
	SignUp     rune = '▲'
	SignDown   rune = '▼'

	signs  string  = "▸▾✎▲▼"
	signEm float64 = 0.72
)

// isSign is true for a mark the canvas draws itself.
func isSign(r rune) bool {
	return r == SignClosed || r == SignOpen || r == SignNote || r == SignUp || r == SignDown
}

// Font is a weight at a size in points.
type Font struct {
	Weight Weight
	Size   float64
}

// Scaled is f at k times its size, and never below MinTextSize.
func (f Font) Scaled(k float64) Font {
	return Font{Weight: f.Weight, Size: max(MinTextSize, f.Size*k)}
}

// Typeface is the four font files, as bytes (TrueType).
type Typeface struct {
	Regular   []byte
	SemiBold  []byte
	Bold      []byte
	ExtraBold []byte
}

// ErrFont is a font file that could not be used.
type ErrFont struct {
	Weight string
	Err    error
}

func (e *ErrFont) Error() string {
	return "font " + e.Weight + ": " + e.Err.Error()
}

func (e *ErrFont) Unwrap() error {
	return e.Err
}

// faceKey names one face: a weight at a size in quarter points.
type faceKey struct {
	weight Weight
	size   int
}

// Fonts measures text and hands out faces. It is safe for use from several
// goroutines.
type Fonts struct {
	parsed [weights]*opentype.Font

	mu    sync.Mutex
	faces map[faceKey]font.Face
	buf   sfnt.Buffer
}

// NewFonts parses the typeface.
func NewFonts(t Typeface) (*Fonts, error) {
	files := [weights][]byte{t.Regular, t.SemiBold, t.Bold, t.ExtraBold}
	f := &Fonts{faces: map[faceKey]font.Face{}}

	for i := range files {
		parsed, err := opentype.Parse(files[i])
		if err != nil {
			return nil, &ErrFont{Weight: Weight(i).String(), Err: err}
		}

		f.parsed[i] = parsed
	}

	return f, nil
}

// Face is the face for fnt, made on first use. Text is laid out without
// hinting, so its width grows evenly with its size.
func (f *Fonts) Face(fnt Font) font.Face {
	key := faceKey{weight: min(fnt.Weight, ExtraBold), size: max(1, int(math.Round(fnt.Size*quarter)))}

	f.mu.Lock()
	defer f.mu.Unlock()

	if face, ok := f.faces[key]; ok {
		return face
	}

	// NewFace only fails for options it cannot take; these it can.
	size := float64(key.size) / quarter

	raw, err := opentype.NewFace(f.parsed[key.weight], &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingNone,
	})
	if err != nil {
		return nil
	}

	face := &kerned{Face: raw, font: f.parsed[key.weight], ppem: fixed.Int26_6(size*64 + 0.5)}
	f.faces[key] = face

	return face
}

// kerned is a face whose kerning grows with its size. The face of
// x/image's opentype package answers Kern with the pair's adjustment in the
// font's own units, the same at every size: far too tight in small text,
// and not the same share of the text at one pixel per point as at two, so
// that text measured in points was narrower than the same text drawn on a
// Retina display. The font itself is asked instead, with the face's pixels
// per em, and what is measured is what is drawn at every scale.
//
// The font's kerning tables are slow to search, and text is measured far
// more often than it changes, so each pair's answer is kept: pairs holds
// them, one entry for each pair of characters that stood side by side in
// some text of this size (a few thousand at most). The lock also keeps the
// buffer to one caller at a time.
type kerned struct {
	font.Face

	font *opentype.Font
	ppem fixed.Int26_6

	mu    sync.Mutex
	buf   sfnt.Buffer
	pairs map[[2]rune]fixed.Int26_6
}

// Kern is how much closer r1 stands to r0 than their widths say, at the
// face's size.
func (k *kerned) Kern(r0, r1 rune) fixed.Int26_6 {
	k.mu.Lock()
	defer k.mu.Unlock()

	pair := [2]rune{r0, r1}
	if adjust, ok := k.pairs[pair]; ok {
		return adjust
	}

	adjust := k.kern(r0, r1)

	if k.pairs == nil {
		k.pairs = map[[2]rune]fixed.Int26_6{}
	}

	k.pairs[pair] = adjust

	return adjust
}

// kern asks the font for the pair's kerning.
func (k *kerned) kern(r0, r1 rune) fixed.Int26_6 {
	x0, err := k.font.GlyphIndex(&k.buf, r0)
	if err != nil {
		return 0
	}

	x1, err := k.font.GlyphIndex(&k.buf, r1)
	if err != nil {
		return 0
	}

	adjust, err := k.font.Kern(&k.buf, x0, x1, k.ppem, font.HintingNone)
	if err != nil {
		return 0
	}

	return adjust
}

func points(v fixed.Int26_6) float64 {
	return float64(v) / 64
}

// Width is how wide text is in fnt, in points. A sign the canvas draws
// itself takes signEm of the text's size, whatever the typeface would give
// a character it does not have.
func (f *Fonts) Width(fnt Font, text string) float64 {
	face := f.Face(fnt)
	if face == nil {
		return 0
	}

	if !strings.ContainsAny(text, signs) {
		return points(font.MeasureString(face, text))
	}

	width, from := 0.0, 0

	for i, r := range text {
		if !isSign(r) {
			continue
		}

		width += points(font.MeasureString(face, text[from:i])) + fnt.Size*signEm
		from = i + utf8.RuneLen(r)
	}

	return width + points(font.MeasureString(face, text[from:]))
}

// Ascent is the distance from the top of a line of fnt to its baseline.
func (f *Fonts) Ascent(fnt Font) float64 {
	face := f.Face(fnt)
	if face == nil {
		return 0
	}

	return points(face.Metrics().Ascent)
}

// Height is the height of a line of fnt: ascent and descent.
func (f *Fonts) Height(fnt Font) float64 {
	face := f.Face(fnt)
	if face == nil {
		return 0
	}

	m := face.Metrics()

	return points(m.Ascent + m.Descent)
}

// CapHeight is the height of a capital letter or a digit of fnt.
func (f *Fonts) CapHeight(fnt Font) float64 {
	face := f.Face(fnt)
	if face == nil {
		return 0
	}

	return points(face.Metrics().CapHeight)
}

// Has is true when every weight of the typeface has a glyph for r.
func (f *Fonts) Has(r rune) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	for i := range f.parsed {
		index, err := f.parsed[i].GlyphIndex(&f.buf, r)
		if err != nil || index == 0 {
			return false
		}
	}

	return true
}

// Elide is text, cut and ended with an ellipsis when it is wider than
// width.
func (f *Fonts) Elide(fnt Font, text string, width float64) string {
	if f.Width(fnt, text) <= width {
		return text
	}

	runes := []rune(text)

	for n := len(runes) - 1; n > 0; n-- {
		cut := strings.TrimRight(string(runes[:n]), " ") + Ellipsis
		if f.Width(fnt, cut) <= width {
			return cut
		}
	}

	return ""
}

// Fit is the largest of sizes, tried in order, at which text is no wider
// than width; the last one when none fits.
func (f *Fonts) Fit(weight Weight, sizes []float64, text string, width float64) Font {
	fnt := Font{Weight: weight}

	for i := range sizes {
		fnt.Size = sizes[i]

		if f.Width(fnt, text) <= width {
			break
		}
	}

	return fnt
}

// Wrap breaks text into lines no wider than width, at spaces. A word wider
// than a line gets a line of its own.
func (f *Fonts) Wrap(fnt Font, text string, width float64) []string {
	words := strings.Fields(text)
	lines := []string{}
	line := ""

	for i := range words {
		if len(line) == 0 {
			line = words[i]

			continue
		}

		if f.Width(fnt, line+" "+words[i]) <= width {
			line += " " + words[i]

			continue
		}

		lines = append(lines, line)
		line = words[i]
	}

	if len(line) != 0 {
		lines = append(lines, line)
	}

	return lines
}
