//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Where the app's servers are reached. A profile keeps the address its server
// was added at as its ID, whatever becomes of the address: the server may
// move to another one, or its standby pair's other server take over. The
// window's own page alone decides that a profile's server is elsewhere now,
// once the server there vouches for it (web/src/lib/addressChangeFollow.ts),
// and says so in its list of the servers, which it keeps by the app
// (credentials_accounts.go). The app takes the address from there and from
// nowhere else — no page in a tab, no link and no redirect changes it —, and
// everything the app asks or opens of a server by itself goes there: the
// menu bar's notices, the window's tabs, a place opened in the browser.

// serverAddresses are where a server is reached now, and the addresses it was
// reached at before, the latest first: a link written with one of those is
// still a link to this server.
type serverAddresses struct {
	Now     string   `json:"now"`
	Earlier []string `json:"earlier"`
}

// maxEarlierAddresses is how many of a server's earlier addresses are known.
const maxEarlierAddresses = 8

// noticeServersReached takes where servers are reached now, by profile, as
// the window's list of them says; whole says that is all of the list.
func noticeServersReached(entries map[string]string, whole bool) {
	addresses := map[string]string{}
	for profile, entry := range entries {
		said := struct {
			Address string `json:"address"`
		}{}
		_ = json.Unmarshal([]byte(entry), &said)
		addresses[profile] = profile
		if origin, err := profileOrigin(said.Address); err == nil && origin == said.Address {
			addresses[profile] = origin
		}
	}
	moved := menuBarSignIns.reachedAt(addresses, whole)
	if len(moved) == 0 {
		return
	}
	menuBarSignIns.poke()
	if windowHasTabs {
		go func() {
			for profile, was := range moved {
				tabs.serverMoved(profile, was)
			}
			tellTabsServers(false)
		}()
	}
}

// reachedAt keeps that, and gives the servers that moved, each with where it
// was till now.
func (signIns *noticeSignIns) reachedAt(addresses map[string]string, whole bool) map[string]string {
	signIns.mu.Lock()
	defer signIns.mu.Unlock()
	signIns.load()
	moved, forgot := map[string]string{}, false
	for profile, now := range addresses {
		known := signIns.file.Addresses[profile]
		was := known.Now
		if was == "" {
			was = profile
		}
		if was == now {
			continue
		}
		earlier := slices.DeleteFunc(append([]string{was}, known.Earlier...), func(one string) bool { return one == now })
		if signIns.file.Addresses == nil {
			signIns.file.Addresses = map[string]serverAddresses{}
		}
		signIns.file.Addresses[profile] = serverAddresses{Now: now, Earlier: earlier[:min(len(earlier), maxEarlierAddresses)]}
		moved[profile] = was
	}
	for profile := range signIns.file.Addresses {
		if _, listed := addresses[profile]; whole && !listed && !slices.Contains(signIns.file.Profiles, profile) {
			delete(signIns.file.Addresses, profile)
			forgot = true
		}
	}
	if len(moved) > 0 || forgot {
		signIns.save()
	}
	return moved
}

// addresses are where another server is reached now, and was before.
func (signIns *noticeSignIns) addresses(profile string) serverAddresses {
	signIns.mu.Lock()
	defer signIns.mu.Unlock()
	signIns.load()
	if known := signIns.file.Addresses[profile]; known.Now != "" {
		return known
	}
	return serverAddresses{Now: profile}
}

// everyAddress are all the addresses the app knows other servers by, those it
// keeps no sign-in for now too.
func (signIns *noticeSignIns) everyAddress() []string {
	signIns.mu.Lock()
	defer signIns.mu.Unlock()
	signIns.load()
	all := []string{}
	for profile, known := range signIns.file.Addresses {
		all = append(append(all, profile, known.Now), known.Earlier...)
	}
	return all
}

// addressNow is an address of a server's as it is where the server is reached
// now: one written with an earlier address of its, at the present one; any
// other as it is.
func addressNow(profile, address string) string {
	if profile == localProfile || profile == "" {
		return address
	}
	parsed, err := url.Parse(address)
	if err != nil {
		return address
	}
	at, origin := menuBarSignIns.addresses(profile), originOf(parsed)
	if origin == "" || origin == at.Now || !slices.Contains(at.Earlier, origin) {
		return address
	}
	return at.Now + strings.TrimPrefix(address, origin)
}

// serverAt is the server of the app's at the address that fits, and that
// address: one reached there now before one that was there earlier; "" and nil
// for none.
func serverAt(fits func(known *url.URL) bool) (profile string, at *url.URL) {
	profiles := menuBarSignIns.profiles()
	for _, profile := range profiles {
		if known, err := url.Parse(menuBarOrigin(profile)); err == nil && known.Host != "" && fits(known) {
			return profile, known
		}
	}
	for _, profile := range profiles {
		if profile == localProfile {
			continue
		}
		for _, earlier := range menuBarSignIns.addresses(profile).Earlier {
			if known, err := url.Parse(earlier); err == nil && fits(known) {
				return profile, known
			}
		}
	}
	return "", nil
}

// atAppServer says whether an address is where one of the app's servers
// answers now: the app's own, or one it keeps a sign-in for.
func atAppServer(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil {
		return false
	}
	origin := originOf(parsed)
	return origin != "" && slices.ContainsFunc(menuBarSignIns.profiles(), func(profile string) bool { return menuBarOrigin(profile) == origin })
}

// serverMovedEvent tells the app's own pages that a server the app asks sends
// it on to another address: the window's own page looks whether that is where
// the server is now (web/src/lib/windowTab.ts followServersMoved).
const serverMovedEvent = "leafen:server-goes-on"

// movedAskWait is how long that is asked of a server.
const movedAskWait = 5 * time.Second

// goesOnTo is the address a server sends a request at this one on to, "" for
// none: a changed address forwards so to the new one for a while
// (internal/app/server_address_forwarding.go). answers says whether anything
// answered there at all. What it says is a hint, not where the server is.
func goesOnTo(ctx context.Context, origin, identity string) (to string, answers bool) {
	ctx, cancel := context.WithTimeout(ctx, movedAskWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+signInsPage, nil)
	if err != nil {
		return "", false
	}
	var response *http.Response
	if identity == "" {
		client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		response, err = client.Do(request)
	} else {
		response, err = askVouched(origin, identity, request, serverAnswersWithin)
	}
	if err != nil {
		return "", false
	}
	_ = response.Body.Close()
	next, err := response.Location()
	if err != nil || response.StatusCode != http.StatusPermanentRedirect || next.Path != signInsPage {
		return "", true
	}
	if to = originOf(next); to == origin {
		to = ""
	}
	return to, true
}

// tellServerGoesOn tells the app's own pages where a server that didn't take
// a sign-in sends what is asked of it on to another address, which leaves the
// sign-in behind on the way; it says whether the server does.
func tellServerGoesOn(ctx context.Context, profile, origin, identity string) bool {
	if profile == localProfile {
		return false
	}
	to, _ := goesOnTo(ctx, origin, identity)
	if to != "" {
		tellPages(serverMovedEvent, map[string]string{"profile": profile})
	}
	return to != ""
}
