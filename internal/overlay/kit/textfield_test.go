package kit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTextFieldTyping(t *testing.T) {
	field := &TextField{}

	// Without the keyboard nothing is taken.
	assert.False(t, field.Type("a"))
	assert.Equal(t, FieldNone, field.Key(KeyBackspace))
	assert.Equal(t, "", field.Text())

	field.Focus()
	require.True(t, field.Focused())

	assert.True(t, field.Type("h"))
	assert.True(t, field.Type("i"))
	assert.Equal(t, "hi", field.Text())
	assert.Equal(t, 2, field.Caret())

	// Typing goes in at the caret.
	assert.Equal(t, FieldEdited, field.Key(KeyLeft))
	assert.True(t, field.Type("é"))
	assert.Equal(t, "héi", field.Text())
	assert.Equal(t, 2, field.Caret())

	// What cannot be shown is not taken.
	assert.False(t, field.Type("\t"))
	assert.False(t, field.Type("\x7f"))
	assert.Equal(t, "héi", field.Text())
}

func TestTextFieldCaret(t *testing.T) {
	field := &TextField{}
	field.SetText("level")
	field.Focus()

	assert.Equal(t, 5, field.Caret(), "the caret starts at the end")
	assert.Equal(t, FieldNone, field.Key(KeyRight), "and does not leave the text")
	assert.Equal(t, FieldNone, field.Key(KeyEnd))

	assert.Equal(t, FieldEdited, field.Key(KeyHome))
	assert.Equal(t, 0, field.Caret())
	assert.Equal(t, FieldNone, field.Key(KeyLeft))
	assert.Equal(t, FieldNone, field.Key(KeyHome))

	assert.Equal(t, FieldEdited, field.Key(KeyRight))
	assert.Equal(t, FieldEdited, field.Key(KeyRight))
	assert.Equal(t, 2, field.Caret())

	assert.Equal(t, FieldEdited, field.Key(KeyEnd))
	assert.Equal(t, 5, field.Caret())
	assert.Equal(t, FieldNone, field.Key(KeyNone))
}

func TestTextFieldBackspaceAndDelete(t *testing.T) {
	field := &TextField{}
	field.SetText("12345")
	field.Focus()

	assert.Equal(t, FieldEdited, field.Key(KeyBackspace))
	assert.Equal(t, "1234", field.Text())
	assert.Equal(t, 4, field.Caret())

	field.Key(KeyLeft)
	field.Key(KeyLeft)

	// Backspace takes the character before the caret, Delete the one
	// after it.
	assert.Equal(t, FieldEdited, field.Key(KeyBackspace))
	assert.Equal(t, "134", field.Text())
	assert.Equal(t, 1, field.Caret())

	assert.Equal(t, FieldEdited, field.Key(KeyDelete))
	assert.Equal(t, "14", field.Text())
	assert.Equal(t, 1, field.Caret())

	field.Key(KeyBackspace)
	assert.Equal(t, FieldNone, field.Key(KeyBackspace), "nothing before the caret")
	assert.Equal(t, "4", field.Text())

	field.Key(KeyDelete)
	assert.Equal(t, FieldNone, field.Key(KeyDelete), "nothing after the caret")
	assert.Equal(t, "", field.Text())
	assert.Equal(t, 0, field.Caret())
}

func TestTextFieldEnterCommits(t *testing.T) {
	field := &TextField{}
	field.SetText("15")
	field.Focus()
	field.Type("0")

	assert.Equal(t, FieldCommitted, field.Key(KeyEnter))
	assert.Equal(t, "150", field.Text())
	assert.False(t, field.Focused(), "Enter gives the keyboard back")
	assert.Equal(t, FieldNone, field.Key(KeyEnter))
}

func TestTextFieldEscapeTakesTheChangeBack(t *testing.T) {
	field := &TextField{}
	field.SetText("15")
	field.Focus()
	field.Key(KeyBackspace)
	field.Key(KeyBackspace)
	field.Type("999")

	assert.Equal(t, FieldCancelled, field.Key(KeyEscape))
	assert.Equal(t, "15", field.Text())
	assert.Equal(t, 2, field.Caret())
	assert.False(t, field.Focused())

	// What was committed is what the next Escape goes back to.
	field.Focus()
	field.Type("0")
	field.Key(KeyEnter)
	field.Focus()
	field.Type("7")
	field.Key(KeyEscape)
	assert.Equal(t, "150", field.Text())

	// Focusing a focused field does not forget what it started from.
	field.Focus()
	field.Type("1")
	field.Focus()
	field.Key(KeyEscape)
	assert.Equal(t, "150", field.Text())
}

func TestTextFieldLimits(t *testing.T) {
	field := &TextField{Max: 4, Digits: true}
	field.Focus()

	assert.False(t, field.Type("x"), "digits only")
	assert.True(t, field.Type("1"))

	// A paste: what fits and is a digit is taken.
	assert.True(t, field.Type("2a3 4567"))
	assert.Equal(t, "1234", field.Text())
	assert.False(t, field.Type("5"), "full")

	field.Key(KeyBackspace)
	assert.True(t, field.Type("9"))
	assert.Equal(t, "1239", field.Text())

	field.SetText("12ab345678")
	assert.Equal(t, "1234", field.Text(), "SetText keeps to the limits too")
	assert.Equal(t, 4, field.Caret())
}

func TestTextFieldCaretPositionAndClick(t *testing.T) {
	fonts := testFonts(t)
	field := &TextField{Rect: Rect{X: 100, Y: 10, W: 80, H: 30}, Font: Font{Weight: Bold, Size: 13}}
	field.SetText("1500")
	field.Focus()

	start := field.TextX()
	assert.InDelta(t, 100+30*fieldPad, start, 0.001)
	assert.InDelta(t, start+fonts.Width(field.Font, "1500"), field.CaretX(fonts), 0.001)

	field.Key(KeyHome)
	assert.InDelta(t, start, field.CaretX(fonts), 0.001)

	// A click puts the caret at the nearest gap between characters.
	field.Click(fonts, start+fonts.Width(field.Font, "15")+0.5)
	assert.Equal(t, 2, field.Caret())

	field.Click(fonts, 0)
	assert.Equal(t, 0, field.Caret())

	field.Click(fonts, 10_000)
	assert.Equal(t, 4, field.Caret())

	scaled := field.Scaled(2)
	assert.Equal(t, Rect{X: 200, Y: 20, W: 160, H: 60}, scaled.Rect)
	assert.Equal(t, "1500", scaled.Text())
	assert.Equal(t, 26.0, scaled.Font.Size)
}

// A text longer than its field is moved so that the caret stays in sight
// while it is typed, and a click lands on the character under it.
func TestTextFieldLongText(t *testing.T) {
	fonts := testFonts(t)
	field := &TextField{Rect: Rect{X: 100, Y: 10, W: 120, H: 30}, Font: Font{Weight: Regular, Size: 12}}
	text := "a note that goes on for much longer than the field it is typed into is wide"
	field.SetText(text)

	room := field.Room()
	assert.InDelta(t, 120-2*30*fieldPad, room, 0.001)
	assert.Greater(t, fonts.Width(field.Font, text), room)

	// Without the keyboard it shows its start.
	assert.Zero(t, field.Shift(fonts))

	// With it the caret is at the end, at the field's right edge.
	field.Focus()
	assert.InDelta(t, fonts.Width(field.Font, text)-room, field.Shift(fonts), 0.001)
	assert.InDelta(t, field.TextX()+room, field.CaretX(fonts), 0.001)
	assert.LessOrEqual(t, field.CaretX(fonts), field.Rect.Right())

	// A click in the shifted text finds the character that is drawn
	// there.
	shift := field.Shift(fonts)
	want := len([]rune(text)) - 6
	field.Click(fonts, field.TextX()+fonts.Width(field.Font, string([]rune(text)[:want]))-shift+0.2)
	assert.Equal(t, want, field.Caret())

	// At the start nothing is shifted.
	field.Key(KeyHome)
	assert.Zero(t, field.Shift(fonts))
	assert.InDelta(t, field.TextX(), field.CaretX(fonts), 0.001)

	field.Click(fonts, field.TextX()+fonts.Width(field.Font, "a no")+0.2)
	assert.Equal(t, 4, field.Caret())

	// A click between two characters takes the nearer gap, as it does in
	// a short text.
	half := fonts.Width(field.Font, "a not") - fonts.Width(field.Font, "a no")
	field.Click(fonts, field.TextX()+fonts.Width(field.Font, "a no")+half*0.8)
	assert.Equal(t, 5, field.Caret())

	// A field too narrow for its paddings has no room, and breaks nothing.
	narrow := &TextField{Rect: Rect{W: 10, H: 30}, Font: Font{Size: 12}}
	narrow.SetText("abc")
	narrow.Focus()
	assert.Zero(t, narrow.Room())
	assert.Greater(t, narrow.Shift(fonts), 0.0)
}
