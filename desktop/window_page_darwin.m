//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>

// The pages of the app's window: the mark its own carry.

extern WKWebView *leafenWindowPageOf(NSWindow *window);

// ---- The mark of the app's window ----

// Each page the window loads carries data-leafen-app-window on its root
// element from its start: what the start screen opens is a tab
// (shared-web/src/appWindow.ts).
static NSString *const leafenMarkScript = @"document.documentElement.setAttribute('data-leafen-app-window', '');";

static const char leafenPagesMarkedKey = 0;

// leafenMarkWindowPages gives the window's web view the mark, once, from its
// next page on.
void leafenMarkWindowPages(void *native) {
	NSWindow *window = (__bridge NSWindow *)native;
	if (objc_getAssociatedObject(window, &leafenPagesMarkedKey)) return;
	WKWebView *page = leafenWindowPageOf(window);
	if (!page) return;
	objc_setAssociatedObject(window, &leafenPagesMarkedKey, @YES, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
	WKUserScript *mark = [[WKUserScript alloc] initWithSource:leafenMarkScript injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:YES];
	[page.configuration.userContentController addUserScript:mark];
}
