//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"leafen.org/leafen/internal/app"
)

// Background keeps the app running when its last window closes
// ("백그라운드에서 계속 실행", on
// until turned off): the window hides, the command search's key and icon
// stay, and the app serves its workspace to other devices on; the Dock
// (macOS), the menu bar icon or the tray (Windows) brings it back, and its
// menus' quit ends it. Turned off, closing the last window ends the app.
// While this computer serves — its workspace reached from other devices — it
// says so in the menu bar or tray; it opens at login; and, unless the person
// turned it off, it keeps the computer from sleeping — never the display,
// and on battery only when they say so, as the systems' own "prevent
// sleeping" settings hold on a power adapter only.
type Background struct {
	// mu guards the fields. The main thread takes it too, for the words it
	// draws (shell_words.go currentWords) and as a window closes, so no
	// system service is asked while it is held: macOS took 0.5–0.75 s to
	// say the login item's state, asked under it once, and the main thread
	// stood waiting that long as the command search window's page started
	// (2026-12-07).
	mu      sync.Mutex
	app     *application.App
	window  *application.WebviewWindow
	local   *localServer
	tray    *application.SystemTray
	status  *application.MenuItem
	trayKey string
	menuKey string
	// The app menu's update line while a download goes on (app_menu_bar_darwin.go).
	updateItem *application.MenuItem
	// The Mac's menu items for the page its window shows, and that page's
	// zoom; the main thread's (app_menu_page_darwin.go).
	pageItems []*application.MenuItem
	// pagesItems are those of them the pages alone do.
	pagesItems []*application.MenuItem
	// The app runs its main thread, where the menu is drawn.
	started bool
	// awake is the computer kept from sleeping; awakeMu holds one change of
	// it at a time, asked of the system outside mu (holdAwake).
	awake    keepAwake
	awakeMu  sync.Mutex
	settings backgroundSettings
	language string
	serving  bool
	battery  bool
	asserted bool
	wake     chan struct{}
	// The login item's state as the system last said it, "" before it has;
	// loginItemMu holds one asking at a time, outside mu
	// (background_login_item_desktop.go).
	loginItem       string
	loginItemMu     sync.Mutex
	loginItemAsking atomic.Bool
	// The command search's key: keyMu holds one taking of it at a time;
	// keyRefused says the system gave it to another app
	// (command_search_desktop.go holdKey).
	keyMu      sync.Mutex
	keyRefused bool
}

// The menu bar's and tray's icon (2026-10-27: the mark's picture on a white
// square stood out among the others): the leaf of the mascot's leaf pin, its
// centre vein cut out — on macOS a template the menu bar colors (32 pixels
// for 16 points), as every small one-color mark of the app is the leaf and
// only the app's own icon the girl; on Windows dark on a light taskbar and
// light on a dark one.
var (
	//go:embed build/tray/menu-bar.png
	trayMenuBar []byte
	//go:embed build/tray/light-taskbar.png
	trayLightTaskbar []byte
	//go:embed build/tray/dark-taskbar.png
	trayDarkTaskbar []byte
)

// backgroundSettings are the person's, kept beside the app's local data.
type backgroundSettings struct {
	// Closing the last window hides it rather than ending the app.
	KeepRunning bool `json:"keepRunning"`
	OpenAtLogin bool `json:"openAtLogin"`
	// Keeping the computer awake while it serves, on until turned off: a
	// computer serving other devices that fell asleep would drop them. Only
	// on a power adapter unless AwakeOnBattery, off until turned on.
	KeepAwake      bool `json:"keepAwake"`
	AwakeOnBattery bool `json:"awakeOnBattery"`
	// ⇧⌘K (Ctrl+Shift+K) opens the app's search from anywhere
	// (command_search_desktop.go), on until turned off;
	// the key chosen instead, written as
	// "shift+command+k", none for the default.
	CommandSearch         bool   `json:"commandSearch"`
	CommandSearchShortcut string `json:"commandSearchShortcut"`
	// The Mac's menu bar icon while command search is on, on until turned
	// off.
	MenuBarIcon bool `json:"menuBarIcon"`
}

// BackgroundState is what the window is told: the settings, and what the
// app does now.
type BackgroundState struct {
	backgroundSettings
	// Its workspace is reached from other devices.
	Serving   bool   `json:"serving"`
	Awake     bool   `json:"awake"`
	OnBattery bool   `json:"onBattery"`
	LoginItem string `json:"loginItem"`
	// The system gave the command search's key to another app: command
	// search is still on, its icon and tray open it, and the key is asked
	// for again as the app goes on.
	KeyRefused bool `json:"commandSearchKeyRefused"`
}

func backgroundFile() (string, error) {
	local, err := localDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(local), "background.json"), nil
}

// loadBackgroundSettings reads the saved settings over the defaults, which
// hold only where nothing was saved: the file is written whole at the first
// change, every switch in it, so a new install takes the defaults and a
// saved choice stays as it is — one left at an earlier default (keeping
// awake was off once) can't be told from one the person turned off.
func loadBackgroundSettings() backgroundSettings {
	settings := backgroundSettings{KeepRunning: true, OpenAtLogin: true, KeepAwake: true, CommandSearch: true, MenuBarIcon: true}
	if path, err := backgroundFile(); err == nil {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &settings)
		}
	}
	return settings
}

func (background *Background) save() error {
	path, err := backgroundFile()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(background.settings, "", "  ")
	if err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// start takes the window and the server once the app has them; hidden says,
// once the app has started, whether the system opened it at login.
func (background *Background) start(desktop *application.App, window *application.WebviewWindow, local *localServer, hidden func() bool) {
	background.mu.Lock()
	background.app, background.window, background.local = desktop, window, local
	background.settings = loadBackgroundSettings()
	background.wake = make(chan struct{}, 1)
	background.mu.Unlock()
	leavingServer = local
	background.followLoginItem(window)
	// Closing the window while the app keeps running in the background, or
	// while a page opened in another window is still open (new_window.go),
	// leaves the app running, the window hidden until it is opened again.
	// The app ending closes it, once its page has gone.
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if appEnding() {
			if !pageGone() {
				event.Cancel()
			}
			return
		}
		event.Cancel()
		if background.keepsRunning() || anotherWindowOpen(window) {
			window.Hide()
			return
		}
		// Not kept in the background, closing the window ends the app (the
		// app no longer ends by itself with its last window, which ended it
		// even when that window was only hidden), as ⌘Q does: the window
		// stays until its page has gone (pagesLeaveFirst). Closed at once,
		// it took its page with it, whose going the app then waited for in
		// vain, all of pageLeaveWait — twenty seconds with no window, the
		// app opened again meanwhile showing none.
		go desktop.Quit()
	})
	// The Dock icon pressed with no window of the app's on screen brings its
	// window back; Wails' own answer showed every hidden window, the command
	// search's too.
	desktop.Event.RegisterApplicationEventHook(events.Mac.ApplicationShouldHandleReopen, func(event *application.ApplicationEvent) {
		event.Cancel()
		background.Open()
	})
	// The tray and the window are the main thread's, which runs once the app
	// has started.
	desktop.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		background.mu.Lock()
		background.started = true
		settings := background.settings
		background.mu.Unlock()
		opensHidden := hidden()
		go func() {
			_ = background.holdKey(settings, false)
			followCommandSearchOnceStarted(background.commandSearchOn, !opensHidden)
			background.poke()
		}()
		go background.watch(opensHidden)
	})
}

// keepsRunning says whether the app stays, its window hidden, when its last
// window closes: unless the person turned "백그라운드에서 계속 실행" off.
func (background *Background) keepsRunning() bool {
	background.mu.Lock()
	defer background.mu.Unlock()
	return background.settings.KeepRunning
}

// servesNow reads whether the computer serves other devices now, from its
// server's outside access, for what is shown at once — the "이 컴퓨터"
// line — rather than the last twenty-second step's answer; a change found
// wakes the step for the tray and the rest (2026-11-07: for twenty seconds
// after an address was turned on the line said nothing was served).
func (background *Background) servesNow() bool {
	serving, _ := background.serves()
	background.mu.Lock()
	changed := serving != background.serving
	background.mu.Unlock()
	if changed {
		background.poke()
	}
	return serving
}

// watch follows whether the computer serves, about every twenty seconds and
// whenever something changes, and keeps the tray, the login item and the
// computer's sleep in step. Its first step is at once, a start behind its
// windows too: the menu bar's or tray's icon is there from the start (made
// as the app is ready, at login too), reading as
// serving nothing until the server answers; its Open shows the window,
// which waits for the server on the app's own page as a start in front does,
// rather than leaving the person with neither an icon nor a window until the
// server answers.
func (background *Background) watch(hidden bool) {
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	background.step()
	if hidden {
		// Started behind its window at login: once its server is up, a
		// computer that serves nothing shows the window after all — unless
		// a window was asked forward meanwhile (the icon, the Dock, a link),
		// which stays as the person left it.
		ready, _, _, _ := background.local.current()
		select {
		case <-ready:
		case <-time.After(2 * time.Minute):
		}
		background.step()
		background.mu.Lock()
		serving := background.serving
		background.mu.Unlock()
		if !serving {
			if !appWindowAsked.Load() {
				background.Open()
			}
		}
	}
	for {
		select {
		case <-ticker.C:
		case <-background.wake:
		}
		background.step()
	}
}

func (background *Background) poke() {
	select {
	case background.wake <- struct{}{}:
	default:
	}
}

// serves reads whether the computer serves other devices, from its server's
// outside access; known is false until the server answers (it starts after
// the app) or while its setting can't be read.
func (background *Background) serves() (serving bool, known bool) {
	if background.local == nil {
		return false, false
	}
	background.local.mu.RLock()
	product := background.local.product
	background.local.mu.RUnlock()
	if product == nil {
		return false, false
	}
	serving, err := app.ServesOthers(product)
	return serving, err == nil
}

func (background *Background) step() {
	serving, known := background.serves()
	battery := onBatteryPower()
	background.mu.Lock()
	background.serving, background.battery = serving, battery
	settings, active, language := background.settings, background.serving, background.language
	label := background.statusLabel()
	retake := settings.CommandSearch && background.keyRefused
	background.mu.Unlock()
	if retake {
		background.retakeKey()
	}
	background.mu.Lock()
	refused := settings.CommandSearch && background.keyRefused
	background.mu.Unlock()
	application.InvokeSync(func() {
		background.showTray(trayWanted{serving: active && settings.KeepRunning, label: label, language: language,
			commandSearch: settings.CommandSearch, menuBarIcon: settings.MenuBarIcon || runtime.GOOS != "darwin",
			openAtLogin: settings.OpenAtLogin, keepRunning: settings.KeepRunning, key: commandSearchKeyText(settings), keyRefused: refused})
		background.showMenu(language)
	})
	if settings.OpenAtLogin && known {
		background.followServing(active)
	}
	background.holdAwake(active && settings.KeepAwake && (settings.AwakeOnBattery || !battery))
}

// holdAwake keeps the computer from sleeping, or lets it sleep again, asking
// the system outside mu.
func (background *Background) holdAwake(assert bool) {
	background.awakeMu.Lock()
	defer background.awakeMu.Unlock()
	background.mu.Lock()
	asserted := background.asserted
	background.mu.Unlock()
	if assert == asserted {
		return
	}
	held := false
	if assert {
		held = background.awake.hold("Leafen serves this workspace") == nil
	} else {
		background.awake.release()
	}
	background.mu.Lock()
	background.asserted = held
	background.mu.Unlock()
}

// statusLabel is the tray's line on what the app is doing, in the window's
// language.
func (background *Background) statusLabel() string {
	return wordsFor(background.language).say("tray.serving")
}

// Open brings the window back; asked as the app ends, the app once it has
// started again.
func (background *Background) Open() {
	if startAgainOnceEnded(nil) || background.window == nil {
		return
	}
	window := background.window
	onMain(func() {
		showAppWindow(window)
		bringAppForward()
	})
}

// SetLanguage takes the window's language, for the tray's words, and has the
// services' pages in its tabs go on in another one chosen.
func (background *Background) SetLanguage(language string) {
	background.mu.Lock()
	before := background.language
	background.language = language
	background.mu.Unlock()
	background.poke()
	if before != "" && before != language {
		tellTabsLanguage()
	}
}

// speaks is the window's language, "" till its page has said it.
func (background *Background) speaks() string {
	background.mu.Lock()
	defer background.mu.Unlock()
	return background.language
}

// State says what the settings are and what the app does now.
func (background *Background) State() BackgroundState {
	serving := background.servesNow()
	// What the system said last (loginItem), outside mu.
	loginItem := background.knownLoginItem()
	background.mu.Lock()
	defer background.mu.Unlock()
	return BackgroundState{backgroundSettings: background.settings, Serving: serving,
		Awake: background.asserted, OnBattery: background.battery, LoginItem: loginItem,
		KeyRefused: background.settings.CommandSearch && background.keyRefused}
}

// Set changes the settings; opening at login follows at once.
func (background *Background) Set(settings backgroundSettings) (BackgroundState, error) {
	background.mu.Lock()
	before := background.settings
	background.settings = settings
	err := background.save()
	background.mu.Unlock()
	if err != nil {
		return BackgroundState{}, err
	}
	if before.OpenAtLogin && !settings.OpenAtLogin {
		background.setLoginItem(false)
	}
	chosen := commandSearchKeyText(before) != commandSearchKeyText(settings)
	if before.CommandSearch != settings.CommandSearch || chosen {
		if err := background.holdKey(settings, chosen); err != nil {
			// A key chosen that the system refused is not kept; the one before stays.
			background.mu.Lock()
			background.settings.CommandSearchShortcut = before.CommandSearchShortcut
			background.settings.CommandSearch = before.CommandSearch
			_ = background.save()
			background.mu.Unlock()
			return BackgroundState{}, err
		}
	}
	if before.CommandSearch != settings.CommandSearch {
		followCommandSearch(settings.CommandSearch)
	}
	background.step()
	return background.State(), nil
}

// ServiceShutdown lets the computer sleep again as the app ends.
func (background *Background) ServiceShutdown() error {
	background.holdAwake(false)
	return nil
}
