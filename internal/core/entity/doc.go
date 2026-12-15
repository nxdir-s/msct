// Package entity holds the core's things with identity or catalogue data. It
// imports only the standard library.
//
// Phase 0 declared the three the ports name: Window, Entry and Settings.
// Phase 2 added the first catalogue and font: Level with DefaultLevels, and
// ExpFont with ParseExpFont over the bytes of assets/exp_font.json. Phase 4
// filled Settings in: what the overlay stores, with DefaultSettings, the
// sizes on offer and the bounds a stored value must keep (the overlay's
// shapes, which it also held then, went when the overlay was docked). Later
// phases of docs/plan.md add the rest the same way, each with a Parse
// constructor over the bytes of its file in assets/ and injected into the
// domain, never looked up globally: BadgeFont (Phase 5), GlyphFont
// (Phase 6), PartyShape and PotionItem (Phase 8). Phase 7 added GameMap
// with DefaultMaps (empty: the game's list of maps is not shipped, see
// assets/NOTICE.md) and DefaultJobs, the class names the status bar can
// show, and the Estimated mark of an Entry. Phase 13 added PotionCount and
// Entry.PotionsUsed, a log line's potion counts in name order, so the domain's
// copied line and the overlay's log panel list them alike.
package entity
