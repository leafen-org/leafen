//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <Carbon/Carbon.h>
#import <WebKit/WebKit.h>
#include <stdbool.h>

// ---- Command search ----
//
// The key for the whole computer, as Notion's app's command search (its
// QuickSearchController, 7.43.0, on by default): a hot key the system gives
// the app while another app is in front, with no permission to ask
// (command_search_darwin.go).

extern void leafenCommandSearchPressed(void);

static const OSType leafenCommandSearchSignature = 'LfCs';
static EventHotKeyRef leafenCommandSearchHotKey;
static EventHandlerRef leafenCommandSearchHandler;

static OSStatus leafenCommandSearchHeard(EventHandlerCallRef next, EventRef event, void *data) {
	EventHotKeyID id;
	if (GetEventParameter(event, kEventParamDirectObject, typeEventHotKeyID, NULL, sizeof(id), NULL, &id) == noErr
			&& id.signature == leafenCommandSearchSignature) {
		leafenCommandSearchPressed();
		return noErr;
	}
	return CallNextEventHandler(next, event);
}

// leafenCommandSearchKey takes the key (a virtual key code and Carbon's
// modifier bits) for the app, or gives it back; false when the system
// refused it (another app holds it). The key it held before is given back
// first, and taken again when the new one is refused.
static UInt32 leafenCommandSearchCode, leafenCommandSearchModifiers;

bool leafenCommandSearchKey(bool on, int code, int modifiers) {
	if (!leafenCommandSearchHandler) {
		EventTypeSpec pressed = {kEventClassKeyboard, kEventHotKeyPressed};
		InstallApplicationEventHandler(NewEventHandlerUPP(leafenCommandSearchHeard), 1, &pressed, NULL, &leafenCommandSearchHandler);
	}
	bool held = leafenCommandSearchHotKey != NULL;
	if (held) {
		UnregisterEventHotKey(leafenCommandSearchHotKey);
		leafenCommandSearchHotKey = NULL;
	}
	if (!on) return true;
	EventHotKeyID id = {leafenCommandSearchSignature, 1};
	if (RegisterEventHotKey((UInt32)code, (UInt32)modifiers, id, GetApplicationEventTarget(), 0, &leafenCommandSearchHotKey) == noErr) {
		leafenCommandSearchCode = (UInt32)code;
		leafenCommandSearchModifiers = (UInt32)modifiers;
		return true;
	}
	leafenCommandSearchHotKey = NULL;
	if (held) {
		RegisterEventHotKey(leafenCommandSearchCode, leafenCommandSearchModifiers, id, GetApplicationEventTarget(), 0, &leafenCommandSearchHotKey);
	}
	return false;
}

// leafenBringAppForward puts the app in front of the one in use.
void leafenBringAppForward(void) {
	[NSApp activateIgnoringOtherApps:YES];
}

// leafenPointerScreen reads the screen the pointer is on — its whole, and
// what the menu bar and the Dock leave of it (visibleFrame) — and the
// window's frame, each as x, y, width, height; false with no screen.
bool leafenPointerScreen(void *window, double *screen, double *visible, double *frame) {
	NSWindow *nsWindow = (__bridge NSWindow *)window;
	NSPoint pointer = [NSEvent mouseLocation];
	NSScreen *found = [NSScreen mainScreen];
	for (NSScreen *each in [NSScreen screens]) {
		if (NSMouseInRect(pointer, [each frame], NO)) {
			found = each;
			break;
		}
	}
	if (!found) return false;
	NSRect boxes[3] = {[found frame], [found visibleFrame], [nsWindow frame]};
	double *out[3] = {screen, visible, frame};
	for (int i = 0; i < 3; i++) {
		out[i][0] = boxes[i].origin.x;
		out[i][1] = boxes[i].origin.y;
		out[i][2] = boxes[i].size.width;
		out[i][3] = boxes[i].size.height;
	}
	return true;
}

// leafenPlaceWindow sets the window's frame.
void leafenPlaceWindow(void *window, double x, double y, double width, double height) {
	[(__bridge NSWindow *)window setFrame:NSMakeRect(x, y, width, height) display:NO];
}

static WKWebView *leafenWebViewIn(NSView *view) {
	if ([view isKindOfClass:[WKWebView class]]) return (WKWebView *)view;
	for (NSView *child in view.subviews) {
		WKWebView *found = leafenWebViewIn(child);
		if (found) return found;
	}
	return nil;
}

// leafenKeepPageRunning has the window's page go on as a shown window's does
// while the window is hidden, as Notion's command search window
// (backgroundThrottling off): WebKit slows a page out of sight, and the
// window made hidden as the app starts took from 1 to over 15 seconds to
// open its search, its first press waiting for it (2026-12-07).
void leafenKeepPageRunning(void *window) {
	if (@available(macOS 14.0, *)) {
		NSWindow *nsWindow = (__bridge NSWindow *)window;
		WKWebView *webView = leafenWebViewIn(nsWindow.contentView);
		webView.configuration.preferences.inactiveSchedulingPolicy = WKInactiveSchedulingPolicyNone;
	}
}
