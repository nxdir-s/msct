#import <CoreGraphics/CoreGraphics.h>
#import <Foundation/Foundation.h>
#import <Vision/Vision.h>
#import <stdlib.h>
#import <string.h>

#import "shim_darwin.h"

// MSCTReading carries Vision's answer from the queue it runs on to the
// thread that waits. The block holds it, so an answer that comes after the
// wait timed out is written into live memory and never read.
@interface MSCTReading : NSObject
@property(nonatomic, strong) dispatch_semaphore_t done;
@property(nonatomic, copy) NSString *text;
@property(nonatomic, strong) NSError *error;
@end

@implementation MSCTReading
- (instancetype)init {
	self = [super init];
	if (self != nil) {
		_done = dispatch_semaphore_create(0);
	}

	return self;
}
@end

// recognize runs one accurate text request without language correction and
// returns the pieces it found, left to right, joined by spaces.
static NSString *recognize(CGImageRef image, NSError **error) {
	VNRecognizeTextRequest *request = [[VNRecognizeTextRequest alloc] init];
	request.recognitionLevel = VNRequestTextRecognitionLevelAccurate;
	request.usesLanguageCorrection = NO;
	request.recognitionLanguages = @[ @"en-US" ];

	VNImageRequestHandler *handler = [[VNImageRequestHandler alloc] initWithCGImage:image options:@{}];
	if (![handler performRequests:@[ request ] error:error]) {
		return nil;
	}

	NSArray<VNRecognizedTextObservation *> *found = [request.results
		sortedArrayUsingComparator:^NSComparisonResult(VNRecognizedTextObservation *a, VNRecognizedTextObservation *b) {
			CGFloat ax = CGRectGetMinX(a.boundingBox);
			CGFloat bx = CGRectGetMinX(b.boundingBox);
			if (ax < bx) {
				return NSOrderedAscending;
			}

			return ax > bx ? NSOrderedDescending : NSOrderedSame;
		}];

	NSMutableArray<NSString *> *parts = [NSMutableArray array];
	for (VNRecognizedTextObservation *observation in found) {
		VNRecognizedText *best = [observation topCandidates:1].firstObject;
		if (best != nil && best.string.length > 0) {
			[parts addObject:best.string];
		}
	}

	return [parts componentsJoinedByString:@" "];
}

void msct_read_line(const uint8_t *pix, int width, int height, int stride, double timeout_seconds, msct_reading *out) {
	@autoreleasepool {
		memset(out, 0, sizeof(*out));

		if (pix == NULL || width <= 0 || height <= 0 || stride < width) {
			out->status = MSCT_READ_FAILED;
			strlcpy(out->detail, "the picture is empty", sizeof(out->detail));

			return;
		}

		// The pixels are copied: the request may outlive this call when it
		// times out, and the caller's memory is only lent for the call.
		NSData *data = [NSData dataWithBytes:pix length:(NSUInteger)stride * (NSUInteger)height];
		MSCTReading *reading = [[MSCTReading alloc] init];

		dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
			@autoreleasepool {
				CGColorSpaceRef gray = CGColorSpaceCreateWithName(kCGColorSpaceGenericGrayGamma2_2);
				CGDataProviderRef provider = CGDataProviderCreateWithCFData((__bridge CFDataRef)data);
				CGImageRef image = CGImageCreate((size_t)width, (size_t)height, 8, 8, (size_t)stride, gray,
								 (CGBitmapInfo)kCGImageAlphaNone, provider, NULL, false,
								 kCGRenderingIntentDefault);

				if (image != NULL) {
					NSError *error = nil;
					reading.text = recognize(image, &error);
					reading.error = error;
					CGImageRelease(image);
				}

				CGDataProviderRelease(provider);
				CGColorSpaceRelease(gray);
				dispatch_semaphore_signal(reading.done);
			}
		});

		if (dispatch_semaphore_wait(reading.done, dispatch_time(DISPATCH_TIME_NOW, (int64_t)(timeout_seconds * NSEC_PER_SEC))) != 0) {
			out->status = MSCT_READ_TIMEOUT;
			return;
		}

		if (reading.text == nil) {
			out->status = MSCT_READ_FAILED;
			if (reading.error != nil) {
				out->code = reading.error.code;
				strlcpy(out->detail, reading.error.localizedDescription.UTF8String, sizeof(out->detail));
			} else {
				strlcpy(out->detail, "could not make a picture for Vision", sizeof(out->detail));
			}

			return;
		}

		out->text = strdup(reading.text.UTF8String);
	}
}
