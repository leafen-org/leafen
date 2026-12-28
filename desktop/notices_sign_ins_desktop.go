//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"slices"
	"sync"
	"time"
)

// What the menu bar's notices go by (notices_watch_desktop.go), kept beside
// the app's data folder with no secret in it (notice-sign-ins.json): the
// servers the app keeps a sign-in for — the credential broker says so as the
// window keeps, reads or drops one —, the accounts whose notices the person
// turned off on this computer, the server identities the window remembers,
// and the seed of the app's marks for this computer. The sign-ins
// themselves stay in the platform's secret storage and in the app's memory.

type noticeSignInsFile struct {
	Profiles []string `json:"profiles"`
	// Quiet are the accounts turned off here, as profile + " " + account ID.
	Quiet      []string          `json:"quiet,omitempty"`
	Identities map[string]string `json:"identities,omitempty"`
	// Addresses are where a server is reached that isn't, or wasn't always, at
	// its profile's own address (server_addresses_desktop.go).
	Addresses map[string]serverAddresses `json:"addresses,omitempty"`
	Seed      string                     `json:"seed"`
}

type noticeSignIns struct {
	mu     sync.Mutex
	loaded bool
	file   noticeSignInsFile
	// secrets are the sign-ins as last kept or read, by profile, "" for none;
	// read are the profiles the menu bar read itself once already.
	secrets map[string]string
	read    map[string]bool
	// unread are the profiles whose sign-ins couldn't be read — the secret
	// storage locked, or a prompt refused —: what is kept there isn't known,
	// which is not that nothing is.
	unread map[string]bool
	// reading are those being read now, and failed those whose last read
	// failed: the app's pages hear of it as it succeeds (signInsReadEvent).
	reading, failed map[string]bool
	// changed wakes the menu bar to ask at once; soon does so in a moment.
	changed chan struct{}
	soon    *time.Timer
}

var menuBarSignIns = &noticeSignIns{
	secrets: map[string]string{}, read: map[string]bool{}, unread: map[string]bool{},
	reading: map[string]bool{}, failed: map[string]bool{}, changed: make(chan struct{}, 1),
}

// noticeSignInKept tells the menu bar what the app keeps for a profile now,
// "" for nothing (credentials.go).
func noticeSignInKept(profile, secret string) {
	menuBarSignIns.kept(profile, secret)
	if windowHasTabs {
		go tellTabsServers(false)
	}
}

func noticeSignInsPath() string {
	path, err := besideData("notice-sign-ins.json")
	if err != nil {
		return ""
	}
	return path
}

// load reads the file once; held under mu.
func (signIns *noticeSignIns) load() {
	if signIns.loaded {
		return
	}
	signIns.loaded = true
	if path := noticeSignInsPath(); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &signIns.file)
		}
	}
	if signIns.file.Seed == "" {
		seed := make([]byte, 32)
		if _, err := rand.Read(seed); err == nil {
			signIns.file.Seed = base64.RawURLEncoding.EncodeToString(seed)
			signIns.save()
		}
	}
}

// save writes the file whole; held under mu.
func (signIns *noticeSignIns) save() {
	path := noticeSignInsPath()
	data, err := json.Marshal(signIns.file)
	if path == "" || err != nil {
		return
	}
	if os.WriteFile(path+".tmp", data, 0o600) == nil {
		_ = os.Rename(path+".tmp", path)
	}
}

// tabReadWait is how long after a tab says that something was read or came the
// menu bar asks: the page tells the server at the same time.
const tabReadWait = 700 * time.Millisecond

// askSoon has the menu bar ask in a moment, once for changes that come together.
func (signIns *noticeSignIns) askSoon() {
	signIns.mu.Lock()
	defer signIns.mu.Unlock()
	if signIns.soon != nil {
		signIns.soon.Stop()
	}
	signIns.soon = time.AfterFunc(tabReadWait, signIns.poke)
}

func (signIns *noticeSignIns) poke() {
	select {
	case signIns.changed <- struct{}{}:
	default:
	}
}

func (signIns *noticeSignIns) kept(profile, secret string) {
	if _, err := profileAccount(profile); err != nil {
		return
	}
	signIns.mu.Lock()
	signIns.load()
	if signIns.secrets[profile] == secret && signIns.read[profile] && !signIns.unread[profile] {
		signIns.mu.Unlock()
		return
	}
	signIns.secrets[profile], signIns.read[profile] = secret, true
	delete(signIns.unread, profile)
	signIns.readAtLast(profile)
	listed := slices.Contains(signIns.file.Profiles, profile)
	switch {
	case secret != "" && !listed:
		signIns.file.Profiles = append(signIns.file.Profiles, profile)
		signIns.save()
	case secret == "" && listed:
		signIns.file.Profiles = slices.DeleteFunc(signIns.file.Profiles, func(one string) bool { return one == profile })
		signIns.save()
	}
	signIns.mu.Unlock()
	signIns.poke()
}

// any says whether the app keeps a sign-in for some server, its own or
// another: the command search has something to search
// (quick_search_desktop.go show).
func (signIns *noticeSignIns) any() bool {
	signIns.mu.Lock()
	defer signIns.mu.Unlock()
	signIns.load()
	return len(signIns.file.Profiles) > 0
}

// profiles are the servers to ask: the app's own and those it keeps a
// sign-in for.
func (signIns *noticeSignIns) profiles() []string {
	signIns.mu.Lock()
	defer signIns.mu.Unlock()
	signIns.load()
	profiles := []string{localProfile}
	for _, profile := range signIns.file.Profiles {
		if profile != localProfile {
			profiles = append(profiles, profile)
		}
	}
	return profiles
}

// secret is the sign-in kept for a profile, read from the platform's
// secret storage the first time only: a read macOS asks the person about is
// asked once, not at every turn, and the window's own keeping and reading
// tell the rest.
func (signIns *noticeSignIns) secret(profile string) string {
	signIns.mu.Lock()
	if signIns.read[profile] {
		defer signIns.mu.Unlock()
		return signIns.secrets[profile]
	}
	signIns.read[profile], signIns.unread[profile], signIns.reading[profile] = true, true, true
	signIns.mu.Unlock()
	defer func() {
		signIns.mu.Lock()
		delete(signIns.reading, profile)
		signIns.mu.Unlock()
	}()
	account, err := profileAccount(profile)
	// Where the broker keeps it (CredentialBroker.storeFor).
	store := sharedSecretStore()
	if profile == localProfile {
		store = platformSecretStore()
	}
	if err != nil || store == nil {
		// None can be kept there, which is known.
		signIns.mu.Lock()
		delete(signIns.unread, profile)
		signIns.mu.Unlock()
		return ""
	}
	secret, found, err := store.load(account)
	if err != nil {
		signIns.mu.Lock()
		signIns.failed[profile] = true
		signIns.mu.Unlock()
		return ""
	}
	if !found {
		secret = ""
	}
	signIns.mu.Lock()
	if !signIns.unread[profile] {
		// The window read or kept it meanwhile.
		secret = signIns.secrets[profile]
	}
	signIns.secrets[profile] = secret
	delete(signIns.unread, profile)
	signIns.readAtLast(profile)
	signIns.mu.Unlock()
	if windowHasTabs {
		// The row may have been told meanwhile that this one wasn't read.
		go tellTabsServers(false)
	}
	return secret
}

// signInsReadEvent tells the app's pages that what it keeps for a profile, its
// data, can be read now: they take the accounts there, and put beside them
// those signed in to meanwhile (web/src/lib/keptSignIns.ts followKeptSignIn).
const signInsReadEvent = "leafen:kept-sign-ins-read"

// readAtLast tells them once a read succeeded after one that failed; held
// under mu.
func (signIns *noticeSignIns) readAtLast(profile string) {
	if signIns.failed[profile] {
		delete(signIns.failed, profile)
		go tellPages(signInsReadEvent, map[string]string{"profile": profile})
	}
}

// readAgain has a profile whose sign-ins couldn't be read read once more, as
// the person opens something of its: the secret storage may be unlocked since.
func (signIns *noticeSignIns) readAgain(profile string) {
	signIns.mu.Lock()
	if signIns.unread[profile] && !signIns.reading[profile] {
		signIns.read[profile] = false
	}
	signIns.mu.Unlock()
	signIns.secret(profile)
}

// accounts are the accounts the app keeps a sign-in of on a server, and
// whether that is known: what can't be read, or isn't what the window writes,
// says nothing of who is signed in.
func (signIns *noticeSignIns) accounts(profile string) ([]keptAccount, bool) {
	secret := signIns.secret(profile)
	accounts := keptAccounts(secret)
	signIns.mu.Lock()
	defer signIns.mu.Unlock()
	return accounts, !signIns.unread[profile] && (secret == "" || len(accounts) > 0)
}

func quietKey(profile, userID string) string { return profile + " " + userID }

func (signIns *noticeSignIns) setQuiet(profile, userID string, quiet bool) {
	key := quietKey(profile, userID)
	signIns.mu.Lock()
	signIns.load()
	if slices.Contains(signIns.file.Quiet, key) == quiet {
		signIns.mu.Unlock()
		return
	}
	if quiet {
		signIns.file.Quiet = append(signIns.file.Quiet, key)
	} else {
		signIns.file.Quiet = slices.DeleteFunc(signIns.file.Quiet, func(one string) bool { return one == key })
	}
	signIns.save()
	signIns.mu.Unlock()
	signIns.poke()
}

func (signIns *noticeSignIns) quiet(profile, userID string) bool {
	signIns.mu.Lock()
	defer signIns.mu.Unlock()
	signIns.load()
	return slices.Contains(signIns.file.Quiet, quietKey(profile, userID))
}

func (signIns *noticeSignIns) knowIdentities(identities map[string]string) {
	signIns.mu.Lock()
	defer signIns.mu.Unlock()
	signIns.load()
	changed := false
	for origin, identity := range identities {
		if checked, err := profileOrigin(origin); err != nil || checked != origin || identity == "" || len(identity) > 128 {
			continue
		}
		if signIns.file.Identities == nil {
			signIns.file.Identities = map[string]string{}
		}
		if signIns.file.Identities[origin] != identity {
			signIns.file.Identities[origin], changed = identity, true
		}
	}
	if changed {
		signIns.save()
	}
}

func (signIns *noticeSignIns) identity(origin string) string {
	signIns.mu.Lock()
	defer signIns.mu.Unlock()
	signIns.load()
	return signIns.file.Identities[origin]
}

// computerMark is the app's mark for this computer on one server: from a
// random seed of its own, a different one on each server, so nothing in it
// is the person's or the computer's and two servers can't match theirs.
// The menu bar names it as it asks, and the browser the app opens on that
// server's page carries it into its push subscription: that browser's
// pushes are left to the menu bar while it shows them.
func (signIns *noticeSignIns) computerMark(profile string) string {
	signIns.mu.Lock()
	defer signIns.mu.Unlock()
	signIns.load()
	if signIns.file.Seed == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("leafen-computer\x00" + signIns.file.Seed + "\x00" + profile))
	return base64.RawURLEncoding.EncodeToString(sum[:])[:22]
}
