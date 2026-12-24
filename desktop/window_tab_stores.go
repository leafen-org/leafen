//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Where the window's tabs keep what a server's pages keep in a browser: the
// sign-in there, what wasn't sent yet, the files kept for going offline. A
// server's pages hold one person at an address, so two accounts of one server
// in one store showed the first one's screens in the second one's tab. Each
// account on each server has a store of its own:
//
//   - one of them the window's, "", which every version before kept it all
//     in: whoever is signed in there as a server is first opened keeps it,
//     with all that is theirs in it;
//   - every other one a store of its own, under a name made up for it, which
//     says nothing of whose it is.
//
// A store stays its account's when the sign-in ends — the server ended it, it
// ran out, or why isn't known —, with what wasn't sent yet, which is there as
// the same person signs in again. Only what the person let go of, logging out
// by hand or deleting the account, which asks about that first
// (web/src/lib/accountDeviceCopies.ts), goes from it (Forget).
//
// The window's own page, the row and the pages' tabs are the app's own, not a
// server's, and stay in the window's. Who has which is kept beside the app's
// data. A computer that can't keep stores apart (tabStoresApart) opens the
// others' places in its browser.

// tabStoresFile keeps who has which store.
const tabStoresFile = "tab-stores.json"

type tabStore struct {
	Profile string `json:"profile"`
	User    string `json:"user"`
	// Store is the store's name, "" for the window's own.
	Store string `json:"store"`
	// Ended: the account's sign-in there is ended, at the address Origin. Forget: the person let go of what it keeps.
	Ended  bool   `json:"ended,omitempty"`
	Forget bool   `json:"forget,omitempty"`
	Origin string `json:"origin,omitempty"`
	// Earlier is the address the server left, while what the store keeps there hasn't come along, and EarlierTries how
	// often that was tried (window_tab_carries.go).
	Earlier      string `json:"earlier,omitempty"`
	EarlierTries int    `json:"earlierTries,omitempty"`
	// EarlierLeft says that some of it couldn't come the last time, as the new address's pages were told.
	EarlierLeft bool `json:"earlierLeft,omitempty"`
}

type tabStoresKept struct {
	Stores []tabStore `json:"stores"`
	// Going are the stores of accounts that left, not removed yet.
	Going []string `json:"going,omitempty"`
}

// tabStoreBook says who has which store.
type tabStoreBook struct {
	// choosing is held while a store is chosen for an account: two tabs of one
	// server's opened at once choose one after the other.
	choosing sync.Mutex
	mu       sync.Mutex
	read     bool
	kept     tabStoresKept
}

var tabStores = &tabStoreBook{}

var (
	// errServerAway: whose the window's store is can't be told yet, its server not answering.
	errServerAway = errors.New("the server doesn't answer")
	// errOpensInBrowser: this computer keeps no stores apart, and the window's is another account's.
	errOpensInBrowser = errors.New("this computer shows one account of a server in its tabs")
)

// storeFor is the store a tab's pages are opened in, chosen as an account's
// place is first opened and the same from then on.
func (book *tabStoreBook) storeFor(ctx context.Context, window *application.WebviewWindow, place TabPlace, origin string) (string, error) {
	if place.Own || place.User == "" {
		return "", nil
	}
	book.choosing.Lock()
	defer book.choosing.Unlock()
	if one, there := book.of(place.Profile, place.User); there && !one.Forget {
		if one.Ended && one.Store == "" && slices.ContainsFunc(book.at(place.Profile), func(other tabStore) bool {
			return other.User != one.User && other.Store == "" && !other.Ended
		}) {
			// It comes back while another is in the one store of a computer that keeps none apart.
			return "", errOpensInBrowser
		}
		// Signed in again, what it keeps is theirs as it was.
		book.change(place.Profile, place.User, func(one *tabStore) { one.Ended = false })
		return one.Store, nil
	}
	accounts, known := menuBarSignIns.accounts(place.Profile)
	if !known || !slices.ContainsFunc(accounts, func(kept keptAccount) bool { return kept.User.ID == place.User }) {
		// The account that asks isn't among those the app knows of: who is isn't known, and nobody's store is chosen by it.
		return "", errServerAway
	}
	stores := book.at(place.Profile)
	if len(stores) == 0 {
		holder, known := tabs.storeHolder(ctx, window, place.Profile, origin)
		if !known {
			return "", errServerAway
		}
		if holder != "" {
			book.give(place.Profile, holder, "")
			stores = book.at(place.Profile)
		}
		if holder == place.User {
			return "", nil
		}
	}
	store := ""
	for _, taken := range stores {
		if taken.Store != "" {
			continue
		}
		if tabStoresApart() {
			store = newStoreName()
			break
		}
		// A computer that keeps none apart has the next account in it once the one before is signed out: what that one wrote
		// there is kept by whose it is.
		if !taken.Ended {
			return "", errOpensInBrowser
		}
	}
	if one, there := book.of(place.Profile, place.User); there {
		// Let go of, and signed in again before it was gone.
		if one.Store == "" {
			store = ""
		}
		one.Origin = origin
		book.forget(window, one)
		if _, stays := book.of(place.Profile, place.User); stays {
			return "", errServerAway
		}
	}
	book.give(place.Profile, place.User, store)
	return store, nil
}

// storeHolder is the account of the app's signed in at a server's address in
// the window's own store, "" for nobody; whoever else is — an account signed
// out of the app by a version that left it there — is signed out. It says
// whether it could tell.
func (t *windowTabs) storeHolder(ctx context.Context, window *application.WebviewWindow, profile, origin string) (string, bool) {
	if !serverAnswersAt(ctx, origin) {
		return "", false
	}
	here := []string{}
	accounts, known := menuBarSignIns.accounts(profile)
	if !known || len(accounts) == 0 {
		return "", false
	}
	for _, kept := range accounts {
		here = append(here, kept.User.ID)
	}
	said, done := t.signInsAt(window, profile, origin, "", signInsAsked{Keeps: here})
	if done && len(said.Held) > 1 {
		// One at an address: the others go on in stores of their own.
		said, done = t.signInsAt(window, profile, origin, "", signInsAsked{Keeps: said.Held[:1]})
	}
	if !done || len(said.Held) == 0 {
		return "", done
	}
	return said.Held[0], true
}

// ended says an account's sign-in in its store is ended, and lets go of what
// it keeps where the person did.
func (book *tabStoreBook) ended(window *application.WebviewWindow, left TabSignInLeft) {
	book.change(left.Profile, left.User, func(one *tabStore) { one.Ended, one.Origin = true, left.Origin })
	if one, there := book.of(left.Profile, left.User); there && one.Forget {
		book.forget(window, one)
	}
}

// Forget lets go of what an account's tabs keep here, signed out by hand or
// deleted: once its sign-in there is ended, whichever comes first.
func (*Tabs) Forget(ctx context.Context, profile, user string) error {
	if !windowHasTabs {
		return nil
	}
	window, err := tabsWindow(ctx)
	if err != nil {
		return err
	}
	tabsEnded.forgotten(profile, user)
	tabStores.change(profile, user, func(one *tabStore) { one.Forget = true })
	if one, there := tabStores.of(profile, user); there && one.Ended {
		go tabStores.forget(window, one)
	}
	return nil
}

// Unsent is how much an account's tabs keep here that the server doesn't have
// yet, and how many of its open tabs would lose something as they close,
// asked before it is let go of; -1 where that can't be told.
func (*Tabs) Unsent(ctx context.Context, profile, user string) (int, error) {
	if !windowHasTabs {
		return 0, nil
	}
	window, err := tabsWindow(ctx)
	if err != nil {
		return 0, err
	}
	open := tabs.unsavedInTabs(window, profile, user)
	// What the store keeps at an address the server left is counted with the rest once it is there; till then it can't be told.
	tabStores.carries(window, profile, user, carryWait, true)
	one, there := tabStores.of(profile, user)
	if !there {
		return open, nil
	}
	if one.Earlier != "" {
		return -1, nil
	}
	origin := menuBarOrigin(profile)
	if origin == "" || !serverAnswersAt(ctx, origin) {
		return -1, nil
	}
	said, done := tabs.signInsAt(window, profile, origin, one.Store, signInsAsked{Counts: user})
	if !done {
		return -1, nil
	}
	return said.Unsent + open, nil
}

// forget does so: a store of the account's own goes whole; in the window's,
// only what is the account's.
func (book *tabStoreBook) forget(window *application.WebviewWindow, one tabStore) {
	one.Origin = addressNow(one.Profile, one.Origin)
	now := menuBarOrigin(one.Profile)
	// The app's own server answers elsewhere since: nothing opens what was kept at that address (EndSignIn).
	moved := one.Profile == localProfile && now != "" && now != one.Origin
	if one.Store == "" && !moved {
		if !serverAnswersAt(context.Background(), one.Origin) {
			return
		}
		if _, done := tabs.signInsAt(window, one.Profile, one.Origin, "", signInsAsked{Ends: []string{one.User}, Forgets: one.User}); !done {
			return
		}
	}
	book.mu.Lock()
	book.load()
	were := len(book.kept.Stores)
	book.kept.Stores = slices.DeleteFunc(book.kept.Stores, func(other tabStore) bool {
		return other.Profile == one.Profile && other.User == one.User && other.Store == one.Store
	})
	if len(book.kept.Stores) == were {
		// Let go of already.
		book.mu.Unlock()
		return
	}
	if one.Store != "" {
		book.kept.Going = append(book.kept.Going, one.Store)
	}
	book.save()
	book.mu.Unlock()
	if one.Store != "" {
		book.remove(one.Store, tabStoreAgain)
	}
}

// The system lets go of a store some time after its web views are gone: it is
// tried again, each time after twice as long, and then as the app next starts.
const (
	tabStoreAgain = 2 * time.Second
	tabStoreLast  = 20 * time.Minute
)

func (book *tabStoreBook) remove(store string, again time.Duration) {
	onMain(func() {
		removeTabStore(store, func(removed bool) {
			if !removed {
				if again < tabStoreLast {
					time.AfterFunc(again, func() { book.remove(store, 2*again) })
				} else {
					log.Printf("tabs: a store of an account that left stays till the app's next start")
				}
				return
			}
			book.mu.Lock()
			defer book.mu.Unlock()
			book.kept.Going = slices.DeleteFunc(book.kept.Going, func(one string) bool { return one == store })
			book.save()
		})
	})
}

// removeGoing removes what an earlier start of the app couldn't.
func (book *tabStoreBook) removeGoing(window *application.WebviewWindow) {
	book.mu.Lock()
	book.load()
	going, stores := slices.Clone(book.kept.Going), slices.Clone(book.kept.Stores)
	book.mu.Unlock()
	for _, one := range stores {
		if one.Ended && one.Forget {
			book.forget(window, one)
		}
	}
	for _, store := range going {
		book.remove(store, tabStoreAgain)
	}
}

// at are the stores of a server's accounts.
func (book *tabStoreBook) at(profile string) []tabStore {
	book.mu.Lock()
	defer book.mu.Unlock()
	book.load()
	stores := []tabStore{}
	for _, one := range book.kept.Stores {
		if one.Profile == profile {
			stores = append(stores, one)
		}
	}
	return stores
}

// of is an account's store on a server, and whether it has one.
func (book *tabStoreBook) of(profile, user string) (tabStore, bool) {
	for _, one := range book.at(profile) {
		if one.User == user {
			return one, true
		}
	}
	return tabStore{}, false
}

// change changes what is known of an account's store, where it has one.
func (book *tabStoreBook) change(profile, user string, change func(one *tabStore)) {
	book.mu.Lock()
	defer book.mu.Unlock()
	book.load()
	for at := range book.kept.Stores {
		one := &book.kept.Stores[at]
		if was := *one; one.Profile == profile && one.User == user {
			if change(one); *one != was {
				book.save()
			}
		}
	}
}

func (book *tabStoreBook) give(profile, user, store string) {
	book.mu.Lock()
	defer book.mu.Unlock()
	book.load()
	book.kept.Stores = append(book.kept.Stores, tabStore{Profile: profile, User: user, Store: store})
	book.save()
}

// load reads the file once; under mu.
func (book *tabStoreBook) load() {
	if book.read {
		return
	}
	book.read = true
	path, err := besideData(tabStoresFile)
	if err != nil {
		return
	}
	if kept, err := os.ReadFile(path); err == nil && json.Unmarshal(kept, &book.kept) != nil {
		book.kept = tabStoresKept{}
	}
}

// save writes it; under mu.
func (book *tabStoreBook) save() {
	path, err := besideData(tabStoresFile)
	if err == nil {
		err = writeJSON(path, book.kept)
	}
	if err != nil {
		log.Printf("tabs: who has which store isn't kept: %v", err)
	}
}

// newStoreName makes a store's name up: a random UUID in small letters, which
// is a name each system takes as it is.
func newStoreName() string {
	made := [16]byte{}
	_, _ = rand.Read(made[:])
	made[6], made[8] = made[6]&0x0f|0x40, made[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", made[:4], made[4:6], made[6:8], made[8:10], made[10:])
}
