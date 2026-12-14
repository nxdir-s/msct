// Package carbon is the inbound adapter for global hotkeys on macOS: Carbon's
// RegisterEventHotKey, with its own shim_darwin.{h,m}. A press calls
// ports.API: Start or Pause, "Save to log", Reset, "Log this run", "No
// Reset", the map log and click-through.
//
// A Carbon hotkey is system-wide: while it is registered the key does not
// reach any other application, so "!" (Shift+1) could not be typed anywhere.
// The keys are therefore registered only while msct or the game is the
// frontmost application, and let go otherwise: every 250 ms the adapter
// asks ports.Windows what is in front. They are also let go while the
// overlay holds them (one of its text fields has the keyboard, or a new key
// is being chosen) and while they are switched off in the settings.
//
// What decides is plain Go and is tested with fakes: gate.go (what is in
// front, what is registered), actions.go (what a press does) and keys.go
// (the key codes). The registering itself is a platform pair:
// hotkeys_darwin.go with the shim, and hotkeys_other.go, which answers
// *valobj.ErrUnsupported. Carbon is called on the main thread only: the
// shim hands every call to the main dispatch queue and waits for it, which
// the overlay's event loop serves.
package carbon
