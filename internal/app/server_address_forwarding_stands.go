package app

import "net/http"

// An earlier address forwards to the address the server has, so only while
// it has one that lasts. With access from outside turned off, or on a quick
// tunnel, whose address is gone with it, the address it forwarded to is
// dropped too: sent on there, whoever still came by the earlier one — through
// the administrator's own proxy, a kept certificate's port — met an address
// nothing answers at, while the request had reached this server. It is
// answered where it came then, whole, and the forward, kept with its time,
// goes on once another address is chosen (noteCanonicalChange).

// forwardStands says whether a forward's address is the one the server has
// now, by the settings in force; before any are read, it goes on as kept.
func forwardStands(forward addressForward) bool {
	settings := serverTunnelChosen.Load()
	if settings == nil {
		return true
	}
	current := ""
	switch settings.Mode {
	case serverTunnelOwnAddress, serverTunnelToken, serverTunnelTailscale:
		current = chosenServerOrigin()
	}
	if current == "" {
		// None chosen, the start settings' stands where there is one (canonicalOf).
		current = startAddressCanonical(*settings).Origin
	}
	return current != "" && sameAddress(forward.To, current)
}

// answersInPlace says whether a request at the forward's earlier address is
// answered there rather than sent on: an outside program's, an agent's
// (forwardServedInPlace), one of a browser that still sends from there what it
// keeps (address_handoff_sends_first.go), and any while the forward has nowhere
// to go.
func (forward addressForward) answersInPlace(request *http.Request) bool {
	return forwardServedInPlace(request) || sendsFirst(request) || !forwardStands(forward)
}
