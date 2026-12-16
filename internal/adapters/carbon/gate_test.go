package carbon

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

const ownPID int32 = 100

// The windows a test puts in front.
func gameWindow() *entity.Window {
	return &entity.Window{ID: 7, PID: 200, Owner: "MapleStory Classic World", Title: "MapleStory", Layer: 26, Width: 1366, Height: 796, OnScreen: true}
}

func overlayWindow() *entity.Window {
	return &entity.Window{ID: 9, PID: ownPID, Owner: "msct", OnScreen: true}
}

func otherApp() *entity.Window {
	return &entity.Window{ID: 11, PID: 300, Owner: "TextEdit", Title: "Untitled", OnScreen: true}
}

// stepper is the adapter's loop taken one look at a time, on a clock the
// test turns.
type stepper struct {
	t       *testing.T
	api     *fakeAPI
	windows *fakeWindows
	reg     *fakeRegistrar
	adapter *Adapter
	loop    *loop
	clock   time.Time
}

func newStepper(t *testing.T) *stepper {
	s := &stepper{t: t, api: newFakeAPI(), windows: &fakeWindows{}, reg: newFakeRegistrar(), clock: time.Unix(1_800_000_000, 0)}
	s.adapter = NewAdapter(quiet(), s.api, s.windows, WithOwnPID(ownPID),
		withRegistrar(func(*slog.Logger) (registrar, error) { return s.reg, nil }))
	s.adapter.now = func() time.Time { return s.clock }
	s.loop = &loop{front: front{windows: s.windows, own: ownPID}, keys: newKeys(s.reg, quiet())}

	return s
}

// look is one look after d.
func (s *stepper) look(d time.Duration) []string {
	s.t.Helper()

	s.clock = s.clock.Add(d)
	s.adapter.look(context.Background(), s.loop)

	return s.reg.keys()
}

func defaults() []string {
	return []string{"Shift+1", "Shift+2", "Shift+3", "Shift+4", "Shift+5", "Shift+6"}
}

func TestHotkeysWhileTheGameIsInFront(t *testing.T) {
	s := newStepper(t)
	s.windows.set(gameWindow(), gameWindow())

	assert.Equal(t, defaults(), s.look(0), "Shift+1 to 5, and click-through")

	status := s.api.reported()
	assert.True(t, status.Supported)
	assert.True(t, status.Active)
	assert.Empty(t, status.Failed)

	// While the game stays in front nothing more is done, and the game is
	// not looked for at every look.
	calls := len(s.reg.calls)

	for range 10 {
		assert.Equal(t, defaults(), s.look(DefaultEvery))
	}

	assert.Len(t, s.reg.calls, calls)
	assert.Equal(t, [2]int{11, 1}, s.windows.counts(), "one look for the game, kept for a few seconds")

	// After a while the answer is asked for again.
	s.look(recheck)
	assert.Equal(t, 2, s.windows.counts()[1])
}

func TestHotkeysWhileTheOverlayIsInFront(t *testing.T) {
	s := newStepper(t)
	s.windows.set(overlayWindow(), gameWindow())

	assert.Equal(t, defaults(), s.look(0))
	assert.Equal(t, 0, s.windows.counts()[1], "msct's own process needs no look for the game")

	// msct in front with no game running: still msct.
	s.windows.set(overlayWindow(), nil)
	assert.Equal(t, defaults(), s.look(DefaultEvery))
}

func TestNoHotkeysWhileAnotherAppIsInFront(t *testing.T) {
	s := newStepper(t)
	s.windows.set(otherApp(), gameWindow())

	assert.Empty(t, s.look(0), "!@#$ type normally in another application")

	status := s.api.reported()
	assert.True(t, status.Supported)
	assert.False(t, status.Active)

	// The game comes to the front, then another application again.
	s.windows.set(gameWindow(), gameWindow())
	assert.Equal(t, defaults(), s.look(DefaultEvery))

	s.windows.set(otherApp(), gameWindow())
	assert.Empty(t, s.look(DefaultEvery))
	assert.False(t, s.api.reported().Active)

	// Nothing in front at all.
	s.windows.set(nil, gameWindow())
	assert.Empty(t, s.look(DefaultEvery))

	// The window list cannot be read.
	s.windows.frontErr = &valobj.ErrPlatform{Op: "frontmost"}
	s.windows.set(gameWindow(), gameWindow())
	assert.Empty(t, s.look(DefaultEvery))
}

func TestNoHotkeysOnceTheGameIsGone(t *testing.T) {
	s := newStepper(t)
	s.windows.set(gameWindow(), gameWindow())
	assert.Equal(t, defaults(), s.look(0))

	// The game quits: another application comes to the front.
	s.windows.set(otherApp(), nil)
	assert.Empty(t, s.look(DefaultEvery))

	// A process left in front whose game window has gone is let go at the
	// next look for the game.
	s.windows.set(gameWindow(), gameWindow())
	assert.Equal(t, defaults(), s.look(DefaultEvery))
	s.windows.set(gameWindow(), nil)
	assert.Equal(t, defaults(), s.look(DefaultEvery), "kept for a moment")
	assert.Empty(t, s.look(recheck))

	// The window list failing is not taken for "no game", and not kept.
	s.windows.set(gameWindow(), gameWindow())
	s.windows.findErr = &valobj.ErrPlatform{Op: "window list"}
	assert.Empty(t, s.look(recheck))
	s.windows.findErr = nil
	assert.Equal(t, defaults(), s.look(DefaultEvery))
}

func TestARegistrationThatFails(t *testing.T) {
	s := newStepper(t)
	s.reg.taken["Shift+3"] = true
	s.windows.set(gameWindow(), gameWindow())

	assert.Equal(t, []string{"Shift+1", "Shift+2", "Shift+4", "Shift+5", "Shift+6"}, s.look(0), "the others are registered")

	status := s.api.reported()
	assert.True(t, status.Active)
	assert.Equal(t, []string{"reset"}, status.Failed)

	// Once the other application lets go, the next registration takes it.
	delete(s.reg.taken, "Shift+3")
	s.windows.set(otherApp(), gameWindow())
	s.look(DefaultEvery)
	assert.Equal(t, []string{"reset"}, s.api.reported().Failed, "the last attempt is what is said")

	s.windows.set(gameWindow(), gameWindow())
	assert.Equal(t, defaults(), s.look(DefaultEvery))
	assert.Empty(t, s.api.reported().Failed)

	// Every key taken: nothing is active.
	for i := range defaults() {
		s.reg.taken[defaults()[i]] = true
	}

	s.api.store(func(st *entity.Settings) { st.Hotkeys[entity.HotkeyNoReset] = "Shift+7" })
	assert.Equal(t, []string{"Shift+7"}, s.look(DefaultEvery))

	s.reg.taken["Shift+7"] = true
	s.api.store(func(st *entity.Settings) { st.Hotkeys[entity.HotkeyNoReset] = "Shift+8" })
	s.reg.taken["Shift+8"] = true
	assert.Empty(t, s.look(DefaultEvery))
	assert.False(t, s.api.reported().Active)
	assert.Len(t, s.api.reported().Failed, 7)
}

// A main thread too busy to answer (the overlay starting) is no key taken:
// the key is let go and asked for again at the next look, until it answers.
func TestARegistrationNotAnsweredInTime(t *testing.T) {
	s := newStepper(t)
	s.reg.late["Shift+3"] = true
	s.windows.set(gameWindow(), gameWindow())

	assert.Equal(t, defaults(), s.look(0), "registered all the same, late")
	assert.Empty(t, s.api.reported().Failed, "not taken")

	s.reg.mu.Lock()
	s.reg.calls = nil
	s.reg.mu.Unlock()
	delete(s.reg.late, "Shift+3")

	assert.Equal(t, defaults(), s.look(DefaultEvery))
	assert.Contains(t, s.reg.calls, "unregister Shift+3", "asked for again")
	assert.Contains(t, s.reg.calls, "register Shift+3")

	// Answered now: the next look does nothing.
	s.reg.calls = nil
	s.look(DefaultEvery)
	assert.Empty(t, s.reg.calls)

	// Late, then off: the late one is let go too.
	s.reg.late["Shift+1"] = true
	s.api.store(func(st *entity.Settings) { st.Hotkeys[entity.HotkeyNoReset] = "Shift+7" })
	s.look(DefaultEvery)
	s.windows.set(otherApp(), gameWindow())
	assert.Empty(t, s.look(DefaultEvery))
}

func TestRapidSwitching(t *testing.T) {
	s := newStepper(t)
	fronts := []*entity.Window{gameWindow(), otherApp(), overlayWindow(), otherApp(), gameWindow(), gameWindow(), otherApp()}
	want := []bool{true, false, true, false, true, true, false}

	for i := range fronts {
		s.windows.set(fronts[i], gameWindow())

		got := s.look(DefaultEvery)
		if want[i] {
			assert.Equal(t, defaults(), got, "look %d", i)
		} else {
			assert.Empty(t, got, "look %d", i)
		}
	}

	// Every registration was let go again before the next: never two of a
	// key at once, never an unregister of something not registered.
	registered := map[string]int{}

	for i := range s.reg.calls {
		assert.NotEqual(t, "unregister nothing", s.reg.calls[i])

		if key, ok := cut(s.reg.calls[i], "register "); ok {
			registered[key]++
			assert.Equal(t, 1, registered[key], "%s registered twice", key)
		}

		if key, ok := cut(s.reg.calls[i], "unregister "); ok {
			registered[key]--
		}
	}

	for key, n := range registered {
		assert.Equal(t, 0, n, "%s left registered", key)
	}
}

// cut is the rest of text after prefix, when it starts with it.
func cut(text, prefix string) (string, bool) {
	if len(text) < len(prefix) || text[:len(prefix)] != prefix {
		return "", false
	}

	return text[len(prefix):], true
}

func TestHeldOffSwitchedOffAndRebound(t *testing.T) {
	s := newStepper(t)
	s.windows.set(overlayWindow(), gameWindow())
	assert.Equal(t, defaults(), s.look(0))

	// A text field of the overlay has the keyboard: "!" must reach it.
	s.api.hold(true)
	assert.Empty(t, s.look(DefaultEvery))
	assert.False(t, s.api.reported().Active)

	fronts := s.windows.counts()[0]
	s.look(DefaultEvery)
	assert.Equal(t, fronts, s.windows.counts()[0], "held keys need no look at what is in front")

	s.api.hold(false)
	assert.Equal(t, defaults(), s.look(DefaultEvery))

	// Switched off in the settings.
	s.api.store(func(st *entity.Settings) { st.HotkeysOn = false })
	assert.Empty(t, s.look(DefaultEvery))

	// On again, with a key changed and one taken away.
	s.api.store(func(st *entity.Settings) {
		st.HotkeysOn = true
		st.Hotkeys[entity.HotkeyStart] = "F5"
		st.Hotkeys[entity.HotkeyClickThrough] = ""
	})
	assert.Equal(t, []string{"F5", "Shift+2", "Shift+3", "Shift+4", "Shift+5"}, s.look(DefaultEvery))

	// A key that does not parse is left out.
	s.api.store(func(st *entity.Settings) { st.Hotkeys[entity.HotkeyReset] = "Cmd+R" })
	assert.Equal(t, []string{"F5", "Shift+2", "Shift+4", "Shift+5"}, s.look(DefaultEvery))
}

// A window picked for the game changes the rule the game is looked for by.
func TestThePickedWindowIsTheGame(t *testing.T) {
	s := newStepper(t)
	s.adapter.rule = func(owner string) valobj.WindowMatch {
		match := valobj.DefaultWindowMatch()
		if len(owner) != 0 {
			match.Contains = []string{owner}
		}

		return match
	}

	client := &entity.Window{ID: 21, PID: 400, Owner: "Some Client", Title: "Game", Width: 1366, Height: 796, OnScreen: true}

	// The usual rule finds no game in front.
	s.windows.set(client, gameWindow())
	assert.Empty(t, s.look(0))

	// The user picks the client: the next look asks for it at once.
	s.api.store(func(st *entity.Settings) { st.GameOwner = "Some Client" })
	s.windows.set(client, client)
	assert.Equal(t, defaults(), s.look(DefaultEvery))

	matches := s.windows.matches
	require.NotEmpty(t, matches)
	assert.Equal(t, []string{"Some Client"}, matches[len(matches)-1].Contains)
}

func TestStopUnregisters(t *testing.T) {
	api, windows, reg := newFakeAPI(), &fakeWindows{}, newFakeRegistrar()
	windows.set(gameWindow(), gameWindow())

	adapter := NewAdapter(quiet(), api, windows, WithOwnPID(ownPID), WithEvery(5*time.Millisecond),
		withRegistrar(func(*slog.Logger) (registrar, error) { return reg, nil }))

	require.NoError(t, adapter.Start(context.Background()))

	require.Eventually(t, func() bool { return len(reg.keys()) == 6 }, 5*time.Second, 5*time.Millisecond)

	require.NoError(t, adapter.Stop())
	assert.Empty(t, reg.keys())
	assert.True(t, reg.isClosed())
	assert.False(t, api.reported().Active, "the last report says nothing is registered")

	// Once is enough; again is harmless.
	require.NoError(t, adapter.Stop())

	// Stop without Start does nothing.
	require.NoError(t, NewAdapter(quiet(), api, windows).Stop())
}

func TestAPressDoesItsAction(t *testing.T) {
	api, windows, reg := newFakeAPI(), &fakeWindows{}, newFakeRegistrar()
	windows.set(gameWindow(), gameWindow())

	adapter := NewAdapter(quiet(), api, windows, WithOwnPID(ownPID), WithEvery(5*time.Millisecond),
		withRegistrar(func(*slog.Logger) (registrar, error) { return reg, nil }))

	require.NoError(t, adapter.Start(context.Background()))

	defer func() { require.NoError(t, adapter.Stop()) }()

	require.Eventually(t, func() bool { return len(reg.keys()) == 6 }, 5*time.Second, 5*time.Millisecond)

	// Shift+3 is the third action, Reset, under id 3.
	reg.presses <- 3

	require.Eventually(t, func() bool { return len(api.noted()) == 1 }, 5*time.Second, 5*time.Millisecond)
	assert.Equal(t, []string{"reset"}, api.noted())

	// A press of an id nothing is registered under does nothing.
	reg.presses <- 30

	reg.presses <- 1

	require.Eventually(t, func() bool { return len(api.noted()) == 2 }, 5*time.Second, 5*time.Millisecond)
	assert.Equal(t, []string{"reset", "start"}, api.noted())

	// Shift+2 is "Save to log", under id 2.
	reg.presses <- 2

	require.Eventually(t, func() bool { return len(api.noted()) == 3 }, 5*time.Second, 5*time.Millisecond)
	assert.Equal(t, []string{"reset", "start", "save-log"}, api.noted())
}

func TestStartWithoutHotkeys(t *testing.T) {
	api := newFakeAPI()
	api.status = valobj.HotkeyStatus{Supported: true}

	adapter := NewAdapter(quiet(), api, &fakeWindows{},
		withRegistrar(func(*slog.Logger) (registrar, error) { return nil, &valobj.ErrUnsupported{Feature: "hotkeys"} }))

	var unsupported *valobj.ErrUnsupported

	require.ErrorAs(t, adapter.Start(context.Background()), &unsupported)
	assert.False(t, api.reported().Supported, "the overlay is told there are none")
	require.NoError(t, adapter.Stop())

	var unwired *valobj.ErrNilDomain

	require.ErrorAs(t, NewAdapter(quiet(), nil, &fakeWindows{}).Start(context.Background()), &unwired)
	require.ErrorAs(t, NewAdapter(quiet(), api, nil).Start(context.Background()), &unwired)
}

// notesApp is an unrelated application with the game's name in a window's
// title, such as a note about the game's market.
func notesApp() *entity.Window {
	return &entity.Window{ID: 44, PID: 400, Owner: "Obsidian", Title: "Maplestory Classic Market - Notes", Layer: 0, Width: 1200,
		Height: 800, OnScreen: true}
}

// An application with the game's name in a title is not the game: with it in
// front the hotkeys stay off, whether the game is closed or open behind it.
// The rule asked takes no window by its title alone, so the window list
// (quartz) answers no window while the game is closed.
func TestNoHotkeysWithATitleOnlyAppInFront(t *testing.T) {
	s := newStepper(t)

	s.windows.set(notesApp(), nil)
	assert.Empty(t, s.look(0), "the game is closed")
	assert.False(t, s.api.reported().Active)

	s.windows.set(notesApp(), gameWindow())
	assert.Empty(t, s.look(recheck), "the game is open behind it")
	assert.False(t, s.api.reported().Active)

	s.windows.mu.Lock()
	asked := s.windows.matches
	s.windows.mu.Unlock()

	require.NotEmpty(t, asked)

	for i := range asked {
		assert.Equal(t, valobj.TitleOff, asked[i].TitleMaxLayer, "no window is the game by its title")
	}

	s.windows.set(gameWindow(), gameWindow())
	assert.Equal(t, defaults(), s.look(DefaultEvery), "the game itself in front")
}
