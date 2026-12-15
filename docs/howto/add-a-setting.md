# Add a setting

Use this recipe for something the user chooses in the overlay and msct keeps across launches:
a switch, a number, a key. It is not for start-up configuration from the environment
(`MSCT_DATA_DIR`, `MSCT_TICK`, `MSCT_LOG_LEVEL`); those are `internal/config`'s and are listed
in [configuration](../reference/configuration.md).

Source: commit d60bae1, the part of it that added the "Count throwing stars used" switch
(`entity.Settings.StarsOn`): it is the one commit that shows the whole path, from the stored
value to the session. 65cb94d ("feat: set default opacity") shows the smallest case, a default
alone. Files: `internal/core/entity/settings.go`, `internal/core/domain/settings.go`,
`internal/core/domain/watch.go`, `internal/ports/core.go`, `internal/overlay` (`layout.go`,
`panels.go`, `ui.go`).

## Read first

- "Settings and the engine" in [the engine](../subsystems/engine.md): which stored setting
  goes where, and why the engine never writes one.
- "Settings" in [the overlay](../subsystems/overlay.md): how the overlay stores a change.
- [The database](../reference/database.md): settings are rows of a key and a value. A new
  setting needs **no migration**.

## Who owns the setting

Decide this first; it says which steps you need.

| The setting changes | Applied by | Steps | Examples |
|---|---|---|---|
| What the engine reads or counts | `Watch.applySettings`, on the engine's goroutine | 1 to 9 | `StarsOn`, `PotionsOn`, `GapSeconds` |
| How the overlay looks or behaves | The overlay, from its own copy | 1 to 4, then 7 to 9 | `Opacity`, `UIScale`, `ClickThrough`, `LogOpen` |
| Only a default | Nothing new | 1 and its test | 65cb94d |

## Steps

1. **The field and its default.** `internal/core/entity/settings.go`: a field on
   `entity.Settings` with a comment, and its value in `DefaultSettings()`. d60bae1 added
   `StarsOn bool`, default `true`. A bound is a constant in the same file
   (`MinOpacity`, `MaxGapSeconds`), and 65cb94d named a default there too, `DefaultOpacity`.
2. **The stored key.** `internal/core/domain/settings.go`: a key in the `const` block
   (`keyStarsOn string = "stars_on"`) and one line in `fields`
   (`boolField(keyStarsOn, &t.StarsOn)`). That one line is all `Load` and `Save` need. The
   makers there are `intField` (with its bounds), `boolField` (stored as `"1"` or `"0"`),
   `scaleField`, `positionField`, `areaField`, `ownerField`, `hotkeysField` and
   `pricesField`; write a new one only for a new shape of value.
3. **The settings tests.** `internal/core/domain/settings_test.go` fails by design until you
   update it:
   - `TestSettingsLoadDefaults` asserts the default and how many keys were read
     (`assert.Len(t, db.gets, 14)`; d60bae1 moved it from 13);
   - `TestSettingsRoundTrip` saves a value that is not the default and asserts the stored
     text (`"0"` under `stars_on`) and the number of keys;
   - `TestSettingsDamagedValuesFallBackFieldByField` needs a damaged value for the key
     (`{"stars_on", "no"}`) and an entry in its map of what falls back.
4. **A default that changed.** If you only change a default, as 65cb94d did, update
   `TestSettingsLoadDefaults` and stop here. Users who already stored the old value keep it:
   `Save` writes every key each time.
5. **The engine side: the domain method.** The setting must reach a domain object through
   a core port. d60bae1 added `SetStars(on bool)` to `ports.Session` in
   `internal/ports/core.go` and to `Session` in `session.go`, where it switches the
   `StarTracker`. Every fake of the port grows with it: `fakeSession` in `watch_test.go`.
6. **The engine side: applying it.** `Watch.applySettings` in `watch.go` loads the stored
   settings and hands each to its owner. One line:
   `w.session.SetStars(stored.StarsOn)`. Nothing else is needed for the setting to take
   effect: `api.Adapter.SaveSettings` stores, then submits `CommandApplySettings`, and
   `cmd/msct` submits the same command once at start.
7. **The widget.** In `internal/overlay`:
   - an id in `layout.go` (`idStars string = "stars"`);
   - the row in `panels.go`. d60bae1 wrote `starsSection`, a heading and one `kit.Toggle`
     whose `On` is `b.st.settings.StarsOn`, and called it from `settingsPanel` between the
     potions and the hotkeys. `settingRow` and `stepper` are the helpers for a row and for
     a number with two buttons;
   - the click in `ui.act` in `ui.go`:
     `u.save(ctx, func(s *entity.Settings) { s.StarsOn = !s.StarsOn })`.
8. **The overlay's tests.**
   - `TestSettingsPanelLayout` in `layout_test.go` lists every id of the panel with
     `assert.ElementsMatch`; add the new one.
   - A test of the row: `TestSettingsStarsSection` checks the texts, the toggle's state and
     that it stands under the potions and over the hotkeys.
   - A test of the click: `TestUIStarsSwitch` in `prices_test.go` clicks twice and checks
     what was saved, and that a `GameOwner` stored meanwhile is kept.
   - `TestEveryLayoutKeepsItsWidgetsApartAndInside` checks by itself that the longer panel
     still fits at every Size.
9. **The tools and the documents.** A tool has no stored settings. `tools/replay/main.go`
   calls `session.SetStars(true)` itself; a new engine-side setting whose default is "on"
   needs the same there, or the replay runs without it. Then the row in the table of
   [the engine](../subsystems/engine.md), `README.md`, and `docs/rules.md` when the setting
   changes what is counted.

## Checks

```
task build && task vet && task test && task fmt && task arch
GOOS=linux go vet ./...
GOOS=darwin go run ./tools/shot -offscreen     # the settings scenes, under frames/shots
```

## Mistakes this code base makes easy

- **Writing the overlay's copy back.** The overlay holds a copy of the settings, and the API
  adapter stores some by itself (the picked window, the selected area, No Reset). `u.save`
  therefore applies the change twice: to its copy, and to the settings it has just read
  again through `u.api.Settings`, which are what it stores. A widget that calls
  `u.api.SaveSettings(ctx, &u.st.settings)` wipes what was stored in between;
  `TestUIStarsSwitch` asserts the `GameOwner` for that reason.
- **A toggle that shows the wrong source.** "No Reset" and "Log this run" in the settings
  panel show the **Snapshot** (`b.st.card.NoReset`), because the session owns them and a
  hotkey can change them. A stored setting's toggle shows `b.st.settings`.
- **Nothing tests the last hop.** `fakeSession` records `SetStars`, `SetPotions` and their
  values, but no test asserts on them: `TestWatchApplySettings` checks the gap, the picked
  window and the area only. A missing line in `applySettings` passes every test. Add the
  assertion with the line.
- **A map in the settings.** `Load` starts from a copy of the defaults and then makes
  `PotionPrices` and `Hotkeys` anew, and `Save` does the same for its probe; a copied struct
  shares its maps. A new map field must be made anew in both places.
- **A value that cannot load again.** `Save` formats each field, then parses the text with
  the same field and refuses the whole save with `*valobj.ErrBadSetting` when that fails
  (`TestSettingsSaveRefusesWhatItCouldNotLoad`). Keep the bounds of the widget and of the
  field the same.
- **Starting on.** The session starts with the stars off and the setting switches them on
  (`TestSessionCountsTheStarsWhileSwitchedOn`). Anything that builds a `Session` without
  applying settings, such as a tool or a test, sees the off state.
- **Renaming a key.** The key is what is in the user's database. `HotkeyLog` is still stored
  as `"compact"`, the name of the action it replaced, so that a chosen key is kept.
- **Applying it at a look.** Settings are applied when the command arrives, between two
  looks, never by reading the database at every look.

## See also

- [The engine](../subsystems/engine.md) and [the overlay](../subsystems/overlay.md).
- [Add a command](add-a-command.md): for a write that is not a stored value.
- [Configuration](../reference/configuration.md): the environment variables.
- [Tunables](../reference/tunables.md): for a number the user does not choose, which belongs
  in `domain.Rules`.
- [Errors](../reference/errors.md): `ErrBadSetting`, `ErrNoSetting`, `ErrNilDomain`.
