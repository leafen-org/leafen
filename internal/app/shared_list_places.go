package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

// The files of the reviewed list, and their pictures, are where their makers
// keep them. They are asked for on the internet alone, by https, each place an
// answer sends on to judged as the first: an address in the list, though signed,
// never has a server ask its own network. Only where the list itself is, as a
// development build's is on this computer, is asked as the list is.

const sharedPlaceRedirects = 5

var (
	errSharedPlaceGone   = errors.New("nothing is at the address any more")
	errSharedPlaceLonger = errors.New("what is at the address is longer than it was")
)

func sharedPlaceAllowed(address *url.URL) bool {
	list, err := url.Parse(sharedListURL)
	return address.Scheme == "https" && address.Host != "" && address.User == nil ||
		err == nil && sharedListURL != "" && address.Scheme == list.Scheme && address.Host == list.Host
}

var sharedPlaceClient = &http.Client{
	Transport: &http.Transport{
		Proxy: outboundPublicProxy, TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 30 * time.Second, DisableKeepAlives: true,
		DialContext: dialSharedPlace,
	},
	CheckRedirect: func(request *http.Request, via []*http.Request) error {
		if len(via) >= sharedPlaceRedirects || !sharedPlaceAllowed(request.URL) {
			return errSharedListUnreachable
		}
		return nil
	},
}

func dialSharedPlace(ctx context.Context, network, address string) (net.Conn, error) {
	loopback := ""
	if list, err := url.Parse(sharedListURL); err == nil {
		loopback = list.Host
	}
	dialer := net.Dialer{Timeout: 15 * time.Second}
	return outboundPublicDialContext(ctx, network, address, loopback, net.DefaultResolver.LookupNetIP, dialer.DialContext)
}

// fetchSharedPlace writes what is at a maker's address, of at most `most` bytes.
// errSharedPlaceGone is an answer that there is nothing, and errSharedPlaceLonger
// one of more; any other error is of having no answer.
func fetchSharedPlace(ctx context.Context, address string, most int64, to io.Writer) error {
	at, err := url.Parse(address)
	if err != nil || !sharedPlaceAllowed(at) {
		return fmt.Errorf("%w: the address isn't an https one", errSharedListUnreachable)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return errSharedListUnreachable
	}
	request.Header.Set("User-Agent", "Leafen")
	response, err := sharedPlaceClient.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %v", errSharedListUnreachable, err)
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone:
		return errSharedPlaceGone
	case response.StatusCode != http.StatusOK:
		return fmt.Errorf("%w: %s answered %d", errSharedListUnreachable, at.Host, response.StatusCode)
	}
	written, err := io.Copy(to, io.LimitReader(response.Body, most+1))
	if err != nil {
		return fmt.Errorf("%w: %v", errSharedListUnreachable, err)
	}
	if written > most {
		return errSharedPlaceLonger
	}
	return nil
}
