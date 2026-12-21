//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#include <stdbool.h>

// What new_window.go says an address is (newWindowKind).
enum { LeafenNewWindowRefused, LeafenNewWindowOutside, LeafenNewWindowAppPage, LeafenNewWindowPageMade };

extern int leafenNewWindowKind(char *address);
extern int leafenOpenNewWindow(char *address, int active);
extern bool leafenPageLeaves(char *address);
extern int leafenTabAsksWindowOf(WKWebView *page, NSURL *url, bool pressed);


// leafenAsk asks the app's rule what an address is and, when open is set,
// has it open an address outside the app or one of the app's pages, both in
// the browser.
static int leafenAskAs(NSURL *url, BOOL open, BOOL active) {
	char *address = (char *)(url.absoluteString ?: @"").UTF8String;
	return open ? leafenOpenNewWindow(address, active ? 1 : 0) : leafenNewWindowKind(address);
}

static int leafenAsk(NSURL *url, BOOL open) { return leafenAskAs(url, open, NO); }

static WKWebView *leafenNewWindow(WKWebView *opener, WKWebViewConfiguration *configuration,
		WKNavigationAction *action, WKWindowFeatures *features);

// A window the page fills itself: a plain window of the app, as a browser's
// pop-up, with the page's title. It may go to the server of the page that
// opened it — a tab's, signed in there as the tab is: the office's presenter
// view beside its show, which stays full screen —, and whatever else it then
// goes to outside what the page made goes by the rule, the window closing if
// it showed nothing yet.
@interface LeafenPopup : NSObject <WKUIDelegate, WKNavigationDelegate, NSWindowDelegate>
@property(nonatomic, strong) NSWindow *window;
@property(nonatomic, strong) WKWebView *webView;
@property(nonatomic, strong) NSURL *server;
@property(nonatomic) BOOL committed;
@end

// leafenSameServer says whether an address is on a web server's, by scheme, host and port.
static BOOL leafenSameServer(NSURL *server, NSURL *url) {
	NSString *scheme = server.scheme.lowercaseString;
	if (!server || !url || !([scheme isEqualToString:@"http"] || [scheme isEqualToString:@"https"])) return NO;
	return [scheme isEqualToString:url.scheme.lowercaseString] && [server.host.lowercaseString isEqualToString:url.host.lowercaseString] &&
		((server.port == nil && url.port == nil) || [server.port isEqual:url.port]);
}

static NSMutableSet<LeafenPopup *> *leafenPopups;

@implementation LeafenPopup
- (WKWebView *)webView:(WKWebView *)webView createWebViewWithConfiguration:(WKWebViewConfiguration *)configuration
		forNavigationAction:(WKNavigationAction *)action windowFeatures:(WKWindowFeatures *)features {
	return leafenNewWindow(webView, configuration, action, features);
}

- (void)webViewDidClose:(WKWebView *)webView {
	[self.window close];
}

- (void)webView:(WKWebView *)webView decidePolicyForNavigationAction:(WKNavigationAction *)action
		decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler {
	if (action.shouldPerformDownload) {
		decisionHandler(WKNavigationActionPolicyDownload);
		return;
	}
	if (!action.targetFrame.isMainFrame || leafenAsk(action.request.URL, NO) == LeafenNewWindowPageMade || leafenSameServer(self.server, action.request.URL)) {
		decisionHandler(WKNavigationActionPolicyAllow);
		return;
	}
	decisionHandler(WKNavigationActionPolicyCancel);
	leafenAsk(action.request.URL, YES);
	NSString *shown = webView.URL.absoluteString;
	if (!self.committed || shown.length == 0 || [shown isEqualToString:@"about:blank"]) [self.window close];
}

- (void)webView:(WKWebView *)webView didCommitNavigation:(WKNavigation *)navigation {
	self.committed = YES;
}

- (void)windowWillClose:(NSNotification *)notification {
	[self.window unbind:NSTitleBinding];
	self.webView.UIDelegate = nil;
	self.webView.navigationDelegate = nil;
	self.window.delegate = nil;
	// Let go once the window has finished closing.
	LeafenPopup *closed = self;
	dispatch_async(dispatch_get_main_queue(), ^{ [leafenPopups removeObject:closed]; });
}
@end

static WKWebView *leafenNewWindow(WKWebView *opener, WKWebViewConfiguration *configuration,
		WKNavigationAction *action, WKWindowFeatures *features) {
	if (leafenAsk(action.request.URL, YES) != LeafenNewWindowPageMade) return nil;
	CGFloat width = features.width ? MAX(features.width.doubleValue, 320) : 960;
	CGFloat height = features.height ? MAX(features.height.doubleValue, 240) : 720;
	NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, width, height)
		styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
		backing:NSBackingStoreBuffered defer:NO];
	window.releasedWhenClosed = NO;
	WKWebView *view = [[WKWebView alloc] initWithFrame:window.contentView.bounds configuration:configuration];
	view.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	LeafenPopup *popup = [LeafenPopup new];
	popup.window = window;
	popup.webView = view;
	popup.server = opener.URL;
	view.UIDelegate = popup;
	view.navigationDelegate = popup;
	window.delegate = popup;
	window.contentView = view;
	[window bind:NSTitleBinding toObject:view withKeyPath:@"title" options:@{NSNullPlaceholderBindingOption: @""}];
	if (opener.window) {
		NSRect over = opener.window.frame;
		[window setFrameTopLeftPoint:NSMakePoint(NSMinX(over) + 28, NSMaxY(over) - 28)];
	} else {
		[window center];
	}
	if (!leafenPopups) leafenPopups = [NSMutableSet set];
	[leafenPopups addObject:popup];
	[window makeKeyAndOrderFront:nil];
	return view;
}

// The window's delegate (Wails'), answering WebKit's request for a new window.
static WKWebView *leafenWindowCreateWebView(id delegate, SEL command, WKWebView *webView,
		WKWebViewConfiguration *configuration, WKNavigationAction *action, WKWindowFeatures *features) {
	// A tab's page asks for a tab beside its own (window_tab_goes.go). WebKit lets a page on a Mac open windows by itself,
	// and says whether a press of the person's asks: one that doesn't say is taken for none.
	BOOL pressed = [action respondsToSelector:NSSelectorFromString(@"_isUserInitiated")] && [[action valueForKey:@"_isUserInitiated"] boolValue];
	if (leafenTabAsksWindowOf(webView, action.request.URL, pressed) == 1) return nil;
	return leafenNewWindow(webView, configuration, action, features);
}

// leafenAnswerNewWindows gives the window's delegate's class its answer before the first web view takes it.
void leafenAnswerNewWindows(Class delegate) {
	if (!delegate) return;
	class_addMethod(delegate, @selector(webView:createWebViewWithConfiguration:forNavigationAction:windowFeatures:),
		(IMP)leafenWindowCreateWebView, "@@:@@@@");
}

// WKNavigationAction's buttonNumber for the middle button (WebKit gives the
// left 1, the right 2, the middle 4).
static const NSInteger leafenMiddleButton = 4;

// The window's delegate deciding a pressed link in its own page, or a frame
// in it moving the whole page — an embedded site's link meant for the top,
// its script on a press: an address it can't show — a site outside the app,
// mail, a phone number — goes by the rule instead of replacing the app or
// failing, the window keeping its page, and a ⌘-pressed or middle-pressed
// link to one of the app's pages opens in the browser. One of the app's own
// pages going outside the app by itself — its script, a form it sends, going
// back or forward — goes by the app's rule for that (new_window.go
// pageLeavesApp) the same way. Where it goes from is the window's address,
// which WebKit has already moved on to the new page for a redirect and for a
// page the app itself sends the window to: those go on, as everything else
// does.
static void leafenWindowDecidePolicy(id delegate, SEL command, WKWebView *webView,
		WKNavigationAction *action, void (^decisionHandler)(WKNavigationActionPolicy)) {
	BOOL link = action.navigationType == WKNavigationTypeLinkActivated;
	BOOL fromFrame = action.sourceFrame != nil && !action.sourceFrame.isMainFrame;
	BOOL newTab = (action.modifierFlags & NSEventModifierFlagCommand) != 0 || action.buttonNumber == leafenMiddleButton;
	char *address = (char *)(action.request.URL.absoluteString ?: @"").UTF8String;
	// A link with download saves its file (page_downloads_darwin.m), wherever the page is.
	if (action.shouldPerformDownload) {
		decisionHandler(WKNavigationActionPolicyDownload);
		return;
	}
	if (!action.targetFrame.isMainFrame) {
		decisionHandler(WKNavigationActionPolicyAllow);
		return;
	}
	if (link || fromFrame) {
		int kind = leafenAsk(action.request.URL, NO);
		if (kind == LeafenNewWindowOutside || (kind == LeafenNewWindowAppPage && newTab)) {
			decisionHandler(WKNavigationActionPolicyCancel);
			leafenAskAs(action.request.URL, YES, (action.modifierFlags & NSEventModifierFlagShift) != 0);
			return;
		}
	} else if (leafenAsk(webView.URL, NO) == LeafenNewWindowAppPage && leafenPageLeaves(address)) {
		decisionHandler(WKNavigationActionPolicyCancel);
		leafenAsk(action.request.URL, YES);
		return;
	}
	decisionHandler(WKNavigationActionPolicyAllow);
}

// leafenFindWebView is the web view in a window's content.
WKWebView *leafenFindWebView(NSView *view) {
	if ([view isKindOfClass:[WKWebView class]]) return (WKWebView *)view;
	for (NSView *child in view.subviews) {
		WKWebView *found = leafenFindWebView(child);
		if (found) return found;
	}
	return nil;
}

static const char leafenKeptWebViewKey = 0;

// leafenRouteNewWindows gives the web view in a window's content its
// delegate's answers. A method its class has already is kept, and WebKit
// reads which methods a delegate has when the delegate is set, so each is
// set again.
//
// The window also keeps its web view, as a browser's tab keeps its own:
// Wails' window holds it only as a view in its content, and WebKit takes it
// out of there for an element's full screen and leaves keeping it to its
// owner. The office's slideshow, full screen as it began, had the web view
// let go: Wails' next event for the page went to a freed web view and the
// app ended (2026-12-17, three tries in three).
void leafenRouteNewWindows(void *native) {
	NSWindow *window = (__bridge NSWindow *)native;
	dispatch_async(dispatch_get_main_queue(), ^{
		WKWebView *webView = nil;
		if ([window respondsToSelector:NSSelectorFromString(@"webView")]) webView = [window valueForKey:@"webView"];
		if (![webView isKindOfClass:[WKWebView class]]) webView = leafenFindWebView(window.contentView);
		if (webView) objc_setAssociatedObject(window, &leafenKeptWebViewKey, webView, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
		id ui = webView.UIDelegate;
		id navigation = webView.navigationDelegate;
		if (!ui || !navigation) return;
		class_addMethod(object_getClass(navigation), @selector(webView:decidePolicyForNavigationAction:decisionHandler:),
			(IMP)leafenWindowDecidePolicy, "v@:@@@?");
		webView.UIDelegate = nil;
		webView.UIDelegate = ui;
		webView.navigationDelegate = nil;
		webView.navigationDelegate = navigation;
	});
}

// leafenWindowOpen says whether a window is ordered in or minimized, read on
// the main thread.
bool leafenWindowOpen(void *native) {
	NSWindow *window = (__bridge NSWindow *)native;
	__block BOOL open = NO;
	void (^read)(void) = ^{ open = window.isVisible || window.isMiniaturized; };
	if ([NSThread isMainThread]) read();
	else dispatch_sync(dispatch_get_main_queue(), read);
	return open;
}
