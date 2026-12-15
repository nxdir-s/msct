// Package api is the inbound adapter behind ports.API, called by
// internal/overlay and, from Phase 9, adapters/carbon. Writes (Start, Pause,
// Reset, SaveLog, SetNoReset, SetLogRun, SetLevel, SelectArea, PickWindow, RenameMap,
// SetNote, DeleteEntry) become valobj.Command values submitted to
// ports.Mailbox. Reads come from ports.Board (Snapshot, LastCapture),
// ports.Logbook (Entries), ports.Settings (Settings, SaveSettings) and
// ports.Desktop (Windows, Dock, CopyEntry, OpenDataFolder); the potion
// table's counted items (PotionItems) from the table it was given.
//
// The adapter holds two small pieces of state, both safe from any
// goroutine: how often the settings were stored through it
// (SettingsVersion), and the hotkeys' status, which the hotkey adapter
// reports and the overlay reads and holds (Hotkeys, ReportHotkeys,
// HoldHotkeys). It is where the overlay and the hotkeys meet, as they never
// call each other.
//
// Four writes also store something, so that it
// is there at the next launch, before they tell the engine: SaveSettings
// (everything), SelectArea (the area), PickWindow (the application whose
// window was picked) and SetNoReset (the switch). They go through the stateless Settings domain on the
// caller's goroutine, which is the overlay's; the engine never writes
// settings, so nothing it does can be overwritten by a stale copy.
//
// A call whose dependency was not wired answers *valobj.ErrNilDomain.
package api

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// The names *valobj.ErrNilDomain gives a dependency that is not wired.
const (
	domainMailbox  string = "mailbox"
	domainBoard    string = "board"
	domainLogbook  string = "logbook"
	domainSettings string = "settings"
	domainDesktop  string = "desktop"
	domainPotions  string = "potion table"
)

// Adapter is the ports.API over the mailbox, the board and the three
// stateless domains.
type Adapter struct {
	logger *slog.Logger

	mailbox  ports.Mailbox
	board    ports.Board
	logbook  ports.Logbook
	settings ports.Settings
	desktop  ports.Desktop
	// potions is the potion table, whose counted items PotionItems lists;
	// nil when not wired.
	potions *entity.PotionTable

	// version counts the settings stored through the adapter.
	version atomic.Uint64

	// hotkeys is the hotkey adapter's last report and held the overlay's
	// hold, both under mu.
	mu      sync.Mutex
	hotkeys valobj.HotkeyStatus
	held    bool
}

// Option sets one optional part of an Adapter.
type Option func(a *Adapter)

// WithMailbox gives the adapter the engine's mailbox, which takes every
// write.
func WithMailbox(mailbox ports.Mailbox) Option {
	return func(a *Adapter) {
		a.mailbox = mailbox
	}
}

// WithBoard gives the adapter the board Snapshot and LastCapture read.
func WithBoard(board ports.Board) Option {
	return func(a *Adapter) {
		a.board = board
	}
}

// WithLogbook gives the adapter the log's reads.
func WithLogbook(logbook ports.Logbook) Option {
	return func(a *Adapter) {
		a.logbook = logbook
	}
}

// WithSettings gives the adapter the stored settings.
func WithSettings(settings ports.Settings) Option {
	return func(a *Adapter) {
		a.settings = settings
	}
}

// WithDesktop gives the adapter the window list, the clipboard and the data
// folder.
func WithDesktop(desktop ports.Desktop) Option {
	return func(a *Adapter) {
		a.desktop = desktop
	}
}

// WithPotionTable gives the adapter the potion table, whose potions and
// foods the price editor lists.
func WithPotionTable(table *entity.PotionTable) Option {
	return func(a *Adapter) {
		a.potions = table
	}
}

// NewAdapter returns the adapter. Every dependency is an option; a call
// that needs one that was not given answers *valobj.ErrNilDomain.
func NewAdapter(logger *slog.Logger, opts ...Option) *Adapter {
	a := &Adapter{logger: logger}

	for i := range opts {
		opts[i](a)
	}

	return a
}

// submit queues one command for the engine.
func (a *Adapter) submit(ctx context.Context, cmd valobj.Command) error {
	if a.mailbox == nil {
		return &valobj.ErrNilDomain{Domain: domainMailbox}
	}

	a.logger.DebugContext(ctx, "command submitted", slog.String("kind", cmd.Kind.String()))

	return a.mailbox.Submit(ctx, cmd)
}

// Start starts or resumes counting.
func (a *Adapter) Start(ctx context.Context) error {
	return a.submit(ctx, valobj.Command{Kind: valobj.CommandStart})
}

// Pause stops counting until the next Start.
func (a *Adapter) Pause(ctx context.Context) error {
	return a.submit(ctx, valobj.Command{Kind: valobj.CommandPause})
}

// Reset clears the session's numbers.
func (a *Adapter) Reset(ctx context.Context) error {
	return a.submit(ctx, valobj.Command{Kind: valobj.CommandReset})
}

// SaveLog asks the engine to write the log's stretch going on now and, when
// it was saved, to clear the session. What came of it is published on the
// Board (Snapshot.Journal.Note).
func (a *Adapter) SaveLog(ctx context.Context) error {
	return a.submit(ctx, valobj.Command{Kind: valobj.CommandSaveLog})
}

// SetNoReset switches "No Reset". With the settings wired it is remembered
// for the next launch first; the engine is told either way.
func (a *Adapter) SetNoReset(ctx context.Context, on bool) error {
	if a.settings != nil {
		stored, err := a.settings.Load(ctx)
		if err != nil {
			return err
		}

		stored.NoReset = on

		if err := a.settings.Save(ctx, stored); err != nil {
			return err
		}

		a.version.Add(1)
	}

	return a.submit(ctx, valobj.Command{Kind: valobj.CommandSetNoReset, On: on})
}

// SetLogRun switches "Log this run".
func (a *Adapter) SetLogRun(ctx context.Context, on bool) error {
	return a.submit(ctx, valobj.Command{Kind: valobj.CommandSetLogRun, On: on})
}

// SetLevel types in the character's level.
func (a *Adapter) SetLevel(ctx context.Context, level int) error {
	return a.submit(ctx, valobj.Command{Kind: valobj.CommandSetLevel, Level: level})
}

// SelectArea remembers area as the place the EXP bar is read from, then
// tells the engine. An empty area forgets it and goes back to searching.
func (a *Adapter) SelectArea(ctx context.Context, area valobj.Rect) error {
	if a.settings == nil {
		return &valobj.ErrNilDomain{Domain: domainSettings}
	}

	if a.mailbox == nil {
		return &valobj.ErrNilDomain{Domain: domainMailbox}
	}

	if area.Empty() {
		area = valobj.Rect{}
	}

	stored, err := a.settings.Load(ctx)
	if err != nil {
		return err
	}

	stored.AreaX, stored.AreaY, stored.AreaW, stored.AreaH = area.X, area.Y, area.W, area.H

	if err := a.settings.Save(ctx, stored); err != nil {
		return err
	}

	a.version.Add(1)

	return a.submit(ctx, valobj.Command{Kind: valobj.CommandSelectArea, Area: area})
}

// PickWindow remembers window's application as the game's, then tells the
// engine to take that window. The zero Window forgets the application and
// goes back to the usual rule.
//
// The engine gets the window's number and the application: while that
// window lives it is the game, and when it is gone (the game was restarted)
// the application's largest window is.
func (a *Adapter) PickWindow(ctx context.Context, window entity.Window) error {
	if a.settings == nil {
		return &valobj.ErrNilDomain{Domain: domainSettings}
	}

	if a.mailbox == nil {
		return &valobj.ErrNilDomain{Domain: domainMailbox}
	}

	stored, err := a.settings.Load(ctx)
	if err != nil {
		return err
	}

	stored.GameOwner = window.Owner

	if err := a.settings.Save(ctx, stored); err != nil {
		return err
	}

	a.version.Add(1)

	// ApplySettings puts the application's rule in force (or the usual
	// one); the pick that follows narrows it to the one window.
	if err := a.submit(ctx, valobj.Command{Kind: valobj.CommandApplySettings}); err != nil {
		return err
	}

	if window.ID == 0 {
		return nil
	}

	return a.submit(ctx, valobj.Command{Kind: valobj.CommandPickWindow, Match: valobj.WindowMatch{ID: window.ID}})
}

// RenameMap renames the map of log entry id.
func (a *Adapter) RenameMap(ctx context.Context, id int64, name string) error {
	return a.submit(ctx, valobj.Command{Kind: valobj.CommandRenameMap, EntryID: id, Text: name})
}

// SetNote sets the note of log entry id.
func (a *Adapter) SetNote(ctx context.Context, id int64, note string) error {
	return a.submit(ctx, valobj.Command{Kind: valobj.CommandSetNote, EntryID: id, Text: note})
}

// DeleteEntry deletes log entry id.
func (a *Adapter) DeleteEntry(ctx context.Context, id int64) error {
	return a.submit(ctx, valobj.Command{Kind: valobj.CommandDeleteEntry, EntryID: id})
}

// Snapshot is the session as the engine last published it, nil before the
// first look.
func (a *Adapter) Snapshot(context.Context) (*valobj.Snapshot, error) {
	if a.board == nil {
		return nil, &valobj.ErrNilDomain{Domain: domainBoard}
	}

	return a.board.Snapshot(), nil
}

// LastCapture is the picture of the last look that had one, nil before it.
func (a *Adapter) LastCapture(context.Context) (*valobj.CaptureView, error) {
	if a.board == nil {
		return nil, &valobj.ErrNilDomain{Domain: domainBoard}
	}

	return a.board.Capture(), nil
}

// Entries reads the log.
func (a *Adapter) Entries(ctx context.Context) ([]entity.Entry, error) {
	if a.logbook == nil {
		return nil, &valobj.ErrNilDomain{Domain: domainLogbook}
	}

	return a.logbook.Entries(ctx)
}

// Settings loads the stored settings.
func (a *Adapter) Settings(ctx context.Context) (*entity.Settings, error) {
	if a.settings == nil {
		return nil, &valobj.ErrNilDomain{Domain: domainSettings}
	}

	return a.settings.Load(ctx)
}

// SaveSettings stores s and tells the engine to apply what it owns of it.
// With no mailbox wired the settings are still stored, and the answer is
// *valobj.ErrNilDomain.
func (a *Adapter) SaveSettings(ctx context.Context, s *entity.Settings) error {
	if a.settings == nil {
		return &valobj.ErrNilDomain{Domain: domainSettings}
	}

	if err := a.settings.Save(ctx, s); err != nil {
		return err
	}

	a.version.Add(1)

	return a.submit(ctx, valobj.Command{Kind: valobj.CommandApplySettings})
}

// SettingsVersion counts the settings stored through the adapter since it
// was made.
func (a *Adapter) SettingsVersion(context.Context) (uint64, error) {
	return a.version.Load(), nil
}

// Hotkeys is the hotkey adapter's last report with the overlay's hold.
// The answer is a copy of its own.
func (a *Adapter) Hotkeys(context.Context) (*valobj.HotkeyStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	out := a.hotkeys
	out.Failed = slices.Clone(a.hotkeys.Failed)
	out.Held = a.held

	return &out, nil
}

// ReportHotkeys keeps what the hotkey adapter registered. Its Held is not
// taken: the hold is the overlay's.
func (a *Adapter) ReportHotkeys(_ context.Context, status valobj.HotkeyStatus) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.hotkeys = status
	a.hotkeys.Failed = slices.Clone(status.Failed)
	a.hotkeys.Held = false

	return nil
}

// HoldHotkeys holds the hotkeys off, or lets them go.
func (a *Adapter) HoldHotkeys(_ context.Context, hold bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.held = hold

	return nil
}

// PotionItems is the potion table's items whose uses are counted (every
// potion, food and other item except throwing stars), in its order.
func (a *Adapter) PotionItems(context.Context) ([]entity.PotionItem, error) {
	if a.potions == nil {
		return nil, &valobj.ErrNilDomain{Domain: domainPotions}
	}

	return a.potions.Counted(), nil
}

// Windows lists the windows that could be picked as the game.
func (a *Adapter) Windows(ctx context.Context) ([]entity.Window, error) {
	if a.desktop == nil {
		return nil, &valobj.ErrNilDomain{Domain: domainDesktop}
	}

	return a.desktop.Windows(ctx)
}

// Dock is where the overlay docks on the game's window: Desktop.Dock over
// the Board's last Snapshot.Game. No setting is read, so it is cheap enough
// to be asked several times a second. Before the first look, and while no
// window is the game, its Found is false.
func (a *Adapter) Dock(ctx context.Context) (*valobj.Dock, error) {
	if a.board == nil {
		return nil, &valobj.ErrNilDomain{Domain: domainBoard}
	}

	if a.desktop == nil {
		return nil, &valobj.ErrNilDomain{Domain: domainDesktop}
	}

	game := valobj.GameGeometry{}
	if snap := a.board.Snapshot(); snap != nil {
		game = snap.Game
	}

	return a.desktop.Dock(ctx, game)
}

// CopyEntry puts log entry id on the clipboard as one line of text.
func (a *Adapter) CopyEntry(ctx context.Context, id int64) error {
	if a.logbook == nil {
		return &valobj.ErrNilDomain{Domain: domainLogbook}
	}

	if a.desktop == nil {
		return &valobj.ErrNilDomain{Domain: domainDesktop}
	}

	line, err := a.logbook.Line(ctx, id)
	if err != nil {
		return err
	}

	return a.desktop.Copy(ctx, line)
}

// OpenDataFolder shows msct's data folder in the file manager.
func (a *Adapter) OpenDataFolder(ctx context.Context) error {
	if a.desktop == nil {
		return &valobj.ErrNilDomain{Domain: domainDesktop}
	}

	return a.desktop.OpenDataFolder(ctx)
}
