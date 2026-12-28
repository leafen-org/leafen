//go:build !ios && !android

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/wailsapp/wails/v3/pkg/application"

	"leafen.org/leafen/internal/app"
	"leafen.org/leafen/internal/platformmount"
	"leafen.org/leafen/web"
)

// localServer is the Leafen server the app runs for itself: the same server
// a Leafen instance runs, with the app's own data, listening only on the
// loopback interface, at the port it had before when it is still free so
// the window keeps what it keeps for its address. It starts behind the
// app's window, which waits for it on the app's own page. A computer's app
// carries it; a phone app runs none and leaves it out of its build, signing
// in to servers elsewhere (its own stand-in answers the window's page).
type localServer struct {
	// While the server is off (a first start not yet chosen, or a terminal of
	// another server), what the window's local profile says (first_run.go).
	idle func() string
	// mu guards the fields below, which a restart replaces.
	mu sync.RWMutex
	// started says the server was asked to start: one never asked has
	// nothing to stop, so the app ends at once.
	started  bool
	ready    chan struct{} // closed once the server answers or couldn't start
	err      error         // why it couldn't, once ready is closed
	product  *pocketbase.PocketBase
	owner    *app.LocalOwner
	listener net.Listener
	done     chan error
	stopping *sync.Once
	URL      string
}

// localServerSettings is what the app remembers of its server beside the
// server's data.
type localServerSettings struct {
	Port int `json:"port"`
}

const localServerSettingsFile = "desktop.json"

// readLocalServerSettings reads them; none where nothing was kept yet.
func readLocalServerSettings(dataDir string) localServerSettings {
	settings := localServerSettings{}
	if raw, err := os.ReadFile(filepath.Join(dataDir, localServerSettingsFile)); err == nil {
		_ = json.Unmarshal(raw, &settings)
	}
	return settings
}

// listenLocal listens on the loopback interface at the port the app had,
// or at one the system chooses, remembered for next time.
func listenLocal(dataDir string) (net.Listener, error) {
	path := filepath.Join(dataDir, localServerSettingsFile)
	settings := readLocalServerSettings(dataDir)
	if settings.Port > 0 && settings.Port < 65536 {
		if listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", settings.Port)); err == nil {
			return listener, nil
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	settings.Port = listener.Addr().(*net.TCPAddr).Port
	if raw, err := json.Marshal(settings); err == nil {
		_ = os.WriteFile(path, raw, 0o600)
	}
	return listener, nil
}

// ownServerBuilt says the app carries a server of its own, which it starts
// when this computer serves (first_run.go).
const ownServerBuilt = true

// ownServerServices are the window's ways into the app's own server: the
// folders its backups go to, starting it again to finish a restore, the
// startup recovery screen and the device owner's sign-in back to it.
func ownServerServices(local *localServer) []application.Service {
	return []application.Service{
		application.NewService(newFolderChooser()),
		application.NewService(&ServerRestarter{local: local}),
		application.NewService(&StartupRecovery{local: local}),
		application.NewService(newDeviceOwner(local)),
	}
}

func newLocalServer() *localServer {
	return &localServer{ready: make(chan struct{}), done: make(chan error, 1), stopping: new(sync.Once)}
}

// launch starts the server behind the caller.
func (local *localServer) launch() {
	local.mu.Lock()
	local.started = true
	local.mu.Unlock()
	go local.start()
}

// start starts the server and marks it ready once it answers, or says why
// it couldn't start.
func (local *localServer) start() {
	local.mu.RLock()
	ready := local.ready
	local.mu.RUnlock()
	err := local.run()
	if err != nil {
		dir, _ := localDataDir()
		reason := app.StartupFailureReason(dir, err)
		if reason == "" {
			reason = "other"
		}
		log.Printf("Leafen's own server couldn't start (%s): %v", reason, err)
	}
	local.mu.Lock()
	local.err = err
	local.mu.Unlock()
	close(ready)
}

// restart ends the server and starts it again on the same data, as a Leafen
// server starts itself again to finish a restore: its start finishes what
// was asked of it. It returns once the new server answers, or why it
// couldn't start.
func (local *localServer) restart() error {
	local.stop()
	local.mu.Lock()
	local.ready, local.done, local.stopping = make(chan struct{}), make(chan error, 1), new(sync.Once)
	local.err, local.product, local.owner, local.listener, local.URL = nil, nil, nil, nil, ""
	local.mu.Unlock()
	local.start()
	local.mu.RLock()
	defer local.mu.RUnlock()
	return local.err
}

// restartToTakeOver starts the server again to finish a standby's takeover,
// the primary's data in place of the app's; the window's page learns of it
// and opens afresh where it can (web/src/lib/restoredPlace.ts).
func (local *localServer) restartToTakeOver() error {
	return local.restart()
}

// current is the server as it is now, for those reading it while a restart
// may replace it.
func (local *localServer) current() (ready chan struct{}, err error, url string, owner *app.LocalOwner) {
	local.mu.RLock()
	defer local.mu.RUnlock()
	return local.ready, local.err, local.URL, local.owner
}

func (local *localServer) run() error {
	dataDir, err := localDataDir()
	if err != nil {
		return err
	}
	log.Printf("Leafen %s starts its own server on %s", app.ReleaseVersion(), dataDir)
	socket, err := listenLocal(dataDir)
	if err != nil {
		return err
	}
	listener := net.Listener(newReopeningListener(socket))
	product := app.NewWithDataDir(dataDir)
	origin := "http://" + listener.Addr().String()
	owner, err := app.EnableLocalOwner(product, origin)
	if err != nil {
		_ = listener.Close()
		return err
	}
	// To finish a standby's takeover the server starts again here, as the
	// window starts it again to finish a restore, the app going on.
	app.RestartsWith(product, local.restartToTakeOver)
	// A screen the server opens for the person — an agent's `leafen setup
	// notion`, or its wait for the Notion token — opens as a link handed to
	// the app does (links.go): the window, signed in, opens it in the
	// browser logged in, where a browser at the plain address isn't.
	owner.ShowsScreens(func(path string) { links.opened(origin + path) })
	// An agent asking to connect is asked about over whichever tab is shown.
	owner.HearsAgents(askAboutAgent)
	// The backup settings, in the browser, choose this computer's folders
	// through the server.
	offerThisComputerFolders(owner)
	product.OnServe().BindFunc(func(event *core.ServeEvent) error {
		event.Listener = listener
		return event.Next()
	})
	// The serve command runs by itself rather than through Execute, which
	// would answer the system's quit signals too: the app answers them, and
	// stop ends the server once.
	if err := product.Bootstrap(); err != nil {
		// What opened lets go of the data, for trying again or a restore.
		_ = product.ClearBootstrap()
		_ = listener.Close()
		return err
	}
	local.mu.Lock()
	local.product, local.owner, local.listener, local.URL = product, owner, listener, origin+"/"
	done := local.done
	local.mu.Unlock()
	product.RootCmd.SetArgs([]string{"serve", "--http", listener.Addr().String(), "--setup-open", "print"})
	go func() { done <- product.RootCmd.Execute() }()
	return local.waitReady(done, origin+"/", 60*time.Second)
}

// Client is the app's own page (localPage): the product's web build and the
// local profile.
func (local *localServer) Client() http.Handler {
	return localPage(web.Dist(), local.profile)
}

// profile is what the local profile says now: the app's server; while it
// isn't set up, the code that opens its first setup and the name to
// suggest; while an earlier version's owner waits for the window to keep a
// sign-in, the capability that signs it in — or whether the server is still
// starting or why it couldn't start.
func (local *localServer) profile() map[string]string {
	body := map[string]string{}
	if local.idle != nil {
		if state := local.idle(); state != "" {
			body["state"] = state
			return body
		}
	}
	ready, _, _, _ := local.current()
	select {
	case <-ready:
		// Read again once ready: a restart may have begun meanwhile.
		if _, err, url, owner := local.current(); err != nil {
			// With why, for the startup recovery screen, and the last
			// backup it may go back to (startup_recovery.go).
			body["error"] = "Leafen couldn't start: " + err.Error()
			if dir, dirErr := localDataDir(); dirErr == nil {
				body["reason"] = app.StartupFailureReason(dir, err)
				if made, ok := app.LastBackup(dir); ok {
					body["backupAt"] = strconv.FormatInt(made.UnixMilli(), 10)
				}
			}
		} else if owner == nil {
			body["state"] = "starting"
		} else {
			local.mu.RLock()
			product := local.product
			local.mu.RUnlock()
			// Whether it is set up is read before the window is told the
			// server: not read yet, it answers starting and the window asks
			// again in a moment, rather than open a set-up server's sign-in.
			code, waiting, err := "", false, error(nil)
			if product != nil {
				if code, err = owner.SetupCode(product); err == nil {
					waiting, err = owner.Waiting(product)
				}
			}
			if err != nil {
				body["state"] = "starting"
			} else {
				body["server"] = strings.TrimSuffix(url, "/")
				if code != "" {
					body["setupCode"] = code
					body["name"] = ownerName()
				}
				if waiting {
					body["capability"] = owner.Capability()
				}
			}
		}
	default:
		// While it brings its data up to date the window says Leafen is
		// updating, not slow to start (app.UpdateStep), and while another
		// program holds that data, that it waits for it (app.StartWaits).
		body["state"] = "starting"
		if app.UpdateStep() != "" {
			body["state"] = "updating"
		} else if app.StartWaits() {
			body["state"] = "waiting"
		}
	}
	return body
}

// waitReady waits until the server answers its health check.
func (local *localServer) waitReady(done chan error, url string, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	client := http.Client{Timeout: 2 * time.Second}
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			done <- err
			return errors.Join(errors.New("the local server stopped while starting"), err)
		default:
		}
		response, err := client.Get(url + "api/leafen/v1/health")
		if err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("the local server didn't start in time")
}

// stop ends the server as a quit signal ends a Leafen server: the product
// settles its documents and work, the HTTP server closes, and its data
// closes last. A server still starting is waited for first.
func (local *localServer) stop() {
	local.mu.RLock()
	stopping, ready, started := local.stopping, local.ready, local.started
	local.mu.RUnlock()
	if !started {
		return
	}
	stopping.Do(func() {
		select {
		case <-ready:
		case <-time.After(70 * time.Second):
			return
		}
		// The app's own readers of its server (the tray, the device owner's
		// sign-in) find none from here on, never one whose data is closing.
		local.mu.Lock()
		product, listener, done := local.product, local.listener, local.done
		local.product = nil
		local.mu.Unlock()
		if product == nil {
			return
		}
		event := new(core.TerminateEvent)
		event.App = product
		_ = product.OnTerminate().Trigger(event, func(event *core.TerminateEvent) error {
			return event.App.ClearBootstrap()
		})
		_ = listener.Close()
		select {
		case <-done:
		case <-time.After(15 * time.Second):
		}
	})
}

// ServerRestarter lets the app's window start the app's own server again,
// as a Leafen server starts itself again to finish a restore.
type ServerRestarter struct {
	local *localServer
}

// Restart starts the server again on the same data and port and returns once
// it answers; the window then opens afresh.
func (restarter *ServerRestarter) Restart() error {
	return restarter.local.restart()
}

// runAppWorker runs this executable as one app's worker, when started so: a
// page plugin's, or the platform's engine child (internal/platformmount).
func runAppWorker(args []string) (int, bool) {
	if len(args) > 0 && args[0] == "app-worker" {
		return app.RunAppWorker(os.Stdin, os.Stdout), true
	}
	return platformmount.RunWorker(args, os.Stdin, os.Stdout)
}

// updateProgressEvery is how often a version whose server brings its data
// up to date tells the update helper so.
const updateProgressEvery = 5 * time.Second

// markHealthyWhenUp says the version came up once the app's own server
// answers, or at once when it runs none; a server that couldn't start says
// the version is broken.
func markHealthyWhenUp(updater *Updater, firstRun *FirstRun, local *localServer) {
	if !firstRun.startsLocal() {
		updater.MarkHealthy()
		return
	}
	ready, _, _, _ := local.current()
	// While the server brings its data up to date, or waits for another
	// program to let go of it, the update helper is told it is still coming
	// up, so a long start isn't taken for a version that doesn't start
	// (update_helper.go).
	tick := time.NewTicker(updateProgressEvery)
	defer tick.Stop()
	for waiting := true; waiting; {
		select {
		case <-ready:
			waiting = false
		case <-tick.C:
			if app.UpdateStep() != "" || app.StartWaits() {
				updater.MarkUpdating()
			}
		}
	}
	if _, err, _, _ := local.current(); err == nil {
		updater.MarkHealthy()
	} else {
		updater.MarkBroken()
	}
}
