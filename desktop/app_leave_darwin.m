//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <CoreServices/CoreServices.h>
#include <stdbool.h>

// Whether the Apple event asking the app to quit now came with the Mac's
// logging out, restarting or shutting down (app_leave_darwin.go).
bool leafenQuitWithComputer(void) {
	NSAppleEventDescriptor *event = [[NSAppleEventManager sharedAppleEventManager] currentAppleEvent];
	if (!event || event.eventID != kAEQuitApplication) return false;
	OSType reason = [[event attributeDescriptorForKeyword:kAEQuitReason] typeCodeValue];
	return reason == kAELogOut || reason == kAEReallyLogOut || reason == kAEShowRestartDialog || reason == kAERestart
		|| reason == kAEShowShutdownDialog || reason == kAEShutDown;
}


// Keeps the app from App Nap while the window's page goes (app_leave_darwin.go
// pagesGoing), on the main thread.
static id leafenGoingActivity = nil;
static int leafenGoingPages = 0;

// Whether the app is taking the window's page away itself (pagesGoing): its
// leaving asks nothing (leave_ask_darwin.m); on the main thread.
bool leafenPagesAreGoing(void) { return leafenGoingPages > 0; }

void leafenPagesGoing(bool going) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (going) {
			if (leafenGoingPages++ == 0) {
				leafenGoingActivity = [[NSProcessInfo processInfo] beginActivityWithOptions:NSActivityUserInitiatedAllowingIdleSystemSleep
					reason:@"Pages writing down what they hold as they close"];
			}
		} else if (leafenGoingPages > 0 && --leafenGoingPages == 0 && leafenGoingActivity != nil) {
			[[NSProcessInfo processInfo] endActivity:leafenGoingActivity];
			leafenGoingActivity = nil;
		}
	});
}
