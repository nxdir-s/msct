---
title: "Map name and class"
menuTitle: "Map name and class"
description: "How msct reads the two pieces of free text it needs, the map name from the minimap and the class from the status bar, through a fenced-in text recognizer, a vote, a map list, and aliases."
keywords:
  - msct
  - ocr
  - map
  - class
  - recognizer
  - aliases
weight: 700
---

# Map name and class

msct reads two pieces of free text: the name of the map, from the minimap, and the character's class, from the status bar.
This page covers the two readers (`MapName`, `JobName`) and the text reader they share (`TextReader`).
It also covers the list of maps (`Maps`) and how a name becomes the name the log uses (aliases).
Finally, it covers what the text recognizer is and isn't shown, and how a replay gets its text without a recognizer.

## Why text is special

Every other reader in msct draws what the game would draw and compares pixels.
The map name and the class can't be read that way: they're free text, in a font msct holds no description of.
So they go to a text recognizer behind `ports.TextRecognizer`.

- **macOS**: `adapters/vision` (Apple's Vision framework, accurate mode, no language correction).
- **Windows**: `adapters/winocr` (Windows.Media.Ocr, the system's own recognizer, for en-US or else the user's profile languages), built in Phase 22 and wired in Phase 23.

Windows reads nothing without an OCR language.
The adapter then answers `*winocr.ErrNoLanguage`, which `TextReader` treats as any failure (a rest, as [The text reader: `TextReader`](#the-text-reader-textreader) describes).
So the map name and the class aren't read, while every other reader keeps working.
How well it reads the domain's 36 to 60 pixel lines hasn't been measured yet ([winocr](../adapters/windows-adapters/index.md#winocr)).

The recognizer is slow.
With real Vision a map read took about 210 ms and a class read about 150 ms on the owner's machine (recorded in `docs/plan.md`), against a look every 1.5 seconds.
And it's the one thing a look calls that can hang.
Three rules follow, and the rest of this page is their detail:

1. **Text is never read at every look.**
   The map name is read when it changed; the class once a minute (`TestScreenMapAndJobNeverReadAtEveryLook`).
2. **The recognizer is fenced in.**
   One batch per read, a time limit, and a rest after any failure (`TextReader`).
3. **No guess.**
   Several versions of each picture are read, and a name counts only when enough of them agree.

Neither part runs while the frame isn't the game's exact area (`Reading.FrameErr`, at this look or at the one that last read the EXP line).
Neither runs before the EXP line gave an anchor either, because both are placed and sized from the EXP digits (`TestScreenMapAndJobAreSkippedWithoutATrustedFrame`).

## The text reader: `TextReader`

`TextReader` (`ports.TextReader`) is the program's only caller of the recognizer, and the two readers, `MapName` and `JobName`, are its only callers.
Two tools call a recognizer directly: `tools/doctor`, and the recorder of `adapters/textfile` behind `tools/replay -record-text`.

```go
ReadLines(ctx context.Context, images []valobj.Gray, now time.Time) ([]string, error)
```

- **One batch.**
  All pictures of one read go to the recognizer in one call, and one answer per picture comes back, empty where nothing was read.
  No pictures, no call (`TestTextReaderOneCallForAllPictures`, `TestTextReaderNoPicturesNoCall`).
- **A time limit.**
  The batch runs under a context that ends after `Rules.Text.TimeoutSeconds` (15) (`TestTextReaderSlowRecognizerTimesOut`).
  It's generous: `adapters/vision` notes that the first read of a process loads Vision's model and takes far longer than the rest.
  A caller that gives up itself (shutdown) is no timeout (`TestTextReaderCallerGivingUpIsNoTimeout`).
- **A rest after any failure.**
  A failed batch, a timeout, or the wrong number of answers leaves the recognizer alone for `Rules.Text.PauseSeconds` (60).
  Until then `ReadLines` returns `*valobj.ErrTextPaused{Until}` without asking (`TestTextReaderPausedAfterFailureWithoutAsking`, `TestTextReaderHangThenRecover`, `TestTextReaderWrongCountPauses`).

| Error | When |
| --- | --- |
| `*valobj.ErrTextFailed{Timeout, Err}` | the recognizer failed or ran out of time |
| `*valobj.ErrTextCount{Want, Got}` | it gave another number of answers than pictures |
| `*valobj.ErrTextPaused{Until}` | it is resting; nothing was asked |
| `*valobj.ErrUnsupported` | there is no recognizer (`NewTextReader(rules, nil)`) |

`Screen.textFailed` turns these into pacing.
A paused reader is tried again at `Until`.
Any other error is reported in `Reading.PartErrs` as `*valobj.ErrPartFailed`, and the part waits `ScreenRules.PartPauseSeconds` (60) (`TestScreenMapAndJobWhenTheTextReaderFails`).
A panic in a text part is contained like any other part's; refer to [One look](../one-look/index.md).

### Six versions and a vote

Both readers prepare their picture the same way (`textLines` in `textlines.go`):

1. `white` measures how white each pixel is: bright and without colour (`WhiteValFrom`, `WhiteValSpan`, `WhiteSatUntil`, `WhiteSatSpan`).
   Both texts are white.
2. `variants` enlarges the line so its letters are 36, 48 and 60 pixels tall (`Rules.Text.Heights`), and makes two pictures at each size: one cut in two at `Binary` (0.5), one in greys.
   All are dark text on white with a white border of `Border` (24) pixels.
   That gives six versions of one line.
3. `votes` sends the six in one batch, cleans each answer, and counts equal answers.
   An answer of which cleaning leaves nothing is no try.
   Of two answers with as many votes the earlier one wins.

The recognizer makes different mistakes at different sizes, so agreement between versions is the evidence that a name is right.
`valobj.TextLook` carries the result: `Text` (empty when no name is certain), `Votes`, `Tries`, the `Line` that was read, and `Why` not.

## The map name: `MapName`

`MapName` (`ports.MapName`) has four methods, and `Screen.readMap` uses them in this order.

- **`FindBox(frame, area, glyphHeight)`**: finds the minimap's info box by its colour.
  It's the largest patch of the box's light blue (`Rules.Map.BoxHue`, `BoxSat`, `BoxVal`, each with a tolerance) that's at least `BoxMinWidth` by `BoxMinHeight` EXP digit heights.
  The patch is cut to `BoxMaxHeight` (7.3) digit heights.
  `Screen` searches only the top left of the frame (`ScreenRules.MapSearchAcross` 0.4 of the width, `MapSearchDown` 0.3 of the height), where the minimap is.
- **`Print(frame, box)`**: makes a map print, the whiteness of the box shrunk to `PrintWidth` by `PrintHeight` (64 by 16) and cut at `PrintWhite`.
  It's about a thousand pixels, made at every look, and costs almost nothing.
- **`Changed(a, b)`**: true when more than `PrintChanged` (4%) of the two prints' pixels differ, or when one is missing or of another size (`TestMapNameChangedCountsPixels`).
- **`Read(ctx, frame, box, glyphHeight, now)`**: the dear one, which runs only when the print changed or the name is still unread.

`Read` works in five stages:

1. The map's icon at the left of the box is skipped (`IconSkip` of the box's height).
2. The white blobs of a letter's size are put into lines.
   The lowest line with at least `LineMin` (3) letters is the name; a line over it isn't read (`TestMapNameReadTakesTheLowestLine`).
3. That line, with `Pad` (2) pixels round it, goes through the six versions.
   The answers are cleaned with `Maps.Clean`.
4. The best answer needs `MinVotes` (2) of the six.
5. Then the list decides, as the following table shows.

| The best answer | Result |
| --- | --- |
| has fewer than `MinVotes` votes | no name ("the tries didn't agree on what it says") |
| is on the list (`Maps.Find`) | the name, spelt as the list spells it |
| is not on the list, and some try said something else | no name |
| is not on the list, and every try that gave text agrees | the name as read |

"Every try" means every version that gave any text after cleaning (`TextLook.Tries`), not always all six (`TestMapNameReadVotes`, `TestMapNameReadWithNoList`).

How `Screen` paces this is the subject of [Reader part pacing](../../reference/reader-part-pacing/index.md).
In one sentence: the box is searched for every `MapSearchSeconds` (3), the print is compared at every look, and a name that didn't read is tried again after `MapReadSeconds` (5), faster once it has been out of sight.
The tests are `TestScreenMapSearchesForTheBoxEveryThreeSeconds`, `TestScreenMapReadsTheNameAgainWhenThePrintChanges` and `TestScreenMapTriesANameThatDoesNotReadAgain`.
After a changed print the box is found again before the read, because its size changes with the name.
While no box is seen the reading carries the note "Can't see the map name. Is the minimap open?".
What the session does with a hidden or a new name is in [Session](../session/index.md).

## The class: `JobName`

`JobName` (`ports.JobName`) reads one word from the status bar, placed from the point where the EXP number starts.

1. **The region** is left of the EXP number's first digit (`Rules.Job.Left`, `Right`, `Up`, `Down`, in digit heights).
2. **The HP bar** is found by its size and place (`BarMinWidth` to `BarMaxX`); of several the leftmost counts (`TestJobNameReadTakesTheLeftBar`).
   When none is found the bar alone is looked for once more at a gentler whiteness (`BarWhite`, 0.2).
   That's because the owner's full-screen game, smoothed at UI scale 1.32, draws the bar's outline too faintly for the first rule (`TestJobNameFindsAFaintBar`).
3. **The "HP" label** is found over the bar's left end.
4. **The class** is the last word on the label's line, left of the label (`TestJobNameReadTakesTheLastWord`).
   Only that word is cut out.
5. On a big screen the word is shrunk so its letters are `ReadHeight` (10) pixels tall, where this font reads best, and then put through the six versions.

The vote is held against the game's classes, which are injected (`entity.DefaultJobs()`, the old-style class names):

- **Fewer than `MinVotes` (2) votes**: no class, with the best guess in `TextLook.Why`.
- **The class most like the answer, when it's at least `Alike` (0.72) like it** (`matchRatio`): that class, spelt as the list spells it.
  Of several as alike, the one whose name sorts last (`TestJobNameOfSeveralClassesAsAlikeTheLastByName`).
- **Like none of them**: kept as read, in title case, only with `KeepVotes` (3) votes.
  A class msct doesn't know is thus still shown, but on stronger evidence (`TestJobNameWithNoClasses`).

`Screen` reads the class again `JobSeconds` (60) after a read and `JobRetrySeconds` (10) after a try that gave none, and keeps the last class in between (`TestScreenJobIsReadOnceAMinute`).

## The list of maps: `Maps`

`Maps` (`ports.Maps`) is the game's own map names.
Its comment says what it's for: it helps, it's no gate.
A name that isn't in it is still used, as it was read.

| Method | What it does |
| --- | --- |
| `Clean(text)` | writes a recognizer's answer the way names are written |
| `Find(read)` | the list's map for a name as read, or false |
| `Snap(name)` | `Find`'s name, or the name as it is |
| `IsTown(name)` | true for a town of the list; a name not on the list is no town |
| `Len()` | how many maps the list holds |

`Clean` keeps the characters a name can have and single spaces.
It repairs what the recognizer gets wrong often: a lone "I" read as "|", or as "!", "[" or "]" at the end; Roman numerals read as l's, 1's and i's (`fixRoman`); ordinals (`fixOrdinal`).
A name shorter than `Rules.Maps.MinName` (3) is no name (`TestMapsCleanRomanNumerals`, `TestMapsCleanOrdinals`, `TestMapsCleanTooShortIsNoName`).

`Find` takes the same name first (compared by `mapKey`).
Otherwise it looks for one clear match a misread away:

- The numbers in the two names must be the same, so "II" is never set right to "III" (`TestMapsNumbersMustMatch`).
- The lengths may differ by `LengthSlack` (2) at most.
- The edit distance is at most `Allowed` (1), or `AllowedLong` (2) for a name of `LongKey` (24) characters or more (`TestMapsSnapTwoLettersOnlyInLongNames`).
- The best match must be `ClearBy` (1) closer than the second best (`TestMapsSnapNeedsOneClearMatch`).

`Maps` holds no state after it's built and may be used from any goroutine.

### The shipped list is empty

The list is injected: `cmd/msct/main.go` builds `NewMaps(rules, entity.DefaultMaps())`, and `DefaultMaps()` returns nothing.
msct doesn't ship a map list; `assets/NOTICE.md` says why.
The code that would use one is all there and tested against small lists.
With the empty list (`TestMapsEmptyList`, `TestMapNameReadWithNoList`):

- Every name is "not on the list", so the last row of the table in [The map name: `MapName`](#the-map-name-mapname) is the rule in force: a name is taken only when every version that gave text reads the same.
- A name one letter off isn't set right by the list.
  The log's own names still do that, as [From the name read to the name logged: aliases](#from-the-name-read-to-the-name-logged-aliases) describes.
- No map is a town.
  `Session` asks `IsTown` to keep town time out of the log (`LogFeed.Town`), so that rule never fires.
  Time in a town with EXP coming in is logged like any other.

Giving msct a list is the owner's decision, not a code change: only `DefaultMaps` would return something.

## From the name read to the name logged: aliases

A name can read slightly differently from one day to the next, and a user may rename a map in the log.
So the name a look read isn't yet the name the log uses.
`Watch.HandleLook` keeps the name as read in `Reading.MapRead` and replaces `Reading.Map` with `Journal.Canonical(ctx, name, also)` before the session sees it:

1. **An alias is applied.**
   When the user renamed this name in the log, the new name is used (`ports.Database.Aliases`: the name as it was, to the name shown instead).
2. **A small misread is set right.**
   The name is held against the names the log already has lines for, the names aliases lead to, and `also`: the map the character is on and the map the numbers belong to.
   A known name with the same numbers in it that's at least `Rules.Journal.Alike` (0.85) like it (`matchRatio`) stands for it.
3. When the log can't be read, the name comes back as it is.

So the log teaches msct its own spellings: once a map has a line, a later read that's one letter off lands on the same line (`TestJournalCanonical`, `TestWatchNamesTheMapTheLogsWay`).
Both names are stored on a line, `Entry.Map` and `Entry.MapRead`.

After a rename, `Watch` also puts the names the session holds through `Canonical` (`Session.RenameMaps`).
That way the renamed map isn't taken for a new one and the numbers aren't reset.
How a rename is written, and how it makes aliases, is in [Farming log](../farming-log/index.md).

## What the recognizer is shown

msct reads a screen that shows other people's names, so what leaves the domain for the recognizer is kept small on purpose:

- **Shown**: the lowest line of text in the minimap's info box (the map name), and the one word on the HP label's line left of the label (the class).
  Each goes as six small grey pictures of whiteness, dark on white.
  `TextLook.Line` says which rectangle of the frame it was (`TestMapNameReadShowsTheNameLine`, `TestJobNameReadShowsTheClassWord`).
- **Never shown**: the name row under the class.
  The character's name is on that line, and `JobName` never looks at it.
  The whole frame, the chat, the party list and other players' name tags are never handed over either.
  `textLines.votes` is the only code that calls `TextReader.ReadLines`, and it's given one cut-out line.

The name row is used for one thing only, the check that the character is still the same.
That check compares pixels and never reads them; refer to [EXP line](../exp-line/index.md).
The party list is counted by its bars alone; refer to [Party and items](../party-and-items/index.md).

The pictures go to the recognizer the composition root wired (`adapters/vision` in `cmd/msct` on macOS; `adapters/winocr` on Windows from Phase 23).
Both recognizers run on the machine: msct itself makes no network calls.

## How a replay gets its text

A replay session must come out the same every time, on any system, and Vision is neither the same everywhere nor there at all outside macOS.
So `tools/replay` wires `adapters/textfile` in the recognizer's place.
It answers from `text.json` in the session's folder (or `-text FILE`):

- Every picture it's shown is looked up by a fingerprint of its pixels (`textfile.Fingerprint`).
  A picture the file doesn't know reads as nothing and is counted (`Missed`).
- Without the file a replay wires no text reader at all: the map and the class aren't read.
- `tools/replay DIR -record-text` puts real Vision behind the file (`WithRecorder`).
  A picture the file doesn't know is shown to Vision, and the answers are written back.
  That's how the file of a new session is made, and it needs macOS.

The fingerprint covers every pixel.
So a change to the versions (`Rules.Text.Heights`, `Binary`, `Border`), to the cropping, or to the session's pictures makes the file miss, and it has to be recorded again.
`testdata/replay/maps-1x` is the checked-in session with a `text.json`.
More on the tool is in [Session replay tool](../../reference/tools/replay-tool/index.md).

## Related documentation

- [One look](../one-look/index.md): a part that breaks.
- [Reader part pacing](../../reference/reader-part-pacing/index.md): the pace of the map and class parts.
- [Session](../session/index.md): what a new, a hidden or a renamed map does to the numbers.
- [Farming log](../farming-log/index.md): the log's lines, renaming a map, aliases in the database.
- [EXP line](../exp-line/index.md): the EXP line both readers are placed from, and the character check.
- [vision](../adapters/macos-adapters/index.md#vision), [winocr](../adapters/windows-adapters/index.md#winocr) and [textfile](../adapters/portable-adapters/index.md#textfile): `adapters/vision`, `adapters/winocr` and `adapters/textfile`.
- [Session replay tool](../../reference/tools/replay-tool/index.md): `tools/replay` and `-record-text`.
- [Counting rules](../../use/counting-rules/index.md): maps and the log in a user's words.
- [Tunables](../../reference/tunables/index.md): `TextRules`, `MapsRules`, `MapNameRules`, `JobRules`.

## Source files

- `internal/core/domain/mapname.go`
- `internal/core/domain/jobname.go`
- `internal/core/domain/textlines.go`
- `internal/core/domain/textreader.go`
- `internal/core/domain/maps.go`
- `internal/core/domain/rules_text.go`
- `internal/core/domain/screen.go`: `lookAtMap`, `readMap`, `lookAtJob`, `textFailed`
- `internal/core/domain/journal.go`: `Canonical`
- `internal/core/domain/watch.go`: `HandleLook`
- `internal/core/entity/gamemap.go`
- `internal/core/valobj/text.go`
- `internal/adapters/vision`
- `internal/adapters/winocr`
- `internal/adapters/textfile`
