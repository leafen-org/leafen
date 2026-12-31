package outbound

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"leafen.org/leafen/internal/netproxy"
)

// GivenNames is a transport that reaches public addresses alone, for addresses
// someone gave the server: a link, a picture, a file for an agent, a service, a
// webhook, an app's own server. What a host's name leads to is seen as it is
// asked for, and whoever gave it, a guest of one page or an agent as well, would
// learn by it what the server's own network has: a name inside was refused as
// that, at once, and one that is no one's a little later as not found. So a name
// that leads inside and one that leads nowhere are one answer, Nowhere, at the
// same moments (told_later.go), as they are to an app that reads the web. A
// public address goes as ever and waits for nothing, and one written out in
// numbers says itself where it is.
type GivenNames struct {
	*http.Transport
	// Inside is what the transport refuses a place inside with.
	Inside error
	// Nowhere is what is told of a name the server finds nothing public at.
	Nowhere error
	// Unsaid, when set, is told instead of Nowhere where what the name leads to
	// isn't known just now, for one who gives up for good what is nowhere. It
	// comes of how the name was asked for, not of what it leads to: its name
	// server doesn't answer, or a proxy asked for the server finds nothing.
	Unsaid error
	// Off, when set, says instead why the server asks for no name at all now,
	// nil while it does.
	Off func(host string) error
}

func (given GivenNames) RoundTrip(request *http.Request) (*http.Response, error) {
	asked := time.Now()
	response, err := given.Transport.RoundTrip(request)
	host := strings.TrimSuffix(strings.ToLower(request.URL.Hostname()), ".")
	if _, named := netip.ParseAddr(host); named == nil {
		return response, err
	}
	switch {
	case err == nil && !proxysOwn(request, host, response):
		return response, nil
	case err == nil:
		response.Body.Close()
	case !given.leadsNowhere(request, host, err):
		return nil, err
	}
	if over := ToldLater(request.Context(), asked); over != nil {
		return nil, over
	}
	if given.Off != nil {
		if off := given.Off(host); off != nil {
			return nil, off
		}
	}
	if given.Unsaid != nil && unsaid(request, err) {
		return nil, given.Unsaid
	}
	return nil, given.Nowhere
}

// unsaid says whether what a name leads to isn't known just now. By a proxy it
// never is: the names inside are refused before it is asked, and it says of
// every other the same that it didn't connect, whether for good or for now.
func unsaid(request *http.Request, err error) bool {
	if lookup := (*net.DNSError)(nil); errors.As(err, &lookup) && !lookup.IsNotFound {
		return true
	}
	proxy, unread := netproxy.ForURL(request.URL)
	return unread != nil || proxy != nil
}

// leadsNowhere says whether err is that a host's name leads to nothing public:
// to a place inside, nowhere, or where the server may not go now.
func (given GivenNames) leadsNowhere(request *http.Request, host string, err error) bool {
	ctx := request.Context()
	if errors.Is(err, given.Inside) || netproxy.Guard(ctx, host) != nil {
		return true
	}
	if lookup := (*net.DNSError)(nil); errors.As(err, &lookup) {
		return strings.EqualFold(strings.TrimSuffix(lookup.Name, "."), host)
	}
	return unknownToProxy(request, host)
}

// proxysOwn says whether an answer by http is the proxy's, that it found nothing
// at the name: it answers such a request itself, where for https it only doesn't
// connect. The name isn't known here either, or the answer would be its host's.
func proxysOwn(request *http.Request, host string, response *http.Response) bool {
	switch response.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return request.URL.Scheme == "http" && unknownToProxy(request, host)
	}
	return false
}

// unknownToProxy says whether the server went by a proxy for a name that isn't
// known here, which the proxy was asked for as it may know it.
func unknownToProxy(request *http.Request, host string) bool {
	if proxy, unread := netproxy.ForURL(request.URL); unread != nil || proxy == nil {
		return false
	}
	found, unfound := lookup(request.Context(), "ip", host)
	return request.Context().Err() == nil && (unfound != nil || len(found) == 0)
}
