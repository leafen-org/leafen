package app

import (
	"errors"
	"net/http"

	"leafen.org/leafen/internal/outbound"
)

// An address the server reads, or sends to, as someone gave it is a public one
// alone, and its host's name says nothing of the server's own network
// (outbound.GivenNames): a link's preview, a picture or a PDF on another site, a
// file for an agent or an upload, a service someone connects, a webhook. One
// written out in numbers is refused before it is asked for
// (normalizeOutboundPublicURL).
//
// An import's files, whose links the import read, don't go by this: one that
// leads inside is left out at once, while one whose name isn't found may be the
// server's own line that is down, so it is tried again (fetchNotionFile). Nor do
// the addresses an administrator sets up, which say what is wrong with them: the
// server's sign-in providers, its mail and its own address.

// errOutboundNowhere is a host's name the server finds nothing public at.
var errOutboundNowhere = errors.New("this server finds nothing public at the host's name")

// givenAddresses is a transport that reaches public addresses alone
// (outboundPublicDialContext), for addresses someone gave.
func givenAddresses(transport *http.Transport) http.RoundTripper {
	return outbound.GivenNames{Transport: transport, Inside: errOutboundUnsafeDestination, Nowhere: errOutboundNowhere,
		Off: func(host string) error {
			if outwardConnectionsOff() {
				return newOutwardRefusal(host)
			}
			return nil
		}}
}
