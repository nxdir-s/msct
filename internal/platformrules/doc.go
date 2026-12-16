// Package platformrules is the one place the domain's rules are changed for
// the system msct runs on: Adjust takes domain.DefaultRules and gives back
// the rules for this system. cmd/msct, tools/doctor and tools/capture all
// take their rules through it, so that they agree.
//
// It is a platform pair: adjust_windows.go and adjust_other.go. On Windows
// the window list gives the game's client area, not the window with its
// title bar, so no title bar is measured (Window.MaxTitleBar is 0).
// Everywhere else the rules are returned unchanged. It is plain Go, not an
// adapter.
package platformrules
