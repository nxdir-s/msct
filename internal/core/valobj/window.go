package valobj

// WindowMatch says which window is the game. It is a rule with its
// constants as fields, so the rule stays configurable:
//
//   - a window on a layer below zero, a window of msct itself and a window
//     smaller than MinWidth x MinHeight are never the game;
//   - a window whose owner is one of Deny (the whole name, without regard to
//     case) is never the game;
//   - a window whose owner contains one of Contains is the game when its layer
//     is at most OwnerMaxLayer;
//   - otherwise a window whose title contains one of Contains is the game when
//     its layer is at most TitleMaxLayer, and never when TitleMaxLayer is
//     TitleOff.
//
// Contains is compared without regard to case and with spaces removed, so
// "maplestory" finds "MapleStory Worlds" and "Maple Story". Of the windows
// that pass, the largest on screen wins; a minimised one is only picked when
// none is on screen.
//
// ID, when not zero, picks one window outright and nothing else is looked
// at. "Pick window" in the overlay stores the picked window's application,
// which GameRule (core/domain) turns into a rule whose Contains is that
// owner: a picked application is the game whatever its name.
type WindowMatch struct {
	ID       uint32
	Contains []string
	Deny     []string

	// OwnerMaxLayer is the highest layer of a window matched by its owner
	// and TitleMaxLayer the highest of one matched by its title alone;
	// TitleOff turns matching by title off.
	OwnerMaxLayer int
	TitleMaxLayer int

	// MinWidth and MinHeight are the smallest window taken for the game,
	// in points.
	MinWidth  float64
	MinHeight float64
}

const (
	// LayerTopmost is the layer of an "always on top" window, the highest
	// a window matched by its title may sit on.
	LayerTopmost int = 19
	// LayerPopUpMenu is macOS's pop-up menu layer. A window matched by its
	// owner must sit below it: Nexon's own client
	// puts the game above the menu bar's layer.
	LayerPopUpMenu int = 101
	// TitleOff, as TitleMaxLayer, means a window's title alone never makes
	// it the game.
	TitleOff int = -1
)

// DefaultWindowMatch is the rule msct starts with.
//
// Only the owner picks the game. Taking a window whose title names the
// game, minus a deny-list of applications, is not safe: no deny-list is
// complete, and a notes app, an editor or a browser with "MapleStory" in a
// window's title was taken for the game and pictured while the game was
// closed. Such a window is never picked by itself (TitleMaxLayer is
// TitleOff); it is still listed in "Pick window", and once picked its
// application is the game. A game whose owner is not named like it (a
// Windows layer such as CrossOver or wine) is picked the same way.
//
// One name more on the deny-list: Nexon's launcher ("MapleStory Launcher")
// keeps a hidden 1024x720 window while it sits in the menu bar, which would
// otherwise be taken for a minimised game. The rest of the deny-list stays,
// for a rule that matches titles again (TitleMaxLayer set).
//
// Measured on macOS 26 with Nexon's own client (tools/doctor): the game is
// owned by "MapleStory Classic World", titled "MapleStory", and sits on
// layer 26, above the menu bar's 24.
func DefaultWindowMatch() WindowMatch {
	return WindowMatch{
		Contains: []string{"maplestory"},
		Deny: []string{
			"safari", "google chrome", "chromium", "firefox", "microsoft edge", "brave browser", "opera",
			"arc", "vivaldi", "orion", "discord", "finder", "preview", "code", "visual studio code",
			"terminal", "iterm2", "ghostty", "warp", "zed", "cursor", "obs", "slack", "telegram", "messages",
			"notes", "quicktime player",
			"maplestory launcher",
		},
		OwnerMaxLayer: LayerPopUpMenu - 1,
		TitleMaxLayer: TitleOff,
		MinWidth:      100,
		MinHeight:     100,
	}
}

// ClientArea is the part of a window the game draws in: the game resolution
// the window holds and the height of the title bar above it, all in points.
// Top is zero for a window without a title bar.
type ClientArea struct {
	Width  float64
	Height float64
	Top    float64
}
