//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#include <libproc.h>
#include <stdbool.h>
#include <stdlib.h>
#include <string.h>
#include <sys/resource.h>

// The web views of the window's tabs on a Mac (window_tabs.go): the row's
// across the window's top, in its title bar's place with the three lights
// over it, and each awake tab's under it, over the window's own page. Each is
// kept here, not by the window's content alone: WebKit takes a web view out
// of there for an element's full screen and leaves keeping it to its owner
// (new_window_darwin.m).

extern bool leafenTabGoes(char *tab, char *address, bool link, bool newTab, bool redirected, bool script);
extern bool leafenTabAsksWindow(char *tab, char *address, bool pressed);
extern void leafenTabHeard(char *tab, char *text);
extern void leafenTabWent(char *tab, char *address);
extern void leafenTabLoaded(char *tab, char *address);
extern void leafenTabDied(char *tab);
extern void leafenTabFailed(char *tab);
extern void leafenTabOnlySaved(char *tab);
extern void leafenTakeDownload(WKDownload *download);
extern void leafenTabsRoomChanged(void);
extern void leafenMemoryShort(bool now);
extern void leafenStoreRemoved(char *name, bool removed);
extern WKWebView *leafenFindWebView(NSView *view);
extern void leafenAnswerDownloads(Class delegate);
extern void leafenPageKeptGoing(WKWebView *page);

static NSString *const leafenRowName = @"row";

// WebKit's private calls used here: a page's process, and text being composed.
@interface WKWebView (LeafenTabs)
- (pid_t)_webProcessIdentifier;
- (BOOL)hasMarkedText;
- (void)unmarkText;
@end

static char *leafenTabText(NSString *text) { return (char *)(text ?: @"").UTF8String; }

@interface LeafenTab : NSObject <WKNavigationDelegate, WKScriptMessageHandler>
@property(nonatomic, copy) NSString *name;
@property(nonatomic, strong) WKWebView *view;
// The scripts every page of the tab starts with; the one its first page alone
// runs is beside them till that page is there.
@property(nonatomic, copy) NSArray<WKUserScript *> *scripts;
@property(nonatomic) BOOL began;
@end

// leafenDrawGround has a page stand on WebKit's own ground, or on the window's: till it has drawn, the window's shows
// through rather than a white flash; once it has, a page that draws none of its own, as a sign-in's elsewhere, is read on
// the canvas as in a browser, white or, where its colors are dark ones, dark.
static void leafenDrawGround(WKWebView *view, BOOL draws) { [view setValue:@(draws) forKey:@"drawsBackground"]; }

// Where the window's web views are, said to WebKit again (window_tabs_darwin_place.m).
void leafenSayPlaces(NSWindow *window);

@implementation LeafenTab
- (void)webView:(WKWebView *)webView decidePolicyForNavigationAction:(WKNavigationAction *)action
		decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler {
	// A link with download saves its file (page_downloads_darwin.m), wherever the page is.
	if (action.shouldPerformDownload) {
		decisionHandler(WKNavigationActionPolicyDownload);
		return;
	}
	if (!action.targetFrame.isMainFrame) {
		decisionHandler(WKNavigationActionPolicyAllow);
		return;
	}
	BOOL link = action.navigationType == WKNavigationTypeLinkActivated;
	// The middle button is WebKit's 4.
	BOOL newTab = (action.modifierFlags & NSEventModifierFlagCommand) != 0 || action.buttonNumber == 4;
	BOOL redirected = NO;
	if ([action respondsToSelector:NSSelectorFromString(@"_isRedirect")]) redirected = [[action valueForKey:@"_isRedirect"] boolValue];
	bool script = action.navigationType == WKNavigationTypeOther;
	bool goes = leafenTabGoes(leafenTabText(self.name), leafenTabText(action.request.URL.absoluteString), link, newTab, redirected, script);
	decisionHandler(goes ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}

- (void)webView:(WKWebView *)webView didCommitNavigation:(WKNavigation *)navigation {
	leafenDrawGround(webView, NO);
	if (self.began) return;
	self.began = YES;
	WKUserContentController *pages = webView.configuration.userContentController;
	[pages removeAllUserScripts];
	for (WKUserScript *script in self.scripts) [pages addUserScript:script];
}

- (void)webView:(WKWebView *)webView didFinishNavigation:(WKNavigation *)navigation {
	leafenDrawGround(webView, YES);
	leafenSayPlaces(webView.window);
	leafenTabLoaded(leafenTabText(self.name), leafenTabText(webView.URL.absoluteString));
}

// A file the tab was opened for saves as any other (page_downloads_darwin.m), and leaves the tab with nothing to show.
- (void)webView:(WKWebView *)webView navigationAction:(WKNavigationAction *)action didBecomeDownload:(WKDownload *)download {
	leafenTakeDownload(download);
	if (!self.began) leafenTabOnlySaved(leafenTabText(self.name));
}

- (void)webView:(WKWebView *)webView navigationResponse:(WKNavigationResponse *)response didBecomeDownload:(WKDownload *)download {
	leafenTakeDownload(download);
	if (!self.began) leafenTabOnlySaved(leafenTabText(self.name));
}

// A page that couldn't be reached: one the tab has already stays. One the app
// stopped, or that became a download, is no failure.
- (void)webView:(WKWebView *)webView didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error {
	if (self.began || error.code == NSURLErrorCancelled || [error.domain isEqualToString:@"WebKitErrorDomain"]) return;
	leafenTabFailed(leafenTabText(self.name));
}

- (void)webViewWebContentProcessDidTerminate:(WKWebView *)webView {
	leafenTabDied(leafenTabText(self.name));
}

- (void)observeValueForKeyPath:(NSString *)keyPath ofObject:(id)object change:(NSDictionary *)change context:(void *)context {
	NSString *address = self.view.URL.absoluteString;
	if (address.length) leafenTabWent(leafenTabText(self.name), leafenTabText(address));
}

- (void)userContentController:(WKUserContentController *)controller didReceiveScriptMessage:(WKScriptMessage *)message {
	// A window the page filled itself shares its scripts: what that one says isn't the tab's.
	if (message.webView != self.view || !message.frameInfo.isMainFrame || ![message.body isKindOfClass:[NSString class]]) return;
	leafenTabHeard(leafenTabText(self.name), leafenTabText(message.body));
}
@end

// A window's tabs' web views, by their ids, the row's among them.
@interface LeafenTabs : NSObject
@property(nonatomic, weak) NSWindow *window;
@property(nonatomic, strong) NSMutableDictionary<NSString *, LeafenTab *> *tabs;
@property(nonatomic, copy) NSString *shown;
@property(nonatomic) CGFloat row;
@property(nonatomic) CGFloat tab;
@property(nonatomic) CGFloat room;
@end

@implementation LeafenTabs
@end

static const char leafenTabsKey = 0;

static LeafenTabs *leafenTabsOf(NSWindow *window) { return window ? objc_getAssociatedObject(window, &leafenTabsKey) : nil; }

static LeafenTab *leafenTabNamed(void *native, const char *name) {
	return leafenTabsOf((__bridge NSWindow *)native).tabs[[NSString stringWithUTF8String:name ?: ""]];
}

// leafenWindowPageOf is the window's own page's web view.
WKWebView *leafenWindowPageOf(NSWindow *window) {
	if ([window respondsToSelector:NSSelectorFromString(@"webView")]) {
		id view = [window valueForKey:@"webView"];
		if ([view isKindOfClass:[WKWebView class]]) return view;
	}
	return leafenFindWebView(window.contentView);
}

// leafenShownPageOf is the web view the person sees in a window: the shown
// tab's, else the window's own page's. What the app does for "the window's
// page" — its zoom, its edits, its printing — is for this one.
WKWebView *leafenShownPageOf(NSWindow *window) {
	LeafenTabs *tabs = leafenTabsOf(window);
	return tabs.tabs[tabs.shown ?: @""].view ?: leafenWindowPageOf(window);
}

// leafenPagesOf are all of a window's web views.
NSArray<WKWebView *> *leafenPagesOf(NSWindow *window) {
	NSMutableArray<WKWebView *> *pages = [NSMutableArray array];
	WKWebView *own = leafenWindowPageOf(window);
	if (own) [pages addObject:own];
	for (LeafenTab *tab in leafenTabsOf(window).tabs.allValues) [pages addObject:tab.view];
	return pages;
}

// leafenTabAsksWindowOf answers a page asking for a window of its own where
// it is a tab's: 1 taken, 0 a window the page fills itself, -1 no tab's page.
int leafenTabAsksWindowOf(WKWebView *page, NSURL *url, bool pressed) {
	for (LeafenTab *tab in leafenTabsOf(page.window).tabs.allValues) {
		if (tab.view == page) return leafenTabAsksWindow(leafenTabText(tab.name), leafenTabText(url.absoluteString), pressed) ? 1 : 0;
	}
	return -1;
}

// ---- The window ----

// leafenTabsButtonsAtEnd says whether the lights are at the row's other end,
// as macOS has them in a language written from the right.
bool leafenTabsButtonsAtEnd(void *native) {
	NSWindow *window = (__bridge NSWindow *)native;
	return NSMinX([window standardWindowButton:NSWindowCloseButton].frame) > NSWidth(window.frame) / 2;
}

double leafenTabsRoomOf(void *native) { return leafenTabsOf((__bridge NSWindow *)native).room; }

// leafenPlaceLights puts the window's three lights on one line with the tabs,
// which stand at the row's foot, as far along it as macOS has them, and keeps
// the room they take.
static void leafenPlaceLights(LeafenTabs *tabs) {
	NSWindow *window = tabs.window;
	if (!window) return;
	if (window.styleMask & NSWindowStyleMaskFullScreen) {
		tabs.room = 0;
		return;
	}
	NSView *holder = [window standardWindowButton:NSWindowCloseButton].superview.superview;
	if (!holder) return;
	NSRect place = holder.frame;
	place.size.height = tabs.row;
	place.origin.y = NSHeight(window.frame) - tabs.row;
	if (!NSEqualRects(place, holder.frame)) holder.frame = place;
	CGFloat most = 0, least = NSWidth(window.frame);
	for (NSNumber *kind in @[ @(NSWindowCloseButton), @(NSWindowMiniaturizeButton), @(NSWindowZoomButton) ]) {
		NSButton *light = [window standardWindowButton:(NSWindowButton)kind.integerValue];
		if (!light) continue;
		NSPoint at = NSMakePoint(NSMinX(light.frame), round((tabs.tab - NSHeight(light.frame)) / 2));
		if (!NSEqualPoints(at, light.frame.origin)) [light setFrameOrigin:at];
		most = MAX(most, NSMaxX(light.frame));
		least = MIN(least, NSMinX(light.frame));
	}
	// As much is left past them as before them.
	CGFloat width = NSWidth(window.frame);
	tabs.room = leafenTabsButtonsAtEnd((__bridge void *)window) ? 2 * width - least - most : most + least;
}

// leafenDressTabWindow gives the window's whole height to its content, its
// title bar clear over it with the lights alone, and the window's own page
// its place under the row; on the main thread. Says whether it did: once.
bool leafenDressTabWindow(void *native, double row, double tab) {
	NSWindow *window = (__bridge NSWindow *)native;
	WKWebView *page = leafenWindowPageOf(window);
	if (!page || leafenTabsOf(window)) return false;
	LeafenTabs *tabs = [LeafenTabs new];
	tabs.window = window;
	tabs.tabs = [NSMutableDictionary dictionary];
	tabs.row = row;
	tabs.tab = tab;
	objc_setAssociatedObject(window, &leafenTabsKey, tabs, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
	NSRect frame = window.frame;
	window.titlebarAppearsTransparent = YES;
	window.titleVisibility = NSWindowTitleHidden;
	window.styleMask |= NSWindowStyleMaskFullSizeContentView;
	[window setFrame:frame display:NO];
	NSRect under = page.superview.bounds;
	under.size.height -= row;
	page.frame = under;
	page.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	leafenSayPlaces(window);
	leafenPlaceLights(tabs);
	__weak LeafenTabs *weakTabs = tabs;
	NSNotificationCenter *center = NSNotificationCenter.defaultCenter;
	// AppKit puts the lights back in its own place as it lays the title bar out again.
	for (NSNotificationName name in @[ NSWindowDidResizeNotification, NSWindowDidEndLiveResizeNotification, NSWindowDidBecomeKeyNotification,
			NSWindowDidResignKeyNotification, NSWindowDidChangeBackingPropertiesNotification ]) {
		[center addObserverForName:name object:window queue:nil usingBlock:^(NSNotification *note) { leafenPlaceLights(weakTabs); }];
	}
	[center addObserverForName:NSWindowDidChangeOcclusionStateNotification object:window queue:nil usingBlock:^(NSNotification *note) {
		NSWindow *seen = note.object;
		if (seen.occlusionState & NSWindowOcclusionStateVisible) leafenSayPlaces(seen);
	}];
	for (NSNotificationName name in @[ NSWindowDidEnterFullScreenNotification, NSWindowDidExitFullScreenNotification ]) {
		[center addObserverForName:name object:window queue:nil usingBlock:^(NSNotification *note) {
			leafenPlaceLights(weakTabs);
			leafenTabsRoomChanged();
		}];
	}
	return true;
}

// ---- The web views ----

static WKUserScript *leafenStartScript(const char *source, WKContentWorld *world) {
	return [[WKUserScript alloc] initWithSource:[NSString stringWithUTF8String:source]
		injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:YES inContentWorld:world];
}

// leafenStoresApart says whether web views' stores can be kept apart by name.
bool leafenStoresApart(void) {
	if (@available(macOS 14.0, *)) return true;
	return false;
}

// leafenRemoveStore removes a store by its name and tells Go whether it went;
// on the main thread.
void leafenRemoveStore(const char *name) {
	NSString *store = [NSString stringWithUTF8String:name];
	NSUUID *named = [[NSUUID alloc] initWithUUIDString:store];
	if (@available(macOS 14.0, *)) {
		if (named) {
			[WKWebsiteDataStore removeDataStoreForIdentifier:named completionHandler:^(NSError *error) {
				leafenStoreRemoved((char *)store.UTF8String, error == nil);
			}];
			return;
		}
	}
	leafenStoreRemoved((char *)store.UTF8String, true);
}

// leafenMakeTab makes a tab's web view, or the row's, hidden till it is
// shown; on the main thread. Its settings are the window's own page's, and so
// is its store, or the one `store` names. A page of the app's own also has the app's scheme and its way to
// the app; a server's has neither, so nothing of the app answers it there.
// `own` is the runtime of the app's own pages, NULL for a server's page;
// `watch` runs in every page in a world of the app's own (tabWatchScript),
// NULL for the row; `first` in the first page alone, before any of its own.
// An `empty` one asks its address for nothing: its page is an empty one, as if
// it had come from there.
bool leafenMakeTab(void *native, const char *name, const char *address, const char *own, const char *watch, const char *first, const char *store, bool empty) {
	NSWindow *window = (__bridge NSWindow *)native;
	LeafenTabs *tabs = leafenTabsOf(window);
	WKWebView *page = leafenWindowPageOf(window);
	NSString *named = [NSString stringWithUTF8String:name];
	NSURL *url = [NSURL URLWithString:[NSString stringWithUTF8String:address]];
	if (!tabs || !page || !url || tabs.tabs[named]) return false;
	BOOL isRow = [named isEqualToString:leafenRowName];
	WKWebViewConfiguration *as = page.configuration;
	WKWebViewConfiguration *configuration = [WKWebViewConfiguration new];
	configuration.websiteDataStore = as.websiteDataStore;
	if (store && *store) {
		NSUUID *apart = [[NSUUID alloc] initWithUUIDString:[NSString stringWithUTF8String:store]];
		if (!apart) return false;
		if (@available(macOS 14.0, *)) configuration.websiteDataStore = [WKWebsiteDataStore dataStoreForIdentifier:apart];
		else return false;
	}
	configuration.preferences = [as.preferences copy];
	configuration.applicationNameForUserAgent = as.applicationNameForUserAgent;
	configuration.mediaTypesRequiringUserActionForPlayback = as.mediaTypesRequiringUserActionForPlayback;
	configuration.allowsAirPlayForMediaPlayback = as.allowsAirPlayForMediaPlayback;

	LeafenTab *tab = [LeafenTab new];
	tab.name = named;
	WKUserContentController *pages = [WKUserContentController new];
	configuration.userContentController = pages;
	NSMutableArray<WKUserScript *> *scripts = [NSMutableArray array];
	if (own) {
		id<WKURLSchemeHandler> scheme = [as urlSchemeHandlerForURLScheme:@"wails"];
		id delegate = window.delegate;
		if (!scheme || ![delegate respondsToSelector:@selector(userContentController:didReceiveScriptMessage:)]) return false;
		[configuration setURLSchemeHandler:scheme forURLScheme:@"wails"];
		[pages addScriptMessageHandler:delegate name:@"external"];
		[scripts addObject:leafenStartScript(own, WKContentWorld.pageWorld)];
	}
	if (watch) {
		WKContentWorld *apart = [WKContentWorld worldWithName:@"leafen-tabs"];
		[pages addScriptMessageHandler:tab contentWorld:apart name:@"leafenTab"];
		[scripts addObject:leafenStartScript(watch, apart)];
	}
	tab.scripts = scripts;
	if (first && *first) [pages addUserScript:leafenStartScript(first, WKContentWorld.pageWorld)];
	for (WKUserScript *script in scripts) [pages addUserScript:script];

	NSView *content = page.superview;
	NSRect place = content.bounds;
	if (isRow) {
		place.origin.y = NSHeight(place) - tabs.row;
		place.size.height = tabs.row;
	} else {
		place.size.height -= tabs.row;
	}
	WKWebView *view = [[WKWebView alloc] initWithFrame:place configuration:configuration];
	view.autoresizingMask = NSViewWidthSizable | (isRow ? NSViewMinYMargin : NSViewHeightSizable);
	leafenDrawGround(view, NO);
	tab.view = view;
	// What a page asks of its window — a file to open, the microphone, its
	// menu, its printing, a window of its own — the window's delegate answers,
	// as for the window's own page.
	view.UIDelegate = (id<WKUIDelegate>)window.delegate;
	view.navigationDelegate = tab;
	[view addObserver:tab forKeyPath:@"URL" options:0 context:NULL];
	view.hidden = !isRow;
	LeafenTab *row = tabs.tabs[leafenRowName];
	tabs.tabs[named] = tab;
	[content addSubview:view positioned:(row ? NSWindowBelow : NSWindowAbove) relativeTo:row.view];
	if (empty) [view loadHTMLString:@"<!doctype html><title></title>" baseURL:url];
	else [view loadRequest:[NSURLRequest requestWithURL:url]];
	return true;
}

// leafenShowTab shows a tab's web view with the keys, the others hidden; ""
// shows the window's own page, and one not made yet the window's ground alone;
// on the main thread.
void leafenShowTab(void *native, const char *name) {
	NSWindow *window = (__bridge NSWindow *)native;
	LeafenTabs *tabs = leafenTabsOf(window);
	if (!tabs) return;
	tabs.shown = [NSString stringWithUTF8String:name ?: ""];
	WKWebView *page = leafenWindowPageOf(window);
	WKWebView *shown = tabs.shown.length ? tabs.tabs[tabs.shown].view : page;
	// The one coming is seen before the one going isn't: no ground flashes between.
	shown.hidden = NO;
	if (page != shown) page.hidden = YES;
	for (LeafenTab *tab in tabs.tabs.allValues) {
		if (tab.view != shown && ![tab.name isEqualToString:leafenRowName]) tab.view.hidden = YES;
	}
	if (shown && window.firstResponder != shown) [window makeFirstResponder:shown];
}

void leafenRemoveTab(void *native, const char *name) {
	LeafenTabs *tabs = leafenTabsOf((__bridge NSWindow *)native);
	LeafenTab *tab = leafenTabNamed(native, name);
	if (!tab) return;
	[tabs.tabs removeObjectForKey:tab.name];
	if ([tabs.shown isEqualToString:tab.name]) tabs.shown = @"";
	WKWebView *view = tab.view;
	[view removeObserver:tab forKeyPath:@"URL"];
	view.navigationDelegate = nil;
	view.UIDelegate = nil;
	WKUserContentController *pages = view.configuration.userContentController;
	[pages removeAllUserScripts];
	[pages removeAllScriptMessageHandlers];
	[view stopLoading];
	[view removeFromSuperview];
	tab.view = nil;
}

void leafenTabGo(void *native, const char *name, const char *address) {
	NSURL *url = [NSURL URLWithString:[NSString stringWithUTF8String:address]];
	if (url) [leafenTabNamed(native, name).view loadRequest:[NSURLRequest requestWithURL:url]];
}

void leafenTabRun(void *native, const char *name, const char *script) {
	[leafenTabNamed(native, name).view evaluateJavaScript:[NSString stringWithUTF8String:script] completionHandler:nil];
}

// leafenTabLeaves has a tab's page, out of sight, keep a shown one's pace while it goes.
void leafenTabLeaves(void *native, const char *name) {
	WKWebView *view = leafenTabNamed(native, name).view;
	if (view) leafenPageKeptGoing(view);
}

// leafenEndComposing ends text being composed in a tab, or in the page shown for "", as it stands.
void leafenEndComposing(void *native, const char *name) {
	WKWebView *page = *name ? leafenTabNamed(native, name).view : leafenShownPageOf((__bridge NSWindow *)native);
	if (![page respondsToSelector:@selector(hasMarkedText)] || ![page hasMarkedText]) return;
	[page unmarkText];
	[page.inputContext discardMarkedText];
}

// leafenTabView is a tab's web view, the row's too, for what is drawn over it (window_tabs_darwin_over.m).
NSView *leafenTabView(void *native, const char *name) { return leafenTabNamed(native, name).view; }

// ---- Memory ----

// leafenTabProcesses are the tabs' pages' processes, as "id\npid\n…"; on the
// main thread, for the caller to free.
char *leafenTabProcesses(void *native) {
	NSMutableString *said = [NSMutableString string];
	for (LeafenTab *tab in leafenTabsOf((__bridge NSWindow *)native).tabs.allValues) {
		if ([tab.name isEqualToString:leafenRowName] || ![tab.view respondsToSelector:@selector(_webProcessIdentifier)]) continue;
		[said appendFormat:@"%@\n%d\n", tab.name, [tab.view _webProcessIdentifier]];
	}
	return strdup(said.UTF8String);
}

// leafenProcessMemory is what a process of the app's uses, as Activity
// Monitor counts it; 0 where it isn't known.
unsigned long long leafenProcessMemory(int process) {
	struct rusage_info_v4 used;
	if (process <= 0 || proc_pid_rusage(process, RUSAGE_INFO_V4, (rusage_info_t *)&used) != 0) return 0;
	return used.ri_phys_footprint;
}

unsigned long long leafenComputerMemory(void) { return NSProcessInfo.processInfo.physicalMemory; }

void leafenWatchMemory(void) {
	static dispatch_source_t watch;
	watch = dispatch_source_create(DISPATCH_SOURCE_TYPE_MEMORYPRESSURE, 0,
		DISPATCH_MEMORYPRESSURE_NORMAL | DISPATCH_MEMORYPRESSURE_WARN | DISPATCH_MEMORYPRESSURE_CRITICAL,
		dispatch_get_global_queue(QOS_CLASS_UTILITY, 0));
	dispatch_source_set_event_handler(watch, ^{ leafenMemoryShort(dispatch_source_get_data(watch) != DISPATCH_MEMORYPRESSURE_NORMAL); });
	dispatch_resume(watch);
}

// leafenPrepareTabs gives the tabs' delegate the answers kept in a file of
// their own; once, before the app's first window.
void leafenPrepareTabs(void) { leafenAnswerDownloads([LeafenTab class]); }
