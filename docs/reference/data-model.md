# Data model

The types that cross a boundary in msct: between the readers and the session, between the
engine and the overlay, and between the core and the database. For each it says what it
carries, which coordinates it is in, and which flags a caller must check before using a value.

Source: `internal/core/valobj` (`snapshot.go`, `reading.go`, `command.go`, `dock.go`,
`geometry.go`, `image.go`, `hotkey.go`, `text.go`, `window.go`), `internal/core/entity`
(`entry.go`, `settings.go`, `window.go`, the catalogue files) and the asset loading in
`cmd/msct/main.go`.

`valobj` holds values without identity; `entity` holds things with identity or catalogue data.
Both import only the standard library.

## Which type flows where

```mermaid
flowchart LR
    cap["ports.Capture"] -->|"Frame, whole window"| gw["GameWindow"]
    gw -->|"Frame, client area"| scr["Screen"]
    scr -->|"Reading"| ses["Session"]
    ses -->|"Snapshot"| watch["Watch"]
    scr -->|"CaptureView"| watch
    watch -->|"Snapshot.Log"| jr["Journal"]
    jr -->|"Entry"| db["ports.Database"]
    watch -->|"Snapshot and CaptureView"| board["Board"]
    board --> api["ports.API"]
    db -->|"Entry, Settings"| api
    api -->|"Snapshot, Dock, Entry, Settings"| ui["overlay: Card"]
    ui -->|"Command"| api
    keys["hotkeys"] -->|"Command"| api
    api -->|"Command"| eng["engine mailbox"]
    eng -->|"Command"| watch
```

Data flows to the right as immutable values; the only thing that flows back is a `Command`.
`overlay.NewCard` turns a `Snapshot` into the `overlay.Card` model, every number written out
as text.

## Coordinates

Six kinds of coordinate appear in these types. Mixing two of them is the usual cause of a box
drawn in the wrong place.

| Name | What it is | Where it is used |
|---|---|---|
| Capture pixels | Pixels of the whole-window picture a `ports.Capture` returns, title bar included | The `Frame` an adapter returns; `tools/doctor -ocr` |
| Frame pixels | Pixels of the client area `GameWindow` cuts from the capture | `valobj.Rect`, `Point`, `Layout`; the selected area (`Settings.AreaX` and the rest, `Command.Area`) |
| Thinned pixels | Frame pixels of a repeated capture read at the game's own size, one pixel per block | Every position in a `Reading` when `Reading.Repeat.N` is above 1. `Repeat.Thin` and `Repeat.Grow` convert |
| Design pixels | Pixels of the game's 1024 x 768 design area | The catalogues (fonts, shapes), `GlyphSpot.Spread`, most lengths in `domain.Rules` |
| Window points | Points of the game's window | `Bands`, `ClientArea`, `UIMeasure.Height` |
| Global points | Points from the main display's top left, the window server's own | `Dock`, `RectF`, `entity.Window`, `Settings.X` and `Y`, `ports.OverlayWindow` |

`Frame.Scale` is frame pixels per point. `GameGeometry.PixelScale` is thinned pixels per point
(the capture's scale over its repeat). A UI scale is pixels, or points, per design pixel.

## valobj.Snapshot

The session as the overlay draws it. The engine publishes a new one after every look and every
command, and a published snapshot is never changed, so any goroutine may read it. `Session`
fills most of it; `Watch` adds `Game`, `Journal`, `LogWhere`, `LogStatus` and, when the look
had no picture, writes the reason over `State`, `Status` and `Detail`.

| Group | Fields | Meaning |
|---|---|---|
| Status | `State`, `Status`, `Detail` | `State` is one of `StateWaiting`, `StateReady`, `StateTracking`, `StatePaused`, `StateAlert`. `Status` is the few words of the status pill, `Detail` the sentence under it |
| The game | `GameMissing`, `Game` | `GameMissing`: no window is taken for the game, so the overlay offers to pick one. `Game` is a `GameGeometry` (below) |
| The run | `Started`, `Elapsed`, `NoReset`, `LogRun` | `Started` is true from Start to Pause, also during an idle pause. `Elapsed` is the time counted |
| Level | `Level`, `LevelEstimated`, `LevelNeeded` | `Level` is zero while unknown. `LevelNeeded`: the overlay should offer the field to type it in |
| The bar | `Exp`, `Percent`, `ExpRead`, `PercentOnly`, `ExpEstimated`, `ExpNeed` | What the EXP bar shows. `ExpNeed` is the EXP the level takes, zero while unknown |
| EXP counted | `ExpGained`, `LevelsGained`, `Deaths`, `ExpPerHour`, `ExpPerHourKnown`, `ExpPerHourRecent`, `ExpPerHourRecentKnown`, `ToLevel` | The session's gain and rates. `ToLevel` is zero while unknown |
| Mesos | `Mesos`, `MesosKnown`, `MesosStarted`, `MesosGained`, `MesosPerHour`, `MesosPerHourKnown`, `MesosPerHourRecent`, `MesosPerHourRecentKnown`, `MesosLeftIn`, `MesosLeftOut`, `Window` | The count in the inventory, what was earned, and what moved without being earned. `Window` is the open money window (`MoneyNone`, `MoneyShop`, `MoneyStorage`, `MoneyTrade`) |
| Items | `PotionsOn`, `Potions`, `PotionCost`, `PotionCostKnown`, `PotionBarSeen`, `PotionNote`, `Net`, `NetKnown`, `StarsOn` | Quick-slot items used (`[]PotionUse`: item, count, price), their cost, and the net mesos |
| Where | `Map`, `Job`, `Party`, `PartyHeld`, `Town`, `MapHidden` | `Party` is 1 alone, 2 to 6 in a party, zero while never read |
| The log | `LogWhere`, `LogStatus`, `Journal`, `Log` | See below |

### Flags a caller must check

A zero in a snapshot is often "not known", not "zero". The value is only meaningful when its
flag says so.

| Value | Use it only when | Otherwise |
|---|---|---|
| `Exp`, `Percent` | `ExpRead` | Nothing was read yet |
| `ExpPerHour` | `ExpPerHourKnown` | Too little counted time (`TrackerRules.RateMinSeconds`) |
| `ExpPerHourRecent` | `ExpPerHourRecentKnown` | Its gains are not yet `TrackerRules.RollingMinSeconds` apart |
| `Mesos` | `MesosKnown` | The mesos box was never read: the overlay asks for the inventory |
| `MesosPerHour`, `MesosPerHourRecent` | Their `...Known` | Not enough counted time |
| `PotionCost` | `PotionCostKnown` (and `PotionsOn`) | No item used has a price, or items are not counted |
| `Net` | `NetKnown` | The mesos count has not started since Start or Reset |
| `Level` | Not zero | Unknown |
| `Party` | Not zero | Never read since Start or Reset |
| `ToLevel` | Above zero | Unknown |

Three flags mark an estimate, not an absence. The overlay shows "≈" for them and the headless
line "~":

| Flag | What it marks |
|---|---|
| `PercentOnly` | The bar shows only its percentage, so `Exp` is the level's EXP times that percentage |
| `ExpEstimated` | Some of this session's EXP came from such a bar, so the gain and the rates are estimates |
| `LevelEstimated` | The level was not read from the game at this bar: typed in, or carried over |

`PartyHeld` is the fourth of that kind: the party list cannot be read and `Party` is the size
seen a moment ago.

### Snapshot.Game, Snapshot.Log and Snapshot.Journal

| Field | Type | Written by | Read by | What it is |
|---|---|---|---|---|
| `Game` | `GameGeometry` | `Watch.publish`, from `Screen.Geometry` | `API.Dock`, through `Desktop.Dock` | What the engine knows of the game's picture, for docking |
| `Log` | `LogFeed` | `Session.Snapshot` | `Journal.Tick` | What the log takes from this look: `Running`, `Skip`, `Town`, `Gain`, the key (`Map`, `MapRead`, `Hidden`, `NumbersMap`, `Level`, `Job`, `Party`), `Estimated`, `GapSeconds`, `NoReset`, and the trackers' running totals `Mesos` (`LogMesos`), `Potions` (`LogPotions`), `Stars` (`LogStars`) |
| `Journal` | `LogState` | `Watch.publish`, from `Journal.State` | The overlay | The log's own state: `Open`, `Left`, `JustLogged`, `Version` (changes when the lines changed), `Problem`, `Note` |

`LogWhere` and `LogStatus` are the two lines the overlay shows under the log's title, made by
`Watch` from the snapshot. How the journal uses the feed is in
[the journal](../subsystems/journal.md).

`Session.Observe` also returns a `valobj.ObserveResult` to `Watch`: what the look did
(`Counted`, `LevelUp`, `Died`, `Paused`, `Resumed`, `MapChanged`) and what `Screen` must do
next (`LookAgain`, `ForgetLevel`, `RecheckLevel`, `OtherCharacter`). Its `Note` is a
`valobj.ExpNote`, the tracker's verdict on the reading, of which there are sixteen; they are
listed with their meaning in `snapshot.go`.

## valobj.Reading

Everything one look saw. Each part carries its own status, because a part that could not be
read does not spoil the others. Every position is in the pixels of the picture the look read:
`Width` x `Height`, which is the client area, or that area thinned when `Repeat.N` is above 1.

`LookStatus` has five values: `LookNone` (the part did not run this look), `LookOK`,
`LookNotFound` (the thing is not in the picture), `LookUnclear` (it is there, no answer was
certain) and `LookHeld` (the answer of a moment ago is kept).

| Part | Fields of `Reading` | Look type | Status values it uses |
|---|---|---|---|
| EXP line | `Exp`, `ExpStatus`, `ExpErr`, `Layout`, `Finder` | `ExpReading`, with `Layout` for where | `LookOK`, `LookNotFound` (`*ErrBarNotFound`), `LookUnclear` (`*ErrUnclear`), `LookNone` (the part broke or rests: `*ErrPartFailed`) |
| Frame check | `FrameErr`, `UI` | `UIMode` | `FrameErr` is `*ErrFrameGeometry` or nil; no status |
| Filter | `Filter` | `FilterState` | `FilterUnknown`, `FilterOff`, `FilterOn`, `FilterNoEffect` |
| Level badge | `Level`, `LevelStatus`, `LevelFails`, `LevelWhy` | An `int`; the reader's own type is `BadgeLook` | `LookNone` (a bar with a number: the badge is not read), `LookOK` (two looks agreed), `LookUnclear` |
| Name print | `Name`, `NameSeen` | `*NamePrint` | `NameSeen` true on the looks that took one |
| Mesos | `Mesos`, `Window`, `MesosView` | `MesosLook`, `MoneyWindow` | `LookNone` (did not try), `LookOK` (exactly one box, read), `LookNotFound`, `LookUnclear` (a box that does not read, or more than one) |
| Party | `Party` | `PartyLook` | `LookNone`, `LookOK` (a count, or no list: alone), `LookUnclear`, `LookHeld` |
| Quick slots | `Potions` | `PotionLook` | No `LookStatus`: `Looked` and `Seen`. Each `SlotRead` has `CountRead` for its count |
| Throwing stars | `Stars` | `StarLook` | `LookNone`, `LookOK`, `LookNotFound` (no Use grid to read), `LookUnclear` |
| Map name | `Map`, `MapRead`, `MapSeenAt`, `MapNote` | Strings; the reader's own type is `TextLook` | `Map` is set only at the look that read it and empty at every other |
| Class | `Job` | A string | As last read; empty until it was |
| Views | `View`, `MesosView` | `*CaptureView` | Nil when there is none |
| Failures | `PartErrs` | `[]error` | One `*ErrPartFailed` per part that broke at this look |

Rules for a caller, all from the comments in `reading.go`:

- `Exp` is meaningful only when `ExpStatus` is `LookOK`. When `ExpReader.Read` returned false
  the scores describe its last try and nothing else may be used.
- `Mesos.Value` and `Mesos.Spot` only with `LookOK`; `Party.Count` only with `LookOK` or
  `LookHeld`; `Stars.Slots` and `Stars.Total` only with `LookOK`.
- A `SlotRead.Count` of zero is a real count when `CountRead` is true.
- `FrameErr` does not void the EXP reading. It tells the readers that take their scale from
  the frame's height not to run on this frame.
- `NamePrint` is a picture of the name row that is only ever compared with another of the same
  run. It formats as a fixed phrase under every `fmt` verb, in JSON and as text, so that it
  cannot be logged by accident.

The smaller types (`MesosBox`, `MesosSpot`, `GlyphSpot`, `GlyphRun` with its `RunStatus`,
`BarLook`, `SlotSpot`, `SlotRead` with its `SlotKind`, `StarSlot`, `PotionHint`,
`PotionPicture`) are in `reading.go`, each with a comment per field. Which part runs at which
look is in [one look](../subsystems/one-look.md).

## valobj.Command

One write from the overlay or a hotkey. `Kind` says which of the other fields are used; the
rest are zero. `Kind.String()` is the name in the log.

| `CommandKind` | `String()` | Payload fields used |
|---|---|---|
| `CommandNone` | `none` | None. It is not run: `*valobj.ErrBadCommand` |
| `CommandStart` | `start` | None |
| `CommandPause` | `pause` | None |
| `CommandReset` | `reset` | None |
| `CommandSetNoReset` | `set-no-reset` | `On` |
| `CommandSetLogRun` | `set-log-run` | `On` |
| `CommandSetLevel` | `set-level` | `Level` |
| `CommandSelectArea` | `select-area` | `Area` (`Rect`, frame pixels; empty goes back to searching) |
| `CommandPickWindow` | `pick-window` | `Match` (`WindowMatch`; the API sends only its `ID`) |
| `CommandRenameMap` | `rename-map` | `EntryID`, `Text` |
| `CommandSetNote` | `set-note` | `EntryID`, `Text` |
| `CommandDeleteEntry` | `delete-entry` | `EntryID` |
| `CommandApplySettings` | `apply-settings` | None: the engine reads the stored settings again |
| `CommandSaveLog` | `save-log` | None |

Who sends each and what `Watch.HandleCommand` does with it is in
[the engine](../subsystems/engine.md).

`valobj.WindowMatch` is the rule that says which window is the game: `ID` (one window
outright), `Contains`, `Deny`, `OwnerMaxLayer`, `TitleMaxLayer`, `MinWidth`, `MinHeight`.
`DefaultWindowMatch()` is the rule msct starts with, and `domain.GameRule` makes the rule for
a picked application. The rule is explained in [one look](../subsystems/one-look.md).

## valobj.GameGeometry and valobj.Dock

`GameGeometry` is what the engine publishes; `Dock` is what `Desktop.Dock` makes of it and the
window's live bounds. How the overlay docks by them is in
[the overlay](../subsystems/overlay.md).

| `GameGeometry` field | Type | Meaning |
|---|---|---|
| `WindowID` | `uint32` | The window last found for the game, zero while none is. It stays while the window gives no picture |
| `Bands` | `Bands` | The black bands cut off the last picture, `Top` and `Bottom`, in window points |
| `PixelScale` | `float64` | Thinned pixels per point of the window. Zero before the first picture |
| `Measured` | `UIMeasure` | The last UI scale the readers matched: `Scale` (thinned pixels per design pixel), `Height` (the client area's height in points when measured), `Mode` (`UIMode`). `Measured()` is false until one was |

Every position in a `Dock` is in global points. Only `Found` is meaningful when `Found` is
false.

| `Dock` field | Type | Meaning |
|---|---|---|
| `Found` | `bool` | A window is the game |
| `OnScreen` | `bool` | False while that window is minimised, hidden or on another Space |
| `Layer` | `int` | The window's level, which the overlay must sit above |
| `Window` | `RectF` | The window's live frame, title bar included. Only compared with the last one |
| `Client` | `RectF` | The part the game draws in: no title bar, between the bands |
| `Scale` | `float64` | Points per design pixel |
| `Anchor` | `PointF` | The client area's bottom-right corner |
| `Strip` | `float64` | The free width right of the game's interface. Never negative |
| `Lift` | `PointF` | The client area's right edge on the top line of the game's interface |
| `Lifted` | `bool` | `Strip` is narrower than `LayoutRules.StripMin`: the card docks at `Lift` |

## valobj.Frame and the image types

| Type | Pixels | Layout |
|---|---|---|
| `Frame` | 8 bits per channel, sRGB, stored B, G, R, A | Row by row from the top left; the pixel at (x, y) starts at `Pix[y*Stride+x*4]`. `Stride` may be larger than `Width*4`. `Scale` is frame pixels per point (2 on a Retina display) |
| `Gray` | 8-bit, one channel | `Pix[y*Stride+x]`. What the text recognizer is shown |
| `Plane` | `float32`, one channel | `Pix[y*Stride+x]`. Intermediate results: brightness, correlation, blurred pictures |

A `Frame` from a `ports.Capture` is the whole window. A `Frame` from `GameWindow.Frame` is
exactly the client area, and the readers depend on that: they take the UI scale from its
height. The operations over these types are in [pixel](../subsystems/pixel.md).

`valobj.Repeat` (`N`, `X`, `Y`) says how a capture's pixels are repeated: every pixel of the
game's picture `N` times across and down, in blocks counted from pixel (`X`, `Y`).

## valobj.CaptureView

The picture behind "View capture". A published view is never changed.

| Field | Type | Meaning |
|---|---|---|
| `Image` | `*Frame` | The picture. `Boxes` are relative to its top left, in its own pixels |
| `Origin` | `Rect` | The part of the frame the picture shows, in frame pixels |
| `Boxes` | `[]ViewBox` | A `Rect` and a `Kind`: `"exp"`, `"pct"` or `"mesos"` |
| `Whole` | `bool` | The picture is the whole frame, shrunk, not a crop round the EXP line |
| `Shrink` | `int` | Frame pixels per pixel of the picture: 1 for a crop |
| `Mesos` | `*CaptureView` | The picture round the mesos box, shown under the first; nil while no box was seen |

`FrameRect` turns a rectangle on the picture into the rectangle of the frame it covers, which
is how a selection drawn on the view becomes `Command.Area`.

## Hotkeys

`valobj.Hotkey` is one key with its modifiers: `Ctrl`, `Option`, `Shift` and `Key` (`"0"` to
`"9"`, `"A"` to `"Z"`, `"F1"` to `"F12"`). It is valid with at least one modifier, or as a bare
F key; Command is never taken. `String()` writes it as the settings store it (`"Shift+1"`,
`"Ctrl+Option+K"`), and `ParseHotkey` reads that back.

| `HotkeyStatus` field | Meaning |
|---|---|
| `Supported` | False where msct has no hotkeys (not macOS), and before the adapter's first report |
| `Active` | The keys are registered: the game or msct is in front, they are on and not held |
| `Failed` | The actions whose key another application has |
| `Held` | The overlay holds the hotkeys off |

The actions are `entity.HotkeyAction` values, listed by `entity.HotkeyActions()` in the order
the settings show them. Where two stored keys clash, the earlier action keeps its key.

| Constant | Stored name | Default key | What a press does |
|---|---|---|---|
| `HotkeyStart` | `start` | `Shift+1` | Start, or Pause while started |
| `HotkeySave` | `save_log` | `Shift+2` | "Save to log" |
| `HotkeyReset` | `reset` | `Shift+3` | Reset |
| `HotkeySkip` | `skip` | `Shift+4` | Switches "Log this run" |
| `HotkeyLog` | `compact` | `Shift+5` | Opens or shuts the log's drawer |
| `HotkeyNoReset` | `no_reset` | none | Switches "No Reset" |
| `HotkeyClickThrough` | `click_through` | `Shift+6` | Switches click-through |

`HotkeyLog` is stored as `compact` because it took the place of an older action's key; the
story is in [the database reference](database.md).

## entity.Entry

One line of the farming log. Stretches of play with the same day, map, level, class and party
size add up in one entry.

| Field | Type | Column | Meaning |
|---|---|---|---|
| `ID` | `int64` | `id` | The row's identity; zero before the first save |
| `Date` | `string` | `date` | The local day, `2006-01-02` |
| `Map` | `string` | `map` | The map's name as shown, after any rename |
| `MapRead` | `string` | `map_read` | The name as it was read from the screen |
| `Level` | `int` | `level` | The character's level |
| `Job` | `string` | `job` | The class, such as "Bandit" |
| `Party` | `int` | `party` | The party size, 1 alone |
| `Exp` | `int64` | `exp` | EXP gained over `Seconds` |
| `Seconds` | `float64` | `seconds` | Counted time |
| `Estimated` | `bool` | `estimated` | Some of the EXP was estimated from a percent-only bar |
| `Mesos` | `int64` | `mesos` | Mesos gained over `MesosSeconds` |
| `MesosSeconds` | `float64` | `mesos_seconds` | The time between the inventory looks the mesos were counted from |
| `PotionCost` | `int64` | `potion_cost` | The price of the items used |
| `Potions` | `map[string]int` | `potions` | Item name to count, as a JSON object |
| `PotionSeconds` | `float64` | `potion_seconds` | The time items were counted over |
| `Stars` | `int64` | `stars` | Throwing stars used over `StarSeconds` |
| `StarSeconds` | `float64` | `star_seconds` | Above zero means the stars were counted, a count of zero included |
| `Note` | `string` | `note` | The user's note |
| `Updated` | `time.Time` | `updated_at` | When the entry was last written, as Unix milliseconds |

`Entry.PotionsUsed()` returns the items with a count above zero as `[]PotionCount`, in name
order.

## entity.Settings

What the user chooses in the overlay, stored through `domain.Settings` and kept across
launches. The stored keys and their formats are in [the database reference](database.md).

| Field | Type | Default | Meaning |
|---|---|---|---|
| `GapSeconds` | `int` | 15 | Seconds without an EXP gain before the session pauses. 1 to 3600 |
| `NoReset` | `bool` | false | Keeps the numbers across maps |
| `Opacity` | `int` | 95 | The overlay's opacity in percent. 60 to 100 |
| `UIScale` | `int` | 100 | The overlay's size in percent, one of `entity.UIScales()`: 60, 70, 80, 90, 100, 110, 125, 150, 175, 200. Not the game's UI scale |
| `X`, `Y`, `Placed` | `int`, `int`, `bool` | 0, 0, false | Where the pill was last put, in global points. `Placed` is false until it was put somewhere once. The card itself docks and is never stored |
| `ClickThrough` | `bool` | false | Clicks pass through the overlay to the game |
| `LogOpen` | `bool` | false | The log's drawer is open above the card |
| `GameOwner` | `string` | empty | The application whose window the user picked as the game. Empty: the usual rule |
| `AreaX`, `AreaY`, `AreaW`, `AreaH` | `int` | 0 | The selected area in frame pixels. A zero `AreaW` or `AreaH` means none (`HasArea()`) |
| `HotkeysOn` | `bool` | true | The global hotkeys are on |
| `Hotkeys` | `map[HotkeyAction]string` | `DefaultHotkeys()` | The key of each action, empty for none |
| `PotionsOn` | `bool` | true | Quick-slot items are counted |
| `PotionPrices` | `map[string]int64` | empty | The user's own prices by item name, in mesos |
| `StarsOn` | `bool` | true | Throwing stars are counted for the log |

The default of `GapSeconds` comes from `Rules.Session.GapSeconds`; every other default is
`entity.DefaultSettings()`. The bounds are constants beside the type (`MinOpacity`,
`MaxOpacity`, `MinGapSeconds`, `MaxGapSeconds`, `MaxCoordinate`), which the overlay shares.

## entity.Window

One window on the desktop as the window server lists it. The frame is in global points.

| Field | Type | Meaning |
|---|---|---|
| `ID` | `uint32` | The window server's number (a `CGWindowID` on macOS). What `ports.Capture` takes |
| `PID` | `int32` | The process that owns the window |
| `Owner`, `Title` | `string` | The application's name and the window's title. `Title` is empty without the Screen Recording permission |
| `Layer` | `int` | The window's level; ordinary windows are on layer 0 |
| `X`, `Y`, `Width`, `Height` | `float64` | The frame, title bar included |
| `OnScreen` | `bool` | False for a minimised or hidden window |

## The catalogues

Catalogue data is parsed once at start by `cmd/msct` and injected into the domain object that
needs it; nothing looks a catalogue up globally. A file that does not parse, or lacks what a
reader needs, is `*entity.ErrBadAsset`. All lengths are in design pixels.

| Type | Parsed from | Constructor | Given to | What it holds |
|---|---|---|---|---|
| `ExpFont` | `assets/exp_font.json` | `ParseExpFont` | `NewExpReader` | The EXP bar's font: `Glyphs` (`ExpGlyph`) for the ten digits and `,.[]%`, the label "EXP." (`ExpLabel`), the bracket colour, the design area and where the first digit starts |
| `BadgeFont` | `assets/fonts_v2/badge.json` | `ParseBadgeFont` | `NewLevelBadge` | The ten digits of the "LV." badge, one tile each |
| `GlyphFont` | `assets/fonts_v2/mesos.json`, `assets/fonts_v2/potion_count.json` | `ParseGlyphFont` | `NewMesosBox`; `NewPotionBar` and `NewUseTab` | A small bitmap font: `Glyphs` (`Glyph`), the fill colour of each row, the outline and its rule (`GlyphOutline`), and `Styles`, where a part puts its text |
| `FilterBar` | `assets/filter_bar.bar.png` | `ParseFilterBar` | `NewFilterWatch` | The status bar at 1x in grey, 820 x 46, which the filter probe compares with |
| `PartyShape` | `assets/party_shapes.json` | `ParsePartyShape` | `NewPartyBars` | The HP-bar frame of one party member (`Dark`, `Light`), the `Pitch` between rows and the panel round them (`PartyPanel`) |
| `PotionTable`, `PotionItem` | `assets/potion_table.json` | `ParsePotionTable` | `NewPotionBar`, `NewSession` (`WithPotionTable`), `api.WithPotionTable` | The items that can sit on the quick slots: name, `ItemID`, `Kind` (`PotionConsumable`, `PotionSkill`, `PotionOther`), `Category`, `Price` (zero as shipped) and icon fingerprints. `Aliases` maps a name to the name used instead. `Counted()` is the items whose uses are counted |
| `StarTable`, `StarItem` | `assets/star_table.json` | `ParseStarTable` | `NewUseTab` | The throwing stars (`StarThrowing`) and the decoys beside them (`StarDecoy`), each with icon fingerprints: `Seen`, `SeenFiltered`, `Reference` |
| `Level` | none: `DefaultLevels()` in `level.go` | none | `NewLevels` | The EXP table: `Number` and `Need`, levels 1 to 99 |
| `GameMap` | none: `DefaultMaps()` in `gamemap.go`, which is empty | none | `NewMaps` | A map's `Name` and whether it is a `Town`. msct ships no list; `assets/NOTICE.md` says why |

`entity.DefaultJobs()` is the class names the status bar can show, given to `NewJobName`. An
icon fingerprint is `PotionFingerprintLen` (45) numbers about an icon's colours and shape; no
game art is kept. What each asset file is and where it came from is in `assets/README.md`.

## See also

- [Ports](ports.md): the interfaces these types pass through.
- [Errors](errors.md): the error types a `Reading` carries.
- [The database](database.md): how an `Entry` and the `Settings` are stored.
- [The session](../subsystems/session.md): how a `Snapshot` is made.
- [One look](../subsystems/one-look.md): how a `Reading` is made.
- [Glossary](glossary.md): the words used here.
- [Show a new value](../howto/show-a-new-value.md) and
  [add a setting](../howto/add-a-setting.md).
