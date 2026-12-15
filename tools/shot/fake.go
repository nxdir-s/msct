package main

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// fakeAPI is the ports.API the pictures are taken against: it hands out
// what the script put in it and keeps what the overlay stores, so that the
// overlay behaves as it does over the real one: a switch shows in the next
// Snapshot, and a note, a rename or a delete changes the log's lines and
// the Journal's version with them. Nothing is read from the game and
// nothing is written to disk.
type fakeAPI struct {
	snap     *valobj.Snapshot
	capture  *valobj.CaptureView
	settings entity.Settings
	windows  []entity.Window

	// entries is the log, newest first, and entriesErr what reading it
	// answers instead.
	entries    []entity.Entry
	entriesErr error

	// items are the items whose price can be set: the shipped table's
	// counted ones.
	items []entity.PotionItem

	// version counts the stores of the settings, and hotkeys is what the
	// hotkeys are doing: on, as they are while the game is in front.
	version uint64
	hotkeys valobj.HotkeyStatus

	// dock is the made-up game the overlay docks on. It is the one field
	// the overlay reads from another goroutine (its dock poller).
	dock atomic.Pointer[valobj.Dock]
}

func newFakeAPI(items []entity.PotionItem) *fakeAPI {
	f := &fakeAPI{settings: entity.DefaultSettings(), snap: tracking(), items: items,
		hotkeys: valobj.HotkeyStatus{Supported: true, Active: true}}
	f.setDock(gameDock(1366, 768, 1))

	return f
}

// setDock puts the made-up game somewhere else.
func (f *fakeAPI) setDock(dock valobj.Dock) {
	f.dock.Store(&dock)
}

// change stores a change to the settings, as a hotkey or another part of
// msct would: the overlay reads it at its next tick.
func (f *fakeAPI) change(edit func(s *entity.Settings)) {
	edit(&f.settings)
	f.version++
}

func (f *fakeAPI) Start(context.Context) error            { return nil }
func (f *fakeAPI) Pause(context.Context) error            { return nil }
func (f *fakeAPI) Reset(context.Context) error            { return nil }
func (f *fakeAPI) SaveLog(context.Context) error          { return nil }
func (f *fakeAPI) SetLevel(context.Context, int) error    { return nil }
func (f *fakeAPI) CopyEntry(context.Context, int64) error { return nil }
func (f *fakeAPI) OpenDataFolder(context.Context) error   { return nil }

func (f *fakeAPI) PotionItems(context.Context) ([]entity.PotionItem, error) {
	return append([]entity.PotionItem(nil), f.items...), nil
}

// publish hands out a changed copy of the Snapshot, as the engine does
// after a command.
func (f *fakeAPI) publish(change func(snap *valobj.Snapshot)) {
	snap := valobj.Snapshot{}
	if f.snap != nil {
		snap = *f.snap
	}

	change(&snap)
	f.snap = &snap
}

// wrote says the log's lines changed.
func (f *fakeAPI) wrote() {
	f.publish(func(snap *valobj.Snapshot) { snap.Journal.Version++ })
}

func (f *fakeAPI) SetNoReset(_ context.Context, on bool) error {
	f.publish(func(snap *valobj.Snapshot) { snap.NoReset = on })

	return nil
}

func (f *fakeAPI) SetLogRun(_ context.Context, on bool) error {
	f.publish(func(snap *valobj.Snapshot) {
		snap.LogRun = on

		snap.LogStatus = "Waiting for EXP gain..."
		if !on {
			snap.LogStatus = "Not logging this run."
		}
	})

	return nil
}

// RenameMap renames every line of the map of entry id, as the Journal
// does.
func (f *fakeAPI) RenameMap(_ context.Context, id int64, name string) error {
	old := ""

	for i := range f.entries {
		if f.entries[i].ID == id {
			old = f.entries[i].Map
		}
	}

	for i := range f.entries {
		if len(old) != 0 && f.entries[i].Map == old {
			f.entries[i].Map = name
		}
	}

	f.wrote()

	return nil
}

func (f *fakeAPI) SetNote(_ context.Context, id int64, note string) error {
	for i := range f.entries {
		if f.entries[i].ID == id {
			f.entries[i].Note = note
		}
	}

	f.wrote()

	return nil
}

func (f *fakeAPI) DeleteEntry(_ context.Context, id int64) error {
	kept := make([]entity.Entry, 0, len(f.entries))

	for i := range f.entries {
		if f.entries[i].ID != id {
			kept = append(kept, f.entries[i])
		}
	}

	f.entries = kept
	f.wrote()

	return nil
}

func (f *fakeAPI) SelectArea(_ context.Context, area valobj.Rect) error {
	f.settings.AreaX, f.settings.AreaY, f.settings.AreaW, f.settings.AreaH = area.X, area.Y, area.W, area.H

	return nil
}

func (f *fakeAPI) PickWindow(_ context.Context, window entity.Window) error {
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
	if f.entriesErr != nil {
		return nil, f.entriesErr
	}

	return append([]entity.Entry(nil), f.entries...), nil
}

func (f *fakeAPI) Settings(context.Context) (*entity.Settings, error) {
	out := f.settings

	return &out, nil
}

func (f *fakeAPI) SaveSettings(_ context.Context, s *entity.Settings) error {
	f.settings = *s
	f.version++

	return nil
}

func (f *fakeAPI) SettingsVersion(context.Context) (uint64, error) {
	return f.version, nil
}

func (f *fakeAPI) Hotkeys(context.Context) (*valobj.HotkeyStatus, error) {
	out := f.hotkeys
	out.Failed = append([]string(nil), f.hotkeys.Failed...)

	return &out, nil
}

func (f *fakeAPI) ReportHotkeys(_ context.Context, status valobj.HotkeyStatus) error {
	f.hotkeys = status

	return nil
}

func (f *fakeAPI) HoldHotkeys(_ context.Context, hold bool) error {
	f.hotkeys.Held = hold

	return nil
}

func (f *fakeAPI) Windows(context.Context) ([]entity.Window, error) {
	return f.windows, nil
}

// Dock is the made-up game, as domain.Desktop would measure it.
func (f *fakeAPI) Dock(context.Context) (*valobj.Dock, error) {
	out := *f.dock.Load()

	return &out, nil
}

// clientAt is where the made-up game's picture starts on the main display,
// in points.
func clientAt() valobj.PointF {
	return valobj.PointF{X: 40, Y: 60}
}

// gameDock is a game whose picture is w x h points, its interface drawn at
// scale points a design pixel, measured as domain.Desktop measures it
// (DefaultRules: the interface's right edge 400 design pixels right of the
// picture's middle, its top 172.6 up from the bottom, a strip under 80
// points lifted). A 1366 x 768 game at 1 has the board's 283-point strip.
func gameDock(w, h, scale float64) valobj.Dock {
	at := clientAt()
	client := valobj.RectF{X: at.X, Y: at.Y, W: w, H: h}
	anchor := valobj.PointF{X: client.X + client.W, Y: client.Y + client.H}
	strip := max(0, w/2-400*scale)

	return valobj.Dock{
		Found:    true,
		OnScreen: true,
		Layer:    0,
		Window:   valobj.RectF{X: client.X, Y: client.Y - 28, W: w, H: h + 28},
		Client:   client,
		Scale:    scale,
		Anchor:   anchor,
		Strip:    strip,
		Lift:     valobj.PointF{X: anchor.X, Y: anchor.Y - 172.6*scale},
		Lifted:   strip < 80,
	}
}

// stripDock is a 768-point game whose strip is strip points wide.
func stripDock(strip float64) valobj.Dock {
	return gameDock(2*(strip+400), 768, 1)
}

// todayEntries is someEntries with its first seven lines written today,
// for the card's drawer: five maps, a party row and a long name among them.
func todayEntries() []entity.Entry {
	entries := someEntries()
	today := time.Now().Format("2006-01-02")

	for i := range 7 {
		entries[i].Date = today
	}

	return entries
}

// tracking is a session in full swing.
func tracking() *valobj.Snapshot {
	return &valobj.Snapshot{
		State: valobj.StateTracking, Status: "Tracking · Lv 27", Detail: "Tracking your EXP.",
		Started: true, Elapsed: 25*time.Minute + 7*time.Second,
		Level: 27, Exp: 38849, Percent: 61.02, ExpRead: true, ExpNeed: 63665,
		ExpGained: 6429, ExpPerHour: 15429, ExpPerHourKnown: true, ExpPerHourRecent: 17321, ExpPerHourRecentKnown: true,
		ToLevel: 86 * time.Minute, LogRun: true,
	}
}

// hunting is the session with its map and its class read, mesos coming
// in, and the log timing a stretch. The map names here and in the log are
// made up.
func hunting() *valobj.Snapshot {
	snap := earning()
	snap.Map, snap.Job, snap.LogRun = "Mushroom Meadow II", "Bandit", true
	snap.LogWhere, snap.LogStatus = "Mushroom Meadow II · Lv 27 · Bandit · Solo", "Next log in 4:12 of non-stop EXP gain"
	snap.Journal = valobj.LogState{Open: true, Left: 252 * time.Second, Version: 1}

	return snap
}

// savedToLog is the session just after a "Save to log": reset, ready to
// start again, the log saying what came of it.
func savedToLog() *valobj.Snapshot {
	snap := hunting()
	snap.State, snap.Status, snap.Detail = valobj.StateReady, "Ready", "Press Start to begin."
	snap.Started, snap.Elapsed, snap.ExpGained, snap.ExpPerHourKnown, snap.ExpPerHourRecentKnown = false, 0, 0, false, false
	snap.LogStatus = "Press Start to log EXP/hr here."
	snap.Journal = valobj.LogState{Version: 2, JustLogged: true, Note: "Saved to the log. Press Start to track again."}

	return snap
}

// saveRefused is the session tracking on after a "Save to log" that had
// too little to save.
func saveRefused() *valobj.Snapshot {
	snap := hunting()
	snap.Journal.Note = "Less than a minute of EXP gain: too short to save."

	return snap
}

// longMap is the session on a map whose name is longer than any line of
// the card.
func longMap() *valobj.Snapshot {
	snap := hunting()
	snap.Map = "The Road Beyond The Far Side Of The Forgotten Forest Of Evening Mist III"
	snap.LogWhere = snap.Map + " · Lv 27 · Bandit · Solo"

	return snap
}

// inTown is the session standing in a town, where nothing is logged.
func inTown() *valobj.Snapshot {
	snap := hunting()
	snap.Map, snap.Town = "Windy Ridge Village", true
	snap.State, snap.Status = valobj.StatePaused, "Paused · in town"
	snap.Detail = "Paused: you're in a town. Tracking carries on at your next EXP gain."
	snap.LogWhere, snap.LogStatus = "Windy Ridge Village · Lv 27 · Bandit · Solo", "Paused. Logging carries on at your next EXP gain."
	snap.Journal.Open = false

	return snap
}

// inTownLong is a town with a long name, which the Wide shape has to cut.
func inTownLong() *valobj.Snapshot {
	snap := inTown()
	snap.Map = "The Village At The Foot Of Windy Ridge Where The Old Road Ends"

	return snap
}

// roaming is the session with No Reset on across two maps, this run not
// logged, and the minimap out of sight.
func roaming() *valobj.Snapshot {
	snap := hunting()
	snap.Map, snap.MapHidden, snap.NoReset, snap.LogRun = "Mushroom Meadow II/Windy Ridge", true, true, false
	snap.Status = "Tracking · No Reset"
	snap.Detail = "Tracking your EXP. Not logging this run. The map's name is out of sight."
	snap.LogWhere, snap.LogStatus = "Mushroom Meadow II/Windy Ridge · Lv 27 · Bandit · Solo", "Not logging this run."
	snap.Journal.Open = false

	return snap
}

// unwritten is the session whose log could not be written.
func unwritten() *valobj.Snapshot {
	snap := hunting()
	snap.LogStatus = "Next log in 0:41 of non-stop EXP gain"
	snap.Journal.Problem = "The log could not be written (the disk is full). What you gained is kept and written when it works again."

	return snap
}

// someEntries is a made-up log, newest first: a map hunted in parties of
// two, three and four on one day, solo lines, an estimated one, a line
// whose party size and mesos were never read, notes, a long name, and a
// line from last year. The party sizes and the newest solo line had their
// potions counted, with no price set; the newest solo line used pet food
// and a return scroll from the quick slots too. Two party sizes and the
// solo line of Dec 10 counted throwing stars too.
func someEntries() []entity.Entry {
	return []entity.Entry{
		{ID: 21, Date: "2026-12-12", Map: "Mushroom Meadow II", Level: 27, Job: "Bandit", Party: 1, Exp: 6429, Seconds: 1500, Mesos: 18090, MesosSeconds: 1500,
			Potions: map[string]int{"Red Potion": 48, "Blue Potion": 12, "Pet Food": 3, "Return Scroll - Nearest Town": 1}, PotionSeconds: 1500},
		{ID: 20, Date: "2026-12-11", Map: "Windy Ridge", Level: 26, Job: "Bandit", Party: 4, Exp: 21400, Seconds: 2100, Mesos: 9100, MesosSeconds: 2100,
			Potions: map[string]int{"Orange Potion": 64, "Blue Potion": 20, "Pizza": 6}, PotionSeconds: 2100, Stars: 1460, StarSeconds: 2100},
		{ID: 19, Date: "2026-12-11", Map: "Windy Ridge", Level: 26, Job: "Bandit", Party: 2, Exp: 5100, Seconds: 900, Mesos: 4800, MesosSeconds: 900,
			Note: "Two of us on the lower floor. The top platform was taken.", Potions: map[string]int{"Orange Potion": 30}, PotionSeconds: 900},
		{ID: 18, Date: "2026-12-11", Map: "Windy Ridge", Level: 26, Job: "Bandit", Party: 3, Exp: 7300, Seconds: 900, Mesos: 3900, MesosSeconds: 900,
			Potions: map[string]int{"Orange Potion": 25, "Blue Potion": 9}, PotionSeconds: 900, Stars: 520, StarSeconds: 900},
		{ID: 17, Date: "2026-12-10", Map: "Old Quarry Road", Level: 25, Job: "Bandit", Party: 1, Exp: 9800, Seconds: 3900, Mesos: 22100, MesosSeconds: 3600,
			Note: "Quiet in the morning.", Stars: 2875, StarSeconds: 3600},
		{ID: 16, Date: "2026-12-09", Map: "Lantern Marsh", Level: 24, Job: "Bandit", Party: 1, Exp: 4100, Seconds: 600, Estimated: true, Mesos: 2600, MesosSeconds: 600},
		{ID: 15, Date: "2026-12-09", Map: "The Road Beyond The Far Side Of The Forgotten Forest Of Evening Mist III", Level: 24, Job: "Bandit", Party: 1,
			Exp: 3050, Seconds: 300, Mesos: 1200, MesosSeconds: 300},
		{ID: 14, Date: "2026-12-08", Map: "Sunken Orchard", Level: 23, Job: "Rogue", Party: 0, Exp: 2800, Seconds: 600},
		{ID: 13, Date: "2026-12-07", Map: "Clockwork Cellar III", Level: 22, Job: "Rogue", Party: 6, Exp: 15250, Seconds: 1800, Mesos: 5400, MesosSeconds: 1800},
		{ID: 12, Date: "2026-12-06", Map: "Harbor Steps", Level: 21, Job: "Rogue", Party: 1, Exp: 5200, Seconds: 1200, Mesos: 7300, MesosSeconds: 1200},
		{ID: 11, Date: "2026-12-05", Map: "Sunken Orchard", Level: 20, Job: "Rogue", Party: 1, Exp: 3900, Seconds: 900, Mesos: 4100, MesosSeconds: 900},
		{ID: 10, Date: "2026-12-04", Map: "Harbor Steps", Level: 19, Job: "Rogue", Party: 1, Exp: 2950, Seconds: 600, Mesos: 2050, MesosSeconds: 600,
			Note: "Came back after the patch: fewer people."},
		{ID: 9, Date: "2026-12-03", Map: "Pebble Shore", Level: 17, Job: "Rogue", Party: 1, Exp: 2100, Seconds: 600, Mesos: 1500, MesosSeconds: 600},
		{ID: 8, Date: "2026-12-02", Map: "Pebble Shore", Level: 15, Job: "Rogue", Party: 1, Exp: 1650, Seconds: 300, Mesos: 900, MesosSeconds: 300},
		{ID: 7, Date: "2025-12-31", Map: "Snail Garden", Level: 0, Job: "", Party: 1, Exp: 420, Seconds: 300, Mesos: 310, MesosSeconds: 300},
	}
}

// potionEntries is someEntries with potions counted on some lines: priced
// ones (a Net less their cost), one with only unpriced potions (a Net of
// its mesos), one whose mesos were never read ("?"), and one where the
// potions cost more than the mesos came to. Each line's counts agree with
// its cost.
func potionEntries() []entity.Entry {
	entries := someEntries()
	entries[0].PotionCost, entries[0].PotionSeconds = 2400, 1500
	entries[0].Potions = map[string]int{"Red Potion": 48}
	entries[1].PotionCost, entries[1].PotionSeconds = 1800, 2100
	entries[1].Potions = map[string]int{"Red Potion": 36}
	entries[2].PotionCost, entries[2].PotionSeconds = 0, 900
	entries[2].Potions = map[string]int{"Pizza": 10}
	entries[3].PotionCost, entries[3].PotionSeconds = 900, 900
	entries[3].Potions = map[string]int{"Red Potion": 18}
	entries[4].PotionCost, entries[4].PotionSeconds = 30000, 3600
	entries[4].Potions = map[string]int{"Blue Potion": 150, "Red Potion": 120}
	entries[7].PotionCost, entries[7].PotionSeconds = 1200, 600
	entries[7].Potions = map[string]int{"Red Potion": 24}

	return entries
}

// potioned is the hunting session with potions counted: two kinds drunk,
// both with a price the player set, so the net mesos are known.
func potioned() *valobj.Snapshot {
	snap := hunting()
	snap.PotionsOn, snap.PotionBarSeen, snap.PotionCostKnown = true, true, true
	snap.Potions = []valobj.PotionUse{{Item: "Blue Potion", Count: 3, Price: 160}, {Item: "Red Potion", Count: 12, Price: 50}}
	snap.PotionCost = 1080
	snap.MesosStarted = true
	snap.Net, snap.NetKnown = 17010, true

	return snap
}

// partyOf4 is that session in a party of four.
func partyOf4() *valobj.Snapshot {
	snap := potioned()
	snap.Party = 4
	snap.LogWhere = "Mushroom Meadow II · Lv 27 · Bandit · 4ppl party"

	return snap
}

// soloUnpriced is the session alone, drinking a potion that has no price:
// the cost says so, and the net is the mesos earned.
func soloUnpriced() *valobj.Snapshot {
	snap := hunting()
	snap.Party, snap.PotionsOn, snap.PotionBarSeen = 1, true, true
	snap.Potions = []valobj.PotionUse{{Item: "Red Potion", Count: 12}}
	snap.PotionNote = "No price for: Red Potion"

	return snap
}

// heldParty is the session with the party list out of sight, the size held
// from a moment ago, and the potion bar out of sight too.
func heldParty() *valobj.Snapshot {
	snap := potioned()
	snap.Party, snap.PartyHeld = 3, true
	snap.PotionBarSeen, snap.PotionNote = false, "Potion bar not seen"
	snap.Detail = "Tracking your EXP. The party list is out of sight; counting the party of 3 seen a moment ago."
	snap.LogWhere = "Mushroom Meadow II · Lv 27 · Bandit · 3ppl party"

	return snap
}

// potionsOff is the session in a party of two with potions not counted:
// the net is the mesos earned.
func potionsOff() *valobj.Snapshot {
	snap := hunting()
	snap.Party = 2
	snap.LogWhere = "Mushroom Meadow II · Lv 27 · Bandit · 2ppl party"

	return snap
}

// losing is the session drinking more than the mesos come to.
func losing() *valobj.Snapshot {
	snap := partyOf4()
	snap.Potions = []valobj.PotionUse{{Item: "Elixir", Count: 9, Price: 3000}, {Item: "Mana Elixir", Count: 40, Price: 620},
		{Item: "Red Potion", Count: 31, Price: 50}, {Item: "White Potion", Count: 14, Price: 320}}
	snap.PotionCost = 58810
	snap.Net = -40_720

	return snap
}

// counted is the session with the mesos box read, and nothing earned long
// enough for a rate. The count has started, so the net is known: nothing
// earned yet.
func counted() *valobj.Snapshot {
	snap := tracking()
	snap.Mesos, snap.MesosKnown, snap.MesosStarted = 318204, true, true
	snap.Net, snap.NetKnown = snap.MesosGained, true

	return snap
}

// earning is the session picking up mesos, its net the mesos earned while
// no priced potion was used.
func earning() *valobj.Snapshot {
	snap := tracking()
	snap.Mesos, snap.MesosKnown, snap.MesosStarted, snap.MesosGained = 284053, true, true, 18090
	snap.Net, snap.NetKnown = snap.MesosGained, true
	snap.MesosPerHour, snap.MesosPerHourKnown = 43217, true
	snap.MesosPerHourRecent, snap.MesosPerHourRecentKnown = 51904, true

	return snap
}

// shopping is the session at an NPC shop: potions bought, loot sold, none
// of it earned.
func shopping() *valobj.Snapshot {
	snap := earning()
	snap.Mesos = 282553
	snap.MesosLeftIn, snap.MesosLeftOut, snap.Window = 3500, 5000, valobj.MoneyShop
	snap.Detail = "Tracking your EXP.\nNPC shop window open.\nLeft out -5,000 mesos (the NPC shop, not earned)."

	return snap
}

// paused is the same session after the player pressed Pause, with the last
// five minutes slower than the rest.
func paused() *valobj.Snapshot {
	snap := tracking()
	snap.State, snap.Status, snap.Started = valobj.StatePaused, "Paused", false
	snap.Detail = "Paused. Press Resume to carry on."
	snap.ExpPerHourRecent = 12100

	return snap
}

// missing is msct with no game window to read.
func missing() *valobj.Snapshot {
	return &valobj.Snapshot{
		State: valobj.StateWaiting, Status: "Looking for the game", GameMissing: true, LogRun: true,
		Detail: "MapleStory window not found. Is the game running?",
	}
}

// levelUp is the look after a level was gained.
func levelUp() *valobj.Snapshot {
	snap := tracking()
	snap.Level, snap.LevelsGained, snap.Exp, snap.Percent, snap.ExpNeed = 28, 1, 312, 0.42, 73951
	snap.Status, snap.Detail = "Tracking · Lv 28", "Level up! You're now Lv 28."
	snap.ExpGained, snap.ToLevel = 31245, 4*time.Hour+15*time.Minute

	return snap
}

// percentOnly is a session on a bar that shows only its percentage, the
// level read from the badge: every EXP figure is an estimate.
func percentOnly() *valobj.Snapshot {
	snap := tracking()
	snap.Level, snap.Exp, snap.Percent, snap.ExpNeed = 58, 1_203_917, 68.42, 1_759_600
	snap.Status = "Tracking · Lv 58"
	snap.Detail = "Tracking your EXP. Estimated from the % (the bar shows no number; your level was read from the badge)."
	snap.PercentOnly, snap.ExpEstimated = true, true
	snap.ExpGained, snap.ExpPerHour, snap.ExpPerHourRecent = 105_576, 252_210, 263_940
	snap.ToLevel = 2*time.Hour + 12*time.Minute

	return snap
}

// levelNeeded is the same bar with a level badge that cannot be read: the
// player is asked to type the level in.
func levelNeeded() *valobj.Snapshot {
	return &valobj.Snapshot{
		State: valobj.StateWaiting, Status: "Tracking", Started: true, Elapsed: 9 * time.Second, LevelNeeded: true,
		LogRun: true,
		Detail: "The EXP bar shows only a percentage, and your level can't be read from the badge. " +
			"Type your level into the Level field below.",
	}
}

// levelTyped is that session once the level was typed in: it counts, with
// the level marked as not read.
func levelTyped() *valobj.Snapshot {
	snap := percentOnly()
	snap.LevelEstimated = true
	snap.Elapsed, snap.ExpGained = 12*time.Second, 0
	snap.ExpPerHourKnown, snap.ExpPerHourRecentKnown, snap.ToLevel = false, false, 0
	snap.Detail = "Using Lv 58 as you typed it. EXP is estimated from the % until the badge can be read."

	return snap
}

// unknown is a session that has started and knows nothing yet: no level,
// no reading, no rate.
func unknown() *valobj.Snapshot {
	return &valobj.Snapshot{
		State: valobj.StateTracking, Status: "Tracking", Started: true, Elapsed: 4 * time.Second, LogRun: true,
		Detail: "Reading the EXP bar. The first numbers take a few seconds.",
	}
}

// alert is msct without the Screen Recording permission.
func alert() *valobj.Snapshot {
	return &valobj.Snapshot{
		State: valobj.StateAlert, Status: "No permission", LogRun: true,
		Detail: "Can't see other windows. Allow msct (or your terminal) in System Settings > Privacy & Security > " +
			"Screen & System Audio Recording, then restart it.",
	}
}

// someWindows is a desktop's worth of windows to pick from.
func someWindows() []entity.Window {
	return []entity.Window{
		{ID: 41, PID: 900, Owner: "MapleStory Worlds", Title: "MapleStory Worlds-Mapleland", Width: 1366, Height: 796, OnScreen: true},
		{ID: 42, PID: 901, Owner: "Safari", Title: "Start Page", Width: 1440, Height: 875, OnScreen: true},
		{ID: 43, PID: 902, Owner: "Terminal", Title: "zsh", Width: 880, Height: 560, OnScreen: true},
		{ID: 44, PID: 903, Owner: "Finder", Title: "Downloads", Width: 920, Height: 436, OnScreen: true},
		{ID: 45, PID: 904, Owner: "Notes", Title: "Notes", Width: 1010, Height: 640, OnScreen: true},
		{ID: 46, PID: 905, Owner: "Calendar", Title: "Calendar", Width: 1180, Height: 720, OnScreen: true},
		{ID: 47, PID: 906, Owner: "Music", Title: "Music", Width: 1100, Height: 700, OnScreen: true},
		{ID: 48, PID: 907, Owner: "Preview", Title: "A picture with a rather long name that will not fit in its row.png", Width: 800, Height: 600},
		{ID: 49, PID: 908, Owner: "System Settings", Title: "Privacy & Security", Width: 715, Height: 780},
	}
}

// block fills a rectangle of a BGRA frame.
func block(f *valobj.Frame, r valobj.Rect, red, green, blue uint8) {
	for y := max(0, r.Y); y < min(f.Height, r.Y+r.H); y++ {
		for x := max(0, r.X); x < min(f.Width, r.X+r.W); x++ {
			at := y*f.Stride + x*4
			f.Pix[at], f.Pix[at+1], f.Pix[at+2], f.Pix[at+3] = blue, green, red, 0xff
		}
	}
}

func canvas(w, h int, red, green, blue uint8) *valobj.Frame {
	f := &valobj.Frame{Pix: make([]uint8, w*h*4), Stride: w * 4, Width: w, Height: h, Scale: 2}
	block(f, valobj.Rect{W: w, H: h}, red, green, blue)

	return f
}

// cropCapture is a made-up crop around an EXP line: blocks where the
// digits would be, with a box for each, as the reader would hand it over.
func cropCapture() *valobj.CaptureView {
	const (
		w, h   = 420, 46
		digitW = 15
		digitH = 22
		top    = 12
	)

	f := canvas(w, h, 0x2a, 0x2c, 0x2f)
	block(f, valobj.Rect{Y: h - 6, W: w, H: 6}, 0x8a, 0xc8, 0x2c)

	view := &valobj.CaptureView{Image: f, Origin: valobj.Rect{X: 1180, Y: 1478, W: w, H: h}, Shrink: 1}

	// "38,849 [61.02%]": five digits, then four between the brackets.
	exp := [5]int{92, 110, 136, 154, 172}
	pct := [4]int{222, 240, 266, 284}

	block(f, valobj.Rect{X: 18, Y: top, W: 58, H: digitH}, 0xf2, 0xf2, 0xf2)

	for i := range exp {
		r := valobj.Rect{X: exp[i], Y: top, W: digitW, H: digitH}
		block(f, valobj.Rect{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}, 0xff, 0xff, 0xff)
		view.Boxes = append(view.Boxes, valobj.ViewBox{Rect: r, Kind: "exp"})
	}

	for i := range pct {
		r := valobj.Rect{X: pct[i], Y: top, W: digitW, H: digitH}
		block(f, valobj.Rect{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}, 0xff, 0xff, 0xff)
		view.Boxes = append(view.Boxes, valobj.ViewBox{Rect: r, Kind: "pct"})
	}

	return view
}

// mesosCapture is cropCapture with a made-up picture round the mesos box
// under it: the inventory's grey, the white box in its dark frame with the
// coin left of it, blocks where the digits of "284,053" would be, and the
// box marked as the reader would hand it over.
func mesosCapture() *valobj.CaptureView {
	const w, h = 199, 42

	f := canvas(w, h, 0x96, 0x96, 0x96)
	box := valobj.Rect{X: 28, Y: 14, W: 143, H: 14}

	block(f, valobj.Rect{X: box.X - 1, Y: box.Y - 1, W: box.W + 2, H: box.H + 2}, 0x53, 0x53, 0x53)
	block(f, box, 0xff, 0xff, 0xff)
	block(f, valobj.Rect{X: box.X - 15, Y: box.Y + 2, W: 10, H: 10}, 0xdc, 0xaa, 0x1e)

	// Six digits and a comma, right aligned, six pixels apart.
	digits := [6]int{131, 137, 143, 153, 159, 165}

	for i := range digits {
		block(f, valobj.Rect{X: digits[i], Y: box.Y + 3, W: 5, H: 8}, 0x10, 0x10, 0x10)
	}

	block(f, valobj.Rect{X: 150, Y: box.Y + 10, W: 1, H: 3}, 0x10, 0x10, 0x10)

	view := cropCapture()
	view.Mesos = &valobj.CaptureView{
		Image:  f,
		Origin: valobj.Rect{X: 1620, Y: 742, W: w, H: h},
		Shrink: 1,
		Boxes:  []valobj.ViewBox{{Rect: box, Kind: "mesos"}},
	}

	return view
}

// wholeCapture is a made-up whole game window, shrunk five times: a sky, a
// ground, and the status bar along the bottom with the EXP line in it.
func wholeCapture() *valobj.CaptureView {
	const w, h = 546, 307

	f := canvas(w, h, 0x4c, 0x7a, 0xb0)
	block(f, valobj.Rect{Y: 200, W: w, H: 80}, 0x4f, 0x8a, 0x3c)
	block(f, valobj.Rect{X: 60, Y: 150, W: 120, H: 50}, 0x6b, 0x4a, 0x2a)
	block(f, valobj.Rect{X: 330, Y: 120, W: 150, H: 80}, 0x6b, 0x4a, 0x2a)
	block(f, valobj.Rect{Y: 280, W: w, H: 27}, 0x2a, 0x2c, 0x2f)
	block(f, valobj.Rect{X: 236, Y: 288, W: 84, H: 5}, 0xf2, 0xf2, 0xf2)
	block(f, valobj.Rect{Y: 301, W: 330, H: 6}, 0x8a, 0xc8, 0x2c)

	return &valobj.CaptureView{Image: f, Origin: valobj.Rect{W: w * 5, H: h * 5}, Whole: true, Shrink: 5}
}

// pausedHunting is the hunting session paused by the player.
func pausedHunting() *valobj.Snapshot {
	snap := potioned()
	snap.State, snap.Status, snap.Started = valobj.StatePaused, "Paused", false
	snap.Detail = "Paused. Press Resume to carry on."

	return snap
}

// recentUnknown is the hunting session with its rate known and the last
// five minutes' not yet: a gain too few seconds after the first.
func recentUnknown() *valobj.Snapshot {
	snap := hunting()
	snap.ExpPerHourRecent, snap.ExpPerHourRecentKnown = 0, false

	return snap
}

// recentFalling is the hunting session with the last five minutes slower
// than the rest.
func recentFalling() *valobj.Snapshot {
	snap := hunting()
	snap.ExpPerHourRecent = 12650

	return snap
}

// recentSteady is the hunting session with the last five minutes within
// half a percent of the rest.
func recentSteady() *valobj.Snapshot {
	snap := hunting()
	snap.ExpPerHourRecent = 15470

	return snap
}
