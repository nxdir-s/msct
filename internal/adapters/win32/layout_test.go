package win32

import (
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
)

// TestLayoutsHaveTheDocumentedSizes holds each structure to its size in the
// Windows SDK, the same on amd64 and arm64.
func TestLayoutsHaveTheDocumentedSizes(t *testing.T) {
	assert.Equal(t, uintptr(16), unsafe.Sizeof(rect{}), "RECT")
	assert.Equal(t, uintptr(8), unsafe.Sizeof(point{}), "POINT")
	assert.Equal(t, uintptr(44), unsafe.Sizeof(windowPlacement{}), "WINDOWPLACEMENT")
	assert.Equal(t, uintptr(40), unsafe.Sizeof(monitorInfo{}), "MONITORINFO")

	assert.Equal(t, uintptr(28), unsafe.Offsetof(windowPlacement{}.NormalPosition), "rcNormalPosition")
	assert.Equal(t, uintptr(20), unsafe.Offsetof(monitorInfo{}.Work), "rcWork")
}

func TestHandlesAreSignExtended(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("a 32-bit system has nothing to extend")
	}

	assert.Equal(t, uintptr(0x00051234), handleOf(0x00051234))
	assert.Equal(t, uintptr(0xFFFFFFFF80001234), handleOf(0x80001234))
	assert.Equal(t, uint32(0x80001234), idOf(handleOf(0x80001234)))

	assert.Equal(t, ^uintptr(3), signed(contextPerMonitorV2), "DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 is -4")
	assert.Equal(t, ^uintptr(19), signed(gwlExStyle), "GWL_EXSTYLE is -20")
}
