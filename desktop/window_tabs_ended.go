//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"errors"
	"slices"
	"sync"
)

// An account whose sign-in its server ended — not one signed out of by hand —
// leaves the window as one that signed out does, but its tabs wait for it: the
// sign-in screen says signing in again comes back where it was. The row keeps
// them among the closed ones and opens them again as the account is back
// (web/src/lib/windowTabs/row.ts). The window's own page says so as it learns
// the sign-in ended, before it lets go of it (Ended). They wait while the app
// runs: signed out of by hand meanwhile (Forget), or with the app started
// again, they go as any other account's do.

// endedAccounts are the accounts the server signed out that the tabs wait for,
// by profile, each saying whether it has left the window's accounts yet: the
// window's own page says it ended before it lets go of it.
type endedAccounts struct {
	mu sync.Mutex
	of map[string]map[string]bool
}

var tabsEnded = &endedAccounts{of: map[string]map[string]bool{}}

// Ended says the server ended an account's sign-in in the window: its tabs
// wait for it to sign in again.
func (*Tabs) Ended(ctx context.Context, profile, user string) error {
	if _, err := tabsWindow(ctx); err != nil {
		return err
	}
	if profile == "" || user == "" {
		return errors.New("only an account of a server's ends")
	}
	tabsEnded.mu.Lock()
	if tabsEnded.of[profile] == nil {
		tabsEnded.of[profile] = map[string]bool{}
	}
	if _, there := tabsEnded.of[profile][user]; !there {
		tabsEnded.of[profile][user] = false
	}
	tabsEnded.mu.Unlock()
	tellTabsServers(false)
	return nil
}

// forgotten has the tabs wait no more for an account signed out of by hand.
func (accounts *endedAccounts) forgotten(profile, user string) {
	accounts.mu.Lock()
	delete(accounts.of[profile], user)
	accounts.mu.Unlock()
}

// waitingIn is who the tabs wait for on a server, by the accounts signed in
// there now (users): one not among them has left; one back among them after
// it left is waited for no more.
func (accounts *endedAccounts) waitingIn(profile string, users []string) []string {
	accounts.mu.Lock()
	defer accounts.mu.Unlock()
	waiting := []string{}
	for user, left := range accounts.of[profile] {
		switch in := slices.Contains(users, user); {
		case !in:
			accounts.of[profile][user] = true
			waiting = append(waiting, user)
		case left:
			delete(accounts.of[profile], user)
		}
	}
	slices.Sort(waiting)
	return waiting
}

// profiles are the servers someone is waited for on.
func (accounts *endedAccounts) profiles() []string {
	accounts.mu.Lock()
	defer accounts.mu.Unlock()
	profiles := []string{}
	for profile, users := range accounts.of {
		if len(users) > 0 {
			profiles = append(profiles, profile)
		}
	}
	slices.Sort(profiles)
	return profiles
}
