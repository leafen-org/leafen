//go:build darwin && !ios

#import <AppKit/AppKit.h>
extern void leafenComputerWillSleep(void);

// Hears the Mac's notice that it goes to sleep, on the main thread, and holds
// the sleep while the app tells the servers (computer_sleep_darwin.go): the
// Mac goes to sleep once every observer has returned.
void leafenWatchComputerSleep(void) {
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		[[[NSWorkspace sharedWorkspace] notificationCenter] addObserverForName:NSWorkspaceWillSleepNotification
			object:nil queue:nil usingBlock:^(NSNotification *notification) {
				leafenComputerWillSleep();
			}];
	});
}
