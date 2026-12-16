package winhotkey

import (
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
)

// TestLayoutsHaveTheDocumentedSizes holds each structure to its size in the
// Windows SDK on a 64-bit system (amd64 and arm64).
func TestLayoutsHaveTheDocumentedSizes(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("the sizes are a 64-bit system's")
	}

	assert.Equal(t, uintptr(48), unsafe.Sizeof(msg{}), "MSG")
	assert.Equal(t, uintptr(8), unsafe.Sizeof(point{}), "POINT")

	assert.Equal(t, uintptr(8), unsafe.Offsetof(msg{}.Message), "message")
	assert.Equal(t, uintptr(16), unsafe.Offsetof(msg{}.WParam), "wParam")
	assert.Equal(t, uintptr(24), unsafe.Offsetof(msg{}.LParam), "lParam")
	assert.Equal(t, uintptr(32), unsafe.Offsetof(msg{}.Time), "time")
	assert.Equal(t, uintptr(36), unsafe.Offsetof(msg{}.Pt), "pt")
}

func TestTheMessagesAreTheSDKs(t *testing.T) {
	assert.Equal(t, uint32(0x0012), wmQuit, "WM_QUIT")
	assert.Equal(t, uint32(0x0312), wmHotkey, "WM_HOTKEY")
	assert.Equal(t, uint32(0x0400), wmUser, "WM_USER")
	assert.Equal(t, uint32(0x8000), wmWake, "WM_APP")
	assert.Equal(t, uintptr(0), pmNoRemove, "PM_NOREMOVE")
	assert.Equal(t, 1409, errHotkeyAlreadyRegistered, "ERROR_HOTKEY_ALREADY_REGISTERED")
	assert.Equal(t, uint32(0xBFFF), maxID, "the highest application hotkey id")
}
