//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#include <stdbool.h>

// ---- The window's title bar while it shows a service ----
//
// The bar the system draws, with buttons of the app's: beside the traffic
// lights the way back to the start screen — its nine dots
// (service_bar_icon.go) and "시작 화면", drawn as "웹으로 열기" is, its tip
// "서비스 바꾸기" — at
// its other end the place shown now opened on the web; the service's name as
// the window's title between them (service_window.go). They are the title bar's own
// (titlebar accessories), so full screen brings them down with it, and they
// never take the keys from the page: a press leaves the caret where it was.

extern void leafenServiceBarPressed(int button);
extern WKWebView *leafenShownPageOf(NSWindow *window);

// WebKit's own calls for text being composed (NSTextInputClient's, which the
// web view answers).
@interface WKWebView (LeafenServiceBar)
- (BOOL)hasMarkedText;
- (void)unmarkText;
@end

@interface LeafenServiceBar : NSObject
@property(nonatomic, weak) NSWindow *window;
@property(nonatomic, strong) NSTitlebarAccessoryViewController *leading;
@property(nonatomic, strong) NSTitlebarAccessoryViewController *trailing;
@property(nonatomic, strong) NSButton *services;
@property(nonatomic, strong) NSButton *onWeb;
@property(nonatomic, strong) NSImage *servicesSymbol;
@property(nonatomic, strong) NSImage *onWebSymbol;
@property(nonatomic, strong) NSStackView *ends;
@end

// leafenBarSymbolRoom is the room a title bar button keeps between its symbol
// and its words beyond what AppKit's own button leaves, about a space between
// two words: the way back's dots, which nearly fill their box, read as one
// more word of "시작 화면". With it a symbol stands clear of its words as the
// Windows bar's symbols do (service_window_windows_paint.go barButtonGap).
static const CGFloat leafenBarSymbolRoom = 4;

// leafenSymbolBesideWords is a button's symbol with the room before its words
// on the side that faces them, the trailing one as the button reads; tinted
// as the symbol is.
static NSImage *leafenSymbolBesideWords(NSImage *symbol, NSUserInterfaceLayoutDirection direction) {
	NSSize size = symbol.size;
	CGFloat left = direction == NSUserInterfaceLayoutDirectionRightToLeft ? leafenBarSymbolRoom : 0;
	NSImage *image = [NSImage imageWithSize:NSMakeSize(size.width + leafenBarSymbolRoom, size.height) flipped:NO drawingHandler:^BOOL(NSRect rect) {
		[symbol drawInRect:NSMakeRect(left, 0, size.width, size.height)];
		return YES;
	}];
	image.template = YES;
	return image;
}

// The nine dots' grid, in its box's units, as the app's one drawing of
// them says (service_bar_icon.go leafenSwitchServiceIcon).
static double leafenDotsBox = 16, leafenDotsFirst = 3, leafenDotsStep = 5, leafenDotsDiameter = 3;
static int leafenDotsAcross = 3;

void leafenSwitchServiceIcon(double box, double first, double step, double diameter, int across) {
	leafenDotsBox = box;
	leafenDotsFirst = first;
	leafenDotsStep = step;
	leafenDotsDiameter = diameter;
	leafenDotsAcross = across;
}

// leafenSwitchServiceImage is the nine dots as a template image the size of
// the bar's other symbols (its globe's), which the button tints as it does
// them.
static NSImage *leafenSwitchServiceImage(void) {
	NSImage *globe = [NSImage imageWithSystemSymbolName:@"globe" accessibilityDescription:nil];
	CGFloat size = globe != nil ? round(MAX(globe.size.width, globe.size.height)) : 16;
	NSImage *image = [NSImage imageWithSize:NSMakeSize(size, size) flipped:YES drawingHandler:^BOOL(NSRect rect) {
		CGFloat scale = NSWidth(rect) / leafenDotsBox;
		CGFloat width = leafenDotsDiameter * scale;
		[[NSColor blackColor] setFill];
		for (int row = 0; row < leafenDotsAcross; row++) {
			for (int column = 0; column < leafenDotsAcross; column++) {
				CGFloat left = (leafenDotsFirst + column * leafenDotsStep) * scale - width / 2;
				CGFloat top = (leafenDotsFirst + row * leafenDotsStep) * scale - width / 2;
				[[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(left, top, width, width)] fill];
			}
		}
		return YES;
	}];
	image.template = YES;
	return image;
}

@implementation LeafenServiceBar

- (void)pressed:(NSButton *)button {
	// Text still being composed (Korean, say) is the page's before it goes
	// anywhere: the input method lets it go as it stands.
	WKWebView *page = leafenShownPageOf(self.window);
	if ([page respondsToSelector:@selector(hasMarkedText)] && [page hasMarkedText]) {
		[page unmarkText];
		[page.inputContext discardMarkedText];
	}
	leafenServiceBarPressed((int)button.tag);
}

- (NSButton *)buttonTagged:(NSInteger)tag symbol:(NSImage *)symbol {
	NSButton *button = [NSButton buttonWithTitle:@"" target:self action:@selector(pressed:)];
	button.tag = tag;
	button.bezelStyle = NSBezelStyleRecessed;
	button.showsBorderOnlyWhileMouseInside = YES;
	button.controlSize = NSControlSizeRegular;
	button.font = [NSFont systemFontOfSize:[NSFont systemFontSizeForControlSize:NSControlSizeRegular]];
	button.image = symbol;
	button.imagePosition = NSImageOnly;
	button.imageHugsTitle = YES;
	button.refusesFirstResponder = YES;
	button.translatesAutoresizingMaskIntoConstraints = NO;
	return button;
}

// titled gives a button its words after its symbol, with the room between
// them (leafenBarSymbolRoom); the symbol alone where it has no words.
- (void)titled:(NSButton *)button words:(NSString *)words symbol:(NSImage *)symbol {
	button.title = words;
	button.image = words.length > 0 && symbol ? leafenSymbolBesideWords(symbol, button.userInterfaceLayoutDirection) : symbol;
	button.imagePosition = words.length > 0 ? NSImageLeading : NSImageOnly;
}

// holding gives a button its place at one end of the title bar.
- (NSTitlebarAccessoryViewController *)holding:(NSButton *)button at:(NSLayoutAttribute)end {
	NSView *place = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 10, 28)];
	[place addSubview:button];
	[NSLayoutConstraint activateConstraints:@[
		[button.leadingAnchor constraintEqualToAnchor:place.leadingAnchor constant:6],
		[button.trailingAnchor constraintEqualToAnchor:place.trailingAnchor constant:-6],
		[button.centerYAnchor constraintEqualToAnchor:place.centerYAnchor],
	]];
	NSTitlebarAccessoryViewController *accessory = [NSTitlebarAccessoryViewController new];
	accessory.view = place;
	accessory.layoutAttribute = end;
	return accessory;
}

// holdingEnds gives the bar's other end its button, "웹으로 열기".
- (NSTitlebarAccessoryViewController *)holdingEnds {
	self.ends = [NSStackView stackViewWithViews:@[ self.onWeb ]];
	self.ends.orientation = NSUserInterfaceLayoutOrientationHorizontal;
	self.ends.spacing = 2;
	self.ends.detachesHiddenViews = YES;
	self.ends.translatesAutoresizingMaskIntoConstraints = NO;
	NSView *place = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 10, 28)];
	[place addSubview:self.ends];
	[NSLayoutConstraint activateConstraints:@[
		[self.ends.leadingAnchor constraintEqualToAnchor:place.leadingAnchor constant:6],
		[self.ends.trailingAnchor constraintEqualToAnchor:place.trailingAnchor constant:-6],
		[self.ends.centerYAnchor constraintEqualToAnchor:place.centerYAnchor],
	]];
	NSTitlebarAccessoryViewController *accessory = [NSTitlebarAccessoryViewController new];
	accessory.view = place;
	accessory.layoutAttribute = NSLayoutAttributeTrailing;
	return accessory;
}

- (instancetype)initForWindow:(NSWindow *)window {
	if ((self = [super init])) {
		self.window = window;
		self.servicesSymbol = leafenSwitchServiceImage();
		self.onWebSymbol = [NSImage imageWithSystemSymbolName:@"globe" accessibilityDescription:nil];
		self.services = [self buttonTagged:0 symbol:self.servicesSymbol];
		self.onWeb = [self buttonTagged:1 symbol:self.onWebSymbol];
		self.leading = [self holding:self.services at:NSLayoutAttributeLeading];
		self.trailing = [self holdingEnds];
	}
	return self;
}

// fitEnds sizes the other end's place to its buttons.
- (void)fitEnds {
	[self.ends layoutSubtreeIfNeeded];
	NSView *place = self.trailing.view;
	[place setFrameSize:NSMakeSize(self.ends.fittingSize.width + 12, NSHeight(place.frame))];
}

- (void)say:(NSString *)words on:(NSButton *)button symbol:(NSImage *)symbol {
	if ([button.title isEqualToString:words] && button.imagePosition == (words.length > 0 ? NSImageLeading : NSImageOnly)) return;
	[self titled:button words:words symbol:symbol];
	[self fitEnds];
}

// start gives the way back its words beside its dots, also its name to
// VoiceOver, and its tip; the dots alone where it has no words.
- (void)start:(NSString *)words tip:(NSString *)tip {
	NSButton *button = self.services;
	if ([button.title isEqualToString:words] && [button.toolTip isEqualToString:tip]) return;
	[self titled:button words:words symbol:self.servicesSymbol];
	button.toolTip = tip;
	button.accessibilityLabel = words.length > 0 ? words : tip;
	NSView *place = self.leading.view;
	[place setFrameSize:NSMakeSize(button.intrinsicContentSize.width + 12, NSHeight(place.frame))];
}

// put gives the window the buttons or takes them out of it: one merely
// hidden stayed drawn, and the title laid itself over it (macOS 26).
- (void)put:(BOOL)shown {
	for (NSTitlebarAccessoryViewController *accessory in @[ self.leading, self.trailing ]) {
		BOOL there = [self.window.titlebarAccessoryViewControllers containsObject:accessory];
		if (shown && !there) [self.window addTitlebarAccessoryViewController:accessory];
		if (!shown && there) [accessory removeFromParentViewController];
	}
}
@end

static const char leafenServiceBarKey = 0;

static NSString *leafenBarText(const char *text) {
	return text ? ([NSString stringWithUTF8String:text] ?: @"") : @"";
}

// leafenServiceBar shows the title bar's buttons, or takes them away; on the
// main thread.
void leafenServiceBar(void *native, bool shown, const char *name, const char *start, const char *services, const char *onWeb) {
	NSWindow *window = (__bridge NSWindow *)native;
	LeafenServiceBar *bar = objc_getAssociatedObject(window, &leafenServiceBarKey);
	if (!shown) {
		[bar put:NO];
		return;
	}
	if (!bar) {
		bar = [[LeafenServiceBar alloc] initForWindow:window];
		objc_setAssociatedObject(window, &leafenServiceBarKey, bar, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
	}
	[bar start:leafenBarText(start) tip:leafenBarText(services)];
	[bar say:leafenBarText(onWeb) on:bar.onWeb symbol:bar.onWebSymbol];
	[bar put:YES];
}

// ---- Light or dark ----

// leafenWindowTheme draws the window's title bar — its title, its buttons
// and their ground — light or dark. The title bar alone, not the window:
// the page reads the system's light or dark through its window.
void leafenWindowTheme(void *native, bool dark) {
	NSWindow *window = (__bridge NSWindow *)native;
	NSView *bar = [window standardWindowButton:NSWindowCloseButton].superview;
	if (bar.superview && bar.superview != window.contentView.superview) bar = bar.superview;
	bar.appearance = [NSAppearance appearanceNamed:dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
}

// ---- The page's zoom ----

double leafenPageZoomOf(void *native) { return leafenShownPageOf((__bridge NSWindow *)native).pageZoom; }

void leafenPageZoom(void *native, double zoom) {
	WKWebView *page = leafenShownPageOf((__bridge NSWindow *)native);
	if (!page) return;
	if (page.magnification != 1) page.magnification = 1;
	page.pageZoom = zoom;
}

// leafenReloadPast loads the shown page again past what is kept.
void leafenReloadPast(void *native) { [leafenShownPageOf((__bridge NSWindow *)native) reloadFromOrigin]; }

// ---- An editing command for a window's page ----

// leafenEditInFront sends an editing command to a window's page, or, for no
// window, to what has the focus in the app (app_menu_page_darwin.go).
void leafenEditInFront(void *native, const char *command) {
	SEL action = NSSelectorFromString([NSString stringWithUTF8String:command]);
	id page = native ? leafenShownPageOf((__bridge NSWindow *)native) : nil;
	if (native && ![page respondsToSelector:action]) return;
	[NSApp sendAction:action to:page from:nil];
}
