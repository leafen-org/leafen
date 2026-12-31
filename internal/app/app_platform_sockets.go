//go:build !leafen_noapps

package app

import (
	"errors"
	"slices"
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
// when the run ends — or sooner, as the administrator gives another address, or
// an account one carries is taken back or given anew: a run may go on for its
// hour, and goes by what they set now, not as it was when it began.

// appSettingsPlace is where the administrator sets a page plugin's
// addresses, as a run is told when one isn't set yet.
const appSettingsPlace = "Server admin › Apps › Installed › the app's settings"

// socket answers leafen_socket_open, _write, _read and _close.
func (host *appWorkerHost) socket(name string, payload []byte) ([]byte, error) {
	ctx, done := host.waiting()
	defer done()
	sockets := host.runSockets()
	if name == "leafen_socket_open" {
		entries, err := host.socketEntries()
		if err != nil {
			return nil, err
		}
		sockets.Entries = entries
	}
	return sockets.Call(ctx, name, payload)
}

// runSockets are the run's sockets, carrying the credentials of the person the
// run is for.
func (host *appWorkerHost) runSockets() *outbound.Sockets {
	if host.sockets == nil {
		host.sockets = &outbound.Sockets{Credentials: host.credentialFiller(),
			SettingName: func(key string) string { return appSettingEnglishName(host.manifest, key) },
			Owner:       appSocketsOwner(host.install.ID), Stands: host.socketStands,
			SettingPlace: appSettingsPlace, Record: host.logSocket}
	}
	return host.sockets
}

// socketEntries are the addresses the run's sockets open at now: those its
// approval lists, each one the administrator sets as they set it.
func (host *appWorkerHost) socketEntries() ([]outbound.SocketEntry, error) {
	values, err := loadAppSettingValues(host.app, host.install.ID)
	if err != nil {
		return nil, err
	}
	sockets := appManifestWithSettings(host.manifest, values).Network.Sockets
	entries := make([]outbound.SocketEntry, 0, len(sockets))
	for _, socket := range sockets {
		entries = append(entries, outbound.SocketEntry{Host: socket.Host, Port: socket.Port, TLS: socket.TLS,
			PrivateNetwork: socket.PrivateNetwork, Credentials: socket.Credentials, Setting: socket.Setting, Unset: socket.Unset})
	}
	return entries, nil
}

// socketStands is why a socket may be open no more, nil while it may
// (outbound.Sockets.Stands): its address isn't among the run's now, or a
// credential it carries isn't as it was when the socket took it.
func (host *appWorkerHost) socketStands(to outbound.SocketEntry, credential string) func() error {
	if credential != "" {
		was := host.credentialMark(credential)
		return func() error {
			if host.credentialMark(credential) != was {
				return errors.New("the account the socket goes by was revoked or changed")
			}
			return nil
		}
	}
	return func() error {
		entries, err := host.socketEntries()
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(entries, func(entry outbound.SocketEntry) bool {
			return !entry.Unset && entry.Host == to.Host && entry.Port == to.Port && entry.TLS == to.TLS
		}) {
			return errors.New("the address isn't the app's to reach any more")
		}
		return nil
	}
}

// credentialMark tells what the run's person gave for a credential from the same
// one given anew: what is kept of it, sealed; "" for one it may carry no more.
func (host *appWorkerHost) credentialMark(key string) string {
	enabled, err := appCredentialsEnabled(host.app, host.install.ID)
	// dropped read: unread, it is one that may be carried no more
	if err != nil || !enabled || host.run.Person == nil {
		return ""
	}
	sealed := ""
	// dropped read: unread, it is one that may be carried no more
	_ = host.app.DB().NewQuery(`SELECT [[sealed]] FROM {{leafen_app_person_credentials}}
		WHERE [[install_id]] = {:install} AND [[user_id]] = {:user} AND [[key]] = {:key}`).
		Bind(dbx.Params{"install": host.install.ID, "user": host.run.Person.OwnerID, "key": key}).Row(&sealed)
	return sealed
}

// appSocketsOwner names an app's sockets among those open (outbound.Cut).
func appSocketsOwner(installID string) string { return "plugin:" + installID }

// cutAppSockets ends the sockets of an app's runs that they may open no more, as
// an address or an account is taken back, or given anew.
func cutAppSockets(installID string) {
	outbound.Cut(func(open outbound.Underway) bool {
		return open.Owner == appSocketsOwner(installID) && open.Shut() != nil
	})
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
