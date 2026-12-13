// The C face of shim_darwin.m: the level, collection behaviour and place of
// msct's own window, the application's activation policy and an alert (main
// thread only),
// the pasteboard, and opening a folder in the Finder.
#ifndef MSCT_APPKIT_SHIM_H
#define MSCT_APPKIT_SHIM_H

enum {
	MSCT_WINDOW_OK = 0,
	// The call was not made on the main thread.
	MSCT_WINDOW_NOT_MAIN_THREAD = 1,
	// The application has no window yet.
	MSCT_WINDOW_NONE = 2,
	// AppKit refused the activation policy.
	MSCT_WINDOW_REFUSED = 3,
};

// msct_window_raise puts every window of the application on level and makes
// it join all Spaces, sit beside full-screen windows and stay put in Mission
// Control.
int msct_window_raise(int level);

// msct_window_place puts the top-left corner of the application's window at
// (x, y), in global points from the main display's top left (the window
// server's coordinates), flipped against the first screen's frame into
// AppKit's.
int msct_window_place(double x, double y);

// msct_window_top_left writes where the top-left corner of the application's
// window is, in the same global points.
int msct_window_top_left(double *x, double *y);

// msct_overlay_state is what msct_window_state reports of the application's
// window, for the tests.
typedef struct {
	int level;
	int visible;
	int key;
	int app_active;
	// x, y, width and height are the window's frame in global points from
	// the main display's top left.
	double x;
	double y;
	double width;
	double height;
} msct_overlay_state;

// msct_window_state writes the state of the application's window to *out.
int msct_window_state(msct_overlay_state *out);

// msct_set_activation makes the application an accessory (no Dock icon, no
// menu bar) or a regular one.
int msct_set_activation(int accessory);

// msct_floating_level is NSFloatingWindowLevel.
int msct_floating_level(void);

// msct_alert shows a warning with title and text (UTF-8) and an OK button,
// and waits until it is closed, or until seconds have gone by. It is for a
// message before the overlay exists, such as msct running already.
int msct_alert(const char *title, const char *text, double seconds);

enum {
	MSCT_DESKTOP_OK = 0,
	// The pasteboard did not take the text, or the Finder did not open the
	// path.
	MSCT_DESKTOP_REFUSED = 1,
	// The text or the path is not valid UTF-8.
	MSCT_DESKTOP_BAD_TEXT = 2,
};

// msct_pasteboard_set replaces what is on a pasteboard with text (UTF-8).
// name is the pasteboard's name, or NULL for the general one, which is the
// clipboard.
int msct_pasteboard_set(const char *name, const char *text);

// msct_pasteboard_get returns the text on a pasteboard as a malloc'd UTF-8
// string the caller frees, or NULL when it holds no text.
char *msct_pasteboard_get(const char *name);

// msct_pasteboard_unique makes a pasteboard with a name of its own and
// returns the name as a malloc'd string the caller frees.
char *msct_pasteboard_unique(void);

// msct_pasteboard_release gives a named pasteboard back to the system.
void msct_pasteboard_release(const char *name);

// msct_open_folder shows the folder at path (UTF-8) in the Finder.
int msct_open_folder(const char *path);

#endif
