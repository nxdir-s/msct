# The EXP line

How msct finds the line `EXP. 38,849 [61.02%]` on the game's status bar, reads it, checks what
it read, and turns a stream of readings into EXP gained, level-ups, deaths and rates. It also
covers the three small readers the EXP line needs: the filter watch, the level badge and the
EXP table.

Source: `internal/core/domain/uilayout.go`, `expfinder.go`, `expdigits.go`, `exppaint.go`,
`expreader.go`, `expshape.go`, `filterwatch.go`, `levelbadge.go`, `levels.go`,
`exptracker.go`, `rules.go`, `rules_readers.go`; `internal/core/entity/expfont.go`,
`badgefont.go`, `filterbar.go`, `level.go`; the search policy in `screen.go` (`readExp`,
`readAt`, `readShape`).

Where and how often the line is looked for is `Screen`'s decision and is on
[one look](one-look.md). This page is about the readers themselves and the tracker.

## UILayout: how big the game draws

Every reader needs to know how many frame pixels one design pixel takes. `UILayout`
(`uilayout.go`) is the one rule for that. The game lays its interface out on a 1024 x 768
design area (`Rules.Layout.DesignWidth`, `DesignHeight`), centred left to right on the bottom
edge of its picture, and then draws it bigger, by its "UI Size" setting:

- **Default**: by the picture's height over 768, never below 1 (`DefaultScale`).
- **Ideal**: in whole steps, 1 below 1440 pixels tall and 2 from there up (`IdealStep`,
  `IdealDoubleHeight`).

msct cannot see the setting, so `Candidates(height)` lists the scales worth trying, the most
likely first: Default's, Ideal's own step, then the other whole steps up to `MaxStep` (2), in
case the step rule is off. Two candidates within `SameScale` (1%) are one entry, and its mode
is `valobj.UIModeUnknown` when their modes differ. A reader tries them and keeps what fits.

The EXP digit height, once the line has been found, says which mode is set:
`ModeFromGlyphHeight` holds it against the height each mode would give (`GlyphHeightPerStep`,
7 pixels a whole step; for Default the measured table `DefaultGlyphHeights`, a straight line
in between), within `GlyphHeightNear` (1.5 pixels), and answers only when exactly one mode
fits. It says which mode, never how big: the scale always comes from the frame's height.
`ToWindow` and `ToDesign` turn a point of the design area into a point of the frame and back,
and `SearchStrip` is the bottom 22% of the frame (`Rules.Layout.SearchStrip`), where the line
is searched first. The heights are those of the frame the look reads, so of a thinned picture
when the capture was repeated (`TestUILayoutCandidates`, `TestUILayoutModeFromGlyphHeight`).

## ExpFinder: the colour finder

`ExpFinder.Find(frame, area)` (`expfinder.go`) says where the text is; it reads nothing. It
looks for green brackets and white digits, with OpenCV's 8-bit hue, saturation and value
(`Rules.Finder`):

1. Two masks of the searched area: bracket green (hue 26 to 50, saturation at least 90, value
   at least 110) and digit white (saturation under 70, value at least 140).
2. A bracket is a green blob at least `BracketMinHeight` (5) pixels tall and no wider than 0.6
   of its height. A `[` is paired with the first bracket to its right that sits on its line,
   is as tall, and starts within `PairMaxDistance` (9) bracket heights. From
   `BracketSureWidth` (6) pixels wide a bracket shows which way it faces, and one facing the
   wrong way is dropped.
3. The white blobs between the pair are the percentage (at least `InsideMin`, 2). Walking left
   from the `[`, the white blobs are the number, until a gap wider than `NumberMaxGap` (2
   bracket heights) or a taller blob, which is the label.
4. No number at all: the bar may be one that shows only `EXP. [58.47%]`. Only the dot of the
   label "EXP." tells it from the HP and MP bars (`labelDot`: a small blob low under the right
   side of a taller letter, with a second letter before it), so no dot means this is not the
   EXP bar. The layout is then marked `PercentOnly`.
5. Of all the lines found, those within `LowestLine` (half a digit height) of the lowest are
   the status bar, and the rightmost of them is the EXP.

The answer is a `valobj.Layout`: the digit height, the line's centre, a cell for every
character and a box round the text, all in frame pixels, whatever part was searched
(`TestExpFinderSearchesOnlyTheAreaAndAnswersInFramePixels`). It is a rough measure taken from
blobs of colour. The exact scale and place are the digit reader's.

## ExpDigits: reading by drawing

`ExpDigits.Read(frame, layout)` (`expdigits.go`, `exppaint.go`) does not recognise shapes. It
draws the text the way the game does and compares the drawing with the real pixels. That is
possible because the game paints the bar text in a 5 x 7 pixel font on its design area and
smooths the whole picture up to the window with plain bilinear filtering. `entity.ExpFont`
holds that font (`assets/exp_font.json`, read by `entity.ParseExpFont`): the ten digits, the
comma, the dot, the brackets and the percent sign as pictures of coverage, each glyph's place
in its cell, the picture of the label "EXP.", and where the first digit's cell starts on the
design area. `expPainter` paints text at design size; `sampleDesign` samples it bilinearly at
pixel centres at any scale and offset (`TestSampleDesignMatchesOpenCVsRemap`).

Only three numbers are fitted: the scale and the line's offset across and down.

- **The scale grid.** Scales are tried on a grid of `ScaleStep` (1.005) to a whole power, so
  drawn digits can be kept and used again at later looks. The first guess comes from the
  width of the whole line, or, on a bar without a number, from the digit height over
  `GlyphHeightAtOne` (7.4), with a wider spread because there is less to measure
  (`NumberSpan`, `NumberStride`, `PercentSpan`, `PercentStride`).
- **The fit.** `fit` moves one step at a time (a scale step, or `FirstShift`, half a pixel,
  then `FinestShift`, a quarter) for as long as the total score rises by more than `MinGain`.
- **The score.** For every digit position the brightness under it (the brightest of blue,
  green and red) is correlated with each of the ten digits drawn there. The drawn digits are
  kept in banks by scale step, quarter-pixel phase and blur; past `MaxBanks` (3000) the lot is
  dropped (`TestExpDigitsKeepsNoMoreBanksThanAllowed`).
- **The judgement.** `judge` takes the best digit at each position and gives an answer only
  when every digit scores at least `MinScore` (0.80) and leads its runner-up by `MinLead`
  (0.025), the number has no leading zero, the whole line drawn as read (commas, dot, percent
  sign and brackets too) correlates by `MinLine` (0.85), and the label "EXP." sits where the
  line puts it by `MinLabel` (0.80). The label is what tells when the layout lost a first
  digit. On a bar without a number the opening bracket takes the label's place (`MinOpen`,
  0.70): the digits are placed from the right, so a lost first digit moves the `[` one slot.
- **Smoothing.** When the exact font does not match, the same try is made with the drawing
  blurred a little (`Blurs`: 0, 0.7 and 1.2 frame pixels, in order), for a picture that was
  resized or compressed on the way. The same thresholds apply.

Anything unclear gives no answer: `Read` returns `false`, and the `valobj.ExpReading` then
holds only the scores of the last try, for diagnosis (`Score`, `DigitScore`, `Lead`,
`LabelScore`, `Blur`). The tests count pictures as right, declined or wrong, and wrong must
be zero (`TestExpReaderReadsEveryRealBar`, `TestExpReaderNeverReadsADamagedBarWrong`,
`TestExpReaderOnHostilePictures`).

### A doubled picture

At a whole UI scale (UI Size Ideal at 2x) the game does not smooth its interface: it copies
every design pixel into a square of frame pixels, block for block. A bilinear drawing only
comes close to that. So when the fitted scale is within `BlockNear` (0.5%) of a whole number
from `BlockMinScale` (2) up, `ExpDigits` also draws the line block for block (`blockDesign`,
placed on whole pixels by `fitBlock`) and judges it by the very same thresholds; none was
changed. A drawing that passes is an answer. When both pass they must say the same digits, or
neither is an answer, and the one whose whole line matches better is reported
(`ExpReading.Block`; `TestBlockDrawingOnDrawnBars`).

`FilterWatch` has the matching rule: a status bar drawn block for block at a whole scale never
counts as a vote for "filter on" (below). Both rules were written when the owner's capture
arrived with every pixel doubled by the display. Such a capture is now thinned before any
reader sees it ([one look](one-look.md)), so the two rules are left for what thinning does not
cover: an interface the game itself draws at a whole step on a picture that is not repeated as
a whole.

## ExpReader: the two together

`ExpReader` (`expreader.go`) implements `ports.ExpReader` over the two finders and the digit
reader: `Find` (colour), `FindShape` and `Spots` (shape), `Read`. It decides nothing: which
finder is asked where, and whose answer stands, is `Screen`'s. What it keeps between calls is
working memory, the finders' masks and the digit banks, which is why one `ExpReader` belongs
to one goroutine. It gives the same answer for the same picture every time
(`TestExpReaderGivesTheSameAnswerEveryTime`).

## The EXP table check

`Levels` (`levels.go`) is the EXP table as the readers and the tracker ask it. The table is
injected: `entity.DefaultLevels()`, the EXP needed to finish each of the levels 1 to 99.

- `ForReading(exp, pct)` lists the levels the reading can belong to: those whose need is
  within `Rules.Levels.Tolerance` (0.2%) plus `PercentStep / pct` of `exp / pct`. The second
  term is there because the bar shows the percentage with two decimals, so a small percentage
  says less.
- `Fits(exp, pct)` is true when some level fits, or the percentage is under `MinPercent`
  (0.2), where there is too little EXP to tell.
- `ForRequirement(req)` is the level whose need is `req` to within `Match` (0.5%), and
  `Need(level)` the other way round.

`Screen.readAt` trusts a number only when it `Fits` and its percentage is 0 to 100. A misread
digit almost never fits a level ("1 [71.68%]" for "68,601 [71.68%]"), so this one check turns
most misreads into "unclear" before the tracker ever sees them
(`TestScreenDoesNotTrustANumberThatFitsNoLevel`).

## The shape finder

`ExpShape` (`expshape.go`) finds the same line without colour, so it also finds a bar on a
greyscale or tinted screen, or one the game's filter has sharpened. It works on brightness
alone. Text is what is clearly brighter than its surroundings (a local average, with "how
bright text is" taken as a high percentile of the contrast). A bracket is a thin stroke with
two short feet, which a digit "1" does not have. The EXP block is the one with a "%" before
its `]`: the blob's mask, squeezed to the glyph's size, must correlate with the font's own "%"
by `Rules.Shape.PercentMatch` (0.5), where HP and MP have a "/". Of the lowest lines it takes
the leftmost, because a digit "1" can pass for a `[`. `Spots` gives the boxes where the line
should be, one for each candidate UI scale, from the font's origin through
`UILayout.ToWindow`. Either finder's layout is read by the same `ExpDigits`.

**When it is asked.** The colour finder comes first. `Screen.readShape` asks the shape finder
only when the colours gave no number that fits the EXP table
(`TestScreenFindsTheLineByItsShapeWhenTheColoursFail`). Its answer stands when it is a number
that fits the table.

**A bar that shows only its percentage.** The shape finder's answer counts as "only a
percentage" only when the colour finder saw no number either: a bar without a number, or no
bar at all. When the colour finder sees a number on the bar that it cannot read (a window over
its first digits), the bar stays in exact mode and the look simply reads nothing
(`TestScreenPercentOnlyGuard`, `TestScreenKeepsABarWithItsFirstDigitCoveredExact`). Without
this guard one covered digit would switch the tracker to estimating.

With a percentage alone the EXP is the level's EXP times the percentage, so the level is
needed. It is read from the "LV." badge, and two looks in a row must agree; or it is carried
over from when the bar showed its number; or, after `Rules.Session.LevelFailsForFallback` (3)
failed badge reads, the overlay opens a Level field that goes through `API.SetLevel`
([session](session.md)). Everything worked out this way is marked in the snapshot
(`PercentOnly`, `ExpEstimated`, `LevelEstimated`) and shown with "≈".

## FilterWatch: is the filter on

The game's display option "Default Ratio (Filter Applied)" sharpens the interface and bends
its contrast where the interface is enlarged. A reader that draws glyphs must then draw them
sharpened too, so it has to know. `FilterWatch` (`filterwatch.go`) holds one of four states
(`valobj.FilterState`):

| State | Meaning | How it is reached |
|---|---|---|
| `FilterNoEffect` | The interface is drawn 1:1, the option changes nothing | Default's scale is under `Rules.Filter.MinScale` (1.05); no picture needed |
| `FilterOff` | Sure it is off | UI Size is Ideal, which has no filter; or three probes voted off |
| `FilterOn` | Sure it is on | Three probes voted on |
| `FilterUnknown` | Not sure yet | The start, a new frame size, a `Reset`, a probe that broke, an interface no longer drawn 1:1 |

The cue is the status bar, whose art is the same for every player. A probe (`Feed`, every
`EverySeconds`, 2) cuts the part of it at `ProbeX`, `ProbeY` (820 x 46 design pixels, placed
at the Default scale) and measures two things (`Measure`): how much it looks like the stored
bar (`entity.FilterBar`, `assets/filter_bar.bar.png`), which says that it really is the bar
with nothing over it, and the share of nearly white pixels (`BrightLevel`, 250 or more), which
the filter raises by clipping light greys to white. A probe matching by less than `MatchMin`
(0.72) is no vote. Otherwise it votes on when the bright share is over `BrightSplit` (0.088),
else off. A bar drawn block for block at a whole scale (`Blocky`) that would vote on votes off
instead: the filter is a sharpening of a smooth enlargement, and crisp doubled art has more
white than the smoothed bar the split was measured on
(`TestFilterWatchABlockDoubledBarIsNotFiltered`). The
state changes only after `Votes` (3) agreeing probes in a row, no more than `RunSeconds` (30)
apart, so a cursor or a flicker never flips it (`TestFilterWatchHoldsItsState`).

**Unknown is never a guess.** `Filtered()` is true only in `FilterOn`; in every other state
the readers work as for Default. It is the rule of every reader here, no answer rather than a
wrong one, applied to the filter: a probe that is not clearly the bar is no vote, and a probe
that broke puts the state back to unknown (`Screen.lookAtFilter`). `Screen` hands `filtered()`
to the shape finder, the badge, the mesos, party, potion and star readers.

## LevelBadge: the level and the name print

`LevelBadge` (`levelbadge.go`) reads the level from the status bar's "LV." badge: white digits
on orange tiles, one tile per digit, left of the EXP bar. `Screen` asks it only while the bar
shows no number, because otherwise the number and the percentage give the level.

`Read(frame, start, glyphHeight, scales, filtered)` never guesses:

- It looks for one complete orange box in a region placed from where the EXP number starts
  (`Rules.Badge.AreaLeft` to `AreaRight` digit heights left of it). A box that touches the
  region's edge is cut off and not taken.
- The label "LV" must stand left of it. It is checked by shape, not read: at small sizes the
  letters are too few pixels (`LabelMinSpan`).
- At each candidate UI scale the box must be the size of one to three tiles (`TileStep`,
  `MaxTiles`), the panel right of the last tile must be plain, and the first tile must start
  where a badge of that many tiles starts. A window over the last tile would otherwise leave
  "3" for "32".
- Each digit of `entity.BadgeFont` (`assets/fonts_v2/badge.json`, a tile of 11 x 15 design
  pixels per digit) is drawn at that scale, sharpened when the filter is on, and compared
  with the tile. A digit counts
  when its error is at most `MaxError` and the runner-up's is clearly worse (`ErrorRatio`,
  `ErrorGap`).
- Two scales that read different digits give nothing. The answer is a level from 1 to
  `MaxLevel` (250), or `false` with `valobj.BadgeLook.Why` saying why not.

`Screen` believes a level once two reads in a row agree
(`TestScreenNeedsTwoBadgeReadsInARowToAgree`), backs off a badge that does not read
(`TestScreenBacksOffABadgeThatDoesNotRead`) and reads none on a bar with its number
(`TestScreenReadsNoBadgeOnABarWithItsNumber`).

`NamePrint(frame, start, glyphHeight)` takes the picture by which another character is
noticed. It cuts the row under the class, `Rules.Name.Left` to `Right` digit heights left of
the EXP number, keeps the white of the text, leaves out the badge where the badge lies in the
row, and shrinks the rest to `Width` x `Height` (132 x 12) values. A row with too little ink
(`MinInk`) is no print. Nothing in it is read as text. What the print is used for, and how
the code keeps it from ever leaving memory, is on [session](session.md).

## ExpTracker: from readings to gains

`ExpTracker` (`exptracker.go`) is held by `Session`. It takes time only as `now` arguments and
keeps its own stopwatch, which runs between `Start` and `Pause`. Nothing is counted while the
stopwatch stands (`addGain`).

**The requirement.** Every level takes a fixed amount of EXP, and the bar shows EXP as a
percentage of it. So once the requirement is known, a reading's two numbers check each other:
it is `consistent` when `EXP / requirement`, in percent, differs from the percentage shown by
no more than `ConsistBase` (0.02) plus `ConsistPerPercent` (0.003) times that percentage. A
misread digit breaks that and is ignored, instead of being counted as a gain or a loss.

The requirement comes from the table as soon as `TableReads` (2) clean readings in a row, at
`TableMinPercent` (0.5%) or more, point at the same single level (`reqFromTable`;
`TestExpTrackerKnowsTheLevelFromTwoCleanReadings`). Where the table has no such level it is
learned (`learnReq`): each different reading gives an estimate `EXP / percent`, estimates
that agree form a group, and a group is believed once its weight is at least `MinWeight` (3)
and at least `RivalRatio` (2) times that of any other value, because misreads can agree too
(`TestExpTrackerLearnsARequirementTheTableDoesNotHave`). A requirement from the table cannot
be moved by misreads; only `MisfitsToRelearn` (30) readings in a row that do not fit make the
tracker work it out again.

**What a reading can become.** `Observe` (a bar with its number) and `ObservePercent` (a bar
without) end in the same `observe`, whose answer is a `valobj.ExpVerdict`: accepted or not,
and a `valobj.ExpNote`. The names in the boxes are the notes, without their `ExpNote` prefix.

```mermaid
flowchart TD
    R["A reading: EXP and percentage"] --> U{"Percentage from 0 to under 100"}
    U -- no --> N1["Unreadable"]
    U -- yes --> L{"A level-up"}
    L -- confirmed --> N2["LevelUp: the rest of the old level and the new EXP count"]
    L -- "seen, not yet confirmed" --> N3["LevelUpPending"]
    L -- no --> Q{"Requirement known"}
    Q -- no --> N4["Calibrating"]
    Q -- yes --> F{"EXP and percentage fit the requirement"}
    F -- no --> N5["Misread: ignored"]
    F -- yes --> K{"A trusted reading before this one"}
    K -- no --> N6["Baseline: counting starts from here"]
    K -- yes --> D{"The change since that reading"}
    D -- "down by 1% to 15% of the level, or by less to zero" --> P{"Seen twice"}
    P -- no --> N7["DropPending"]
    P -- yes --> N8["Died: the loss is not counted"]
    D -- "right back up after a death" --> N9["Baseline: the death is taken back"]
    D -- "by more than 15% of the level" --> J{"Seen twice"}
    J -- no --> N10["JumpPending"]
    J -- "yes, up" --> N11["Counted"]
    J -- "yes, down" --> N12["Misread, and Baseline at the eighth time"]
    D -- "anything else" --> N11
```

The two "down" branches hold only when the EXP was not at that number a moment ago; see
misreads below.

- **A change is confirmed** by the next reading. An ordinary gain needs nothing more than to
  fit the requirement. A change of more than `BigChange` (15% of the level) is believed only
  when `ConfirmReads` (2) readings show it (`TestExpTrackerBelievesABigJumpSeenTwice`).
- **Deaths.** A drop of `DeathMin` (1%) to `BigChange` of the level, or a smaller one that
  ends at zero, seen on two
  readings within `Near` (0.5%) of each other, is a death. The tracker carries on from the
  new number and does not count the loss, so a death does not drag the rate down;
  `LastLoss` keeps its size for the status line. **A death is taken back** when, within
  `RecentReads` (40) readings, the EXP is right back where it was in one step: EXP lost by
  dying comes back only slowly, so those low readings were a misread (the dying scenarios of
  `TestExpTrackerScenarios`).
- **Misreads and outliers.** A drop to a number the tracker held a moment ago (`wasNear`) is
  the right number coming back after a misread that was too high: it is counted, as a
  negative gain, and so cancels the misread. A drop bigger than a death can cost is a misread
  even twice in a row; if it shows up `DropReads` (8) times, the tracker carries on from it
  without counting it (`TestExpTrackerCarriesOnFromADropThatStays`). The noise tests feed
  thousands of random misreads and hold that the gain is the truth again after clean
  readings (`TestExpTrackerGainIsTheTruthAfterCleanReadings`,
  `TestExpTrackerMisreadsNeverInflateTheGain`).
- **Level-ups.** A reading is a candidate when the percentage fell by more than
  `LevelUpPercentDrop` (30 points) and the EXP went down. When it fits the next level's need
  from the table, `LevelUpReadsKnown` (2) readings in a row confirm it. Otherwise a reading
  that still fits this level is never a level-up, and as the next requirement is only known
  to be 0.98 to 2.5 times this one (`NextLevelMin`, `NextLevelMax`), it takes
  `LevelUpReadsUnknown` (5). `enterLevel` counts the rest of the old level plus the new EXP.
  While a level-up is pending, a reading is not taken for EXP lost as well.

**A bar without a number.** `ObservePercent(pct, level, source, now)` estimates the EXP as the
level's need times the percentage and feeds it to the same `observe`. The level is the one the
tracker holds, or the one read at this look. Its special cases:

| What the look shows | Note, without its prefix |
|---|---|
| No level known and none read | `LevelWaiting`: nothing to estimate from |
| A level the table does not have | `LevelUnsupported` |
| The next level and a lower percentage, `PercentLevelUpReads` (2) times in a row | `LevelUpPending`, then `LevelUp` |
| The percentage fell by more than 30 points; the level read is the same, or none was read | `Wrapped`: only the badge can say. After `WrapWaitReads` (40) such readings the level is forgotten and the next one read is a fresh start |
| Another level, no level-up, EXP already counted | `LevelChanged`: a Reset starts again |
| Another level, nothing counted yet | The newer level wins, with a fresh baseline |

A wrap alone never makes a level-up. When the bar changes between showing its number and
showing only a percentage, the next reading starts a fresh baseline and is not a gain: the
estimate and the real EXP differ by rounding (`switchFormat`; the scenarios of
`TestExpTrackerPercentScenarios`).

**The rates.** `Rate` is the EXP gained over the counted time, per hour, and is known once
`RateMinSeconds` (10) have been counted. `RollingRate` is the "last 5 min" rate: the gain
between the oldest and the newest sample of the last `RollingSeconds` (300) of counted time,
known once they are `RollingMinSeconds` (30) apart. A misread's gain taken back can dip a
total below zero for a moment; neither rate ever shows that
(`TestExpTrackerRatesNeverShowBelowZero`, `TestExpTrackerStopwatchAndRates`).

**Estimates and their flags.** `PercentMode()` is true while the bar shows only a percentage.
`Estimated()` is true once any of the EXP counted came from such a bar, and stays so until
`StartOver` or `Reset`, because the sums and the rates then hold estimates. `LevelSource()`
says where the level came from: the badge, typed in, or neither (the bar's own number,
carried over). `Session` turns them into the snapshot's `PercentOnly`, `ExpEstimated` and
`LevelEstimated`.

## See also

- [one look](one-look.md): where and how often the EXP line is searched, and the scale
  cross-check.
- [session](session.md): how the tracker is fed, the typed level, the character check.
- [pixel](pixel.md): the masks, blobs, correlation and resampling the readers are built on.
- [add test data](../howto/add-test-data.md) and [testing](../guides/testing.md): the
  fixtures and scenes these readers are proven on.
- [tunables](../reference/tunables.md): every field of `Rules` named here.
- [rules](../rules.md): how msct counts, in a player's words.
