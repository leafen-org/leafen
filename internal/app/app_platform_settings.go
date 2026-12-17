package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/outbound"
)

// Addresses the administrator sets: an
// app that must reach a server each organization has its own of — a mail
// server — declares a setting, and its socket names it as {{setting:KEY}}.
// The approval lists it as an address the administrator sets; the
// administrator gives it when installing or later, and only then does the
// socket open, to that address alone, through the same checks as any other.

const appSettingTypeAddress = "address"

type appManifestSetting struct {
	Key  string            `json:"key"`
	Type string            `json:"type"`
	Name map[string]string `json:"name"`
	Help map[string]string `json:"help,omitempty"`
	// The port an address without one uses.
	DefaultPort int `json:"defaultPort,omitzero"`
}

func appSettingProblems(manifest appManifest, add func(string, ...any)) {
	declared := map[string]appManifestSetting{}
	for _, setting := range manifest.Settings {
		if !appKeyPattern.MatchString(setting.Key) || declared[setting.Key].Key != "" {
			add("settings key %q is invalid or repeated", setting.Key)
		}
		if setting.Type != appSettingTypeAddress {
			add("settings %q type is address", setting.Key)
		}
		if len(setting.Name) == 0 {
			add("settings %q needs a name", setting.Key)
		}
		if setting.DefaultPort < 1 || setting.DefaultPort > 65535 {
			add("settings %q needs a defaultPort 1-65535", setting.Key)
		}
		declared[setting.Key] = setting
	}
	for _, socket := range manifest.Network.Sockets {
		key, named := outbound.SettingName(socket.Host)
		if !named {
			continue
		}
		if declared[key].Key == "" {
			add("network.sockets names setting %q, which settings doesn't declare", key)
		}
		if socket.Port != 0 {
			add("network.sockets with {{setting:%s}} takes its port from the setting; leave port out", key)
		}
	}
}

// loadAppSettingValues reads what the administrator set for an install.
func loadAppSettingValues(app core.App, installID string) (map[string]string, error) {
	rows := []struct {
		Key   string `db:"key"`
		Value string `db:"value"`
	}{}
	err := app.DB().NewQuery(`SELECT [[key]], [[value]] FROM {{leafen_app_setting_values}} WHERE [[install_id]] = {:install}`).
		Bind(dbx.Params{"install": installID}).All(&rows)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	values := map[string]string{}
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	return values, err
}

// appManifestWithSettings gives the install's manifest with each socket
// that names a setting at the address the administrator set — or, while
// none is set, kept with no address and marked so (Unset), which opens
// nowhere: a run asking for it is told the administrator hasn't set it yet
// (app_platform_sockets.go openSocket).
func appManifestWithSettings(manifest appManifest, values map[string]string) appManifest {
	if len(manifest.Settings) == 0 {
		return manifest
	}
	declared := map[string]appManifestSetting{}
	for _, setting := range manifest.Settings {
		declared[setting.Key] = setting
	}
	sockets := make([]appManifestSocket, 0, len(manifest.Network.Sockets))
	for _, socket := range manifest.Network.Sockets {
		key, named := outbound.SettingName(socket.Host)
		if !named {
			sockets = append(sockets, socket)
			continue
		}
		setting, ok := declared[key]
		if !ok {
			continue
		}
		host, port, err := outbound.ParseSettingAddress(values[key], setting.DefaultPort)
		if err != nil {
			sockets = append(sockets, appManifestSocket{Setting: key, TLS: socket.TLS, Unset: true})
			continue
		}
		socket.Host, socket.Port, socket.Setting = host, port, key
		sockets = append(sockets, socket)
	}
	resolved := manifest
	resolved.Network.Sockets = sockets
	return resolved
}
