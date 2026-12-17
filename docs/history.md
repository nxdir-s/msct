# What each phase built

msct was built in the numbered phases of [the build plan](plan.md), Phase 0 to Phase 24. This
page says, phase by phase, what each one left in the repository. It is for a reader who meets
"Phase 7" in a comment or in the plan and wants to know what that was, and it is the one page
of the documentation where phase numbers organise the text.

Source: [plan.md](plan.md) (what each phase set out to do), the code as it is now (what is
there), and `git log` for Phases 12 to 16. The first commit, 4b6ada3, holds Phases 0 to 11
together, so the repository's history does not tell them apart. Phases 17 to 24, the Windows
port, are not committed yet: they stand in the working tree, and their sections say
"uncommitted" where a commit would be named.

The plan is history: its sketches are first cuts, and where it and the code differ the code
holds. How a thing works now is on the subsystem pages, which the sections below link to;
[the architecture overview](how-msct-works/architecture/index.md) is the map. A name in `code style` below was
checked against the code; one that has since gone or changed is said to be so.

## Phase 0: Clean slate and hexagonal skeleton

The ports (`internal/ports`), the type shells of `core/entity` and `core/valobj`,
`internal/config`, `internal/logs`, `assets`, `tools/npz2png` and `cmd/msct`.
See [getting started](develop/set-up-development-environment/index.md) and [conventions](develop/conventions/index.md).

## Phase 1: Outbound platform adapters

The four macOS adapters: `adapters/quartz`, `adapters/screencapturekit`, `adapters/vision` and
the window part of `adapters/appkit`. Also `tools/doctor`, `tools/capture` and
`tools/internal/frames`, which the two shared then and `tools/readframe` and `tools/shot` use
too now. A scratch shell in `internal/overlay` stood in for the overlay; Phase 4 replaced it.
The figures this phase measured are in
[adapters](how-msct-works/adapters/mac-measurements/index.md).

## Phase 2: `pixel` and the EXP reader

`internal/pixel`, checked against OpenCV's own outputs in `testdata/golden/pixel`; the EXP
reader in `core/domain` (`Rules`, `UILayout`, `ExpFinder`, `ExpDigits`, `ExpReader`,
`Levels`); `entity.ExpFont` and `entity.Level`; `tools/parity` and `tools/readframe`.
See [pixel](how-msct-works/pixel/index.md) and [the EXP line](how-msct-works/exp-line/index.md).

## Phase 3: Tracking core, game window, watcher, engine

The tracking core in `core/domain`: `ExpTracker`, `Session`, `GameWindow` with `ClientArea`,
`Screen`, `Board`, `Watch` and `NoJournal` (which only tests wire today). Around it:
`adapters/watcher`, `adapters/replay`, `internal/engine`, `internal/headless`, `tools/replay`
and `cmd/msct -headless`. See [one look](how-msct-works/one-look/index.md),
[the session](how-msct-works/session/index.md) and [the engine](how-msct-works/engine/index.md).

## Phase 4: API adapter, SQLite adapter, overlay v1

`adapters/sqlite` with its first migration (the one file there is now,
`migrations/0001_kv_entries.sql`, holds the whole schema); the clipboard and the folder opener
in `adapters/appkit`; `Settings`, `Desktop` and `Logbook` in `core/domain`; `adapters/api`; the
overlay proper (`internal/overlay` and `overlay/kit`); and `tools/shot`. The overlay's look of
that time went in Phase 11. See [the overlay](how-msct-works/overlay/index.md) and
[database](reference/database/index.md).

## Phase 5: Reader hardening and percent-only bars

The second finder, by shape and contrast (`expshape.go`); `FilterWatch` and `LevelBadge`, with
`entity.BadgeFont` and `entity.FilterBar`; tracking of a bar that shows only a percentage
(`ExpTracker.ObservePercent`, the level from the badge or typed in through `API.SetLevel`);
the character check from a picture of the name row; the block-for-block drawing of the font;
and the parity data made by the pinned test-scene generators. See
[the EXP line](how-msct-works/exp-line/index.md) and, for the character check,
[the session](how-msct-works/session/index.md).

## Phase 6: Mesos

`GlyphRun` (the run reader, with `entity.GlyphFont` and the glyph drawing), `MesosBox` (the
mesos box of the inventory, and the shop, storage and trade windows) and `MesoTracker`; the
mesos part of `Screen` and `Session`; mesos on the card and in the headless line; and
`ClientArea.Bands` for a game in full screen. See [mesos](how-msct-works/mesos/index.md).

## Phase 7: Map name, class and the log

`TextReader`, `MapName`, `JobName` and `Maps` in `core/domain`, with `entity.GameMap`,
`DefaultMaps` (which is empty) and `DefaultJobs`; the map rules of `Session`; `Journal` over
the database in the place of `NoJournal`; the log's commands in `Watch`; the map and class
parts of `Screen`; `adapters/textfile`; and the overlay's log panel. Its migration `0002` (the
names a map was renamed from, and the mark of a line worked out from percentages) was later
squashed into `0001`. The phase also built `ClientArea.Repeat` and `Screen`'s thinning of a
capture whose pixels are repeated. See [map name and class](how-msct-works/map-name-and-class/index.md),
[the farming log](how-msct-works/farming-log/index.md) and [one look](how-msct-works/one-look/index.md).

## Phase 8: Party size and potions

`PartyBars` (with `entity.PartyShape`), `PotionBar` (with `entity.PotionTable`),
`PotionTracker` and `PotionPrices`; the party and potion parts of `Screen`; the party size and
the potion cost of `Session` and `Journal` (the net mesos); the prices the user types in the
overlay's settings; and the party, potion and net fields of the headless line. Phase 16
widened "potions" to every quick-slot item; the Go names stayed. See
[party and items](how-msct-works/party-and-items/index.md) and, for the net, [mesos](how-msct-works/mesos/index.md).

## Phase 9: Polish and packaging

`adapters/carbon` (the hotkeys) and `adapters/lockfile` (one copy per data directory); the
hotkeys and click-through in `entity.Settings` and `domain.Settings` (`valobj.Hotkey`,
`valobj.HotkeyStatus`); the four hotkey methods of `ports.API` (`SettingsVersion`, `Hotkeys`,
`ReportHotkeys`, `HoldHotkeys`); the overlay's hotkeys panel, click-through and its mark; the
complete settings panel; an overlay that idles when nobody uses it; `task app` with
`packaging/Info.plist`; and [rules.md](use/counting-rules/index.md). See [adapters](how-msct-works/adapters/_index.md) and
[the overlay](how-msct-works/overlay/index.md).

## Phase 10: Game geometry and docking

The game's geometry and the dock, with no change to the overlay's look: `valobj.GameGeometry`
in `Snapshot.Game` (from `GameWindow.Geometry` and `Screen.Geometry`); `Windows.Bounds`, one
window's live bounds, in `adapters/quartz`, `adapters/replay` and the stub; `Desktop.Dock` and
`API.Dock`, which replaced `API.GameLayer` (gone); `OverlayWindow.Place` and `TopLeft`; the
`HUDRight`, `HUDTop`, `StripMin` and `MeasuredSlack` fields of `domain.LayoutRules`; and the
spike that settled how the overlay hides (`ebiten.SetWindowVisible`). See "Docking" in
[the overlay](how-msct-works/overlay-docking/index.md).

## Phase 11: The docked overlay

The card in the game's strip (narrow, regular or wide by the strip's width, or lifted over the
interface), the map log's tab and drawer, the pill while there is no game, every panel lifted
onto the interface's top line, and the shell's dock poller with the docking machine
(`overlay/dock.go`). The card's shapes, Details and "always on top" went. The compact-shape
hotkey became the log hotkey, which is why `entity.HotkeyLog` is still stored as `"compact"`.
See [the overlay](how-msct-works/overlay/index.md).

## Phase 12: Recent EXP/h on the card

Commit 546d6e1. The card shows the EXP per hour of the last five minutes beside the session's
rate. The number was there already (`ExpTracker.RollingRate`, `Snapshot.ExpPerHourRecent`), so
only the overlay changed: `recentRow` in `card.go`, between the rate and the level bar on
regular and wide cards, with the rate and how it compares with the session ("▲ 11%", "▼ 18%",
"steady"); `Card.RecentShort`, `RecentKnown`, `RecentTrend` and `RecentTrendText` in
`model.go`; the marks `kit.SignUp` and `kit.SignDown`, which the kit draws itself because the
typeface has none; and scenes in `tools/shot`. The row's label was "5 MIN" and is
"LAST 5 MIN" since commit 6628dc4. See "The card" in [the overlay](how-msct-works/overlay/index.md).

## Phase 13: Potion counts in the log

Commit 9f1548b. The log shows how many of each item a line used. Counting and storage were
there already (`Entry.Potions`), so only the display was built: `entity.PotionCount` and
`Entry.PotionsUsed`, on the entity so that the domain and the overlay list the counts alike;
`domain.EntryPotions` in the copied line (`EntryLine`), after the net; and in the log panel
the selected row's counts (`potionsUsedText` and `merged` in `logmodel.go`), every party size
added up on a party row. No schema change and no new port. See "How a log line carries items
and stars" in [party and items](how-msct-works/party-and-items/index.md).

## Phase 14: Throwing stars used, in the log

Commit d60bae1. The port `ports.StarReader` (`Read(frame, box, filtered)`, answering
`valobj.StarLook`); `UseTab`, with `entity.StarTable` from `assets/star_table.json` and the
icon print the potion bar uses (now `iconRules` and `iconPrints`); `StarTracker`; the part
`PartStars` of `Screen` (`WithStars`); `Session.SetStars` and `LogFeed.Stars`; the stars of a
log line (`Entry.Stars`, `StarSeconds`, the columns `stars` and `star_seconds` of `entries`);
the settings' Throwing stars switch; and the log panel's "Throwing stars used". See
[party and items](how-msct-works/party-and-items/index.md) and
[update the star table](develop/test-msct/update-star-table/index.md).

## Phase 15: Save to log

Commit 28915e6. "Save to log" writes the log's open stretch now, however short once the run
has a minute of EXP gain, and then stops the session as Reset does. Built for it:
`Journal.Save`, answering `valobj.LogSave` (and the same method on `NoJournal`);
`valobj.CommandSaveLog` and `API.SaveLog`; `Watch.reset`, shared by Reset and a saved Save;
`LogState.Note` (`Snapshot.Journal.Note`, the overlay's `Card.LogNote`), shown for
`Rules.Journal.SaveNoteSeconds`; the button in the drawer and in the log panel; the hotkey
`entity.HotkeySave` (Shift+2 by default), with `hotkeysField` in `settings.go` moving keys
stored as the old defaults
(`entity.LegacyDefaultHotkeys`) to the new ones; and `tools/replay -save-at`. The phase also
changed two commands: Pause keeps the open stretch, parked, and Start writes it (`Flush`)
before it starts again. See [the farming log](how-msct-works/farming-log/index.md) and "Commands" in
[the engine](how-msct-works/engine/index.md).

## Phase 16: Every quick-slot item counted

Commit f9f0570. Until then only consumables were counted, so Pet Food or a Return Scroll used
from a quick slot never was. `entity.PotionItem.Counted` is now the rule: every consumable,
and every other item but a throwing star, which the Use tab counts; never a skill.
`PotionTable.Counted` took the place of `Consumables` (gone) and lists the 53 items of the
shipped table that may be priced. `PotionBar` reads the count of every counted item and
`PotionTracker` skips only skills and empty slots. The overlay's words changed from
"potions" to "items" ("QUICK SLOT ITEMS", "Items used: "); the stored keys, the headless
fields and the Go names kept "potion". See "Items on the quick slots" in
[party and items](how-msct-works/party-and-items/index.md).

## Phase 17: Ground work for Windows

Uncommitted. The owner decided that msct runs natively on Windows (2026-12-16); this phase
changed nothing on macOS and made room. The plain Go both systems need moved out of the macOS
adapters into three packages that are not adapters: `internal/hotkeys` (the `Gate`,
`Registrar`, `ErrTaken`, `ErrUnknownAction` and the actions, from `carbon`, which became a
thin wrapper), `internal/windowmatch` (`Candidate`, `Pick`, `Explain`, from `quartz`) and
`internal/platformrules` (`Adjust`, which sets `Window.MaxTitleBar` to 0 on Windows). Also
`adapters/lockfile`'s `lock_windows.go` (`LockFileEx` far past the content), `cmd/msct`'s
`platform.go` and `platform_mac.go` (one `platform` per system, `alert` beside it), the
tasks `build:windows`, `vet:windows`, `vet:linux`, `test:amd64` and `check`, `tools/arch.sh`
run for both systems with a fifth check, `golang.org/x/sys` as a direct dependency, the
manual `.github/workflows/windows.yml`, and two tests that failed on amd64 made to hold
there. See [conventions](develop/conventions/index.md) and "Platform pairs" in
[adapters](how-msct-works/adapters/platform-pairs/index.md).

## Phase 18: `adapters/win32`, the window list

Uncommitted. `ports.Windows` on Windows: `EnumWindows`, client areas as frames, Ebitengine's
points per display (`points.go`), the owner from the program's version resource, the
foreground window, per-monitor DPI awareness, and `Candidates`, `DisplayScale` and
`Describe` for `tools/doctor`; and `internal/wintest`, a real window for the Windows-only
tests. See [win32](how-msct-works/adapters/windows-adapters/index.md#win32).

## Phase 19: The overlay's window on Windows

Uncommitted. `win32` became `ports.OverlayWindow` (the process's `GLFW30` window,
`HWND_TOPMOST`, `WS_EX_TOOLWINDOW`, `Place` read back and retried), `ports.Clipboard`
(`CF_UNICODETEXT`), `ports.Opener` (Explorer) and the alert (`MessageBoxTimeoutW`). The
overlay's shell builds for Windows, with `SkipTaskbar`, a per-system smoke test that skips
without OpenGL 3.2, and `overlay.WithOptionKeyName("Alt")`. See "On Windows" in
[the overlay](how-msct-works/overlay/index.md#on-windows).

## Phase 20: `adapters/gdi`, the capture

Uncommitted. `ports.Capture` on Windows: `PrintWindow` of the client area into a DIB, in the
window's own DPI awareness, alpha set to 255, a minimised window refused without a call, and
a timeout. See [gdi](how-msct-works/adapters/windows-adapters/index.md#gdi).

## Phase 21: `adapters/winhotkey`, the hotkeys

Uncommitted. The global hotkeys on Windows behind the same `hotkeys.Gate`: `RegisterHotKey`
with `MOD_NOREPEAT` on one locked thread that owns its message queue, woken by
`PostThreadMessageW`. See [winhotkey](how-msct-works/adapters/windows-adapters/index.md#winhotkey).

## Phase 22: `adapters/winocr`, the text

Uncommitted. `ports.TextRecognizer` on Windows: Windows.Media.Ocr through hand-bound WinRT
(no go-ole, no cgo), en-US first and then the user's languages, the picture handed over as a
`SoftwareBitmap`, the async result polled with a timeout. Some IIDs and vtable slots are
marked `UNVERIFIED` in `com.go`. See [winocr](how-msct-works/adapters/windows-adapters/index.md#winocr).

## Phase 23: The Windows wiring, tools and console

Uncommitted. `cmd/msct/platform_windows.go` wires `win32`, `gdi`, `winocr` and `winhotkey`;
`console.go` and `console_windows.go` give a GUI `msct.exe` the console of the terminal it
was started from; `tools/doctor` and `tools/capture` gained a Windows side. See "Per system"
and "The console on Windows" in [the engine](how-msct-works/engine/index.md#per-system) and "On
Windows" in [dev tools](reference/tools/doctor-tool/index.md#on-windows).

## Phase 24: `task exe`, the icon and the docs

Uncommitted. `tools/winres`, msct's own resource tool: a multi-size `.ico` from PNGs, a
`VS_VERSIONINFO`, and an amd64 COFF `.syso` with the icon, the version and the manifest,
plus `-check`, which reads them back out of a linked exe. `packaging/windows/msct.exe.manifest`
and the checked-in `packaging/icon/msct.ico`; the tasks `exe` (amd64, `-H=windowsgui`, the
`.syso` removed afterwards) and `ico`; `*.syso` and `*.exe` git-ignored; the workflow builds
and checks the exe too. The documents now describe msct on Windows, with a table of what is
unverified there. See [dev tools](reference/tools/winres-tool/index.md) and "Windows" in
[adapters](how-msct-works/adapters/windows-support/index.md).

## Between the phases

Seven commits belong to no phase. All are of 2026-12-13 and 2026-12-14, in this order:

| Commit | What it did |
|---|---|
| 65cb94d | set the default opacity (`entity.DefaultOpacity`) |
| 9b9eb2f | took the net mesos per hour out again (the headless `net_hr=`, the log's Net/hr column); the net mesos stayed |
| 66f21c2 | squashed the two migrations into `0001_kv_entries.sql`, before any release |
| 2ba5ae6 | added the app icon (`packaging/icon`, `task icon`) |
| c248a65 | changed when the net mesos are known: once the mesos count has started, and the mesos earned alone with no price or with Potions off ([mesos](how-msct-works/mesos/index.md)) |
| 6628dc4 | renamed the card's "5 MIN" label to "LAST 5 MIN" |
| ebfb581 | made a log line's mesos and stars carry from one stretch to the next ([the farming log](how-msct-works/farming-log/index.md)) |

## See also

- [plan.md](plan.md): the plan itself, with the owner's decisions and each phase's exit checks.
- [The architecture overview](how-msct-works/architecture/index.md): the map of the program as it is now.
- [The index](_index.md): every page of the documentation.
