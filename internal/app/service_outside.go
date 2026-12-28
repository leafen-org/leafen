package app

import (
	"context"
	"net"
	"net/http"
	"time"
)

// ServiceOutsideClient is the client the server calls an address someone gave
// it with — a webhook's, a channel's of a service's API: public addresses
// alone, whatever a name resolves to as it is dialed
// (outbound_public_network_policy.go), by the proxy in force, following no
// redirect. The one loopback receiver a development server may reach is the
// webhooks'.
func ServiceOutsideClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = outboundPublicProxy
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return outboundPublicDialContext(ctx, network, address, eventWebhookAllowedLoopback(),
			net.DefaultResolver.LookupNetIP, dialer.DialContext)
	}
	return &http.Client{
		Transport: givenAddresses(transport), Timeout: databaseAutomationDeliveryRequestTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
}
