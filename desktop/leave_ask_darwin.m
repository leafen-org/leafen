//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#include <stdbool.h>

// ---- A page that asks to stay ----
//
// A page holding what leaving it would lose — an editor's changes not saved
// yet, words typed and not sent — asks a browser to ask first (its
// beforeunload), and Safari asks "Are you sure you want to leave this
// page?". WebKit asks the web view's delegate, and a delegate with no answer
// lets the page go: in the app's window ⌘[ from an office editor left its
// unsaved changes with nothing said (2026-12-17). Here the window asks as
// Safari does, over the window, in the window's language, and says what
// leaving may lose, which Safari doesn't; the app taking the
// page away itself — ending, loading it again (app_leave.go) — tells the
// page first and asks nothing.

extern NSString *leafenShellWord(NSString *key);
extern bool leafenPagesAreGoing(void);

static void leafenAskBeforeLeaving(id delegate, SEL command, WKWebView *webView, NSString *message, WKFrameInfo *frame,
		void (^completionHandler)(BOOL leave)) {
	if (leafenPagesAreGoing()) {
		completionHandler(YES);
		return;
	}
	NSAlert *alert = [NSAlert new];
	alert.messageText = leafenShellWord(@"page.leaveAsk");
	alert.informativeText = leafenShellWord(@"page.leaveUnsaved");
	[alert addButtonWithTitle:leafenShellWord(@"page.leave")];
	NSButton *stay = [alert addButtonWithTitle:leafenShellWord(@"page.stay")];
	stay.keyEquivalent = @"\033";
	void (^answered)(NSModalResponse) = ^(NSModalResponse answer) { completionHandler(answer == NSAlertFirstButtonReturn); };
	NSWindow *window = webView.window;
	if (window && !window.attachedSheet) {
		if (!window.visible) [window makeKeyAndOrderFront:nil];
		[alert beginSheetModalForWindow:window completionHandler:answered];
	} else {
		answered([alert runModal]);
	}
}

// leafenAnswerLeaving gives a web view UI delegate's class the answer
// (WKUIDelegatePrivate's, which has no public one); WebKit reads which
// answers a delegate has when it becomes one.
void leafenAnswerLeaving(Class delegate) {
	if (!delegate) return;
	class_addMethod(delegate, NSSelectorFromString(@"_webView:runBeforeUnloadConfirmPanelWithMessage:initiatedByFrame:completionHandler:"),
		(IMP)leafenAskBeforeLeaving, "v@:@@@@?");
}
