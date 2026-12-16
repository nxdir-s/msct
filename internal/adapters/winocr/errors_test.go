package winocr

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

func TestCallErrIsNilForASuccess(t *testing.T) {
	assert.NoError(t, callErr("x", 0))          // S_OK
	assert.NoError(t, callErr("x", 1))          // S_FALSE
	assert.NoError(t, callErr("x", 0x7FFFFFFF)) // the top bit clear
}

func TestCallErrCarriesTheHRESULT(t *testing.T) {
	var platform *valobj.ErrPlatform

	require.ErrorAs(t, callErr("activating it", uintptr(hrClassNotRegistered)), &platform)
	assert.Equal(t, "activating it", platform.Op)
	assert.Equal(t, 0x80040154, platform.Code)
	assert.Equal(t, "0x80040154, the class is not registered", platform.Detail)

	require.ErrorAs(t, callErr("x", 0x80991234), &platform)
	assert.Equal(t, "0x80991234", platform.Detail, "an HRESULT the adapter does not name")
}

// TestCallErrReadsOnlyTheLow32Bits: an HRESULT comes back in the low half
// of a 64-bit register, whose upper half the callee need not clear.
func TestCallErrReadsOnlyTheLow32Bits(t *testing.T) {
	if ^uintptr(0)>>32 == 0 {
		t.Skip("a 32-bit system has no upper half")
	}

	high := uintptr(0xDEADBEEF) << 32

	assert.NoError(t, callErr("x", high), "S_OK under garbage")

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, callErr("x", high|uintptr(hrNoInterface)), &platform)
	assert.Equal(t, int(hrNoInterface), platform.Code)
}

func TestDescribeNamesTheKnownHRESULTs(t *testing.T) {
	for code, want := range map[uint32]string{
		hrNotImplemented:     "0x80004001, not implemented",
		hrNoInterface:        "0x80004002, no such interface",
		hrPointer:            "0x80004003, a pointer that is not valid",
		hrAbort:              "0x80004004, aborted",
		hrFail:               "0x80004005, unspecified failure",
		hrBounds:             "0x8000000b, out of bounds",
		hrIllegalStateChange: "0x8000000d, an illegal state change",
		hrIllegalMethodCall:  "0x8000000e, a method called at an unexpected time",
		hrWrongThread:        "0x8001010e, called on the wrong thread",
		hrClassNotRegistered: "0x80040154, the class is not registered",
		hrNotInitialized:     "0x800401f0, COM is not initialised on this thread",
		hrAccessDenied:       "0x80070005, access denied",
		hrOutOfMemory:        "0x8007000e, out of memory",
		hrInvalidArgument:    "0x80070057, an invalid argument",
		hrCancelled:          "0x800704c7, cancelled",
	} {
		assert.Equal(t, want, describe(code))
	}
}
