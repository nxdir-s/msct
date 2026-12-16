//go:build unix || windows

package lockfile

import (
	"bufio"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// helperEnv makes the test binary, started again by a test, hold the lock
// of the folder it names until it is killed.
const helperEnv string = "MSCT_LOCKFILE_HELPER_DIR"

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestOneCopyPerDataFolder(t *testing.T) {
	dir := t.TempDir()

	first := NewAdapter(quiet(), dir)
	require.NoError(t, first.Acquire())
	require.NoError(t, first.Acquire(), "taking it again is nothing")

	data, err := os.ReadFile(filepath.Join(dir, FileName))
	require.NoError(t, err)
	assert.Equal(t, strconv.Itoa(os.Getpid())+"\n", string(data), "the file names the copy that holds it")

	// Windows has no Unix permission bits to check.
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dir, FileName))
		require.NoError(t, err)
		assert.Equal(t, fileMode, info.Mode().Perm())
	}

	// A second copy is refused and told which process holds it.
	second := NewAdapter(quiet(), dir)

	var running *ErrRunning

	require.ErrorAs(t, second.Acquire(), &running)
	assert.Equal(t, os.Getpid(), running.PID)
	assert.Equal(t, filepath.Join(dir, FileName), running.Path)
	assert.Contains(t, running.Error(), "already running")

	// Another folder is another lock.
	other := NewAdapter(quiet(), t.TempDir())
	require.NoError(t, other.Acquire())
	require.NoError(t, other.Release())

	// Let go on a clean exit, the next copy takes it.
	require.NoError(t, first.Release())
	require.NoError(t, first.Release(), "letting it go twice is nothing")

	data, err = os.ReadFile(filepath.Join(dir, FileName))
	require.NoError(t, err)
	assert.Empty(t, data, "a lock let go names no copy")

	require.NoError(t, second.Acquire())
	require.NoError(t, second.Release())
}

// A file left by a copy that is gone, with its process id in it, is no lock:
// the system let go of the lock when that process ended.
func TestALeftoverFileIsTakenOver(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, FileName), []byte("999999\n"), fileMode))

	a := NewAdapter(quiet(), dir, WithPID(4242))
	require.NoError(t, a.Acquire())

	data, err := os.ReadFile(filepath.Join(dir, FileName))
	require.NoError(t, err)
	assert.Equal(t, "4242\n", string(data))

	require.NoError(t, a.Release())
}

// A copy that is killed while it holds the lock leaves it for the next one.
func TestTheLockOfAKilledCopyIsTakenOver(t *testing.T) {
	if os.Getenv(helperEnv) != "" {
		t.Skip("the helper itself")
	}

	dir := t.TempDir()

	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperHoldsTheLock$")
	cmd.Env = append(os.Environ(), helperEnv+"="+dir)

	out, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())

	// The helper says when it holds the lock.
	line, err := bufio.NewReader(out).ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "locked", strings.TrimSpace(line))

	var running *ErrRunning

	require.ErrorAs(t, NewAdapter(quiet(), dir).Acquire(), &running)
	assert.Equal(t, cmd.Process.Pid, running.PID)

	require.NoError(t, cmd.Process.Kill())

	// A killed process does not exit well.
	var exited *exec.ExitError

	require.ErrorAs(t, cmd.Wait(), &exited)
	assert.False(t, exited.Success())

	// The system let go of the dead process's lock; its id is still in
	// the file and does not matter. Windows lets go of a dead process's
	// locks a moment after it ends, so the lock is asked for until then.
	a := NewAdapter(quiet(), dir)
	require.Eventually(t, func() bool { return a.Acquire() == nil }, 5*time.Second, 10*time.Millisecond)
	require.NoError(t, a.Release())
}

// TestHelperHoldsTheLock is the killed copy of the test above, run in a
// process of its own. On its own it does nothing.
func TestHelperHoldsTheLock(t *testing.T) {
	dir := os.Getenv(helperEnv)
	if dir == "" {
		t.Skip("run by TestTheLockOfAKilledCopyIsTakenOver only")
	}

	a := NewAdapter(quiet(), dir)
	if err := a.Acquire(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stdout.WriteString("locked\n"); err != nil {
		t.Fatal(err)
	}

	// Held until the test kills this process.
	time.Sleep(time.Minute)
}

func TestAFolderThatIsNotThere(t *testing.T) {
	a := NewAdapter(quiet(), filepath.Join(t.TempDir(), "missing"))

	var bad *ErrLock

	require.ErrorAs(t, a.Acquire(), &bad)
	assert.Equal(t, "open", bad.Op)
	assert.ErrorIs(t, bad, os.ErrNotExist)
	require.NoError(t, a.Release(), "nothing was taken")
}
