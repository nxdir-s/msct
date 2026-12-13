#import <AppKit/AppKit.h>

#import "shim_darwin.h"

// overlay is one of the application's own windows: not a tooltip, a menu
// or any other helper panel AppKit keeps. A window is not asked whether it
// is visible: Ebitengine shows it only after its first frame, which is after
// the first Update.
static BOOL overlay(NSWindow *window) {
	return ![window isKindOfClass:[NSPanel class]] && window.contentView != nil;
}

// first_overlay is the application's window, or nil before it has one.
static NSWindow *first_overlay(void) {
	for (NSWindow *window in [NSApp windows]) {
		if (overlay(window)) {
			return window;
		}
	}

	return nil;
}

// main_top is where global points from the main display's top left are
// flipped into AppKit's, whose origin is that display's bottom left: the
// first screen's top. It is 0 when there is no screen.
static CGFloat main_top(void) {
	NSArray<NSScreen *> *screens = [NSScreen screens];
	if (screens.count == 0) {
		return 0;
	}

	NSRect f = screens[0].frame;

	return f.origin.y + f.size.height;
}

int msct_window_raise(int level) {
	if (![NSThread isMainThread]) {
		return MSCT_WINDOW_NOT_MAIN_THREAD;
	}

	@autoreleasepool {
		int raised = 0;

		for (NSWindow *window in [NSApp windows]) {
			if (!overlay(window)) {
				continue;
			}

			window.level = level;
			window.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces |
						    NSWindowCollectionBehaviorFullScreenAuxiliary |
						    NSWindowCollectionBehaviorStationary |
						    NSWindowCollectionBehaviorIgnoresCycle;
			window.hidesOnDeactivate = NO;
			raised++;
		}

		return raised > 0 ? MSCT_WINDOW_OK : MSCT_WINDOW_NONE;
	}
}

int msct_window_place(double x, double y) {
	if (![NSThread isMainThread]) {
		return MSCT_WINDOW_NOT_MAIN_THREAD;
	}

	@autoreleasepool {
		NSWindow *window = first_overlay();
		if (window == nil || [NSScreen screens].count == 0) {
			return MSCT_WINDOW_NONE;
		}

		[window setFrameTopLeftPoint:NSMakePoint(x, main_top() - y)];

		return MSCT_WINDOW_OK;
	}
}

int msct_window_top_left(double *x, double *y) {
	if (![NSThread isMainThread]) {
		return MSCT_WINDOW_NOT_MAIN_THREAD;
	}

	@autoreleasepool {
		NSWindow *window = first_overlay();
		if (window == nil || [NSScreen screens].count == 0) {
			return MSCT_WINDOW_NONE;
		}

		NSRect f = window.frame;
		*x = f.origin.x;
		*y = main_top() - (f.origin.y + f.size.height);

		return MSCT_WINDOW_OK;
	}
}

int msct_window_state(msct_overlay_state *out) {
	*out = (msct_overlay_state){0};

	if (![NSThread isMainThread]) {
		return MSCT_WINDOW_NOT_MAIN_THREAD;
	}

	@autoreleasepool {
		NSWindow *window = first_overlay();
		if (window == nil) {
			return MSCT_WINDOW_NONE;
		}

		NSRect f = window.frame;

		out->level = (int)window.level;
		out->visible = window.isVisible ? 1 : 0;
		out->key = window.isKeyWindow ? 1 : 0;
		out->app_active = NSApp.isActive ? 1 : 0;
		out->x = f.origin.x;
		out->y = main_top() - (f.origin.y + f.size.height);
		out->width = f.size.width;
		out->height = f.size.height;

		return MSCT_WINDOW_OK;
	}
}

int msct_set_activation(int accessory) {
	if (![NSThread isMainThread]) {
		return MSCT_WINDOW_NOT_MAIN_THREAD;
	}

	@autoreleasepool {
		NSApplicationActivationPolicy policy =
			accessory ? NSApplicationActivationPolicyAccessory : NSApplicationActivationPolicyRegular;

		NSApplication *app = [NSApplication sharedApplication];

		// Asking for the policy the application already has is answered
		// with NO, so it is not asked.
		if (app.activationPolicy == policy) {
			return MSCT_WINDOW_OK;
		}

		return [app setActivationPolicy:policy] ? MSCT_WINDOW_OK : MSCT_WINDOW_REFUSED;
	}
}

int msct_floating_level(void) {
	return (int)NSFloatingWindowLevel;
}

int msct_alert(const char *title, const char *text, double seconds) {
	if (![NSThread isMainThread]) {
		return MSCT_WINDOW_NOT_MAIN_THREAD;
	}

	@autoreleasepool {
		NSString *t = [NSString stringWithUTF8String:title];
		NSString *body = [NSString stringWithUTF8String:text];

		if (t == nil || body == nil) {
			return MSCT_WINDOW_REFUSED;
		}

		NSApplication *app = [NSApplication sharedApplication];

		// A binary started from a terminal has no policy yet, and could not
		// show a window: it shows this one without a Dock icon.
		if (app.activationPolicy == NSApplicationActivationPolicyProhibited) {
			[app setActivationPolicy:NSApplicationActivationPolicyAccessory];
		}

		NSAlert *alert = [[NSAlert alloc] init];
		alert.alertStyle = NSAlertStyleWarning;
		alert.messageText = t;
		alert.informativeText = body;
		[alert addButtonWithTitle:@"OK"];

		// Nobody there to close it: it closes by itself.
		NSTimer *timer = [NSTimer timerWithTimeInterval:seconds
							repeats:NO
							  block:^(NSTimer *_) {
							    [app abortModal];
							  }];
		[[NSRunLoop mainRunLoop] addTimer:timer forMode:NSModalPanelRunLoopMode];

		[app activateIgnoringOtherApps:YES];
		[alert runModal];
		[timer invalidate];

		return MSCT_WINDOW_OK;
	}
}

// board is the pasteboard called name, or the general one.
static NSPasteboard *board(const char *name) {
	if (name == NULL) {
		return [NSPasteboard generalPasteboard];
	}

	NSString *n = [NSString stringWithUTF8String:name];

	return n == nil ? nil : [NSPasteboard pasteboardWithName:n];
}

int msct_pasteboard_set(const char *name, const char *text) {
	@autoreleasepool {
		NSString *value = [NSString stringWithUTF8String:text];
		NSPasteboard *pb = board(name);

		if (value == nil || pb == nil) {
			return MSCT_DESKTOP_BAD_TEXT;
		}

		[pb clearContents];

		return [pb setString:value forType:NSPasteboardTypeString] ? MSCT_DESKTOP_OK : MSCT_DESKTOP_REFUSED;
	}
}

char *msct_pasteboard_get(const char *name) {
	@autoreleasepool {
		NSString *value = [board(name) stringForType:NSPasteboardTypeString];

		if (value == nil) {
			return NULL;
		}

		const char *utf8 = [value UTF8String];

		return utf8 == NULL ? NULL : strdup(utf8);
	}
}

char *msct_pasteboard_unique(void) {
	@autoreleasepool {
		const char *utf8 = [[NSPasteboard pasteboardWithUniqueName].name UTF8String];

		return utf8 == NULL ? NULL : strdup(utf8);
	}
}

void msct_pasteboard_release(const char *name) {
	@autoreleasepool {
		[board(name) releaseGlobally];
	}
}

int msct_open_folder(const char *path) {
	@autoreleasepool {
		NSString *p = [NSString stringWithUTF8String:path];

		if (p == nil) {
			return MSCT_DESKTOP_BAD_TEXT;
		}

		NSURL *url = [NSURL fileURLWithPath:p isDirectory:YES];

		return [[NSWorkspace sharedWorkspace] openURL:url] ? MSCT_DESKTOP_OK : MSCT_DESKTOP_REFUSED;
	}
}
