//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>

extern NSArray<WKWebView *> *leafenPagesOf(NSWindow *window);

// leafenSayPlace has WebKit tell a web view's page again where the view is on the screen, which accessibility gives the
// page as its own place. WebKit tells it as the view or its window moves, but not to a page whose process isn't there
// yet, nor as the window is put in its place before it is seen: the row, or the window's own page, could keep none —
// the screen's corner — till the window next moved or changed its size, and VoiceOver drew its cursor there. So the
// window's pages say it again as the window is laid out for its tabs and comes in sight, and as any of them has loaded.
static void leafenSayPlace(WKWebView *view) {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
	[view renewGState];
#pragma clang diagnostic pop
}

// leafenSayPlaces has each of a window's web views say where it is, now and again a moment after: a page that has just
// loaded often takes no place yet, and a moment after it does.
void leafenSayPlaces(NSWindow *window) {
	for (WKWebView *view in leafenPagesOf(window)) leafenSayPlace(view);
	__weak NSWindow *later = window;
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(0.5 * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
		for (WKWebView *view in leafenPagesOf(later)) leafenSayPlace(view);
	});
}

void leafenWindowSaysPlaces(void *native) { leafenSayPlaces((__bridge NSWindow *)native); }
