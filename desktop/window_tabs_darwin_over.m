//go:build darwin && !ios

#import <AppKit/AppKit.h>
#include <stdbool.h>
#include <stdlib.h>
#include <string.h>

// What is drawn over the window for its tabs, which the row's page has no
// room for — a tab's menu, the question before one closes —, and the tabs'
// keys, which the window hears before its page.

extern void leafenTabAsked(int asked, bool yes);
extern char *leafenTabKeyOf(char *key, bool control, bool option, bool shift);
extern void leafenTabKeyPressed(char *does);
extern NSView *leafenTabView(void *native, const char *name);

// ---- A tab's menu ----

@interface LeafenTabMenu : NSObject
@property(nonatomic, copy) NSString *chosen;
@end

@implementation LeafenTabMenu
- (void)choose:(NSMenuItem *)item { self.chosen = item.representedObject; }
@end

// leafenTabMenuKeys shows a line's keys beside it, given as a Mac writes them ("⇧⌃⌘T").
static void leafenTabMenuKeys(NSMenuItem *item, NSString *keys) {
	NSDictionary<NSString *, NSNumber *> *marks = @{ @"⌘": @(NSEventModifierFlagCommand), @"⌃": @(NSEventModifierFlagControl),
		@"⌥": @(NSEventModifierFlagOption), @"⇧": @(NSEventModifierFlagShift) };
	NSEventModifierFlags flags = 0;
	for (NSUInteger at = 0; at < keys.length; at++) {
		NSString *one = [keys substringWithRange:NSMakeRange(at, 1)];
		if (marks[one]) flags |= marks[one].unsignedIntegerValue;
		else item.keyEquivalent = one.lowercaseString;
	}
	item.keyEquivalentModifierMask = flags;
}

// leafenShowTabMenu shows a tab's menu at a place in the row's page and waits
// for it to close; on the main thread. `lines` is JSON, the menu's parts each
// a list of {does, words, keys, off}. Gives what the line chosen does for the
// caller to free, NULL for none.
char *leafenShowTabMenu(void *native, const char *lines, double x, double y) {
	NSView *over = leafenTabView(native, "row");
	NSArray *parts = [NSJSONSerialization JSONObjectWithData:[NSData dataWithBytes:lines length:strlen(lines)] options:0 error:nil];
	if (!over || ![parts isKindOfClass:[NSArray class]]) return NULL;
	LeafenTabMenu *chooser = [LeafenTabMenu new];
	NSMenu *menu = [NSMenu new];
	menu.autoenablesItems = NO;
	for (NSArray *part in parts) {
		if (menu.numberOfItems) [menu addItem:[NSMenuItem separatorItem]];
		for (NSDictionary *line in part) {
			NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:line[@"words"] action:@selector(choose:) keyEquivalent:@""];
			item.target = chooser;
			item.representedObject = line[@"does"];
			item.enabled = ![line[@"off"] boolValue];
			leafenTabMenuKeys(item, line[@"keys"]);
			[menu addItem:item];
		}
	}
	[menu popUpMenuPositioningItem:nil atLocation:NSMakePoint(x, over.isFlipped ? y : NSHeight(over.bounds) - y) inView:over];
	return chooser.chosen.length ? strdup(chooser.chosen.UTF8String) : NULL;
}

// ---- The question before a tab closes ----

// leafenAskOver asks over the window, and tells the answer by the ask's
// number; on the main thread.
void leafenAskOver(void *native, int asked, const char *title, const char *detail, const char *yes, const char *no) {
	NSWindow *window = (__bridge NSWindow *)native;
	NSAlert *alert = [NSAlert new];
	alert.messageText = [NSString stringWithUTF8String:title];
	alert.informativeText = [NSString stringWithUTF8String:detail];
	[alert addButtonWithTitle:[NSString stringWithUTF8String:yes]];
	[alert addButtonWithTitle:[NSString stringWithUTF8String:no]].keyEquivalent = @"\033";
	void (^answered)(NSModalResponse) = ^(NSModalResponse answer) { leafenTabAsked(asked, answer == NSAlertFirstButtonReturn); };
	if (window.visible && !window.attachedSheet) [alert beginSheetModalForWindow:window completionHandler:answered];
	else answered([alert runModal]);
}

// ---- The tabs' keys ----

// leafenKeyName is a key as the table of the tabs' keys writes it
// (window_tab_keys_darwin.go): an arrow, or what the key types with ⌘, a
// Latin letter whatever the keyboard's language.
static NSString *leafenKeyName(NSEvent *event) {
	switch (event.keyCode) {
	case 123: return @"Left";
	case 124: return @"Right";
	}
	return [event charactersByApplyingModifiers:NSEventModifierFlagCommand].uppercaseString ?: @"";
}

// leafenHearTabKeys has the tabs hear their keys, all with ⌘, before the
// window's page does; on the main thread, once.
void leafenHearTabKeys(void *native) {
	__weak NSWindow *window = (__bridge NSWindow *)native;
	[NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown handler:^NSEvent *(NSEvent *event) {
		NSEventModifierFlags flags = event.modifierFlags;
		if (!window || event.window != window || window.attachedSheet || !(flags & NSEventModifierFlagCommand)) return event;
		char *does = leafenTabKeyOf((char *)leafenKeyName(event).UTF8String, (flags & NSEventModifierFlagControl) != 0,
			(flags & NSEventModifierFlagOption) != 0, (flags & NSEventModifierFlagShift) != 0);
		if (!does) return event;
		// Held down, it does the once: the tabs don't all close by one long press.
		if (!event.isARepeat) leafenTabKeyPressed(does);
		free(does);
		return nil;
	}];
}

// leafenCloseInFront closes the window in front where it isn't this one, and
// says whether it did; on the main thread.
bool leafenCloseInFront(void *native) {
	NSWindow *front = NSApp.keyWindow;
	if (!front || front == (__bridge NSWindow *)native) return false;
	[front performClose:nil];
	return true;
}

extern void leafenPrintShown(void);

@interface LeafenNewTabKey : NSObject
@end

@implementation LeafenNewTabKey
- (void)press:(id)sender { leafenTabKeyPressed("new"); }
- (void)print:(id)sender { leafenPrintShown(); }
@end

// leafenAlsoOpensTab has ⌘T open a new tab too, and ⌘P print the page shown,
// where the page shown let them by: items of the menu bar's that aren't seen,
// which the page's own keys go before; on the main thread, each time the menu
// bar is put in place.
void leafenAlsoOpensTab(void) {
	static LeafenNewTabKey *opens;
	if (!opens) opens = [LeafenNewTabKey new];
	if (NSApp.mainMenu.numberOfItems < 2) return;
	NSArray<NSArray<NSString *> *> *keys = @[@[@"press:", @"t"], @[@"print:", @"p"]];
	for (NSArray<NSString *> *key in keys) {
		NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:@"" action:NSSelectorFromString(key[0]) keyEquivalent:key[1]];
		item.target = opens;
		item.hidden = YES;
		item.allowsKeyEquivalentWhenHidden = YES;
		[[NSApp.mainMenu itemAtIndex:1].submenu addItem:item];
	}
}
