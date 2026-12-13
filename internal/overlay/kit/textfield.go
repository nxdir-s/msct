package kit

import "unicode"

// Key is a key a text field or a panel acts on.
type Key uint8

const (
	KeyNone Key = iota
	KeyBackspace
	KeyDelete
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyEnter
	KeyEscape
)

// FieldEvent is what a key did to a text field.
type FieldEvent uint8

const (
	// FieldNone: nothing changed.
	FieldNone FieldEvent = iota
	// FieldEdited: the text or the caret changed.
	FieldEdited
	// FieldCommitted: Enter was pressed; the text is to be used.
	FieldCommitted
	// FieldCancelled: Escape was pressed; the text is what it was when
	// the field was focused.
	FieldCancelled
)

// TextField is one line of text the user can change: typing, Backspace and
// Delete, the arrow keys with Home and End, Enter to commit and Escape to
// take the change back. The caret is a position between two characters.
type TextField struct {
	Rect Rect
	ID   string
	Font Font

	// Max is the most characters the field takes; zero is no limit.
	Max int
	// Digits makes the field take digits only.
	Digits bool

	text    []rune
	caret   int
	focused bool
	// before is the text as it was when the field was focused.
	before []rune
}

// Text is what the field holds.
func (t *TextField) Text() string {
	return string(t.text)
}

// SetText replaces the text and puts the caret at its end.
func (t *TextField) SetText(text string) {
	t.text = t.accepted([]rune(text), 0)
	t.caret = len(t.text)
}

// Caret is the caret's position: the number of characters before it.
func (t *TextField) Caret() int {
	return t.caret
}

// Focused is true while the field takes the keyboard.
func (t *TextField) Focused() bool {
	return t.focused
}

// Focus gives the field the keyboard, with the caret at the end, and
// remembers the text for Escape.
func (t *TextField) Focus() {
	if t.focused {
		return
	}

	t.focused = true
	t.before = append([]rune(nil), t.text...)
	t.caret = len(t.text)
}

// Blur takes the keyboard away and keeps the text.
func (t *TextField) Blur() {
	t.focused = false
	t.before = nil
}

// accepted is the runes of in the field may hold, given that it already
// holds have of them.
func (t *TextField) accepted(in []rune, have int) []rune {
	out := make([]rune, 0, len(in))

	for i := range in {
		r := in[i]

		if t.Max > 0 && have+len(out) >= t.Max {
			break
		}

		if !unicode.IsPrint(r) || (t.Digits && (r < '0' || r > '9')) {
			continue
		}

		out = append(out, r)
	}

	return out
}

// Type puts text in at the caret: one typed character, or a paste. It
// reports whether anything was taken. A field without the keyboard takes
// nothing.
func (t *TextField) Type(text string) bool {
	if !t.focused {
		return false
	}

	in := t.accepted([]rune(text), len(t.text))
	if len(in) == 0 {
		return false
	}

	grown := make([]rune, 0, len(t.text)+len(in))
	grown = append(grown, t.text[:t.caret]...)
	grown = append(grown, in...)
	grown = append(grown, t.text[t.caret:]...)

	t.text = grown
	t.caret += len(in)

	return true
}

// Key takes one key press and says what it did.
func (t *TextField) Key(k Key) FieldEvent {
	if !t.focused {
		return FieldNone
	}

	switch k {
	case KeyBackspace:
		if t.caret == 0 {
			return FieldNone
		}

		t.text = append(t.text[:t.caret-1], t.text[t.caret:]...)
		t.caret--

		return FieldEdited
	case KeyDelete:
		if t.caret >= len(t.text) {
			return FieldNone
		}

		t.text = append(t.text[:t.caret], t.text[t.caret+1:]...)

		return FieldEdited
	case KeyLeft:
		return t.move(t.caret - 1)
	case KeyRight:
		return t.move(t.caret + 1)
	case KeyHome:
		return t.move(0)
	case KeyEnd:
		return t.move(len(t.text))
	case KeyEnter:
		t.Blur()

		return FieldCommitted
	case KeyEscape:
		t.text = t.before
		t.caret = len(t.text)
		t.Blur()

		return FieldCancelled
	default:
		return FieldNone
	}
}

// move puts the caret at to, kept inside the text.
func (t *TextField) move(to int) FieldEvent {
	to = min(len(t.text), max(0, to))
	if to == t.caret {
		return FieldNone
	}

	t.caret = to

	return FieldEdited
}

// fieldPad is the room between a field's edge and its text, as a part of
// its height.
const fieldPad float64 = 0.3

// TextX is where the field's text starts.
func (t *TextField) TextX() float64 {
	return t.Rect.X + t.Rect.H*fieldPad
}

// Room is the width the field's text has between its two paddings.
func (t *TextField) Room() float64 {
	return max(0, t.Rect.W-2*t.Rect.H*fieldPad)
}

// Shift is how far the text is moved to the left so that the caret stays
// inside the field: nothing while the text before the caret fits, and
// nothing in a field without the keyboard, which shows its text from the
// start.
func (t *TextField) Shift(f *Fonts) float64 {
	if !t.focused {
		return 0
	}

	return max(0, f.Width(t.Font, string(t.text[:t.caret]))-t.Room())
}

// CaretX is where the caret is drawn.
func (t *TextField) CaretX(f *Fonts) float64 {
	return t.TextX() + f.Width(t.Font, string(t.text[:t.caret])) - t.Shift(f)
}

// Click puts the caret between the two characters nearest to x. The text
// before a position only grows with the position, so the place is found by
// halving: a long note is not measured once for each of its characters.
func (t *TextField) Click(f *Fonts, x float64) {
	want := x + t.Shift(f) - t.TextX()
	before := func(i int) float64 {
		return f.Width(t.Font, string(t.text[:i]))
	}

	// at is the first position at or past the click.
	at, end := 0, len(t.text)

	for at < end {
		mid := (at + end) / 2

		if before(mid) < want {
			at = mid + 1
		} else {
			end = mid
		}
	}

	if at > 0 && want-before(at-1) <= before(at)-want {
		at--
	}

	t.caret = at
}

// Scaled is a copy of t at k times the size.
func (t TextField) Scaled(k float64) TextField {
	t.Rect = t.Rect.Scaled(k)
	t.Font = t.Font.Scaled(k)

	return t
}
