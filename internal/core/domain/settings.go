package domain

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/ports"
)

// The keys the settings are stored under, one value each.
const (
	keyGapSeconds   string = "gap_seconds"
	keyNoReset      string = "no_reset"
	keyOpacity      string = "opacity"
	keyUIScale      string = "ui_scale"
	keyPosition     string = "position"
	keyClickThrough string = "click_through"
	keyLogOpen      string = "log_open"
	keyGameOwner    string = "game_owner"
	keyArea         string = "exp_area"
	keyHotkeysOn    string = "hotkeys_on"
	keyHotkeys      string = "hotkeys"
	keyPotionsOn    string = "potions_on"
	keyPotionPrices string = "potion_prices"
	keyStarsOn      string = "stars_on"

	// maxOwnerLength is the longest application name kept as the game's.
	maxOwnerLength int = 200
)

// Settings loads and saves entity.Settings as key/value pairs in the
// database, one key per setting, so a setting added later or a value damaged
// by hand costs only itself: Load gives each field that is missing, does not
// parse or is out of range its default. A key no setting has any more (the
// shapes, "details" and "topmost" of the overlay before it docked on the
// game) is left where it is and never read.
//
// It holds only ports.Database and no state, so it may be called from any
// goroutine: the overlay saves, the engine reads again when told to. It
// implements ports.Settings.
type Settings struct {
	database ports.Database
	defaults entity.Settings
}

// NewSettings builds the settings over the database. The default for the
// pause after no EXP is rules.Session.GapSeconds; every other default is
// entity.DefaultSettings.
func NewSettings(rules Rules, database ports.Database) *Settings {
	defaults := entity.DefaultSettings()

	if gap := int(rules.Session.GapSeconds); gap >= entity.MinGapSeconds && gap <= entity.MaxGapSeconds {
		defaults.GapSeconds = gap
	}

	return &Settings{database: database, defaults: defaults}
}

// Load returns the stored settings, each missing or damaged value replaced
// by its default. It fails only when the database does.
func (s *Settings) Load(ctx context.Context) (*entity.Settings, error) {
	out := s.defaults
	out.PotionPrices = map[string]int64{}
	out.Hotkeys = entity.DefaultHotkeys()

	fields := s.fields(&out)

	for i := range fields {
		value, err := s.database.GetSetting(ctx, fields[i].key)

		var unset *valobj.ErrNoSetting

		if errors.As(err, &unset) {
			continue
		}

		if err != nil {
			return nil, err
		}

		// A value that does not parse leaves the default in place.
		fields[i].parse(value)
	}

	return &out, nil
}

// Save stores every setting. A value that is not allowed is refused with
// *valobj.ErrBadSetting before anything is written: among them a hotkey
// that valobj.ParseHotkey does not take, and one key given to two actions.
func (s *Settings) Save(ctx context.Context, settings *entity.Settings) error {
	in := *settings

	if text, ok := badHotkey(in.Hotkeys); ok {
		return &valobj.ErrBadSetting{Key: keyHotkeys, Value: text}
	}

	fields := s.fields(&in)
	values := make([]string, len(fields))

	for i := range fields {
		values[i] = fields[i].format()

		// What is stored must load again as itself.
		probe := s.defaults
		probe.PotionPrices = map[string]int64{}
		probe.Hotkeys = entity.DefaultHotkeys()

		check := s.fields(&probe)
		if !check[i].parse(values[i]) {
			return &valobj.ErrBadSetting{Key: fields[i].key, Value: values[i]}
		}
	}

	for i := range fields {
		if err := s.database.SetSetting(ctx, fields[i].key, values[i]); err != nil {
			return err
		}
	}

	return nil
}

// field is one setting: its key, how its value is written, and how a stored
// value is read back. parse leaves the setting alone and answers false for
// a value that is not allowed.
type field struct {
	key    string
	format func() string
	parse  func(value string) bool
}

// fields lists every setting of t, bound to t's fields.
func (s *Settings) fields(t *entity.Settings) []field {
	return []field{
		intField(keyGapSeconds, &t.GapSeconds, entity.MinGapSeconds, entity.MaxGapSeconds),
		boolField(keyNoReset, &t.NoReset),
		intField(keyOpacity, &t.Opacity, entity.MinOpacity, entity.MaxOpacity),
		scaleField(keyUIScale, &t.UIScale),
		positionField(keyPosition, t),
		boolField(keyClickThrough, &t.ClickThrough),
		boolField(keyLogOpen, &t.LogOpen),
		ownerField(keyGameOwner, &t.GameOwner),
		areaField(keyArea, t),
		boolField(keyHotkeysOn, &t.HotkeysOn),
		hotkeysField(keyHotkeys, &t.Hotkeys),
		boolField(keyPotionsOn, &t.PotionsOn),
		pricesField(keyPotionPrices, &t.PotionPrices),
		boolField(keyStarsOn, &t.StarsOn),
	}
}

// intField is a whole number from low to high.
func intField(key string, at *int, low, high int) field {
	return field{
		key:    key,
		format: func() string { return strconv.Itoa(*at) },
		parse: func(value string) bool {
			n, err := strconv.Atoi(value)
			if err != nil || n < low || n > high {
				return false
			}

			*at = n

			return true
		},
	}
}

// boolField is "1" or "0".
func boolField(key string, at *bool) field {
	return field{
		key: key,
		format: func() string {
			if *at {
				return "1"
			}

			return "0"
		},
		parse: func(value string) bool {
			switch value {
			case "1":
				*at = true
			case "0":
				*at = false
			default:
				return false
			}

			return true
		},
	}
}

// scaleField is one of entity.UIScales.
func scaleField(key string, at *int) field {
	return field{
		key:    key,
		format: func() string { return strconv.Itoa(*at) },
		parse: func(value string) bool {
			n, err := strconv.Atoi(value)
			if err != nil {
				return false
			}

			scales := entity.UIScales()

			for i := range scales {
				if scales[i] == n {
					*at = n

					return true
				}
			}

			return false
		},
	}
}

// positionField is the overlay's place on the desktop, "x,y", or empty
// while it was never placed.
func positionField(key string, t *entity.Settings) field {
	return field{
		key: key,
		format: func() string {
			if !t.Placed {
				return ""
			}

			return strconv.Itoa(t.X) + "," + strconv.Itoa(t.Y)
		},
		parse: func(value string) bool {
			if len(value) == 0 {
				t.X, t.Y, t.Placed = 0, 0, false

				return true
			}

			numbers, ok := integers(value, 2)
			if !ok {
				return false
			}

			t.X, t.Y, t.Placed = numbers[0], numbers[1], true

			return true
		},
	}
}

// areaField is the selected area, "x,y,w,h" in frame pixels, or empty for
// none.
func areaField(key string, t *entity.Settings) field {
	return field{
		key: key,
		format: func() string {
			if !t.HasArea() {
				return ""
			}

			return strconv.Itoa(t.AreaX) + "," + strconv.Itoa(t.AreaY) + "," + strconv.Itoa(t.AreaW) + "," + strconv.Itoa(t.AreaH)
		},
		parse: func(value string) bool {
			if len(value) == 0 {
				t.AreaX, t.AreaY, t.AreaW, t.AreaH = 0, 0, 0, 0

				return true
			}

			numbers, ok := integers(value, 4)
			if !ok || numbers[0] < 0 || numbers[1] < 0 || numbers[2] <= 0 || numbers[3] <= 0 {
				return false
			}

			t.AreaX, t.AreaY, t.AreaW, t.AreaH = numbers[0], numbers[1], numbers[2], numbers[3]

			return true
		},
	}
}

// ownerField is the application picked as the game: any text of a sensible
// length on one line.
func ownerField(key string, at *string) field {
	return field{
		key:    key,
		format: func() string { return *at },
		parse: func(value string) bool {
			if len(value) > maxOwnerLength || strings.ContainsAny(value, "\r\n\x00") {
				return false
			}

			*at = value

			return true
		},
	}
}

// pricesField is the user's potion prices, a JSON object of item name to
// mesos. A price below zero or an empty name spoils the whole value.
func pricesField(key string, at *map[string]int64) field {
	return field{
		key: key,
		format: func() string {
			prices := *at
			if prices == nil {
				prices = map[string]int64{}
			}

			// A map of strings to numbers always marshals; were it not to,
			// no prices is what is written.
			data, err := json.Marshal(prices)
			if err != nil {
				return "{}"
			}

			return string(data)
		},
		parse: func(value string) bool {
			prices := map[string]int64{}
			if err := json.Unmarshal([]byte(value), &prices); err != nil || prices == nil {
				return false
			}

			for name, price := range prices {
				if len(name) == 0 || price < 0 {
					return false
				}
			}

			*at = prices

			return true
		},
	}
}

// hotkeysField is the key of each hotkey action, a JSON object of action to
// key ("Shift+1", or "" for none), every action written. Keys stored before
// "Save to log" had one that are the old defaults (legacyHotkeys) move to
// today's defaults whole. Otherwise every stored key is kept: a key that does
// not parse costs only its own action, which gets its default, an action msct
// does not know is left out, and a key that an earlier action already has is
// taken from the later one (with Save before Reset, a duplicate typed into the
// store between them goes to Save). An action with nothing stored gets its
// default only when no stored key has it, and none otherwise, so a new
// action's default never takes a key the user gave another. Only a value that
// is no JSON object spoils the whole setting.
func hotkeysField(key string, at *map[entity.HotkeyAction]string) field {
	return field{
		key: key,
		format: func() string {
			actions := entity.HotkeyActions()
			out := make(map[entity.HotkeyAction]string, len(actions))

			for i := range actions {
				out[actions[i]] = (*at)[actions[i]]
			}

			// A map of strings to strings always marshals; were it not to,
			// no keys is what is written, which reads back as the defaults.
			data, err := json.Marshal(out)
			if err != nil {
				return "{}"
			}

			return string(data)
		},
		parse: func(value string) bool {
			stored := map[entity.HotkeyAction]string{}
			if err := json.Unmarshal([]byte(value), &stored); err != nil || stored == nil {
				return false
			}

			*at = storedHotkeys(stored)

			return true
		},
	}
}

// storedHotkeys is the key of every action from the keys stored, as
// hotkeysField says.
func storedHotkeys(stored map[entity.HotkeyAction]string) map[entity.HotkeyAction]string {
	if legacyHotkeys(stored) {
		return entity.DefaultHotkeys()
	}

	actions := entity.HotkeyActions()
	defaults := entity.DefaultHotkeys()
	out := make(map[entity.HotkeyAction]string, len(actions))
	taken := map[string]bool{}

	claim := func(action entity.HotkeyAction, text string) {
		if taken[text] {
			text = ""
		}

		if len(text) != 0 {
			taken[text] = true
		}

		out[action] = text
	}

	// First the keys stored, in the order of the actions.
	for i := range actions {
		text, ok := stored[actions[i]]
		if !ok {
			continue
		}

		hotkey, valid := valobj.ParseHotkey(text)

		switch {
		case len(text) != 0 && !valid:
			text = defaults[actions[i]]
		case valid:
			// The modifiers in their usual order.
			text = hotkey.String()
		}

		claim(actions[i], text)
	}

	// Then the defaults of the actions with nothing stored, where free.
	for i := range actions {
		if _, ok := stored[actions[i]]; ok {
			continue
		}

		claim(actions[i], defaults[actions[i]])
	}

	return out
}

// legacyHotkeys is true when the keys stored are the defaults from before
// "Save to log" had a key: no key for it, and every known action that is
// stored has its old default. An action not stored counts as one (older
// stores have no click-through), an action msct does not know is ignored.
func legacyHotkeys(stored map[entity.HotkeyAction]string) bool {
	if _, ok := stored[entity.HotkeySave]; ok {
		return false
	}

	actions := entity.HotkeyActions()
	legacy := entity.LegacyDefaultHotkeys()

	for i := range actions {
		text, ok := stored[actions[i]]
		if !ok {
			continue
		}

		if len(text) != 0 {
			hotkey, valid := valobj.ParseHotkey(text)
			if !valid {
				return false
			}

			text = hotkey.String()
		}

		if text != legacy[actions[i]] {
			return false
		}
	}

	return true
}

// badHotkey is the first key of hotkeys that cannot be stored: one that
// valobj.ParseHotkey does not take, or one that an earlier action already
// has. It is false when every key can be stored.
func badHotkey(hotkeys map[entity.HotkeyAction]string) (string, bool) {
	actions := entity.HotkeyActions()
	taken := map[string]bool{}

	for i := range actions {
		text := hotkeys[actions[i]]
		if len(text) == 0 {
			continue
		}

		hotkey, ok := valobj.ParseHotkey(text)
		if !ok || taken[hotkey.String()] {
			return text, true
		}

		taken[hotkey.String()] = true
	}

	return "", false
}

// integers reads n whole numbers separated by commas, none further from
// zero than entity.MaxCoordinate.
func integers(value string, n int) ([]int, bool) {
	parts := strings.Split(value, ",")
	if len(parts) != n {
		return nil, false
	}

	out := make([]int, n)

	for i := range parts {
		v, err := strconv.Atoi(parts[i])
		if err != nil || v > entity.MaxCoordinate || v < -entity.MaxCoordinate {
			return nil, false
		}

		out[i] = v
	}

	return out, true
}
