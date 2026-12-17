//go:build (darwin && !ios) || windows

package main

import (
	"context"
	"net/url"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The app's one window shows its start screen, whose cards open the
// server's services in this computer's browser, logged in; the small
// "앱 창에서 열기" on a card's corner opens the service in the window itself.
// While the window shows one, what else the app is asked to show — a
// notice pressed in the menu bar, a command search's pick, a leafen: link —
// comes into the same window (windowTakesPlaces), else into the browser. It
// has no tabs: whoever wants several opens them on the web, in their
// browser, from the window's title bar.
//
// The title bar says which service the window shows and holds the window's
// ways out of it, so no service draws a line for them inside its screen:
// back to the start screen to switch service (its nine dots,
// service_bar_icon.go, and "Start screen", its tip "Switch service"), the place shown now opened in
// the browser, signed in ("Open on the web"). The window's page says what it
// shows (ServiceBar, web/src/components/serviceChooser/ServiceWindow.tsx)
// and does what a press asks, as it holds what isn't sent yet; the app
// draws the bar (service_window_darwin.go, service_window_windows.go). On the start screen, at a
// sign-in and in a first setup the title bar is the plain one.
//
// The pages are the window's own page (the packaged client at its own
// address), which keeps its sign-in, its copies and its unsent changes apart
// from the browser's; a service beside them is the server's own page, which
// the window goes to (service_visit.go).

// What the title bar's buttons ask the window's page.
const (
	toServicesEvent = "leafen:to-services"
	openOnWebEvent  = "leafen:open-on-web"
)

// The title bar's buttons.
const (
	barToServices = iota
	barOpenOnWeb
)

// serviceBarKeptThrough is how long the title bar keeps what it says while
// the window's page loads again (a reload, another server's sign-in): a page
// that then says nothing shows no service — a sign-in, a server that
// couldn't start — and the bar goes plain.
const serviceBarKeptThrough = 10 * time.Second

// ServiceBarWords are what the title bar says: the service shown and the
// names of its buttons, in the page's language — the way back's words and
// its tip (Start, Services), and "웹으로 열기" (OnWeb).
type ServiceBarWords struct {
	Name     string `json:"name"`
	Start    string `json:"start"`
	Services string `json:"services"`
	OnWeb    string `json:"onWeb"`
}

// ServiceBar is the window's title bar, as its page tells it.
type ServiceBar struct {
	mu sync.Mutex
	// said counts what the page said, so a wait for it knows it spoke.
	said int
	// shown says a service shows now.
	shown bool
	// waiting is the wait for a page loading again.
	waiting *time.Timer
}

var serviceBar = &ServiceBar{}

// Show names the service the window shows and gives its title bar its
// buttons.
func (bar *ServiceBar) Show(ctx context.Context, words ServiceBarWords) {
	if window := serviceWindowCalling(ctx); window != nil && !visit.visiting() {
		bar.say(true)
		onMain(func() { showBar(window, &words) })
	}
}

// Hide makes the title bar the plain one: the start screen, a sign-in.
func (bar *ServiceBar) Hide(ctx context.Context) {
	if window := serviceWindowCalling(ctx); window != nil && !visit.visiting() {
		bar.say(false)
		onMain(func() { showBar(window, nil) })
	}
}

func (bar *ServiceBar) say(shown bool) {
	bar.mu.Lock()
	bar.said++
	changed := bar.shown != shown
	bar.shown = shown
	if bar.waiting != nil {
		bar.waiting.Stop()
		bar.waiting = nil
	}
	bar.mu.Unlock()
	if changed {
		onMain(func() { desktopBackground.serviceShown(shown) })
	}
}

// showsService says whether the window shows a service now.
func (bar *ServiceBar) showsService() bool {
	bar.mu.Lock()
	defer bar.mu.Unlock()
	return bar.shown
}

// pageLoads waits for the window's page, loading again, to say what it shows
// (serviceBarKeptThrough).
func (bar *ServiceBar) pageLoads(window *application.WebviewWindow) {
	bar.mu.Lock()
	defer bar.mu.Unlock()
	if !bar.shown {
		return
	}
	if bar.waiting != nil {
		bar.waiting.Stop()
	}
	said := bar.said
	bar.waiting = time.AfterFunc(serviceBarKeptThrough, func() {
		bar.mu.Lock()
		silent := bar.said == said
		bar.mu.Unlock()
		if silent {
			bar.say(false)
			onMain(func() { showBar(window, nil) })
		}
	})
}

// serviceWindowCalling is the app's window when its page is the one asking,
// and not the command search's.
func serviceWindowCalling(ctx context.Context) *application.WebviewWindow {
	window := links.appWindow()
	caller, _ := ctx.Value(application.WindowKey).(application.Window)
	if window == nil || caller == nil || caller.ID() != window.ID() {
		return nil
	}
	return window
}

// pressBar takes a press of one of the title bar's buttons: the app's own on
// a visit to a service (service_visit_press.go), else the window's page's.
func pressBar(button int) {
	window := links.appWindow()
	if window != nil && visit.visiting() {
		visit.pressed(window, button)
		return
	}
	switch button {
	case barToServices:
		askWindow(toServicesEvent)
	case barOpenOnWeb:
		askWindow(openOnWebEvent)
	}
}

// showBar draws the title bar — a service's, or the plain one for nil — from
// a copy of its words; on the main thread.
func showBar(window *application.WebviewWindow, words *ServiceBarWords) {
	if words == nil {
		drawServiceBar(window, nil)
		return
	}
	shown := *words
	drawServiceBar(window, &shown)
}

// askWindow asks the app window's page for what a title bar's button or a
// menu's item is.
func askWindow(event string) {
	if window := links.appWindow(); window != nil {
		application.Get().Event.Emit(event, window.Name())
	}
}

// windowTakesPlaces says whether the app's window shows a place the app is
// asked to show — a notice pressed, a command search's pick, a leafen: link
// (links_on_web_desktop.go) — rather than this computer's browser: while it
// is on screen showing a service, one the person opened in it from the start
// screen ("앱 창에서 열기"), it is where they use Leafen then, and the place
// comes there rather than taking them away from it. Closed, in the Dock or
// the taskbar, on its start screen or at a sign-in, it leaves the place to
// the browser, logged in (openNoticePage).
func windowTakesPlaces() bool {
	window := links.appWindow()
	if window == nil || !(serviceBar.showsService() || visit.visiting()) {
		return false
	}
	return window.IsVisible() && !window.IsMinimised()
}

// openInAppWindow has the app's window show a place of a server's — its
// address, on a profile's server, as an account there (user, "" for the one
// used last), a service's place too (service_visit.go) — and says whether
// the window takes it. On a visit, a service of the visit's server is gone
// to at once, and anything else waits for the window's own page to come
// back.
func openInAppWindow(profile, user, address string) bool {
	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || len(address) > maxLinkLength {
		return false
	}
	path := parsed.RequestURI()
	if parsed.Fragment != "" {
		path += "#" + parsed.EscapedFragment()
	}
	place := WindowPlace{Profile: profile, User: user, Path: path}
	if window := links.appWindow(); window != nil && visit.placeAsked(window, &place) {
		showWindowForLink(window)
		return true
	}
	return links.openPlace(place)
}

// setSystemBars draws the app window's title bar light or dark as its page
// is: the page's theme is the person's choice in Leafen, which may not be
// the system's.
func setSystemBars(_ application.RGBA, dark bool) {
	if window := links.appWindow(); window != nil {
		onMain(func() { matchWindowTheme(window, dark) })
	}
}

// matchLastTheme draws the title bar as the page last was, before it has
// drawn (lastWindowBackground).
func matchLastTheme(window *application.WebviewWindow) {
	if ground := lastWindowBackground(); ground.Alpha > 0 {
		dark := int(ground.Red)*299+int(ground.Green)*587+int(ground.Blue)*114 < 128*1000
		onMain(func() { matchWindowTheme(window, dark) })
	}
}
