package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
)

// A server whose address changed sends what is asked of it at the earlier one
// on to the new one for a while (internal/app/server_address_forwarding.go),
// and the sign-in stays behind on the way: the new address then answers as to
// nobody, which says nothing of the sign-in. On a desktop the window's own page
// goes there and says where the server is (server_addresses_desktop.go). A
// phone asks while no window of the app is open, so there the app itself goes
// on as its window would (web/src/lib/addressChangeFollow.ts): once the server
// at the new address names the earlier one one of its own and, where the window
// remembers the earlier one's identity, shows the same. Till then, and where it
// doesn't, the sign-in goes nowhere, and nothing is said to be over.

// errServerMoved is an answer from another address than the one asked, which
// the server there sent the request on to.
var errServerMoved = errors.New("the server sends requests on to another address")

// origin is where the watch's server is asked.
func (watch noticeWatch) origin() string {
	for _, address := range []string{watch.Address, watch.Profile} {
		if origin, err := profileOrigin(address); err == nil {
			return origin
		}
	}
	return ""
}

// asks asks the watch's server something with a sign-in, where it is now: a
// phone goes on where it is sent on to, and asks there from then on.
func (watch *noticeWatch) asks(ctx context.Context, method, path, token string, body []byte) (*http.Response, error) {
	ask := func() (*http.Response, error) {
		request, err := http.NewRequestWithContext(ctx, method, watch.origin()+path, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		request.Header.Set("Authorization", "Bearer "+token)
		if body != nil {
			request.Header.Set("Content-Type", "application/json")
		}
		return askServerWithin(watch.origin(), watch.Identity, request, serverAnswersWithin+watch.Wait)
	}
	response, err := ask()
	if err != nil {
		return nil, err
	}
	to := sentOnTo(response, watch.origin())
	if to == "" {
		return response, nil
	}
	_ = response.Body.Close()
	if windowHasTabs || !serverMovedTo(ctx, watch.origin(), to, watch.Identity) {
		return nil, errServerMoved
	}
	watch.Address = to
	if response, err = ask(); err == nil && sentOnTo(response, to) != "" {
		_ = response.Body.Close()
		return nil, errServerMoved
	}
	return response, err
}

// sentOnTo is the address an answer to something asked at an origin came from
// or sends on to, "" for that one.
func sentOnTo(response *http.Response, origin string) string {
	to := response.Request.URL
	if next, err := response.Location(); err == nil && response.StatusCode == http.StatusPermanentRedirect {
		to = next
	}
	if at, err := profileOrigin(to.Scheme + "://" + to.Host); err == nil && at != origin {
		return at
	}
	return ""
}

// serverMovedTo says whether the server at an address is the one that was at an
// earlier one, as its window judges it.
func serverMovedTo(ctx context.Context, earlier, now, identity string) bool {
	from, err := url.Parse(earlier)
	to, toErr := url.Parse(now)
	if err != nil || toErr != nil || from.Scheme == "https" && to.Scheme != "https" {
		return false
	}
	if identity != "" {
		conn, _, shown, err := vouchedConnection(now, true)
		if err != nil {
			return false
		}
		_ = conn.Close()
		if shown != identity {
			return false
		}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, now+"/api/leafen/v1/runtime-config", nil)
	if err != nil {
		return false
	}
	response, err := askServer(now, identity, request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	settings := struct {
		EarlierAddresses []string `json:"earlierAddresses"`
	}{}
	return response.StatusCode == http.StatusOK && sentOnTo(response, now) == "" &&
		json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&settings) == nil &&
		slices.ContainsFunc(settings.EarlierAddresses, func(address string) bool {
			origin, err := profileOrigin(address)
			return err == nil && origin == earlier
		})
}
