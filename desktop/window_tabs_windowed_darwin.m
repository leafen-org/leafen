//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <objc/runtime.h>
#include <stdbool.h>

// A frame's place outside full screen (window_tabs_windowed_darwin.go): in
// full screen its frame is the screen's, and AppKit tells none other, so it
// is kept as the frame is about to enter, before AppKit moves it — where
// Chromium keeps its window's bounds before full screen too.

static char leafenWindowedKey;

@interface LeafenWindowed : NSObject
@property(nonatomic) NSRect frame;
@property(nonatomic) BOOL kept;
@end

@implementation LeafenWindowed
- (void)entering:(NSNotification *)note {
	NSWindow *window = note.object;
	if (![window isKindOfClass:[NSWindow class]]) return;
	self.frame = window.frame;
	self.kept = !NSIsEmptyRect(self.frame);
}
@end

static void leafenWindowedOnMain(void (^block)(void)) {
	if ([NSThread isMainThread]) block();
	else dispatch_sync(dispatch_get_main_queue(), block);
}

// leafenTabsWatchWindowed starts keeping a frame's place as it enters full
// screen, once.
void leafenTabsWatchWindowed(void *native) {
	leafenWindowedOnMain(^{
		NSWindow *window = (__bridge NSWindow *)native;
		if (objc_getAssociatedObject(window, &leafenWindowedKey)) return;
		LeafenWindowed *windowed = [LeafenWindowed new];
		objc_setAssociatedObject(window, &leafenWindowedKey, windowed, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
		NSNotificationCenter *center = [NSNotificationCenter defaultCenter];
		[center addObserver:windowed selector:@selector(entering:) name:NSWindowWillEnterFullScreenNotification object:window];
		__block id closing = [center addObserverForName:NSWindowWillCloseNotification object:window queue:nil
			usingBlock:^(NSNotification *note) {
				[[NSNotificationCenter defaultCenter] removeObserver:windowed];
				[[NSNotificationCenter defaultCenter] removeObserver:closing];
				closing = nil;
			}];
	});
}

// leafenTabsWindowedFrame is where a frame in full screen was as it entered.
bool leafenTabsWindowedFrame(void *native, double *x, double *y, double *width, double *height) {
	__block NSRect rect = NSZeroRect;
	__block BOOL kept = NO;
	leafenWindowedOnMain(^{
		NSWindow *window = (__bridge NSWindow *)native;
		LeafenWindowed *windowed = objc_getAssociatedObject(window, &leafenWindowedKey);
		if (windowed.kept && (window.styleMask & NSWindowStyleMaskFullScreen)) {
			rect = windowed.frame;
			kept = YES;
		}
	});
	if (!kept) return false;
	*x = NSMinX(rect);
	*y = NSMinY(rect);
	*width = NSWidth(rect);
	*height = NSHeight(rect);
	return true;
}
