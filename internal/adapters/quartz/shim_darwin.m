#import <AppKit/AppKit.h>
#import <CoreGraphics/CoreGraphics.h>
#import <stdlib.h>

#import "shim_darwin.h"

// copy_text writes s to buf as UTF-8, as many whole characters as fit.
static void copy_text(CFTypeRef s, char *buf, int bytes) {
	buf[0] = 0;
	if (s == NULL || CFGetTypeID(s) != CFStringGetTypeID()) {
		return;
	}

	CFIndex used = 0;
	CFStringGetBytes((CFStringRef)s, CFRangeMake(0, CFStringGetLength((CFStringRef)s)), kCFStringEncodingUTF8, '?',
			 false, (UInt8 *)buf, bytes - 1, &used);
	buf[used] = 0;
}

static int64_t number(CFDictionaryRef d, CFStringRef key) {
	int64_t n = 0;
	CFTypeRef v = CFDictionaryGetValue(d, key);
	if (v != NULL && CFGetTypeID(v) == CFNumberGetTypeID()) {
		CFNumberGetValue((CFNumberRef)v, kCFNumberSInt64Type, &n);
	}

	return n;
}

// fill writes what a window's description says of it to w, all but its
// owner and title.
static void fill(CFDictionaryRef d, msct_window *w) {
	w->id = (uint32_t)number(d, kCGWindowNumber);
	w->pid = (int32_t)number(d, kCGWindowOwnerPID);
	w->layer = (int32_t)number(d, kCGWindowLayer);

	CFTypeRef on = CFDictionaryGetValue(d, kCGWindowIsOnscreen);
	w->on_screen = on != NULL && CFGetTypeID(on) == CFBooleanGetTypeID() && CFBooleanGetValue(on);

	CGRect r = CGRectZero;
	CFTypeRef bounds = CFDictionaryGetValue(d, kCGWindowBounds);
	if (bounds != NULL && CFGetTypeID(bounds) == CFDictionaryGetTypeID() &&
	    CGRectMakeWithDictionaryRepresentation(bounds, &r)) {
		w->has_bounds = 1;
		w->x = r.origin.x;
		w->y = r.origin.y;
		w->width = r.size.width;
		w->height = r.size.height;
	}
}

int msct_window_list(int on_screen_only, msct_window **out) {
	*out = NULL;

	CGWindowListOption option = kCGWindowListExcludeDesktopElements;
	if (on_screen_only) {
		option |= kCGWindowListOptionOnScreenOnly;
	}

	CFArrayRef list = CGWindowListCopyWindowInfo(option, kCGNullWindowID);
	if (list == NULL) {
		return -1;
	}

	CFIndex count = CFArrayGetCount(list);
	msct_window *windows = calloc(count > 0 ? (size_t)count : 1, sizeof(msct_window));
	if (windows == NULL) {
		CFRelease(list);
		return -1;
	}

	for (CFIndex i = 0; i < count; i++) {
		CFDictionaryRef d = CFArrayGetValueAtIndex(list, i);
		msct_window *w = &windows[i];

		fill(d, w);

		copy_text(CFDictionaryGetValue(d, kCGWindowOwnerName), w->owner, MSCT_TEXT_BYTES);
		copy_text(CFDictionaryGetValue(d, kCGWindowName), w->title, MSCT_TEXT_BYTES);
	}

	CFRelease(list);
	*out = windows;

	return (int)count;
}

int msct_window_bounds(uint32_t id, msct_window *out) {
	*out = (msct_window){0};

	// The array holds the window number itself, not an object: no
	// callbacks retain or release it.
	const void *ids[1] = {(const void *)(uintptr_t)id};
	CFArrayRef wanted = CFArrayCreate(kCFAllocatorDefault, ids, 1, NULL);
	if (wanted == NULL) {
		return -1;
	}

	CFArrayRef list = CGWindowListCreateDescriptionFromArray(wanted);
	CFRelease(wanted);

	if (list == NULL) {
		return -1;
	}

	int found = 0;

	if (CFArrayGetCount(list) > 0) {
		CFDictionaryRef d = CFArrayGetValueAtIndex(list, 0);

		fill(d, out);
		// A description of another window, or of none, is no answer.
		found = out->id == id ? 1 : 0;
	}

	CFRelease(list);

	return found;
}

int32_t msct_frontmost(char *name, int name_bytes) {
	@autoreleasepool {
		name[0] = 0;

		NSRunningApplication *app = [[NSWorkspace sharedWorkspace] frontmostApplication];
		if (app == nil) {
			return 0;
		}

		copy_text((__bridge CFTypeRef)app.localizedName, name, name_bytes);

		return (int32_t)app.processIdentifier;
	}
}

int msct_screen_access(int request) {
	if (CGPreflightScreenCaptureAccess()) {
		return 1;
	}

	if (!request) {
		return 0;
	}

	return CGRequestScreenCaptureAccess() ? 1 : 0;
}

double msct_display_scale(double x, double y, double width, double height) {
	CGDirectDisplayID display = 0;
	uint32_t found = 0;

	if (CGGetDisplaysWithRect(CGRectMake(x, y, width, height), 1, &display, &found) != kCGErrorSuccess || found == 0) {
		return 0;
	}

	CGDisplayModeRef mode = CGDisplayCopyDisplayMode(display);
	if (mode == NULL) {
		return 0;
	}

	size_t points = CGDisplayModeGetWidth(mode);
	size_t pixels = CGDisplayModeGetPixelWidth(mode);
	CGDisplayModeRelease(mode);

	if (points == 0) {
		return 0;
	}

	return (double)pixels / (double)points;
}
