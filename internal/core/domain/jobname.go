package domain

import (
	"context"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
	"github.com/nxdir-s/msct/internal/ports"
)

// What a look at the class says when it gives none.
const (
	jobWhyOffScreen string = "the status bar is off screen here"
	jobWhyNoBar     string = "can't find the HP bar next to the class name"
	jobWhyNoLabel   string = "can't find the HP label"
	jobWhyNoName    string = "no class name found left of the HP bar"
	jobWhyNoVotes   string = "the tries didn't agree on what it says"
)

// JobName reads the class from the status bar ("Bandit"). The class sits on
// the line of the HP bar's label, right before it: the HP bar is found by
// its size and place, the label above its left end, and the last word left
// of the label on that line is shown to the text recognizer in several
// versions. The answer most tries gave is held against the game's classes;
// one that is like none of them is only kept when enough tries gave it. The
// character's name is on the line under it and is never looked at.
//
// The classes are injected (entity.DefaultJobs() in production). One
// JobName belongs to the engine goroutine, like the text reader it holds.
// It implements ports.JobName.
type JobName struct {
	rules JobRules
	lines textLines
	jobs  []string
}

// NewJobName builds the reader from rules.Job and rules.Text, the text
// reader and the classes the game has.
func NewJobName(rules Rules, text ports.TextReader, jobs []string) *JobName {
	return &JobName{rules: rules.Job, lines: newTextLines(rules, text), jobs: append([]string(nil), jobs...)}
}

// Read reads the class left of the EXP line. start is where the EXP number's
// first digit starts, on the bar's centre line, and glyph the EXP digit
// height. The look's Text is the class; it is empty, with the reason in Why,
// when none is certain, and its Line is the word that was read, in frame
// pixels. The error is the text reader's: nothing could be asked.
func (j *JobName) Read(ctx context.Context, frame *valobj.Frame, start valobj.PointF, glyph float64, now time.Time) (valobj.TextLook, error) {
	g := glyph
	if g <= 0 {
		return valobj.TextLook{Why: jobWhyOffScreen}, nil
	}

	top, left := max(0, int(start.Y-j.rules.Up*g)), max(0, int(start.X-j.rules.Left*g))
	bottom, right := int(start.Y+j.rules.Down*g), max(0, int(start.X-j.rules.Right*g))

	region := pixel.Clip(valobj.Rect{X: left, Y: top, W: right - left, H: bottom - top}, frame.Width, frame.Height)
	if bottom <= top || right <= left || region.Empty() {
		return valobj.TextLook{Why: jobWhyOffScreen}, nil
	}

	white := j.lines.white(frame, region)
	// Thin letters: a gentle white check.
	blobs := pixel.Label8(above(white, j.rules.White)).Blobs

	bar, ok := j.bar(blobs, g)

	if !ok && j.rules.BarWhite > 0 && j.rules.BarWhite < j.rules.White {
		// An interface the game has smoothed to a size between two whole
		// ones (the owner's full screen, 1.32) draws the bar's thin white
		// outline too faintly for the letters' white check, and it falls to
		// pieces. The bar alone is looked for once more with a gentler one;
		// the label and the letters are still the blobs of the first.
		bar, ok = j.bar(pixel.Label8(above(white, j.rules.BarWhite)).Blobs, g)
	}

	if !ok {
		return valobj.TextLook{Why: jobWhyNoBar}, nil
	}

	labelTop, labelBottom, labelled := 0, 0, false

	for i := range blobs {
		b := &blobs[i]

		if float64(b.X) >= float64(bar.X)-j.rules.LabelBefore*g && float64(b.X) <= float64(bar.X)+j.rules.LabelAfter*g &&
			float64(b.Y+b.H) <= float64(bar.Y)+j.rules.LabelBelow*g &&
			float64(b.H) >= j.rules.LabelMinHeight*g && float64(b.H) <= j.rules.LabelMaxHeight*g {
			if !labelled {
				labelTop, labelBottom, labelled = b.Y, b.Y+b.H, true
			}

			labelTop, labelBottom = min(labelTop, b.Y), max(labelBottom, b.Y+b.H)
		}
	}

	if !labelled {
		return valobj.TextLook{Why: jobWhyNoLabel}, nil
	}

	row := make([]pixel.Blob, 0, len(blobs))

	for i := range blobs {
		b := &blobs[i]

		if float64(b.X+b.W) <= float64(bar.X)-j.rules.RowBefore*g && float64(b.Y) >= float64(labelTop)-j.rules.RowAbove*g &&
			float64(b.Y+b.H) <= float64(labelBottom)+j.rules.RowBelow*g && float64(b.H) >= j.rules.RowMinHeight*g {
			row = append(row, *b)
		}
	}

	if len(row) < j.rules.RowMin {
		return valobj.TextLook{Why: jobWhyNoName}, nil
	}

	sort.SliceStable(row, func(a, b int) bool { return row[a].X < row[b].X })

	// The letters right before "HP": the last word of the row.
	first, end := 0, row[0].X+row[0].W

	for i := 1; i < len(row); i++ {
		if float64(row[i].X-end) > j.rules.WordGap*g {
			first, end = i, row[i].X+row[i].W

			continue
		}

		end = max(end, row[i].X+row[i].W)
	}

	word := row[first:]
	pad := int(j.rules.Pad * g)
	x0, x1, tallest := word[0].X, 0, 0

	for i := range word {
		x0, x1, tallest = min(x0, word[i].X), max(x1, word[i].X+word[i].W), max(tallest, word[i].H)
	}

	xa, ya := max(0, x0-pad), max(0, labelTop-pad)
	crop := pixel.Clip(valobj.Rect{X: xa, Y: ya, W: x1 + pad - xa, H: labelBottom + pad - ya}, white.Width, white.Height)
	look := valobj.TextLook{Line: valobj.Rect{X: region.X + crop.X, Y: region.Y + crop.Y, W: crop.W, H: crop.H}}

	line, height := cropPlane(white, crop), float64(tallest)

	if height > j.rules.ReadHeight {
		// Big screens: read at small-window size, where this font reads
		// best.
		k := j.rules.ReadHeight / height

		if small, ok := pixel.ShrinkPlane(line, k, k); ok {
			line, height = small, j.rules.ReadHeight
		}
	}

	votes, err := j.lines.votes(ctx, line, height, now, j.clean)
	if err != nil {
		return look, err
	}

	voted := votes.best()
	text, n := voted.text, voted.n
	look.Votes, look.Tries = n, votes.total

	if n < j.rules.MinVotes {
		look.Why = jobWhyNoVotes
		if len(text) != 0 {
			look.Why += " (best guess: " + text + ")"
		}

		return look, nil
	}

	// The class most like it; of several as alike, the one whose name
	// sorts last.
	best, score := "", -1.0

	for i := range j.jobs {
		s := matchRatio(strings.ToLower(text), strings.ToLower(j.jobs[i]))

		if s > score || (s == score && j.jobs[i] > best) {
			best, score = j.jobs[i], s
		}
	}

	switch {
	case len(j.jobs) != 0 && score >= j.rules.Alike:
		look.Text = best
	case n >= j.rules.KeepVotes:
		look.Text = titleCase(text)
	default:
		look.Why = "it reads \"" + text + "\", which isn't a class it knows"
	}

	return look, nil
}

// bar is the HP bar among blobs: the leftmost of the bar's size and place.
// It is not to be mixed up with the panels' light borders; the MP bar is
// right of it.
func (j *JobName) bar(blobs []pixel.Blob, g float64) (pixel.Blob, bool) {
	hp := -1

	for i := range blobs {
		w, h, x := float64(blobs[i].W), float64(blobs[i].H), float64(blobs[i].X)

		if w >= j.rules.BarMinWidth*g && w <= j.rules.BarMaxWidth*g && h >= j.rules.BarMinHeight*g && h <= j.rules.BarMaxHeight*g &&
			x >= j.rules.BarMinX*g && x <= j.rules.BarMaxX*g && (hp < 0 || blobs[i].X < blobs[hp].X) {
			hp = i
		}
	}

	if hp < 0 {
		return pixel.Blob{}, false
	}

	return blobs[hp], true
}

// clean is a class name as the text recognizer gave it with only the
// characters a class name has and single spaces; it is empty when fewer than
// Rules.Job.MinName characters are left.
func (j *JobName) clean(text string) string {
	kept := make([]rune, 0, len(text))

	for _, r := range text {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || strings.ContainsRune("(),/ ", r) {
			kept = append(kept, r)
		}
	}

	name := strings.Join(strings.Fields(string(kept)), " ")
	if len(name) < j.rules.MinName {
		return ""
	}

	return name
}

// titleCase is text with every word's first letter a capital and the rest
// small, as Python's str.title makes it.
func titleCase(text string) string {
	out := make([]rune, 0, len(text))
	inWord := false

	for _, r := range text {
		switch {
		case !unicode.IsLetter(r):
			inWord = false
		case inWord:
			r = unicode.ToLower(r)
		default:
			r, inWord = unicode.ToUpper(r), true
		}

		out = append(out, r)
	}

	return string(out)
}
