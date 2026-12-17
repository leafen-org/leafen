//go:build windows

package main

import (
	"reflect"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The Windows app's window opens the services in itself
// (service_window.go). Its title bar is the app's own, drawn over the
// page's ground before the window's three buttons
// (service_window_windows_frame.go), and the page sits under it.

// plainWindowTitle is the window's title on its start screen.
const plainWindowTitle = "Leafen"

// drawServiceBar has the app window's title bar name the service its page
// shows, with its buttons, or be the plain one for none; on the main
// thread. The window's title — the taskbar's and Alt+Tab's — says the same.
func drawServiceBar(window *application.WebviewWindow, words *ServiceBarWords) {
	title := plainWindowTitle
	if words != nil {
		title = words.Name
	}
	window.SetTitle(title)
	if bar := titleBarOf(window); bar != nil {
		bar.say(words)
	}
}

// matchWindowTheme draws the app window's title bar light or dark as its
// page is, over the page's ground.
func matchWindowTheme(window *application.WebviewWindow, dark bool) {
	if bar := titleBarOf(window); bar != nil {
		bar.theme(dark, windowGround(window))
	}
}

// followWindowPage has the title bar keep up with the window's page: its
// theme from the first, what it shows as the page loads again
// (serviceBarKeptThrough) — followed as each page starts loading
// (new_window_windows.go contentLoading), not as WebView2 says a navigation
// completed, which it says of one the window never went into as well —, a
// visit to a service's page — followed as each page starts loading, and
// again as it has loaded, for a page the web view brought back as it was
// left, which loads nothing — and the page kept under it: a WebView2 made
// anew after its browser process ended comes in over the whole window. The
// window's own keys are answered in its page
// (service_window_windows_keys.go).
func followWindowPage(window *application.WebviewWindow) {
	titleBarWindow = window
	var first sync.Once
	window.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) {
		first.Do(func() { matchLastTheme(window) })
		visit.committed(window, pageAddress(window))
		onMain(func() {
			if bar := titleBarOf(window); bar != nil {
				bar.keepPageUnder(pageNewView)
			}
			answerWindowKeys(window)
		})
	})
}

// serviceShown: the Windows app has no menu bar to keep in step.
func (*Background) serviceShown(bool) {}

// pageServices are what the pages in the Windows app's window ask of the
// app: their right press's menu (text_menu_windows.go). They save a PDF
// through their print window, as in a browser.
func pageServices() []application.Service {
	return []application.Service{application.NewService(&TextMenu{})}
}

// windowGround is the color the window shows around and under its page —
// the page's own background, as it last said it (appearance.go) — which
// Wails keeps with the window's options and offers no way to read
// (v3.1.0: WebviewWindow.options.BackgroundColour, unexported).
func windowGround(window *application.WebviewWindow) rgb {
	ground := rgb{0xff, 0xff, 0xff}
	if window == nil {
		return ground
	}
	colour := reflect.ValueOf(window).Elem().FieldByName("options").FieldByName("BackgroundColour")
	if !colour.IsValid() || colour.Kind() != reflect.Struct {
		return ground
	}
	channel := func(name string) (uint8, bool) {
		field := colour.FieldByName(name)
		if !field.IsValid() || field.Kind() != reflect.Uint8 {
			return 0, false
		}
		return uint8(field.Uint()), true
	}
	red, okRed := channel("Red")
	green, okGreen := channel("Green")
	blue, okBlue := channel("Blue")
	alpha, okAlpha := channel("Alpha")
	if !okRed || !okGreen || !okBlue || !okAlpha || alpha == 0 {
		return ground
	}
	return rgb{red, green, blue}
}
