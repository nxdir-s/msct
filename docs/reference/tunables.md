# Tunables

Every threshold a reader or a tracker decides by is a field of `domain.Rules`, and this page
says where each group lives and what the values most likely to be touched are. It also says
what must hold before and after a value is changed.

Source: `internal/core/domain/rules.go`, `rules_readers.go`, `rules_mesos.go`, `rules_text.go`,
`rules_party.go` and `rules_stars.go`. Every value printed here is the one in the body of
`DefaultRules()` or of the `default...Rules()` function it calls. Production wires
`DefaultRules()` through `internal/platformrules.Adjust`, which changes one value on Windows
(`Window.MaxTitleBar`, below) and none elsewhere.

The six files hold about 2,500 lines, most of them comments that say what each field means.
This page lists the hundred or so values that matter most; **the rest are in the files, each
with its comment**. When a number here and a number in the code differ, the code is right.

## The groups

`Rules` is a struct of 26 sub-structs. A domain constructor takes the whole `Rules` and keeps
the groups it needs.

| Field of `Rules` | Type | File | What it governs | Explained in |
|---|---|---|---|---|
| `Layout` | `LayoutRules` | `rules.go` | The design area, the UI scales a window allows, where the EXP line is searched, where the game's interface ends (for the dock) | [exp](../subsystems/exp.md), [overlay](../subsystems/overlay.md) |
| `Finder` | `ExpFinderRules` | `rules.go` | The colour finder of the EXP line | [exp](../subsystems/exp.md) |
| `Digits` | `ExpDigitsRules` | `rules.go` | The digit reader: scores, scale steps, blurs | [exp](../subsystems/exp.md) |
| `Levels` | `LevelRules` | `rules.go` | How a reading is matched to the EXP table | [exp](../subsystems/exp.md) |
| `Tracker` | `TrackerRules` | `rules.go` | From readings to gains: learning the requirement, deaths, level-ups, rates | [exp](../subsystems/exp.md) |
| `Session` | `SessionRules` | `rules.go` | When the session pauses by itself and what it says | [session](../subsystems/session.md) |
| `Window` | `WindowRules` | `rules.go` | Which window is the game, the title bar, the bands, repeated captures | [one look](../subsystems/one-look.md) |
| `Screen` | `ScreenRules` | `rules.go` | Where one look searches, what it remembers, how often each part runs | [one look](../subsystems/one-look.md) |
| `Shape` | `ShapeRules` | `rules_readers.go` | The shape finder of the EXP line | [exp](../subsystems/exp.md) |
| `Badge` | `BadgeRules` | `rules_readers.go` | The level badge reader | [exp](../subsystems/exp.md) |
| `Name` | `NameRules` | `rules_readers.go` | The name print and how two are compared | [exp](../subsystems/exp.md), [session](../subsystems/session.md) |
| `Filter` | `FilterRules` | `rules_readers.go` | Telling whether the game's filter is on | [exp](../subsystems/exp.md) |
| `Glyph` | `GlyphRules` | `rules_mesos.go` | The glyph run reader (mesos digits, item counts) | [mesos](../subsystems/mesos.md) |
| `Mesos` | `MesosRules` | `rules_mesos.go` | Finding and reading the mesos box | [mesos](../subsystems/mesos.md) |
| `Money` | `MoneyRules` | `rules_mesos.go` | Telling an open shop, storage or trade window by its buttons | [mesos](../subsystems/mesos.md) |
| `Meso` | `MesoRules` | `rules_mesos.go` | The mesos tracker: confirming counts, jumps, rates | [mesos](../subsystems/mesos.md) |
| `Text` | `TextRules` | `rules_text.go` | How free text is asked of the text recognizer | [map and class](../subsystems/map-and-class.md) |
| `Maps` | `MapsRules` | `rules_text.go` | Holding a name read against the game's map list | [map and class](../subsystems/map-and-class.md) |
| `Map` | `MapNameRules` | `rules_text.go` | Finding the minimap's info box and its name line | [map and class](../subsystems/map-and-class.md) |
| `Job` | `JobRules` | `rules_text.go` | Finding the class name in the status bar | [map and class](../subsystems/map-and-class.md) |
| `Journal` | `JournalRules` | `rules_text.go` | How the farming log is kept | [journal](../subsystems/journal.md) |
| `Party` | `PartyRules` | `rules_party.go` | Counting the party list's HP bars, and the colour count | [party and items](../subsystems/party-and-items.md) |
| `Potion` | `PotionRules` | `rules_party.go` | Finding the quick slots and reading what they hold | [party and items](../subsystems/party-and-items.md) |
| `Potions` | `PotionTrackerRules` | `rules_party.go` | Counting uses from the slots' counts | [party and items](../subsystems/party-and-items.md) |
| `Stars` | `StarRules` | `rules_stars.go` | Reading the inventory's Use tab for throwing stars | [party and items](../subsystems/party-and-items.md) |
| `StarTrack` | `StarTrackerRules` | `rules_stars.go` | Counting throwing stars used | [party and items](../subsystems/party-and-items.md) |

`Meso` and `Mesos`, `Map` and `Maps`, `Potion` and `Potions` are easy to mix up: in each pair
one reads the picture and the other counts or compares.

Units, as the struct comments give them: hue, saturation and value are OpenCV's 8-bit ones
(hue 0 to 179, the others 0 to 255); "digit heights" are multiples of the EXP digit height;
"design pixels" are pixels of the 1024 x 768 design area; a "share" is a fraction of 1.

## Layout

| Field | Value | Meaning |
|---|---|---|
| `DesignWidth`, `DesignHeight` | 1024, 768 | The area the game lays its interface out on |
| `IdealDoubleHeight` | 1440 | The window height from which UI Size "Ideal" draws at 2x |
| `SearchStrip` | 0.22 | The share of the window, from the bottom, searched for the EXP line |
| `GlyphHeightNear` | 1.5 | How close a measured digit height must be to a mode's expected one |
| `HUDRight`, `HUDTop` | 400, 172.6 | The right and top edge of the game's interface, in design pixels from the window's bottom centre. Right of it and above it the overlay may dock |
| `StripMin` | 80 | The narrowest strip, in points, the card docks in. Below it the card is lifted |

`DefaultGlyphHeights` is a table of measured digit heights by window height; it is in the
file.

## Finder

| Field | Value | Meaning |
|---|---|---|
| `GreenMinHue`, `GreenMaxHue`, `GreenMinSat`, `GreenMinVal` | 26, 50, 90, 110 | A pixel is bracket green inside this range |
| `WhiteMaxSat`, `WhiteMinVal` | 70, 140 | A pixel is digit white below this saturation and from this value |

The other fields describe the shapes of brackets, digits and the label "EXP.".

## Digits

| Field | Value | Meaning |
|---|---|---|
| `ScaleStep` | 1.005 | The ratio between two scales that are tried |
| `MinScore` | 0.80 | The correlation each digit needs with the digit it was read as |
| `MinLead` | 0.025 | How far ahead of the runner-up a digit must be |
| `MinLine` | 0.85 | The correlation the whole drawn line needs with the picture |
| `MinLabel`, `MinOpen` | 0.80, 0.70 | The correlation the label "EXP." needs, and the opening bracket on a percent-only bar |
| `BlockNear`, `BlockMinScale` | 0.005, 2 | How close to a whole number the fitted scale must be, and the smallest whole scale, for the line to be drawn block for block as well |

## Levels

| Field | Value | Meaning |
|---|---|---|
| `Tolerance` | 0.002 | How far, as a share, a requirement worked out from a reading may be from a level's |
| `MinPercent` | 0.2 | Below this percentage a reading holds too little EXP to tell a level |

## Tracker

Shares are of the level's EXP requirement; "reads" are readings fed to the tracker.

| Field | Value | Meaning |
|---|---|---|
| `TableMinPercent`, `TableReads` | 0.5, 2 | From this percentage a clean reading may name its level in the table; this many in a row naming the same level lock its requirement in |
| `DeathMin`, `BigChange` | 0.01, 0.15 | A drop between these two shares is a death |
| `ConfirmReads` | 2 | Readings that must show a death before it counts |
| `DropReads` | 8 | How often a drop bigger than `BigChange` must show before the tracker carries on from it, uncounted |
| `LevelUpPercentDrop` | 30 | A fall of more than this many points, with the EXP going down, is a level-up candidate |
| `LevelUpReadsKnown`, `LevelUpReadsUnknown` | 2, 5 | Readings in a row that confirm a level-up, with the next requirement known from the table and without |
| `PercentLevelUpReads` | 2 | Badge reads in a row that make a wrap on a percent-only bar a level-up |
| `WrapWaitReads` | 40 | Readings after an unexplained wrap before the level is unknown again |
| `RollingSeconds` | 300 | The window of the "last 5 min" rate |
| `RollingMinSeconds` | 30 | How far apart its gains must be before that rate is shown |
| `RateMinSeconds` | 10 | The counted time the session rate needs |

## Session

| Field | Value | Meaning |
|---|---|---|
| `GapSeconds` | 15 | Seconds without an EXP gain that pause the session. The default of the stored setting |
| `AlertRejections` | 5 | Readings in a row the tracker turned down before the status says so |
| `LookAgainRejections` | 10 | After this many the EXP bar is searched for again |
| `LevelUpNoteSeconds`, `DiedNoteSeconds` | 6, 30 | How long the status speaks of a level-up and of a death |
| `MaxToLevelHours` | 100 | The longest time to the next level worth showing |
| `LevelFailsForFallback` | 3 | Badge reads in a row without a level that open the field to type it in |
| `CharacterLooks` | 2 | Name prints in a row that differ before it is another character |
| `StaleLevelSeconds` | 6 | After that, how long a reading with the old level is not believed |
| `MapHiddenSeconds` | 3 | The map name out of sight this long: the status says so and the log holds back |
| `MapBlindSeconds` | 45 | Out of sight this long: the session pauses |

## Window

| Field | Value | Meaning |
|---|---|---|
| `Match` | `valobj.DefaultWindowMatch()` | The rule that tells the game's window from the others |
| `Resolutions` | 800 x 600, 1024 x 768, 1280 x 720, 1280 x 960, 1366 x 768, 1600 x 900, 1600 x 1200, 1920 x 1080, 1920 x 1200, 2560 x 1440 | The client sizes the game offers |
| `MaxTitleBar` | 60; 0 on Windows | A window as wide as a resolution and up to this many points taller has a title bar on top. On Windows `internal/platformrules.Adjust` sets it to 0, because `adapters/win32` reports the client area as the frame: there is no title bar to cut. `cmd/msct`, `tools/doctor` and `tools/capture` all wire `DefaultRules()` through `Adjust` |
| `InsetTop` | -1 | Zero or more: cut exactly that many pixel rows off every capture. Negative: measure. `tools/replay -inset-top` sets it |
| `BandMin` | 8 | The fewest pure black rows at the bottom of a capture that are taken for a full-screen band |
| `Repeats` | 3, 2 | How many times a capture's pixels may be repeated, the largest first |
| `RepeatLooks` | 8 | Captures in a row that must look repeated before a size seen not to be is read thinned |

## Screen

The pacing fields, with their values and what each part waits for, are in one table in
[one look](../subsystems/one-look.md); they are only named here.

| Purpose | Fields |
|---|---|
| The EXP search | `MissesToSearch`, `WholeSearchSeconds`, `ShapeStripSeconds`, `ShapeSearchSeconds` |
| The remembered spot (digit heights) | `BoxLead`, `BoxLeadPercentOnly`, `BoxTail`, `BoxHalfHeight` |
| The shape finder's spot | `SpotLead`, `SpotTail`, `SpotHalfHeight`, `SpotMove` |
| "View capture" | `ViewLead`, `ViewTail`, `ViewHalfHeight`, `WholeViewWidth` |
| The frame check and a broken part | `ScaleTolerance`, `PartPauseSeconds` |
| Name print and level badge | `NameSeconds`, `LevelConfirmSeconds`, `LevelRecheckSeconds`, `LevelRetrySeconds`, `LevelRetrySlowSeconds`, `LevelRestSeconds`, `LevelFailsSlow`, `LevelFailsRest` |
| Mesos and money windows | `MesosScanSeconds`, `MesosSearchSeconds`, `MoneyScanSeconds`, `MoneyGraceSeconds`, `MesosPadAcross`, `MesosPadUp`, `MesosSameScale` |
| Map name | `MapSearchAcross`, `MapSearchDown`, `MapSearchSeconds`, `MapSearchHiddenSeconds`, `MapChangedSeconds`, `MapReadSeconds`, `MapReadHiddenSeconds`, `MapHiddenSeconds` |
| Class, quick slots, stars | `JobSeconds`, `JobRetrySeconds`, `PotionSeconds`, `PotionNoBarSeconds`, `StarsSeconds` |

The values that are not pacing:

| Field | Value | Meaning |
|---|---|---|
| `BoxLead`, `BoxTail`, `BoxHalfHeight` | 1.0, 6.0, 1.4 | The room kept round the line's box in the remembered spot (`BoxLeadPercentOnly` is 5.5, so the label stays in it) |
| `ScaleTolerance` | 0.0075 | How far, as a share, the scale the EXP digits were read at may be from the nearest UI scale the frame's height allows. Beyond it: `*valobj.ErrFrameGeometry` |
| `PartPauseSeconds` | 60 | How long a reader part rests after it panicked |
| `WholeViewWidth` | 640 | The width the whole frame is shrunk to at most for "View capture" when no EXP line was found |

`Screen.MapHiddenSeconds` and `Session.MapHiddenSeconds` are two fields with one value, 3.

## Shape, Badge, Name, Filter

| Field | Value | Meaning |
|---|---|---|
| `Shape.MinGlyph`, `Shape.MaxGlyph` | 5, 34 | A line with a number has digits this many pixels tall |
| `Badge.MaxError` | 0.006 | The largest mean squared error at which a badge digit is read |
| `Badge.ErrorRatio`, `Badge.ErrorGap` | 3.0, 0.012 | The runner-up's error must be this many times it, and this much more |
| `Badge.MaxLevel` | 250 | The highest level a badge can show |
| `Name.Same` | 0.75 | The correlation at which two parts of two name prints match |
| `Name.MinParts` | 3 | Matching parts needed to tell |
| `Filter.MinScale` | 1.05 | Below this UI scale the interface is drawn 1:1 and the filter changes nothing |
| `Filter.MatchMin` | 0.72 | How well a probe must match the stored status bar to be the bar |
| `Filter.BrightSplit` | 0.088 | A probe is filtered when more than this share of its pixels is `BrightLevel` (250) or brighter |
| `Filter.Votes` | 3 | Agreeing probes in a row that set the state |
| `Filter.EverySeconds`, `Filter.RunSeconds` | 2, 30 | A probe is taken this often; votes further apart than the second do not make a run |

## Glyph, Mesos, Money

| Field | Value | Meaning |
|---|---|---|
| `Glyph.Tolerance` | 40 | A pixel agrees with a drawn character when no channel is further off |
| `Glyph.Agree` | 0.97 | The share of a character's sure-ink pixels that must agree |
| `Glyph.Weak` | 0.45 | A cell after the text in which some character reaches this holds something unread: no answer |
| `Mesos.LineWidths` | 144, 92 | The frame's width from line to line, in design pixels: the inventory's box, the shop's |
| `Mesos.FitOK`, `Mesos.FitGap` | 0.45, 0.12 | A digit fits at this error or less, and the next best must be this much worse |
| `Mesos.FitComma` | 0.65 | The error at which a comma fits |
| `Mesos.CommaRooms` | 4, 3 | The design pixels a comma may take between two groups, tried in order |
| `Mesos.MaxDigits` | 12 | The longest number read |
| `Money.MinAspect`, `Money.MaxAspect`, `Money.MinFill` | 2.5, 7, 0.6 | A button is this many times as wide as tall, and filled this much with its colour |

## Meso

| Field | Value | Meaning |
|---|---|---|
| `GapSeconds` | 120 | Not looked at for longer than this, a big rise is believed to be mesos earned |
| `RollingSeconds` | 300 | The stretch the recent rate covers |
| `AgreeFloor`, `AgreeShare` | 1000, 0.02 | Two readings could both be right when they differ by at most the floor, or this share of the earlier one |
| `JumpShare`, `JumpShareDigits` | 0.5, 0.1 | A change by more than this share of the larger count is a jump, not mesos picked up; the second applies when the number of digits changed |
| `BigFloor`, `BigShare` | 10000, 0.05 | A change is big when it is more than both |
| `Confirm` | 2 | Readings in a row that must agree for a new count |
| `ConfirmBig` | 3 | The same for a big change |
| `ConfirmSame` | 3 | The first count, a jump and a digit change need the very same number this many times |
| `ConfirmTenfold` | 8 | The same when the count went to about ten times or a tenth of the old one |
| `RateSeconds`, `RecentSeconds` | 30, 60 | The counted time the rate per hour and the recent one need |

## Text, Maps, Map, Job

| Field | Value | Meaning |
|---|---|---|
| `Text.TimeoutSeconds`, `Text.PauseSeconds` | 15, 60 | The bound on one batch of pictures, and how long the recognizer is left alone after a failure |
| `Text.Heights` | 36, 48, 60 | The letter heights, in pixels, a line is enlarged to; at each it is shown twice |
| `Maps.Allowed`, `Maps.AllowedLong`, `Maps.LongKey` | 1, 2, 24 | Letters off at which a listed name is still taken for one read; the second from a key this long |
| `Map.MinVotes` | 2 | Tries that must give the map name |
| `Map.PrintChanged` | 0.04 | Two prints that differ in more than this share of their pixels show different names |
| `Job.MinVotes`, `Job.KeepVotes` | 2, 3 | Tries that must agree on the class; tries needed to keep a name like none on the list |
| `Job.Alike` | 0.72 | How alike (0 to 1) the answer must be to a class of the list |

## Journal

| Field | Value | Meaning |
|---|---|---|
| `BlockSeconds` | 300 | Seconds of non-stop EXP gain that make one stretch |
| `MesoStartSeconds` | 2 | How long before a stretch began a mesos or stars look may be to start it |
| `MaxMapLength`, `MaxNoteLength` | 200, 4000 | The longest map name and note kept on a line |
| `Alike` | 0.85 | How alike a name read must be to a name of the log to be taken for it |
| `FlushMinSeconds` | 60 | The shortest open stretch written when msct stops |
| `JustLoggedSeconds`, `SaveNoteSeconds` | 8, 8 | How long the log says a line was just written, and what came of a "Save to log" |
| `RetrySeconds` | 30 | How long a write that failed waits before it is tried again |

## Party, Potion, Potions

| Field | Value | Meaning |
|---|---|---|
| `Party.HoldLooks` | 5 | Looks in a row without a list a party count is kept for |
| `Party.MaxMembers` | 6 | The most a list holds |
| `Party.ShareOK`, `Party.CorrOK` | 0.95, 0.85 | A bar is found when this share of its trusted pixels agree and the picture follows it with this correlation |
| `Party.ShareLike` | 0.75 | A partial match from here is list-like: unclear, not "no list" |
| `Party.WeakLow`, `Party.WeakHigh` | 1.01, 1.35 | The UI scales between which the frame is too thin: the colour count answers |
| `Potion.AcceptMax`, `Potion.MinRatio` | 0.60, 1.5 | The best item counts when it is this close and the runner-up this many times farther |
| `Potion.UnseenMax`, `Potion.UnseenRatio` | 0.30, 3.0 | The same for an item never recorded on a real slot |
| `Potion.CountIconMax` | 0.40 | A count under 1000 is kept only from a slot whose icon is this close to its item |
| `Potions.MaxStep` | 10 | A drop bigger than this must be seen twice |
| `Potions.DrinkRate` | 4 | The most a stack loses in a second |
| `Potions.RateMinSeconds`, `Potions.RateMaxSeconds` | 1, 60 | The shortest and longest time that rate is judged over |
| `Potions.LookGapSeconds` | 60 | No look for this long starts every stack over |
| `Potions.UnseenSeconds` | 60 | Counting this long without a look at the bar and the cost says so |

## Stars, StarTrack

| Field | Value | Meaning |
|---|---|---|
| `Stars.Columns`, `Stars.Rows` | 5, 6 | The Use grid |
| `Stars.StarMax`, `Stars.Lead`, `Stars.StarFar` | 0.30, 0.30, 0.80 | A slot holds stars when its icon is this close to a star and a decoy this much farther; it holds none when it is this far from every star. In between the look is unclear |
| `Stars.CountAgree` | 0.94 | The glyph reader's `Agree` for the counts |
| `StarTrack.ConfirmLooks` | 2 | Looks in a row that must show the same slots and counts before they are believed |
| `StarTrack.MaxPerSecond`, `StarTrack.Slack` | 6, 20 | A drop is at most this many stars a second since the last believed look, plus the slack |

## What is not in Rules

`Rules` is the domain's. A few numbers outside it are constants beside the code that uses
them, because they belong to an adapter or to the runtime:

| Constant | Value | Where |
|---|---|---|
| `engine.DefaultTick`, `config.DefaultTick` | 1.5 s | The time from one look to the next. `MSCT_TICK` changes it: see [configuration](configuration.md) |
| `engine.DefaultRetry`, `engine.MinPause`, `engine.StopTimeout` | 5 s, 100 ms, 5 s | `internal/engine/engine.go` |
| `screencapturekit.DefaultTimeout`, `vision.DefaultTimeout` | 3 s, 15 s | The wait for the system in each adapter |
| `sqlite.DefaultBusyTimeout`, `sqlite.DefaultKeep` | 5 s, 7 | See [the database](database.md) |
| `entity.MinOpacity`, `MaxOpacity`, `MinGapSeconds`, `MaxGapSeconds`, `MaxCoordinate` | 60, 100, 1, 3600, 100000 | The bounds of what the user may choose, in `internal/core/entity/settings.go` |

## Changing a value

The rules of the game:

1. **A tunable lives only in `Rules`.** A threshold written as a number inside a reader is a
   bug. A new one becomes a field of the right group, with a comment that says what it is and
   in which unit, and a value in that group's default function.
2. **Production wires `DefaultRules()`**, once, in `cmd/msct/main.go`. So do `tools/replay`,
   `tools/readframe` and `tools/doctor`; the replay changes one field, `Window.InsetTop`.
3. **Every domain constructor takes its `Rules` first.** Nothing reads a default globally.
4. **Tests build their own.** A test that needs another value copies `DefaultRules()` and
   changes the field (`rules.Glyph.BankCells = 300`), and gives that copy to the constructor.
5. **No threshold is loosened to make a picture read.** A reader that is not sure declines,
   and a declined picture costs one look. A wrong reading costs the session's numbers.

The fifth rule is held by numbers. The "Accuracy" table of the [README](../../README.md)
counts every reader's pictures as read right, declined and wrong, and the wrong column is
zero in every row. It must still be zero after a change. The tests that produce the table,
all in `internal/core/domain`:

| Row | Test |
|---|---|
| EXP line, drawn variants | `TestExpReaderNeverReadsADamagedBarWrong` |
| EXP line, hostile pictures | `TestExpReaderOnHostilePictures` |
| Level badge | `TestLevelBadgeReadsTheRecordedScenes` |
| Mesos box | `TestMesosBoxReadsTheRecordedScenes` |
| Digit runs | `TestGlyphRunReadsTheRecordedSlots` |
| Party list | `TestPartyBarsOnTheRecordedScenes` |

Four of them also assert their counts, so a change that moves a picture from "read right" to
"declined" fails until the test and the README are brought up to date on purpose. Which ones,
and what each reads, is in [testing](../guides/testing.md).

Before and after a change, run a drawn replay and compare the two outputs. The clock is the
frames', so any difference is the change:

```
GOOS=darwin go run ./tools/replay testdata/replay/session-1x > before.txt
# change the value
GOOS=darwin go run ./tools/replay testdata/replay/session-1x > after.txt
diff before.txt after.txt
```

Pick the session that exercises the group: `mesos-1x` for `Mesos` and `Meso`, `percent-1x`
for `Badge` and the percent-only fields of `Tracker`, `maps-1x` for the text groups and
`Journal`, `party-potions-1x` for `Party`, `Potion` and `Potions`, `window-2x` for `Window`.
The tests of `tools/replay` hold each session to its `expected.json`, and
`TestReplayIsDeterministic` holds that two runs are the same. Then `task test`.

A value that only changes how often something runs (the `...Seconds` of `Screen`) is safe for
the readings and not for the cost: `BenchmarkScreenLook` measures one look.

## See also

- [One look](../subsystems/one-look.md): the pacing table for `Rules.Screen`.
- [Conventions](../guides/conventions.md): why tunables and catalogues are injected.
- [Testing](../guides/testing.md): the tests behind the accuracy table.
- [Dev tools](../guides/dev-tools.md): `tools/replay` and the drawn sessions.
- [How msct counts](../rules.md): the same rules in the user's words.
- [Configuration](configuration.md): what is set from outside the code.
