// Command leafen is Leafen, one program: on a computer the Leafen server,
// running inside the app with the app's own data on the loopback interface,
// and the app's start screen in its window, which opens the services too;
// without a window a server's command line
// (server_command.go) — the Docker image carries that server alone
// (cmd/leafen); on a phone the window alone, signed in to Leafen servers
// elsewhere: a phone app's build carries no server (server.go).
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"leafen.org/leafen/internal/netproxy"
)

// desktopAppName is the app's name to the system: its notifications go by it
// on Windows (notices_allowed_windows.go).
const desktopAppName = "Leafen"

func main() {
	// The server inside runs by its command line (cobra), whose Windows guard
	// ends a program Explorer started — a double-click, the Start menu, the
	// Microsoft Store's app — as a console tool started by mistake, five
	// seconds into the command. The app is a window; the guard stays off.
	cobra.MousetrapHelpText = ""
	// Requests out go by the proxy in force: the person's, set in This
	// computer, else the environment's or the system's.
	netproxy.Install()
	// An app worker is this executable started again for one app's calls
	// (the app platform starts it); it opens no window and no data.
	if code, ok := runAppWorker(os.Args[1:]); ok {
		os.Exit(code)
	}
	// A server's command line, without a window, on the app's own data
	// unless --dir names another: Leafen is one program (server_command.go).
	if code, ok := runServerCommand(os.Args[1:]); ok {
		os.Exit(code)
	}
	// The updater's helper is this executable started again to switch
	// versions once the app has ended (update_helper.go): the Mac app's and
	// the Windows zip's, not a store's app.
	if len(os.Args) > 1 && os.Args[1] == "apply-update" {
		os.Exit(runUpdateHelper(os.Args[2:]))
	}
	// The window's libraries find what they need before any starts
	// (launch_linux.go).
	prepareWindowLibraries()
	if windowStopsHere() {
		os.Exit(1)
	}
	go keepAppImageLauncher()
	// Started while the app on the same data ends, it waits for that one to
	// end and goes on as the app (app_start_again.go).
	waitForAppBefore()
	updater := newUpdater()
	// A newer version made ready earlier starts now, through the helper, as
	// this start was asked: behind its window when opened at login, which
	// macOS tells only once the app has launched (below).
	handOff := updater.ReadyAtStart()
	if handOff && !windowWaitsForLaunch {
		if updater.HandOffAtStart(openedAtLogin()) {
			return
		}
		handOff = false
	}
	local := newLocalServer()
	firstRun := newFirstRun(local)
	local.idle = firstRun.idleState
	notices := newDesktopNotices()
	instance := singleInstance()
	desktop := application.New(application.Options{
		Name:        desktopAppName,
		Description: "Leafen workspace",
		// Its runtime answers the app's own pages alone (app_runtime_guard.go).
		Assets: application.AssetOptions{Handler: local.Client(), Middleware: ownPagesReachApp},
		// The window keeps its sign-ins on other servers through the broker,
		// saves files onto the device through the saver and shows the
		// person's notifications through the notices; it takes the links the
		// app is opened with. Where the app runs its own server, the window
		// also picks folders for its backups, starts it again to finish a
		// restore and signs the device's owner back in to it
		// (ownServerServices).
		Services: append(append([]application.Service{
			application.NewService(newCredentialBroker()),
			application.NewService(newFileSaver()),
			application.NewService(newServerKeys()),
			application.NewService(newSignInReturn()),
			application.NewService(newAppearance()),
			application.NewService(notices),
			application.NewService(links),
			application.NewService(&LocalBrowser{}),
			application.NewService(updater),
			application.NewService(firstRun),
			application.NewService(newCodeScanner()),
			application.NewService(newShareSheet()),
		}, ownServerServices(local)...), append(notices.services(), windowServices()...)...),
		SingleInstance: instance,
		// Closing the window ends the app unless it serves in the
		// background (background_desktop.go), which decides.
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		// Started behind its windows, the app stays out of the front until it
		// shows one (login_launch_windows.go).
		Windows: windowsOptions(),
		// A Linux desktop knows the app's windows by this name, its launcher's
		// (build/linux/org.leafen.app.desktop), and the app stays with its
		// window closed as on a Mac.
		Linux: application.LinuxOptions{DisableQuitOnLastWindowClosed: true, ApplicationID: linuxApplicationID()},
		// An iPhone's or iPad's video plays in its block with its own
		// controls; WebKit there otherwise plays every
		// video only in full screen.
		IOS: application.IOSOptions{
			EnableInlineMediaPlayback: true,
		},
		// Asked to end, the app lets its window's page go first, as a browser
		// does: it writes down what it has not sent (app_leave.go).
		ShouldQuit:   pagesLeaveFirst,
		OnShutdown:   local.stop,
		ErrorHandler: appErrors(local),
	})
	// The app's log goes to its file too, for the startup recovery screen.
	openStartupLog()
	// A window whose web view didn't start ends the app, saying why
	// (webview_start_windows.go).
	watchWebViewStarts(func(err error) {
		reportFatal(err)
		local.stop()
	})
	if err := applyAppProxy(); err != nil {
		log.Printf("network proxy: couldn't apply the one set here: %v", err)
	}
	// A second start has handed its link to the running app and ended in
	// New, before reaching the data; this one is the app for it. Its own
	// server starts when it has data or this computer was chosen to serve; a
	// first start asks first (first_run.go).
	if firstRun.startsLocal() && !handOff {
		firstRun.startLocal()
	}
	if desktopUpdater, ok := any(updater).(interface{ setApp(*application.App) }); ok {
		desktopUpdater.setApp(desktop)
	}
	go updater.Run(context.Background())
	// The version a helper waits on says it came up once its server answers,
	// or at once when it runs no server of its own (a terminal of another, or a
	// first start still choosing).
	go markHealthyWhenUp(updater, firstRun, local)
	// Opened again while it ends, it starts again once it has ended
	// (app_start_again.go).
	startAgainAtEnd(desktop)
	// Opened at login, it starts behind its window (background_desktop.go):
	// Windows says so before the window is made, macOS as the app finishes
	// launching (login_launch_darwin.go). Started so, it stays out of the
	// front until it shows a window.
	watchLoginLaunch()
	// One window: on a computer the app's start screen and its first setup,
	// and the tabs of what is opened there (window_tabs.go); on a phone the
	// pages. A Mac's waits for the app to finish launching,
	// which says whether macOS opened it at login. Where the person chose the
	// pages as the app starts, a start of theirs — not at login, not a new
	// version taking over, the first screen behind them — opens them on the
	// web, the window left hidden on its start screen, which opens them
	// (pages_at_launch.go).
	pagesFirst := func() bool {
		return pagesAtLaunchHides(!handOff && !openedAtLogin() && firstRun.idleState() != "first-run")
	}
	// The window has its own page at its start screen, the row of tabs opening
	// what was open (window_tabs_kept.go); a phone's opens its pages there.
	options := appWindowOptions("/")
	openPagesFirst := !windowWaitsForLaunch && pagesFirst()
	options.Hidden = windowWaitsForLaunch || openedAtLogin() || openPagesFirst
	window := newAppWindow(desktop, options)
	if openPagesFirst {
		askPagesAtLaunch(window)
	}
	// What its page asks to open in a new window or tab goes by the app's
	// rule (new_window.go).
	routeNewWindows(window)
	// It stays inside its screen's work area (window_on_screen.go).
	keepOnScreen(window)
	notices.window = window
	keepWindowPage(window)
	desktop.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		// macOS: the window stays hidden while a new version takes over, and
		// the app goes on as it would have when the helper can't start.
		if handOff {
			if updater.HandOffAtStart(openedAtLogin()) {
				desktop.Quit()
				return
			}
			if firstRun.startsLocal() {
				firstRun.startLocal()
			}
		}
		if windowWaitsForLaunch && !openedAtLogin() {
			if pagesFirst() {
				askPagesAtLaunch(window)
			} else {
				application.InvokeAsync(func() {
					dressForTabs(window)
					window.Show()
				})
			}
		}
	})
	startBackground(desktop, window, local, openedAtLogin)
	if instance != nil {
		links.window = window
	}
	desktop.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, launchedWithLink)
	err := desktop.Run()
	// Windows ends the app when its last window closes without running the
	// shutdown hooks, so the server also ends here; it ends only once.
	local.stop()
	if err != nil {
		log.Fatal(err)
	}
}

// appErrors logs the app's errors and, before one ends the app, tells the
// person why and ends the server.
func appErrors(local *localServer) func(error) {
	return func(err error) {
		log.Print(err)
		var fatal *application.FatalError
		if errors.As(err, &fatal) || webviewRuntimeMissing(err) {
			reportFatal(err)
			local.stop()
		}
	}
}

// webviewRuntimeMissing says whether the error is the window failing on
// Windows for want of the WebView2 runtime, after which the app ends at once.
func webviewRuntimeMissing(err error) bool {
	return strings.Contains(err.Error(), "no webview2 found")
}

// safariUserAgentName ends the Mac app's user agent as Safari's on this Mac
// does. Wails' default end, "wails.io", reads as no browser a video site knows,
// and YouTube's player in the app stayed on its picture, never playing.
func safariUserAgentName() string {
	version := "18.0"
	if plist, err := os.ReadFile("/Applications/Safari.app/Contents/Info.plist"); err == nil {
		text := string(plist)
		if at := strings.Index(text, "<key>CFBundleShortVersionString</key>"); at >= 0 {
			rest := text[at:]
			if start := strings.Index(rest, "<string>"); start >= 0 {
				if end := strings.Index(rest[start:], "</string>"); end > len("<string>") {
					version = strings.TrimSpace(rest[start+len("<string>") : start+end])
				}
			}
		}
	}
	return "Version/" + version + " Safari/605.1.15"
}
