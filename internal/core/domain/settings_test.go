package domain

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// fakeDatabase is a ports.Database kept in memory: the settings in a map
// and the entries in a slice.
type fakeDatabase struct {
	kv      map[string]string
	entries []entity.Entry

	// err, when set, is what every call answers.
	err error
	// failKey, when set, makes SetSetting fail for that key only.
	failKey string

	gets []string
	sets []string

	aliases map[string]string
}

func newFakeDatabase() *fakeDatabase {
	return &fakeDatabase{kv: map[string]string{}}
}

func (f *fakeDatabase) Aliases(context.Context) (map[string]string, error) {
	out := make(map[string]string, len(f.aliases))
	for name, shown := range f.aliases {
		out[name] = shown
	}

	return out, f.err
}

func (f *fakeDatabase) SetAlias(_ context.Context, name, shown string) error {
	if f.aliases == nil {
		f.aliases = map[string]string{}
	}

	f.aliases[name] = shown

	return f.err
}

func (f *fakeDatabase) NewTransactionAdapter(context.Context) (ports.DatabaseTx, error) {
	return nil, &valobj.ErrUnsupported{Feature: "transactions in the fake database"}
}

func (f *fakeDatabase) Entries(context.Context) ([]entity.Entry, error) {
	return f.entries, f.err
}

func (f *fakeDatabase) SaveEntry(_ context.Context, e *entity.Entry) error {
	if e.ID == 0 {
		e.ID = int64(len(f.entries) + 1)
	}

	f.entries = append(f.entries, *e)

	return f.err
}

func (f *fakeDatabase) DeleteEntry(context.Context, int64) error {
	return f.err
}

func (f *fakeDatabase) GetSetting(_ context.Context, key string) (string, error) {
	f.gets = append(f.gets, key)

	if f.err != nil {
		return "", f.err
	}

	value, ok := f.kv[key]
	if !ok {
		return "", &valobj.ErrNoSetting{Key: key}
	}

	return value, nil
}

func (f *fakeDatabase) SetSetting(_ context.Context, key, value string) error {
	f.sets = append(f.sets, key)

	if f.err != nil {
		return f.err
	}

	if len(f.failKey) != 0 && key == f.failKey {
		return &valobj.ErrPlatform{Op: "write " + key}
	}

	f.kv[key] = value

	return nil
}

func (f *fakeDatabase) Backup(context.Context) error {
	return f.err
}

func (f *fakeDatabase) Close() error {
	return f.err
}

func TestSettingsIsThePort(t *testing.T) {
	var settings ports.Settings = NewSettings(DefaultRules(), newFakeDatabase())

	assert.NotNil(t, settings)
}

// An empty database gives the defaults, and asks for every key.
func TestSettingsLoadDefaults(t *testing.T) {
	db := newFakeDatabase()

	got, err := NewSettings(DefaultRules(), db).Load(context.Background())
	require.NoError(t, err)

	assert.Equal(t, entity.DefaultSettings(), *got)
	assert.Equal(t, 15, got.GapSeconds)
	assert.Equal(t, 95, got.Opacity)
	assert.Equal(t, 100, got.UIScale)
	assert.False(t, got.LogOpen)
	assert.False(t, got.Placed)
	assert.False(t, got.HasArea())
	assert.Equal(t, entity.DefaultHotkeys(), got.Hotkeys)
	assert.True(t, got.StarsOn, "throwing stars are counted unless switched off")
	assert.Len(t, db.gets, 14)

	// The default gap is the session rule's.
	rules := DefaultRules()
	rules.Session.GapSeconds = 25

	got, err = NewSettings(rules, db).Load(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 25, got.GapSeconds)
}

func TestSettingsRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := newFakeDatabase()
	settings := NewSettings(DefaultRules(), db)

	want := entity.Settings{
		GapSeconds:   45,
		NoReset:      true,
		Opacity:      70,
		UIScale:      125,
		X:            -1200,
		Y:            340,
		Placed:       true,
		ClickThrough: true,
		LogOpen:      true,
		GameOwner:    "MapleStory Classic World",
		AreaX:        1200,
		AreaY:        1480,
		AreaW:        400,
		AreaH:        44,
		HotkeysOn:    false,
		Hotkeys: map[entity.HotkeyAction]string{
			entity.HotkeyStart: "F5", entity.HotkeySave: "Ctrl+S", entity.HotkeyReset: "Ctrl+Option+R", entity.HotkeySkip: "",
			entity.HotkeyLog: "Shift+4", entity.HotkeyNoReset: "Shift+N", entity.HotkeyClickThrough: "Ctrl+Shift+5",
		},
		PotionsOn:    false,
		PotionPrices: map[string]int64{"Red Potion": 50, "Blue Potion": 220},
		StarsOn:      false,
	}

	require.NoError(t, settings.Save(ctx, &want))

	got, err := settings.Load(ctx)
	require.NoError(t, err)
	assert.Equal(t, want, *got)

	// What is stored is plain text, one key per setting.
	assert.Equal(t, "45", db.kv["gap_seconds"])
	assert.Equal(t, "70", db.kv["opacity"])
	assert.Equal(t, "125", db.kv["ui_scale"])
	assert.Equal(t, "-1200,340", db.kv["position"])
	assert.Equal(t, "1", db.kv["log_open"])
	assert.Equal(t, "1", db.kv["click_through"])
	assert.Equal(t, "MapleStory Classic World", db.kv["game_owner"])
	assert.Equal(t, "1200,1480,400,44", db.kv["exp_area"])
	assert.JSONEq(t, `{"Red Potion":50,"Blue Potion":220}`, db.kv["potion_prices"])
	assert.JSONEq(t, `{"start":"F5","save_log":"Ctrl+S","reset":"Ctrl+Option+R","skip":"","compact":"Shift+4","no_reset":"Shift+N","click_through":"Ctrl+Shift+5"}`,
		db.kv["hotkeys"])
	assert.Equal(t, "0", db.kv["stars_on"])
	assert.Len(t, db.kv, 14)

	// The defaults round-trip too: never placed, no area, no prices.
	defaults := entity.DefaultSettings()
	require.NoError(t, settings.Save(ctx, &defaults))

	got, err = settings.Load(ctx)
	require.NoError(t, err)
	assert.Equal(t, defaults, *got)
	assert.Equal(t, "", db.kv["position"])
	assert.Equal(t, "", db.kv["exp_area"])

	// Saving does not hand the caller's map to anyone, and nil prices are
	// stored as none.
	bare := entity.DefaultSettings()
	bare.PotionPrices = nil
	require.NoError(t, settings.Save(ctx, &bare))
	assert.Equal(t, "{}", db.kv["potion_prices"])
}

// A damaged or unknown value costs only its own setting: that field is the
// default, every other one is what was stored.
func TestSettingsDamagedValuesFallBackFieldByField(t *testing.T) {
	tests := []struct {
		key   string
		value string
	}{
		{"gap_seconds", "soon"},
		{"gap_seconds", "0"},
		{"gap_seconds", "3601"},
		{"gap_seconds", ""},
		{"no_reset", "yes"},
		{"opacity", "59"},
		{"opacity", "101"},
		{"opacity", "solid"},
		{"ui_scale", "105"},
		{"ui_scale", "big"},
		{"position", "12"},
		{"position", "12,x"},
		{"position", "1,2,3"},
		{"position", "100001,5"},
		{"click_through", "true"},
		{"log_open", ""},
		{"log_open", "open"},
		{"game_owner", "two\nlines"},
		{"exp_area", "1,2,3"},
		{"exp_area", "1,2,0,4"},
		{"exp_area", "-1,2,3,4"},
		{"exp_area", "1,2,3,999999"},
		{"hotkeys_on", "on"},
		{"potions_on", "off"},
		{"stars_on", "no"},
		{"potion_prices", "{"},
		{"potion_prices", "null"},
		{"potion_prices", `{"Red Potion":-5}`},
		{"potion_prices", `{"":5}`},
		{"potion_prices", `["Red Potion"]`},
		{"hotkeys", "{"},
		{"hotkeys", "null"},
		{"hotkeys", `["Shift+1"]`},
	}

	stored := entity.Settings{
		GapSeconds: 45, NoReset: true, Opacity: 70, UIScale: 125,
		X: 30, Y: 40, Placed: true, ClickThrough: true, LogOpen: true, GameOwner: "Some Client",
		AreaX: 1, AreaY: 2, AreaW: 3, AreaH: 4, HotkeysOn: false, PotionsOn: false, PotionPrices: map[string]int64{"Red Potion": 50},
		StarsOn: false,
		Hotkeys: map[entity.HotkeyAction]string{
			entity.HotkeyStart: "F1", entity.HotkeySave: "", entity.HotkeyReset: "", entity.HotkeySkip: "", entity.HotkeyLog: "",
			entity.HotkeyNoReset: "", entity.HotkeyClickThrough: "F2",
		},
	}
	defaults := entity.DefaultSettings()

	// What each key holds, to put the default back for the damaged one.
	reset := map[string]func(s *entity.Settings){
		"gap_seconds":   func(s *entity.Settings) { s.GapSeconds = defaults.GapSeconds },
		"no_reset":      func(s *entity.Settings) { s.NoReset = defaults.NoReset },
		"opacity":       func(s *entity.Settings) { s.Opacity = defaults.Opacity },
		"ui_scale":      func(s *entity.Settings) { s.UIScale = defaults.UIScale },
		"position":      func(s *entity.Settings) { s.X, s.Y, s.Placed = 0, 0, false },
		"click_through": func(s *entity.Settings) { s.ClickThrough = defaults.ClickThrough },
		"log_open":      func(s *entity.Settings) { s.LogOpen = defaults.LogOpen },
		"game_owner":    func(s *entity.Settings) { s.GameOwner = "" },
		"exp_area":      func(s *entity.Settings) { s.AreaX, s.AreaY, s.AreaW, s.AreaH = 0, 0, 0, 0 },
		"hotkeys_on":    func(s *entity.Settings) { s.HotkeysOn = defaults.HotkeysOn },
		"potions_on":    func(s *entity.Settings) { s.PotionsOn = defaults.PotionsOn },
		"stars_on":      func(s *entity.Settings) { s.StarsOn = defaults.StarsOn },
		"potion_prices": func(s *entity.Settings) { s.PotionPrices = map[string]int64{} },
		"hotkeys":       func(s *entity.Settings) { s.Hotkeys = entity.DefaultHotkeys() },
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.key+"="+tt.value, func(t *testing.T) {
			ctx := context.Background()
			db := newFakeDatabase()
			settings := NewSettings(DefaultRules(), db)

			require.NoError(t, settings.Save(ctx, &stored))

			db.kv[tt.key] = tt.value

			got, err := settings.Load(ctx)
			require.NoError(t, err)

			want := stored
			want.PotionPrices = map[string]int64{"Red Potion": 50}
			want.Hotkeys = maps.Clone(stored.Hotkeys)
			reset[tt.key](&want)

			assert.Equal(t, want, *got)
		})
	}

	// A key msct does not know is left alone and harms nothing: one from a
	// later version, and the ones the overlay had before it docked on the
	// game (its shapes, the details and "always on top").
	db := newFakeDatabase()
	db.kv["from_a_later_version"] = "42"
	db.kv["shape"], db.kv["compact_shape"], db.kv["details"], db.kv["topmost"] = "bar", "wide", "1", "0"

	got, err := NewSettings(DefaultRules(), db).Load(context.Background())
	require.NoError(t, err)
	assert.Equal(t, defaults, *got)
}

// A value that is not allowed is refused before anything is written.
func TestSettingsSaveRefusesWhatItCouldNotLoad(t *testing.T) {
	tests := []struct {
		name   string
		key    string
		change func(s *entity.Settings)
	}{
		{"gap too long", "gap_seconds", func(s *entity.Settings) { s.GapSeconds = 5000 }},
		{"gap of nothing", "gap_seconds", func(s *entity.Settings) { s.GapSeconds = 0 }},
		{"too see-through", "opacity", func(s *entity.Settings) { s.Opacity = 20 }},
		{"a size that is not offered", "ui_scale", func(s *entity.Settings) { s.UIScale = 95 }},
		{"a place off the map", "position", func(s *entity.Settings) { s.X, s.Placed = 5_000_000, true }},
		{"a price below zero", "potion_prices", func(s *entity.Settings) { s.PotionPrices = map[string]int64{"Red Potion": -1} }},
		{"a plain letter is no hotkey", "hotkeys", func(s *entity.Settings) { s.Hotkeys[entity.HotkeyStart] = "K" }},
		{"a key msct does not take", "hotkeys", func(s *entity.Settings) { s.Hotkeys[entity.HotkeyReset] = "Cmd+R" }},
		{"one key for two actions", "hotkeys", func(s *entity.Settings) { s.Hotkeys[entity.HotkeyNoReset] = "Shift+1" }},
		{"the same key written another way", "hotkeys", func(s *entity.Settings) {
			s.Hotkeys[entity.HotkeyStart], s.Hotkeys[entity.HotkeyReset] = "Ctrl+Shift+1", "Shift+Ctrl+1"
		}},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			db := newFakeDatabase()
			s := entity.DefaultSettings()
			tt.change(&s)

			var bad *valobj.ErrBadSetting

			require.ErrorAs(t, NewSettings(DefaultRules(), db).Save(context.Background(), &s), &bad)
			assert.Equal(t, tt.key, bad.Key)
			assert.Contains(t, bad.Error(), tt.key)
			assert.Empty(t, db.sets, "nothing is written")
		})
	}
}

// A damaged hotkey costs only its own action: that action gets its
// default, and a key an earlier action already has is taken from the later
// one. An action with nothing stored gets its default only where no stored
// key has it.
func TestSettingsHotkeysFallBackActionByAction(t *testing.T) {
	tests := []struct {
		name   string
		stored string
		want   map[entity.HotkeyAction]string
	}{
		{
			name:   "every action kept, the modifiers put in their usual order",
			stored: `{"start":"Shift+Ctrl+1","save_log":"F4","reset":"","skip":"F3","compact":"Option+C","no_reset":"Shift+N","click_through":"Shift+5"}`,
			want: map[entity.HotkeyAction]string{
				entity.HotkeyStart: "Ctrl+Shift+1", entity.HotkeySave: "F4", entity.HotkeyReset: "", entity.HotkeySkip: "F3",
				entity.HotkeyLog: "Option+C", entity.HotkeyNoReset: "Shift+N", entity.HotkeyClickThrough: "Shift+5",
			},
		},
		{
			name:   "a missing action and a damaged one get their defaults where free, an unknown one is dropped",
			stored: `{"start":"Shift+X+1","save_log":"Shift+2","reset":"Shift+3","skip":"Shift+4","later_action":"F9"}`,
			want:   entity.DefaultHotkeys(),
		},
		{
			name:   "a damaged key is no old default: the rest are kept, Save's default is taken",
			stored: `{"start":"Shift+X+1","reset":"Shift+2","skip":"Shift+3","compact":"Shift+4"}`,
			want: map[entity.HotkeyAction]string{
				entity.HotkeyStart: "Shift+1", entity.HotkeySave: "", entity.HotkeyReset: "Shift+2", entity.HotkeySkip: "Shift+3",
				entity.HotkeyLog: "Shift+4", entity.HotkeyNoReset: "", entity.HotkeyClickThrough: "Shift+6",
			},
		},
		{
			name:   "a default that another action already has is not given twice",
			stored: `{"start":"Shift+5","save_log":"Shift+2","reset":"Shift+3","skip":"Shift+4","compact":"Shift+6","no_reset":"","click_through":"nonsense"}`,
			want: map[entity.HotkeyAction]string{
				entity.HotkeyStart: "Shift+5", entity.HotkeySave: "Shift+2", entity.HotkeyReset: "Shift+3", entity.HotkeySkip: "Shift+4",
				entity.HotkeyLog: "Shift+6", entity.HotkeyNoReset: "", entity.HotkeyClickThrough: "",
			},
		},
		{
			name:   "a key typed into the store twice goes to the first action, Save before Reset",
			stored: `{"start":"Shift+1","save_log":"F7","reset":"F7","skip":"Shift+4","compact":"Shift+5","no_reset":"","click_through":"Shift+6"}`,
			want: map[entity.HotkeyAction]string{
				entity.HotkeyStart: "Shift+1", entity.HotkeySave: "F7", entity.HotkeyReset: "", entity.HotkeySkip: "Shift+4",
				entity.HotkeyLog: "Shift+5", entity.HotkeyNoReset: "", entity.HotkeyClickThrough: "Shift+6",
			},
		},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			db := newFakeDatabase()
			db.kv["hotkeys"] = tt.stored

			got, err := NewSettings(DefaultRules(), db).Load(context.Background())
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Hotkeys)

			// What was loaded can be stored again.
			require.NoError(t, NewSettings(DefaultRules(), db).Save(context.Background(), got))
		})
	}
}

// Keys stored before "Save to log" had one: the old defaults, whole or in
// part, move to today's; keys the user changed are all kept, a key switched
// off stays off, and Save gets its default only where it is free.
func TestSettingsHotkeysMoveFromTheOldDefaults(t *testing.T) {
	custom := func(changes map[entity.HotkeyAction]string) map[entity.HotkeyAction]string {
		out := entity.LegacyDefaultHotkeys()
		out[entity.HotkeySave] = ""

		for action, key := range changes {
			out[action] = key
		}

		return out
	}

	tests := []struct {
		name   string
		stored string
		want   map[entity.HotkeyAction]string
	}{
		{
			name:   "the old defaults, every action",
			stored: `{"start":"Shift+1","reset":"Shift+2","skip":"Shift+3","compact":"Shift+4","no_reset":"","click_through":"Shift+5"}`,
			want:   entity.DefaultHotkeys(),
		},
		{
			name:   "the old defaults from before click-through had a key",
			stored: `{"start":"Shift+1","reset":"Shift+2","skip":"Shift+3","compact":"Shift+4","no_reset":""}`,
			want:   entity.DefaultHotkeys(),
		},
		{
			name:   "the old defaults, with an action msct does not know",
			stored: `{"start":"Shift+1","reset":"Shift+2","skip":"Shift+3","compact":"Shift+4","no_reset":"","click_through":"Shift+5","later_action":"F9"}`,
			want:   entity.DefaultHotkeys(),
		},
		{
			name:   "one key changed: every stored key kept, Shift+2 is Reset's",
			stored: `{"start":"Shift+1","reset":"Shift+2","skip":"Shift+3","compact":"Ctrl+L","no_reset":"","click_through":"Shift+5"}`,
			want:   custom(map[entity.HotkeyAction]string{entity.HotkeyLog: "Ctrl+L"}),
		},
		{
			name:   "a key switched off stays off",
			stored: `{"start":"Shift+1","reset":"","skip":"Shift+3","compact":"Shift+4","no_reset":"","click_through":"Shift+5"}`,
			want:   custom(map[entity.HotkeyAction]string{entity.HotkeyReset: "", entity.HotkeySave: "Shift+2"}),
		},
		{
			name:   "Reset moved: Save gets the free Shift+2",
			stored: `{"start":"Shift+1","reset":"F8","skip":"Shift+3","compact":"Shift+4","no_reset":"","click_through":"Shift+5"}`,
			want:   custom(map[entity.HotkeyAction]string{entity.HotkeyReset: "F8", entity.HotkeySave: "Shift+2"}),
		},
		{
			name:   "a stored Save key is kept, and the rest with it",
			stored: `{"start":"Shift+1","save_log":"","reset":"Shift+2","skip":"Shift+3","compact":"Shift+4","no_reset":"","click_through":"Shift+5"}`,
			want:   custom(nil),
		},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			db := newFakeDatabase()
			db.kv["hotkeys"] = tt.stored

			got, err := NewSettings(DefaultRules(), db).Load(context.Background())
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Hotkeys)

			// Stored again, the keys load as they are: with Save written, they
			// are never taken for the old defaults again.
			require.NoError(t, NewSettings(DefaultRules(), db).Save(context.Background(), got))

			again, err := NewSettings(DefaultRules(), db).Load(context.Background())
			require.NoError(t, err)
			assert.Equal(t, tt.want, again.Hotkeys)
		})
	}

	// No store at all: today's defaults.
	got, err := NewSettings(DefaultRules(), newFakeDatabase()).Load(context.Background())
	require.NoError(t, err)
	assert.Equal(t, entity.DefaultHotkeys(), got.Hotkeys)
	assert.Equal(t, map[entity.HotkeyAction]string{
		entity.HotkeyStart: "Shift+1", entity.HotkeySave: "Shift+2", entity.HotkeyReset: "Shift+3", entity.HotkeySkip: "Shift+4",
		entity.HotkeyLog: "Shift+5", entity.HotkeyNoReset: "", entity.HotkeyClickThrough: "Shift+6",
	}, got.Hotkeys)
}

func TestSettingsPassDatabaseErrorsOn(t *testing.T) {
	ctx := context.Background()
	db := newFakeDatabase()
	db.err = &valobj.ErrPlatform{Op: "database"}
	settings := NewSettings(DefaultRules(), db)

	_, err := settings.Load(ctx)
	assert.Same(t, db.err, err)

	defaults := entity.DefaultSettings()
	assert.Same(t, db.err, settings.Save(ctx, &defaults))

	// A write that fails half way comes back too.
	db.err, db.failKey = nil, "opacity"

	var platform *valobj.ErrPlatform

	require.ErrorAs(t, settings.Save(ctx, &defaults), &platform)
	assert.Equal(t, "write opacity", platform.Op)
}

func TestUIScales(t *testing.T) {
	assert.Contains(t, entity.UIScales(), 100)
}

// The log hotkey took the compact shape's place and its stored name: a key
// the user chose for the compact shape is the log hotkey's now.
func TestSettingsTheCompactKeyIsTheLogKey(t *testing.T) {
	db := newFakeDatabase()
	db.kv["hotkeys"] = `{"start":"Shift+1","reset":"Shift+2","skip":"Shift+3","compact":"Ctrl+L","no_reset":"","click_through":"Shift+5"}`

	got, err := NewSettings(DefaultRules(), db).Load(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "Ctrl+L", got.Hotkeys[entity.HotkeyLog])

	require.NoError(t, NewSettings(DefaultRules(), db).Save(context.Background(), got))
	assert.Contains(t, db.kv["hotkeys"], `"compact":"Ctrl+L"`)
}

func TestLogbook(t *testing.T) {
	ctx := context.Background()
	db := newFakeDatabase()

	var logbook ports.Logbook = NewLogbook(DefaultRules(), db)

	entries, err := logbook.Entries(ctx)
	require.NoError(t, err)
	assert.Empty(t, entries)

	db.entries = []entity.Entry{
		{ID: 1, Date: "2026-10-08", Map: "Rocky Road II", Level: 27, Job: "Bandit", Party: 1, Exp: 6429, Seconds: 1500, Mesos: 1338, MesosSeconds: 1500, Updated: time.Unix(0, 0)},
		{ID: 2, Date: "2026-12-11", Map: "Ant Tunnel", Level: 0, Party: 4, Exp: 100000, Seconds: 3900},
		{ID: 3, Date: "not a day", Map: "Somewhere", Level: 30, Party: 2},
	}

	entries, err = logbook.Entries(ctx)
	require.NoError(t, err)
	assert.Len(t, entries, 3)

	tests := []struct {
		id   int64
		want string
	}{
		// A whole line, every field known; no potions, so the net is the mesos.
		{1, "Oct 8th, 2026 - Rocky Road II - Lv 27 - Bandit - Solo - 15,430exp/hr - 3,211mesos/hr - 1,338net - 25 min"},
		{2, "Dec 11th, 2026 - Ant Tunnel - Lv ? - 4ppl party - 92,308exp/hr - ?mesos/hr - 1 h 05 min"},
		{3, "not a day - Somewhere - Lv 30 - 2ppl party - 0exp/hr - ?mesos/hr - 0 min"},
	}

	for i := range tests {
		line, err := logbook.Line(ctx, tests[i].id)
		require.NoError(t, err)
		assert.Equal(t, tests[i].want, line)
	}

	var missing *valobj.ErrNoEntry

	_, err = logbook.Line(ctx, 99)
	require.ErrorAs(t, err, &missing)
	assert.Equal(t, int64(99), missing.ID)

	db.err = &valobj.ErrPlatform{Op: "database"}
	_, err = logbook.Line(ctx, 1)
	assert.Same(t, db.err, err)

	assert.Equal(t, "1st", ordinal(1))
	assert.Equal(t, "2nd", ordinal(2))
	assert.Equal(t, "23rd", ordinal(23))
	assert.Equal(t, "11th", ordinal(11))
	assert.Equal(t, "12th", ordinal(12))
	assert.Equal(t, "21st", ordinal(21))
	assert.Equal(t, "-1,234,567", groupDigits(-1234567))
	assert.Equal(t, "999", groupDigits(999))
}
