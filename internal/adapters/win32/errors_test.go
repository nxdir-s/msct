package win32

import (
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// fakeError is an error that is not a system error code.
type fakeError struct{}

func (e *fakeError) Error() string {
	return "not a code"
}

func TestCallErrIsNilWhenTheCallAnsweredNonZero(t *testing.T) {
	// LazyProc.Call's error is never nil, even on success.
	assert.NoError(t, callErr("x", 1, syscall.Errno(0)))
	assert.NoError(t, callErr("x", 1, syscall.Errno(5)))
}

func TestCallErrOfAWindowThatIsGoneIsErrNoWindow(t *testing.T) {
	err := callErr("reading the window", 0, syscall.Errno(1400))

	var gone *valobj.ErrNoWindow
	assert.ErrorAs(t, err, &gone)
}

func TestCallErrCarriesTheCode(t *testing.T) {
	err := callErr("setting the DPI awareness", 0, syscall.Errno(5))

	var platform *valobj.ErrPlatform
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, "setting the DPI awareness", platform.Op)
	assert.Equal(t, errAccessDenied, platform.Code)
	assert.NotEmpty(t, platform.Detail)
}

func TestCallErrWithoutACode(t *testing.T) {
	var platform *valobj.ErrPlatform

	require.ErrorAs(t, callErr("listing the displays", 0, syscall.Errno(0)), &platform)
	assert.Zero(t, platform.Code)
	assert.Empty(t, platform.Detail)

	require.ErrorAs(t, callErr("listing the displays", 0, nil), &platform)
	assert.Zero(t, platform.Code)

	require.ErrorAs(t, callErr("listing the displays", 0, &fakeError{}), &platform)
	assert.Zero(t, platform.Code)
	assert.Equal(t, "not a code", platform.Detail)
}

func TestErrnoOf(t *testing.T) {
	assert.Equal(t, 1400, errnoOf(syscall.Errno(1400)))
	assert.Zero(t, errnoOf(&fakeError{}))
	assert.Zero(t, errnoOf(nil))
}
