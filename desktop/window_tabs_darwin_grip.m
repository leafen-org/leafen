//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>

// A tab of a window behind others drags at once.
//
// WebKit takes a first press in a window that isn't in front only on a
// selection, and the row's web view lies under the window's clear title bar:
// a press on a tab of a window behind went to the title bar and dragged the
// whole window, the tabs staying as they were. The row says where its tabs
// are (Tabs.Grip, in its page's pixels from its top left), and its web view
// takes a first press there at once: the tab drags, or shows if only pressed,
// as in a window in front. Elsewhere a first press does as before: the row's
// buttons only bring the window forward, and its empty places move it.

extern NSView *leafenTabView(void *native, const char *name);

static const char leafenGripKey = 0;
static BOOL (*leafenFirstMouseBefore)(id, SEL, NSEvent *);

static BOOL leafenFirstMouseOnTabs(WKWebView *view, SEL command, NSEvent *event) {
	NSValue *grip = objc_getAssociatedObject(view, &leafenGripKey);
	if (grip && event) {
		CGFloat zoom = view.pageZoom > 0 ? view.pageZoom : 1;
		NSPoint at = [view convertPoint:event.locationInWindow fromView:nil];
		NSPoint css = NSMakePoint(at.x / zoom, (view.isFlipped ? at.y : NSHeight(view.bounds) - at.y) / zoom);
		if (NSPointInRect(css, grip.rectValue)) return YES;
	}
	return leafenFirstMouseBefore(view, command, event);
}

// leafenSetTabGrip keeps where the row's tabs are on its web view; on the
// main thread. An empty place takes none.
void leafenSetTabGrip(void *native, double left, double top, double right, double bottom) {
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		Class webView = [WKWebView class];
		SEL first = @selector(acceptsFirstMouse:);
		Method own = class_getInstanceMethod(webView, first);
		if (!own) return;
		IMP before = method_getImplementation(own);
		// WebKit's own where the web view has one, else the one it inherits, left to every other kind of view.
		if (!class_addMethod(webView, first, (IMP)leafenFirstMouseOnTabs, method_getTypeEncoding(own))) {
			before = method_setImplementation(own, (IMP)leafenFirstMouseOnTabs);
		}
		leafenFirstMouseBefore = (BOOL (*)(id, SEL, NSEvent *))before;
	});
	NSView *row = leafenTabView(native, "row");
	if (!row || !leafenFirstMouseBefore) return;
	NSValue *grip = right > left && bottom > top ? [NSValue valueWithRect:NSMakeRect(left, top, right - left, bottom - top)] : nil;
	objc_setAssociatedObject(row, &leafenGripKey, grip, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
}
