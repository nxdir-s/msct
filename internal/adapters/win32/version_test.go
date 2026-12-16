package win32

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
)

// utf16z is s as NUL-terminated UTF-16, little-endian.
func utf16z(s string) []byte {
	units := append(utf16.Encode([]rune(s)), 0)
	b := make([]byte, 2*len(units))

	for i := range units {
		binary.LittleEndian.PutUint16(b[2*i:], units[i])
	}

	return b
}

// pad4 pads b with zeros to a multiple of 4 bytes.
func pad4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}

	return b
}

// vnode is one version resource node, as the resource compiler writes it.
// valueLength is the header's wValueLength: words for text, bytes
// otherwise.
func vnode(key string, text bool, value []byte, valueLength int, children ...[]byte) []byte {
	b := make([]byte, 6)
	binary.LittleEndian.PutUint16(b[2:], uint16(valueLength))

	if text {
		binary.LittleEndian.PutUint16(b[4:], 1)
	}

	b = pad4(append(b, utf16z(key)...))
	b = append(b, value...)

	for i := range children {
		b = append(pad4(b), children[i]...)
	}

	binary.LittleEndian.PutUint16(b[0:], uint16(len(b)))

	return b
}

// textNode is a String node: a key and its text.
func textNode(key, text string) []byte {
	value := utf16z(text)

	return vnode(key, true, value, len(value)/2)
}

// translation is a VarFileInfo naming the string tables, in order.
func translation(pairs ...uint16) []byte {
	value := make([]byte, 2*len(pairs))

	for i := range pairs {
		binary.LittleEndian.PutUint16(value[2*i:], pairs[i])
	}

	return vnode("VarFileInfo", true, nil, 0, vnode("Translation", false, value, len(value)))
}

// versionBlock is a VS_VERSIONINFO with a fixed file info and children.
func versionBlock(children ...[]byte) []byte {
	fixed := make([]byte, 52)
	binary.LittleEndian.PutUint32(fixed, 0xFEEF04BD)

	return vnode("VS_VERSION_INFO", false, fixed, len(fixed), children...)
}

func TestFileDescriptionOfTheListedLanguage(t *testing.T) {
	block := versionBlock(
		vnode("StringFileInfo", true, nil, 0,
			vnode("040704b0", true, nil, 0, textNode("CompanyName", "Firma"), textNode("FileDescription", "Spiel")),
			vnode("040904b0", true, nil, 0, textNode("CompanyName", "Company"), textNode("FileDescription", "MapleStory Classic")),
		),
		translation(0x0409, 0x04b0, 0x0407, 0x04b0),
	)

	text, ok := fileDescription(block)
	assert.True(t, ok)
	assert.Equal(t, "MapleStory Classic", text)
}

func TestFileDescriptionWithoutATranslation(t *testing.T) {
	block := versionBlock(
		vnode("StringFileInfo", true, nil, 0,
			vnode("040904B0", true, nil, 0, textNode("ProductName", "Something")),
			vnode("041104b0", true, nil, 0, textNode("FileDescription", "  Notepad  ")),
		),
	)

	text, ok := fileDescription(block)
	assert.True(t, ok)
	assert.Equal(t, "Notepad", text, "the first table that has one, without its spaces")
}

func TestFileDescriptionOfATranslationWithoutOne(t *testing.T) {
	block := versionBlock(
		vnode("StringFileInfo", true, nil, 0,
			vnode("040904b0", true, nil, 0, textNode("FileDescription", "")),
			vnode("000004b0", true, nil, 0, textNode("FileDescription", "Neutral")),
		),
		translation(0x0409, 0x04b0),
	)

	text, ok := fileDescription(block)
	assert.True(t, ok)
	assert.Equal(t, "Neutral", text)
}

func TestFileDescriptionWithAValueLengthTooLong(t *testing.T) {
	value := utf16z("Game")
	block := versionBlock(
		vnode("StringFileInfo", true, nil, 0,
			vnode("040904b0", true, nil, 0, vnode("FileDescription", true, value, 200)),
		),
	)

	text, ok := fileDescription(block)
	assert.True(t, ok)
	assert.Equal(t, "Game", text)
}

func TestNoFileDescription(t *testing.T) {
	_, ok := fileDescription(versionBlock(translation(0x0409, 0x04b0)))
	assert.False(t, ok, "no StringFileInfo")

	_, ok = fileDescription(vnode("SOMETHING_ELSE", false, nil, 0))
	assert.False(t, ok, "not a version resource")

	_, ok = fileDescription(nil)
	assert.False(t, ok)
}

func TestACutVersionBlockIsReadWithoutPanicking(t *testing.T) {
	block := versionBlock(
		vnode("StringFileInfo", true, nil, 0,
			vnode("040904b0", true, nil, 0, textNode("FileDescription", "MapleStory Classic")),
		),
		translation(0x0409, 0x04b0),
	)

	for n := range len(block) {
		cut := append([]byte(nil), block[:n]...)
		// The header still claims the whole length.
		assert.NotPanics(t, func() {
			_, _ = fileDescription(cut)
		})

		// The root claims only what is left, so its children are cut.
		if n >= 6 {
			binary.LittleEndian.PutUint16(cut[0:], uint16(n))
			assert.NotPanics(t, func() {
				_, _ = fileDescription(cut)
			})
		}
	}

	// A node that claims less than its own header.
	broken := append([]byte(nil), block...)
	binary.LittleEndian.PutUint16(broken[0:], 2)

	_, ok := fileDescription(broken)
	assert.False(t, ok)
}
