// Package domain holds the rules of msct: reading the game's interface from
// a picture, and tracking what the readings mean over time: the EXP bar and
// level, the mesos, the map and party, the potions, and the farming log.
//
// It imports only the standard library, internal/ports, core/entity,
// core/valobj and internal/pixel. There is no cgo and no I/O here except
// through a secondary port, and nothing calls time.Now: time arrives as a
// now argument, so a replayed session is deterministic. There is no service
// layer: a domain object takes the secondary ports it needs in its
// constructor (NewJournal(rules, database)) and its tests fake the port.
//
// Phase 2 built the EXP reader: Rules with DefaultRules, UILayout, ExpFinder
// (the colour finder), ExpDigits (reader v2), ExpReader (the two together,
// ports.ExpReader) and Levels. Phase 3 built the tracking core around it:
// ExpTracker and Session (what the readings mean over time), GameWindow
// with ClientArea (the game's window, pictured once per look and cut down
// to the client area), Screen (one look), Board, Watch and NoJournal. Phase
// 4 built the three stateless objects behind the overlay: Settings (typed
// load and save over the database's key/value rows), Desktop (the windows
// to pick from, the game's layer, the clipboard, the data folder) and
// Logbook (the log's rows, and one of them as a line of text), and taught
// Watch to apply stored settings and Screen to read inside a selected
// area. Phase 5 built the second finder (expshape.go: by shape and
// contrast, for bars the colours do not find), FilterWatch (is the game's
// "filter applied" option on), LevelBadge (the level from the "LV." badge,
// and a picture of the name row to tell one character from another),
// ExpTracker.ObservePercent and the Session around it (a bar that shows
// only a percentage: the level from the badge or typed in, every number an
// estimate), and the block-doubled drawing of the font, which is msct's
// own. What lives here, by phase of docs/plan.md:
//
//   - Readers, pure functions over a valobj.Frame: UILayout, ExpFinder,
//     ExpDigits and Levels (Phase 2); the shape finder, FilterWatch and
//     LevelBadge (Phase 5); GlyphRun and MesosBox (Phase 6); MapName and
//     JobName (Phase 7); PartyBars and PotionBar (Phase 8); Screen, one look
//     over all of them (Phase 3 onwards).
//   - Tracking: ExpTracker and Session (Phase 3), MesoTracker (Phase 6),
//     Maps and Journal (Phase 7), PotionTracker (Phase 8).
//   - Port holders: GameWindow over Windows and Capture (Phase 3), Settings
//     and Logbook over Database and Desktop over Windows, Clipboard and
//     Opener (Phase 4), TextReader over TextRecognizer and Journal over
//     Database (Phase 7).
//   - Composition: Watch (screen, session, journal, board, and settings
//     from Phase 4) and Board (Phase 3). Rules holds every threshold; each
//     phase adds its own.
//
// ExpReader (it keeps the digits it has drawn), FilterWatch, Screen,
// GameWindow, TextReader, ExpTracker, Session, Journal and Watch hold state
// and belong to the engine goroutine alone. UILayout, ExpFinder, LevelBadge,
// Levels and ClientArea hold none. Board is the one object both sides touch: the engine publishes
// through an atomic pointer and any goroutine reads. Logbook, Settings and
// Desktop hold only a port and may be called from the UI thread. See
// docs/how-msct-works/threading-model/index.md.
package domain
