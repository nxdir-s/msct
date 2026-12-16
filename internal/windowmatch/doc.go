// Package windowmatch is the rule that tells the game's window from the
// others, shared by the window lists of every system (adapters/quartz on
// macOS): Pick chooses the game among a list of windows by a
// valobj.WindowMatch, and Explain says what the rule made of every window,
// for tools/doctor. It is plain Go, not an adapter.
package windowmatch
