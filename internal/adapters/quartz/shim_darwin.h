// The C face of shim_darwin.m: the CoreGraphics window list, the frontmost
// application, the Screen Recording permission and a display's backing scale.
#ifndef MSCT_QUARTZ_SHIM_H
#define MSCT_QUARTZ_SHIM_H

#include <stdint.h>

enum {
	MSCT_TEXT_BYTES = 512,
};

// One window of CGWindowListCopyWindowInfo. owner and title are UTF-8 and
// NUL-terminated, cut at a character boundary when longer than the buffer.
typedef struct {
	uint32_t id;
	int32_t pid;
	int32_t layer;
	int32_t on_screen;
	int32_t has_bounds;
	double x;
	double y;
	double width;
	double height;
	char owner[MSCT_TEXT_BYTES];
	char title[MSCT_TEXT_BYTES];
} msct_window;

// msct_window_list writes a malloc'd array to *out and returns its length,
// or -1 when the window server gave no list. The caller frees *out. With
// on_screen_only the list is front to back; without it it also holds
// minimised and hidden windows.
int msct_window_list(int on_screen_only, msct_window **out);

// msct_window_bounds writes window id's number, process, layer, on-screen
// flag and bounds to *out (no owner, no title), and returns 1, or 0 when
// the window is gone, or -1 when the window server gave no answer. It asks
// for that one window alone (CGWindowListCreateDescriptionFromArray).
int msct_window_bounds(uint32_t id, msct_window *out);

// msct_frontmost writes the frontmost application's name to name and
// returns its process id, or 0 when there is none.
int32_t msct_frontmost(char *name, int name_bytes);

// msct_screen_access reports the Screen Recording permission. With request
// it asks for it when it is missing.
int msct_screen_access(int request);

// msct_display_scale returns the backing pixels per point of the display
// under the rectangle (global points, top left origin), or 0 when no display
// is under it.
double msct_display_scale(double x, double y, double width, double height);

#endif
