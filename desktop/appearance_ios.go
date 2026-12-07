//go:build ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework UIKit -framework Foundation
#import <UIKit/UIKit.h>

// The launch screen's color (Launch.xcassets) as the screen shows it now,
// light or dark, into rgb.
static void leafenLaunchBackground(unsigned char *rgb) {
	__block UIColor *shown = nil;
	void (^read)(void) = ^{
		UIColor *named = [UIColor colorNamed:@"LaunchBackground"] ?: UIColor.whiteColor;
		shown = [named resolvedColorWithTraitCollection:UIScreen.mainScreen.traitCollection];
	};
	if (NSThread.isMainThread) read(); else dispatch_sync(dispatch_get_main_queue(), read);
	CGFloat red = 1, green = 1, blue = 1, alpha = 1;
	[shown getRed:&red green:&green blue:&blue alpha:&alpha];
	rgb[0] = (unsigned char)(red * 255 + 0.5);
	rgb[1] = (unsigned char)(green * 255 + 0.5);
	rgb[2] = (unsigned char)(blue * 255 + 0.5);
}
*/
import "C"

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// On a dark page the status bar's text is light, on a light one dark; the
// window's own color is the bar's ground.
func setSystemBars(_ application.RGBA, dark bool) {
	if dark {
		application.IOS.SetStatusBar(`{"style":"light"}`)
		return
	}
	application.IOS.SetStatusBar(`{"style":"dark"}`)
}

// The window's one color stands behind the status bar and the home
// indicator alike.
func setBarEdges(application.RGBA, application.RGBA, bool) {}

// launchWindowBackground is the launch screen's color, which the window
// keeps until the page draws while no page has told it a color yet: an
// unset one is see-through, and the window showed black after the launch
// screen on a first start.
func launchWindowBackground() application.RGBA {
	rgb := [3]C.uchar{}
	C.leafenLaunchBackground((*C.uchar)(unsafe.Pointer(&rgb[0])))
	return application.RGBA{Red: uint8(rgb[0]), Green: uint8(rgb[1]), Blue: uint8(rgb[2]), Alpha: 255}
}
