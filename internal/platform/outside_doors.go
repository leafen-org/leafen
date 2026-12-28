package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/internal/outbound"
)

// The ways out of Leafen a manifest opens beside its relay and its sockets:
// reading any public address (network.web), pages its screen opens in a new
// tab (network.outside), and addresses the administrator gives (settings),
// which a relay entry or a socket names as {{setting:KEY}}.

const (
	// settingAddress is a host and a port, for a socket; settingURL a site's address, for the relay;
	// and settingAddresses a list the administrator adds to (addresses.go).
	settingAddress   = "address"
	settingURL       = "url"
	settingAddresses = "addresses"

	// ownerApp is a credential the administrator gives once for the app;
	// ownerPerson, as where nothing is said, one each person gives.
	ownerApp    = "app"
	ownerPerson = "person"

	maxOutsidePages = 50
)

// socketLogins are how Leafen logs a socket in before the app has it.
var socketLogins = []string{"imap", "smtp"}

// outsidePages is where the screen opens new tabs: anywhere, for true, or
// under the addresses listed.
type outsidePages struct {
	Anywhere bool
	Under    []string
}

func (pages outsidePages) IsZero() bool { return !pages.Anywhere && len(pages.Under) == 0 }

func (pages outsidePages) MarshalJSON() ([]byte, error) {
	if pages.Anywhere {
		return []byte("true"), nil
	}
	return json.Marshal(pages.Under)
}

func (pages *outsidePages) UnmarshalJSON(raw []byte) error {
	read := outsidePages{}
	if json.Unmarshal(raw, &read.Anywhere) != nil && json.Unmarshal(raw, &read.Under) != nil {
		return errors.New(`network.outside must be true, for any address, or a list of them`)
	}
	*pages = read
	return nil
}

func (manifest Manifest) checkOutside() error {
	network := partOf(manifest.Network)
	if len(network.Outside.Under) > maxOutsidePages {
		return fmt.Errorf("network.outside may list at most %d addresses", maxOutsidePages)
	}
	for _, address := range network.Outside.Under {
		read, err := url.Parse(address)
		if err != nil || read.Scheme != "https" || read.Host == "" || read.User != nil || read.RawQuery != "" || read.Fragment != "" || !strings.HasSuffix(address, "/") {
			return fmt.Errorf("network.outside %q must be an https address that ends with a slash: what is under it is opened", address)
		}
	}
	for _, credential := range manifest.Credentials {
		if !slices.Contains([]string{"", ownerPerson, ownerApp}, credential.Owner) {
			return fmt.Errorf(`credentials %q owner must be "person" or "app"`, credential.Key)
		}
	}
	for _, entry := range network.Relay {
		if _, named := outbound.SettingName(entry.URL); named {
			if err := manifest.checkRelaySetting(entry); err != nil {
				return err
			}
		}
		for _, key := range entry.Credentials {
			if credential, _ := manifest.credential(key); credential.Owner == ownerApp {
				return fmt.Errorf("network.relay %q carries credential %q, which the app has for logging a socket in alone (owner app)", entry.URL, key)
			}
		}
	}
	for _, socket := range network.Sockets {
		if err := manifest.checkSocketLogin(socket); err != nil {
			return err
		}
	}
	return nil
}

// checkRelaySetting holds a relay entry at an address the administrator gives to the rules.
func (manifest Manifest) checkRelaySetting(entry relayEntry) error {
	key, _ := outbound.SettingName(entry.URL)
	switch setting := manifest.setting(key); {
	case setting.Key == "":
		return fmt.Errorf("network.relay names setting %q, which settings doesn't declare", key)
	case setting.Type == settingAddresses:
		return fmt.Errorf(`network.relay names setting %q, a list of addresses: leave it out, the list says by itself that the app goes there`, key)
	case setting.Type != settingURL:
		return fmt.Errorf(`network.relay names setting %q, whose type must be "url"`, key)
	case len(entry.OAuth) > 0:
		return fmt.Errorf("network.relay {{setting:%s}} carries no outside login: a login's address is in the manifest", key)
	}
	for _, secret := range entry.Secrets {
		if !outbound.SecretName.MatchString(secret) {
			return fmt.Errorf("network.relay %q secret %q must be UPPER_CASE", entry.URL, secret)
		}
	}
	return nil
}

// checkSocketLogin holds a socket Leafen logs in to the rules: a credential
// with a user and a secret password, over TLS but on the private network.
func (manifest Manifest) checkSocketLogin(socket socketEntry) error {
	if key, named := outbound.SettingName(socket.Host); named && slices.Contains([]string{settingURL, settingAddresses}, manifest.setting(key).Type) {
		return fmt.Errorf(`network.sockets names setting %q, whose type must be "address"`, key)
	}
	for _, key := range socket.Credentials {
		if credential, _ := manifest.credential(key); credential.Owner == ownerApp && socket.Login == "" {
			return fmt.Errorf(`network.sockets %q carries credential %q of the app's own, which only logs in: say how with login, such as "imap"`, socket.Host, key)
		}
	}
	switch {
	case socket.Login == "":
		return nil
	case !slices.Contains(socketLogins, socket.Login):
		return fmt.Errorf("network.sockets %q login must be one of %s", socket.Host, strings.Join(socketLogins, ", "))
	case len(socket.Credentials) == 0:
		return fmt.Errorf("network.sockets %q logs in (login) with one of its credentials, and names none", socket.Host)
	case !socket.TLS && !socket.PrivateNetwork:
		return fmt.Errorf("network.sockets %q sends a password: it takes tls true, but on the private network", socket.Host)
	}
	for _, key := range socket.Credentials {
		credential, _ := manifest.credential(key)
		user, password := false, false
		for _, field := range credential.Fields {
			user, password = user || field.Key == "user", password || field.Key == "password" && field.Secret
		}
		if !user || !password {
			return fmt.Errorf(`credentials %q logs a socket in: its fields are "user", and "password" with "secret": true`, key)
		}
	}
	return nil
}

// checkSettingType holds a setting's kind to the rules: an address has a
// port where none is given, and a site's address none.
func (setting settingPart) checkType() string {
	if setting.Type != settingAddresses && len(setting.Allow) > 0 {
		return fmt.Sprintf(`settings %q has allow, which a list of addresses alone has (type "addresses")`, setting.Key)
	}
	switch setting.Type {
	case settingAddress:
		if setting.DefaultPort < 1 || setting.DefaultPort > 65535 {
			return fmt.Sprintf("settings %q needs a defaultPort 1-65535", setting.Key)
		}
	case settingURL:
		if setting.DefaultPort != 0 {
			return fmt.Sprintf("settings %q is a url, which has its own port: leave defaultPort out", setting.Key)
		}
	case settingAddresses:
		if setting.DefaultPort != 0 {
			return fmt.Sprintf("settings %q is a list of addresses, each with its own port: leave defaultPort out", setting.Key)
		}
		if len(setting.Allow) == 0 || len(slices.Compact(slices.Sorted(slices.Values(setting.Allow)))) != len(setting.Allow) ||
			slices.ContainsFunc(setting.Allow, func(may string) bool { return !slices.Contains(outbound.Mays, may) }) {
			return fmt.Sprintf(`settings %q needs allow, what the app may be let do at an address of the list: "read", "send" and "port", each once`, setting.Key)
		}
	default:
		return fmt.Sprintf(`settings %q type is "address", "url" or "addresses"`, setting.Key)
	}
	return ""
}
