//go:build darwin && cgo

package appkit

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/ports"
)

// envClipboard and envOpen opt in to the two tests that touch the owner's
// desktop: the real clipboard (its text is put back afterwards, but
// anything else on it, such as a picture, is lost), and a Finder window.
const (
	envClipboard string = "MSCT_TEST_CLIPBOARD"
	envOpen      string = "MSCT_TEST_OPEN"
)

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestAdapterIsThePorts(t *testing.T) {
	adapter := NewAdapter(quiet())

	var (
		window    ports.OverlayWindow = adapter
		clipboard ports.Clipboard     = adapter
		opener    ports.Opener        = adapter
	)

	assert.NotNil(t, window)
	assert.NotNil(t, clipboard)
	assert.NotNil(t, opener)
}

// SetText through the real NSPasteboard code, on a pasteboard of the test's
// own: the clipboard is not touched.
func TestSetTextOnAPasteboardOfItsOwn(t *testing.T) {
	name := uniquePasteboard()
	require.NotEmpty(t, name)

	defer releasePasteboard(name)

	adapter := NewAdapter(quiet())
	adapter.pasteboard = name

	_, has := pasteboard(name)
	assert.False(t, has, "a new pasteboard holds nothing")

	ctx := context.Background()
	line := "Oct 8th, 2026 - Rocky Road II - Lv 27 - Bandit - Solo - 15,429exp/hr - ≈3,210mesos/hr - 25 min"

	require.NoError(t, adapter.SetText(ctx, line))

	got, has := pasteboard(name)
	require.True(t, has)
	assert.Equal(t, line, got)

	// A second text replaces the first; an empty one is a text too.
	require.NoError(t, adapter.SetText(ctx, "second"))

	got, _ = pasteboard(name)
	assert.Equal(t, "second", got)

	require.NoError(t, adapter.SetText(ctx, ""))

	got, has = pasteboard(name)
	assert.True(t, has)
	assert.Equal(t, "", got)

	var bad *ErrBadText

	require.ErrorAs(t, adapter.SetText(ctx, "a\x00b"), &bad)

	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	require.ErrorIs(t, adapter.SetText(cancelled, "never"), context.Canceled)

	got, _ = pasteboard(name)
	assert.Equal(t, "", got, "nothing was written after the refusals")
}

// The real clipboard, only when asked for: MSCT_TEST_CLIPBOARD=1. The text
// that was on it is put back.
func TestSetTextOnTheClipboard(t *testing.T) {
	if os.Getenv(envClipboard) != "1" {
		t.Skip("touches the owner's clipboard; set " + envClipboard + "=1 to run it")
	}

	before, had := pasteboard("")

	defer func() {
		if had {
			assert.NoError(t, setPasteboard("", before))
		}
	}()

	require.NoError(t, NewAdapter(quiet()).SetText(context.Background(), "msct clipboard test"))

	got, has := pasteboard("")
	require.True(t, has)
	assert.Equal(t, "msct clipboard test", got)
}

// What is not a folder is refused before the Finder is asked, so nothing
// opens.
func TestOpenRefusesWhatIsNotAFolder(t *testing.T) {
	adapter := NewAdapter(quiet())
	ctx := context.Background()
	dir := t.TempDir()

	var none *ErrNoFolder

	err := adapter.Open(ctx, filepath.Join(dir, "missing"))
	require.ErrorAs(t, err, &none)
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.Contains(t, err.Error(), "missing")

	file := filepath.Join(dir, "a-file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	err = adapter.Open(ctx, file)
	require.ErrorAs(t, err, &none)
	assert.Contains(t, err.Error(), "is not a folder")

	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	require.ErrorIs(t, adapter.Open(cancelled, dir), context.Canceled)
}

// A real Finder window, only when asked for: MSCT_TEST_OPEN=1.
func TestOpenShowsAFolder(t *testing.T) {
	if os.Getenv(envOpen) != "1" {
		t.Skip("opens a Finder window; set " + envOpen + "=1 to run it")
	}

	require.NoError(t, NewAdapter(quiet()).Open(context.Background(), t.TempDir()))
}
