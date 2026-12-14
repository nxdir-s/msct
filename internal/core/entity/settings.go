package entity

const (
	// MinOpacity is the least opacity the overlay may have, in percent:
	// less and it could fade out of sight with its settings in it.
	MinOpacity int = 60
	// MaxOpacity is a solid window.
	MaxOpacity int = 100
	// DefaultOpacity is a first launch's opacity: 5% transparency.
	DefaultOpacity int = 95

	// MinGapSeconds and MaxGapSeconds bound "pause after no EXP for":
	// 1 to 3600.
	MinGapSeconds int = 1
	MaxGapSeconds int = 3600

	// MaxCoordinate is the largest position or size a stored setting may
	// hold; more is a damaged value.
	MaxCoordinate int = 100_000
)

// Settings is what the user chooses in the overlay. It is stored through
// domain.Settings and kept across launches. Start-up configuration from the
// environment is internal/config's, not this.
type Settings struct {
	// GapSeconds is how long without a gain before the session pauses.
	GapSeconds int
	// NoReset keeps the numbers across maps.
	NoReset bool

	// Opacity is the overlay's opacity in percent (100 is solid) and
	// UIScale its size in percent, one of UIScales.
	Opacity int
	UIScale int
	// X and Y are where the overlay's pill (shown while there is no game
	// to dock on) was last put, its top left corner in global points from
	// the main display's top left. Placed is false until it has been put
	// somewhere once. The card itself docks on the game and is never
	// stored.
	X      int
	Y      int
	Placed bool
	// ClickThrough lets clicks pass through the overlay to the game.
	ClickThrough bool
	// LogOpen opens the map log's drawer above the card.
	LogOpen bool

	// GameOwner is the application whose window the user picked as the
	// game, empty to find the game by the usual rule.
	GameOwner string
	// AreaX, AreaY, AreaW and AreaH are the part of the game's picture, in
	// frame pixels, the user selected to read the EXP bar from. A zero
	// AreaW or AreaH means none: the bar is searched for.
	AreaX int
	AreaY int
	AreaW int
	AreaH int

	// HotkeysOn turns the global hotkeys on, and Hotkeys is the key of
	// each action (HotkeyActions), as valobj.ParseHotkey reads it, empty
	// for an action without one.
	HotkeysOn bool
	Hotkeys   map[HotkeyAction]string

	// PotionsOn turns the potion reader on. PotionPrices are the user's
	// own prices by item name, in mesos.
	PotionsOn    bool
	PotionPrices map[string]int64
	// StarsOn counts the throwing stars used, read from the inventory's
	// Use tab, for the log.
	StarsOn bool
}

// DefaultSettings is what a first launch starts with.
func DefaultSettings() Settings {
	return Settings{
		GapSeconds:   15,
		Opacity:      DefaultOpacity,
		UIScale:      100,
		HotkeysOn:    true,
		Hotkeys:      DefaultHotkeys(),
		PotionsOn:    true,
		PotionPrices: map[string]int64{},
		StarsOn:      true,
	}
}

// HotkeyAction is what a hotkey does.
type HotkeyAction string

const (
	// HotkeyStart is Start or Pause, HotkeySave "Save to log", HotkeyReset
	// Reset, HotkeySkip "Log this run" switched, and HotkeyNoReset "No
	// Reset" switched.
	HotkeyStart   HotkeyAction = "start"
	HotkeySave    HotkeyAction = "save_log"
	HotkeyReset   HotkeyAction = "reset"
	HotkeySkip    HotkeyAction = "skip"
	HotkeyNoReset HotkeyAction = "no_reset"
	// HotkeyLog opens or shuts the map log's drawer above the card. It
	// took the place of the compact shape's key when the overlay was
	// docked on the game, and is stored under that one's name, "compact",
	// so that a key chosen for it is kept.
	HotkeyLog HotkeyAction = "compact"
	// HotkeyClickThrough lets clicks pass through the overlay, or stops
	// them doing so. With click-through on, the hotkey is the way back.
	HotkeyClickThrough HotkeyAction = "click_through"
)

// HotkeyActions lists every action a hotkey can have, in the order the
// settings show them. Where two stored keys clash, the first action in this
// order keeps its key.
func HotkeyActions() []HotkeyAction {
	return []HotkeyAction{HotkeyStart, HotkeySave, HotkeyReset, HotkeySkip, HotkeyLog, HotkeyNoReset, HotkeyClickThrough}
}

// DefaultHotkeys is the key of each action at a first launch: Shift+1 to 5
// in the order of HotkeyActions, No Reset without one, and Shift+6 for
// click-through, so that it can always be switched off again.
func DefaultHotkeys() map[HotkeyAction]string {
	return map[HotkeyAction]string{
		HotkeyStart:        "Shift+1",
		HotkeySave:         "Shift+2",
		HotkeyReset:        "Shift+3",
		HotkeySkip:         "Shift+4",
		HotkeyLog:          "Shift+5",
		HotkeyNoReset:      "",
		HotkeyClickThrough: "Shift+6",
	}
}

// LegacyDefaultHotkeys is the key of each action as the defaults were before
// "Save to log" had one. Stored keys that are exactly these, or a part of
// them, move to DefaultHotkeys.
func LegacyDefaultHotkeys() map[HotkeyAction]string {
	return map[HotkeyAction]string{
		HotkeyStart:        "Shift+1",
		HotkeyReset:        "Shift+2",
		HotkeySkip:         "Shift+3",
		HotkeyLog:          "Shift+4",
		HotkeyNoReset:      "",
		HotkeyClickThrough: "Shift+5",
	}
}

// UIScales is the sizes the overlay can be shown at, in percent, ascending:
// only these, so the window cannot get too small to read or use.
func UIScales() []int {
	return []int{60, 70, 80, 90, 100, 110, 125, 150, 175, 200}
}

// Hotkey is the key of action, empty when it has none.
func (s *Settings) Hotkey(action HotkeyAction) string {
	return s.Hotkeys[action]
}

// HasArea is true when the user selected an area to read the EXP bar from.
func (s *Settings) HasArea() bool {
	return s.AreaW > 0 && s.AreaH > 0
}
