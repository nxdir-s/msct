---
title: "Glossary"
linkTitle: "Glossary"
description: "The words msct's code and documentation use for their own ideas, from adapter to weak scale, each defined with the package, type, or file where it lives in the code."
keywords:
  - msct
  - glossary
  - terms
  - definitions
weight: 100
---

# Glossary

This page lists the words msct's code and documents use for their own ideas, each with where it lives in the code.
Every other page of the documentation uses them in these meanings.

A name without a package (`Screen.Look`) or a file named alone (`session.go`) is in `internal/core/domain`.
The packages `valobj`, `entity`, `ports`, `engine`, `config` and `overlay` (with its `kit`), and paths such as `adapters/quartz`, are under `internal/`.

## adapter

One package under `internal/adapters/` that implements a port.
It's outbound behind a secondary port (`adapters/quartz`), or inbound, driving the core (`adapters/api`).
Only `cmd/` and `tools/` import one.
Code: `Adapter` and `NewAdapter` in each `adapter.go`.

## alias

A map name the user renamed in the log: the old name, and the name the log shows instead from then on.
Code: `ports.Database.Aliases`, `Journal.Canonical`.

## anchor

Two things.
For the dock, the client area's bottom-right corner, from which the card is placed (`valobj.Dock.Anchor`).
In `Screen`, the point where the EXP number starts on the status bar, from which the level badge and the name row are found (its `anchor` field).

## bands

The black bars above and below a full-screen game on a display of another shape.
They're cut off the capture before any reader sees it.
Code: `ClientArea.Bands`, `valobj.Bands`.

## believed

Said of a value a tracker takes as true only after several looks in a row showed it, so that one misread counts for nothing.
Examples are a party size after two looks, and a mesos count after `MesoRules.Confirm` readings.
Code: `Session.observeParty`, `StarTrackerRules.ConfirmLooks`.

## block for block

How the game draws its interface at a whole UI scale: each design pixel copied into a square of frame pixels, unsmoothed.
It isn't a repeat, which the display adds to the whole capture.
Code: `valobj.ExpReading.Block`.

## board

The one place the overlay reads the core: the latest snapshot and capture view, published by the engine after every look and command.
Code: `Board`, `ports.Board`.

## capture view

The picture behind the "View capture" panel.
It's the crop round the EXP line with the boxes the look found, or the whole frame when none was.
Code: `valobj.CaptureView`.

## card

The overlay's main face, docked on the game: the map, EXP per hour, the time to the next level, the level bar and the mesos line.
`overlay.Card` is also the model it's laid out from, every number written out as text.
Code: `overlay/card.go`, `overlay.NewCard`.

## click-through

Clicks passing through the card to the game.
It can be on only while its hotkey is set, on and not taken, because that key is the only way back.
Code: `entity.Settings.ClickThrough`, `canClickThrough` in `overlay/hotkeys.go`.

## client area

The part of the game's window the game draws in: no title bar, no bands.
The readers take the UI scale from its height.
Code: `ClientArea`, `valobj.ClientArea`.

## clock

Two things.
`ports.Clock` is the engine's time source: the engine hands `now` to the core, and nothing in `core/` reads the time itself.
The session's clock is the time counted.
It stops at a pause, and an idle pause puts it back to the last gain (`valobj.Snapshot.Elapsed`).

## colour count

The party reader's fallback at a weak scale: the HP bars counted by their dark outlines alone.
Code: `PartyBars.ColourCount`, `valobj.PartyLook.Fallback`.

## command

One write from the overlay or a hotkey, as a value (start, pause, rename a map).
The engine runs it between two looks, stamped with its own clock.
Code: `valobj.Command`.

## composition root

The one place that wires the program: outbound adapters, then domain objects, then inbound adapters, then the runtime.
Code: `cmd/msct/main.go`.

## counted item

An item whose uses are counted from the potion bar (the code's name for the quick slots).
That's every potion and food, and any other item but a throwing star.
Only a counted item can be priced.
Code: `entity.PotionItem.Counted`, `PotionTracker`.

## declined

Said of a reader that reads nothing on purpose, because it isn't sure: no answer rather than a wrong one.
The tests count pictures as read right, declined or wrong.
In the code a declined read is `false` from `ExpReader.Read`, `valobj.LookUnclear` or `valobj.RunUnsure`.

## design pixel

One pixel of the 1024 x 768 area the game lays its interface out on before scaling it to the window.
Code: `LayoutRules.DesignWidth`, `UILayout.ToWindow`.

## dock

Where the overlay stands on the game's window, from the window's live bounds and the snapshot's game geometry.
It's in global points (points from the main display's top left).
It's also the act of standing there.
Code: `valobj.Dock`, `Desktop.Dock`, `docker.Step` in `overlay/dock.go`.

## drawer

The list that opens above the card from its tab: today's maps, the newest first.
Code: `builder.drawer` in `overlay/card.go`, `entity.Settings.LogOpen`.

## epoch

A count of a tracker's resets.
Looks from different epochs can't be subtracted from each other, so the journal never does.
Code: `valobj.LogMesos.Epoch`, `valobj.LogStars.Epoch`.

## estimated

Said of a number worked out from a percent-only bar (the level's EXP times the percentage).
It's shown with "≈".
Code: `valobj.Snapshot.ExpEstimated`, `entity.Entry.Estimated`.

## filter

The game's display option "Default Ratio (Filter Applied)", which smooths the interface.
Only when it's known to be on do the readers use sharpened glyphs; unknown is never a guess.
Code: `valobj.FilterState`, `FilterWatch`.

## finder

The part of the EXP reader that says where the EXP line is.
The colour finder goes first, and the shape finder only when the colours gave no number.
Code: `ExpFinder`, `ExpShape`.

## fixture

A cut-out of a real game screenshot checked in for the tests, with the name strips blacked out.
Code: `testdata/frames/`.

## frame

The picture a look reads: exactly the client area, cut from the capture (the whole window, title bar included).
It's thinned when the capture is repeated.
Positions in a reading are in frame pixels.
Code: `valobj.Frame`, `GameWindow.Frame`.

## gap

The seconds without an EXP gain after which the session pauses by itself and a stretch of the log ends, 15 by default.
Code: `SessionRules.GapSeconds`, `Session.SetGap`.

## gate

The hotkeys' rule for when they're registered at all.
That's only while msct or the game is in front, and the hotkeys are switched on and not held.
Code: `hotkeys.Gate` (`internal/hotkeys/gate.go`), behind `adapters/carbon` and `adapters/winhotkey`.

## glyph run

A short run of characters in one of the game's small bitmap fonts (the mesos count, a slot's count), read by drawing them the same way.
Code: `GlyphRun` (the reader), `valobj.GlyphRun` (its answer).

## golden

A checked-in file of recorded outputs a test compares against.
That's OpenCV's for `internal/pixel`, and the reference's answers on the fixtures.
Code: `testdata/golden/`.

## hint

What an earlier look found, handed to the next one so that it tries there first, at a fraction of the cost.
Code: `valobj.GlyphSpot.Hint`, `valobj.PotionHint`.

## hold

The overlay keeping the hotkeys off while one of its fields has the keyboard or a new key is being chosen.
It isn't `valobj.LookHeld`, a kept answer.
Code: `ports.API.HoldHotkeys`.

## idle pause

The session pausing by itself because no EXP came in for the gap.
The clock goes back to the last gain, and the next gain starts it again without being counted.
Code: `waitIdle` and `Session.wait` in `session.go`.

## layout

Several things.
`valobj.Layout` is where the EXP text sits in a frame.
`UILayout` is how the game scales its interface.
The potion bar has a keyboard and a controller layout (`valobj.LayoutKeyboard`).
In the overlay, `Layout` turns a card into a `Scene` of widgets.

## left out

Said of mesos that moved without being earned.
That's at a money window (from its second look on), or while the session is paused or waits for anything but an idle pause.
They're reported apart.
A jump that no window explains isn't earned either, but it's only a new start and isn't added to what's reported.
Code: `valobj.Snapshot.MesosLeftOut`, `MesoTracker.leaveOut`.

## level badge

The "LV." badge on the game's status bar, read only while the bar shows no EXP number.
Two looks in a row must agree.
Code: `LevelBadge`, `valobj.BadgeLook`.

## lift, lifted

The lift is the client area's right edge on the top line of the game's interface; every panel stands there.
The card is lifted, and stands there too, when the strip is narrower than `LayoutRules.StripMin`.
Code: `valobj.Dock.Lift`, `valobj.Dock.Lifted`.

## line, entry

One line of the farming log: the gains of one day, map, level, class and party size.
The code says entry; the overlay and the documents say line.
"The log" is always this log; the program's own messages go through `internal/logs`.
Code: `entity.Entry`, `Logbook`.

## Log this run

A switch that keeps the run going on out of the log.
It switches itself back on when the session pauses by itself and at a Reset.
Code: `Session.SetLogRun`.

## look

One pass over the game: one capture, every reader part on it, the session's counting, the journal's step, and a new snapshot.
A look that finds no game is still a look, and its snapshot says so.
Code: `Screen.Look`, `Watch.HandleLook`.

## mailbox

The queue of commands waiting for the engine goroutine; `Submit` is safe from any goroutine.
Code: `ports.Mailbox`, `engine.LookEngine.Submit`.

## money window

A shop, storage or trade window of the game, where mesos move without being earned.
It's told by its buttons.
Code: `valobj.MoneyWindow`, `MesosBox.Window`.

## net mesos

The mesos earned between the first and the latest inventory count, less what the priced items used meanwhile cost.
Code: `valobj.Snapshot.Net`, `Session.netSnapshot`.

## No Reset

A switch that keeps one set of numbers across maps: a new map neither starts new numbers nor ends a stretch.
Code: `Session.SetNoReset`, `entity.Settings.NoReset`.

## owner

Two things.
"The owner" is the person whose repository this is, and on whose game the measurements in the comments were taken.
A window's owner is its application, by which the game is found or picked (`entity.Window.Owner`, `GameRule`).

## panel

Two things.
In the overlay, a view that takes the card's place, such as the settings or the log (`overlay.View`).
In the kit, the rounded ground other widgets sit on (`kit.Panel`).

## parity

msct's image maths and readers giving the same answers as OpenCV and the reference.
It's checked against data that dev-only Python scripts recorded.
Code: `tools/parity/`.

## part

One reader's share of a look: the EXP line, the filter, the name print, the level, the mesos, the map name, the class, the party, the potions, the throwing stars.
Each runs under its own `recover` and has its own status.
Code: `PartExp` to `PartStars`, `Screen.runPart`.

## percent-only bar

An EXP bar that shows "[58.47%]" without the number, so that the EXP is estimated from the level.
Code: `valobj.ExpReading.PercentOnly`, `ExpTracker.ObservePercent`.

## phase

One numbered step of the build plan.
Comments name the phase that built a thing; the plan is history, and where it and the code differ the code holds.
Code: `docs/plan.md`.

## pill

Two things.
The small face the overlay shows while there's no game to dock on, the only thing that's dragged (`builder.pillView` in `overlay/card.go`).
The status pill is the few words that say what the session is doing (`valobj.Snapshot.Status`, `kit.Pill`).

## platform pair

The two files of one piece of platform code: `x.go` under `darwin && cgo`, and `x_other.go`, which returns `*valobj.ErrUnsupported`.
Code: `adapters/quartz/windows.go`.
On Windows the pair is `x_windows.go` under `windows` and `x_other.go` under `!windows`, pure Go (`internal/platformrules/adjust_windows.go`).

## port

An interface in `internal/ports`.
A primary port drives the core (`API`, `Watcher` in `primary.go`).
A secondary port is called by the domain (`Windows`, `Database` in `secondary.go`).
A core port is a domain object's interface, for tests to fake (`core.go`).

## port holder

A domain object that takes the secondary ports it needs in its constructor; there's no service layer.
Code: `GameWindow`, `Journal`, `Settings`, `Desktop`.

## print

A small picture or a few numbers, only ever compared, never read as text.
The name print tells characters apart (`valobj.NamePrint`).
The map print shows that the minimap's text changed (`valobj.MapPrint`).
An icon print (fingerprint) tells a slot's item (`iconPrints`).

## reader, tracker

A reader reads one thing off a frame (`ExpReader`, `MesosBox`, `PartyBars`).
A tracker turns readings into counts over time and decides what's believed (`ExpTracker`, `MesoTracker`, `PotionTracker`, `StarTracker`, all held by `Session`).

## reading

Everything one look saw, each part with its own status (`valobj.LookStatus`).
It's also one part's answer, as in "an EXP reading".
Code: `valobj.Reading`.

## reference

"The reference" is the Python program msct's readers are checked against: a pinned checkout kept outside the repository.
"Reader v2" in the comments is one of its readers.
Only its test-scene generators and reader functions are run.
Code: `tools/parity/README.md`.

## repeat

How a capture's pixels are repeated: each pixel of the game's own picture N times across and down, as a display with several pixels per point shows it.
Code: `valobj.Repeat`.

## replay session

A folder of whole-window pictures named by their time, looked at again as fast as the machine goes.
Each look is stamped with the time in its picture's name, so it comes out the same every time.
Code: `adapters/replay`, `tools/replay`, `testdata/replay/`.

## rest

What a part does after it panicked: it isn't run for `ScreenRules.PartPauseSeconds`, and the look carries on without it.
Code: `partGuard` and `Screen.runPart` in `screen.go`.

## Rules

Every threshold of the domain in one struct.
Production wires `DefaultRules()`, and every domain constructor takes its `Rules` first.
Code: `rules.go` and the `rules_*.go` files.

## session

What's counted since Start (EXP, mesos, items and stars used) and the rules for when counting pauses by itself.
It starts from zero at every launch.
Code: `Session`.

## shim

The small C header and Objective-C file through which one macOS adapter calls the system from cgo.
Code: `adapters/quartz/shim_darwin.h` and `shim_darwin.m`.

## snapshot

The session as the overlay draws it: state, status, every number, and what the dock and the journal need.
Once published it's never changed.
Code: `valobj.Snapshot`.

## spot

A place in the frame.
It's where something was read last, for the next look to try first (`valobj.MesosSpot`), or where to look (`valobj.GlyphSpot`, `ports.ExpReader.Spots`).

## stretch

A span of EXP gain without a break, on one map, with one party size.
Five minutes make a full one, which is added to its line.
A broken one is dropped, and one still open when msct stops is written if it's long enough.
Code: `Journal.Tick`, `JournalRules.BlockSeconds`.

## strip

Two things.
For the dock, the free width right of the game's interface (status bar and quick slots), where the card stands (`valobj.Dock.Strip`).
For the EXP finder, the bottom share of the frame that's searched for the EXP line (`UILayout.SearchStrip`).

## synth scene

A drawn picture of part of the game's interface with what it must read as, made by a script of `tools/parity`.
The tests say only "scene".
Code: `testdata/synth/`.

## tab

Two things.
The tab on the card's top edge that opens the drawer (`builder.tab` in `overlay/card.go`).
The inventory's Use tab, where the throwing stars are read (`UseTab`).

## text.json

The recorded answers of the text recognizer for a replay session; without it a replay has no map and no class.
Code: `adapters/textfile`, `tools/replay -record-text`.

## thinning

Reading a repeated capture at the game's own size: one pixel of every block, once per look, before any reader.
A reading is then in thinned pixels; `valobj.Repeat.Grow` leads back to the capture.
Code: `Thinned` in `gamewindow.go`, `Screen.thinned`.

## tick

The time from the start of one look to the start of the next: 1.5 seconds, or `MSCT_TICK`.
Commands don't wait for it.
`Journal.Tick` is something else: the journal's step after a look.
Code: `engine.DefaultTick`, `config.WithTick`.

## title bar inset

The top rows of a capture that are title bar.
They're measured from the window's size and the game's resolutions, or given with `-inset-top`.
Code: `ClientArea.InsetTop`.

## UI mode

The game's "UI Size" setting, which decides how the interface is scaled to the window: Default grows with it, Ideal in whole steps.
Code: `valobj.UIMode`.

## UI scale

The size the game draws its interface at: frame pixels per design pixel (points per design pixel in the dock).
It isn't the overlay's Size setting, though that's stored as `entity.Settings.UIScale`.
Code: `valobj.UIScale`, `UILayout.Candidates`.

## weak scale

A UI scale at which the party list's frame is too thin for the shape reader to tell an unclear list from none.
The colour count is the fallback there.
Code: `PartyBars.Weak`.

## Source files

- `internal/core/valobj`
- `internal/core/domain/rules.go`
- `internal/core/domain/screen.go`
- `internal/core/domain/gamewindow.go`
- `internal/core/domain/session.go`
- `internal/core/domain/journal.go`
- `internal/ports`
- `internal/engine/engine.go`
- `internal/overlay`
- `tools/parity/README.md`
