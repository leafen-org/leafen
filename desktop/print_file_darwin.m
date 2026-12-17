//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <CoreText/CoreText.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <objc/runtime.h>
#import <objc/message.h>

// ---- A PDF export saved straight to a file ----
//
// The Mac app saves a page's PDF export as a file, asking only where to put
// it, with WebKit's own print operation, saved to
// the chosen file with no print panel (print_file_darwin.go): the page
// chooses the file, arms its web view with the sheets' titles and calls
// print() on the printable export's frame, and the answer to that print()
// (web_view_darwin.m) runs this job in place of the panel.
//
// The sheets are set as the server's PDF export sets them: an inch of margin all
// round, and at the foot of each the title of the page printed on it, its
// first letter 0.375in in from the paper's left, and the sheet's number
// ending 0.375in in from its right, both in 10px gray type, a title too long
// for the line going on in lines above it and the number centered on them.
// Chrome draws that foot from the document's own page margin boxes, which
// WebKit doesn't draw, so here the app draws it, as the server's margin boxes
// set it (workspace_export_print_sheets.go), in the band WebKit leaves for a
// foot under each sheet (WKUIDelegatePrivate's footer height and drawing):
// the band is the whole bottom inch, and the foot is drawn outside its side
// margins too.

extern void leafenPdfFileChosen(long token, char *path);

// What WebKit asks a web view's delegate about a sheet's foot; private, as
// the print answer's own calls are.
@interface WKWebView (LeafenPrintFile)
- (NSPrintOperation *)_printOperationWithPrintInfo:(NSPrintInfo *)printInfo forFrame:(id)frame;
@end

static const CGFloat leafenInch = 72;

@interface LeafenPdfJob : NSObject
@property(nonatomic, strong) NSURL *url;
@property(nonatomic) NSSize paper;
@property(nonatomic, copy) NSArray<NSString *> *titles;
@property(nonatomic, copy) NSArray<NSNumber *> *sheets;
// 0 armed, 1 printing, 2 done.
@property(nonatomic) int state;
@property(nonatomic, copy) NSString *failure;
@property(nonatomic, strong) NSPrintOperation *operation;
@property(nonatomic, copy) void (^done)(void);
@property(nonatomic) BOOL backgrounds;
@end
@implementation LeafenPdfJob
@end

// The jobs by the web view they print, which they don't keep alive.
static NSMapTable<WKWebView *, LeafenPdfJob *> *leafenPdfJobs;

static WKWebView *leafenPdfWebViewOf(void *window) {
	NSWindow *native = (__bridge NSWindow *)window;
	SEL webView = NSSelectorFromString(@"webView");
	if (![native respondsToSelector:webView]) return nil;
	id view = ((id (*)(id, SEL))objc_msgSend)(native, webView);
	return [view isKindOfClass:[WKWebView class]] ? view : nil;
}

// leafenPdfChoose asks where to save the file, over the window the page shows
// in, and tells the app the path chosen, or none.
void leafenPdfChoose(void *window, const char *name, long token) {
	NSWindow *native = (__bridge NSWindow *)window;
	NSWindow *shown = leafenPdfWebViewOf(window).window ?: native;
	NSSavePanel *panel = [NSSavePanel savePanel];
	panel.nameFieldStringValue = name ? [NSString stringWithUTF8String:name] : @"";
	panel.allowedContentTypes = @[UTTypePDF];
	panel.canCreateDirectories = YES;
	void (^answer)(NSModalResponse) = ^(NSModalResponse response) {
		NSURL *url = response == NSModalResponseOK ? panel.URL : nil;
		leafenPdfFileChosen(token, url ? (char *)url.fileSystemRepresentation : NULL);
	};
	if (shown.isVisible && !shown.attachedSheet) {
		[panel beginSheetModalForWindow:shown completionHandler:answer];
	} else {
		answer([panel runModal]);
	}
}

// leafenPdfArm makes the window's next print() save its frame to the file at
// path on paper of that size (in points): sheets says which of titles each
// sheet carries at its foot, in order, the last again for any after.
bool leafenPdfArm(void *window, const char *path, double width, double height, const char *sheets) {
	WKWebView *webView = leafenPdfWebViewOf(window);
	if (!webView || !path || width <= 2 * leafenInch || height <= 2 * leafenInch) return false;
	NSData *data = sheets ? [NSData dataWithBytes:sheets length:strlen(sheets)] : nil;
	NSDictionary *spec = data ? [NSJSONSerialization JSONObjectWithData:data options:0 error:nil] : nil;
	if (![spec isKindOfClass:[NSDictionary class]]) return false;
	NSArray *titles = spec[@"titles"], *order = spec[@"sheets"];
	if (![titles isKindOfClass:[NSArray class]] || ![order isKindOfClass:[NSArray class]]) return false;
	if (!leafenPdfJobs) leafenPdfJobs = [NSMapTable weakToStrongObjectsMapTable];
	LeafenPdfJob *job = [LeafenPdfJob new];
	job.url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
	job.paper = NSMakeSize(width, height);
	job.titles = titles;
	job.sheets = order;
	[leafenPdfJobs setObject:job forKey:webView];
	return true;
}

// leafenPdfTake answers how the window's job went — state 2 done, with what
// failed or "" if it saved; 1 still printing; 0 never printed — and forgets
// it unless it is still printing. The answer is the caller's to free.
char *leafenPdfTake(void *window, int *state) {
	WKWebView *webView = leafenPdfWebViewOf(window);
	LeafenPdfJob *job = webView ? [leafenPdfJobs objectForKey:webView] : nil;
	*state = job ? job.state : 0;
	if (job && job.state != 1) [leafenPdfJobs removeObjectForKey:webView];
	return strdup(job.state == 2 ? (job.failure ?: @"").UTF8String : "");
}

static void leafenPdfFinish(LeafenPdfJob *job, WKWebView *webView, NSString *failure) {
	if (@available(macOS 13.3, *)) {
		if (webView) webView.configuration.preferences.shouldPrintBackgrounds = job.backgrounds;
	}
	job.operation = nil;
	job.failure = failure ?: @"";
	job.state = 2;
	void (^done)(void) = job.done;
	job.done = nil;
	if (done) done();
}

@interface LeafenPdfEnd : NSObject
@property(nonatomic, strong) LeafenPdfJob *job;
@property(nonatomic, weak) WKWebView *webView;
@end
@implementation LeafenPdfEnd
- (void)printOperationDidRun:(NSPrintOperation *)operation success:(BOOL)success contextInfo:(void *)info {
	// AppKit ends a modal print on a thread of its own.
	dispatch_async(dispatch_get_main_queue(), ^{
		leafenPdfFinish(self.job, self.webView, success ? nil : @"The PDF couldn't be saved.");
		objc_setAssociatedObject(self.job, @selector(printOperationDidRun:success:contextInfo:), nil, OBJC_ASSOCIATION_RETAIN);
	});
}
@end

// leafenPrintToFile runs the web view's armed job for a print() of one of
// its frames, and calls done once the file is written or the print failed;
// NO when none is armed, and the print panel opens as before.
BOOL leafenPrintToFile(WKWebView *webView, id frame, void (^done)(void)) {
	LeafenPdfJob *job = [leafenPdfJobs objectForKey:webView];
	if (!job || job.state != 0) return NO;
	job.state = 1;
	job.done = done;
	NSWindow *window = webView.window;
	NSPrintInfo *info = [[NSPrintInfo sharedPrintInfo] copy];
	info.paperSize = job.paper;
	info.orientation = NSPaperOrientationPortrait;
	info.scalingFactor = 1;
	info.horizontallyCentered = NO;
	info.verticallyCentered = NO;
	info.topMargin = leafenInch;
	info.leftMargin = leafenInch;
	info.rightMargin = leafenInch;
	// WebKit adds the foot's band (leafenPdfFootHeight) to the bottom margin.
	info.bottomMargin = 0;
	info.jobDisposition = NSPrintSaveJob;
	info.dictionary[NSPrintJobSavingURL] = job.url;
	NSPrintOperation *operation = nil;
	if (frame && [webView respondsToSelector:@selector(_printOperationWithPrintInfo:forFrame:)]) {
		operation = [webView _printOperationWithPrintInfo:info forFrame:frame];
	} else if (!frame) {
		operation = [webView printOperationWithPrintInfo:info];
	}
	if (!operation || !window) {
		leafenPdfFinish(job, webView, @"The PDF couldn't be made in this window.");
		return YES;
	}
	operation.showsPrintPanel = NO;
	operation.showsProgressPanel = NO;
	operation.jobTitle = job.titles.firstObject ?: @"";
	// The web view's printing view starts with no size, which the operation refuses.
	operation.view.frame = webView.bounds;
	job.operation = operation;
	// Colours and backgrounds print as the page shows them.
	if (@available(macOS 13.3, *)) {
		job.backgrounds = webView.configuration.preferences.shouldPrintBackgrounds;
		webView.configuration.preferences.shouldPrintBackgrounds = YES;
	}
	LeafenPdfEnd *end = [LeafenPdfEnd new];
	end.job = job;
	end.webView = webView;
	objc_setAssociatedObject(job, @selector(printOperationDidRun:success:contextInfo:), end, OBJC_ASSOCIATION_RETAIN);
	[operation runOperationModalForWindow:window delegate:end
		didRunSelector:@selector(printOperationDidRun:success:contextInfo:) contextInfo:NULL];
	return YES;
}

// ---- The sheets' foot ----

static LeafenPdfJob *leafenPrintingJob(WKWebView *webView) {
	LeafenPdfJob *job = webView ? [leafenPdfJobs objectForKey:webView] : nil;
	return job.state == 1 && job.operation ? job : nil;
}

// The band under each sheet WebKit leaves for its foot: the bottom inch.
static CGFloat leafenPdfFootHeight(id delegate, SEL command, WKWebView *webView) {
	return leafenPrintingJob(webView) ? leafenInch : 0;
}

// The foot's type: 10px gray Helvetica, Korean in the Mac's fallback
// (7.5pt, a pixel printing at 0.75pt).
static NSAttributedString *leafenFootText(NSString *text) {
	CTFontRef font = CTFontCreateWithName(CFSTR("Helvetica"), 7.5, NULL);
	CGColorRef gray = CGColorCreateSRGB(0x88 / 255.0, 0x88 / 255.0, 0x88 / 255.0, 1);
	NSAttributedString *said = [[NSAttributedString alloc] initWithString:text
		attributes:@{(id)kCTFontAttributeName: (__bridge id)font, (id)kCTForegroundColorAttributeName: (__bridge id)gray}];
	CGColorRelease(gray);
	CFRelease(font);
	return said;
}

// leafenFootLines breaks text into lines no wider than width.
static NSArray *leafenFootLines(NSString *text, CGFloat width) {
	NSAttributedString *said = leafenFootText(text);
	CTTypesetterRef setter = CTTypesetterCreateWithAttributedString((CFAttributedStringRef)said);
	NSMutableArray *lines = [NSMutableArray array];
	for (CFIndex at = 0; at < (CFIndex)said.length;) {
		CFIndex length = CTTypesetterSuggestLineBreak(setter, at, MAX(width, 1));
		if (length <= 0) length = 1;
		CTLineRef line = CTTypesetterCreateLine(setter, CFRangeMake(at, length));
		[lines addObject:(__bridge_transfer id)line];
		at += length;
	}
	CFRelease(setter);
	return lines;
}

// The foot of the sheet being printed: its title on the left, its number on
// the right, measured from the paper's edges; WebKit clips the band to the
// sheet's side margins, which the foot runs past, so it starts unclipped.
// A title's last line sits where a one-line title does and the lines before
// it above, 15px apart for Korean, Chinese or Japanese and 11px for any
// other, as the server's margin boxes set them; the number is centered on
// them, and the title runs up to it.
static void leafenPdfDrawFoot(id delegate, SEL command, WKWebView *webView, CGRect rect, NSString *title, NSURL *url) {
	LeafenPdfJob *job = leafenPrintingJob(webView);
	CGContextRef context = NSGraphicsContext.currentContext.CGContext;
	if (!job || !context) return;
	NSInteger sheet = MAX(job.operation.currentPage, 1);
	NSInteger which = job.sheets.count ? [job.sheets[MIN((NSUInteger)sheet, job.sheets.count) - 1] integerValue] : 0;
	NSString *named = which >= 0 && (NSUInteger)which < job.titles.count ? job.titles[which] : job.titles.firstObject;
	BOOL tall = [named rangeOfString:@"[\\p{Hangul}\\p{Han}\\p{Hiragana}\\p{Katakana}]"
		options:NSRegularExpressionSearch].location != NSNotFound;
	CGFloat pitch = tall ? 11.25 : 8.25;
	CGFloat side = 0.375 * leafenInch, width = job.paper.width;
	CGFloat baseline = 0.44 * leafenInch - (tall ? 0 : 1.5);
	NSAttributedString *said = leafenFootText([NSString stringWithFormat:@"%ld", (long)sheet]);
	CTLineRef number = CTLineCreateWithAttributedString((CFAttributedStringRef)said);
	CGFloat drawn = CTLineGetTypographicBounds(number, NULL, NULL, NULL);
	NSArray *lines = leafenFootLines(named ?: @"", width - 2 * side - drawn - 1);
	CGContextSaveGState(context);
	CGContextResetClip(context);
	CGContextSetTextMatrix(context, CGAffineTransformIdentity);
	for (NSUInteger index = 0; index < lines.count; index++) {
		CGContextSetTextPosition(context, side, baseline + pitch * (lines.count - 1 - index));
		CTLineDraw((__bridge CTLineRef)lines[index], context);
	}
	CGContextSetTextPosition(context, width - side - drawn, baseline + pitch * (MAX(lines.count, 1) - 1) / 2);
	CTLineDraw(number, context);
	CGContextRestoreGState(context);
	CFRelease(number);
}

// leafenAnswerPrintFeet gives a web view delegate's class the foot's answers;
// WebKit reads which answers a delegate has when it becomes one.
void leafenAnswerPrintFeet(Class delegate) {
	if (!delegate) return;
	class_addMethod(delegate, NSSelectorFromString(@"_webViewFooterHeight:"), (IMP)leafenPdfFootHeight, "d@:@");
	class_addMethod(delegate, NSSelectorFromString(@"_webView:drawFooterInRect:forPageWithTitle:URL:"), (IMP)leafenPdfDrawFoot,
		"v@:@{CGRect={CGPoint=dd}{CGSize=dd}}@@");
}
