package overlay

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/assets"
	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeWindow is a ports.OverlayWindow that only notes its calls.
type fakeWindow struct {
	raised    []int
	accessory []bool
	placed    []valobj.PointF
}

func (f *fakeWindow) Raise(aboveLayer int) error {
	f.raised = append(f.raised, aboveLayer)

	return nil
}

func (f *fakeWindow) SetActivation(accessory bool) error {
	f.accessory = append(f.accessory, accessory)

	return nil
}

func (f *fakeWindow) Place(topLeft valobj.PointF) error {
	f.placed = append(f.placed, topLeft)

	return nil
}

// TopLeft is where the window was last placed.
func (f *fakeWindow) TopLeft() (valobj.PointF, error) {
	if len(f.placed) == 0 {
		return valobj.PointF{}, nil
	}

	return f.placed[len(f.placed)-1], nil
}

// fakeAPI is a ports.API a test scripts: it hands out what the test put in
// it, keeps what was written, and notes every write by name.
type fakeAPI struct {
	snap    *valobj.Snapshot
	capture *valobj.CaptureView

	settings entity.Settings
	windows  []entity.Window
	layer    int

	// err is what every write answers, readErr what Settings and Windows
	// answer, and layerErr what Dock answers. Dock is dock, or, while none
	// was stored, the game at layer in a regular strip (someDock), unless
	// layerErr is set. Dock is asked from the shell's poller: dock is safe
	// to store while the overlay runs, layer and layerErr are set before.
	err      error
	readErr  error
	layerErr error
	dock     atomic.Pointer[valobj.Dock]

	calls  []string
	levels []int
	areas  []valobj.Rect
	picked []entity.Window
	saved  []entity.Settings

	// entries is the log Entries hands out, entriesErr what it answers
	// instead, and reads how often it was asked.
	entries    []entity.Entry
	entriesErr error
	reads      int

	// What the log's writes were called with.
	switches []bool
	notes    []noted
	renames  []noted
	deleted  []int64
	copied   []int64

	// items are the potions PotionItems hands out, and itemsErr what it
	// answers instead.
	items    []entity.PotionItem
	itemsErr error

	// version counts the stores of the settings, hotkeys is what the
	// hotkeys are doing, and holds what HoldHotkeys was called with.
	version uint64
	hotkeys valobj.HotkeyStatus
	holds   []bool
}

// noted is a write to one log entry: its ID and the text that came with
// it.
type noted struct {
	id   int64
	text string
}

func newFakeAPI() *fakeAPI {
	return &fakeAPI{settings: entity.DefaultSettings()}
}

func (f *fakeAPI) note(call string) error {
	f.calls = append(f.calls, call)

	return f.err
}

func (f *fakeAPI) Start(context.Context) error          { return f.note("start") }
func (f *fakeAPI) Pause(context.Context) error          { return f.note("pause") }
func (f *fakeAPI) Reset(context.Context) error          { return f.note("reset") }
func (f *fakeAPI) SaveLog(context.Context) error        { return f.note("save-log") }
func (f *fakeAPI) OpenDataFolder(context.Context) error { return f.note("open-data-folder") }

func (f *fakeAPI) PotionItems(context.Context) ([]entity.PotionItem, error) {
	f.calls = append(f.calls, "potion-items")

	if f.itemsErr != nil {
		return nil, f.itemsErr
	}

	return append([]entity.PotionItem(nil), f.items...), nil
}

func (f *fakeAPI) SetNoReset(_ context.Context, on bool) error {
	f.switches = append(f.switches, on)

	return f.note("no-reset")
}

func (f *fakeAPI) SetLogRun(_ context.Context, on bool) error {
	f.switches = append(f.switches, on)

	return f.note("log-run")
}

func (f *fakeAPI) DeleteEntry(_ context.Context, id int64) error {
	f.deleted = append(f.deleted, id)

	return f.note("delete")
}

func (f *fakeAPI) CopyEntry(_ context.Context, id int64) error {
	f.copied = append(f.copied, id)

	return f.note("copy")
}

func (f *fakeAPI) RenameMap(_ context.Context, id int64, name string) error {
	f.renames = append(f.renames, noted{id: id, text: name})

	return f.note("rename")
}

func (f *fakeAPI) SetNote(_ context.Context, id int64, note string) error {
	f.notes = append(f.notes, noted{id: id, text: note})

	return f.note("note")
}

func (f *fakeAPI) SetLevel(_ context.Context, level int) error {
	if err := f.note("level"); err != nil {
		return err
	}

	f.levels = append(f.levels, level)

	return nil
}

func (f *fakeAPI) SelectArea(_ context.Context, area valobj.Rect) error {
	if err := f.note("select-area"); err != nil {
		return err
	}

	f.areas = append(f.areas, area)
	f.settings.AreaX, f.settings.AreaY, f.settings.AreaW, f.settings.AreaH = area.X, area.Y, area.W, area.H

	return nil
}

func (f *fakeAPI) PickWindow(_ context.Context, window entity.Window) error {
	if err := f.note("pick-window"); err != nil {
		return err
	}

	f.picked = append(f.picked, window)
	f.settings.GameOwner = window.Owner

	return nil
}

func (f *fakeAPI) Snapshot(context.Context) (*valobj.Snapshot, error) {
	return f.snap, nil
}

func (f *fakeAPI) LastCapture(context.Context) (*valobj.CaptureView, error) {
	return f.capture, nil
}

func (f *fakeAPI) Entries(context.Context) ([]entity.Entry, error) {
	f.reads++

	if f.entriesErr != nil {
		return nil, f.entriesErr
	}

	// A copy, as a read of the database is.
	return append([]entity.Entry(nil), f.entries...), nil
}

func (f *fakeAPI) Settings(context.Context) (*entity.Settings, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}

	out := f.settings

	return &out, nil
}

func (f *fakeAPI) SaveSettings(_ context.Context, s *entity.Settings) error {
	if err := f.note("save-settings"); err != nil {
		return err
	}

	f.settings = *s
	f.saved = append(f.saved, *s)
	f.version++

	return nil
}

// store is a store of the settings by someone else than the overlay, such
// as a hotkey.
func (f *fakeAPI) store(edit func(s *entity.Settings)) {
	edit(&f.settings)
	f.version++
}

func (f *fakeAPI) SettingsVersion(context.Context) (uint64, error) {
	return f.version, nil
}

func (f *fakeAPI) Hotkeys(context.Context) (*valobj.HotkeyStatus, error) {
	out := f.hotkeys
	out.Failed = slices.Clone(f.hotkeys.Failed)

	return &out, nil
}

func (f *fakeAPI) ReportHotkeys(_ context.Context, status valobj.HotkeyStatus) error {
	f.hotkeys = status

	return nil
}

func (f *fakeAPI) HoldHotkeys(_ context.Context, hold bool) error {
	f.holds = append(f.holds, hold)
	f.hotkeys.Held = hold

	return nil
}

func (f *fakeAPI) Windows(context.Context) ([]entity.Window, error) {
	f.calls = append(f.calls, "windows")

	return f.windows, f.readErr
}

func (f *fakeAPI) Dock(context.Context) (*valobj.Dock, error) {
	if f.layerErr != nil {
		return nil, f.layerErr
	}

	if dock := f.dock.Load(); dock != nil {
		kept := *dock

		return &kept, nil
	}

	dock := someDock(283, 768)
	dock.Layer = f.layer

	return &dock, nil
}

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// testFonts parses the embedded typeface.
func testFonts(t testing.TB) *kit.Fonts {
	t.Helper()

	fonts, err := loadFonts()
	require.NoError(t, err)

	return fonts
}

func loadFonts() (*kit.Fonts, error) {
	names := [4]string{"Manrope.ttf", "ManropeSemiBold.ttf", "ManropeBold.ttf", "ManropeExtraBold.ttf"}

	var files [4][]byte

	for i := range names {
		data, err := assets.FS.ReadFile("fonts/" + names[i])
		if err != nil {
			return nil, err
		}

		files[i] = data
	}

	return kit.NewFonts(kit.Typeface{Regular: files[0], SemiBold: files[1], Bold: files[2], ExtraBold: files[3]})
}

// tracking is a session in full swing at level 27.
func tracking() *valobj.Snapshot {
	return &valobj.Snapshot{
		State: valobj.StateTracking, Status: "Tracking · Lv 27", Detail: "Reading the EXP bar once a second.",
		Started: true, Elapsed: 25*time.Minute + 7*time.Second,
		Level: 27, Exp: 38849, Percent: 61.02, ExpRead: true, ExpNeed: 63665,
		ExpGained: 6429, ExpPerHour: 15429.4, ExpPerHourKnown: true, ExpPerHourRecent: 17321, ExpPerHourRecentKnown: true,
		ToLevel: 86 * time.Minute,
	}
}

func TestAPIFakeIsThePort(t *testing.T) {
	var api ports.API = newFakeAPI()

	assert.NotNil(t, api)
}

func TestNewOverlayDefaultsAndOptions(t *testing.T) {
	fonts := testFonts(t)

	o := NewOverlay(newFakeAPI(), &fakeWindow{}, fonts, quiet())
	assert.False(t, o.accessory)
	assert.Nil(t, o.script)
	assert.Equal(t, DefaultSettle, o.settle)
	assert.Equal(t, kit.DefaultTheme(), o.theme)

	script := func(context.Context, *Director) bool { return false }

	o = NewOverlay(newFakeAPI(), &fakeWindow{}, fonts, quiet(), WithAccessory(true), WithScript(script, 4))
	assert.True(t, o.accessory)
	assert.NotNil(t, o.script)
	assert.Equal(t, 4, o.settle)

	o = NewOverlay(newFakeAPI(), &fakeWindow{}, fonts, quiet(), WithScript(script, 0))
	assert.Equal(t, DefaultSettle, o.settle, "no settle time given keeps the usual one")
}

// Run names the dependency it is missing before it opens anything.
func TestRunNeedsItsDependencies(t *testing.T) {
	fonts := testFonts(t)
	ctx := context.Background()

	tests := []struct {
		overlay *Overlay
		domain  string
	}{
		{NewOverlay(nil, &fakeWindow{}, fonts, quiet()), "api"},
		{NewOverlay(newFakeAPI(), nil, fonts, quiet()), "overlay window"},
		{NewOverlay(newFakeAPI(), &fakeWindow{}, nil, quiet()), "fonts"},
	}

	for i := range tests {
		var unwired *valobj.ErrNilDomain

		require.ErrorAs(t, tests[i].overlay.Run(ctx), &unwired)
		assert.Equal(t, tests[i].domain, unwired.Domain)
	}
}

func TestRunIsUnsupportedWithoutAWindowSystem(t *testing.T) {
	// Only the stub side can be run in a test: the real window needs the
	// main thread, which smoke_test.go gives it in a process of its own.
	if !stubbed() {
		t.Skip("the Ebitengine window needs the main thread; see TestOverlayOpensAndCloses")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := NewOverlay(newFakeAPI(), &fakeWindow{}, testFonts(t), quiet()).Run(ctx)

	var unsupported *valobj.ErrUnsupported
	assert.ErrorAs(t, err, &unsupported)
}

func TestDragStep(t *testing.T) {
	const width, height = 240, 84

	type tick struct {
		pressed  bool
		cursor   valobj.Point
		position valobj.Point
		want     valobj.Point
		moved    bool
	}

	tests := []struct {
		name  string
		ticks []tick
	}{
		{
			name: "no button, no move",
			ticks: []tick{
				{false, valobj.Point{X: 10, Y: 10}, valobj.Point{X: 100, Y: 100}, valobj.Point{X: 100, Y: 100}, false},
			},
		},
		{
			name: "press grabs, then the window follows the cursor",
			ticks: []tick{
				{true, valobj.Point{X: 10, Y: 10}, valobj.Point{X: 100, Y: 100}, valobj.Point{X: 100, Y: 100}, false},
				{true, valobj.Point{X: 15, Y: 7}, valobj.Point{X: 100, Y: 100}, valobj.Point{X: 105, Y: 97}, true},
				// The window moved, so the cursor is back on the grab point.
				{true, valobj.Point{X: 10, Y: 10}, valobj.Point{X: 105, Y: 97}, valobj.Point{X: 105, Y: 97}, false},
				{false, valobj.Point{X: 10, Y: 10}, valobj.Point{X: 105, Y: 97}, valobj.Point{X: 105, Y: 97}, false},
			},
		},
		{
			name: "a press that starts off the card is not a grab",
			ticks: []tick{
				{true, valobj.Point{X: -5, Y: 10}, valobj.Point{X: 100, Y: 100}, valobj.Point{X: 100, Y: 100}, false},
				{true, valobj.Point{X: 20, Y: 10}, valobj.Point{X: 100, Y: 100}, valobj.Point{X: 100, Y: 100}, false},
				{true, valobj.Point{X: 240, Y: 10}, valobj.Point{X: 100, Y: 100}, valobj.Point{X: 100, Y: 100}, false},
			},
		},
		{
			name: "a release ends the drag and the next press grabs anew",
			ticks: []tick{
				{true, valobj.Point{X: 10, Y: 10}, valobj.Point{X: 0, Y: 0}, valobj.Point{X: 0, Y: 0}, false},
				{false, valobj.Point{X: 50, Y: 50}, valobj.Point{X: 0, Y: 0}, valobj.Point{X: 0, Y: 0}, false},
				{true, valobj.Point{X: 50, Y: 50}, valobj.Point{X: 0, Y: 0}, valobj.Point{X: 0, Y: 0}, false},
				{true, valobj.Point{X: 51, Y: 50}, valobj.Point{X: 0, Y: 0}, valobj.Point{X: 1, Y: 0}, true},
			},
		},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			var d drag

			for j := range tt.ticks {
				k := &tt.ticks[j]

				got, moved := d.step(k.pressed, k.cursor, k.position, width, height)
				assert.Equal(t, k.moved, moved, "tick %d", j)
				assert.Equal(t, k.want, got, "tick %d", j)
			}
		})
	}
}
