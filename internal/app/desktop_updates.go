package app

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an agent knows of a newer Leafen, and how it takes it, as a person
// does from the app's band and Server admin → Updates (2026-12-09: an
// agent asked to bring Leafen to its new version found no operation for it
// and told the person to download the app and swap it by hand, while the app
// had the new version downloaded and ready behind its band's "Restart now").
// The desktop app's own updater (desktop/update_agent.go) says where it is —
// a version ready, one downloading, none newer as of its last look, updating
// off, a store's to update, or a place it can't switch in — and applies it:
// restarts into the ready version, as the band's button does, or looks now
// and fetches the newer one. A server in Docker or on its own doesn't update
// itself; it says what its own daily look found and how it is updated there.

// DesktopUpdate is where the desktop app's own updater stands.
type DesktopUpdate struct {
	// ready, downloading, latest, unchecked, off, managed (off by its
	// deployment), store, cannot_switch; applying it, restarting or checking.
	State    string
	Version  string
	Security bool
	Percent  int
	// Where a version that can't be switched to runs: read-only, zip, locked,
	// or by-hand for a Linux app, whose person installs each version.
	Place      string
	CheckedAt  time.Time
	CheckError string
}

// DesktopUpdater is the desktop app's updater as its own server answers for
// it: Read says where it stands; Apply restarts into a version ready, or
// looks for one now, and says what it does.
type DesktopUpdater struct {
	Read  func() DesktopUpdate
	Apply func() DesktopUpdate
}

var desktopUpdater struct {
	sync.Mutex
	updater *DesktopUpdater
}

// UseDesktopUpdater is the desktop app handing its server its updater.
func UseDesktopUpdater(updater DesktopUpdater) {
	desktopUpdater.Lock()
	desktopUpdater.updater = &updater
	desktopUpdater.Unlock()
}

func currentDesktopUpdater() *DesktopUpdater {
	desktopUpdater.Lock()
	defer desktopUpdater.Unlock()
	return desktopUpdater.updater
}

// serverUpdateAnswer is a newer Leafen as leafen_server_version and GET
// /admin/server-version say it, with what to do next (say), and the request
// that applies it where Leafen updates itself (apply).
type serverUpdateAnswer struct {
	State      string `json:"state"`
	Version    string `json:"version,omitempty"`
	Security   bool   `json:"security,omitzero"`
	Percent    int    `json:"percent,omitzero"`
	CheckedAt  string `json:"checkedAt,omitempty"`
	CheckError string `json:"checkError,omitempty"`
	NotesURL   string `json:"notesUrl,omitempty"`
	Say        string `json:"say"`
	Apply      string `json:"apply,omitempty"`
}

const serverUpdateApplyRoute = "POST /admin/server-version/update"

// serverUpdateSays are the words of each state, said to the agent.
var serverUpdateSays = map[string]string{
	"ready": "Leafen %s is downloaded and checked; the app switches to it when it restarts. " +
		"Applying it (apply) restarts the app now, as the band's Restart now does: the window comes back in a few seconds on the same page, " +
		"no one logs in again, and the app puts the old version back by itself if the new one doesn't come up. Then read leafen_server_version again for the version it runs.",
	"downloading": "A newer Leafen is downloading (%d%%); once it is checked it is ready, and applying it then restarts the app into it. Read leafen_server_version again in a minute.",
	"latest":      "This is the newest Leafen, as of the app's last look for updates (checkedAt). Applying it (apply) looks again now.",
	"unchecked":   "The app hasn't looked for updates yet. Applying it (apply) looks now, and fetches a newer version if there is one.",
	"off": "Updating the app by itself is off (Server admin → Updates, Update the Leafen app automatically): the app neither looks for nor fetches a newer version. " +
		"Turning it on is the person's switch there; with it on, the app fetches the newer version and applying it then restarts into it.",
	"managed": "Whoever deployed this app turned its updating off (LEAFEN_DESKTOP_AUTO_UPDATE=off): a new version comes the way they install Leafen.",
	"store":   "This app is the store's to update (the Microsoft Store or the Mac App Store): the store brings a new version itself.",
	"cannot_switch": "Leafen %s is out, but the app can't switch where it runs (%s): a Mac app opened from its disk image or its download place must be moved to Applications and opened again; " +
		"the Windows program run from inside its zip must be extracted and opened from that folder; in a folder its user can't change, the new version is installed by hand from its download page, " +
		"as it always is on Linux (by-hand): the .deb installed over the old one, or the new AppImage in the old one's place.",
	"restarting": "The app is restarting into Leafen %s now; the connection drops for a few seconds. Read leafen_server_version again for the version it runs.",
	"checking":   "The app looked for a newer Leafen now.",
	"newer": "Leafen %s is out (this server's daily look found it). This server doesn't update itself: in Docker, pull the new image and make the container again " +
		"(docker compose pull, then docker compose up -d — the data volume stays); a server run on its own is replaced by the new build. The self-hosting guide's Upgrades says each step.",
	"server_latest":    "This is the newest Leafen this server's daily look knows of (checkedAt). It doesn't update itself: in Docker a new image is pulled and the container made again.",
	"server_unchecked": "This server's daily look for a newer Leafen is off, so it can't tell whether one is out. It doesn't update itself: in Docker a new image is pulled and the container made again.",
}

// readServerUpdate is where Leafen's newer version stands for this server.
func readServerUpdate(app core.App) serverUpdateAnswer {
	if updater := currentDesktopUpdater(); updater != nil && updater.Read != nil {
		return desktopUpdateAnswer(updater.Read())
	}
	settings, err := loadAdministratorSettings(app)
	if err != nil {
		return serverUpdateAnswer{State: "unchecked", CheckError: "the server's update settings weren't read: " + err.Error(),
			Say: serverUpdateSays["server_unchecked"]}
	}
	enabled := settings.UpdateCheckEnabled
	update := projectAdministratorUpdateSettings(app, settings)
	answer := serverUpdateAnswer{CheckedAt: update.CheckedAt, NotesURL: update.NotesURL}
	switch {
	case update.Newer:
		answer.State, answer.Version, answer.Security = "newer", update.LatestVersion, update.Security
		answer.Say = fmt.Sprintf(serverUpdateSays["newer"], update.LatestVersion)
	case !enabled || update.EnvironmentDisabled:
		answer.State, answer.Say = "unchecked", serverUpdateSays["server_unchecked"]
	default:
		answer.State, answer.Say = "latest", serverUpdateSays["server_latest"]
	}
	return answer
}

// desktopUpdateAnswer says where the desktop app's updater stands.
func desktopUpdateAnswer(update DesktopUpdate) serverUpdateAnswer {
	answer := serverUpdateAnswer{State: update.State, Version: update.Version, Security: update.Security,
		Percent: update.Percent, CheckError: update.CheckError}
	if !update.CheckedAt.IsZero() {
		answer.CheckedAt = update.CheckedAt.UTC().Format(time.RFC3339)
	}
	switch update.State {
	case "ready", "restarting":
		answer.Say = fmt.Sprintf(serverUpdateSays[update.State], update.Version)
	case "downloading":
		answer.Say = fmt.Sprintf(serverUpdateSays[update.State], update.Percent)
	case "cannot_switch":
		answer.Say = fmt.Sprintf(serverUpdateSays[update.State], update.Version, update.Place)
	default:
		answer.Say = serverUpdateSays[update.State]
	}
	switch update.State {
	case "ready", "latest", "unchecked":
		answer.Apply = serverUpdateApplyRoute
	}
	return answer
}

// registerServerUpdateRoute is applying the newer version where Leafen updates
// itself: the desktop app restarts into the version it has ready (after this
// answer, so the agent hears it), or looks for one now; elsewhere it says how
// this server is updated.
func registerServerUpdateRoute(event *core.ServeEvent) {
	event.Router.POST(apiRoot+"/admin/server-version/update", updateServerVersionUpgrade)
}

// updateServerVersionUpgrade is named so leafen_operations finds it by
// "update", "upgrade", "server" or "version".
func updateServerVersionUpgrade(request *core.RequestEvent) error {
	if !authorizeAdministratorRequest(request) {
		return nil
	}
	updater := currentDesktopUpdater()
	if updater == nil || updater.Apply == nil {
		return request.JSON(http.StatusOK, readServerUpdate(request.App))
	}
	return request.JSON(http.StatusOK, desktopUpdateAnswer(updater.Apply()))
}
