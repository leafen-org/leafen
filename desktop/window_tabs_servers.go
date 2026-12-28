//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"errors"
	"net/url"
	"reflect"
	"slices"
	"sort"
	"sync"
	"time"
)

// The servers the window is signed in to, as the row of tabs knows them: the
// app keeps the sign-ins (credentials.go), so it says which there are. An
// address on one of them is a tab's, and the tabs of an account that signed
// out go with it.

// tabsServersEvent tells the row the servers, as it starts and each time they change.
const tabsServersEvent = "leafen:tabs-servers"

// TabServer is a server the window is signed in to: its profile, where it
// answers now ("" for the app's own till it does), the addresses it left, the
// latest first, and the accounts there, the one used last first.
type TabServer struct {
	Profile string   `json:"profile"`
	Origin  string   `json:"origin"`
	Earlier []string `json:"earlier,omitempty"`
	Users   []string `json:"users"`
	// Unread: who is signed in there can't be told now, the app's sign-ins not being read; nobody left for that.
	Unread bool `json:"unread"`
	// Ended: the accounts there whose sign-in the server ended, whose tabs wait for them (window_tabs_ended.go).
	Ended []string `json:"ended,omitempty"`
}

// tabServers are the servers the app keeps a sign-in on now.
func tabServers() []TabServer {
	servers := []TabServer{}
	profiles := menuBarSignIns.profiles()
	for _, profile := range tabsEnded.profiles() {
		if !slices.Contains(profiles, profile) {
			profiles = append(profiles, profile)
		}
	}
	for _, profile := range profiles {
		server := TabServer{Profile: profile, Origin: menuBarOrigin(profile), Users: []string{}}
		if profile != localProfile {
			server.Earlier = menuBarSignIns.addresses(profile).Earlier
		}
		accounts, known := menuBarSignIns.accounts(profile)
		for _, kept := range accounts {
			server.Users = append(server.Users, kept.User.ID)
		}
		server.Unread = !known
		server.Ended = tabsEnded.waitingIn(profile, server.Users)
		if len(server.Users) > 0 || server.Unread || len(server.Ended) > 0 {
			servers = append(servers, server)
		}
	}
	sort.Slice(servers, func(a, b int) bool { return servers[a].Profile < servers[b].Profile })
	return servers
}

// tabsServersSaid is what the row was told last.
var tabsServersSaid struct {
	mu   sync.Mutex
	last []TabServer
}

// tellTabsServers tells the row the servers where they changed since it was
// told, or again as it starts (anew).
func tellTabsServers(anew bool) {
	servers := tabServers()
	tabsServersSaid.mu.Lock()
	defer tabsServersSaid.mu.Unlock()
	if !anew && reflect.DeepEqual(servers, tabsServersSaid.last) {
		return
	}
	tabsServersSaid.last = servers
	// The start screen is its server's account used last.
	quickSearch.personMayHaveGone()
	tellRow(tabsServersEvent, servers)
}

// tabsServerWait is the most the row waits for the app's own server to answer
// before it is told of the others.
const tabsServerWait = 5 * time.Second

// startTabsServers tells the row the servers as it starts, and then what it
// was asked to open before it was there (waiting): at once in an app that runs
// no server of its own, and else once that answers. Where that takes long, the
// other servers and what is on them come before it, and only what is on the
// app's own, or names no server, waits on: it has no address there yet.
func startTabsServers(waiting []TabOpen) {
	own, comes := "", ownServerComes()
	if comes {
		ctx, cancel := context.WithTimeout(context.Background(), tabsServerWait)
		own = ownServerOrigin(ctx)
		cancel()
	}
	tellTabsServers(true)
	later := []TabOpen{}
	for _, asked := range waiting {
		if comes && own == "" && (asked.Profile == "" || asked.Profile == localProfile) {
			later = append(later, asked)
			continue
		}
		tellRow(tabOpenEvent, asked)
	}
	if own != "" {
		return
	}
	ownServerOrigin(context.Background())
	tellTabsServers(false)
	for _, asked := range later {
		tellRow(tabOpenEvent, asked)
	}
}

// OpenElsewhere has the window's own page open a place of the pages of a
// server it isn't on: it goes to that server, as for a link there, and asks
// for the place then.
func (*Tabs) OpenElsewhere(ctx context.Context, profile, user, address string) error {
	if _, err := tabsWindow(ctx); err != nil {
		return err
	}
	parsed, err := url.Parse(address)
	if err != nil || len(address) > maxLinkLength || parsed.Host == "" {
		return errors.New("only a place on a server opens")
	}
	path := parsed.RequestURI()
	if parsed.Fragment != "" {
		path += "#" + parsed.EscapedFragment()
	}
	links.openPlace(WindowPlace{Profile: profile, User: user, Path: path})
	return nil
}

// CloseWindow closes the app's window as its own button does, for the key
// that closes a tab with none left to close.
func (*Tabs) CloseWindow(ctx context.Context) error {
	window, err := tabsWindow(ctx)
	if err != nil {
		return err
	}
	onMain(window.Close)
	return nil
}
