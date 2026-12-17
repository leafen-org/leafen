//go:build darwin && !ios

#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#include <stdbool.h>

// A page's message to the app — window.webkit.messageHandlers.external,
// which Wails' window delegate takes for every page in the app's windows and
// pop-ups, as the app's own — goes on only from one of the app's own pages:
// the frame that posted it says its origin, which the app judges
// (app_runtime_guard.go ownPageMessage). A server's page the window visits
// (service_visit.go) and a site in a pop-up post nothing the app takes.

extern bool leafenOwnPageMessage(char *origin);

static void (*leafenTakeMessage)(id, SEL, WKUserContentController *, WKScriptMessage *);

static void leafenTakeOwnPagesMessage(id delegate, SEL command, WKUserContentController *controller, WKScriptMessage *message) {
	WKSecurityOrigin *origin = message.frameInfo.securityOrigin;
	NSString *from = origin.protocol.length ? [NSString stringWithFormat:@"%@://%@", origin.protocol, origin.host ?: @""] : @"";
	if (!leafenOwnPageMessage((char *)from.UTF8String)) return;
	leafenTakeMessage(delegate, command, controller, message);
}

// leafenGuardPageMessages has Wails' window delegate tell each message here
// first; once, before the app's first window.
void leafenGuardPageMessages(void) {
	Class delegate = objc_getClass("WebviewWindowDelegate");
	Method take = class_getInstanceMethod(delegate, @selector(userContentController:didReceiveScriptMessage:));
	if (!take || leafenTakeMessage) return;
	leafenTakeMessage = (void (*)(id, SEL, WKUserContentController *, WKScriptMessage *))method_setImplementation(take, (IMP)leafenTakeOwnPagesMessage);
}
