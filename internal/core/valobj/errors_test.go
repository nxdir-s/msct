package valobj

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestErrCleanup(t *testing.T) {
	err := error(&ErrCleanup{Err: &ErrNoEntry{ID: 7}, Cleanup: &ErrPlatform{Op: "rollback"}})

	assert.Equal(t, "no log entry 7; the cleanup failed too: rollback failed", err.Error())

	var noEntry *ErrNoEntry
	if assert.True(t, errors.As(err, &noEntry)) {
		assert.Equal(t, int64(7), noEntry.ID)
	}

	var platform *ErrPlatform
	if assert.True(t, errors.As(err, &platform)) {
		assert.Equal(t, "rollback", platform.Op)
	}
}

func TestErrCleanupPartial(t *testing.T) {
	tests := []struct {
		err  *ErrCleanup
		text string
		n    int
	}{
		{&ErrCleanup{Err: &ErrNoWindow{}}, "game window not found", 1},
		{&ErrCleanup{Cleanup: &ErrNoWindow{}}, "failed; the cleanup failed too: game window not found", 1},
		{&ErrCleanup{}, "failed", 0},
	}

	for i := range tests {
		tt := &tests[i]

		assert.Equal(t, tt.text, tt.err.Error())
		assert.Len(t, tt.err.Unwrap(), tt.n)
	}
}
