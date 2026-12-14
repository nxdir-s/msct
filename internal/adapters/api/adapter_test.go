package api

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeMailbox is a ports.Mailbox that keeps what was submitted.
type fakeMailbox struct {
	log  *[]string
	cmds []valobj.Command
	err  error
}

func (f *fakeMailbox) Submit(_ context.Context, cmd valobj.Command) error {
	*f.log = append(*f.log, "submit "+cmd.Kind.String())
	f.cmds = append(f.cmds, cmd)

	return f.err
}

// fakeBoard is a ports.Board holding what a test put on it.
type fakeBoard struct {
	snapshot *valobj.Snapshot
	capture  *valobj.CaptureView
}

func (f *fakeBoard) Publish(s *valobj.Snapshot, c *valobj.CaptureView) {
	f.snapshot, f.capture = s, c
}

func (f *fakeBoard) Snapshot() *valobj.Snapshot {
	return f.snapshot
}

func (f *fakeBoard) Capture() *valobj.CaptureView {
	return f.capture
}

// fakeLogbook is a ports.Logbook over a list of entries.
type fakeLogbook struct {
	entries []entity.Entry
	err     error
}

func (f *fakeLogbook) Entries(context.Context) ([]entity.Entry, error) {
	return f.entries, f.err
}

func (f *fakeLogbook) Line(_ context.Context, id int64) (string, error) {
	if f.err != nil {
		return "", f.err
	}

	for i := range f.entries {
		if f.entries[i].ID == id {
			return "line of " + f.entries[i].Map, nil
		}
	}

	return "", &valobj.ErrNoEntry{ID: id}
}

// fakeSettings is a ports.Settings holding one Settings value.
type fakeSettings struct {
	log     *[]string
	stored  entity.Settings
	loadErr error
	saveErr error
}

func (f *fakeSettings) Load(context.Context) (*entity.Settings, error) {
	*f.log = append(*f.log, "load")

	if f.loadErr != nil {
		return nil, f.loadErr
	}

	out := f.stored

	return &out, nil
}

func (f *fakeSettings) Save(_ context.Context, s *entity.Settings) error {
	*f.log = append(*f.log, "save")

	if f.saveErr != nil {
		return f.saveErr
	}

	f.stored = *s

	return nil
}

// fakeDesktop is a ports.Desktop that notes what it was asked.
type fakeDesktop struct {
	windows []entity.Window
	dock    valobj.Dock
	err     error

	games  []valobj.GameGeometry
	copied []string
	opened int
}

func (f *fakeDesktop) Windows(context.Context) ([]entity.Window, error) {
	return f.windows, f.err
}

func (f *fakeDesktop) Dock(_ context.Context, game valobj.GameGeometry) (*valobj.Dock, error) {
	f.games = append(f.games, game)

	if f.err != nil {
		return nil, f.err
	}

	out := f.dock

	return &out, nil
}

func (f *fakeDesktop) Copy(_ context.Context, text string) error {
	f.copied = append(f.copied, text)

	return f.err
}

func (f *fakeDesktop) OpenDataFolder(context.Context) error {
	f.opened++

	return f.err
}

// apiUnderTest is an Adapter over five fakes that share one call log.
type apiUnderTest struct {
	api      *Adapter
	mailbox  *fakeMailbox
	board    *fakeBoard
	logbook  *fakeLogbook
	settings *fakeSettings
	desktop  *fakeDesktop
	log      *[]string
}

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newAPIUnderTest() *apiUnderTest {
	log := &[]string{}

	u := &apiUnderTest{
		mailbox:  &fakeMailbox{log: log},
		board:    &fakeBoard{},
		logbook:  &fakeLogbook{},
		settings: &fakeSettings{log: log, stored: entity.DefaultSettings()},
		desktop:  &fakeDesktop{},
		log:      log,
	}
	u.api = NewAdapter(quiet(), WithMailbox(u.mailbox), WithBoard(u.board), WithLogbook(u.logbook),
		WithSettings(u.settings), WithDesktop(u.desktop))

	return u
}

func TestAdapterIsThePort(t *testing.T) {
	var api ports.API = newAPIUnderTest().api

	assert.NotNil(t, api)
}

// Every plain write is one command in the mailbox, with its payload.
func TestWritesBecomeCommands(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name string
		call func(a *Adapter) error
		want valobj.Command
	}{
		{"start", func(a *Adapter) error { return a.Start(ctx) }, valobj.Command{Kind: valobj.CommandStart}},
		{"pause", func(a *Adapter) error { return a.Pause(ctx) }, valobj.Command{Kind: valobj.CommandPause}},
		{"reset", func(a *Adapter) error { return a.Reset(ctx) }, valobj.Command{Kind: valobj.CommandReset}},
		{"save log", func(a *Adapter) error { return a.SaveLog(ctx) }, valobj.Command{Kind: valobj.CommandSaveLog}},
		{"no reset on", func(a *Adapter) error { return a.SetNoReset(ctx, true) }, valobj.Command{Kind: valobj.CommandSetNoReset, On: true}},
		{"log run off", func(a *Adapter) error { return a.SetLogRun(ctx, false) }, valobj.Command{Kind: valobj.CommandSetLogRun}},
		{"level", func(a *Adapter) error { return a.SetLevel(ctx, 61) }, valobj.Command{Kind: valobj.CommandSetLevel, Level: 61}},
		{"rename", func(a *Adapter) error { return a.RenameMap(ctx, 4, "Ant Tunnel") },
			valobj.Command{Kind: valobj.CommandRenameMap, EntryID: 4, Text: "Ant Tunnel"}},
		{"note", func(a *Adapter) error { return a.SetNote(ctx, 4, "good spot") },
			valobj.Command{Kind: valobj.CommandSetNote, EntryID: 4, Text: "good spot"}},
		{"delete", func(a *Adapter) error { return a.DeleteEntry(ctx, 4) }, valobj.Command{Kind: valobj.CommandDeleteEntry, EntryID: 4}},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			u := newAPIUnderTest()

			require.NoError(t, tt.call(u.api))
			assert.Equal(t, []valobj.Command{tt.want}, u.mailbox.cmds)

			// The mailbox's refusal comes back as it is.
			u.mailbox.err = &valobj.ErrPlatform{Op: "stopped"}
			assert.Same(t, u.mailbox.err, tt.call(u.api))

			// No mailbox wired.
			var unwired *valobj.ErrNilDomain

			require.ErrorAs(t, tt.call(NewAdapter(quiet())), &unwired)
			assert.Equal(t, "mailbox", unwired.Domain)
		})
	}
}

func TestReadsComeFromTheBoard(t *testing.T) {
	ctx := context.Background()
	u := newAPIUnderTest()

	snap, err := u.api.Snapshot(ctx)
	require.NoError(t, err)
	assert.Nil(t, snap, "nothing published yet")

	view, err := u.api.LastCapture(ctx)
	require.NoError(t, err)
	assert.Nil(t, view)

	published, picture := &valobj.Snapshot{Status: "Tracking"}, &valobj.CaptureView{Shrink: 1}
	u.board.Publish(published, picture)

	snap, err = u.api.Snapshot(ctx)
	require.NoError(t, err)
	assert.Same(t, published, snap)

	view, err = u.api.LastCapture(ctx)
	require.NoError(t, err)
	assert.Same(t, picture, view)
}

func TestEntriesComeFromTheLogbook(t *testing.T) {
	ctx := context.Background()
	u := newAPIUnderTest()
	u.logbook.entries = []entity.Entry{{ID: 1, Map: "Rocky Road II"}, {ID: 2, Map: "Ant Tunnel"}}

	got, err := u.api.Entries(ctx)
	require.NoError(t, err)
	assert.Equal(t, u.logbook.entries, got)

	u.logbook.err = &valobj.ErrPlatform{Op: "read"}
	_, err = u.api.Entries(ctx)
	assert.Same(t, u.logbook.err, err)
}

func TestSettingsAndSaveSettings(t *testing.T) {
	ctx := context.Background()
	u := newAPIUnderTest()
	u.settings.stored.Opacity = 80

	got, err := u.api.Settings(ctx)
	require.NoError(t, err)
	assert.Equal(t, 80, got.Opacity)

	got.LogOpen = true
	*u.log = nil

	// Stored first, then the engine is told.
	require.NoError(t, u.api.SaveSettings(ctx, got))
	assert.Equal(t, []string{"save", "submit apply-settings"}, *u.log)
	assert.True(t, u.settings.stored.LogOpen)
	assert.Equal(t, []valobj.Command{{Kind: valobj.CommandApplySettings}}, u.mailbox.cmds)

	// Not stored: the engine is not told.
	*u.log, u.mailbox.cmds = nil, nil
	u.settings.saveErr = &valobj.ErrBadSetting{Key: "opacity", Value: "5"}

	assert.Same(t, u.settings.saveErr, u.api.SaveSettings(ctx, got))
	assert.Empty(t, u.mailbox.cmds)

	u.settings.loadErr = &valobj.ErrPlatform{Op: "read"}
	_, err = u.api.Settings(ctx)
	assert.Same(t, u.settings.loadErr, err)
}

// SelectArea remembers the area and then tells the engine.
func TestSelectArea(t *testing.T) {
	ctx := context.Background()
	u := newAPIUnderTest()
	u.settings.stored.Opacity = 80
	area := valobj.Rect{X: 1200, Y: 1480, W: 400, H: 44}

	require.NoError(t, u.api.SelectArea(ctx, area))

	assert.Equal(t, []string{"load", "save", "submit select-area"}, *u.log)
	assert.Equal(t, []valobj.Command{{Kind: valobj.CommandSelectArea, Area: area}}, u.mailbox.cmds)
	assert.True(t, u.settings.stored.HasArea())
	assert.Equal(t, []int{1200, 1480, 400, 44},
		[]int{u.settings.stored.AreaX, u.settings.stored.AreaY, u.settings.stored.AreaW, u.settings.stored.AreaH})
	assert.Equal(t, 80, u.settings.stored.Opacity, "the other settings stay")

	// An empty area, however it is spelled, goes back to searching.
	require.NoError(t, u.api.SelectArea(ctx, valobj.Rect{X: 5, Y: 6, W: 0, H: 9}))
	assert.False(t, u.settings.stored.HasArea())
	assert.Equal(t, valobj.Command{Kind: valobj.CommandSelectArea}, u.mailbox.cmds[1])

	// What cannot be remembered is not sent.
	u.mailbox.cmds = nil
	u.settings.saveErr = &valobj.ErrPlatform{Op: "write"}
	assert.Same(t, u.settings.saveErr, u.api.SelectArea(ctx, area))

	u.settings.saveErr, u.settings.loadErr = nil, &valobj.ErrPlatform{Op: "read"}
	assert.Same(t, u.settings.loadErr, u.api.SelectArea(ctx, area))
	assert.Empty(t, u.mailbox.cmds)
}

// PickWindow remembers the window's application, has the engine apply it,
// and then narrows the game down to the one window.
func TestPickWindow(t *testing.T) {
	ctx := context.Background()
	u := newAPIUnderTest()
	window := entity.Window{ID: 41, Owner: "Some Client", Title: "Game", Layer: 26}

	require.NoError(t, u.api.PickWindow(ctx, window))

	assert.Equal(t, []string{"load", "save", "submit apply-settings", "submit pick-window"}, *u.log)
	assert.Equal(t, "Some Client", u.settings.stored.GameOwner)
	assert.Equal(t, []valobj.Command{
		{Kind: valobj.CommandApplySettings},
		{Kind: valobj.CommandPickWindow, Match: valobj.WindowMatch{ID: 41}},
	}, u.mailbox.cmds)

	// The zero window: back to the usual rule, with no window to narrow to.
	*u.log, u.mailbox.cmds = nil, nil

	require.NoError(t, u.api.PickWindow(ctx, entity.Window{}))
	assert.Equal(t, []string{"load", "save", "submit apply-settings"}, *u.log)
	assert.Equal(t, "", u.settings.stored.GameOwner)

	u.mailbox.cmds = nil
	u.settings.saveErr = &valobj.ErrPlatform{Op: "write"}
	assert.Same(t, u.settings.saveErr, u.api.PickWindow(ctx, window))
	assert.Empty(t, u.mailbox.cmds)

	u.settings.saveErr = nil
	u.mailbox.err = &valobj.ErrPlatform{Op: "stopped"}
	assert.Same(t, u.mailbox.err, u.api.PickWindow(ctx, window))
	assert.Len(t, u.mailbox.cmds, 1, "the pick is not sent after the apply was refused")
}

func TestDesktopCalls(t *testing.T) {
	ctx := context.Background()
	u := newAPIUnderTest()
	u.desktop.windows = []entity.Window{{ID: 4, Owner: "Some Client"}}
	u.logbook.entries = []entity.Entry{{ID: 2, Map: "Ant Tunnel"}}

	windows, err := u.api.Windows(ctx)
	require.NoError(t, err)
	assert.Equal(t, u.desktop.windows, windows)

	require.NoError(t, u.api.CopyEntry(ctx, 2))
	assert.Equal(t, []string{"line of Ant Tunnel"}, u.desktop.copied)

	var missing *valobj.ErrNoEntry

	require.ErrorAs(t, u.api.CopyEntry(ctx, 9), &missing)
	assert.Len(t, u.desktop.copied, 1, "nothing is copied for an entry that is not there")

	require.NoError(t, u.api.OpenDataFolder(ctx))
	assert.Equal(t, 1, u.desktop.opened)
}

// Dock hands the Board's Snapshot.Game to the desktop and reads no setting:
// the overlay asks for it several times a second.
func TestDock(t *testing.T) {
	ctx := context.Background()
	u := newAPIUnderTest()
	u.settings.loadErr = &valobj.ErrPlatform{Op: "read", Detail: "Dock must not load the settings"}

	game := valobj.GameGeometry{WindowID: 7, Bands: valobj.Bands{Top: 77, Bottom: 77}, PixelScale: 1,
		Measured: valobj.UIMeasure{Scale: 1, Height: 768, Mode: valobj.UIModeDefault}}
	u.desktop.dock = valobj.Dock{Found: true, OnScreen: true, Layer: 26, Strip: 283}

	// Before the first look the game is not known: the desktop gets the
	// zero geometry, and says what it says of it.
	dock, err := u.api.Dock(ctx)
	require.NoError(t, err)
	assert.Equal(t, valobj.GameGeometry{}, u.desktop.games[0])
	assert.Equal(t, 26, dock.Layer)

	u.board.Publish(&valobj.Snapshot{Game: game}, nil)

	dock, err = u.api.Dock(ctx)
	require.NoError(t, err)
	assert.Equal(t, game, u.desktop.games[1])
	assert.Equal(t, u.desktop.dock, *dock)

	// The game is gone: not an error, a Dock that found nothing.
	u.desktop.dock = valobj.Dock{}

	dock, err = u.api.Dock(ctx)
	require.NoError(t, err)
	assert.False(t, dock.Found)

	// The window server failing is the desktop's error.
	u.desktop.err = &valobj.ErrPlatform{Op: "window bounds"}

	_, err = u.api.Dock(ctx)
	assert.Same(t, u.desktop.err, err)

	assert.NotContains(t, *u.log, "load", "Dock read the settings")
	assert.Empty(t, u.mailbox.cmds, "Dock sent the engine a command")
}

// Each call names the dependency it is missing.
func TestNilDependencies(t *testing.T) {
	ctx := context.Background()
	log := &[]string{}
	settings := &fakeSettings{log: log, stored: entity.DefaultSettings()}
	defaults := entity.DefaultSettings()

	tests := []struct {
		name   string
		api    *Adapter
		call   func(a *Adapter) error
		domain string
	}{
		{"start", NewAdapter(quiet()), func(a *Adapter) error { return a.Start(ctx) }, "mailbox"},
		{"snapshot", NewAdapter(quiet()), func(a *Adapter) error { _, err := a.Snapshot(ctx); return err }, "board"},
		{"last capture", NewAdapter(quiet()), func(a *Adapter) error { _, err := a.LastCapture(ctx); return err }, "board"},
		{"entries", NewAdapter(quiet()), func(a *Adapter) error { _, err := a.Entries(ctx); return err }, "logbook"},
		{"settings", NewAdapter(quiet()), func(a *Adapter) error { _, err := a.Settings(ctx); return err }, "settings"},
		{"save settings", NewAdapter(quiet()), func(a *Adapter) error { return a.SaveSettings(ctx, &defaults) }, "settings"},
		{"save settings without a mailbox", NewAdapter(quiet(), WithSettings(settings)),
			func(a *Adapter) error { return a.SaveSettings(ctx, &defaults) }, "mailbox"},
		{"select area", NewAdapter(quiet()), func(a *Adapter) error { return a.SelectArea(ctx, valobj.Rect{W: 1, H: 1}) }, "settings"},
		{"select area without a mailbox", NewAdapter(quiet(), WithSettings(settings)),
			func(a *Adapter) error { return a.SelectArea(ctx, valobj.Rect{W: 1, H: 1}) }, "mailbox"},
		{"pick window", NewAdapter(quiet()), func(a *Adapter) error { return a.PickWindow(ctx, entity.Window{ID: 1}) }, "settings"},
		{"pick window without a mailbox", NewAdapter(quiet(), WithSettings(settings)),
			func(a *Adapter) error { return a.PickWindow(ctx, entity.Window{ID: 1}) }, "mailbox"},
		{"windows", NewAdapter(quiet()), func(a *Adapter) error { _, err := a.Windows(ctx); return err }, "desktop"},
		{"dock", NewAdapter(quiet()), func(a *Adapter) error { _, err := a.Dock(ctx); return err }, "board"},
		{"dock without a desktop", NewAdapter(quiet(), WithBoard(&fakeBoard{})),
			func(a *Adapter) error { _, err := a.Dock(ctx); return err }, "desktop"},
		{"copy entry", NewAdapter(quiet()), func(a *Adapter) error { return a.CopyEntry(ctx, 1) }, "logbook"},
		{"copy entry without a desktop", NewAdapter(quiet(), WithLogbook(&fakeLogbook{})),
			func(a *Adapter) error { return a.CopyEntry(ctx, 1) }, "desktop"},
		{"open data folder", NewAdapter(quiet()), func(a *Adapter) error { return a.OpenDataFolder(ctx) }, "desktop"},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			var unwired *valobj.ErrNilDomain

			require.ErrorAs(t, tt.call(tt.api), &unwired)
			assert.Equal(t, tt.domain, unwired.Domain)
			assert.Contains(t, unwired.Error(), tt.domain)
		})
	}

	// Nothing was written for a select or a pick that could not be sent.
	for i := range *log {
		assert.NotEqual(t, "load", (*log)[i], "select area and pick window check the mailbox before they store")
	}
}

// SetNoReset remembers the switch for the next launch, then tells the
// engine; what cannot be remembered is not sent.
func TestSetNoResetIsRemembered(t *testing.T) {
	ctx := context.Background()
	u := newAPIUnderTest()
	u.settings.stored.Opacity = 80

	require.NoError(t, u.api.SetNoReset(ctx, true))

	assert.Equal(t, []string{"load", "save", "submit set-no-reset"}, *u.log)
	assert.True(t, u.settings.stored.NoReset)
	assert.Equal(t, 80, u.settings.stored.Opacity, "the other settings stay")
	assert.Equal(t, []valobj.Command{{Kind: valobj.CommandSetNoReset, On: true}}, u.mailbox.cmds)

	require.NoError(t, u.api.SetNoReset(ctx, false))
	assert.False(t, u.settings.stored.NoReset)

	u.mailbox.cmds = nil
	u.settings.saveErr = &valobj.ErrPlatform{Op: "write"}
	assert.Same(t, u.settings.saveErr, u.api.SetNoReset(ctx, true))
	assert.Empty(t, u.mailbox.cmds)
}

// Every store through the adapter moves the version, and only a store
// that worked does.
func TestSettingsVersionCountsStores(t *testing.T) {
	ctx := context.Background()
	u := newAPIUnderTest()

	version := func() uint64 {
		v, err := u.api.SettingsVersion(ctx)
		require.NoError(t, err)

		return v
	}

	assert.Equal(t, uint64(0), version())

	stored, err := u.api.Settings(ctx)
	require.NoError(t, err)
	require.NoError(t, u.api.SaveSettings(ctx, stored))
	assert.Equal(t, uint64(1), version())

	require.NoError(t, u.api.SelectArea(ctx, valobj.Rect{X: 1, Y: 2, W: 30, H: 10}))
	require.NoError(t, u.api.PickWindow(ctx, entity.Window{ID: 3, Owner: "Some Client"}))
	require.NoError(t, u.api.SetNoReset(ctx, true))
	assert.Equal(t, uint64(4), version())

	// Reads and commands that store nothing leave it.
	require.NoError(t, u.api.Start(ctx))
	_, err = u.api.Settings(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint64(4), version())

	u.settings.saveErr = &valobj.ErrPlatform{Op: "write"}
	require.Error(t, u.api.SaveSettings(ctx, stored))
	assert.Equal(t, uint64(4), version(), "a store that failed is no change")
}

// The hotkey adapter reports, the overlay holds, and each reads what the
// other wrote: the API is where the two meet.
func TestHotkeysAreReportedAndHeld(t *testing.T) {
	ctx := context.Background()
	u := newAPIUnderTest()

	got, err := u.api.Hotkeys(ctx)
	require.NoError(t, err)
	assert.Equal(t, valobj.HotkeyStatus{}, *got, "before a report nothing is supported")

	failed := []string{"reset"}
	require.NoError(t, u.api.ReportHotkeys(ctx, valobj.HotkeyStatus{Supported: true, Active: true, Failed: failed, Held: true}))

	got, err = u.api.Hotkeys(ctx)
	require.NoError(t, err)
	assert.Equal(t, valobj.HotkeyStatus{Supported: true, Active: true, Failed: []string{"reset"}}, *got,
		"the reporter's hold is not taken")

	// The answers are copies: changing one changes nothing kept.
	failed[0] = "start"
	got.Failed[0] = "skip"

	got, err = u.api.Hotkeys(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"reset"}, got.Failed)

	require.NoError(t, u.api.HoldHotkeys(ctx, true))

	got, err = u.api.Hotkeys(ctx)
	require.NoError(t, err)
	assert.True(t, got.Held)
	assert.True(t, got.Active)

	// A new report keeps the hold.
	require.NoError(t, u.api.ReportHotkeys(ctx, valobj.HotkeyStatus{Supported: true}))

	got, err = u.api.Hotkeys(ctx)
	require.NoError(t, err)
	assert.True(t, got.Held)
	assert.False(t, got.Active)

	require.NoError(t, u.api.HoldHotkeys(ctx, false))

	got, err = u.api.Hotkeys(ctx)
	require.NoError(t, err)
	assert.False(t, got.Held)
}
