//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#include <stdbool.h>
#include <stdlib.h>
#include <string.h>

// The window's page during a visit to a service (service_visit.go): its
// address, whether it holds something unsent, its light or dark, the mark
// every page of the window carries, and a navigation that didn't go.

extern void leafenPageHeld(int asked, bool holds);
extern void leafenVisitFailed(void *window);
extern void leafenWindowTheme(void *window, bool dark);
extern WKWebView *leafenFindWebView(NSView *view);

static WKWebView *leafenVisitPageOf(NSWindow *window) {
	if ([window respondsToSelector:NSSelectorFromString(@"webView")]) {
		id view = [window valueForKey:@"webView"];
		if ([view isKindOfClass:[WKWebView class]]) return view;
	}
	return leafenFindWebView(window.contentView);
}

// leafenPageAddress is the address the window's page shows, for the caller
// to free; NULL for none.
char *leafenPageAddress(void *native) {
	NSWindow *window = (__bridge NSWindow *)native;
	__block NSString *address = nil;
	void (^read)(void) = ^{ address = leafenVisitPageOf(window).URL.absoluteString; };
	if ([NSThread isMainThread]) read();
	else dispatch_sync(dispatch_get_main_queue(), read);
	return address.length ? strdup(address.UTF8String) : NULL;
}

// What the page is asked: the field being typed in let go, as leaving it
// saves it, then whether something on the page would ask a browser closing
// it to stay — its beforeunload, which says so by preventing the default.
// In a world of the app's own, so the page's script can't answer for it.
static NSString *const leafenHoldsScript =
	@"const field = document.activeElement;"
	@"if (field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement) field.blur();"
	@"const asked = new Event('beforeunload', { cancelable: true });"
	@"window.dispatchEvent(asked);"
	@"return asked.defaultPrevented;";

// leafenAskPageHolds asks the window's page whether it holds something
// unsent, and tells the answer by the ask's number; on the main thread.
void leafenAskPageHolds(void *native, int asked) {
	WKWebView *page = leafenVisitPageOf((__bridge NSWindow *)native);
	if (!page) {
		leafenPageHeld(asked, false);
		return;
	}
	[page callAsyncJavaScript:leafenHoldsScript arguments:@{} inFrame:nil inContentWorld:WKContentWorld.defaultClientWorld
		completionHandler:^(id answer, NSError *error) {
			leafenPageHeld(asked, error == nil && [answer isKindOfClass:[NSNumber class]] && [answer boolValue]);
		}];
}

// ---- Light or dark as the page is ----

// What the page shows right under the title bar: the ground of the first
// thing drawn at its top edge with a ground of its own, else the page's;
// whether it is dark, or null where nothing says.
static NSString *const leafenGroundScript =
	@"const dark = (color) => {"
	@"  const m = /rgba?\\(([\\d.]+)[, ]+([\\d.]+)[, ]+([\\d.]+)(?:[, /]+([\\d.]+))?/.exec(color || '');"
	@"  if (!m || (m[4] !== undefined && Number(m[4]) < 0.5)) return null;"
	@"  return 0.299 * m[1] + 0.587 * m[2] + 0.114 * m[3] < 128;"
	@"};"
	@"for (let e = document.elementFromPoint(innerWidth / 2, 1); e; e = e.parentElement) {"
	@"  const said = dark(getComputedStyle(e).backgroundColor);"
	@"  if (said !== null) return said;"
	@"}"
	@"return dark(getComputedStyle(document.body || document.documentElement).backgroundColor) ?? dark(getComputedStyle(document.documentElement).backgroundColor);";

// The page's ground followed while the window shows a visit's page: read
// again as WebKit says the page's colors changed, as the page finishes
// loading and a moment after, where a screen draws itself late.
@interface LeafenPageGround : NSObject
@property(nonatomic, weak) NSWindow *window;
@property(nonatomic, weak) WKWebView *page;
@end

static NSArray<NSString *> *leafenGroundKeys(void) { return @[ @"themeColor", @"underPageBackgroundColor", @"loading" ]; }

@implementation LeafenPageGround
- (void)follow {
	WKWebView *page = self.page;
	if (!page || !self.window) return;
	__weak LeafenPageGround *weakSelf = self;
	[page callAsyncJavaScript:leafenGroundScript arguments:@{} inFrame:nil inContentWorld:WKContentWorld.defaultClientWorld
		completionHandler:^(id answer, NSError *error) {
			LeafenPageGround *ground = weakSelf;
			if (!ground.window) return;
			if (!error && [answer isKindOfClass:[NSNumber class]]) {
				leafenWindowTheme((__bridge void *)ground.window, [answer boolValue]);
				return;
			}
			NSColor *color = [(ground.page.themeColor ?: ground.page.underPageBackgroundColor) colorUsingColorSpace:NSColorSpace.sRGBColorSpace];
			if (!color || color.alphaComponent < 0.5) return;
			leafenWindowTheme((__bridge void *)ground.window,
				0.299 * color.redComponent + 0.587 * color.greenComponent + 0.114 * color.blueComponent < 0.5);
		}];
}

- (void)followSoon {
	[self follow];
	__weak LeafenPageGround *weakSelf = self;
	for (NSNumber *after in @[ @0.5, @2 ]) {
		dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(after.doubleValue * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{ [weakSelf follow]; });
	}
}

- (void)observeValueForKeyPath:(NSString *)keyPath ofObject:(id)object change:(NSDictionary *)change context:(void *)context {
	dispatch_async(dispatch_get_main_queue(), ^{
		if ([keyPath isEqualToString:@"loading"]) {
			if (!self.page.loading) [self followSoon];
		} else {
			[self follow];
		}
	});
}

- (void)stop {
	for (NSString *key in leafenGroundKeys()) [self.page removeObserver:self forKeyPath:key];
}
@end

static const char leafenPageGroundKey = 0;

// leafenFollowPageGround draws the title bar as the page's ground, and
// follows it, or stops; on the main thread.
void leafenFollowPageGround(void *native, bool on) {
	NSWindow *window = (__bridge NSWindow *)native;
	LeafenPageGround *ground = objc_getAssociatedObject(window, &leafenPageGroundKey);
	if (!on) {
		if (ground) {
			[ground stop];
			objc_setAssociatedObject(window, &leafenPageGroundKey, nil, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
		}
		return;
	}
	if (!ground) {
		WKWebView *page = leafenVisitPageOf(window);
		if (!page) return;
		ground = [LeafenPageGround new];
		ground.window = window;
		ground.page = page;
		for (NSString *key in leafenGroundKeys()) [page addObserver:ground forKeyPath:key options:0 context:NULL];
		objc_setAssociatedObject(window, &leafenPageGroundKey, ground, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
	}
	[ground followSoon];
}

// ---- The mark of the app's window ----

// Each page the window loads carries data-leafen-app-window on its root
// element from its start: the screens of a service the window goes to read
// it to leave out what the window's title bar holds — the way back to the
// services, the service's name (shared-web/src/appWindow.ts).
static NSString *const leafenMarkScript = @"document.documentElement.setAttribute('data-leafen-app-window', '');";

static const char leafenPagesMarkedKey = 0;

// leafenMarkWindowPages gives the window's web view the mark, once, from its
// next page on.
void leafenMarkWindowPages(void *native) {
	NSWindow *window = (__bridge NSWindow *)native;
	if (objc_getAssociatedObject(window, &leafenPagesMarkedKey)) return;
	WKWebView *page = leafenVisitPageOf(window);
	if (!page) return;
	objc_setAssociatedObject(window, &leafenPagesMarkedKey, @YES, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
	WKUserScript *mark = [[WKUserScript alloc] initWithSource:leafenMarkScript injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:YES];
	[page.configuration.userContentController addUserScript:mark];
}

// ---- An editing command for a visit's page ----

// leafenEditVisitPage sends an editing command of the menu bar's to the
// window's page, or to the window for what its page leaves to it — undo and
// redo, which WebKit keeps in the window's undo manager; on the main thread.
void leafenEditVisitPage(void *native, const char *command) {
	NSWindow *window = (__bridge NSWindow *)native;
	SEL action = NSSelectorFromString([NSString stringWithUTF8String:command]);
	WKWebView *page = leafenVisitPageOf(window);
	id target = [page respondsToSelector:action] ? page : window;
	if ([target respondsToSelector:action]) [NSApp sendAction:action to:target from:nil];
}

// ---- A navigation that didn't go ----

// The window's delegate (Wails') hearing that its page couldn't start going
// where it was sent — the server didn't answer.
static void leafenVisitDidFail(id delegate, SEL command, WKWebView *webView, WKNavigation *navigation, NSError *error) {
	if (webView.window) leafenVisitFailed((__bridge void *)webView.window);
}

// leafenHearFailedNavigations gives the web view's delegate class the
// answer, kept where it has one already; the delegate is set again after
// (new_window_darwin.m leafenRouteNewWindows), as WebKit reads which methods a
// delegate has when it is set.
void leafenHearFailedNavigations(id navigation) {
	class_addMethod(object_getClass(navigation), @selector(webView:didFailProvisionalNavigation:withError:),
		(IMP)leafenVisitDidFail, "v@:@@@");
}
