package winhotkey

import (
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/hotkeys"
)

// fakeError is an error that is not a system error code.
type fakeError struct{}

func (e *fakeError) Error() string {
	return "not a code"
}

func TestCallErrIsNilWhenTheCallAnsweredNonZero(t *testing.T) {
	// LazyProc.Call's error is never nil, even on success.
	assert.NoError(t, callErr(opRegister, "Shift+1", 1, syscall.Errno(0)))
	assert.NoError(t, callErr(opRegister, "Shift+1", 1, syscall.Errno(1409)))
}

// TestAKeyAnotherHotkeyHasIsTaken: ERROR_HOTKEY_ALREADY_REGISTERED is the
// gate's *hotkeys.ErrTaken, which puts the action on the failed list.
func TestAKeyAnotherHotkeyHasIsTaken(t *testing.T) {
	err := callErr(opRegister, "Ctrl+Option+F5", 0, syscall.Errno(1409))

	var taken *hotkeys.ErrTaken
	require.ErrorAs(t, err, &taken)
	assert.Equal(t, "Ctrl+Option+F5", taken.Key)
}

func TestCallErrCarriesTheCode(t *testing.T) {
	// ERROR_HOTKEY_NOT_REGISTERED.
	err := callErr(opUnregister, "", 0, syscall.Errno(1419))

	var platform *valobj.ErrPlatform
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, opUnregister, platform.Op)
	assert.Equal(t, 1419, platform.Code)
	assert.NotEmpty(t, platform.Detail)
}

func TestCallErrWithoutACode(t *testing.T) {
	var platform *valobj.ErrPlatform

	require.ErrorAs(t, callErr(opPost, "", 0, syscall.Errno(0)), &platform)
	assert.Zero(t, platform.Code)
	assert.Empty(t, platform.Detail)

	require.ErrorAs(t, callErr(opPost, "", 0, nil), &platform)
	assert.Zero(t, platform.Code)
	assert.Empty(t, platform.Detail)

	require.ErrorAs(t, callErr(opPost, "", 0, &fakeError{}), &platform)
	assert.Zero(t, platform.Code)
	assert.Equal(t, "not a code", platform.Detail)
}
