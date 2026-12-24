package platform

import (
	"net"
	"strconv"

	"leafen.org/leafen/internal/outbound"
)

// What an app reaches past Leafen, as its review, the administration and a
// catalog's entry show it.

// reachView is a TCP or TLS address an app opens, as the administration and
// a catalog's entry show it, and whether it is on the private network.
type reachView struct {
	URL            string `json:"url"`
	PrivateNetwork bool   `json:"privateNetwork,omitempty"`
	// Setting names the address the administrator sets, for a socket that opens there.
	Setting string `json:"setting,omitempty"`
}

// socketReach are the TCP and TLS addresses an app opens, as its review and
// the administration show them: host and port, or the setting the
// administrator gives the address in.
func (manifest Manifest) socketReach(language string) []reachView {
	views := []reachView{}
	if manifest.Network != nil {
		for _, socket := range manifest.Network.Sockets {
			kind := "tcp://"
			if socket.TLS {
				kind = "tls://"
			}
			view := reachView{URL: kind + net.JoinHostPort(socket.Host, strconv.Itoa(socket.Port)), PrivateNetwork: socket.PrivateNetwork}
			if key, named := outbound.SettingName(socket.Host); named {
				view.URL, view.Setting = kind+key, nameIn(manifest.setting(key).Name, language)
			}
			views = append(views, view)
		}
	}
	return views
}

// CatalogReaches is what else an app reaches past Leafen, and lets in, as a
// catalog's entry names it (leafen app publish) for the review before it is
// installed from the list: its sockets, the credentials it asks people
// for, its outside logins, its screen's own addresses, its webhooks and
// endpoints, what its screen asks the browser for and whether it keeps
// peer connections — with their names in every language, nil for none.
func (manifest Manifest) CatalogReaches() map[string]any {
	reaches := map[string]any{}
	sockets := []map[string]any{}
	for index, view := range manifest.socketReach("") {
		socket := map[string]any{"url": view.URL}
		if view.PrivateNetwork {
			socket["privateNetwork"] = true
		}
		if key, named := outbound.SettingName(manifest.Network.Sockets[index].Host); named {
			socket["setting"] = manifest.setting(key).Name
		}
		sockets = append(sockets, socket)
	}
	credentials := []map[string]string{}
	for _, credential := range manifest.Credentials {
		credentials = append(credentials, credential.Name)
	}
	webhooks := []map[string]string{}
	for _, hook := range manifest.Webhooks {
		name := hook.Name
		if len(name) == 0 {
			name = map[string]string{"en": hook.Key}
		}
		webhooks = append(webhooks, name)
	}
	endpoints := []map[string]any{}
	for _, endpoint := range manifest.Endpoints {
		entry := map[string]any{"name": endpoint.Name}
		if endpoint.Public {
			entry["public"] = true
		}
		endpoints = append(endpoints, entry)
	}
	keep := func(key string, value any, count int) {
		if count > 0 {
			reaches[key] = value
		}
	}
	logins, direct, device := manifest.loginNames(), manifest.directReach(), manifest.deviceAllowed()
	keep("sockets", sockets, len(sockets))
	keep("credentials", credentials, len(credentials))
	keep("logins", logins, len(logins))
	keep("direct", direct, len(direct))
	keep("webhooks", webhooks, len(webhooks))
	keep("endpoints", endpoints, len(endpoints))
	keep("device", device, len(device))
	if manifest.keepsWebRTC() {
		reaches["webrtc"] = true
	}
	if len(reaches) == 0 {
		return nil
	}
	return reaches
}
