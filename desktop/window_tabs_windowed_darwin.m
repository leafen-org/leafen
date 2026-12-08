//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <objc/message.h>
#import <objc/runtime.h>
#include <stdbool.h>

// A frame's place outside full screen and outside its zoom
// (window_tabs_windowed_darwin.go). In full screen its frame is the
// screen's, and AppKit tells none other, so it is kept as the frame is
// about to enter, before AppKit moves it — where Chromium keeps its
// window's bounds before full screen too. Zoomed, its frame is the screen's
// room, and AppKit keeps the frame it had before to itself, so a frame's
// own is kept as it moves or is sized unzoomed — the last frame it had,
// as Electron keeps a window's normal bounds apart from its being maximized.

static char leafenWindowedKey;

@interface LeafenWindowed : NSObject
@property(nonatomic) NSRect frame;
@property(nonatomic) BOOL kept;
@property(nonatomic) BOOL zoomedEntering;
@property(nonatomic) NSRect normal;
@property(nonatomic) BOOL hasNormal;
@end

@implementation LeafenWindowed
- (void)entering:(NSNotification *)note {
	NSWindow *window = note.object;
	if (![window isKindOfClass:[NSWindow class]]) return;
	self.frame = window.frame;
	self.kept = !NSIsEmptyRect(self.frame);
	self.zoomedEntering = window.isZoomed && self.hasNormal;
}
- (void)changed:(NSNotification *)note {
	NSWindow *window = note.object;
	if ([window isKindOfClass:[NSWindow class]]) [self keepNormal:window];
}
// keepNormal keeps a window's frame as its own while it is neither zoomed
// nor in full screen. Wails' window says it is zoomed all through its zoom's
// animation in and not on its way out, whose last frame is the one kept.
- (void)keepNormal:(NSWindow *)window {
	if ((window.styleMask & NSWindowStyleMaskFullScreen) || window.isZoomed || NSIsEmptyRect(window.frame)) return;
	self.normal = window.frame;
	self.hasNormal = YES;
}
@end

static void leafenWindowedOnMain(void (^block)(void)) {
	if ([NSThread isMainThread]) block();
	else dispatch_sync(dispatch_get_main_queue(), block);
}

static LeafenWindowed *leafenWindowedOf(NSWindow *window) {
	return objc_getAssociatedObject(window, &leafenWindowedKey);
}

// leafenTabsWatchWindowed starts keeping a frame's place as it enters full
// screen and as it moves or is sized, once.
void leafenTabsWatchWindowed(void *native) {
	leafenWindowedOnMain(^{
		NSWindow *window = (__bridge NSWindow *)native;
		if (leafenWindowedOf(window)) return;
		LeafenWindowed *windowed = [LeafenWindowed new];
		objc_setAssociatedObject(window, &leafenWindowedKey, windowed, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
		[windowed keepNormal:window];
		NSNotificationCenter *center = [NSNotificationCenter defaultCenter];
		[center addObserver:windowed selector:@selector(entering:) name:NSWindowWillEnterFullScreenNotification object:window];
		[center addObserver:windowed selector:@selector(changed:) name:NSWindowDidResizeNotification object:window];
		[center addObserver:windowed selector:@selector(changed:) name:NSWindowDidMoveNotification object:window];
		__block id closing = [center addObserverForName:NSWindowWillCloseNotification object:window queue:nil
			usingBlock:^(NSNotification *note) {
				[[NSNotificationCenter defaultCenter] removeObserver:windowed];
				[[NSNotificationCenter defaultCenter] removeObserver:closing];
				closing = nil;
			}];
	});
}

// leafenTabsKeptFrame is where a frame is kept: its own frame, and whether
// it is zoomed — in full screen, where it was as it entered.
bool leafenTabsKeptFrame(void *native, double *x, double *y, double *width, double *height, bool *zoomed) {
	__block NSRect rect = NSZeroRect;
	__block BOOL zoom = NO;
	leafenWindowedOnMain(^{
		NSWindow *window = (__bridge NSWindow *)native;
		LeafenWindowed *windowed = leafenWindowedOf(window);
		if (window.styleMask & NSWindowStyleMaskFullScreen) {
			if (!windowed.kept) return;
			zoom = windowed.zoomedEntering;
			rect = zoom ? windowed.normal : windowed.frame;
		} else if (window.isZoomed && windowed.hasNormal) {
			zoom = YES;
			rect = windowed.normal;
		} else {
			rect = window.frame;
		}
	});
	if (NSIsEmptyRect(rect)) return false;
	*x = NSMinX(rect);
	*y = NSMinY(rect);
	*width = NSWidth(rect);
	*height = NSHeight(rect);
	*zoomed = zoom;
	return true;
}

// leafenTabsZoomPlaced zooms a frame just placed at its own frame, which it
// keeps to unzoom to: by AppKit's own zoom, as the window is hidden — Wails'
// zoom would draw its way there for the moment after it shows.
void leafenTabsZoomPlaced(void *native) {
	leafenWindowedOnMain(^{
		NSWindow *window = (__bridge NSWindow *)native;
		[leafenWindowedOf(window) keepNormal:window];
		if (window.isZoomed || !(window.styleMask & NSWindowStyleMaskResizable)) return;
		struct objc_super zoomer = {.receiver = window, .super_class = [NSWindow class]};
		((void (*)(struct objc_super *, SEL, id))objc_msgSendSuper)(&zoomer, @selector(zoom:), nil);
	});
}
