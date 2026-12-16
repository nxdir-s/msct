package gdi

import (
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
)

// TestLayoutsHaveTheDocumentedSizes holds each structure to its size in the
// Windows SDK, the same on amd64 and arm64.
func TestLayoutsHaveTheDocumentedSizes(t *testing.T) {
	assert.Equal(t, uintptr(16), unsafe.Sizeof(rect{}), "RECT")
	assert.Equal(t, uintptr(40), unsafe.Sizeof(bitmapInfoHeader{}), "BITMAPINFOHEADER")
	assert.Equal(t, uintptr(44), unsafe.Sizeof(bitmapInfo{}), "BITMAPINFO")

	assert.Equal(t, uintptr(14), unsafe.Offsetof(bitmapInfoHeader{}.BitCount), "biBitCount")
	assert.Equal(t, uintptr(16), unsafe.Offsetof(bitmapInfoHeader{}.Compression), "biCompression")
	assert.Equal(t, uintptr(40), unsafe.Offsetof(bitmapInfo{}.Colors), "bmiColors")
}

func TestTheDIBIsTopDown32Bit(t *testing.T) {
	info := dibOf(size{width: 1366, height: 768})

	assert.Equal(t, uint32(40), info.Header.Size)
	assert.Equal(t, int32(1366), info.Header.Width)
	assert.Equal(t, int32(-768), info.Header.Height, "a negative height is top-down")
	assert.Equal(t, uint16(1), info.Header.Planes)
	assert.Equal(t, uint16(32), info.Header.BitCount)
	assert.Equal(t, biRGB, info.Header.Compression)
}

func TestSizes(t *testing.T) {
	assert.Equal(t, size{width: 800, height: 600}, sizeOf(rect{Left: 0, Top: 0, Right: 800, Bottom: 600}))
	assert.Equal(t, size{width: 816, height: 639}, sizeOf(rect{Left: -8, Top: -31, Right: 808, Bottom: 608}))

	assert.False(t, size{width: 1, height: 1}.empty())
	assert.True(t, size{}.empty())
	assert.True(t, size{width: 10}.empty())
	assert.True(t, size{height: 10}.empty())
	assert.True(t, size{width: -1, height: 10}.empty())
}

func TestHandlesAreSignExtended(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("a 32-bit system has nothing to extend")
	}

	assert.Equal(t, uintptr(0x00051234), handleOf(0x00051234))
	assert.Equal(t, uintptr(0xFFFFFFFF80001234), handleOf(0x80001234))
	assert.Equal(t, ^uintptr(0), signed(hgdiError), "HGDI_ERROR is -1")
}

func TestTheFlagsAreTheSDKs(t *testing.T) {
	assert.Equal(t, uint32(1), pwClientOnly, "PW_CLIENTONLY")
	assert.Equal(t, uint32(2), pwRenderFullContent, "PW_RENDERFULLCONTENT")
	assert.Equal(t, uint32(3), pwClientOnly|pwRenderFullContent)
}
