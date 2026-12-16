// Package winhotkey is the inbound adapter for global hotkeys on Windows:
// RegisterHotKey with no window, so that a press comes to the registering
// thread's queue as WM_HOTKEY. A press calls ports.API, as with
// adapters/carbon on macOS: Start or Pause, "Save to log", Reset, "Log this
// run", "No Reset", the map log and click-through.
//
// A registered hotkey is system-wide: while it is registered the key
// reaches no other application. What decides when the keys are registered
// is plain Go shared with macOS, in internal/hotkeys: the Gate registers
// them only while msct or the game is the foreground application (it asks
// ports.Windows.Frontmost every 250 ms), and lets them go otherwise, while
// the overlay holds them, and while they are switched off in the settings.
//
// This package holds the Adapter over the gate (adapter.go), the
// virtual-key codes and modifier flags (keys.go), and the registrar
// (registrar.go): one goroutine locked to its OS thread owns that thread's
// message queue and makes every RegisterHotKey and UnregisterHotKey call,
// since a hotkey with no window belongs to the thread that registered it.
// Register and Unregister hand the thread a request over a channel and wake
// it with a private WM_APP message (PostThreadMessageW), each waiting at
// most two seconds. Every decision is plain Go behind the small queue
// interface, tested on every system with a fake. The system calls are a
// platform pair: hotkeys_windows.go, and hotkeys_other.go, which answers
// *valobj.ErrUnsupported everywhere else. layout.go holds the MSG structure
// and the constants, and errors.go callErr, which turns a call's answer
// into a typed error: ERROR_HOTKEY_ALREADY_REGISTERED is *hotkeys.ErrTaken.
package winhotkey
