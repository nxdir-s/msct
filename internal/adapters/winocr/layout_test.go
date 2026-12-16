package winocr

import (
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLayoutsHaveTheDocumentedSizes holds each structure to its size in the
// Windows SDK, the same on amd64 and arm64.
func TestLayoutsHaveTheDocumentedSizes(t *testing.T) {
	assert.Equal(t, uintptr(16), unsafe.Sizeof(guid{}), "GUID")
	assert.Equal(t, uintptr(4), unsafe.Offsetof(guid{}.Data2), "Data2")
	assert.Equal(t, uintptr(6), unsafe.Offsetof(guid{}.Data3), "Data3")
	assert.Equal(t, uintptr(8), unsafe.Offsetof(guid{}.Data4), "Data4")

	assert.Equal(t, uintptr(16), unsafe.Sizeof(bounds{}), "Windows.Foundation.Rect")
	assert.Equal(t, uintptr(4), unsafe.Offsetof(bounds{}.Y), "Y")
	assert.Equal(t, uintptr(8), unsafe.Offsetof(bounds{}.Width), "Width")
	assert.Equal(t, uintptr(12), unsafe.Offsetof(bounds{}.Height), "Height")
}

func TestParseGUID(t *testing.T) {
	g, ok := parseGUID("905A0FEF-BC53-11DF-8C49-001E4FC686DA")
	require.True(t, ok)
	assert.Equal(t, guid{Data1: 0x905A0FEF, Data2: 0xBC53, Data3: 0x11DF, Data4: [8]byte{0x8C, 0x49, 0x00, 0x1E, 0x4F, 0xC6, 0x86, 0xDA}}, g)
	assert.Equal(t, "905a0fef-bc53-11df-8c49-001e4fc686da", g.String())

	lower, ok := parseGUID("905a0fef-bc53-11df-8c49-001e4fc686da")
	require.True(t, ok)
	assert.Equal(t, g, lower)

	for _, bad := range []string{
		"",
		"{905A0FEF-BC53-11DF-8C49-001E4FC686DA}",
		"905A0FEF-BC53-11DF-8C49-001E4FC686D",
		"905A0FEFxBC53-11DF-8C49-001E4FC686DA",
		"905A0FEF-BC53-11DF-8C49-001E4FC686DG",
	} {
		_, ok := parseGUID(bad)
		assert.False(t, ok, bad)
	}
}
