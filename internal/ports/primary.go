// Package ports holds every interface that crosses the hexagon's edge:
// primary.go the driving side (what the overlay, the hotkeys and the engine
// call), secondary.go the driven side (what the domain calls out to), and
// core.go the domain objects themselves, so an adapter or a test can stand in
// for any of them.
//
// They began as the first cut of docs/plan.md and have changed since: what
// is here holds. An interface may change freely until it has a second
// implementation.
package ports

import (
	"context"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// API is everything the overlay and the hotkeys may do. adapters/api
// implements it; internal/overlay and adapters/carbon call it, from any
// goroutine. No call waits for a look.
type API interface {
	// Writes. Each becomes a valobj.Command in the engine's Mailbox and
	// takes effect before the next look; a nil error means it was queued.
	Start(ctx context.Context) error
	Pause(ctx context.Context) error
	Reset(ctx context.Context) error
	// SaveLog writes the log's stretch going on now, even a short one,
	// then clears the session as Reset does when it was saved. What came of
	// it is the published Snapshot's Journal.Note.
	SaveLog(ctx context.Context) error
	// SetNoReset switches "No Reset": the numbers carry on across maps.
	SetNoReset(ctx context.Context, on bool) error
	// SetLogRun switches "Log this run".
	SetLogRun(ctx context.Context, on bool) error
	// SetLevel types in the character's level, for a bar that shows only
	// the percentage.
	SetLevel(ctx context.Context, level int) error
	// SelectArea makes the screen read the EXP bar inside area, in frame
	// pixels, and remembers the area for the next launch. An empty area
	// goes back to searching.
	SelectArea(ctx context.Context, area valobj.Rect) error
	// PickWindow takes window, one of Windows, for the game, and remembers
	// its application for the next launch. The zero Window goes back to
	// finding the game by the usual rule.
	PickWindow(ctx context.Context, window entity.Window) error
	// RenameMap renames the map of log entry id.
	RenameMap(ctx context.Context, id int64, name string) error
	SetNote(ctx context.Context, id int64, note string) error
	DeleteEntry(ctx context.Context, id int64) error

	// Reads of what the engine last published on the Board. Both return
	// nil and no error before the first look.
	Snapshot(ctx context.Context) (*valobj.Snapshot, error)
	LastCapture(ctx context.Context) (*valobj.CaptureView, error)

	// Entries reads the log through Logbook.
	Entries(ctx context.Context) ([]entity.Entry, error)

	// Settings and SaveSettings go through the Settings domain.
	// SaveSettings also tells the engine to apply what it owns of them
	// (the pause-after seconds, No Reset, whether quick-slot items and
	// throwing stars are counted and the items' prices, the game window,
	// the selected area).
	Settings(ctx context.Context) (*entity.Settings, error)
	SaveSettings(ctx context.Context, s *entity.Settings) error
	// PotionItems is the items whose uses are counted (every potion, food
	// and other item except throwing stars), whose price the player may
	// set, in the potion table's order, each with its shipped price
	// (zero: the table's prices are not shipped). A price the player sets
	// is stored in Settings.PotionPrices.
	PotionItems(ctx context.Context) ([]entity.PotionItem, error)

	// SettingsVersion counts the changes to the stored settings made
	// through the API since it started (SaveSettings, SelectArea,
	// PickWindow, SetNoReset). A caller that keeps a copy of the settings
	// (the overlay, the hotkeys) reads them again when the count moves, so
	// that what one of them stores reaches the other.
	SettingsVersion(ctx context.Context) (uint64, error)

	// Hotkeys is what the hotkeys are doing: the hotkey adapter's last
	// ReportHotkeys, with Held as the overlay last set it. Before the first
	// report Supported is false.
	Hotkeys(ctx context.Context) (*valobj.HotkeyStatus, error)
	// ReportHotkeys is the hotkey adapter telling what it registered; its
	// Held is not taken (that is HoldHotkeys').
	ReportHotkeys(ctx context.Context, status valobj.HotkeyStatus) error
	// HoldHotkeys holds the hotkeys off (true) while one of the overlay's
	// text fields has the keyboard or a new key is being chosen, and lets
	// them go again (false). The hotkey adapter unregisters them while they
	// are held.
	HoldHotkeys(ctx context.Context, hold bool) error

	// Windows, Dock, CopyEntry and OpenDataFolder go through Desktop.
	// Windows lists what could be picked as the game. Dock is where the
	// overlay docks on the game's window, from the window's live bounds
	// and the Board's Snapshot.Game, with no settings read: it is cheap
	// enough to be asked several times a second, from any goroutine. Its
	// Layer is the window layer the overlay must sit above; with no game
	// its Found is false. CopyEntry puts log entry id on the clipboard as
	// one line of text, or returns *valobj.ErrNoEntry. CopyEntry and
	// OpenDataFolder reach AppKit, so the overlay calls them on the main
	// thread.
	Windows(ctx context.Context) ([]entity.Window, error)
	Dock(ctx context.Context) (*valobj.Dock, error)
	CopyEntry(ctx context.Context, id int64) error
	OpenDataFolder(ctx context.Context) error
}

// Watcher drives the core. adapters/watcher implements it over Watch, and
// only internal/engine calls it, always from the one engine goroutine. now is
// the engine clock's time for the call.
type Watcher interface {
	ProcessLook(ctx context.Context, now time.Time) error
	ProcessCommand(ctx context.Context, cmd valobj.Command, now time.Time) error
	// ProcessStop flushes the open log stretch before shutdown.
	ProcessStop(ctx context.Context, now time.Time) error
}

// Mailbox takes commands for the engine goroutine. internal/engine implements
// it and adapters/api uses it. Submit is safe from any goroutine and returns
// once the command is queued.
type Mailbox interface {
	Submit(ctx context.Context, cmd valobj.Command) error
}
