package windowmatch

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

const ownPID int32 = 4242

// window builds a 1366x796 window on screen, the size of the owner's game.
func window(id uint32, owner, title string, layer int) entity.Window {
	return entity.Window{ID: id, PID: 100, Owner: owner, Title: title, Layer: layer, Width: 1366, Height: 796, OnScreen: true}
}

func sized(w entity.Window, width, height float64) entity.Window {
	w.Width, w.Height = width, height

	return w
}

func hidden(w entity.Window) entity.Window {
	w.OnScreen = false

	return w
}

func ownedBy(w entity.Window, pid int32) entity.Window {
	w.PID = pid

	return w
}

func TestJudge(t *testing.T) {
	tests := []struct {
		name   string
		window entity.Window
		ok     bool
		reason string
	}{
		{
			"Nexon's client as measured: layer 26, above the menu bar",
			window(670, "MapleStory Classic World", "MapleStory", 26), true, "owner contains 'maplestory'",
		},
		{
			"the same without Screen Recording: no title",
			window(670, "MapleStory Classic World", "", 26), true, "owner contains 'maplestory'",
		},
		{
			"an owner match on the highest layer allowed",
			window(1, "MapleStory", "", 100), true, "owner contains 'maplestory'",
		},
		{
			"an owner match on the pop-up menu layer",
			window(1, "MapleStory", "", 101), false, "owner contains 'maplestory' but layer is above 100",
		},
		{
			"spaces and case do not matter in the owner",
			window(1, "Maple Story Worlds", "", 0), true, "owner contains 'maplestory'",
		},
		{
			"a notes app with the game in a window's title",
			window(1, "Obsidian", "Maplestory Classic Market - Notes", 0), false, titleOnly("maplestory"),
		},
		{
			"a Windows layer that shows the game only in its title: Pick window takes it",
			window(1, "wine64-preloader", "MapleStory", 0), false, titleOnly("maplestory"),
		},
		{
			"a browser tab about the game",
			window(1, "Google Chrome", "MapleStory Classic - Wiki", 0), false, "owner 'Google Chrome' is on the deny-list",
		},
		{
			"the deny-list is the whole owner name, not a part of it",
			window(1, "MapleStory Launcher Helper", "", 0), true, "owner contains 'maplestory'",
		},
		{
			"Nexon's launcher, hidden in the menu bar",
			sized(window(73, "MapleStory Launcher", "Nexon Global Launcher", 0), 1024, 720), false,
			"owner 'MapleStory Launcher' is on the deny-list",
		},
		{
			"a layer below zero",
			window(1, "MapleStory", "", -1), false, "layer below 0",
		},
		{
			"msct's own window",
			ownedBy(window(1, "msct", "MapleStory overlay", 3), ownPID), false, "msct's own window",
		},
		{
			"the client's menu-bar-sized helper window",
			sized(window(662, "MapleStory Classic World", "", 0), 1800, 39), false,
			"owner contains 'maplestory' but the window is smaller than 100x100",
		},
		{
			"something else entirely",
			window(1, "Alacritty", "zsh", 0), false, "neither owner nor title matches",
		},
	}

	match := valobj.DefaultWindowMatch()

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			got := judge(&tt.window, &match, ownPID)
			assert.Equal(t, tt.ok, got.ok)
			assert.Equal(t, tt.reason, got.reason)
		})
	}
}

// A rule with TitleMaxLayer set takes a window by its title too, below the
// always-on-top layer and minus the deny-list. msct's default does not
// (TestJudge).
func TestJudgeByTitle(t *testing.T) {
	tests := []struct {
		name   string
		window entity.Window
		ok     bool
		reason string
	}{
		{
			"a Windows layer shows the game by its title",
			window(1, "wine64-preloader", "MapleStory", 0), true, "title contains 'maplestory'",
		},
		{
			"a title match on an always-on-top layer",
			window(1, "CrossOver", "Maple Story", 19), true, "title contains 'maplestory'",
		},
		{
			"a title match above always-on-top",
			window(1, "CrossOver", "MapleStory", 20), false, "title contains 'maplestory' but layer is above 19",
		},
		{
			"the deny-list is the whole owner name, not a part of it",
			window(1, "Codex", "MapleStory", 0), true, "title contains 'maplestory'",
		},
		{
			"a 1x1 window matched by title",
			sized(window(1, "wine64-preloader", "MapleStory", 0), 1, 1), false,
			"title contains 'maplestory' but the window is smaller than 100x100",
		},
		{
			"a browser tab about the game",
			window(1, "Google Chrome", "MapleStory Classic - Wiki", 0), false, "owner 'Google Chrome' is on the deny-list",
		},
	}

	match := valobj.DefaultWindowMatch()
	match.TitleMaxLayer = valobj.LayerTopmost

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			got := judge(&tt.window, &match, ownPID)
			assert.Equal(t, tt.ok, got.ok)
			assert.Equal(t, tt.reason, got.reason)
		})
	}
}

func TestJudgeByID(t *testing.T) {
	match := valobj.DefaultWindowMatch()
	match.ID = 7

	picked := sized(window(7, "Alacritty", "zsh", 500), 10, 10)
	got := judge(&picked, &match, ownPID)
	assert.True(t, got.ok)
	assert.Equal(t, "picked by window id", got.reason)

	game := window(670, "MapleStory Classic World", "MapleStory", 26)
	got = judge(&game, &match, ownPID)
	assert.False(t, got.ok)
	assert.Equal(t, "not the picked window id", got.reason)

	// A window named like the game only in its title, picked: it is the
	// game, and the game itself is not.
	match.ID = 44
	notes := window(44, "Obsidian", "Maplestory Classic Market - Notes", 0)
	at, ok := Pick([]entity.Window{game, notes}, &match, ownPID)
	require.True(t, ok)
	assert.Equal(t, 1, at)
}

func TestJudgeWithACustomRule(t *testing.T) {
	match := valobj.WindowMatch{
		Contains:      []string{"", "Maple Legends"},
		Deny:          []string{"Preview"},
		OwnerMaxLayer: 0,
		TitleMaxLayer: 0,
	}

	legends := sized(window(1, "wine", "maplelegends", 0), 10, 10)
	assert.True(t, judge(&legends, &match, ownPID).ok, "no minimum size was asked for")

	denied := window(2, "preview", "MapleLegends.png", 0)
	assert.False(t, judge(&denied, &match, ownPID).ok)

	// An empty needle matches nothing, or it would match everything.
	other := window(3, "Alacritty", "zsh", 0)
	assert.False(t, judge(&other, &match, ownPID).ok)
}

func TestPick(t *testing.T) {
	game := window(670, "MapleStory Classic World", "MapleStory", 26)
	helper := hidden(sized(window(663, "MapleStory Classic World", "", 0), 500, 500))
	launcher := hidden(sized(window(73, "MapleStory Launcher", "Nexon Global Launcher", 0), 1024, 720))
	terminal := window(9, "Alacritty", "zsh", 0)
	notes := window(44, "Obsidian", "Maplestory Classic Market - Notes - Obsidian", 0)

	tests := []struct {
		name    string
		windows []entity.Window
		want    uint32
		ok      bool
	}{
		{"nothing to pick from", nil, 0, false},
		{"no window is the game", []entity.Window{terminal, launcher}, 0, false},
		{"the game among the rest", []entity.Window{terminal, helper, game, launcher}, 670, true},
		{
			"the largest on screen wins",
			[]entity.Window{sized(window(1, "MapleStory", "", 0), 800, 600), game, sized(window(2, "MapleStory", "", 0), 200, 200)},
			670, true,
		},
		{
			"a small window on screen beats a large hidden one",
			[]entity.Window{hidden(game), sized(window(1, "MapleStory", "", 0), 200, 200)},
			1, true,
		},
		{
			"hidden, the game is still found, so it can be called minimised",
			[]entity.Window{terminal, helper, hidden(game), launcher},
			670, true,
		},
		{
			"a title-only window alone is not the game",
			[]entity.Window{terminal, notes, launcher}, 0, false,
		},
		{
			"a title-only window beside the game: the game, though the notes are larger",
			[]entity.Window{sized(notes, 2560, 1400), game, launcher}, 670, true,
		},
		{
			"a title-only window beside the hidden game: the game",
			[]entity.Window{notes, hidden(game)}, 670, true,
		},
		{
			"of two equally large windows the one in front wins",
			[]entity.Window{window(5, "MapleStory", "", 0), window(6, "MapleStory", "", 0)},
			5, true,
		},
	}

	match := valobj.DefaultWindowMatch()

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			at, ok := Pick(tt.windows, &match, ownPID)
			require.Equal(t, tt.ok, ok)

			if ok {
				assert.Equal(t, tt.want, tt.windows[at].ID)
			}
		})
	}
}

func TestExplain(t *testing.T) {
	windows := []entity.Window{
		window(9, "Alacritty", "zsh", 0),
		hidden(sized(window(73, "MapleStory Launcher", "Nexon Global Launcher", 0), 1024, 720)),
		window(670, "MapleStory Classic World", "MapleStory", 26),
		hidden(sized(window(663, "MapleStory Classic World", "", 0), 500, 500)),
	}

	match := valobj.DefaultWindowMatch()
	got := Explain(windows, &match, ownPID)

	require.Len(t, got, 4)

	assert.False(t, got[0].Named)
	assert.False(t, got[0].Accepted)

	assert.True(t, got[1].Named, "the launcher is named like the game")
	assert.False(t, got[1].Accepted)

	assert.True(t, got[2].Accepted)
	assert.True(t, got[2].Picked)
	assert.Equal(t, uint32(670), got[2].Window.ID)

	assert.True(t, got[3].Accepted)
	assert.False(t, got[3].Picked)

	none := Explain(windows[:2], &match, ownPID)
	assert.False(t, none[0].Picked)
	assert.False(t, none[1].Picked)
	// A window named like the game only in its title is seen and not
	// taken, and says so.
	seen := Explain([]entity.Window{window(44, "Obsidian", "Maplestory Classic Market - Notes", 0)}, &match, ownPID)
	require.Len(t, seen, 1)
	assert.True(t, seen[0].Named)
	assert.True(t, seen[0].TitleOnly)
	assert.False(t, seen[0].Accepted)
	assert.False(t, seen[0].Picked)
	assert.False(t, got[1].TitleOnly, "the launcher is refused by the deny-list, not for its title")
}
