package app

import (
	"errors"
	"net/http"

	"leafen.org/leafen/internal/outbound"
)

// An address the server reads, or sends to, as someone gave it is a public one
// alone, and its host's name says nothing of the server's own network
// (outbound.GivenNames): a link's preview, a picture or a PDF on another site, a
// file for an agent or an upload or that an import read of, a service someone
// connects, a webhook, an SSO connection's sign-in provider, the server someone
// from outside moves a workspace to (workspace_move_reach.go). One written out in
// numbers, and a name the internet gives no one ("warehouse.local"), whatever this
// network has by it, is refused before it is asked for (normalizeOutboundPublicURL).
//
// The addresses the server's administrators set up don't go by this, and say what
// is wrong with them: the server's own sign-in providers, its mail and its own
// address.

// errOutboundNowhere is a host's name the server finds nothing public at.
var errOutboundNowhere = errors.New("this server finds nothing public at the host's name")

// givenAddresses is a transport that reaches public addresses alone
// (outboundPublicDialContext), for addresses someone gave; one an agent gives
// after it read what came from outside waits for its person (outsideHeld).
func givenAddresses(transport *http.Transport) http.RoundTripper {
	return outsideHeld{givenNames(transport)}
}

// givenNames is what givenAddresses holds, for one that says more of a name.
func givenNames(transport *http.Transport) outbound.GivenNames {
	return outbound.GivenNames{Transport: transport, Inside: errOutboundUnsafeDestination, Nowhere: errOutboundNowhere,
		Off: func(host string) error {
			if outwardConnectionsOff() {
				return newOutwardRefusal(host)
			}
			return nil
		}}
}
