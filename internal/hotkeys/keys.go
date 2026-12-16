package hotkeys

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// recheck is how long the answer for the application in front is kept
// before the game is looked for again while it stays in front.
const recheck time.Duration = 5 * time.Second

// ErrTaken is a hotkey another application has registered already.
type ErrTaken struct {
	Key string
}

func (e *ErrTaken) Error() string {
	return "the hotkey " + e.Key + " is taken by another application"
}

// Registrar registers hotkeys with the system and hands out their presses:
// adapters/carbon on macOS, adapters/winhotkey on Windows, a fake in the
// tests. ids are small numbers from 1.
type Registrar interface {
	// Register registers key under id. It answers *ErrTaken when another
	// application has the key.
	Register(id uint32, key valobj.Hotkey) error
	Unregister(id uint32) error
	// Presses delivers the id of every hotkey pressed.
	Presses() <-chan uint32
	// Close unregisters what is left and lets the system go.
	Close() error
}

// binding is one action with its key.
type binding struct {
	action entity.HotkeyAction
	key    valobj.Hotkey
}

// bindings is the hotkeys s asks for: none while they are switched off,
// otherwise every action with a key that parses, in the actions' order.
func bindings(s *entity.Settings) []binding {
	if s == nil || !s.HotkeysOn {
		return nil
	}

	actions := entity.HotkeyActions()
	out := make([]binding, 0, len(actions))

	for i := range actions {
		key, ok := valobj.ParseHotkey(s.Hotkey(actions[i]))
		if !ok {
			continue
		}

		out = append(out, binding{action: actions[i], key: key})
	}

	return out
}

// front answers whether msct or the game is the frontmost application:
// msct's own process, or the process of the window the game rule finds. Looking for
// the game lists every window, so the answer for the application in front
// is kept while it stays in front, and asked again only after recheck or
// when forget is called (the rule changed).
type front struct {
	windows ports.Windows
	own     int32

	// known is true when pid's answer, game, is kept since checked.
	known   bool
	pid     int32
	game    bool
	checked time.Time
}

// forget drops the kept answer.
func (f *front) forget() {
	f.known = false
}

// inFront is true while msct or the game is the frontmost application.
// Anything that cannot be found out is false: the keys are then left to
// the application in front.
func (f *front) inFront(ctx context.Context, now time.Time, match valobj.WindowMatch) bool {
	app, err := f.windows.Frontmost(ctx)
	if err != nil || app == nil {
		f.known = false

		return false
	}

	if f.own != 0 && app.PID == f.own {
		return true
	}

	if f.known && app.PID == f.pid && now.Sub(f.checked) < recheck {
		return f.game
	}

	game, err := f.windows.Find(ctx, match)

	var none *valobj.ErrNoWindow

	switch {
	case errors.As(err, &none):
		f.known, f.pid, f.game, f.checked = true, app.PID, false, now
	case err != nil:
		// Not known: asked again at the next look.
		f.known = false

		return false
	default:
		f.known, f.pid, f.game, f.checked = true, app.PID, game != nil && game.PID == app.PID, now
	}

	return f.game
}

// keys is what is registered and what is wanted, kept in step with the
// system through a registrar. Every change unregisters everything and
// registers anew: a key list is short.
type keys struct {
	reg    Registrar
	logger *slog.Logger

	// active is the action of each registered id, on is true while the
	// wanted keys are registered, wanted the keys asked for, and failed
	// the actions whose key could not be registered the last time. retry
	// is true when the main thread did not answer in time, so that what
	// is registered is not known: the next apply does it all again.
	active map[uint32]entity.HotkeyAction
	on     bool
	wanted []binding
	failed []string
	retry  bool
}

func newKeys(reg Registrar, logger *slog.Logger) *keys {
	return &keys{reg: reg, logger: logger, active: map[uint32]entity.HotkeyAction{}}
}

// want sets the keys asked for. It is true when they differ from the ones
// asked for before.
func (k *keys) want(list []binding) bool {
	if slices.Equal(list, k.wanted) {
		return false
	}

	k.wanted = list

	return true
}

// apply registers the wanted keys when on is true and none when it is
// false. It does nothing when that is already so, unless changed (the
// wanted keys are new). It is true when something was done.
func (k *keys) apply(on, changed bool) bool {
	if on == k.on && !changed && !k.retry {
		return false
	}

	k.retry = false
	k.clear()
	k.on = on

	if !on {
		return true
	}

	failed := []string{}

	for i := range k.wanted {
		id := uint32(i + 1)

		err := k.reg.Register(id, k.wanted[i].key)

		var late *valobj.ErrTimeout

		switch {
		case err == nil:
		case errors.As(err, &late):
			// The main thread was busy (the overlay starting): the key
			// may yet be registered, so it is kept as if it were, to be
			// let go and asked for again at the next look.
			k.retry = true
		default:
			failed = append(failed, string(k.wanted[i].action))

			continue
		}

		k.active[id] = k.wanted[i].action
	}

	k.failed = failed

	return true
}

// clear unregisters every registered key.
func (k *keys) clear() {
	for id := range k.active {
		// A key the system no longer has is gone all the same. One the
		// main thread was too busy to let go is let go when it gets to
		// it: its calls are made in order. Either way it is no longer
		// counted as registered; the log has why.
		if err := k.reg.Unregister(id); err != nil {
			k.logger.Warn("could not unregister a hotkey", slog.String("action", string(k.active[id])), slog.String("err", err.Error()))
		}

		delete(k.active, id)
	}
}

// action is what the key registered under id does, false for an id that is
// not registered (a press that came in just after it was let go).
func (k *keys) action(id uint32) (entity.HotkeyAction, bool) {
	action, ok := k.active[id]

	return action, ok
}

// status is what is registered, for ports.API.
func (k *keys) status() valobj.HotkeyStatus {
	return valobj.HotkeyStatus{Supported: true, Active: len(k.active) != 0, Failed: slices.Clone(k.failed)}
}
