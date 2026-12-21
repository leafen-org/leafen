package app

import "leafen.org/leafen/internal/outbound"

// A server whose address is read on the way — plain http on the open
// internet (outbound.InTheClear) — is kept out of the messenger's channels
// and direct messages shared with other organizations' servers, which
// refuse it as it refuses them: an agent asking how remote access stands is
// told so, with the one step, an https address of Leafen's own.

// withPlainAddressNote adds to an answer what an address read on the way
// keeps the server from, if it is one; screen names the remote access
// screen in the person's language.
func withPlainAddressNote(instructions, address, screen string) string {
	if !outbound.InTheClear(address) {
		return instructions
	}
	return instructions + " Its address " + address + " is plain http on the open internet, where what servers send each other would be " +
		"read on the way: the messenger shares no channel or direct message with other organizations' servers while it is. The one step is an " +
		"https address of Leafen's own — this tool with tailscale, or a quick tunnel in " + screen + " —, with no DNS or certificate to set."
}

// serverAddressInTheClear is the address the server is at, as the messenger
// gives it to other servers, where it is read on the way; "" where it isn't:
// the remote access screen says what it keeps the server from.
func serverAddressInTheClear() string {
	if published := configuredPublicOrigin(); outbound.InTheClear(published) {
		return published
	}
	return ""
}
