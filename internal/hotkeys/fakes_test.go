package hotkeys

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// fakeWindows is a ports.Windows whose frontmost application and game
// window a test sets. It counts what it was asked.
type fakeWindows struct {
	mu sync.Mutex

	front    *entity.Window
	frontErr error
	game     *entity.Window
	findErr  error

	fronts  int
	finds   int
	matches []valobj.WindowMatch
}

func (f *fakeWindows) set(front *entity.Window, game *entity.Window) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.front, f.game = front, game
}

func (f *fakeWindows) List(context.Context) ([]entity.Window, error) {
	return nil, &valobj.ErrUnsupported{Feature: "window list in the fake"}
}

func (f *fakeWindows) Find(_ context.Context, match valobj.WindowMatch) (*entity.Window, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.finds++
	f.matches = append(f.matches, match)

	if f.findErr != nil {
		return nil, f.findErr
	}

	if f.game == nil {
		return nil, &valobj.ErrNoWindow{}
	}

	out := *f.game

	return &out, nil
}

func (f *fakeWindows) Frontmost(context.Context) (*entity.Window, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.fronts++

	if f.frontErr != nil {
		return nil, f.frontErr
	}

	if f.front == nil {
		return nil, &valobj.ErrNoWindow{}
	}

	out := *f.front

	return &out, nil
}

// Bounds is the game, when id is its number.
func (f *fakeWindows) Bounds(_ context.Context, id uint32) (*entity.Window, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.game == nil || f.game.ID != id {
		return nil, &valobj.ErrNoWindow{}
	}

	out := *f.game

	return &out, nil
}

func (f *fakeWindows) ScreenAccess(context.Context, bool) (bool, error) {
	return true, nil
}

func (f *fakeWindows) counts() [2]int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return [2]int{f.fronts, f.finds}
}

// fakeRegistrar is a registrar that keeps what is registered. A key in
// taken belongs to another application.
type fakeRegistrar struct {
	mu sync.Mutex

	registered map[uint32]valobj.Hotkey
	taken      map[string]bool
	// late are the keys whose registration the main thread is too busy
	// to answer in time; it registers them all the same.
	late    map[string]bool
	calls   []string
	presses chan uint32
	closed  bool
}

func newFakeRegistrar() *fakeRegistrar {
	return &fakeRegistrar{registered: map[uint32]valobj.Hotkey{}, taken: map[string]bool{}, late: map[string]bool{},
		presses: make(chan uint32, 4)}
}

func (f *fakeRegistrar) Register(id uint32, key valobj.Hotkey) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, "register "+key.String())

	if f.taken[key.String()] {
		return &ErrTaken{Key: key.String()}
	}

	f.registered[id] = key

	if f.late[key.String()] {
		return &valobj.ErrTimeout{Op: "registering a hotkey", After: 2 * time.Second}
	}

	return nil
}

func (f *fakeRegistrar) Unregister(id uint32) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	key, ok := f.registered[id]
	if !ok {
		f.calls = append(f.calls, "unregister nothing")

		return &valobj.ErrPlatform{Op: "unregister", Detail: "no such hotkey"}
	}

	f.calls = append(f.calls, "unregister "+key.String())
	delete(f.registered, id)

	return nil
}

func (f *fakeRegistrar) Presses() <-chan uint32 {
	return f.presses
}

func (f *fakeRegistrar) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.closed = true
	clear(f.registered)

	return nil
}

// keys lists what is registered, sorted.
func (f *fakeRegistrar) keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := []string{}
	for _, key := range f.registered {
		out = append(out, key.String())
	}

	slices.Sort(out)

	return out
}

func (f *fakeRegistrar) isClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.closed
}

// fakeAPI is a ports.API holding a Snapshot, the settings and the hotkeys'
// status, that notes every write by name.
type fakeAPI struct {
	mu sync.Mutex

	snap     *valobj.Snapshot
	settings entity.Settings
	version  uint64
	status   valobj.HotkeyStatus
	held     bool
	reports  int

	calls []string
	err   error
}

func newFakeAPI() *fakeAPI {
	return &fakeAPI{settings: entity.DefaultSettings()}
}

func (f *fakeAPI) note(call string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call)

	return f.err
}

func (f *fakeAPI) noted() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.calls)
}

// store changes the settings as another caller of the API would.
func (f *fakeAPI) store(edit func(s *entity.Settings)) {
	f.mu.Lock()
	defer f.mu.Unlock()

	edit(&f.settings)
	f.settings.Hotkeys = cloneHotkeys(f.settings.Hotkeys)
	f.version++
}

func (f *fakeAPI) hold(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.held = on
}

func (f *fakeAPI) reported() valobj.HotkeyStatus {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.status
}

func cloneHotkeys(in map[entity.HotkeyAction]string) map[entity.HotkeyAction]string {
	out := make(map[entity.HotkeyAction]string, len(in))
	for action, key := range in {
		out[action] = key
	}

	return out
}

func (f *fakeAPI) Start(context.Context) error { return f.note("start") }
func (f *fakeAPI) Pause(context.Context) error { return f.note("pause") }
func (f *fakeAPI) Reset(context.Context) error { return f.note("reset") }

func (f *fakeAPI) SaveLog(context.Context) error { return f.note("save-log") }

func (f *fakeAPI) SetNoReset(_ context.Context, on bool) error {
	if on {
		return f.note("no-reset on")
	}

	return f.note("no-reset off")
}

func (f *fakeAPI) SetLogRun(_ context.Context, on bool) error {
	if on {
		return f.note("log-run on")
	}

	return f.note("log-run off")
}

func (f *fakeAPI) SetLevel(context.Context, int) error                      { return f.note("level") }
func (f *fakeAPI) SelectArea(context.Context, valobj.Rect) error            { return f.note("select-area") }
func (f *fakeAPI) PickWindow(context.Context, entity.Window) error          { return f.note("pick-window") }
func (f *fakeAPI) RenameMap(context.Context, int64, string) error           { return f.note("rename") }
func (f *fakeAPI) SetNote(context.Context, int64, string) error             { return f.note("note") }
func (f *fakeAPI) DeleteEntry(context.Context, int64) error                 { return f.note("delete") }
func (f *fakeAPI) CopyEntry(context.Context, int64) error                   { return f.note("copy") }
func (f *fakeAPI) OpenDataFolder(context.Context) error                     { return f.note("open-data-folder") }
func (f *fakeAPI) Dock(context.Context) (*valobj.Dock, error)               { return &valobj.Dock{}, nil }
func (f *fakeAPI) LastCapture(context.Context) (*valobj.CaptureView, error) { return nil, nil }
func (f *fakeAPI) Entries(context.Context) ([]entity.Entry, error)          { return nil, nil }
func (f *fakeAPI) Windows(context.Context) ([]entity.Window, error)         { return nil, nil }

func (f *fakeAPI) PotionItems(context.Context) ([]entity.PotionItem, error) {
	return nil, nil
}

func (f *fakeAPI) Snapshot(context.Context) (*valobj.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.snap, nil
}

func (f *fakeAPI) Settings(context.Context) (*entity.Settings, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return nil, f.err
	}

	out := f.settings
	out.Hotkeys = cloneHotkeys(f.settings.Hotkeys)

	return &out, nil
}

func (f *fakeAPI) SaveSettings(_ context.Context, s *entity.Settings) error {
	if err := f.note("save-settings"); err != nil {
		return err
	}

	f.store(func(stored *entity.Settings) { *stored = *s })

	return nil
}

func (f *fakeAPI) SettingsVersion(context.Context) (uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.version, nil
}

func (f *fakeAPI) Hotkeys(context.Context) (*valobj.HotkeyStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := f.status
	out.Failed = slices.Clone(f.status.Failed)
	out.Held = f.held

	return &out, nil
}

func (f *fakeAPI) ReportHotkeys(_ context.Context, status valobj.HotkeyStatus) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.status = status
	f.reports++

	return nil
}

func (f *fakeAPI) HoldHotkeys(_ context.Context, hold bool) error {
	f.hold(hold)

	return nil
}
