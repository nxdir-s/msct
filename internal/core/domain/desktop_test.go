package domain

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeClipboard is a ports.Clipboard that keeps what it was given.
type fakeClipboard struct {
	texts []string
	err   error
}

func (f *fakeClipboard) SetText(_ context.Context, text string) error {
	f.texts = append(f.texts, text)

	return f.err
}

// fakeOpener is a ports.Opener that keeps what it was asked to open.
type fakeOpener struct {
	paths []string
	err   error
}

func (f *fakeOpener) Open(_ context.Context, path string) error {
	f.paths = append(f.paths, path)

	return f.err
}

func TestDesktopWindows(t *testing.T) {
	windows := &fakeWindows{windows: []entity.Window{
		{ID: 1, PID: 10, Owner: "Finder", Title: "Desktop", Layer: 0, Width: 900, Height: 600, OnScreen: false},
		{ID: 2, PID: 20, Owner: "msct", Title: "msct", Layer: 27, Width: 360, Height: 400, OnScreen: true},
		{ID: 3, PID: 30, Owner: "Dock", Title: "", Layer: -2147483620, Width: 1440, Height: 900, OnScreen: true},
		{ID: 4, PID: 40, Owner: "Some Client", Title: "Game", Layer: 26, Width: 1366, Height: 796, OnScreen: true},
		{ID: 5, PID: 50, Owner: "Menu Extra", Title: "", Layer: 25, Width: 30, Height: 24, OnScreen: true},
		{ID: 6, PID: 60, Owner: "", Title: "", Layer: 0, Width: 500, Height: 500, OnScreen: true},
		{ID: 7, PID: 70, Owner: "Safari", Title: "A page", Layer: 0, Width: 1200, Height: 800, OnScreen: true},
	}}

	var desktop ports.Desktop = NewDesktop(DefaultRules(), windows, &fakeClipboard{}, &fakeOpener{}, "/data", WithOwnProcess(20))

	got, err := desktop.Windows(context.Background())
	require.NoError(t, err)

	ids := make([]uint32, len(got))
	for i := range got {
		ids[i] = got[i].ID
	}

	// Not msct's own, not below layer 0, not tiny, not nameless; the ones
	// on screen first, in the window server's order.
	assert.Equal(t, []uint32{4, 7, 1}, ids)

	// Without an own process nothing is left out for it.
	got, err = NewDesktop(DefaultRules(), windows, &fakeClipboard{}, &fakeOpener{}, "/data").Windows(context.Background())
	require.NoError(t, err)
	assert.Len(t, got, 4)

	windows.err = &valobj.ErrPlatform{Op: "window list"}
	_, err = desktop.Windows(context.Background())
	assert.Same(t, windows.err, err)
}

func TestDesktopCopyAndOpen(t *testing.T) {
	ctx := context.Background()
	clipboard, opener := &fakeClipboard{}, &fakeOpener{}
	desktop := NewDesktop(DefaultRules(), &fakeWindows{}, clipboard, opener, "/Users/someone/msct-data")

	require.NoError(t, desktop.Copy(ctx, "Oct 8th, 2026 - Rocky Road II"))
	assert.Equal(t, []string{"Oct 8th, 2026 - Rocky Road II"}, clipboard.texts)

	require.NoError(t, desktop.OpenDataFolder(ctx))
	assert.Equal(t, []string{"/Users/someone/msct-data"}, opener.paths)

	clipboard.err = &valobj.ErrUnsupported{Feature: "clipboard"}
	opener.err = &valobj.ErrUnsupported{Feature: "opening a folder"}

	assert.Same(t, clipboard.err, desktop.Copy(ctx, "x"))
	assert.Same(t, opener.err, desktop.OpenDataFolder(ctx))
}
