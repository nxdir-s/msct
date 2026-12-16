package main

import (
	"encoding/binary"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	// verFixedSize is a VS_FIXEDFILEINFO: thirteen DWORDs.
	verFixedSize = 52
	// verSignature opens a VS_FIXEDFILEINFO.
	verSignature = 0xFEEF04BD
	// verStrucVersion is the VS_FIXEDFILEINFO version, 1.0.
	verStrucVersion = 0x00010000
	// verFileFlagsMask says which dwFileFlags bits are meaningful
	// (VS_FFI_FILEFLAGSMASK).
	verFileFlagsMask = 0x3F
	// verOSNTWindows32 is VOS_NT_WINDOWS32: the file is for Windows NT.
	verOSNTWindows32 = 0x00040004
	// verTypeApp is VFT_APP: the file is an application.
	verTypeApp = 1

	// verLangEnUS and verCodePageUnicode name the one string table: US
	// English in UTF-16 ("040904B0").
	verLangEnUS        = 0x0409
	verCodePageUnicode = 1200

	// verTypeBinary and verTypeText are a block's wType.
	verTypeBinary = 0
	verTypeText   = 1
)

// verBlock is one node of a VS_VERSIONINFO tree: the WORD header (wLength,
// wValueLength, wType), the key as UTF-16 with its terminator, padding to a
// DWORD, the value, then the children, each starting on a DWORD.
type verBlock struct {
	key string
	// value is the encoded value; valueLength is wValueLength as the
	// structure counts it (bytes for a binary value, WCHARs with the
	// terminator for a String).
	value       []byte
	valueLength int
	text        bool
	children    []verBlock
}

// utf16z is s as little-endian UTF-16 with a terminating NUL.
func utf16z(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 2*(len(units)+1))

	for i := range units {
		binary.LittleEndian.PutUint16(out[2*i:], units[i])
	}

	return out
}

// padTo4 appends zero bytes to b up to the next multiple of four.
func padTo4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}

	return b
}

// encode returns the block's bytes. wLength covers the header, the key, the
// padding after it, the value and every child with the padding before it,
// but not padding after the block's own last byte: the parent pads before
// its next child, as rc.exe does.
func (b *verBlock) encode() []byte {
	out := make([]byte, 6)
	out = append(out, utf16z(b.key)...)
	out = padTo4(out)
	out = append(out, b.value...)

	for i := range b.children {
		out = padTo4(out)
		out = append(out, b.children[i].encode()...)
	}

	binary.LittleEndian.PutUint16(out[0:], uint16(len(out)))
	binary.LittleEndian.PutUint16(out[2:], uint16(b.valueLength))

	wType := uint16(verTypeBinary)
	if b.text {
		wType = verTypeText
	}

	binary.LittleEndian.PutUint16(out[4:], wType)

	return out
}

// version is what the version resource says: the four numbers of the fixed
// part and the text the strings carry.
type version struct {
	numbers [4]uint16
	text    string
}

// parseVersion reads "1", "1.2", "1.2.3" or "1.2.3.4", each part 0 to 65535;
// a leading "v" is dropped. The strings keep the text as given.
func parseVersion(s string) (*version, error) {
	text := strings.TrimPrefix(s, "v")

	parts := strings.Split(text, ".")
	if len(text) == 0 || len(parts) > 4 {
		return nil, &ErrBadVersion{s}
	}

	v := &version{text: text}

	for i := range parts {
		n, err := strconv.ParseUint(parts[i], 10, 16)
		if err != nil {
			return nil, &ErrBadVersion{s}
		}

		v.numbers[i] = uint16(n)
	}

	return v, nil
}

// versionStrings are the StringFileInfo entries, in rc.exe's usual order.
// CompanyName is left out (msct has none), and so is LegalCopyright: the
// LICENSE is the AGPL's text and names no copyright holder.
func versionStrings(v *version) [][2]string {
	return [][2]string{
		{"FileDescription", "msct"},
		{"FileVersion", v.text},
		{"InternalName", "msct"},
		{"OriginalFilename", "msct.exe"},
		{"ProductName", "msct"},
		{"ProductVersion", v.text},
	}
}

// fixedInfo is the VS_FIXEDFILEINFO of v: an application for Windows NT,
// with no flags and no date.
func fixedInfo(v *version) []byte {
	out := make([]byte, verFixedSize)
	ms := uint32(v.numbers[0])<<16 | uint32(v.numbers[1])
	ls := uint32(v.numbers[2])<<16 | uint32(v.numbers[3])

	binary.LittleEndian.PutUint32(out[0:], verSignature)
	binary.LittleEndian.PutUint32(out[4:], verStrucVersion)
	binary.LittleEndian.PutUint32(out[8:], ms)
	binary.LittleEndian.PutUint32(out[12:], ls)
	binary.LittleEndian.PutUint32(out[16:], ms)
	binary.LittleEndian.PutUint32(out[20:], ls)
	binary.LittleEndian.PutUint32(out[24:], verFileFlagsMask)
	binary.LittleEndian.PutUint32(out[32:], verOSNTWindows32)
	binary.LittleEndian.PutUint32(out[36:], verTypeApp)

	return out
}

// encodeVersion returns the RT_VERSION resource of v: VS_VERSIONINFO with the
// fixed part, a StringFileInfo holding one US English UTF-16 table
// ("040904B0"), and a VarFileInfo whose Translation names that table.
func encodeVersion(v *version) []byte {
	pairs := versionStrings(v)
	strs := make([]verBlock, len(pairs))

	for i := range pairs {
		value := utf16z(pairs[i][1])
		strs[i] = verBlock{key: pairs[i][0], value: value, valueLength: len(value) / 2, text: true}
	}

	translation := make([]byte, 4)
	binary.LittleEndian.PutUint16(translation[0:], verLangEnUS)
	binary.LittleEndian.PutUint16(translation[2:], verCodePageUnicode)

	root := verBlock{
		key:         "VS_VERSION_INFO",
		value:       fixedInfo(v),
		valueLength: verFixedSize,
		children: []verBlock{
			{
				key:  "StringFileInfo",
				text: true,
				children: []verBlock{
					{key: "040904B0", text: true, children: strs},
				},
			},
			{
				key:  "VarFileInfo",
				text: true,
				children: []verBlock{
					{key: "Translation", value: translation, valueLength: len(translation)},
				},
			},
		},
	}

	return root.encode()
}
