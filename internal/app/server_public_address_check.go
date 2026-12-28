package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether the address chosen in the settings opens, as every screen that
// makes a link, a QR or an agent's text with it is told in the public
// settings (publicAddressCheck in the runtime config): the screens said the
// server had a public address, and offered a phone its QR, while the
// server's own check had found that nothing opened there (2026-12-22). The
// start settings' address has its own word there (startAddressUnreached).

// publicAddressChecking says it isn't known yet: the check of an address
// just applied, or of one the server started with, is still out, or
// Tailscale hasn't opened its own.
const publicAddressChecking = "checking"

// publicAddressCheck is "" where the address opens as far as the server
// knows, publicAddressChecking until it does, else what its check found
// (serverAddressCheck.Problem).
func publicAddressCheck(app core.App, request *http.Request) string {
	settings := serverTunnelChosen.Load()
	if settings == nil {
		return ""
	}
	tunnel := serverTunnelOf(app)
	tunnel.mu.Lock()
	defer tunnel.mu.Unlock()
	switch settings.Mode {
	case serverTunnelTailscale:
		if settings.TailscaleAddress != "" && tunnel.state != serverTunnelStateOn {
			return publicAddressChecking
		}
	case serverTunnelOwnAddress, serverTunnelToken:
		// Someone came in through it, which the server's own look from inside
		// can miss: a router that doesn't let its own network back in at its
		// outside address, a name only other computers resolve, a company's
		// sign-in in front of it or an issuer only its people's devices trust.
		if tunnel.addressOpened != settings.Address && requestChosenOrigin(request) == settings.Address {
			tunnel.addressOpened = settings.Address
			// The open screens stop saying it leads nowhere (server_settings_follow.go).
			noteServerSettingsChangedSoon(app)
		}
		check := tunnel.addressCheckOf(*settings)
		switch {
		case tunnel.addressOpened == settings.Address:
			return ""
		case check == nil:
			return publicAddressChecking
		case check.Problem == "unreachable" && outwardConnectionsOff():
			// It wasn't asked: the server keeps to its network.
			return ""
		}
		return check.Problem
	}
	return ""
}

// answers says whether this server answers at the address, or may: its
// certificate not standing is no other's answer.
func (check serverAddressCheck) answers() bool {
	return check.Problem != "dns" && check.Problem != "unreachable" && check.Problem != "elsewhere"
}
