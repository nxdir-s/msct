// The C face of shim_darwin.m: one picture of one window alone, through
// ScreenCaptureKit's SCScreenshotManager, or through the older
// CGWindowListCreateImage found with dlsym.
#ifndef MSCT_SCREENCAPTUREKIT_SHIM_H
#define MSCT_SCREENCAPTUREKIT_SHIM_H

#include <stdint.h>

enum {
	MSCT_SHOT_OK = 0,
	// The Screen Recording permission is missing.
	MSCT_SHOT_NO_PERMISSION = 1,
	// The window server knows no window with this id.
	MSCT_SHOT_NO_WINDOW = 2,
	// A completion handler was not called in time.
	MSCT_SHOT_TIMEOUT = 3,
	// The system refused or returned no picture; code and detail say more.
	MSCT_SHOT_FAILED = 4,
};

enum {
	// One pixel per point of the window.
	MSCT_RESOLUTION_NOMINAL = 1,
	// The display's backing pixels: two per point on a Retina display.
	MSCT_RESOLUTION_BEST = 2,
};

enum {
	MSCT_METHOD_SCREENSHOT = 1,
	MSCT_METHOD_WINDOW_LIST = 2,
};

typedef struct {
	int status;
	long code;
	char detail[256];

	// pix is width x height pixels of B, G, R, A, stride bytes a row, in
	// sRGB. It is valid until msct_shot_free.
	const uint8_t *pix;
	int width;
	int height;
	int stride;

	// The window's frame in points when the picture was taken, and the
	// backing pixels per point of the display it is on.
	double window_width;
	double window_height;
	double display_scale;

	// color_space names the colour space the system delivered. converted
	// is 1 when the picture had to be redrawn into BGRA sRGB, 0 when the
	// system's own bytes are handed on untouched.
	char color_space[64];
	int converted;

	// lookup_ms is the time spent finding the window (0 when it was
	// remembered) and capture_ms the time the screenshot itself took.
	double lookup_ms;
	double capture_ms;

	// What msct_shot_free releases.
	void *data_ref;
	void *malloced;
} msct_shot;

// msct_capturer_new returns a capturer, which remembers the window it last
// pictured so that only the first picture pays for the lookup.
void *msct_capturer_new(void);
void msct_capturer_free(void *capturer);

// msct_capture pictures window and fills out. Each wait for the system is
// bounded by timeout_seconds.
void msct_capture(void *capturer, uint32_t window, int method, int resolution, double timeout_seconds, msct_shot *out);
void msct_shot_free(msct_shot *shot);

#endif
