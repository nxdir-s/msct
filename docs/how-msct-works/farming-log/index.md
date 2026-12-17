---
title: "Farming log"
linkTitle: "Farming log"
description: "How msct keeps its farming log of one line per day, map, level, class and party size: how Journal times stretches and writes lines, the commands that change the log, NoJournal, and Logbook."
keywords:
  - msct
  - log
  - journal
  - stretch
  - logbook
weight: 900
---

# Farming log

msct keeps a log with one line per day, map, level, class and party size.
Each line holds the EXP, the mesos, the items and the throwing stars of the time farmed there.
This page covers `Journal`, which times stretches and writes lines, and the commands that change the log (save, rename, note, delete).
It also covers `NoJournal`, and `Logbook`, which reads the log for the overlay.
"The log" on this page is always this log, never the program's own messages.

## The idea

A rate over a whole evening says little: it mixes farming with walking, selling and standing still.
So the log counts only *stretches*: spans of EXP gain without a break, on one map, with one party size.
Five minutes make a full stretch, and each full stretch is added to the line it belongs to.
A line is therefore a sum of solid five-minute blocks, and its EXP per hour is what farming there really gave.

`Journal` is a port holder: `NewJournal(rules, database)` takes `ports.Database` and nothing else.
It holds state (the open stretch), so it belongs to the engine goroutine.
Time is never asked for; it arrives as `now`.

## What the journal is fed

`Journal` doesn't look at the session.
After each look, `Watch.HandleLook` publishes the snapshot and calls `Journal.Tick(ctx, snapshot, now)`.
The journal reads one field of it, `Snapshot.Log`, a `valobj.LogFeed`:

- Whether to time at all: `Running` (EXP is being counted), `Skip` ("Log this run" is off) and `Town`.
- `Gain`, the EXP this look counted, negative when a misread is taken back.
- The line's key: `Map` (with `MapRead`, the name as read, and `Hidden`, true while the minimap's name has been out of sight for a few seconds), `Level`, `Job` and `Party`.
- `Estimated`, `GapSeconds` (the session's gap) and `NoReset`.
- The trackers' running totals as the log takes them: `Mesos`, `Potions`, `Stars`.

So the journal's tests need no session: `journal_test.go` feeds `LogFeed` values by hand, and `watch_log_test.go` runs the real objects together.
Where the fields come from is in [Session](../session/index.md); how a map gets its name is in [Map name and class](../map-name-and-class/index.md).

## A stretch

```mermaid
stateDiagram-v2
    [*] --> NoStretch
    NoStretch --> Timing: a positive EXP gain
    Timing --> Timing: five minutes with EXP, line written, next stretch starts
    Timing --> NoStretch: gap without EXP
    Timing --> NoStretch: another map, unless No Reset
    Timing --> NoStretch: another party size
    Timing --> Parked: not running, or in a town
    Parked --> Timing: counting again
    Timing --> Kept: the write failed
    Kept --> Timing: written at a retry
    Parked --> NoStretch: Save to log, Start, Reset, shutdown
    Timing --> NoStretch: Save to log, Reset, shutdown
    Kept --> NoStretch: ResetClock
```

The four state names are this page's.
In the code they're the fields `started`, `start`, `lastGain`, `blockExp` and `retryAt` of `Journal`.

### What starts one

`Tick` first counts the look's gain (`gain`).
The first positive gain starts the clock and is itself not counted: it was earned before the clock ran.
Later gains add to `blockExp` and move `lastGain`.
A negative gain, a misread taken back, is subtracted.

### What extends, parks and breaks one

Then, only while `Running` and neither `Skip` nor `Town`, the stretch's clock runs (`tick`).
Otherwise the stretch is left exactly as it is: parked.
That's how a Pause keeps it.

| In `tick` | What happens | Test |
| --- | --- | --- |
| no EXP for more than `feed.GapSeconds` | dropped | `TestJournalIdleStretchIsDiscarded` |
| another map, No Reset off | dropped | `TestJournalSplitsByMapLevelClassAndParty` |
| another map, No Reset on | the map joins the stretch | `TestJournalNoResetJoinsTheMaps` |
| another party size | dropped | `TestJournalSplitsByMapLevelClassAndParty` |
| the map name is hidden | nothing is written yet | `TestJournalHiddenMapIsNotLogged` |
| five minutes up, nothing gained | the clock starts again | `TestJournalNeverLogsAStretchWithoutExp` |
| five minutes up, EXP gained | a line is written | `TestJournalLogsAfterFiveMinutesAndAddsToTheLine` |

Dropped means `ResetClock`: nothing from before is logged.
Some details:

- **The gap is the session's** (`SessionRules.GapSeconds`, 15, or what the user set).
  A break shorter than the gap is part of the stretch; a longer one ends it (`TestJournalABreakRestartsTheClock`).
  With the real objects the session pauses by itself at the gap, and the stretch is parked.
  The first tick after counting resumes sees the gap and drops it (`TestWatchABreakRestartsTheLogsStretch`).
- **A party size not read yet counts as alone.**
  `soloParty` takes 0 for 1, so the first read of "alone" doesn't break a stretch.
- **With No Reset** a stretch covers every map it saw, and is filed under all of them.
  Their names go in the order of the alphabet, joined by "/" (`MapsJoin`) and cut to `MaxMapLength` (`mapsLabel`, `TestJournalMapsLabel`).
- **A hidden name holds the write back**, because the map may have changed behind it.
  The stretch goes on, and is written when the name is seen again.
- **A level-up or another class doesn't break a stretch.**
  Neither is checked in `tick`.
  The stretch is filed under the level and class of the look that writes it.
  So the five minutes in which a level was gained land on the new level's line (`TestJournalMesosCarriedOverALevelUp` shows it).
- **A town parks it** (`TestJournalTownIsNotLogged`).
  msct ships no map list, so no map is a town today.

### What completes one

`write` files the stretch as an `entity.Entry` and `add` puts it into the log: onto the line with the same key when there is one, as a new line otherwise.

The key of a line is `logKey`: the day (the date of the write), the map, the level, the class and the party size (0 taken for 1).
Stretches with the same key add up.
EXP, seconds, mesos, item counts and stars are summed, `Estimated` is true if any stretch was, and `Updated` is the latest write.

The next stretch starts at the same moment, on the same map, so an unbroken hour makes twelve stretches and no second is lost between them.
A stretch with no map name read is filed under "Unknown map" (`UnknownMap`, `TestJournalUnknownMap`).

### The rules, with their values

`Rules.Journal` (`JournalRules`), as `DefaultRules()` sets them (`TestJournalRules`):

| Field | Value | What it is |
| --- | --- | --- |
| `BlockSeconds` | 300 | non-stop EXP gain that makes one stretch |
| `MesoStartSeconds` | 2 | how long before a stretch a look may be and still start its mesos |
| `MaxMapLength` | 200 | the longest map name of a line |
| `MaxNoteLength` | 4000 | the longest note, in characters |
| `Alike` | 0.85 | how alike a name read must be to a name of the log (`Canonical`) |
| `FlushMinSeconds` | 60 | the shortest open stretch written at a stop or a save |
| `JustLoggedSeconds` | 8 | how long the status says a line was written a moment ago |
| `RetrySeconds` | 30 | the wait after a failed write |
| `SaveNoteSeconds` | 8 | how long the log says what came of a Save |

## Mesos, items and stars of a stretch

EXP arrives at every look.
The other three don't, and each joins a stretch in its own way.
The trackers that make the totals are in [Mesos](../mesos/index.md) and [Party and items](../party-and-items/index.md).

**Items** are counted from the quick slots at the tracker's own pace, whatever is open.
`pot0` is the totals as the stretch began.
At the write the line gets the difference: `Potions` by item (`usedSince`), `PotionCost`, and `PotionSeconds` equal to the stretch's whole time (`TestJournalLogsTheStretchesPotions`).

**Mesos and stars** are read only while the inventory is open.
`LogMesos` and `LogStars` each say what the tracker has counted (`Gained`, `Used`) and when it last read (`SeenAt`).
A stretch takes the difference between two looks:

- `meso0` and `star0` are the looks the stretch starts from.
  That's the look that ended the previous stretch of the same run, however old, or else the first look no more than `MesoStartSeconds` before the stretch began.
- At the write, when the feed's look is later than that and from the same epoch, the line gets `Mesos` and `MesosSeconds` (and `Stars`, `StarSeconds`).
  They're the amount and the time between the two looks, not the stretch's time.
- A stretch with no new look writes no mesos.
  What was earned in it lands in the next stretch that has a look (`TestJournalMesosOfAStretchWithoutALook`).
- After a write the last looks become the next stretch's start.
  So a run's stretches add up to exactly what the trackers counted between its first look and its last (`TestJournalMesosCarryFromStretchToStretch`, `TestJournalStarsCarryFromStretchToStretch`).

Why looks and not the stretch's borders: the inventory is closed most of the time.
Mesos picked up while it's closed are real, but msct learns of them only at the next count.
If a line took only the mesos read inside its own five minutes, everything earned with the inventory closed would never reach the log.

The carry has limits, each a test:

- **A break ends it.**
  `ResetClock` clears `meso0`, `pot0` and `star0`, so on a new map a line starts at its own first look (`TestJournalMesosCarryStopsAtAMapChange`, `TestJournalCarriedStarsStopAtABreak`).
- **Nothing from before the run.**
  A look older than `MesoStartSeconds` before the run's first stretch is never taken (`TestJournalMesosNotCarriedFromBeforeTheRun`).
- **Epochs.**
  A tracker's epoch counts its resets (for the stars, also the flips of the switch).
  Totals from different epochs can't be subtracted, so a start look from another epoch is thrown away (`TestJournalMesosDoNotCrossAReset`, `TestJournalStarsDoNotCrossAnEpoch`).
  A start look for the stars is also thrown away when they stop being counted.

Because the three are timed apart, a line carries three times beside `Seconds`: `MesosSeconds`, `PotionSeconds` and `StarSeconds`.
Each is the time its count covers, and 0 means the count wasn't taken, which isn't a count of zero (`TestJournalStarsNotCounted`).
The line's net is worked out with them; refer to [Party and items](../party-and-items/index.md).
`TestWatchLogsTheMesosAndStarsTheCardCounted` checks, with the real objects, that the log's numbers are the card's.

## Writing, and when a write fails

A stretch is one `SaveEntry`, with no transaction.

**A failed write keeps the stretch.**
`Tick` returns the error, and `Watch.HandleLook` hands it on after publishing (refer to [Engine and runtime](../engine/index.md)).
`State` carries the sentence "The log can't be saved right now. Your last stretch is kept and saved when it can be." (`LogState.Problem`), which `Watch.publish` adds to the snapshot's detail.
The stretch goes on growing, and the write is tried again after `RetrySeconds` (30), not at every look (`TestJournalFailedWriteKeepsTheStretch`, `TestJournalFailedWriteIsRetried`).
A stretch that's dropped meanwhile takes its problem along (`TestJournalADroppedStretchTakesItsProblemAlong`).

**A backup comes first.**
Before the first write of a day the journal asks the database for a copy of itself (`ports.Database.Backup`), in `backUp`:

- Only when the log already has lines: before the first line ever there's nothing to copy.
- Once a day, and the day is remembered in the database, so a restart on the same day doesn't copy again (`TestJournalBackupOnceADay`).
- Also before the first rename, changed note or delete of a day (`TestJournalBacksUpBeforeARenameANoteAndADelete`).
- A copy that fails never keeps a line from being written.
  The line is written, the error is a `*valobj.ErrLogBackup`, and the copy is tried again at the next write (`TestJournalFailedBackupStillWrites`).

Where the copies go and how many are kept is in [Database](../../reference/database/index.md).

## The commands

The overlay and the hotkeys reach the journal only through commands, which the engine runs between two looks (`Watch.HandleCommand`).

| Command | What `Watch` does with the journal |
| --- | --- |
| Start | `Flush`, then `ResetClock` |
| Pause | nothing: the stretch stays parked |
| Reset | `ResetClock` |
| Save to log | `Save`; when it saved, a Reset |
| Log this run | `ResetClock` |
| Rename map | `Rename`, then the session's names through `Canonical` |
| Set note | `SetNote` |
| Delete line | `Delete` |

`ResetClock` is also called when the session finds another character on the screen (`TestWatchAnotherCharacterResetsTheLogsClock`).
It drops the open stretch with its start looks and a problem that belonged to it; what the last Save said stays (`TestJournalResetClockDropsTheStretch`).

### `Flush`: at shutdown, and at a Start

`Watch.HandleStop` calls `Flush(ctx, now)` when msct stops.
The open stretch is written when it has EXP and is at least `FlushMinSeconds` (60) long.
It ends at its last gain, not at now: what came after the last gain was waiting.
A stretch that isn't logged, in a town, or whose map name is out of sight is dropped (`TestJournalFlushWritesTheOpenStretch`, `TestJournalFlushDropsWhatSaysNothing`).

A Start calls it too, before it resets the clock.
So a stretch parked by a Pause is written at the next Start, at a quit, or by a Save.
Pausing never loses farming time, and paused time is never counted (`TestWatchStartPauseAndResetDropTheStretch`, `TestJournalSaveAfterAPause`).

### `Save`: Save to log

Users couldn't tell how a session gets into the log, because a line appears only after five minutes without a break.
"Save to log" writes what's still unsaved now.
`Save(ctx, now)` returns a `valobj.LogSave{Saved, Why}`.
It refuses in this order:

| `Why` | When |
| --- | --- |
| `LogSaveSkip` | the run is not logged |
| `LogSaveTown` | in a town, with no farming map timed |
| `LogSaveNoStretch` | no stretch is open |
| `LogSaveHidden` | the map name is out of sight |
| `LogSaveAlreadySaved` | nothing gained since the run's last line; `Saved` is true |
| `LogSaveTooShort` | the run has had less than `FlushMinSeconds` of EXP gain |
| `LogSaveNoStretch` | the gains were taken back as misreads |

Otherwise it writes the stretch, ending at its last gain, even one much shorter than five minutes.
"Too short" is measured over the whole unbroken run (`chainStart`).
So a remainder after a line that was already written is saved however short: it joins that line (`TestJournalSaveWritesAShortStretch`, `TestJournalSaveWritesTheRemainder`, `TestJournalSaveRefusals`).

- A write that failed a moment ago is tried at once, inside the retry wait (`TestJournalSaveInsideTheRetryWindow`).
  A write that fails is the error, with `Saved` false; the stretch is kept (`TestJournalSaveThatFails`).
- A `*valobj.ErrLogBackup` comes with `Saved` true: the line is written, only the day's copy failed (`TestJournalSaveWithABackupThatFails`).
- `Save` doesn't clear the stretch.
  `Watch` does, with a Reset, when `Saved` is true: the card then shows Start (`TestWatchSaveLog`).

**The note.**
Whatever came of it is said for `SaveNoteSeconds` (8) in `LogState.Note`.
For example "Saved to the log. Press Start to track again.", "Everything is already in the log." or "Less than a minute of EXP gain: too short to save." (`saveNote`, `TestJournalSaveNote`).
This note has nothing to do with a line's note, which [`SetNote` and `Delete`](#setnote-and-delete) describes.

### `Rename`

`Rename(ctx, id, name, now)` renames the map of one line, and with it the map.

1. Blanks in the name are tidied.
   An empty name, one that holds "/", or one longer than `MaxMapLength` is refused with `*valobj.ErrBadMapName`.
   An id the log doesn't have is refused with `*valobj.ErrNoEntry` (`TestJournalRenameRefuses`).
2. Everything else happens in one transaction (`ports.DatabaseTx`):
   - **An alias is stored**: the old name now leads to the new one, and aliases that led to the old name are pointed at the new one.
     Future reads of the old name are logged under the new one.
   - **Every line of the old name** is renamed, not only the one picked (`TestJournalRenameCoversEveryLineOfTheMap`).
     `MapRead` keeps what was read.
   - **Lines that now share a key become one**: the one added first stays, the numbers add up, and `Updated` is the later of the two.
     A note on either is kept, each different note once with a blank line between (`joinNotes`).
   - The merged lines are deleted and the changed ones saved, then `Commit`.
3. The open stretch follows: it's now on the renamed map (`TestJournalRenameFollowsTheOpenStretch`).

A line of "Unknown map" is renamed alone and makes no alias, because "Unknown map" isn't a name that was read (`TestJournalRenameUnknownMapAlone`).

Why a transaction: a rename that merges touches several lines and the aliases, and half of it would leave the log wrong.
A commit that fails changes nothing (`TestJournalRenameMergesInOneTransaction`, `TestJournalRenameFailedCommitChangesNothing`, `TestJournalRenameMergesTheStars`).
A write inside the transaction that fails rolls it back and is the error.
When the rollback fails too, both come back in a `*valobj.ErrCleanup`, and the engine logs it as "the command failed".
When only the day's backup failed, the rename is made and the `*valobj.ErrLogBackup` is still returned.
`TestWatchRenameMapWithTheRealObjects` follows a rename through the session.

### `SetNote` and `Delete`

`SetNote(ctx, id, text, now)` writes a line's personal note.
`CleanNote` keeps plain text with "\n" line breaks and no control characters, and the note is cut to `MaxNoteLength` (4000) characters.
An empty note takes it off.
A note doesn't change `Updated`: it isn't what the line measured, so the line keeps its place in the list.
An unchanged note writes nothing (`TestJournalSetNote`, `TestCleanNote`).
`Delete(ctx, id, now)` takes a line out of the log (`TestJournalDelete`).

### `State`

`State(now)` is the log as the overlay shows it under its title, a `valobj.LogState`:

- `Open` and `Left`: a stretch is being timed, and how much of the five minutes is left.
- `JustLogged`: a line was written within `JustLoggedSeconds`.
- `Version`: goes up whenever the lines changed, so a reader knows when to read them again.
- `Problem` and `Note` (`TestJournalState`).

`Watch.publish` puts it into `Snapshot.Journal` and makes two texts from the snapshot.
They're `LogWhere` (map, level, class, party) and `LogStatus`, such as "Next log in M:SS of non-stop EXP gain" (`logWhere`, `logStatus`; `TestLogWhere`, `TestLogStatus`).
When a look started a stretch or wrote a line, `HandleLook` publishes a second time, so the overlay never shows the state of the look before.

## `NoJournal`

`NoJournal` is a `ports.Journal` that keeps no log.
`Tick`, `Flush` and `ResetClock` do nothing, `Save` says there's no stretch, and `Canonical` gives the name back as it is.
`Rename`, `SetNote` and `Delete` return `*valobj.ErrNoEntry`.
Today only tests wire it (`TestNoJournalKeepsNoLog`); `cmd/msct` and `tools/replay` both wire the real `Journal`.

## `Logbook`: reading the log

`Logbook` (`ports.Logbook`) is the read side.
It holds only `ports.Database`, keeps no state, and may be used from any goroutine.
`adapters/api` calls it directly for `API.Entries`.

- `Entries(ctx)` is every line, the one written last first (`Updated`, then the date, then the id; `TestLogbookEntriesNewestFirst`).
- `Line(ctx, id)` is one line as text, or `*valobj.ErrNoEntry`.
  It's what "copy" puts on the clipboard.
- `EntryLine(e)` makes that text: date, map, level, class when known, party ("Solo" or "4ppl party"), EXP per hour with "≈" before it when estimated.
  Then come mesos per hour or "?mesos/hr" when the mesos weren't read, the net, the items, the stars, and how long the line was measured over.

The simplest case, from `TestEntryLineMarksAnEstimate`:

```text
Mar 1st, 2026 - Unknown map - Lv ? - Solo - ≈6,000exp/hr - ?mesos/hr - 5 min
```

The item and star parts of the line are in [Party and items](../party-and-items/index.md).

## The entry, in brief

`entity.Entry` is one line.
Its key is `Date`, `Map`, `Level`, `Job` and `Party`.
What it measured is `Exp` over `Seconds`, `Mesos` over `MesosSeconds`, `Potions` and `PotionCost` over `PotionSeconds`, and `Stars` over `StarSeconds`.
`MapRead` is the name as it was read, `Estimated` marks EXP worked out from a percentage, `Note` is the user's, `Updated` is the last write, and `ID` is the database's.
Every field, with its column, is in [Data model](../../reference/data-model/index.md) and [Database](../../reference/database/index.md).

## Related documentation

- [Session](../session/index.md): where `LogFeed` comes from, the gap, No Reset, Log this run.
- [Map name and class](../map-name-and-class/index.md): how a map name is read, and `Journal.Canonical`.
- [Mesos](../mesos/index.md): `MesoTracker.ForLog`, epochs and the net mesos.
- [Party and items](../party-and-items/index.md): items, stars, and the text of a line.
- [Engine and runtime](../engine/index.md): how commands reach `Watch`, and shutdown.
- [Overlay](../overlay/index.md): the drawer and the log panel.
- [Database](../../reference/database/index.md): the schema, the settings keys, backups.
- [Data model](../../reference/data-model/index.md): every field of `Entry`, `LogFeed`, `LogState`.
- [Counting rules](../../use/counting-rules/index.md): the log in a user's words.

## Source files

- `internal/core/domain/journal.go`
- `internal/core/domain/nojournal.go`
- `internal/core/domain/logbook.go`
- `internal/core/domain/watch.go`: `HandleLook`, `HandleCommand`, `HandleStop`
- `internal/core/domain/rules_text.go`: `JournalRules`
- `internal/core/domain/session.go`: `Snapshot`
- `internal/core/entity/entry.go`
- `internal/core/valobj/text.go`
- `internal/ports/core.go`: `Journal`, `Logbook`
- `internal/ports/secondary.go`: `Database`, `DatabaseTx`
