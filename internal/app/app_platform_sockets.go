//go:build !leafen_noapps

package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"leafen.org/leafen/internal/outbound"
)

// Sockets (docs/app-platform.md 12, T7): a worker reaches a TCP or TLS
// address its manifest's network.sockets lists — and so the administrator
// approved — through Leafen, by the boundary the app platform's apps keep
// too (internal/outbound): where the name resolves is checked as the relay
// checks it (public only unless the entry was approved for the private
// network, never loopback, link-local, metadata or Leafen's own port), the
// person's credentials are filled in and masked coming back, and each
// connection is recorded: where, the bytes each way and how long. The worker
// reads and writes bytes through host functions, and a run's sockets close
// when the run ends.

// appSettingsPlace is where the administrator sets a page plugin's
// addresses, as a run is told when one isn't set yet.
const appSettingsPlace = "Server admin › Apps › Installed › the app's settings"

// socket answers leafen_socket_open, _write, _read and _close.
func (host *appWorkerHost) socket(name string, payload []byte) ([]byte, error) {
	ctx, done := host.waiting()
	defer done()
	return host.runSockets().Call(ctx, name, payload)
}

// runSockets are the run's sockets: at the addresses its approval lists,
// each one the administrator sets as they set it, carrying the credentials
// of the person the run is for.
func (host *appWorkerHost) runSockets() *outbound.Sockets {
	if host.sockets == nil {
		entries := make([]outbound.SocketEntry, 0, len(host.manifest.Network.Sockets))
		for _, socket := range host.manifest.Network.Sockets {
			entries = append(entries, outbound.SocketEntry{Host: socket.Host, Port: socket.Port, TLS: socket.TLS,
				PrivateNetwork: socket.PrivateNetwork, Credentials: socket.Credentials, Setting: socket.Setting, Unset: socket.Unset})
		}
		host.sockets = &outbound.Sockets{Entries: entries, Credentials: host.credentialFiller(),
			SettingName:  func(key string) string { return appSettingEnglishName(host.manifest, key) },
			SettingPlace: appSettingsPlace, Record: host.logSocket}
	}
	return host.sockets
}

// appSettingEnglishName is a setting's name as a worker's messages say it,
// in English, else its key.
func appSettingEnglishName(manifest appManifest, key string) string {
	for _, setting := range manifest.Settings {
		if setting.Key == key {
			if name := appEnglish(setting.Name); name != "" {
				return name
			}
		}
	}
	return key
}

// closeSockets ends what a run left open.
func (host *appWorkerHost) closeSockets() {
	if host.sockets != nil {
		host.sockets.CloseAll()
	}
}

func (host *appWorkerHost) logSocket(record outbound.SocketRecord) {
	_, _ = host.app.DB().Insert(appRelayLogTable, dbx.Params{
		"install_id": host.install.ID, "person_id": host.run.Subject, "method": "SOCKET", "host": record.Address, "path": "",
		"status": 0, "outcome": appOneLine(record.Outcome, 60), "request_bytes": record.Sent, "request_type": "",
		"response_bytes": record.Received, "duration_ms": time.Since(record.Opened).Milliseconds(), "created": record.Opened.UnixMilli(),
	}).Execute()
}
