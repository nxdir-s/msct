---
title: "Session"
menuTitle: "Session"
description: "How msct's Session turns readings into the numbers on the card: its states, the idle pause, the map rules, the character check, a typed level, and the snapshot it builds."
keywords:
  - msct
  - session
  - snapshot
  - tracker
  - state
weight: 500
---

# Session

`Session` is the object that turns readings into the numbers on the card.
It holds the four trackers, decides when counting stands still by itself, keeps the numbers to one map and one character, and builds the snapshot the overlay draws.
This page says what it does with a reading, in order, and why.

`Session` holds state and belongs to the engine goroutine.
It's never stored: a new launch starts from zero, and so does `Reset`.
It takes time only as `now` arguments.

It holds an `ExpTracker` ([EXP line](../exp-line/index.md)), a `MesoTracker` ([Mesos](../mesos/index.md)), and a `PotionTracker` and a `StarTracker` ([Party and items](../party-and-items/index.md)).
Those pages own the trackers' rules, and this one says only where `Session` calls them.

## States

`valobj.SessionState` is the word behind the status pill.
It has five values.
A gain on another map and another character also start the numbers over; the following sections say how.

```mermaid
stateDiagram-v2
    [*] --> StateWaiting
    StateWaiting --> StateReady: the EXP the level takes is known
    StateWaiting --> StateTracking: it is known and Start was pressed
    StateReady --> StateTracking: Start
    StateTracking --> StatePaused: Pause
    StateTracking --> StatePaused: no EXP gain for the gap
    StateTracking --> StatePaused: left the map
    StateTracking --> StatePaused: map name out of sight too long
    StatePaused --> StateTracking: Start
    StatePaused --> StateTracking: an EXP gain ends a pause the session took by itself
    StateTracking --> StateAlert: five readings in a row turned down
    StateAlert --> StateTracking: a reading is trusted, or the count starts over at ten
    StateReady --> StateWaiting: Reset
    StateTracking --> StateWaiting: Reset
    StatePaused --> StateWaiting: Reset
```

The state isn't stored.
`Session.state` works it out for every snapshot, and the first line that holds wins:

| Order | When | State | Pill |
|---|---|---|---|
| 1 | `Rules.Session.AlertRejections` (5) readings in a row were turned down | `StateAlert` | "Can't read the EXP bar" |
| 2 | The EXP the level takes is not known yet | `StateWaiting` | "Reading your EXP bar" |
| 3 | A level-up in the last `LevelUpNoteSeconds` (6) | `StateTracking` | "Level up!" |
| 4 | The session waits by itself (idle, off the map, map name out of sight) | `StatePaused` | "Paused" |
| 5 | "No Reset" is on | Tracking, Paused or Ready | the same words with "· No Reset" |
| 6 | The stopwatch runs | `StateTracking` | "Tracking · Lv 58", or "Tracking" |
| 7 | Time was counted and the stopwatch stands | `StatePaused` | "Paused" |
| 8 | Otherwise | `StateReady` | "Ready" |

So the alert outranks everything.
The state diagram draws it from `StateTracking`, but five readings turned down raise it from any state, and it gives way to whatever the table says next.

On top of this, `Watch` writes the look's own problem over the state when a look had no picture.
No game and a minimised game are `StateWaiting`, and no permission and a failed capture are `StateAlert` ([One look](../one-look/index.md)).
The numbers underneath are untouched.

One flag of the snapshot says more than the state does.
`Snapshot.Started` is true from Start to Pause, also while the session waits by itself, which is why the button then says Pause and not Start.
Inside, that's the field `on`, and `waiting` holds the reason: `waitIdle`, `waitMap`, or `waitBlind`.

## Start, Pause, and Reset

- **`Start(now)`** starts or resumes counting.
  `on` is set, any wait ends, and the last gain is taken as `now`.
  The numbers are for the map the character is on, unless they already are for one.
  msct never starts by itself (`TestSessionCountsNothingBeforeStart`).
  `Watch` also writes the stretch a Pause parked, asks the screen for the map name (`Screen.RequestMap`), and restarts the journal's clock.
- **`Pause(now)`** stops the stopwatch until the next Start.
  It tells the mesos and potion trackers, because a trip to town may follow ([Mesos](../mesos/index.md)).
- **`Reset()`** clears the numbers, the level, what's known of the character, and the map the numbers are for.
  It clears every note but the one about a switch just thrown, puts the party size back to unread, and switches "Log this run" back on.
  What the settings gave stays: the gap, "No Reset", the potion and star switches, and the prices.
  `Watch.reset` also restarts the journal's clock, and makes the screen forget every place and the badge's level, since they belong to the old session.

## Clock and idle pause

The clock is the `ExpTracker`'s stopwatch (`Snapshot.Elapsed`).
Time spent paused never counts, and the session pauses by itself so that standing still doesn't thin the rate:

- `Session.tick` runs first in every `Observe`, with or without a reading.
  When the session is on, the stopwatch runs, and the last gain is more than `Rules.Session.GapSeconds` (15) ago, it waits (`waitIdle`).
- **The time is taken back.**
  `Session.wait` stops the stopwatch as of the last gain, not as of now, so the idle seconds leave `Elapsed` again (`TestSessionPausesByItselfAndCarriesOn`).
- **The next gain carries on.**
  In `Session.feed`, a reading that shows more EXP than the last trusted one (or a level-up) while the session waits starts the stopwatch again.
  That gain isn't counted: the tracker stood still when it came, and counts nothing then.
  The tick runs before the reading is fed for exactly this reason.
  A gain arriving after the gap then finds the session paused and restarts it, instead of counting EXP that came in during the pause (`TestSessionGainAfterTheGapRestartsWithoutCounting`).
- **`SetGap(seconds)`** changes the gap ("Pause after no EXP for" in Settings).
  `Watch` calls it when it applies the stored settings; zero or less is ignored (`TestSessionSetGapAndWhatTheSnapshotSays`).
  The same number goes to the journal in `LogFeed.GapSeconds`, so a stretch of the log ends when the session pauses.

An idle pause, on the same map, leaves nothing out of the mesos.
Any other wait makes the mesos count stale, because a shop or a trade may follow ([Mesos](../mesos/index.md)).

## Map rules

The numbers are for one map.
`Session` keeps four names:

- `here`: the map the character is on.
- `mapName`: the map the numbers are for.
- `shown`: the last name read, kept while the name is out of sight.
- `mapRead`: the same as it was read.

The name arrives already spelt the way the log names maps, through `Journal.Canonical` in `Watch`.
How it's read is on [Map name and class](../map-name-and-class/index.md).

| What the look shows | What the session does |
|---|---|
| The first name after Start | The numbers are for that map |
| Another name while counting | It waits (`waitMap`): "you left the map" |
| An EXP gain while it waits, on the map the numbers are for | It carries on |
| An EXP gain while it waits, on another map | The numbers start over for the new map (`ExpTracker.StartOver`, and the mesos, potions, stars and net with them), then it carries on. `ObserveResult.MapChanged` |
| The name out of sight for `MapHiddenSeconds` (3) | Still counting. `Snapshot.MapHidden` and `LogFeed.Hidden` are set, the status line says so, and the log holds back |
| The name out of sight for `MapBlindSeconds` (45) | It waits (`waitBlind`): the map may have changed unnoticed |
| The name back in sight | `waitBlind` becomes `waitMap`, so the usual rule decides at the next gain. The status line says "back" for `MapBackNoteSeconds` (6) |

Three details matter.

- Off the map the session waits; it doesn't start new numbers at once.
  A shop room has a map name of its own.
  Going in pauses, coming back carries on with the same numbers, and only an EXP gain on another map starts new ones (`TestSessionMapLeavingTheMapPauses`, `TestSessionMapShopRoomWithItsOwnName`, `TestSessionMapNewMapStartsFreshNumbers`).
- A gain never ends a blind wait, because it could come from another map (`TestSessionMapBlindPauses`, `TestSessionMapHiddenThenBlindThenBack`).
- How long the name has been out of sight comes from `Reading.MapSeenAt`.
  While that's zero (never seen, or the map part resting after it broke), nothing is hidden and nothing pauses (`TestSessionMapNeverReadNeverPauses`).

No Reset (`SetNoReset`) keeps one set of numbers across maps.
With it on, another name only moves `mapName` along, and a new map never starts new numbers.
The session also doesn't pause when the name stays out of sight (`TestSessionMapNoResetKeepsTheNumbers`).
The status line says what the switch did for `NoResetNoteSeconds` (8).

`Session.town` asks the injected map list (`WithMaps`) whether the shown map is a town.
`Snapshot.Town` and `LogFeed.Town` carry the answer, and nothing is logged there.
After a map of the log was renamed, `Watch` calls `RenameMaps`, so that the renamed map isn't taken for a new one.

## Log this run

`SetLogRun(false)` keeps the run going on out of the log: `LogFeed.Skip` is set and no gain is handed to the journal.
It switches itself back on when the session begins to wait by itself (`afterPause`), since that run is over, and at a Reset (`TestSessionMapLogThisRunOffAndOn`).
`Watch` restarts the journal's clock at every flip.

## Character check

A level belongs to a character.
On a bar that shows only its percentage, the level can't come from the bar, so a level read for one character must never be used for another.
`Session` therefore watches the name row under the class, as a picture.

- **Taking it**: every `Rules.Screen.NameSeconds` (5), `Screen` asks `LevelBadge.NamePrint` for a `valobj.NamePrint` ([EXP line](../exp-line/index.md) says how it's cut).
  `Reading.NameSeen` marks the looks that took one; `Reading.Name` is nil when the row was out of sight.
- **Keeping it**: while the bar shows its number, the level is the bar's own, so the kept print (`charPrint`) follows the latest picture.
  The check itself runs only on a bar without a number (`checkCharacter`, called from `observePercent`), once per new picture.
- **Comparing it**: `matchNames` cuts both prints into parts of `Rules.Name.Chunk` (12) columns that overlap by half.
  It tries them up to `MaxShift` (2) columns apart and correlates each part; a part matches at `Same` (0.75).
  The answer is a `valobj.NameMatch`:

| Match | Meaning | What the session does |
|---|---|---|
| `NameSame` | Every part matches | The same character |
| `NameAlike` | What shows matches, part of the old text does not show | The same character, and the status line says part of the name is hidden |
| `NameHidden` | So little shows that it cannot be told | Nothing starts over; the status line asks to move what covers the name |
| `NameDifferent` | Something that shows does not match | Counted. `Rules.Session.CharacterLooks` (2) different pictures in a row are another character |

- **Another character**: everything starts over, as after the Reset button, because the numbers were the other character's.
  The new print is kept, and `ObserveResult` asks `Watch` to forget the badge's level, search again, and restart the journal's clock.
  The status line says so for `OtherCharacterNoteSeconds` (8).
  For `StaleLevelSeconds` (6), a badge reading that still carries the old level isn't believed (`TestSessionStartsOverForAnotherCharacter`).
  One odd picture between two good ones is a flicker and changes nothing (`TestSessionIgnoresOneOddNamePicture`).
- **No picture**: with the row out of sight the character can't be told.
  So a level carried over from the bar's number is dropped, and the session waits for the badge (`TestSessionDoesNotCarryTheLevelOverWithoutTheName`).

### Name print kept in memory

The print is compared, never read, stored, or logged.
It's `Rules.Name.Width` x `Height` (132 x 12) numbers: the white of the row, shrunk.
The code keeps it from leaving memory in four ways:

1. **The type can't print itself.**
   `valobj.NamePrint` implements `String`, `GoString`, `Format`, `MarshalJSON`, and `MarshalText`, and each answers the fixed phrase `name print (not shown)`.
   So every verb of package `fmt`, JSON, and every text encoding show that phrase.
   That's also true when a `Reading` that carries a print is formatted whole (`TestANamePrintNeverPrintsItsPicture`).
2. **It lives in three places only.**
   Those are `Reading.Name`, for the one look that took it, and the two unexported fields `name` and `charPrint` of `Session`.
   `Screen` doesn't keep it.
   The type appears in no adapter and in no port but `ports.LevelBadge`, so nothing that writes to disk can be handed one.
3. **It doesn't reach the snapshot.**
   `valobj.Snapshot` and `valobj.ObserveResult` have no field for it.
   `TestSessionNeverShowsTheNamePicture` formats the snapshot, the result, and the session itself, and finds none of its numbers.
4. **It's never text.**
   It's made by masking and shrinking pixels, and used only by `matchNames`, which correlates numbers.
   No code hands the row to the text recognizer.

## Typed level

When the badge keeps failing, the level can be typed.
`Session.canTypeLevel` is true when all of these hold:

- The bar shows only a percentage.
- No level is known.
- The last look held no level from the badge.
- `Rules.Session.LevelFailsForFallback` (3) badge reads in a row gave none.

`Snapshot.LevelNeeded` carries that to the overlay, which shows a Level field.
The field sends `valobj.CommandSetLevel` through `API.SetLevel`.

`SetLevel(level, now)` takes the level only while it's needed, and only when the EXP table has it.
Otherwise it answers `*valobj.ErrBadLevel` (`NotNeeded` for the first case), and nothing changes.
For a level the table lacks, the status line names it (`TestWatchSetLevelRefused`).
A level taken goes to `ExpTracker.SetLevel` with `valobj.LevelSourceTyped`, and the latest name print becomes the character's.
Nothing was counted without a level, so a session that runs carries on (`TestSessionWaitsForTheLevelAndTakesATypedOne`).
The level is then marked `Snapshot.LevelEstimated` until the badge reads the same one.

## Observation order

`Session.Observe(reading, now)` takes in one look and returns a `valobj.ObserveResult`.

| Step | Part of the `Reading` | What happens | Goes to |
|---|---|---|---|
| 1 | none | The idle rule (`tick`), then "Log this run" back on if a wait began. With a nil reading the look ends here | `ExpTracker.Pause` |
| 2 | `Window`, `Mesos` | The money window, then the count when it was read (`LookOK`), against the clock as it stands before this look's EXP. The net's stretch is moved | `MesoTracker.SetWindowAt`, `Observe` ([Mesos](../mesos/index.md)) |
| 3 | `Potions` | A look at the bar, with whether the clock runs and whether a money window is open; with potions off the tracker is paused instead | `PotionTracker.Observe` ([Party and items](../party-and-items/index.md)) |
| 4 | `Stars` | A look at the Use tab, when stars are on | `StarTracker.SetWindow`, `Observe` ([Party and items](../party-and-items/index.md)) |
| 5 | `Party` | The party size as the session believes it | `observeParty` ([Party and items](../party-and-items/index.md)) |
| 6 | `Job`, `Map`, `MapRead`, `MapSeenAt`, `MapNote` | The class, and the [map rules](#map-rules) | `observeMap` |
| 7 | `FrameErr`, `NameSeen`, `Name` | Kept for the status line and for the character check | |
| 8 | `ExpStatus`, `ExpErr` | No EXP line read: the reason becomes the status line (`expProblem`) and the look ends here | |
| 9 | `Exp`, and on a bar without a number `Level`, `LevelStatus`, `LevelFails` | The character check, then the reading, through `feed` | `ExpTracker.Observe` or `ObservePercent` ([EXP line](../exp-line/index.md)) |
| 10 | none | The verdict: rejections, a level-up or a death for the notes, the level kept | |

The order is deliberate.
The mesos come before the EXP so that their rate runs on the clock as it stood before this look could restart it.
They come before the potions so that what this look sees drunk joins the net at the next mesos count, with the mesos earned meanwhile.

`feed` is the one place the tracker is fed.
It notes what the tracker counted for the log (`lookGain`, which is negative when a misread is taken back, and zero while "Log this run" is off).
It moves the last gain forward when EXP was counted, and ends a wait as [Clock and idle pause](#clock-and-idle-pause) describes.

### Rejections

A reading the tracker turned down is counted, except where turning it down is no misread.
That's while the level is being worked out, and while a bar without a number waits for its level or for the badge to settle it.
Those cases are a wrap, a level-up not yet confirmed, and a level that changed or that the table lacks.
At `AlertRejections` (5) in a row the state is `StateAlert`.
At `LookAgainRejections` (10) the count starts over, and `ObserveResult.LookAgain` makes `Watch` call `Screen.Forget`, so the bar is searched for again (`TestSessionRejectionsRaiseAnAlertAndALookAgain`).

## Snapshot

`Session.Snapshot(now)` is a pure read.
It fills a `valobj.Snapshot` group by group; [Data model](../../reference/data-model/index.md) lists every field.

- **EXP**: the counted time, the gain, the level-ups, and the deaths from the tracker.
  The EXP and percentage shown are the last trusted reading, or the last one read while none is trusted.
  The level comes from the tracker's requirement, or else is the last one known.
  Then come `ExpNeed`, both rates, and `ToLevel`.
  `ToLevel` is the EXP still needed over the recent rate (the session rate while there's no recent one).
  It's zero when it can't be told or is `MaxToLevelHours` (100) or more.
- **Estimates**: `PercentOnly` and `ExpEstimated` come from the tracker.
  `LevelEstimated` is true on a bar without a number when the level was typed or carried over, not read from the badge.
  `LevelNeeded` is `canTypeLevel`.
- **Mesos, potions, the net, the party**: read from the trackers and from `Session.netSnapshot`.
  Their meaning is on [Mesos](../mesos/index.md) and [Party and items](../party-and-items/index.md).
  The party size is zero until the party list was read.
- **Where**: `Map`, `Job`, `Town`, `MapHidden`, and the switches `NoReset`, `LogRun`, `PotionsOn`, and `StarsOn`.
- **Status**: `State` and `Status` from the table in [States](#states), and `Detail`, the status line.
  The status line is one sentence chosen by `Session.sentence`: a problem with the look first, then the notes that last a few seconds, then what the session is doing.
  Lines are added for a town, a hidden map name, a covered name row, a frame that isn't the game's exact area, a held party size, an open money window, and the mesos tracker's note.

`Watch.publish` then adds what the session can't know:

- `Snapshot.Game`, the geometry for the dock.
- `Snapshot.Journal`, `LogWhere`, and `LogStatus` from the journal.
- The journal's problem on the status line.
- The look's own problem over the state.

### Log feed

`Snapshot.Log` is the feed the journal needs, a `valobj.LogFeed`.
`Journal.Tick` reads nothing else of the session ([Farming log](../farming-log/index.md)).

| Fields | What they tell the journal |
|---|---|
| `Running`, `Skip`, `Town`, `Hidden` | Whether this look may be logged at all: the stopwatch runs, "Log this run" is on, not in a town, the map name in sight |
| `Gain` | The EXP this look counted |
| `Map`, `MapRead`, `NumbersMap`, `NoReset` | Which map the line is for, and whether a stretch may cover several |
| `Level`, `Job`, `Party` | The rest of the line's key; a party of zero is taken as alone |
| `Estimated` | The EXP coming in is worked out from a percentage |
| `GapSeconds` | How long without EXP ends a stretch |
| `Mesos`, `Potions`, `Stars` | The trackers' running totals as the log takes them (`MesoTracker.ForLog`, `StarTracker.ForLog`); potions and stars only while their switch is on |

`TestSessionMapLogFeed`, `TestSessionMapLogFeedTakesAMisreadBack`, and `TestSessionMapLogFeedSaysEstimated` hold the feed.

## Related documentation

- [One look](../one-look/index.md): where `Observe` and `Snapshot` are called, and what `Watch` does with the result.
- [EXP line](../exp-line/index.md): the `ExpTracker`, the level badge, and how a name print is cut.
- [Mesos](../mesos/index.md) and [Party and items](../party-and-items/index.md): the other trackers, the net mesos, and the party size.
- [Map name and class](../map-name-and-class/index.md): how the map name and the class are read.
- [Farming log](../farming-log/index.md): what the log does with `Snapshot.Log`.
- [Add a command](../../develop/extend-msct/add-command/index.md): how a command such as `SetLevel` reaches the session.
- [Counting rules](../../use/counting-rules/index.md): the same rules in a player's words.

## Source files

- `internal/core/domain/session.go`
- `internal/core/domain/watch.go`: the commands and `publish`
- `internal/core/domain/levelbadge.go`: `matchNames`
- `internal/core/domain/rules.go`: `SessionRules`
- `internal/core/domain/rules_readers.go`: `NameRules`
- `internal/core/valobj/snapshot.go`
- `internal/core/valobj/text.go`: `LogFeed`
- `internal/core/valobj/reading.go`: `NamePrint` and `NameMatch`
