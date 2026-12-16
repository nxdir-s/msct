//go:build unix || windows

package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/adapters/lockfile"
)

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// The lock is held while msct runs and let go after it, whether it started
// or not; a second copy is refused before it opens anything.
func TestOneCopyPerDataFolder(t *testing.T) {
	dir := t.TempDir()
	ran := 0

	code := withLock(lockfile.NewAdapter(quiet(), dir), func(err error) { t.Fatal(err) }, func() int {
		ran++

		// A second copy while the first runs: refused, and nothing run.
		var why error

		second := withLock(lockfile.NewAdapter(quiet(), dir), func(err error) { why = err }, func() int {
			t.Error("the second copy ran")

			return 0
		})
		assert.Equal(t, 1, second)

		var running *lockfile.ErrRunning

		require.ErrorAs(t, why, &running)
		assert.Equal(t, os.Getpid(), running.PID)

		return 0
	})
	assert.Equal(t, 0, code)
	assert.Equal(t, 1, ran)

	// Let go on a clean exit: the next copy runs. Its start fails, and the
	// lock is let go all the same.
	code = withLock(lockfile.NewAdapter(quiet(), dir), func(err error) { t.Fatal(err) }, func() int {
		ran++

		return 1
	})
	assert.Equal(t, 1, code)

	code = withLock(lockfile.NewAdapter(quiet(), dir), func(err error) { t.Fatal(err) }, func() int {
		ran++

		return 0
	})
	assert.Equal(t, 0, code)
	assert.Equal(t, 3, ran)
}

// A lock file left by a copy that is gone is taken over.
func TestALeftoverLockIsTakenOver(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, lockfile.FileName), []byte("999999\n"), 0o600))

	code := withLock(lockfile.NewAdapter(quiet(), dir), func(err error) { t.Fatal(err) }, func() int { return 0 })
	assert.Equal(t, 0, code)
}

// No database is made by a copy that was refused.
func TestARefusedCopyOpensNothing(t *testing.T) {
	dir := t.TempDir()
	first := lockfile.NewAdapter(quiet(), dir)
	require.NoError(t, first.Acquire())

	t.Cleanup(func() { assert.NoError(t, first.Release()) })

	refusedWith := error(nil)
	code := withLock(lockfile.NewAdapter(quiet(), dir), func(err error) { refusedWith = err }, func() int {
		t.Error("started")

		return 0
	})
	assert.Equal(t, 1, code)
	require.Error(t, refusedWith)

	_, err := os.Stat(filepath.Join(dir, databaseFile))
	assert.ErrorIs(t, err, os.ErrNotExist)
}
