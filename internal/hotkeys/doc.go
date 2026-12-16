// Package hotkeys is what decides about the global hotkeys, on every system:
// the Gate registers them while msct or the game is the frontmost
// application, lets them go otherwise, and hands each press to ports.API
// (Start or Pause, "Save to log", Reset, "Log this run", "No Reset", the map
// log and click-through).
//
// It is plain Go, not an adapter, and is tested with fakes. The system's
// side is a Registrar, which an inbound adapter gives the gate as a factory
// the gate calls at Start: adapters/carbon on macOS, adapters/winhotkey on
// Windows. A registrar answers *ErrTaken for a key another application has.
//
// gate.go is the Gate and its goroutine, keys.go what is in front and what
// is registered, actions.go what a press does.
package hotkeys
