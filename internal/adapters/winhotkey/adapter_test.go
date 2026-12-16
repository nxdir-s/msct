package winhotkey

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/hotkeys"
	"github.com/nxdir-s/msct/internal/ports"
)

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// fakeAPI is the part of ports.API the gate calls: the settings, their
// version and the hotkeys' status. The rest of ports.API is the embedded
// nil interface, which the gate never calls without a press.
type fakeAPI struct {
	ports.API

	mu       sync.Mutex
	settings entity.Settings
	status   valobj.HotkeyStatus
}

func (f *fakeAPI) Settings(context.Context) (*entity.Settings, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := f.settings

	return &out, nil
}

func (f *fakeAPI) SettingsVersion(context.Context) (uint64, error) {
	return 1, nil
}

func (f *fakeAPI) Hotkeys(context.Context) (*valobj.HotkeyStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := f.status

	return &out, nil
}

func (f *fakeAPI) ReportHotkeys(_ context.Context, status valobj.HotkeyStatus) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.status = status

	return nil
}

func (f *fakeAPI) reported() valobj.HotkeyStatus {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.status
}

// fakeWindows is a ports.Windows whose frontmost application and game
// window the test sets. It counts what it was asked and keeps the rules
// the game was looked for by.
type fakeWindows struct {
	mu sync.Mutex

	front *entity.Window
	game  *entity.Window

	fronts  int
	finds   int
	matches []valobj.WindowMatch
}

func (f *fakeWindows) set(front, game *entity.Window) {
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

	if f.front == nil {
		return nil, &valobj.ErrNoWindow{}
	}

	out := *f.front

	return &out, nil
}

func (f *fakeWindows) Bounds(context.Context, uint32) (*entity.Window, error) {
	return nil, &valobj.ErrNoWindow{}
}

func (f *fakeWindows) ScreenAccess(context.Context, bool) (bool, error) {
	return true, nil
}

// asked is how often the frontmost application and the game were asked
// for, and the rules the game was looked for by.
type asked struct {
	fronts  int
	finds   int
	matches []valobj.WindowMatch
}

func (f *fakeWindows) asked() asked {
	f.mu.Lock()
	defer f.mu.Unlock()

	return asked{fronts: f.fronts, finds: f.finds, matches: slices.Clone(f.matches)}
}

// fakeRegistrar is a hotkeys.Registrar that keeps what is registered.
type fakeRegistrar struct {
	mu sync.Mutex

	registered map[uint32]valobj.Hotkey
	presses    chan uint32
	closed     bool
}

func newFakeRegistrar() *fakeRegistrar {
	return &fakeRegistrar{registered: map[uint32]valobj.Hotkey{}, presses: make(chan uint32)}
}

func (f *fakeRegistrar) Register(id uint32, key valobj.Hotkey) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.registered[id] = key

	return nil
}

func (f *fakeRegistrar) Unregister(id uint32) error {
	f.mu.Lock()
	defer f.mu.Unlock()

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

func (f *fakeRegistrar) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.registered)
}

func (f *fakeRegistrar) isClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.closed
}

// The Adapter is a hotkeys.Gate over the Windows registrar: its options
// reach the gate, and Stop lets every key go and closes the registrar.
func TestTheAdapterForwardsToTheGate(t *testing.T) {
	const ownPID int32 = 100

	api := &fakeAPI{settings: entity.DefaultSettings()}
	api.settings.GameOwner = "Some Client"

	client := &entity.Window{ID: 21, PID: 400, Owner: "Some Client", Title: "Game", Width: 1366, Height: 768, OnScreen: true}
	other := &entity.Window{ID: 11, PID: 300, Owner: "Notepad", Title: "Untitled", OnScreen: true}
	own := &entity.Window{ID: 9, PID: ownPID, Owner: "msct", OnScreen: true}

	windows := &fakeWindows{}
	windows.set(client, client)

	reg := newFakeRegistrar()
	owners := make(chan string, 4)

	rule := func(owner string) valobj.WindowMatch {
		owners <- owner

		match := valobj.DefaultWindowMatch()
		match.Contains = []string{owner}

		return match
	}

	adapter := NewAdapter(quiet(), api, windows, WithOwnPID(ownPID), WithEvery(5*time.Millisecond), WithRule(rule),
		withRegistrar(func(*slog.Logger) (hotkeys.Registrar, error) { return reg, nil }))

	require.NoError(t, adapter.Start(context.Background()))

	// WithRule: the picked application's rule finds the game.
	require.Eventually(t, func() bool { return reg.count() == 6 }, 5*time.Second, time.Millisecond)
	assert.Equal(t, "Some Client", <-owners)

	matches := windows.asked().matches
	require.NotEmpty(t, matches)
	assert.Equal(t, []string{"Some Client"}, matches[len(matches)-1].Contains)

	// WithEvery: five looks take far less than one look of the default
	// 250 ms.
	fronts := windows.asked().fronts
	assert.Eventually(t, func() bool { return windows.asked().fronts >= fronts+5 }, 200*time.Millisecond, time.Millisecond)

	// Another application in front: the keys are let go.
	windows.set(other, client)
	require.Eventually(t, func() bool { return reg.count() == 0 }, 5*time.Second, time.Millisecond)

	// WithOwnPID: the process set is msct, whose window needs no look for
	// the game; this process's own id is not it.
	windows.set(own, nil)
	require.Eventually(t, func() bool { return reg.count() == 6 }, 5*time.Second, time.Millisecond)

	finds := windows.asked().finds
	fronts = windows.asked().fronts
	require.Eventually(t, func() bool { return windows.asked().fronts >= fronts+3 }, 5*time.Second, time.Millisecond)
	assert.Equal(t, finds, windows.asked().finds)

	// Stop lets every key go and closes the registrar; again is harmless.
	require.NoError(t, adapter.Stop())
	assert.Zero(t, reg.count())
	assert.True(t, reg.isClosed())
	assert.False(t, api.reported().Active, "the last report says nothing is registered")
	require.NoError(t, adapter.Stop())

	// Stop without Start does nothing.
	require.NoError(t, NewAdapter(quiet(), api, windows).Stop())
}

// TestTheGateOverTheRegistrar runs the gate over the registrar of this
// package, with a fakeQueue for the system: the default keys are
// registered on the registrar's thread while msct is in front, and Stop
// lets them go and ends the thread.
func TestTheGateOverTheRegistrar(t *testing.T) {
	const ownPID int32 = 100

	api := &fakeAPI{settings: entity.DefaultSettings()}
	windows := &fakeWindows{}
	windows.set(&entity.Window{ID: 9, PID: ownPID, Owner: "msct", OnScreen: true}, nil)

	sys := newFakeQueue()

	var reg *registrar

	adapter := NewAdapter(quiet(), api, windows, WithOwnPID(ownPID), WithEvery(5*time.Millisecond),
		withRegistrar(func(logger *slog.Logger) (hotkeys.Registrar, error) {
			r, err := newRegistrar(logger, sys, waitFor)
			if err != nil {
				return nil, err
			}

			reg = r

			return r, nil
		}))

	require.NoError(t, adapter.Start(context.Background()))
	require.Eventually(t, func() bool { return len(sys.state().registered) == 6 }, 5*time.Second, time.Millisecond)
	require.Eventually(t, func() bool { return api.reported().Active }, 5*time.Second, time.Millisecond)

	for id, k := range sys.state().registered {
		assert.NotZero(t, k.modifiers&modNoRepeat, "id %d", id)
	}

	require.NoError(t, adapter.Stop())
	assert.Empty(t, sys.state().registered)
	assert.True(t, ended(reg))
	assert.False(t, api.reported().Active)
}
