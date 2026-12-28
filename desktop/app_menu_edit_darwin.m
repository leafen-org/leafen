//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>

#include <string.h>

// 편집 › 실행 취소, 다시 실행 and 모두 선택 (app_menu_edit_darwin.go).

extern WKWebView *leafenShownPageOf(NSWindow *window);

// leafenKeyWithCommand is the letter a key types with ⌘, a Latin one whatever
// the keyboard's language.
static NSString *leafenKeyWithCommand(NSEvent *event) {
	return [event charactersByApplyingModifiers:NSEventModifierFlagCommand].lowercaseString ?: @"";
}

// LeafenEditItems is what the three items do.
@interface LeafenEditItems : NSObject
@property(nonatomic, weak) NSWindow *window;
// pressed is the key an item pressed last, which comes back to it where the
// page leaves it.
@property(nonatomic, strong) NSEvent *pressed;
@end

@implementation LeafenEditItems

// commandOf is the editing command an item is for, by its key; NULL for
// another item.
+ (SEL)commandOf:(NSMenuItem *)item {
	if ((item.keyEquivalentModifierMask & ~NSEventModifierFlagShift) != NSEventModifierFlagCommand) return NULL;
	BOOL shift = (item.keyEquivalentModifierMask & NSEventModifierFlagShift) != 0;
	NSString *key = item.keyEquivalent.lowercaseString;
	if ([key isEqualToString:@"z"]) return shift ? @selector(redo:) : @selector(undo:);
	return [key isEqualToString:@"a"] && !shift ? @selector(selectAll:) : NULL;
}

// pageIn is the web view an item is for in the window in front: the one the
// app's window shows, or what has the keys in another window where that is one;
// nil where it is not — a save panel's name.
- (WKWebView *)pageIn:(NSWindow *)front {
	if (front == self.window) return leafenShownPageOf(front);
	id has = front.firstResponder;
	return [has isKindOfClass:[WKWebView class]] ? has : nil;
}

- (void)press:(NSMenuItem *)item {
	SEL command = [LeafenEditItems commandOf:item];
	NSWindow *front = NSApp.keyWindow ?: self.window;
	WKWebView *page = [self pageIn:front];
	if (!page) {
		[NSApp sendAction:command to:nil from:item];
		return;
	}
	// Reached by its key, the page in front had that first and left it: a key
	// WebKit gives back to the app, the one an item pressed among them.
	NSEvent *now = NSApp.currentEvent;
	BOOL left = now.type == NSEventTypeKeyDown && [leafenKeyWithCommand(now) isEqualToString:item.keyEquivalent.lowercaseString] &&
		((self.pressed && now.timestamp == self.pressed.timestamp) || (NSApp.keyWindow && now.window == NSApp.keyWindow));
	if (left || ![self pressKeyOf:item in:page]) {
		// The web view's own, or the window's for what the web view leaves to
		// it: undo and redo, which WebKit keeps in the window's undo manager.
		id target = [page respondsToSelector:command] ? page : front;
		if ([target respondsToSelector:command]) [NSApp sendAction:command to:target from:item];
	}
}

// pressKeyOf presses the item's key in a web view, as by hand, and says
// whether the web view took it to its page.
- (BOOL)pressKeyOf:(NSMenuItem *)item in:(WKWebView *)page {
	NSWindow *window = page.window;
	// WebKit gives its page a key with ⌘ only while it has the keys.
	if (!window || (window.firstResponder != page && ![window makeFirstResponder:page])) return NO;
	NSString *letter = item.keyEquivalent.lowercaseString;
	BOOL shift = (item.keyEquivalentModifierMask & NSEventModifierFlagShift) != 0;
	unsigned short code = [letter isEqualToString:@"a"] ? 0 : 6; // kVK_ANSI_A, kVK_ANSI_Z
	self.pressed = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint modifierFlags:item.keyEquivalentModifierMask
		timestamp:NSProcessInfo.processInfo.systemUptime windowNumber:window.windowNumber context:nil characters:letter
		charactersIgnoringModifiers:shift ? letter.uppercaseString : letter isARepeat:NO keyCode:code];
	return self.pressed && [page performKeyEquivalent:self.pressed];
}

@end

// leafenEditItemsPressKeys has the three items of the menu bar's do so, for the
// app's window; on the main thread, each time the menu bar is put in place.
void leafenEditItemsPressKeys(void *native) {
	static LeafenEditItems *items;
	if (!items) items = [LeafenEditItems new];
	items.window = (__bridge NSWindow *)native;
	for (NSMenuItem *menu in NSApp.mainMenu.itemArray) {
		for (NSMenuItem *item in menu.submenu.itemArray) {
			if (![LeafenEditItems commandOf:item]) continue;
			item.target = items;
			item.action = @selector(press:);
		}
	}
}
