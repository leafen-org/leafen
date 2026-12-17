package outbound

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/netip"
)

// SetNetwork replaces how names resolve, how connections are made and the
// TLS trusted, for a check that serves a synthetic network; a nil resolve
// or connect keeps the one in force. The returned restore puts back what
// was there.
func SetNetwork(resolve func(context.Context, string, string) ([]netip.Addr, error),
	connect func(context.Context, string, string) (net.Conn, error), trust *tls.Config) (restore func()) {
	previousLookup, previousDial, previousTLS := lookup, dial, tlsConfig
	if resolve != nil {
		lookup = resolve
	}
	if connect != nil {
		dial = connect
	}
	tlsConfig = trust
	return func() { lookup, dial, tlsConfig = previousLookup, previousDial, previousTLS }
}

// SetSocketRoots replaces the roots a TLS socket trusts, for a check that
// serves its own certificate; nil is the system's. The returned restore puts
// back what was there.
func SetSocketRoots(roots *x509.CertPool) (restore func()) {
	previous := socketRoots
	socketRoots = roots
	return func() { socketRoots = previous }
}
