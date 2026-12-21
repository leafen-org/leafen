//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>

// ---- A page's downloads ----
//
// A page a window shows downloads a file as a page in a browser does: a link
// with download, an address answered as an attachment or as nothing a page
// can show. Wails' web view has no answer for either, so WebKit showed the
// file in place of the page (a text file, a JSON refusal) or did nothing at
// all (a ZIP, a Word file): the drive's and the office's downloads in the
// app's window went nowhere (2026-12-17). Here such a navigation becomes
// WebKit's download, saved where the person picks, as the app's other saves
// ask (files_dialog.go chooseSavePath), the save panel standing over the
// window; while it comes, the file shows its progress where macOS shows a
// download's — in the Finder and the Dock's folder — and can be stopped
// there, and once it is whole the Downloads stack bounces, as Safari's
// downloads do. An answer that refuses (4xx, 5xx) saves nothing.

// What a download's file shows while it comes: the download's progress,
// published on the file.
@interface LeafenDownloadShown : NSObject
@property(nonatomic, strong) NSProgress *shown;
@property(nonatomic, strong) NSProgress *followed;
@property(nonatomic, strong) NSURL *file;
@end

@implementation LeafenDownloadShown
- (void)observeValueForKeyPath:(NSString *)keyPath ofObject:(id)object change:(NSDictionary *)change context:(void *)context {
	NSProgress *from = self.followed;
	self.shown.totalUnitCount = from.totalUnitCount;
	self.shown.completedUnitCount = from.completedUnitCount;
}

- (void)stop {
	if (!self.followed) return;
	[self.followed removeObserver:self forKeyPath:@"completedUnitCount"];
	[self.followed removeObserver:self forKeyPath:@"totalUnitCount"];
	self.followed = nil;
	[self.shown unpublish];
}
@end

@interface LeafenDownloads : NSObject <WKDownloadDelegate>
@end

static LeafenDownloads *leafenDownloads;
static const char leafenDownloadShownKey = 0;

@implementation LeafenDownloads
- (void)download:(WKDownload *)download decideDestinationUsingResponse:(NSURLResponse *)response
		suggestedFilename:(NSString *)suggestedFilename completionHandler:(void (^)(NSURL *destination))completionHandler {
	if ([response isKindOfClass:[NSHTTPURLResponse class]] && ((NSHTTPURLResponse *)response).statusCode >= 400) {
		completionHandler(nil);
		return;
	}
	NSSavePanel *panel = [NSSavePanel savePanel];
	panel.nameFieldStringValue = suggestedFilename.length ? suggestedFilename : @"download";
	panel.canCreateDirectories = YES;
	// A tab opened for the file alone may have closed by now: the window it was in asks.
	NSWindow *window = download.webView.window ?: NSApp.mainWindow;
	void (^chosen)(NSModalResponse) = ^(NSModalResponse answer) {
		NSURL *file = panel.URL;
		if (answer != NSModalResponseOK || !file) {
			completionHandler(nil);
			return;
		}
		// The panel asked whether to replace a file of that name: WebKit
		// writes only where there is none.
		[[NSFileManager defaultManager] removeItemAtURL:file error:nil];
		[self show:download at:file];
		completionHandler(file);
	};
	if (window.visible && !window.attachedSheet) {
		[panel beginSheetModalForWindow:window completionHandler:chosen];
	} else {
		chosen([panel runModal]);
	}
}

// show publishes the download's progress on its file, which the person can
// stop there.
- (void)show:(WKDownload *)download at:(NSURL *)file {
	LeafenDownloadShown *shown = [LeafenDownloadShown new];
	shown.file = file;
	shown.followed = download.progress;
	shown.shown = [[NSProgress alloc] initWithParent:nil userInfo:@{
		NSProgressFileOperationKindKey: NSProgressFileOperationKindDownloading,
		NSProgressFileURLKey: file,
	}];
	shown.shown.kind = NSProgressKindFile;
	shown.shown.totalUnitCount = download.progress.totalUnitCount;
	shown.shown.cancellable = YES;
	__weak WKDownload *weakDownload = download;
	shown.shown.cancellationHandler = ^{
		dispatch_async(dispatch_get_main_queue(), ^{ [weakDownload cancel:nil]; });
	};
	[download.progress addObserver:shown forKeyPath:@"completedUnitCount" options:0 context:NULL];
	[download.progress addObserver:shown forKeyPath:@"totalUnitCount" options:0 context:NULL];
	[shown.shown publish];
	objc_setAssociatedObject(download, &leafenDownloadShownKey, shown, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
}

// ended stops showing the download's progress: a whole file bounces the
// Dock's Downloads stack, one that didn't come whole is taken away.
- (void)ended:(WKDownload *)download whole:(BOOL)whole {
	LeafenDownloadShown *shown = objc_getAssociatedObject(download, &leafenDownloadShownKey);
	if (!shown) return;
	[shown stop];
	objc_setAssociatedObject(download, &leafenDownloadShownKey, nil, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
	if (whole) {
		[[NSDistributedNotificationCenter defaultCenter] postNotificationName:@"com.apple.DownloadFileFinished"
			object:shown.file.URLByResolvingSymlinksInPath.path];
	} else {
		[[NSFileManager defaultManager] removeItemAtURL:shown.file error:nil];
	}
}

- (void)downloadDidFinish:(WKDownload *)download {
	[self ended:download whole:YES];
}

- (void)download:(WKDownload *)download didFailWithError:(NSError *)error resumeData:(NSData *)resumeData {
	[self ended:download whole:NO];
}
@end

// Whether an answer says to save it rather than show it: an attachment.
static BOOL leafenAttachment(NSURLResponse *response) {
	if (![response isKindOfClass:[NSHTTPURLResponse class]]) return NO;
	NSString *disposition = [((NSHTTPURLResponse *)response) valueForHTTPHeaderField:@"Content-Disposition"];
	disposition = [disposition stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceCharacterSet]];
	return disposition && [disposition.lowercaseString hasPrefix:@"attachment"];
}

// The delegate's answer to an answer arriving: an attachment downloads, and so
// does a page's whole address that is nothing a page can show; the rest shows.
static void leafenDecideResponse(id delegate, SEL command, WKWebView *webView, WKNavigationResponse *navigationResponse,
		void (^decisionHandler)(WKNavigationResponsePolicy)) {
	BOOL save = leafenAttachment(navigationResponse.response) || (navigationResponse.forMainFrame && !navigationResponse.canShowMIMEType);
	decisionHandler(save ? WKNavigationResponsePolicyDownload : WKNavigationResponsePolicyAllow);
}

// leafenTakeDownload has the app save a page's download as above.
void leafenTakeDownload(WKDownload *download) { download.delegate = leafenDownloads; }

static void leafenActionBecameDownload(id delegate, SEL command, WKWebView *webView, WKNavigationAction *action, WKDownload *download) {
	leafenTakeDownload(download);
}

static void leafenResponseBecameDownload(id delegate, SEL command, WKWebView *webView, WKNavigationResponse *response,
		WKDownload *download) {
	leafenTakeDownload(download);
}

// leafenAnswerDownloads gives a web view navigation delegate's class the
// answers; WebKit reads which a delegate has when it becomes one. A link with
// download turns into one where the window's delegate decides its navigation
// (new_window_darwin.m).
void leafenAnswerDownloads(Class delegate) {
	if (!delegate) return;
	if (!leafenDownloads) leafenDownloads = [LeafenDownloads new];
	class_addMethod(delegate, @selector(webView:decidePolicyForNavigationResponse:decisionHandler:), (IMP)leafenDecideResponse, "v@:@@@?");
	class_addMethod(delegate, @selector(webView:navigationAction:didBecomeDownload:), (IMP)leafenActionBecameDownload, "v@:@@@");
	class_addMethod(delegate, @selector(webView:navigationResponse:didBecomeDownload:), (IMP)leafenResponseBecameDownload, "v@:@@@");
}
