package wintest

import (
	"syscall"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// TestLayoutsHaveTheDocumentedSizes holds each structure to its size in the
// Windows SDK on a 64-bit system (amd64 and arm64).
func TestLayoutsHaveTheDocumentedSizes(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("the sizes are a 64-bit system's")
	}

	assert.Equal(t, uintptr(80), unsafe.Sizeof(wndClassEx{}), "WNDCLASSEXW")
	assert.Equal(t, uintptr(48), unsafe.Sizeof(msg{}), "MSG")
	assert.Equal(t, uintptr(8), unsafe.Sizeof(point{}), "POINT")

	assert.Equal(t, uintptr(64), unsafe.Offsetof(wndClassEx{}.ClassName), "lpszClassName")
	assert.Equal(t, uintptr(36), unsafe.Offsetof(msg{}.Pt), "pt")
}

func TestCallErr(t *testing.T) {
	assert.NoError(t, callErr("x", 1, syscall.Errno(0)), "LazyProc.Call's error is never nil, even on success")

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, callErr("creating the test window", 0, syscall.Errno(1400)), &platform)
	assert.Equal(t, "creating the test window", platform.Op)
	assert.Equal(t, 1400, platform.Code)

	require.ErrorAs(t, callErr("creating the test window", 0, syscall.Errno(0)), &platform)
	assert.Zero(t, platform.Code)
	assert.Empty(t, platform.Detail)
}

func TestWithCleanup(t *testing.T) {
	first := &valobj.ErrPlatform{Op: "creating the test window"}
	cleanup := &valobj.ErrPlatform{Op: "deleting the brush"}

	assert.NoError(t, withCleanup(nil, nil))
	assert.Same(t, first, withCleanup(first, nil))
	assert.Same(t, cleanup, withCleanup(nil, cleanup), "a cleanup that is the only failure")

	var both *valobj.ErrCleanup

	require.ErrorAs(t, withCleanup(first, cleanup), &both)
	assert.Same(t, first, both.Err)
	assert.Same(t, cleanup, both.Cleanup)
}
