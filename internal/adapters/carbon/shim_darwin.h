// The C face of shim_darwin.m: Carbon's global hotkeys
// (RegisterEventHotKey), with the one event handler that hands each press
// to Go. Every call is made on the main thread: directly when the caller is
// on it, otherwise through the main dispatch queue, waiting at most
// MSCT_HOTKEY_WAIT_MS for it.
#ifndef MSCT_CARBON_SHIM_H
#define MSCT_CARBON_SHIM_H

#include <stdint.h>

enum {
	MSCT_HOTKEY_OK = 0,
	// Another application has registered the same key.
	MSCT_HOTKEY_TAKEN = 1,
	// Carbon refused for another reason, or there is no room for one more.
	MSCT_HOTKEY_REFUSED = 2,
	// The main thread did not run the call in time.
	MSCT_HOTKEY_TIMEOUT = 3,
	// The id is not one this shim registered.
	MSCT_HOTKEY_UNKNOWN = 4,

	// MSCT_HOTKEY_MAX is how many hotkeys can be registered at once.
	MSCT_HOTKEY_MAX = 32,
	// MSCT_HOTKEY_WAIT_MS is how long a call off the main thread waits.
	MSCT_HOTKEY_WAIT_MS = 2000,
};

// msct_hotkey_install installs the event handler that calls
// msctCarbonPressed(owner, id) for every press of a hotkey registered here.
int msct_hotkey_install(uintptr_t owner);

// msct_hotkey_remove removes the event handler again.
int msct_hotkey_remove(void);

// msct_hotkey_register registers key code with the Carbon modifier mask
// under id, a number from 1 the caller chooses.
int msct_hotkey_register(uint32_t id, uint32_t code, uint32_t modifiers);

// msct_hotkey_unregister unregisters the hotkey registered under id.
int msct_hotkey_unregister(uint32_t id);

// msct_gui_session is 1 when the process has a window server session to
// register hotkeys in, 0 when it runs without one (over ssh, in CI).
int msct_gui_session(void);

// msct_on_main_thread is 1 on the main thread.
int msct_on_main_thread(void);

// msct_pump_main runs the main thread's run loop once, for up to seconds,
// so that calls waiting for the main thread are run. Main thread only.
void msct_pump_main(double seconds);

#endif
