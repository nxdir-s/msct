// Package wintest opens real windows for the tests that run on Windows only:
// New makes a top-level window of a given client size and solid colour, on a
// thread of its own that pumps its messages, and Close closes it. A test
// that cannot make one (no desktop, as in a service session) skips itself.
//
// It is not an adapter, and only tests import it. The window is a plain
// WS_POPUP window, so its client area is the whole window, and its window
// procedure is DefWindowProcW itself, so no Go callback is made. The code
// that calls the system is in window_windows.go; the structure layouts and
// the error helper are plain Go here, and are tested on every system.
package wintest
