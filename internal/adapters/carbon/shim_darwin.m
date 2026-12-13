#import <Carbon/Carbon.h>
#import <CoreGraphics/CoreGraphics.h>
#import <Foundation/Foundation.h>
#import <dispatch/dispatch.h>

#import "shim_darwin.h"

// msctCarbonPressed is in hotkeys_darwin.go.
extern void msctCarbonPressed(uintptr_t owner, uint32_t id);

// The signature every msct hotkey carries ('msct'), so that a press of
// another part of the process's hotkeys is left alone.
static const OSType signature = 'msct';

// handler is the installed event handler and owner the Go side it calls,
// refs the registered hotkeys by id. They are touched on the main thread
// only.
static EventHandlerRef handler = NULL;
static uintptr_t owner = 0;
static EventHotKeyRef refs[MSCT_HOTKEY_MAX + 1];

// on_main runs block on the main thread and returns its answer, or
// MSCT_HOTKEY_TIMEOUT when the main thread did not run it in time. A block
// that runs after the wait has given up still runs whole: what it touches is
// the shim's own state, which the next call sees.
static int on_main(int (^block)(void)) {
	if ([NSThread isMainThread]) {
		return block();
	}

	__block int answer = MSCT_HOTKEY_TIMEOUT;
	dispatch_semaphore_t done = dispatch_semaphore_create(0);

	dispatch_async(dispatch_get_main_queue(), ^{
		answer = block();
		dispatch_semaphore_signal(done);
	});

	if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, (int64_t)MSCT_HOTKEY_WAIT_MS * NSEC_PER_MSEC)) != 0) {
		return MSCT_HOTKEY_TIMEOUT;
	}

	return answer;
}

static OSStatus pressed(EventHandlerCallRef next, EventRef event, void *data) {
	(void)next;
	(void)data;

	EventHotKeyID key;
	OSStatus status = GetEventParameter(event, kEventParamDirectObject, typeEventHotKeyID, NULL, sizeof(key), NULL, &key);
	if (status != noErr || key.signature != signature) {
		return eventNotHandledErr;
	}

	if (owner != 0) {
		msctCarbonPressed(owner, key.id);
	}

	return noErr;
}

int msct_hotkey_install(uintptr_t to) {
	return on_main(^int {
		owner = to;

		if (handler != NULL) {
			return MSCT_HOTKEY_OK;
		}

		EventTypeSpec spec = {kEventClassKeyboard, kEventHotKeyPressed};
		OSStatus status = InstallEventHandler(GetApplicationEventTarget(), NewEventHandlerUPP(pressed), 1, &spec, NULL, &handler);

		return status == noErr ? MSCT_HOTKEY_OK : MSCT_HOTKEY_REFUSED;
	});
}

int msct_hotkey_remove(void) {
	return on_main(^int {
		owner = 0;

		if (handler == NULL) {
			return MSCT_HOTKEY_OK;
		}

		OSStatus status = RemoveEventHandler(handler);
		handler = NULL;

		return status == noErr ? MSCT_HOTKEY_OK : MSCT_HOTKEY_REFUSED;
	});
}

int msct_hotkey_register(uint32_t id, uint32_t code, uint32_t modifiers) {
	if (id == 0 || id > MSCT_HOTKEY_MAX) {
		return MSCT_HOTKEY_REFUSED;
	}

	return on_main(^int {
		if (refs[id] != NULL) {
			UnregisterEventHotKey(refs[id]);
			refs[id] = NULL;
		}

		EventHotKeyID key = {signature, id};
		EventHotKeyRef ref = NULL;
		OSStatus status = RegisterEventHotKey(code, modifiers, key, GetApplicationEventTarget(), 0, &ref);

		if (status == eventHotKeyExistsErr) {
			return MSCT_HOTKEY_TAKEN;
		}

		if (status != noErr || ref == NULL) {
			return MSCT_HOTKEY_REFUSED;
		}

		refs[id] = ref;

		return MSCT_HOTKEY_OK;
	});
}

int msct_hotkey_unregister(uint32_t id) {
	if (id == 0 || id > MSCT_HOTKEY_MAX) {
		return MSCT_HOTKEY_UNKNOWN;
	}

	return on_main(^int {
		if (refs[id] == NULL) {
			return MSCT_HOTKEY_UNKNOWN;
		}

		OSStatus status = UnregisterEventHotKey(refs[id]);
		refs[id] = NULL;

		return status == noErr ? MSCT_HOTKEY_OK : MSCT_HOTKEY_REFUSED;
	});
}

int msct_gui_session(void) {
	CFDictionaryRef session = CGSessionCopyCurrentDictionary();
	if (session == NULL) {
		return 0;
	}

	CFRelease(session);

	return 1;
}

int msct_on_main_thread(void) {
	return [NSThread isMainThread] ? 1 : 0;
}

void msct_pump_main(double seconds) {
	if (![NSThread isMainThread]) {
		return;
	}

	CFRunLoopRunInMode(kCFRunLoopDefaultMode, seconds, true);
}
