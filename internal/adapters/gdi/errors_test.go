package gdi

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
	err := callErr("reading the window's client area", 0, syscall.Errno(1400))

	var gone *valobj.ErrNoWindow
	assert.ErrorAs(t, err, &gone)
}

func TestCallErrCarriesTheCode(t *testing.T) {
	err := callErr(opCapture, 0, syscall.Errno(5))

	var platform *valobj.ErrPlatform
	require.ErrorAs(t, err, &platform)
	assert.Equal(t, opCapture, platform.Op)
	assert.Equal(t, 5, platform.Code)
	assert.NotEmpty(t, platform.Detail)
}

// TestCallErrWithoutACode: PrintWindow may answer FALSE without setting an
// error code; that is still a failure.
func TestCallErrWithoutACode(t *testing.T) {
	var platform *valobj.ErrPlatform

	require.ErrorAs(t, callErr(opCapture, 0, syscall.Errno(0)), &platform)
	assert.Zero(t, platform.Code)
	assert.Empty(t, platform.Detail)

	require.ErrorAs(t, callErr(opCapture, 0, nil), &platform)
	assert.Zero(t, platform.Code)

	require.ErrorAs(t, callErr(opCapture, 0, &fakeError{}), &platform)
	assert.Zero(t, platform.Code)
	assert.Equal(t, "not a code", platform.Detail)
}

func TestErrnoOf(t *testing.T) {
	assert.Equal(t, 1400, errnoOf(syscall.Errno(1400)))
	assert.Zero(t, errnoOf(&fakeError{}))
	assert.Zero(t, errnoOf(nil))
}
