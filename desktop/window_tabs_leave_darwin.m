//go:build darwin && !ios

#import <AppKit/AppKit.h>
#import <CoreServices/CoreServices.h>
#include <stdbool.h>

// Whether the Apple event asking the app to quit now came with the Mac's
// logging out, restarting or shutting down (window_tabs_leave_darwin.go).
bool leafenQuitWithComputer(void) {
	NSAppleEventDescriptor *event = [[NSAppleEventManager sharedAppleEventManager] currentAppleEvent];
	if (!event || event.eventID != kAEQuitApplication) return false;
	OSType reason = [[event attributeDescriptorForKeyword:kAEQuitReason] typeCodeValue];
	return reason == kAELogOut || reason == kAEReallyLogOut || reason == kAEShowRestartDialog || reason == kAERestart
		|| reason == kAEShowShutdownDialog || reason == kAEShutDown;
}
