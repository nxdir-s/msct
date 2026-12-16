package overlay

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// scenario is one Snapshot the layouts must cope with.
type scenario struct {
	name string
	snap *valobj.Snapshot
}

// scenarios are the Snapshots every layout is tried with: from nothing at
// all to numbers and sentences longer than anything the game gives.
func scenarios() []scenario {
	paused := tracking()
	paused.State, paused.Status, paused.Started = valobj.StatePaused, "Paused", false
	paused.Detail = "Paused. Press Resume to carry on."

	levelUp := tracking()
	levelUp.Level, levelUp.LevelsGained, levelUp.Percent, levelUp.Exp = 28, 1, 0.42, 300
	levelUp.Status, levelUp.Detail = "Tracking · Lv 28", "Level up! You're now Lv 28."

	slower := tracking()
	slower.ExpPerHourRecent = 9000

	// The row of the last five minutes: not known yet, steady, nothing
	// gained lately, and far faster than a session that has barely begun.
	recentUnknown := tracking()
	recentUnknown.ExpPerHourRecent, recentUnknown.ExpPerHourRecentKnown = 0, false

	steadily := tracking()
	steadily.ExpPerHourRecent = 15430

	stalled := tracking()
	stalled.ExpPerHourRecent = 0

	surging := tracking()
	surging.ExpPerHour, surging.ExpPerHourRecent = 1, 999_999_999_999

	huge := tracking()
	huge.LevelEstimated, huge.ExpEstimated, huge.PercentOnly = true, true, true
	huge.Level, huge.LevelsGained, huge.Deaths = 199, 12, 34
	huge.Exp, huge.Percent, huge.ExpNeed = 2_147_483_647, 99.99, 2_147_483_647
	huge.ExpGained, huge.ExpPerHour, huge.ExpPerHourRecent = 987_654_321_012, 9_876_543, 9_999_999
	huge.Elapsed, huge.ToLevel = 98*time.Hour+59*time.Minute+59*time.Second, 99*time.Hour+59*time.Minute
	huge.Status = "Tracking · Lv 199 · a status far longer than any the session writes"
	huge.Detail = "A sentence much longer than any the session writes, to see that it is wrapped over as many lines as it " +
		"needs and that nothing under it is pushed out of the window or over something else when it is."

	// The scenarios above never saw the mesos box: the card asks for the
	// inventory. These have, so their net is known: the mesos earned, no
	// potion being priced.
	earning := tracking()
	earning.Mesos, earning.MesosKnown, earning.MesosStarted, earning.MesosGained = 318204, true, true, 2400
	earning.MesosPerHour, earning.MesosPerHourKnown = 43200, true
	earning.MesosPerHourRecent, earning.MesosPerHourRecentKnown = 51900, true
	earning.Net, earning.NetKnown = earning.MesosGained, true

	counted := tracking()
	counted.Mesos, counted.MesosKnown, counted.MesosStarted = 318204, true, true
	counted.Net, counted.NetKnown = counted.MesosGained, true

	shopping := tracking()
	shopping.Mesos, shopping.MesosKnown, shopping.MesosStarted, shopping.MesosGained = 7400, true, true, -600
	shopping.Net, shopping.NetKnown = shopping.MesosGained, true
	shopping.MesosPerHour, shopping.MesosPerHourKnown = -1200, true
	shopping.MesosLeftIn, shopping.MesosLeftOut, shopping.Window = 3000, 5000, valobj.MoneyShop
	shopping.Detail = "Tracking your EXP.\nNPC shop window open.\nLeft out -5,000 mesos (the NPC shop, not earned)."

	huge.Mesos, huge.MesosKnown, huge.MesosStarted, huge.MesosGained = 2_147_483_647, true, true, 1_999_999_999
	huge.MesosPerHour, huge.MesosPerHourKnown = 987_654_321, true
	huge.MesosPerHourRecent, huge.MesosPerHourRecentKnown = 999_999_999_999, true
	huge.MesosLeftIn, huge.MesosLeftOut = 2_147_483_647, 2_147_483_647

	// The map, the class and the log, which Phase 7 added.
	huge.Map = "A Map Whose Name Goes On And On Far Past Anything The Minimap Could Ever Hold In Its Little Box IV"
	huge.Job, huge.Party, huge.NoReset, huge.LogRun, huge.MapHidden = "A Class With A Name Longer Than Any The Game Has", 6, true, true, true
	huge.LogWhere = huge.Map + " · Lv 199 · " + huge.Job + " · 6ppl party"
	huge.LogStatus = "Next log in 4:59 of non-stop EXP gain, said in a sentence that is longer than the panel is wide so that it has to be " +
		"wrapped over more lines than one and still push nothing out of the window or over the table under it  (just logged)"
	huge.Journal = valobj.LogState{Open: true, Left: 299 * time.Second, JustLogged: true, Version: 9,
		Problem: "The log could not be written, and this sentence about it is long enough to need more than one line of the panel too. " +
			"What was gained is kept and written when writing works again."}

	longMap := hunting()
	longMap.Map = "The Road To The Place Beyond The Far Side Of The Long Forgotten Forest Of Evening Mist III"
	longMap.LogWhere = longMap.Map + " · Lv 27 · Bandit · Solo"

	town := hunting()
	town.Map, town.Town = "Windy Ridge Village", true
	town.LogWhere, town.LogStatus = "Windy Ridge Village · Lv 27 · Bandit · Solo", "Nothing is logged in a town."

	hidden := hunting()
	hidden.MapHidden = true
	hidden.Detail = "Tracking your EXP. The minimap is out of sight, so the map can't be read."

	unread := hunting()
	unread.Map, unread.Job, unread.MapHidden = "", "", true
	unread.LogWhere, unread.LogStatus = "Map not read yet · Lv 27 · Solo", "Waiting for EXP gain..."

	classOnly := hunting()
	classOnly.Map = ""

	notLogging := hunting()
	notLogging.LogRun, notLogging.LogStatus = false, "Not logging this run."

	noReset := hunting()
	noReset.NoReset, noReset.Status = true, "Tracking · No Reset"
	noReset.Map, noReset.LogWhere = "Mushroom Meadow II/Windy Ridge", "Mushroom Meadow II/Windy Ridge · Lv 27 · Bandit · Solo"

	unwritten := hunting()
	unwritten.Journal.Problem = "Could not write the log. What was gained is kept and written when it works again."

	// The party size and the potions, which Phase 8 added.
	party := potioned()
	party.Party, party.LogWhere = 4, "Mushroom Meadow II · Lv 27 · Bandit · 4ppl party"

	held := potioned()
	held.Party, held.PartyHeld = 6, true
	held.PotionBarSeen, held.PotionNote = false, "Potion bar not seen"
	held.Detail = "Tracking your EXP. The party list is out of sight; counting the party of 6 seen a moment ago."

	unpriced := potioned()
	unpriced.Party = 1
	unpriced.Potions = []valobj.PotionUse{{Item: "Red Potion", Count: 12}}
	unpriced.PotionCost, unpriced.PotionCostKnown = 0, false
	unpriced.Net, unpriced.NetKnown = unpriced.MesosGained, true
	unpriced.PotionNote = "No price for: Red Potion"

	losing := potioned()
	losing.Net = -5_230

	off := potioned()
	off.PotionsOn, off.Potions, off.PotionCost, off.PotionCostKnown = false, nil, 0, false
	off.Net, off.NetKnown = off.MesosGained, true

	huge.PartyHeld, huge.PotionsOn, huge.PotionBarSeen, huge.PotionCostKnown = true, true, true, true
	huge.NetKnown = true
	huge.Potions = []valobj.PotionUse{
		{Item: "A Potion With A Name Longer Than Any The Table Holds", Count: 2_147_483_647, Price: 9_999_999_999},
		{Item: "Mrs. Ming Ming's Stew", Count: 99_999, Price: 1},
		{Item: "Supreme Dexterity Potion", Count: 12, Price: 0},
		{Item: "Sap of Ancient Tree", Count: 3},
		{Item: "White Potion", Count: 1},
	}
	huge.PotionCost = 9_223_372_036_854_775
	huge.Net = -9_223_372_034_707_292
	huge.PotionNote = "No price for: Supreme Dexterity Potion, Sap of Ancient Tree +1, and a note longer than any the session writes"

	return []scenario{
		{"nothing published yet", nil},
		{"map and class", hunting()},
		{"a very long map name", longMap},
		{"in a town", town},
		{"the map out of sight", hidden},
		{"the map never read and out of sight", unread},
		{"a class and no map", classOnly},
		{"not logging this run", notLogging},
		{"No Reset on", noReset},
		{"the log could not be written", unwritten},
		{"mesos: the count seen, no rate yet", counted},
		{"mesos: earning", earning},
		{"mesos: at the shop, spent more than earned", shopping},
		{"game missing", &valobj.Snapshot{State: valobj.StateWaiting, Status: "Looking for the game", GameMissing: true,
			Detail: "Can't find the MapleStory window. Open the game, or pick its window yourself."}},
		{"ready", &valobj.Snapshot{State: valobj.StateReady, Status: "Ready", Detail: "Press Start when you begin to hunt.",
			Level: 27, Exp: 38849, Percent: 61.02, ExpRead: true, ExpNeed: 63665}},
		{"unknown values", &valobj.Snapshot{State: valobj.StateTracking, Status: "Tracking", Started: true, Elapsed: 4 * time.Second}},
		{"tracking", tracking()},
		{"tracking, slower lately", slower},
		{"tracking, the last five minutes not known yet", recentUnknown},
		{"tracking, steady lately", steadily},
		{"tracking, nothing gained lately", stalled},
		{"tracking, far faster lately", surging},
		{"paused", paused},
		{"level up", levelUp},
		{"alert", &valobj.Snapshot{State: valobj.StateAlert, Status: "Needs Screen Recording",
			Detail: "msct can't see the game. Allow Screen Recording for it in System Settings, Privacy & Security, then start msct again."}},
		{"huge numbers", huge},
		{"a bar with only a percentage", percentOnly()},
		{"the level is asked for", levelNeeded()},
		{"potions: priced, the net known", potioned()},
		{"potions: a party of 4", party},
		{"party held, the potion bar not seen", held},
		{"potions: solo, used without a price", unpriced},
		{"potions: costing more than the mesos come to", losing},
		{"potions: not counted", off},
	}
}

// potioned is the hunting session with mesos coming in and potions
// counted: two kinds drunk, both priced, so the net mesos are known.
func potioned() *valobj.Snapshot {
	snap := hunting()
	snap.Mesos, snap.MesosKnown, snap.MesosStarted, snap.MesosGained = 318204, true, true, 18090
	snap.MesosPerHour, snap.MesosPerHourKnown = 43217, true
	snap.MesosPerHourRecent, snap.MesosPerHourRecentKnown = 51904, true
	snap.PotionsOn, snap.PotionBarSeen, snap.PotionCostKnown = true, true, true
	snap.Potions = []valobj.PotionUse{{Item: "Blue Potion", Count: 3, Price: 160}, {Item: "Red Potion", Count: 12, Price: 50}}
	snap.PotionCost = 1080
	snap.Net, snap.NetKnown = 17010, true

	return snap
}

// somePrices is the price editor's rows for n made-up items: some without
// a price of the player's own, some with one, one no NPC sells, a shipped
// price, and names longer than their room.
func somePrices(n int) []priceRow {
	names := [5]string{"Red Potion", "Supreme Dexterity Potion", "Mrs. Ming Ming's Stew", "Sap of Ancient Tree",
		"A Potion With A Name Longer Than Any The Table Holds"}
	rows := make([]priceRow, n)

	for i := range rows {
		rows[i].item = entity.PotionItem{Name: names[i%len(names)] + " " + strconv.Itoa(i), Unpriced: i%5 == 3}
		rows[i].field = kit.TextField{Max: priceMax}

		switch i % 4 {
		case 1:
			rows[i].field.SetText("1,200")
		case 2:
			rows[i].item.Price = 9_999_999
			rows[i].field.SetText("9,999,999,999")
		}
	}

	return rows
}

// hunting is the tracking session with its map and its class read and the
// log timing a stretch.
func hunting() *valobj.Snapshot {
	snap := tracking()
	snap.Map, snap.Job, snap.LogRun = "Mushroom Meadow II", "Bandit", true
	snap.LogWhere, snap.LogStatus = "Mushroom Meadow II · Lv 27 · Bandit · Solo", "Next log in 4:12 of non-stop EXP gain"
	snap.Journal = valobj.LogState{Open: true, Left: 252 * time.Second, Version: 3}

	return snap
}

// testYear is the year the tests' log was written in.
const testYear int = 2026

// someEntries is a log of n made-up lines, newest first: solo lines, a
// line whose party size is not known, one from last year, an estimated one,
// one with a note, and long names.
func someEntries(n int) []entity.Entry {
	maps := [5]string{"Mushroom Meadow II", "Windy Ridge", "Old Quarry Road", "Lantern Marsh", "A Map With A Name That Goes On For Much Longer Than Its Column Is Wide IV"}
	jobs := [4]string{"Bandit", "Crossbowman", "Cleric", ""}
	entries := make([]entity.Entry, n)

	for i := range entries {
		entries[i] = entity.Entry{
			ID: int64(100 + i), Date: "2026-09-" + twoDigits(28-i%27), Map: maps[i%len(maps)], Level: 27 + i, Job: jobs[i%len(jobs)], Party: i % 2,
			Exp: int64(4000 + 1700*i), Seconds: float64(300 + 300*(i%7)), Mesos: int64(900 * i), MesosSeconds: float64(300 * (i % 3)),
			Estimated: i%4 == 3,
		}

		if i%5 == 2 {
			entries[i].Note = "Good spot when the top platform is free."
		}

		if i%9 == 8 {
			entries[i].Date, entries[i].Level = "2025-12-31", 0
		}
	}

	return entries
}

// partyEntries is one map on one day in parties of four, two and three
// (newest first, as the log is read), the second with a note, and a solo
// line after them.
func partyEntries() []entity.Entry {
	return []entity.Entry{
		{ID: 1, Date: "2026-09-30", Map: "Windy Ridge", Level: 58, Job: "Bandit", Party: 4, Exp: 90_000, Seconds: 600, Mesos: 12_000, MesosSeconds: 600},
		{ID: 2, Date: "2026-09-30", Map: "Windy Ridge", Level: 58, Job: "Bandit", Party: 2, Exp: 60_000, Seconds: 900, Estimated: true,
			Note: "Two of us, both on the lower floor."},
		{ID: 3, Date: "2026-09-30", Map: "Windy Ridge", Level: 58, Job: "Bandit", Party: 3, Exp: 30_000, Seconds: 300, Mesos: 3_000, MesosSeconds: 300},
		{ID: 4, Date: "2026-09-29", Map: "Mushroom Meadow II", Level: 57, Job: "Bandit", Party: 1, Exp: 15_429, Seconds: 1500, Mesos: 1_337, MesosSeconds: 1500,
			Note: "Quiet in the morning."},
	}
}

// potionEntries is partyEntries with potions counted: the party of four
// priced, the party of three drinking only what has no price, the solo line
// priced without its mesos read, and one line of huge numbers. Each line's
// counts agree with its cost, so none has a cost and no potions. The party
// of four and the huge line counted throwing stars too, and the solo line
// counted none thrown.
func potionEntries() []entity.Entry {
	entries := partyEntries()
	entries[0].PotionCost, entries[0].PotionSeconds = 1_800, 600
	entries[0].Potions = map[string]int{"Red Potion": 24, "Blue Potion": 3}
	entries[0].Stars, entries[0].StarSeconds = 1_234, 600
	entries[2].PotionCost, entries[2].PotionSeconds = 0, 300
	entries[2].Potions = map[string]int{"Orange Potion": 7}
	entries[3].PotionCost, entries[3].PotionSeconds, entries[3].MesosSeconds = 600, 1500, 0
	entries[3].Potions = map[string]int{"Red Potion": 12}
	entries[3].Stars, entries[3].StarSeconds = 0, 1500

	return append(entries, entity.Entry{ID: 5, Date: "2026-09-28", Map: "Old Quarry Road", Level: 199, Job: "Crossbowman", Party: 1,
		Exp: 9_000_000_000, Seconds: 60, Mesos: 2_000_000_000, MesosSeconds: 60, PotionCost: 9_000_000_000_000, PotionSeconds: 1,
		Potions: map[string]int{"Power Elixir": 1_000_000_000}, Stars: 9_000_000_000_000, StarSeconds: 1})
}

// manyPotions is one solo line that used eight kinds of potions, so that what
// the panel says about them takes more than one line.
func manyPotions() []entity.Entry {
	return []entity.Entry{{ID: 1, Date: "2026-09-30", Map: "Windy Ridge", Level: 58, Job: "Bandit", Party: 1,
		Exp: 90_000, Seconds: 1800, Mesos: 12_000, MesosSeconds: 1800, PotionCost: 250_000, PotionSeconds: 1800,
		Potions: map[string]int{
			"Red Potion": 1204, "Orange Potion": 310, "White Potion": 96, "Blue Potion": 140,
			"Mana Elixir": 22, "Elixir": 8, "Power Elixir": 3, "Pizza": 41,
		},
		Stars: 4_321, StarSeconds: 1800}}
}

// logOf is the log panel's state for entries, with the party rows in open
// open.
func logOf(entries []entity.Entry, open map[logKey]bool) logState {
	log := logState{lines: logLines(entries, open, testYear), year: testYear}
	log.noteField = kit.TextField{Max: noteMax}
	log.nameField = kit.TextField{Max: nameMax}

	return log
}

// partyKey is the key of partyEntries' party row.
func partyKey() logKey {
	return logKey{party: true, date: "2026-09-30", name: "Windy Ridge", level: 58, job: "Bandit"}
}

// percentOnly is a session on a bar that shows no number: every figure an
// estimate, the level read from the badge.
func percentOnly() *valobj.Snapshot {
	snap := tracking()
	snap.PercentOnly, snap.ExpEstimated = true, true
	snap.Detail = "Tracking your EXP. Estimated from the % (the bar shows no number; your level was read from the badge)."

	return snap
}

// levelNeeded is a bar that shows no number whose level badge cannot be
// read: the player is asked to type the level in.
func levelNeeded() *valobj.Snapshot {
	return &valobj.Snapshot{
		State: valobj.StateWaiting, Status: "Tracking", Started: true, Elapsed: 9 * time.Second, LevelNeeded: true,
		Detail: "The EXP bar shows only a percentage, and your level can't be read from the badge. Type your level into the Level field below.",
	}
}

// withMesos is view with a picture of w x h round the mesos box under it,
// the box marked.
func withMesos(view *valobj.CaptureView, w, h int) *valobj.CaptureView {
	view.Mesos = &valobj.CaptureView{
		Image:  &valobj.Frame{Pix: make([]uint8, w*h*4), Stride: w * 4, Width: w, Height: h, Scale: 2},
		Origin: valobj.Rect{X: 672, Y: 386, W: w, H: h},
		Shrink: 1,
		Boxes: []valobj.ViewBox{
			{Rect: valobj.Rect{X: w / 7, Y: h / 3, W: w * 5 / 7, H: h / 3}, Kind: "mesos"},
			{Rect: valobj.Rect{X: 0, Y: 0, W: w, H: h}, Kind: "something later phases draw"},
		},
	}

	return view
}

// someCapture is a capture picture of the given size.
func someCapture(w, h int, whole bool) *valobj.CaptureView {
	view := &valobj.CaptureView{
		Image:  &valobj.Frame{Pix: make([]uint8, w*h*4), Stride: w * 4, Width: w, Height: h, Scale: 2},
		Origin: valobj.Rect{X: 1100, Y: 1470, W: w, H: h},
		Shrink: 1,
		Whole:  whole,
		Boxes: []valobj.ViewBox{
			{Rect: valobj.Rect{X: 10, Y: 8, W: 14, H: 22}, Kind: "exp"},
			{Rect: valobj.Rect{X: 26, Y: 8, W: 14, H: 22}, Kind: "exp"},
			{Rect: valobj.Rect{X: 90, Y: 8, W: 14, H: 22}, Kind: "pct"},
			{Rect: valobj.Rect{X: 0, Y: 0, W: w, H: h}, Kind: "something later phases draw"},
		},
	}

	if whole {
		view.Origin = valobj.Rect{W: w * 5, H: h * 5}
		view.Shrink = 5
		view.Boxes = nil
	}

	return view
}

func someWindows(n int) []entity.Window {
	windows := make([]entity.Window, n)

	for i := range windows {
		windows[i] = entity.Window{ID: uint32(100 + i), PID: int32(500 + i), Owner: "Application " + strconv.Itoa(i),
			Title: "A window with a title that goes on for longer than the row is wide " + strconv.Itoa(i), Width: 1366, Height: 796, OnScreen: true}
	}

	return windows
}

// layoutCase is one state to lay out.
type layoutCase struct {
	name string
	st   state
}

// layoutCases is every view in every state it can be in, for one Snapshot
// and one Size.
func layoutCases(snap *valobj.Snapshot, scale int) []layoutCase {
	base := func() state {
		st := state{card: NewCard(snap), settings: entity.DefaultSettings()}
		st.settings.UIScale = scale
		st.gapField = kit.TextField{Max: gapDigits, Digits: true}
		st.gapField.SetText("15")
		st.levelField = kit.TextField{Max: levelDigits, Digits: true}

		return st
	}

	cases := []layoutCase{}

	// The card at every width it is docked at: the board's four strips
	// (narrow, regular, a wider one, wide), on a 1366 x 768 game and on
	// smaller ones, and with nowhere to dock yet.
	strips := []float64{112, 283, 372, 560}
	heights := []float64{768, 720, 600}

	for i := range strips {
		for j := range heights {
			st := base()
			st.dock = someDock(strips[i], heights[j])
			name := "card " + strconv.Itoa(int(strips[i])) + " on " + strconv.Itoa(int(heights[j]))
			cases = append(cases, layoutCase{name: name, st: st})

			st.settings.LogOpen = true
			st.drawer = someDrawer(9)
			cases = append(cases, layoutCase{name: name + ", the drawer open", st: st})

			st.drawer = nil
			cases = append(cases, layoutCase{name: name + ", the drawer open and empty", st: st})
		}

		st := base()
		st.dock = someDock(strips[i], 768)
		st.notice = "Could not save your settings."
		st.drawer = someDrawer(3)
		cases = append(cases, layoutCase{name: "card " + strconv.Itoa(int(strips[i])) + " with a notice", st: st})

		st = base()
		st.dock = someDock(strips[i], 768)
		st.levelField.Focus()
		st.levelField.Type("199")
		cases = append(cases, layoutCase{name: "card " + strconv.Itoa(int(strips[i])) + " with a level typed", st: st})

		st = base()
		st.dock = someDock(strips[i], 768)
		st.settings.ClickThrough, st.settings.LogOpen = true, true
		st.hotkeys = valobj.HotkeyStatus{Supported: true, Active: true}
		cases = append(cases, layoutCase{name: "card " + strconv.Itoa(int(strips[i])) + " clicking through", st: st})

		st.settings.Hotkeys = entity.DefaultHotkeys()
		st.settings.Hotkeys[entity.HotkeyClickThrough] = "Ctrl+Option+Shift+F12"
		cases = append(cases, layoutCase{name: "card " + strconv.Itoa(int(strips[i])) + " clicking through on a long key", st: st})
	}

	st := base()
	cases = append(cases, layoutCase{name: "card, nowhere to dock yet", st: st})

	st = base()
	st.pill = true
	cases = append(cases, layoutCase{name: "pill", st: st})

	st = base()
	st.pill, st.notice = true, "Could not take that window."
	st.settings.ClickThrough = true
	st.hotkeys = valobj.HotkeyStatus{Supported: true, Active: true}
	cases = append(cases, layoutCase{name: "pill with a notice, click-through on", st: st})

	st = base()
	st.view = ViewSettings
	cases = append(cases, layoutCase{name: "settings", st: st})

	st = base()
	st.view = ViewSettings
	st.notice = "Could not open the data folder."
	st.settings.Opacity = 60
	st.gapField.SetText("3600")
	st.gapField.Focus()
	cases = append(cases, layoutCase{name: "settings with a notice", st: st})

	st = base()
	st.view = ViewSettings
	st.settings.PotionsOn = false
	cases = append(cases, layoutCase{name: "settings, potions not counted", st: st})

	// Click-through: the switch where there is a way back, the words why
	// not where there is none, and the mark under every card.
	st = base()
	st.view, st.hotkeys = ViewSettings, valobj.HotkeyStatus{Supported: true, Active: true}
	st.settings.ClickThrough = true
	cases = append(cases, layoutCase{name: "settings, click-through on", st: st})

	st = base()
	st.view, st.hotkeys = ViewSettings, valobj.HotkeyStatus{Supported: true}
	st.settings.HotkeysOn = false
	st.settings.GameOwner = "A Game With A Long Application Name That Wraps"
	cases = append(cases, layoutCase{name: "settings, hotkeys off and a picked window", st: st})

	// The hotkeys: on, off, not available, a key being chosen with a
	// notice, every key taken, and every key a long one.
	st = base()
	st.view, st.hotkeys = ViewHotkeys, valobj.HotkeyStatus{Supported: true, Active: true}
	cases = append(cases, layoutCase{name: "hotkeys", st: st})

	st = base()
	st.view, st.hotkeys = ViewHotkeys, valobj.HotkeyStatus{Supported: true}
	st.settings.HotkeysOn = false
	cases = append(cases, layoutCase{name: "hotkeys, off", st: st})

	st = base()
	st.view = ViewHotkeys
	cases = append(cases, layoutCase{name: "hotkeys, not available", st: st})

	st = base()
	st.view, st.hotkeys = ViewHotkeys, valobj.HotkeyStatus{Supported: true, Active: true}
	st.choosing, st.notice = entity.HotkeyClickThrough, hotkeyBadKeys(DefaultOptionKey)
	cases = append(cases, layoutCase{name: "hotkeys, choosing with a notice", st: st})

	st = base()
	st.view = ViewHotkeys
	st.hotkeys = valobj.HotkeyStatus{Supported: true, Active: true}
	st.settings.Hotkeys = map[entity.HotkeyAction]string{}
	actions := entity.HotkeyActions()

	for i := range actions {
		st.hotkeys.Failed = append(st.hotkeys.Failed, string(actions[i]))
		st.settings.Hotkeys[actions[i]] = "Ctrl+Option+Shift+F" + strconv.Itoa(i+6)
	}

	cases = append(cases, layoutCase{name: "hotkeys, every long key taken", st: st})

	// The price editor: nothing to price, a few items, more than fit
	// scrolled to the end, a price being typed, and a price not taken.
	st = base()
	st.view = ViewPrices
	cases = append(cases, layoutCase{name: "prices, nothing to price", st: st})

	st = base()
	st.view, st.prices = ViewPrices, somePrices(3)
	cases = append(cases, layoutCase{name: "prices, a few items", st: st})

	st = base()
	st.view, st.prices, st.offset = ViewPrices, somePrices(51), 1e9
	cases = append(cases, layoutCase{name: "prices, scrolled to the end", st: st})

	st = base()
	st.view, st.prices, st.offset = ViewPrices, somePrices(51), 3*priceRowH
	st.prices[4].field.Focus()
	st.prices[4].field.Type("1,234,567,890")
	st.notice = textBadPrice
	cases = append(cases, layoutCase{name: "prices, typing, with a notice", st: st})

	st = base()
	st.view = ViewCapture
	cases = append(cases, layoutCase{name: "capture, nothing read", st: st})

	st = base()
	st.view, st.capture = ViewCapture, someCapture(400, 44, false)
	cases = append(cases, layoutCase{name: "capture, a crop", st: st})

	st = base()
	st.view, st.capture = ViewCapture, someCapture(400, 44, false)
	st.settings.AreaX, st.settings.AreaY, st.settings.AreaW, st.settings.AreaH = 1100, 1470, 400, 44
	st.notice = "Could not use that area."
	cases = append(cases, layoutCase{name: "capture, a selected area", st: st})

	st = base()
	st.view, st.capture = ViewCapture, someCapture(546, 307, true)
	cases = append(cases, layoutCase{name: "capture, the whole frame", st: st})

	st = base()
	st.view, st.capture = ViewCapture, someCapture(546, 307, true)
	st.selecting, st.dragged = true, true
	st.from, st.to = kit.Point{X: 200, Y: 280}, kit.Point{X: 340, Y: 300}
	cases = append(cases, layoutCase{name: "capture, selecting", st: st})

	st = base()
	st.view, st.capture = ViewCapture, someCapture(40, 900, true)
	cases = append(cases, layoutCase{name: "capture, a tall picture", st: st})

	// With the picture round the mesos box under it: the inventory's box
	// at 1x, the owner's (doubled, at 2.64), a tall one and a sliver.
	mesosSizes := [][2]int{{199, 42}, {522, 108}, {60, 400}, {1200, 12}}

	for i := range mesosSizes {
		st = base()
		st.view, st.capture = ViewCapture, withMesos(someCapture(400, 44, false), mesosSizes[i][0], mesosSizes[i][1])
		cases = append(cases, layoutCase{name: "capture, with the mesos box " + strconv.Itoa(mesosSizes[i][0]) + "x" + strconv.Itoa(mesosSizes[i][1]), st: st})
	}

	st = base()
	st.view, st.capture = ViewCapture, withMesos(someCapture(546, 307, true), 199, 42)
	cases = append(cases, layoutCase{name: "capture, the whole frame with the mesos box", st: st})

	st = base()
	st.view, st.capture = ViewCapture, withMesos(someCapture(546, 307, true), 199, 42)
	st.selecting, st.dragged = true, true
	st.from, st.to = kit.Point{X: 200, Y: 280}, kit.Point{X: 340, Y: 300}
	cases = append(cases, layoutCase{name: "capture, selecting with a mesos box known", st: st})

	st = base()
	st.view = ViewPick
	cases = append(cases, layoutCase{name: "pick, no windows", st: st})

	st = base()
	st.view, st.windows = ViewPick, someWindows(3)
	cases = append(cases, layoutCase{name: "pick, a few windows", st: st})

	st = base()
	st.view, st.windows, st.offset = ViewPick, someWindows(14), 5000
	st.notice = "Could not take that window."
	cases = append(cases, layoutCase{name: "pick, a long list scrolled to its end", st: st})

	// The log panel: empty, a line, more lines than fit, a party row shut
	// and open, and each thing that can be done with a line.
	st = base()
	st.view, st.log = ViewLog, logOf(nil, nil)
	cases = append(cases, layoutCase{name: "log, empty", st: st})

	st = base()
	st.view, st.log = ViewLog, logOf(nil, nil)
	st.log.problem = "Could not read the log: sqlite: the database is locked. Close the log and open it again to try once more."
	st.notice = "Could not save the note."
	cases = append(cases, layoutCase{name: "log, empty and unread", st: st})

	st = base()
	st.view, st.log = ViewLog, logOf(someEntries(1), nil)
	cases = append(cases, layoutCase{name: "log, one line", st: st})

	st = base()
	st.view, st.log = ViewLog, logOf(potionEntries(), map[logKey]bool{partyKey(): true})
	cases = append(cases, layoutCase{name: "log, net mesos", st: st})

	st = base()
	st.view, st.log = ViewLog, logOf(manyPotions(), nil)
	st.log.picked, st.log.sel = true, 0
	st.log.said = "Copied the line."
	cases = append(cases, layoutCase{name: "log, a line with potions selected", st: st})

	st = base()
	st.view, st.log, st.offset = ViewLog, logOf(someEntries(40), nil), 5000
	st.hover = "row:38"
	cases = append(cases, layoutCase{name: "log, many lines scrolled to the end", st: st})

	st = base()
	st.view, st.log = ViewLog, logOf(someEntries(40), nil)
	st.log.picked, st.log.sel = true, 2
	st.log.noteField.SetText("Good spot when the top platform is free.")
	st.log.said = "Note saved."
	cases = append(cases, layoutCase{name: "log, a line with a note selected", st: st})

	st = base()
	st.view, st.log = ViewLog, logOf(partyEntries(), nil)
	st.log.picked, st.log.sel = true, 0
	cases = append(cases, layoutCase{name: "log, a party row shut", st: st})

	st = base()
	st.view, st.log = ViewLog, logOf(partyEntries(), map[logKey]bool{partyKey(): true})
	st.log.picked, st.log.sel = true, 2
	st.log.noteField.Focus()
	st.log.noteField.Type(strings.Repeat("A note that is far longer than the field it is typed into. ", 60))
	st.notice = "Could not save the note."
	cases = append(cases, layoutCase{name: "log, a party row open and a long note being typed", st: st})

	st = base()
	st.view, st.log = ViewLog, logOf(someEntries(12), nil)
	st.log.picked, st.log.sel, st.log.mode = true, 4, logRename
	st.log.nameField.SetText(st.log.lines[4].entries[0].Map)
	st.log.nameField.Focus()
	cases = append(cases, layoutCase{name: "log, a map being renamed", st: st})

	st = base()
	st.view, st.log = ViewLog, logOf(partyEntries(), nil)
	st.log.picked, st.log.sel, st.log.mode = true, 0, logDelete
	cases = append(cases, layoutCase{name: "log, the question before a party row is deleted", st: st})

	st = base()
	st.view, st.log = ViewLog, logOf(someEntries(12), nil)
	st.log.picked, st.log.sel, st.log.mode = true, 4, logDelete
	cases = append(cases, layoutCase{name: "log, the question before a long-named line is deleted", st: st})

	return cases
}

// checkScene holds a scene to what every layout promises: everything is
// inside the window, nothing lies on something else, and what a button
// says fits on it.
func checkScene(t *testing.T, fonts *kit.Fonts, scene *Scene) {
	t.Helper()

	require.Greater(t, scene.W, 0.0)
	require.Greater(t, scene.H, 0.0)

	window := kit.Rect{W: scene.W, H: scene.H}
	parts := scene.Parts()
	require.NotEmpty(t, parts)

	for i := range parts {
		assert.True(t, parts[i].Rect.Within(window), "%s is outside the window: %+v in %+v", parts[i].Name, parts[i].Rect, window)

		for j := i + 1; j < len(parts); j++ {
			assert.False(t, parts[i].Rect.Overlaps(parts[j].Rect), "%s (%+v) and %s (%+v) overlap",
				parts[i].Name, parts[i].Rect, parts[j].Name, parts[j].Rect)
		}
	}

	for i := range scene.Panels {
		assert.True(t, scene.Panels[i].Rect.Within(window), "panel %d is outside the window", i)
	}

	for i := range scene.Lines {
		l := &scene.Lines[i]
		assert.True(t, kit.Spanning(l.From, l.To).Within(window), "line %d is outside the window", i)
	}

	for i := range scene.Buttons {
		b := &scene.Buttons[i]
		assert.NotEmpty(t, b.ID)

		if len(b.Text) == 0 {
			assert.NotEqual(t, kit.IconNone, b.Icon, "button %s shows nothing", b.ID)

			continue
		}

		need := fonts.Width(b.Font, b.Text) + 8
		if b.Icon != kit.IconNone {
			need += b.Rect.H * 0.63
		}

		assert.LessOrEqual(t, need, b.Rect.W, "button %s: %q does not fit", b.ID, b.Text)
	}

	for i := range scene.Labels {
		l := &scene.Labels[i]
		assert.NotEmpty(t, l.Text)
		assert.InDelta(t, fonts.Width(l.Font, l.Text), l.Rect.W, 0.01, "label %q is not as wide as its text", l.Text)
		assert.GreaterOrEqual(t, l.Font.Size, kit.MinTextSize)
	}

	for i := range scene.Pills {
		p := &scene.Pills[i]
		assert.LessOrEqual(t, p.TextX()+fonts.Width(p.Font, p.Text), p.Rect.Right(), "pill %q: the text runs out of it", p.Text)
	}

	for i := range scene.Lists {
		l := &scene.Lists[i]
		edge := 0.0

		for j := range l.Columns {
			col := &l.Columns[j]

			assert.GreaterOrEqual(t, col.W, 0.0, "list %s: column %d has no width", l.ID, j)
			assert.GreaterOrEqual(t, col.X, edge-0.01, "list %s: column %d lies on the one before it", l.ID, j)
			assert.LessOrEqual(t, col.X+col.W, l.Rect.W+0.01, "list %s: column %d runs out of the list", l.ID, j)

			edge = col.X + col.W
		}

		for j := range l.Rows {
			assert.LessOrEqual(t, len(l.Rows[j].Cells), max(len(l.Columns), 0), "list %s: row %d has more cells than columns", l.ID, j)
		}

		assert.LessOrEqual(t, l.Offset, l.MaxOffset()+0.01, "list %s is scrolled past its end", l.ID)
	}

	for i := range scene.Fields {
		assert.Greater(t, scene.Fields[i].Rect.W, 20.0, "field %s is too narrow to type into", scene.Fields[i].ID)
	}

	if pic := scene.Picture; pic != nil {
		for i := range pic.Boxes {
			assert.True(t, pic.Boxes[i].Rect.Within(pic.Rect), "box %d is outside the picture", i)
		}

		assert.True(t, pic.Selection.Empty() || pic.Selection.Within(pic.Rect), "the selection is outside the picture")
	}

	ids := scene.IDs()
	seen := map[string]bool{}

	for i := range ids {
		assert.False(t, seen[ids[i]], "two widgets are called %q", ids[i])
		seen[ids[i]] = true
	}
}

// Every view, with every Snapshot, at every Size: nothing outside the
// window and nothing on top of something else.
func TestEveryLayoutKeepsItsWidgetsApartAndInside(t *testing.T) {
	fonts := testFonts(t)
	theme := kit.DefaultTheme()
	all := scenarios()
	scales := entity.UIScales()
	count := 0

	for i := range all {
		for j := range scales {
			cases := layoutCases(all[i].snap, scales[j])

			for k := range cases {
				c := &cases[k]
				count++

				t.Run(all[i].name+"/"+strconv.Itoa(scales[j])+"/"+c.name, func(t *testing.T) {
					checkScene(t, fonts, Layout(fonts, theme, &c.st))
				})
			}
		}
	}

	assert.Greater(t, count, 1000)
}

// sceneFor lays out the card docked in a strip strip points wide on a game
// whose interface is 768 points high, for a Snapshot at Size 100%.
func sceneFor(t *testing.T, strip float64, snap *valobj.Snapshot) *Scene {
	t.Helper()

	st := state{card: NewCard(snap), settings: entity.DefaultSettings(), dock: someDock(strip, 768)}

	return Layout(testFonts(t), kit.DefaultTheme(), &st)
}

func labelTexts(scene *Scene) []string {
	out := make([]string, len(scene.Labels))
	for i := range scene.Labels {
		out[i] = scene.Labels[i].Text
	}

	return out
}

func buttonByID(t *testing.T, scene *Scene, id string) kit.Button {
	t.Helper()

	for i := range scene.Buttons {
		if scene.Buttons[i].ID == id {
			return scene.Buttons[i]
		}
	}

	require.Fail(t, "no button "+id, "have %v", scene.IDs())

	return kit.Button{}
}

func TestSettingsPanelLayout(t *testing.T) {
	fonts := testFonts(t)
	st := state{view: ViewSettings, card: NewCard(hunting()), settings: entity.DefaultSettings()}
	st.settings.Opacity, st.settings.UIScale = 80, 100
	st.gapField.SetText("45")

	scene := Layout(fonts, kit.DefaultTheme(), &st)

	assert.Equal(t, panelW, scene.W)
	assert.Subset(t, labelTexts(scene), []string{"Settings", "Transparency", "20%", "Size", "100%",
		"Pause after no EXP for", "s", "No Reset: keep numbers across maps", "Log this run"})
	assert.ElementsMatch(t, []string{idDone, idOpacityDown, idOpacityUp, idScaleDown, idScaleUp, idGap, idNoReset, idLogRun, idPotions,
		idPrices, idStars, idHotkeysOn, idHotkeys, idLog, idCapture, idPick, idData, idQuit},
		scene.IDs())

	// No shapes and no always-on-top: the card docks on the game, always
	// above it.
	assert.NotContains(t, labelTexts(scene), "SHAPE")
	assert.NotContains(t, labelTexts(scene), "Always on top of other windows")

	require.Len(t, scene.Fields, 1)
	assert.Equal(t, "45", scene.Fields[0].Text())
	assert.False(t, toggleByID(t, scene, idNoReset).On)
	assert.True(t, toggleByID(t, scene, idLogRun).On, "the Snapshot logs its run")

	// The panel has its own rounded ground: the window has none.
	require.NotEmpty(t, scene.Panels)
	assert.Equal(t, kit.Rect{W: scene.W, H: scene.H}, scene.Panels[0].Rect)
	assert.Equal(t, kit.DefaultTheme().Ink, scene.Panels[0].Fill)
}

func TestCapturePanelLayout(t *testing.T) {
	fonts := testFonts(t)
	st := state{view: ViewCapture, card: NewCard(tracking()), settings: entity.DefaultSettings()}

	// Nothing read yet.
	empty := Layout(fonts, kit.DefaultTheme(), &st)
	assert.Nil(t, empty.Picture)
	assert.Equal(t, []string{idDone}, empty.IDs())

	// A crop around the EXP line: blown up, never more than four times,
	// with a box on each digit and nothing for a kind it does not know.
	st.capture = someCapture(100, 30, false)
	crop := Layout(fonts, kit.DefaultTheme(), &st)
	require.NotNil(t, crop.Picture)
	assert.Equal(t, captureZoom, crop.Picture.Zoom)
	assert.Equal(t, kit.Rect{X: (captureW - 400) / 2, Y: headH, W: 400, H: 120}, crop.Picture.Rect)
	require.Len(t, crop.Picture.Boxes, 3)
	assert.Equal(t, kit.Rect{X: crop.Picture.Rect.X + 40, Y: headH + 32, W: 56, H: 88}, crop.Picture.Boxes[0].Rect)
	assert.Equal(t, "pct", crop.Picture.Boxes[2].Kind)
	assert.Contains(t, labelTexts(crop), textBoxes)
	assert.ElementsMatch(t, []string{idDone, idSelect}, crop.IDs())
	assert.Equal(t, kit.ButtonSecondary, buttonByID(t, crop, idSelect).Kind)

	// The whole frame: shrunk to fit, and Select area is what to do.
	st.capture = someCapture(1366, 768, true)
	whole := Layout(fonts, kit.DefaultTheme(), &st)
	assert.InDelta(t, captureMaxH/768, whole.Picture.Zoom, 1e-9)
	assert.InDelta(t, captureMaxH, whole.Picture.Rect.H, 1e-9)
	assert.Equal(t, kit.ButtonPrimary, buttonByID(t, whole, idSelect).Kind)

	// Selecting: the hint, Cancel, no boxes, and the drag as a rectangle.
	st.selecting = true
	selecting := Layout(fonts, kit.DefaultTheme(), &st)
	assert.Contains(t, labelTexts(selecting), textDragHint)
	assert.ElementsMatch(t, []string{idDone, idCancelSelect}, selecting.IDs())
	assert.True(t, selecting.Picture.Selection.Empty())

	st.dragged, st.from, st.to = true, kit.Point{X: 683, Y: 384}, kit.Point{X: 1366, Y: 768}
	selecting = Layout(fonts, kit.DefaultTheme(), &st)
	pic := selecting.Picture
	assert.InDelta(t, pic.Rect.X+pic.Rect.W/2, pic.Selection.X, 1e-6)
	assert.InDelta(t, pic.Rect.Right(), pic.Selection.Right(), 1e-6)
	assert.InDelta(t, pic.Rect.Bottom(), pic.Selection.Bottom(), 1e-6)

	// An area in force: Follow game is offered.
	st.selecting, st.dragged = false, false
	st.settings.AreaX, st.settings.AreaY, st.settings.AreaW, st.settings.AreaH = 10, 20, 300, 40
	using := Layout(fonts, kit.DefaultTheme(), &st)
	assert.ElementsMatch(t, []string{idDone, idSelect, idFollow}, using.IDs())
}

func TestPickPanelLayout(t *testing.T) {
	fonts := testFonts(t)
	st := state{view: ViewPick, card: NewCard(nil), settings: entity.DefaultSettings()}

	none := Layout(fonts, kit.DefaultTheme(), &st)
	assert.Empty(t, none.Lists)
	assert.ElementsMatch(t, []string{idDone, idRefresh, idAuto}, none.IDs())

	st.windows = []entity.Window{
		{ID: 7, Owner: "MapleStory Worlds", Title: "MapleStory Worlds-Mapleland", Width: 1366, Height: 796},
		{ID: 8, Owner: "Finder", Title: "Finder", Width: 920, Height: 436.5},
		{ID: 9, Owner: "Safari", Width: 1200, Height: 800},
	}
	few := Layout(fonts, kit.DefaultTheme(), &st)

	require.Len(t, few.Lists, 1)
	assert.Equal(t, []kit.Row{
		{Title: "MapleStory Worlds · MapleStory Worlds-Mapleland", Note: "1366 × 796"},
		{Title: "Finder", Note: "920 × 436"},
		{Title: "Safari", Note: "1200 × 800"},
	}, few.Lists[0].Rows)
	assert.Equal(t, 3*listRowH, few.Lists[0].Rect.H, "a short list is as high as its rows")
	assert.Equal(t, -1, few.Lists[0].Hover)
	assert.ElementsMatch(t, []string{idDone, idRefresh, idAuto, "row:0", "row:1", "row:2"}, few.IDs())

	// A long list keeps to six rows and scrolls; the offset is kept in
	// range.
	st.windows, st.offset, st.hover = someWindows(14), 100, "row:4"
	long := Layout(fonts, kit.DefaultTheme(), &st)
	assert.Equal(t, listRows*listRowH, long.Lists[0].Rect.H)
	assert.Equal(t, 100.0, long.Lists[0].Offset)
	assert.Equal(t, 4, long.Lists[0].Hover)

	st.offset = 1e9
	assert.Equal(t, 8*listRowH, Layout(fonts, kit.DefaultTheme(), &st).Lists[0].Offset)
}

func TestSceneTargets(t *testing.T) {
	scene := sceneFor(t, 283, tracking())

	start := buttonByID(t, scene, idStart)
	at := scene.At(kit.Point{X: start.Rect.X + 5, Y: start.Rect.Y + 5})
	assert.Equal(t, targetButton, at.kind)
	assert.Equal(t, idStart, at.ID)

	// The card's ground and what is outside the window are nothing to
	// click.
	assert.Equal(t, targetNone, scene.At(kit.Point{X: 100, Y: scene.H - 3}).kind)
	assert.Equal(t, targetNone, scene.At(kit.Point{X: 2, Y: 2}).kind)
	assert.Equal(t, targetNone, scene.At(kit.Point{X: -50, Y: 40}).kind)

	found, ok := scene.Find(idReset)
	require.True(t, ok)
	assert.Equal(t, buttonByID(t, scene, idReset).Rect, found.Rect)

	_, ok = scene.Find("no such thing")
	assert.False(t, ok)

	// A row that is scrolled out of sight cannot be clicked by its name.
	st := state{view: ViewPick, card: NewCard(nil), settings: entity.DefaultSettings(), windows: someWindows(14)}
	list := Layout(testFonts(t), kit.DefaultTheme(), &st)

	_, ok = list.Find("row:2")
	assert.True(t, ok)

	_, ok = list.Find("row:12")
	assert.False(t, ok)

	row := list.At(kit.Point{X: 40, Y: list.Lists[0].Rect.Y + listRowH*1.5})
	assert.Equal(t, targetRow, row.kind)
	assert.Equal(t, "row:1", row.ID)
	assert.Equal(t, 1, row.row)
}

// The capture viewer shows the picture round the mesos box under the
// capture, the box marked; not while an area is being selected, and not
// when there is none.
func TestCaptureShowsTheMesosBox(t *testing.T) {
	st := state{card: NewCard(tracking()), settings: entity.DefaultSettings(), view: ViewCapture}
	st.capture = someCapture(400, 44, false)

	fonts := testFonts(t)
	without := Layout(fonts, kit.DefaultTheme(), &st)
	assert.Nil(t, without.Mesos)
	assert.NotContains(t, labelTexts(without), "MESOS")

	st.capture = withMesos(someCapture(400, 44, false), 199, 42)
	with := Layout(fonts, kit.DefaultTheme(), &st)

	require.NotNil(t, with.Mesos)
	require.NotNil(t, with.Picture)
	assert.Contains(t, labelTexts(with), "MESOS")
	assert.Same(t, st.capture.Mesos, with.Mesos.View)
	assert.Greater(t, with.Mesos.Rect.Y, with.Picture.Rect.Bottom(), "under the capture")
	assert.InDelta(t, mesosMaxH/42, with.Mesos.Zoom, 1e-9, "as tall as its room allows")
	assert.Greater(t, with.H, without.H)

	// Only the mesos box is marked on it, in its place on the picture.
	require.Len(t, with.Mesos.Boxes, 1)
	assert.Equal(t, "mesos", with.Mesos.Boxes[0].Kind)

	zoom := with.Mesos.Zoom
	assert.InDelta(t, with.Mesos.Rect.X+28*zoom, with.Mesos.Boxes[0].Rect.X, 1e-6)
	assert.InDelta(t, 142*zoom, with.Mesos.Boxes[0].Rect.W, 1e-6)

	// The capture's own boxes are as they were.
	assert.Equal(t, without.Picture.Boxes, with.Picture.Boxes)

	// It is not something to click: the picture above it is.
	target := with.At(kit.Point{X: with.Mesos.Rect.X + 5, Y: with.Mesos.Rect.Y + 5})
	assert.NotEqual(t, "picture", target.ID)

	// While an area is being selected only the capture is shown.
	st.selecting = true
	assert.Nil(t, Layout(fonts, kit.DefaultTheme(), &st).Mesos)

	// Scaled with the rest.
	big := with.scaled(fonts, 2)
	require.NotNil(t, big.Mesos)
	assert.InDelta(t, with.Mesos.Rect.W*2, big.Mesos.Rect.W, 1e-9)
	assert.InDelta(t, with.Mesos.Boxes[0].Rect.X*2, big.Mesos.Boxes[0].Rect.X, 1e-9)
}

// labelWith is the first label whose text holds part.
func labelWith(t *testing.T, scene *Scene, part string) kit.Label {
	t.Helper()

	for i := range scene.Labels {
		if strings.Contains(scene.Labels[i].Text, part) {
			return scene.Labels[i]
		}
	}

	require.Fail(t, "no label with "+part, "have %v", labelTexts(scene))

	return kit.Label{}
}

func toggleByID(t *testing.T, scene *Scene, id string) kit.Toggle {
	t.Helper()

	for i := range scene.Toggles {
		if scene.Toggles[i].ID == id {
			return scene.Toggles[i]
		}
	}

	require.Fail(t, "no switch "+id, "have %v", scene.IDs())

	return kit.Toggle{}
}

func logScene(t *testing.T, snap *valobj.Snapshot, log logState) *Scene {
	t.Helper()

	st := state{view: ViewLog, card: NewCard(snap), settings: entity.DefaultSettings(), log: log}

	return Layout(testFonts(t), kit.DefaultTheme(), &st)
}

// The log panel: the head, the table, and under it what belongs to the
// selected line.
func TestLogPanelLayout(t *testing.T) {
	// An empty log: the head and the hint, nothing to click
	// but Done and "Save to log".
	empty := logScene(t, hunting(), logOf(nil, nil))

	assert.Equal(t, logW, empty.W)
	assert.Subset(t, labelTexts(empty), []string{"EXP log", "Mushroom Meadow II · Lv 27 · Bandit · Solo",
		"Next log in 4:12 of non-stop EXP gain", textNoLogs})
	assert.Empty(t, empty.Lists)
	assert.ElementsMatch(t, []string{idDone, idSaveLog}, empty.IDs())
	assert.NotContains(t, labelTexts(empty), "Date")

	// The Journal's problem is said under the status.
	unwritten := hunting()
	unwritten.Journal.Problem = "Could not write the log."
	problem := labelWith(t, logScene(t, unwritten, logOf(nil, nil)), "Could not write the log.")
	assert.Equal(t, kit.DefaultTheme().Warn, problem.Color)

	// Rows: a table as high as its rows, a title over each column, and
	// the hint for what the panel offers.
	rows := logScene(t, hunting(), logOf(partyEntries(), nil))

	require.Len(t, rows.Lists, 1)
	list := &rows.Lists[0]

	assert.Equal(t, 2*logRowH, list.Rect.H, "a short log is as high as its rows")
	assert.Equal(t, logW-2*side, list.Rect.W)
	require.Len(t, list.Columns, 10)
	require.Len(t, list.Rows, 2)
	assert.Equal(t, []string{"Sep 30", "Windy Ridge", "58", "Bandit", "2–4ppl ▸", "30m", "≈360,000", "60,000", "15,000", "✎"}, list.Rows[0].Cells)
	assert.Equal(t, []string{"Sep 29", "Mushroom Meadow II", "57", "Bandit", "Solo", "25m", "37,030", "3,209", "1,337", "✎"}, list.Rows[1].Cells)
	assert.False(t, list.Rows[0].Selected)
	assert.Equal(t, -1, list.Hover)

	titles := logTitles()
	for i := range titles {
		title := kit.Label{}

		for j := range rows.Labels {
			if rows.Labels[j].Text == titles[i] {
				title = rows.Labels[j]
			}
		}

		require.Equal(t, titles[i], title.Text, "no title %s in %v", titles[i], labelTexts(rows))

		assert.Less(t, title.Rect.Bottom(), list.Rect.Y+0.01, "%s stands over the table", titles[i])
		assert.GreaterOrEqual(t, title.Rect.X, list.Rect.X+list.Columns[i].X-0.01, titles[i])
		assert.LessOrEqual(t, title.Rect.Right(), list.Rect.X+list.Columns[i].X+list.Columns[i].W+0.01, titles[i])
	}

	// Every cell fits its column but the map's, which takes what is left.
	fonts := testFonts(t)

	for i := range list.Rows {
		for j := range list.Columns {
			if j != logMapColumn {
				assert.LessOrEqual(t, fonts.Width(list.Font, list.Rows[i].Cells[j]), list.Columns[j].W+0.01, "row %d, column %d", i, j)
			}
		}
	}

	assert.Greater(t, list.Columns[logMapColumn].W, fonts.Width(list.Font, "Mushroom Meadow II"))
	assert.Contains(t, strings.Join(labelTexts(rows), " "), "Click a line to write a note about it")
	assert.ElementsMatch(t, []string{idDone, idSaveLog, "row:0", "row:1"}, rows.IDs())

	// A long log keeps to eight rows and scrolls, the offset in range.
	long := logOf(someEntries(40), nil)
	st := state{view: ViewLog, card: NewCard(hunting()), settings: entity.DefaultSettings(), log: long, offset: 1e9, hover: "row:39"}
	scrolled := Layout(fonts, kit.DefaultTheme(), &st)

	assert.Equal(t, logRows*logRowH, scrolled.Lists[0].Rect.H)
	assert.Equal(t, 32*logRowH, scrolled.Lists[0].Offset)
	assert.Equal(t, 39, scrolled.Lists[0].Hover)

	_, ok := scrolled.Find("row:39")
	assert.True(t, ok)

	_, ok = scrolled.Find("row:3")
	assert.False(t, ok, "a row scrolled out of sight cannot be clicked")

	// A long map name leaves the other columns their room.
	cols := scrolled.Lists[0].Columns
	assert.GreaterOrEqual(t, cols[logMapColumn].W, 84.0)
	assert.LessOrEqual(t, cols[len(cols)-1].X+cols[len(cols)-1].W, scrolled.Lists[0].Rect.W)
}

// Under the table: the selected line's note and its buttons, the field its
// map is renamed in, or the question before it is deleted.
func TestLogPanelSelection(t *testing.T) {
	open := map[logKey]bool{partyKey(): true}

	// A party row, open and selected.
	log := logOf(partyEntries(), open)
	log.picked, log.sel = true, 0
	log.noteField.SetText(oneLine(notesOf(log.lines[0].entries)))

	scene := logScene(t, hunting(), log)
	list := &scene.Lists[0]

	require.Len(t, list.Rows, 5)
	assert.True(t, list.Rows[0].Selected)
	assert.False(t, list.Rows[0].Quiet)
	assert.Equal(t, "2–4ppl ▾", list.Rows[0].Cells[4])

	for i := 1; i <= 3; i++ {
		assert.True(t, list.Rows[i].Quiet, "row %d is a party size of the row above", i)
		assert.Equal(t, "", list.Rows[i].Cells[1])
	}

	assert.False(t, list.Rows[4].Quiet)

	assert.Contains(t, labelTexts(scene), "Note for Sep 30 · Windy Ridge (kept on this computer only)")
	assert.ElementsMatch(t, []string{idDone, idSaveLog, "row:0", "row:1", "row:2", "row:3", "row:4", idNote, idNoteSave, idCopy, idRename, idDelete}, scene.IDs())
	assert.Equal(t, "Delete all 3 party sizes", buttonByID(t, scene, idDelete).Text)
	assert.Equal(t, "Copy line", buttonByID(t, scene, idCopy).Text)
	assert.Equal(t, "Rename map", buttonByID(t, scene, idRename).Text)

	require.Len(t, scene.Fields, 1)
	assert.Equal(t, "Two of us, both on the lower floor.", scene.Fields[0].Text())
	assert.Greater(t, scene.Fields[0].Rect.Y, list.Rect.Bottom())
	assert.Contains(t, strings.Join(labelTexts(scene), " "), "parties of 2, 3 and 4")
	assert.NotContains(t, strings.Join(labelTexts(scene), " "), "Items used",
		"potions that were not counted say nothing")
	assert.NotContains(t, strings.Join(labelTexts(scene), " "), textNoneCounted)

	// What the last thing done answered takes the hint's place.
	log.said = "Copied the 2ppl line. Open the row and pick a party size to copy another."
	said := strings.Join(labelTexts(logScene(t, hunting(), log)), " ")
	assert.Contains(t, said, "Copied the 2ppl line.")
	assert.NotContains(t, said, "parties of 2, 3 and 4")

	// One party size selected.
	log = logOf(partyEntries(), open)
	log.picked, log.sel = true, 2
	scene = logScene(t, hunting(), log)

	assert.Contains(t, labelTexts(scene), "Note for Sep 30 · Windy Ridge · 3ppl (kept on this computer only)")
	assert.Equal(t, "Delete entry", buttonByID(t, scene, idDelete).Text)

	// A line whose potions were counted says what it used, under the
	// buttons and over the hint; a party row says it for every size
	// together.
	potions := logOf(potionEntries(), open)
	potions.picked, potions.sel = true, 4
	scene = logScene(t, hunting(), potions)
	used := labelWith(t, scene, "Items used: ")
	assert.Equal(t, "Items used: Red Potion ×12", used.Text)
	assert.Greater(t, used.Rect.Y, buttonByID(t, scene, idCopy).Rect.Bottom())
	assert.Less(t, used.Rect.Y, labelWith(t, scene, "measured over").Rect.Y)

	// Its throwing stars, counted and none thrown, under the potions.
	stars := labelWith(t, scene, textStarsUsed)
	assert.Equal(t, "Throwing stars used: 0", stars.Text)
	assert.Equal(t, kit.DefaultTheme().Dim, stars.Color)
	assert.Greater(t, stars.Rect.Y, used.Rect.Y)
	assert.Less(t, stars.Rect.Y, labelWith(t, scene, "measured over").Rect.Y)

	potions.sel = 0
	scene = logScene(t, hunting(), potions)
	assert.Equal(t, "Items used: Blue Potion ×3 · Orange Potion ×7 · Red Potion ×24", labelWith(t, scene, "Items used: ").Text)
	assert.Equal(t, "Throwing stars used: 1,234", labelWith(t, scene, textStarsUsed).Text, "the party row: the sizes that counted them")

	potions.sel = 1
	scene = logScene(t, hunting(), potions)
	assert.NotContains(t, strings.Join(labelTexts(scene), " "), "Items used",
		"the party of two's potions were not counted")
	assert.NotContains(t, strings.Join(labelTexts(scene), " "), textStarsUsed, "nor its stars")

	potions.sel, potions.mode = 4, logRename
	scene = logScene(t, hunting(), potions)
	assert.NotContains(t, strings.Join(labelTexts(scene), " "), "Items used", "renaming shows no potions")

	potions.mode = logDelete
	scene = logScene(t, hunting(), potions)
	assert.NotContains(t, strings.Join(labelTexts(scene), " "), "Items used", "deleting shows no potions")

	// Renaming: the field with the name, Rename and Cancel; no note field.
	log.mode = logRename
	log.nameField.SetText("Windy Ridge")
	log.nameField.Focus()
	scene = logScene(t, hunting(), log)

	assert.ElementsMatch(t, []string{idDone, idSaveLog, "row:0", "row:1", "row:2", "row:3", "row:4", idMapName, idRenameOK, idCancel}, scene.IDs())
	require.Len(t, scene.Fields, 1)
	assert.Equal(t, "Windy Ridge", scene.Fields[0].Text())
	assert.True(t, scene.Fields[0].Focused())
	assert.Contains(t, labelTexts(scene), "Map name")
	assert.Equal(t, kit.ButtonPrimary, buttonByID(t, scene, idRenameOK).Kind)

	// The question before a delete: Delete and Cancel, nothing else to do
	// with the line.
	log.mode = logDelete
	log.sel = 0
	scene = logScene(t, hunting(), log)

	assert.ElementsMatch(t, []string{idDone, idSaveLog, "row:0", "row:1", "row:2", "row:3", "row:4", idDeleteOK, idCancel}, scene.IDs())
	assert.Empty(t, scene.Fields)
	assert.Contains(t, strings.Join(labelTexts(scene), " "), "Delete these 3 log entries? The notes on them will be deleted too.")

	// A selection that is no row of the table is no selection.
	log.sel, log.mode = 99, logBrowse
	scene = logScene(t, hunting(), log)
	assert.NotContains(t, scene.IDs(), idNote)
	assert.Contains(t, strings.Join(labelTexts(scene), " "), "Click a line to write a note about it")

	// A log that could not be read keeps its rows and says so.
	log = logOf(partyEntries(), nil)
	log.problem = "Could not read the log: no such table. Close the log and open it again to try once more."
	scene = logScene(t, hunting(), log)

	require.Len(t, scene.Lists, 1)
	assert.Len(t, scene.Lists[0].Rows, 2)
	assert.Equal(t, kit.DefaultTheme().Warn, labelWith(t, scene, "Could not read the log").Color)
}

// The settings' potions section: the switch shows the setting, and the
// prices are a button away.
func TestSettingsPotionsSection(t *testing.T) {
	st := state{view: ViewSettings, card: NewCard(tracking()), settings: entity.DefaultSettings()}
	scene := Layout(testFonts(t), kit.DefaultTheme(), &st)

	assert.Subset(t, labelTexts(scene), []string{"QUICK SLOT ITEMS", "Count items used and what they cost", "What each item costs you"})
	assert.True(t, toggleByID(t, scene, idPotions).On)
	assert.Equal(t, "Prices", buttonByID(t, scene, idPrices).Text)
	assert.Greater(t, toggleByID(t, scene, idPotions).Rect.Y, toggleByID(t, scene, idNoReset).Rect.Bottom(), "under the other settings")
	assert.Less(t, buttonByID(t, scene, idPrices).Rect.Bottom(), buttonByID(t, scene, idLog).Rect.Y, "over the doors to the panels")

	st.settings.PotionsOn = false
	assert.False(t, toggleByID(t, Layout(testFonts(t), kit.DefaultTheme(), &st), idPotions).On)
}

// The settings' throwing stars section: one switch, on by default, under
// the potions.
func TestSettingsStarsSection(t *testing.T) {
	st := state{view: ViewSettings, card: NewCard(tracking()), settings: entity.DefaultSettings()}
	scene := Layout(testFonts(t), kit.DefaultTheme(), &st)

	assert.Subset(t, labelTexts(scene), []string{"THROWING STARS", "Count throwing stars used"})
	assert.True(t, toggleByID(t, scene, idStars).On)
	assert.Greater(t, toggleByID(t, scene, idStars).Rect.Y, buttonByID(t, scene, idPrices).Rect.Bottom(), "under the potions")
	assert.Less(t, toggleByID(t, scene, idStars).Rect.Bottom(), toggleByID(t, scene, idHotkeysOn).Rect.Y, "over the hotkeys")

	st.settings.StarsOn = false
	assert.False(t, toggleByID(t, Layout(testFonts(t), kit.DefaultTheme(), &st), idStars).On)
}

// The price editor: a row for each item with its default price and a field
// for the player's own, ten at a time, scrolled by whole rows.
func TestPricesPanelLayout(t *testing.T) {
	fonts := testFonts(t)
	st := state{view: ViewPrices, card: NewCard(tracking()), settings: entity.DefaultSettings(), prices: somePrices(4)}

	scene := Layout(fonts, kit.DefaultTheme(), &st)
	assert.Equal(t, panelW, scene.W)
	assert.Equal(t, "Back", buttonByID(t, scene, idDone).Text)
	assert.Subset(t, labelTexts(scene), []string{"Item prices", "ITEM", "DEFAULT", "YOUR PRICE", "Red Potion 0", "—", "no NPC"})
	assert.ElementsMatch(t, []string{idDone, "price:0", "price:1", "price:2", "price:3"}, scene.IDs())
	require.Len(t, scene.Fields, 4)
	assert.Equal(t, "", scene.Fields[0].Text())
	assert.Equal(t, "1,200", scene.Fields[1].Text())
	assert.Contains(t, labelTexts(scene), "9,999,999", "a shipped price")

	// Fifty-one items: ten rows, the first ones, then the last ones when
	// scrolled to the end.
	st.prices = somePrices(51)
	scene = Layout(fonts, kit.DefaultTheme(), &st)
	require.Len(t, scene.Fields, priceRows)
	assert.Equal(t, "price:0", scene.Fields[0].ID)

	st.offset = 1e9
	scene = Layout(fonts, kit.DefaultTheme(), &st)
	require.Len(t, scene.Fields, priceRows)
	assert.Equal(t, "price:41", scene.Fields[0].ID)
	assert.Equal(t, "price:50", scene.Fields[priceRows-1].ID)

	// Part of a row scrolled is a whole row, or none.
	st.offset = 2.4 * priceRowH
	assert.Equal(t, "price:2", Layout(fonts, kit.DefaultTheme(), &st).Fields[0].ID)

	st.offset = 2.6 * priceRowH
	assert.Equal(t, "price:3", Layout(fonts, kit.DefaultTheme(), &st).Fields[0].ID)

	// Nothing to price says so.
	st.prices = nil
	scene = Layout(fonts, kit.DefaultTheme(), &st)
	assert.Contains(t, strings.Join(labelTexts(scene), " "), "The list of items could not be read")
	assert.Equal(t, []string{idDone}, scene.IDs())
}
