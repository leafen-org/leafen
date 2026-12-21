//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <objc/message.h>
#import <objc/runtime.h>
#include <stdbool.h>

extern NSArray<WKWebView *> *leafenPagesOf(NSWindow *window);

// WebKit slows a page no window shows (one behind other apps' windows or
// with its app hidden, a tab not shown) three ways: its timers wake at most
// once a second, its process naps (App Nap), and RunningBoard gives its
// process the background role, then near-suspends it — a hidden app's tab
// took minutes to send what a closed tab left, its timers firing a minute
// late, its process at the lowest priority (2026-12-07). RunningBoard's hold
// is read only as a page's process starts, so every web view of the app is
// made without it (leafenLetPagesBeKeptGoing) — a page no window shows still
// naps and its timers still slow, as before, until the app keeps its pages
// going (page_sending_darwin.go): then each page is taken out of the other
// two, through WebKit's own switches for them (none is public), and the app
// is kept from App Nap; let go, a page is slowed as WebKit had it. A web
// view made with RunningBoard's hold and kept going ran its timers at a
// quarter of a shown page's pace, without it at a shown page's.

static NSString *const leafenSlowingKeys[] = {
	@"HiddenPageDOMTimerThrottlingEnabled",
	@"PageVisibilityBasedProcessSuppressionEnabled",
};
static const int leafenSlowingCount = 2;
static const char leafenSlowedKey = 0;
static id leafenSendingActivity = nil;

// leafenSlowingFeature is WebKit's switch of that name, or nil where this WebKit has none.
static id leafenSlowingFeature(NSString *key) {
	static NSDictionary<NSString *, id> *features = nil;
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		NSMutableDictionary<NSString *, id> *found = [NSMutableDictionary dictionary];
		SEL list = NSSelectorFromString(@"_features");
		if ([WKPreferences respondsToSelector:list]) {
			for (id feature in ((NSArray *(*)(id, SEL))objc_msgSend)([WKPreferences class], list)) {
				id name = [feature respondsToSelector:NSSelectorFromString(@"key")] ? [feature valueForKey:@"key"] : nil;
				if ([name isKindOfClass:[NSString class]]) found[name] = feature;
			}
		}
		features = found;
	});
	return features[key];
}

// leafenSlowing reads a switch, or -1 where this WebKit has none.
static int leafenSlowing(WKPreferences *preferences, NSString *key) {
	id feature = leafenSlowingFeature(key);
	SEL read = NSSelectorFromString(@"_isEnabledForFeature:");
	if (!feature || ![preferences respondsToSelector:read]) return -1;
	return ((BOOL (*)(id, SEL, id))objc_msgSend)(preferences, read, feature) ? 1 : 0;
}

static void leafenSetSlowing(WKPreferences *preferences, NSString *key, BOOL on) {
	id feature = leafenSlowingFeature(key);
	SEL set = NSSelectorFromString(@"_setEnabled:forFeature:");
	if (feature && [preferences respondsToSelector:set]) ((void (*)(id, SEL, BOOL, id))objc_msgSend)(preferences, set, on, feature);
}

// leafenSlowPage takes a page out of WebKit's slowing, or puts back what WebKit had; on the main thread.
static void leafenSlowPage(WKWebView *page, bool slowed) {
	WKPreferences *preferences = page.configuration.preferences;
	NSArray<NSNumber *> *before = objc_getAssociatedObject(page, &leafenSlowedKey);
	if (!slowed && !before) {
		NSMutableArray<NSNumber *> *was = [NSMutableArray array];
		for (int i = 0; i < leafenSlowingCount; i++) {
			[was addObject:@(leafenSlowing(preferences, leafenSlowingKeys[i]))];
			leafenSetSlowing(preferences, leafenSlowingKeys[i], NO);
		}
		objc_setAssociatedObject(page, &leafenSlowedKey, was, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
	} else if (slowed && before) {
		for (int i = 0; i < leafenSlowingCount; i++) {
			if (before[i].intValue >= 0) leafenSetSlowing(preferences, leafenSlowingKeys[i], before[i].intValue == 1);
		}
		objc_setAssociatedObject(page, &leafenSlowedKey, nil, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
	}
}

// leafenPageSlowed does so with each of a window's pages, its tabs' too.
void leafenPageSlowed(void *native, bool slowed) {
	for (WKWebView *page in leafenPagesOf((__bridge NSWindow *)native)) leafenSlowPage(page, slowed);
}

// leafenPageKeptGoing has one page keep a shown one's pace from now on: a tab's, out of sight as it goes.
void leafenPageKeptGoing(WKWebView *page) { leafenSlowPage(page, false); }

// leafenPagesSending keeps the app from App Nap while its pages are kept going, or lets it nap again; on the main thread.
void leafenPagesSending(bool sending) {
	if (sending && leafenSendingActivity == nil) {
		leafenSendingActivity = [[NSProcessInfo processInfo] beginActivityWithOptions:NSActivityUserInitiatedAllowingIdleSystemSleep
			reason:@"Pages sending changes this device keeps"];
	} else if (!sending && leafenSendingActivity != nil) {
		[[NSProcessInfo processInfo] endActivity:leafenSendingActivity];
		leafenSendingActivity = nil;
	}
}

static id (*leafenMakeWebView)(id, SEL, NSRect, WKWebViewConfiguration *);

static id leafenMakeWebViewKeepable(id view, SEL command, NSRect frame, WKWebViewConfiguration *configuration) {
	if (@available(macOS 14.0, *)) {
		if (configuration) configuration.preferences.inactiveSchedulingPolicy = WKInactiveSchedulingPolicyNone;
	}
	return leafenMakeWebView(view, command, frame, configuration);
}

// leafenLetPagesBeKeptGoing has every web view the app makes — its windows',
// its pop-ups' — made without RunningBoard's hold on a page no window shows;
// once, before the app's first window.
void leafenLetPagesBeKeptGoing(void) {
	Method make = class_getInstanceMethod([WKWebView class], @selector(initWithFrame:configuration:));
	if (make) leafenMakeWebView = (id (*)(id, SEL, NSRect, WKWebViewConfiguration *))method_setImplementation(make, (IMP)leafenMakeWebViewKeepable);
}
