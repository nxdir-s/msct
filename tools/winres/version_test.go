package main

import (
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// header is a version block's wLength, wValueLength and wType.
type header struct {
	length, valueLength, typ uint16
}

func headerAt(b []byte, at int) header {
	return header{
		binary.LittleEndian.Uint16(b[at:]),
		binary.LittleEndian.Uint16(b[at+2:]),
		binary.LittleEndian.Uint16(b[at+4:]),
	}
}

// TestVersionBlockLayout checks the version resource of 0.9.0 against
// offsets and lengths worked out by hand. Every block starts on a DWORD; a
// key is padded to a DWORD before its value; a block's wLength ends at its
// last byte, and its parent pads before the next child.
//
//	  0 VS_VERSION_INFO  6 + 32 (key) + 2 (pad) + 52 (fixed)       = 92, + children = 512
//	 92 StringFileInfo   6 + 30                                     = 36, + 316      = 352
//	128 040904B0         6 + 18                                     = 24, + strings  = 316
//	152 FileDescription  6 + 32 + 2 + 10 ("msct")                   = 50
//	204 FileVersion      6 + 24 + 2 + 12 ("0.9.0")                  = 44
//	248 InternalName     6 + 26 + 10 ("msct")                       = 42
//	292 OriginalFilename 6 + 34 + 18 ("msct.exe")                   = 58
//	352 ProductName      6 + 24 + 2 + 10                            = 42
//	396 ProductVersion   6 + 30 + 12                                = 48 (ends at 444)
//	444 VarFileInfo      6 + 24 + 2                                 = 32, + 36       = 68
//	476 Translation      6 + 24 + 2 + 4 (0x0409, 1200)              = 36 (ends at 512)
func TestVersionBlockLayout(t *testing.T) {
	v, err := parseVersion("0.9.0")
	require.NoError(t, err)

	b := encodeVersion(v)
	require.Len(t, b, 512)

	for _, tc := range []struct {
		at   int
		key  string
		want header
	}{
		{0, "VS_VERSION_INFO", header{512, 52, 0}},
		{92, "StringFileInfo", header{352, 0, 1}},
		{128, "040904B0", header{316, 0, 1}},
		{152, "FileDescription", header{50, 5, 1}},
		{204, "FileVersion", header{44, 6, 1}},
		{248, "InternalName", header{42, 5, 1}},
		{292, "OriginalFilename", header{58, 9, 1}},
		{352, "ProductName", header{42, 5, 1}},
		{396, "ProductVersion", header{48, 6, 1}},
		{444, "VarFileInfo", header{68, 0, 1}},
		{476, "Translation", header{36, 4, 0}},
	} {
		t.Run(tc.key, func(t *testing.T) {
			assert.Zero(t, tc.at%4, "every block starts on a DWORD")
			assert.Equal(t, tc.want, headerAt(b, tc.at))

			key := utf16z(tc.key)
			assert.Equal(t, key, b[tc.at+6:tc.at+6+len(key)])
		})
	}

	// The fixed part, after the key and its padding.
	fixed := b[40:92]
	assert.Equal(t, uint32(0xFEEF04BD), binary.LittleEndian.Uint32(fixed[0:]))
	assert.Equal(t, uint32(0x00010000), binary.LittleEndian.Uint32(fixed[4:]))
	assert.Equal(t, uint32(0x00000009), binary.LittleEndian.Uint32(fixed[8:]), "file version MS: 0.9")
	assert.Equal(t, uint32(0), binary.LittleEndian.Uint32(fixed[12:]), "file version LS: 0.0")
	assert.Equal(t, uint32(0x00000009), binary.LittleEndian.Uint32(fixed[16:]), "product version MS")
	assert.Equal(t, uint32(0x3F), binary.LittleEndian.Uint32(fixed[24:]))
	assert.Equal(t, uint32(0x00040004), binary.LittleEndian.Uint32(fixed[32:]), "VOS_NT_WINDOWS32")
	assert.Equal(t, uint32(1), binary.LittleEndian.Uint32(fixed[36:]), "VFT_APP")

	// String values sit after the key's padding.
	assert.Equal(t, utf16z("msct"), b[192:202])
	assert.Equal(t, utf16z("0.9.0"), b[236:248])
	assert.Equal(t, utf16z("msct.exe"), b[332:350])

	// Translation: US English, code page 1200.
	assert.Equal(t, []byte{0x09, 0x04, 0xB0, 0x04}, b[508:512])
}

func TestVersionFixedPartHoldsAllFourNumbers(t *testing.T) {
	v, err := parseVersion("v1.2.3.4")
	require.NoError(t, err)
	assert.Equal(t, "1.2.3.4", v.text)

	fixed := fixedInfo(v)
	assert.Equal(t, uint32(0x00010002), binary.LittleEndian.Uint32(fixed[8:]))
	assert.Equal(t, uint32(0x00030004), binary.LittleEndian.Uint32(fixed[12:]))
	assert.Equal(t, uint32(0x00010002), binary.LittleEndian.Uint32(fixed[16:]))
	assert.Equal(t, uint32(0x00030004), binary.LittleEndian.Uint32(fixed[20:]))
}

func TestParseVersion(t *testing.T) {
	v, err := parseVersion("2")
	require.NoError(t, err)
	assert.Equal(t, [4]uint16{2, 0, 0, 0}, v.numbers)

	for _, bad := range []string{"", "v", "1.2.3.4.5", "70000", "1.x", "1..2", "1.2.3-dev"} {
		t.Run(bad, func(t *testing.T) {
			_, err := parseVersion(bad)

			var e *ErrBadVersion
			assert.ErrorAs(t, err, &e)
		})
	}
}

// TestVersionReadsBack runs the version block through -check's own parser.
func TestVersionReadsBack(t *testing.T) {
	v, err := parseVersion("0.9.0")
	require.NoError(t, err)

	rep := &report{}
	require.NoError(t, checkVersion(map[leafKey][]byte{{16, 1}: encodeVersion(v)}, rep))

	assert.Equal(t, "0.9.0.0", rep.fixedVersion)
	assert.Equal(t, [][2]string{
		{"FileDescription", "msct"},
		{"FileVersion", "0.9.0"},
		{"InternalName", "msct"},
		{"OriginalFilename", "msct.exe"},
		{"ProductName", "msct"},
		{"ProductVersion", "0.9.0"},
	}, rep.strings)
}
