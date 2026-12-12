//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework UserNotifications -framework Foundation
#import <UserNotifications/UserNotifications.h>

// leafenNoticeSettings reads the app's notification settings: 0 while the
// person hasn't answered, 1 allowed, 2 anything else (refused, or no answer
// from the system within five seconds).
static int leafenNoticeSettings(void) {
	dispatch_semaphore_t done = dispatch_semaphore_create(0);
	__block int answer = 2;
	[[UNUserNotificationCenter currentNotificationCenter] getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *settings) {
		if (settings.authorizationStatus == UNAuthorizationStatusNotDetermined) answer = 0;
		else if (settings.authorizationStatus == UNAuthorizationStatusAuthorized) answer = 1;
		dispatch_semaphore_signal(done);
	}];
	if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, 5 * NSEC_PER_SEC)) != 0) return 2;
	return answer;
}
*/
import "C"

import "time"

// systemShowsAppNotices: on a Mac the system's own answer to whether the app
// may show notifications (DesktopNotices.Allowed) is the whole of it.
func systemShowsAppNotices() bool { return true }

// noticesAllowedAfterNo answers an ask the system replied "no" to from the
// app's notification settings, read again every 50 ms while they still say
// the person hasn't answered, for up to a second: with two asks in flight
// at once the system shows one prompt and, when the person allows it,
// replies "no" to one of the asks a moment before its settings say allowed.
// A refusal reads refused at once.
func noticesAllowedAfterNo() bool {
	settings := C.leafenNoticeSettings()
	for reads := 1; settings == 0 && reads < 20; reads++ {
		time.Sleep(50 * time.Millisecond)
		settings = C.leafenNoticeSettings()
	}
	return settings == 1
}
