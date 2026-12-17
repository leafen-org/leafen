//go:build !leafen_noapps

package app

import (
	"bytes"
	"encoding/json"
)

// appCatalogNetwork is what an index entry says it reaches outside: for a
// page plugin its kind, "none", "relay" or "direct"; for an app on the app
// platform the addresses its manifest's network.relay reaches through
// Leafen, which the administrator's review shows before the app installs
// from the list, as it shows a package's read from its file.
type appCatalogNetwork struct {
	Kind  string
	Relay []appCatalogRelayWire
}

// UnmarshalJSON reads either form: a kind's word, or a list of addresses.
func (network *appCatalogNetwork) UnmarshalJSON(data []byte) error {
	if trimmed := bytes.TrimSpace(data); len(trimmed) > 0 && trimmed[0] == '[' {
		return json.Unmarshal(trimmed, &network.Relay)
	}
	return json.Unmarshal(data, &network.Kind)
}

// MarshalJSON writes the form it was read in.
func (network appCatalogNetwork) MarshalJSON() ([]byte, error) {
	if network.Relay != nil {
		return json.Marshal(network.Relay)
	}
	return json.Marshal(network.Kind)
}

// appCatalogServiceReach is an app on the app platform's network as its
// entry offers it: "relay" with the addresses it reaches through Leafen, or
// "none".
func appCatalogServiceReach(network appCatalogNetwork) (string, []appCatalogRelayWire) {
	relay := []appCatalogRelayWire{}
	for _, reach := range network.Relay {
		if reach.URL != "" {
			relay = append(relay, reach)
		}
	}
	if len(relay) == 0 {
		return "none", nil
	}
	return "relay", relay
}
