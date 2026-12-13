#import <CoreGraphics/CoreGraphics.h>
#import <CoreVideo/CoreVideo.h>
#import <Foundation/Foundation.h>
#import <QuartzCore/QuartzCore.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#import <dlfcn.h>
#import <stdlib.h>
#import <string.h>

#import "shim_darwin.h"

// MSCTAnswer carries what a completion handler was given back to the thread
// that waits for it. The handler's block holds it, so a handler that runs
// after the wait timed out writes into live memory and nothing is read.
@interface MSCTAnswer : NSObject
@property(nonatomic, strong) dispatch_semaphore_t done;
@property(nonatomic, strong) SCShareableContent *content;
@property(nonatomic, strong) NSError *error;
@property(nonatomic, assign) CGImageRef image;
@end

@implementation MSCTAnswer
- (instancetype)init {
	self = [super init];
	if (self != nil) {
		_done = dispatch_semaphore_create(0);
	}

	return self;
}

- (void)dealloc {
	if (_image != NULL) {
		CGImageRelease(_image);
	}
}

- (BOOL)wait:(double)seconds {
	return dispatch_semaphore_wait(_done, dispatch_time(DISPATCH_TIME_NOW, (int64_t)(seconds * NSEC_PER_SEC))) == 0;
}
@end

// MSCTCapturer remembers the SCWindow of the window it last pictured, with
// the frame it had then. A moved or resized window is looked up again.
@interface MSCTCapturer : NSObject
@property(nonatomic, strong) SCWindow *window;
@property(nonatomic, assign) CGRect frame;
@end

@implementation MSCTCapturer
@end

static void set_detail(msct_shot *out, NSString *text) {
	if (text != nil) {
		strlcpy(out->detail, text.UTF8String, sizeof(out->detail));
	}
}

static void fail(msct_shot *out, int status, long code, NSString *text) {
	out->status = status;
	out->code = code;
	set_detail(out, text);
}

// fail_with maps an NSError of ScreenCaptureKit to a status.
static void fail_with(msct_shot *out, NSError *error) {
	if ([error.domain isEqualToString:SCStreamErrorDomain] && error.code == SCStreamErrorUserDeclined) {
		fail(out, MSCT_SHOT_NO_PERMISSION, error.code, error.localizedDescription);
		return;
	}

	fail(out, MSCT_SHOT_FAILED, error.code, error.localizedDescription);
}

// window_frame reads the window's current frame from the window server. It
// is false when there is no such window.
static BOOL window_frame(uint32_t window, CGRect *frame) {
	CFArrayRef list = CGWindowListCopyWindowInfo(kCGWindowListOptionIncludingWindow, window);
	if (list == NULL) {
		return NO;
	}

	BOOL ok = NO;
	if (CFArrayGetCount(list) > 0) {
		CFDictionaryRef d = CFArrayGetValueAtIndex(list, 0);
		CFTypeRef bounds = CFDictionaryGetValue(d, kCGWindowBounds);
		ok = bounds != NULL && CFGetTypeID(bounds) == CFDictionaryGetTypeID() &&
		     CGRectMakeWithDictionaryRepresentation(bounds, frame);
	}

	CFRelease(list);

	return ok;
}

// find_window fills capturer.window for the window id, asking
// SCShareableContent when it is not the remembered one.
static BOOL find_window(MSCTCapturer *capturer, uint32_t window, CGRect frame, double timeout, msct_shot *out) {
	if (capturer.window != nil && capturer.window.windowID == window && CGRectEqualToRect(capturer.frame, frame)) {
		return YES;
	}

	capturer.window = nil;

	CFTimeInterval start = CACurrentMediaTime();
	MSCTAnswer *answer = [[MSCTAnswer alloc] init];

	[SCShareableContent getShareableContentExcludingDesktopWindows:NO
						   onScreenWindowsOnly:NO
						     completionHandler:^(SCShareableContent *content, NSError *error) {
							     answer.content = content;
							     answer.error = error;
							     dispatch_semaphore_signal(answer.done);
						     }];

	if (![answer wait:timeout]) {
		fail(out, MSCT_SHOT_TIMEOUT, 0, @"SCShareableContent did not call back");
		return NO;
	}

	out->lookup_ms = (CACurrentMediaTime() - start) * 1000;

	if (answer.content == nil) {
		if (answer.error != nil) {
			fail_with(out, answer.error);
		} else {
			fail(out, MSCT_SHOT_FAILED, 0, @"SCShareableContent returned nothing");
		}

		return NO;
	}

	for (SCWindow *w in answer.content.windows) {
		if (w.windowID == window) {
			capturer.window = w;
			capturer.frame = frame;

			return YES;
		}
	}

	fail(out, MSCT_SHOT_NO_WINDOW, 0, @"ScreenCaptureKit lists no such window");

	return NO;
}

// copy_name writes the colour space's name, or "unnamed".
static void copy_name(CGColorSpaceRef space, char *buf, size_t bytes) {
	strlcpy(buf, "unnamed", bytes);
	if (space == NULL) {
		return;
	}

	CFStringRef name = CGColorSpaceCopyName(space);
	if (name != NULL) {
		CFStringGetCString(name, buf, (CFIndex)bytes, kCFStringEncodingUTF8);
		CFRelease(name);
	}
}

static BOOL is_srgb(CGColorSpaceRef space) {
	if (space == NULL) {
		return NO;
	}

	CFStringRef name = CGColorSpaceCopyName(space);
	if (name == NULL) {
		return NO;
	}

	BOOL same = CFEqual(name, kCGColorSpaceSRGB);
	CFRelease(name);

	return same;
}

// is_bgra reports whether the image's bytes are already 8-bit B, G, R, A.
static BOOL is_bgra(CGImageRef image) {
	if (CGImageGetBitsPerPixel(image) != 32 || CGImageGetBitsPerComponent(image) != 8) {
		return NO;
	}

	CGBitmapInfo info = CGImageGetBitmapInfo(image);
	if ((info & kCGBitmapByteOrderMask) != kCGBitmapByteOrder32Little) {
		return NO;
	}

	CGImageAlphaInfo alpha = (CGImageAlphaInfo)(info & kCGBitmapAlphaInfoMask);

	return alpha == kCGImageAlphaPremultipliedFirst || alpha == kCGImageAlphaFirst || alpha == kCGImageAlphaNoneSkipFirst;
}

// take_pixels hands the image's pixels to out: the system's own bytes when
// they are BGRA sRGB already, a redrawn copy otherwise.
static void take_pixels(CGImageRef image, msct_shot *out) {
	size_t width = CGImageGetWidth(image);
	size_t height = CGImageGetHeight(image);
	CGColorSpaceRef space = CGImageGetColorSpace(image);

	copy_name(space, out->color_space, sizeof(out->color_space));

	if (width == 0 || height == 0) {
		fail(out, MSCT_SHOT_FAILED, 0, @"the picture is empty");
		return;
	}

	out->width = (int)width;
	out->height = (int)height;

	if (is_bgra(image) && is_srgb(space)) {
		CFDataRef data = CGDataProviderCopyData(CGImageGetDataProvider(image));
		size_t stride = CGImageGetBytesPerRow(image);

		if (data != NULL && (size_t)CFDataGetLength(data) >= stride * (height - 1) + width * 4) {
			out->pix = CFDataGetBytePtr(data);
			out->stride = (int)stride;
			out->data_ref = (void *)data;

			return;
		}

		if (data != NULL) {
			CFRelease(data);
		}
	}

	size_t stride = width * 4;
	uint8_t *pix = calloc(height, stride);
	CGColorSpaceRef srgb = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
	CGContextRef ctx = NULL;

	if (pix != NULL && srgb != NULL) {
		ctx = CGBitmapContextCreate(pix, width, height, 8, stride, srgb,
					    kCGBitmapByteOrder32Little | kCGImageAlphaPremultipliedFirst);
	}

	if (ctx == NULL) {
		free(pix);
		if (srgb != NULL) {
			CGColorSpaceRelease(srgb);
		}

		fail(out, MSCT_SHOT_FAILED, 0, @"could not redraw the picture as BGRA sRGB");

		return;
	}

	CGContextSetInterpolationQuality(ctx, kCGInterpolationNone);
	CGContextSetBlendMode(ctx, kCGBlendModeCopy);
	CGContextDrawImage(ctx, CGRectMake(0, 0, width, height), image);
	CGContextRelease(ctx);
	CGColorSpaceRelease(srgb);

	out->pix = pix;
	out->stride = (int)stride;
	out->malloced = pix;
	out->converted = 1;
}

// screenshot takes the picture with SCScreenshotManager.
static void screenshot(MSCTCapturer *capturer, uint32_t window, CGRect frame, int resolution, double timeout,
		       msct_shot *out) {
	if (!find_window(capturer, window, frame, timeout, out)) {
		return;
	}

	SCContentFilter *filter = [[SCContentFilter alloc] initWithDesktopIndependentWindow:capturer.window];
	double scale = filter.pointPixelScale;
	if (scale <= 0) {
		scale = 1;
	}

	out->display_scale = scale;

	// The picture is asked for at exactly the window's own size, in points
	// or in backing pixels, so the system has nothing to resample.
	double factor = resolution == MSCT_RESOLUTION_BEST ? scale : 1;

	SCStreamConfiguration *config = [[SCStreamConfiguration alloc] init];
	config.width = (size_t)llround(frame.size.width * factor);
	config.height = (size_t)llround(frame.size.height * factor);
	config.captureResolution = resolution == MSCT_RESOLUTION_BEST ? SCCaptureResolutionBest : SCCaptureResolutionNominal;
	config.scalesToFit = NO;
	config.showsCursor = NO;
	config.ignoreShadowsSingleWindow = YES;
	config.ignoreGlobalClipSingleWindow = YES;
	config.colorSpaceName = kCGColorSpaceSRGB;
	config.pixelFormat = kCVPixelFormatType_32BGRA;

	CFTimeInterval start = CACurrentMediaTime();
	MSCTAnswer *answer = [[MSCTAnswer alloc] init];

	[SCScreenshotManager captureImageWithFilter:filter
				      configuration:config
				  completionHandler:^(CGImageRef image, NSError *error) {
					  if (image != NULL) {
						  answer.image = CGImageRetain(image);
					  }

					  answer.error = error;
					  dispatch_semaphore_signal(answer.done);
				  }];

	if (![answer wait:timeout]) {
		fail(out, MSCT_SHOT_TIMEOUT, 0, @"SCScreenshotManager did not call back");
		return;
	}

	out->capture_ms = (CACurrentMediaTime() - start) * 1000;

	if (answer.image == NULL) {
		// The remembered window may be stale: look it up afresh next time.
		capturer.window = nil;

		if (answer.error != nil) {
			fail_with(out, answer.error);
		} else {
			fail(out, MSCT_SHOT_FAILED, 0, @"SCScreenshotManager returned no picture");
		}

		return;
	}

	take_pixels(answer.image, out);
}

typedef CGImageRef (*window_list_create_image)(CGRect, uint32_t, uint32_t, uint32_t);

// window_list_image takes the picture with CGWindowListCreateImage, the
// older way of picturing a window. The SDK marks the function obsoleted, so it cannot be named at compile time; the symbol is
// still exported and is found at run time.
static void window_list_image(uint32_t window, int resolution, msct_shot *out) {
	window_list_create_image create = (window_list_create_image)dlsym(RTLD_DEFAULT, "CGWindowListCreateImage");
	if (create == NULL) {
		fail(out, MSCT_SHOT_FAILED, 0, @"CGWindowListCreateImage is not exported any more");
		return;
	}

	// kCGWindowImageBoundsIgnoreFraming, then best or nominal resolution.
	uint32_t options = 1 | (resolution == MSCT_RESOLUTION_BEST ? 8 : 16);

	CFTimeInterval start = CACurrentMediaTime();
	CGImageRef image = create(CGRectNull, kCGWindowListOptionIncludingWindow, window, options);
	out->capture_ms = (CACurrentMediaTime() - start) * 1000;

	if (image == NULL) {
		fail(out, MSCT_SHOT_FAILED, 0, @"CGWindowListCreateImage returned no picture");
		return;
	}

	take_pixels(image, out);
	CGImageRelease(image);
}

void *msct_capturer_new(void) {
	return (void *)CFBridgingRetain([[MSCTCapturer alloc] init]);
}

void msct_capturer_free(void *capturer) {
	if (capturer != NULL) {
		CFBridgingRelease(capturer);
	}
}

void msct_capture(void *handle, uint32_t window, int method, int resolution, double timeout_seconds, msct_shot *out) {
	@autoreleasepool {
		memset(out, 0, sizeof(*out));

		MSCTCapturer *capturer = (__bridge MSCTCapturer *)handle;

		// Asked first, so that a missing permission never reaches
		// ScreenCaptureKit, which would answer with a system prompt.
		if (!CGPreflightScreenCaptureAccess()) {
			fail(out, MSCT_SHOT_NO_PERMISSION, 0, nil);
			return;
		}

		CGRect frame = CGRectZero;
		if (!window_frame(window, &frame)) {
			capturer.window = nil;
			fail(out, MSCT_SHOT_NO_WINDOW, 0, nil);

			return;
		}

		out->window_width = frame.size.width;
		out->window_height = frame.size.height;

		if (frame.size.width < 1 || frame.size.height < 1) {
			fail(out, MSCT_SHOT_FAILED, 0, @"the window has no size");
			return;
		}

		if (method == MSCT_METHOD_WINDOW_LIST) {
			window_list_image(window, resolution, out);
		} else {
			screenshot(capturer, window, frame, resolution, timeout_seconds, out);
		}

		if (out->status != MSCT_SHOT_OK) {
			msct_shot_free(out);
		}
	}
}

void msct_shot_free(msct_shot *shot) {
	if (shot->data_ref != NULL) {
		CFRelease((CFDataRef)shot->data_ref);
		shot->data_ref = NULL;
	}

	if (shot->malloced != NULL) {
		free(shot->malloced);
		shot->malloced = NULL;
	}

	shot->pix = NULL;
}
