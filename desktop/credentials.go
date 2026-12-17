package main

import (
	"errors"
	"net/url"
	"sync"
)

// CredentialBroker keeps the packaged app's sign-ins on other Leafen servers
// in the platform's secret storage: the packaged client owns the complete
// profile registry and its credentials, and gives its window only
// the active profile's when the window asks. A profile is a server's origin.
// The window calls it through Wails' bindings; Android's window has the
// app's own Keystore store instead (LeafenCredentials.java). A computer's
// app keeps its own server's sign-in too, under the "local" profile; a phone
// app runs no server, so it takes no such profile (one an earlier phone app
// kept stays in the keychain, unread). Each call has the
// store to itself, as an item's update and its first add are two steps. A
// desktop's menu bar hears what is kept, read and dropped, and asks those
// servers for the person's notices (notices_sign_ins_desktop.go). It keeps
// the list of those servers' accounts beside their sign-ins as well
// (credentials_accounts.go), which a phone's apps of one maker share.
type CredentialBroker struct {
	store secretStore
	// shared keeps other servers' sign-ins, where the platform shares them
	// between a maker's apps; store keeps them where it is nil.
	shared   secretStore
	accounts accountStore
	mu       sync.Mutex
}

// secretStore is the platform's secret storage, by account name.
type secretStore interface {
	load(account string) (secret string, found bool, err error)
	save(account, secret string) error
	forget(account string) error
}

// credentialService names the app's items in the platform's secret storage.
const credentialService = "org.leafen.app.profile"

const maxCredentialBytes = 16 << 10

var (
	errCredentialProfile  = errors.New("a profile is a Leafen server's origin or the app's own")
	errCredentialTooLarge = errors.New("the login is too large to keep")
	errCredentialStore    = errors.New("this platform keeps no logins")
)

func newCredentialBroker() *CredentialBroker {
	return &CredentialBroker{store: platformSecretStore(), shared: sharedSecretStore(), accounts: accountListStore()}
}

// storeFor is the store that keeps a profile's sign-in: another server's
// in the shared store, the app's own server's in the app's own.
func (broker *CredentialBroker) storeFor(profile string) secretStore {
	if profile != localProfile && broker.shared != nil {
		return broker.shared
	}
	return broker.store
}

// localProfile is the app's own server's profile, kept under one name as
// that server's address can change.
const localProfile = "local"

// profileOrigin checks that a profile is a Leafen server's http(s) origin
// and gives it as one.
func profileOrigin(profile string) (string, error) {
	parsed, err := url.Parse(profile)
	if err != nil || len(profile) > 512 || (parsed.Scheme != "https" && parsed.Scheme != "http") ||
		parsed.Host == "" || parsed.User != nil || (parsed.Path != "" && parsed.Path != "/") ||
		parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errCredentialProfile
	}
	return parsed.Scheme + "://" + parsed.Host, nil
}

// profileAccount checks that a profile is an http(s) origin, or the app's
// own server's where the app carries one, and names its item.
func profileAccount(profile string) (string, error) {
	if profile == localProfile {
		if !ownServerBuilt {
			return "", errCredentialProfile
		}
		return appItemAccount(localProfile), nil
	}
	origin, err := profileOrigin(profile)
	if err != nil {
		return "", err
	}
	return appItemAccount(origin), nil
}

// appItemAccount names one of the app's items in the platform's secret
// storage. A development build pointed at other data keeps all of its items
// apart — its own server's sign-in, other servers' and its proxy's password —
// by the data folder's digest after the name: two such builds of one person,
// on one computer, otherwise shared another server's sign-in, and each
// signed the other out. The person's own app sets no data folder, so its
// items keep their plain names.
func appItemAccount(name string) string {
	if digest := dataDigest(); digest != "" {
		return name + ":" + digest
	}
	return name
}

// Load gives a profile's kept sign-in, or "" when none is kept.
func (broker *CredentialBroker) Load(profile string) (string, error) {
	account, err := profileAccount(profile)
	if err != nil {
		return "", err
	}
	store := broker.storeFor(profile)
	if store == nil {
		return "", errCredentialStore
	}
	broker.mu.Lock()
	defer broker.mu.Unlock()
	secret, found, err := store.load(account)
	if err != nil {
		return "", err
	}
	if !found {
		secret = ""
	}
	noticeSignInKept(profile, secret)
	return secret, nil
}

// Save keeps a profile's sign-in in place of the one kept before.
func (broker *CredentialBroker) Save(profile, secret string) error {
	account, err := profileAccount(profile)
	if err != nil {
		return err
	}
	if len(secret) > maxCredentialBytes {
		return errCredentialTooLarge
	}
	store := broker.storeFor(profile)
	if store == nil {
		return errCredentialStore
	}
	broker.mu.Lock()
	defer broker.mu.Unlock()
	if secret == "" {
		err = store.forget(account)
	} else {
		err = store.save(account, secret)
	}
	if err == nil {
		noticeSignInKept(profile, secret)
	}
	return err
}

// Asking tells whether macOS shows its own permission prompt now. On a Mac,
// reading an item another build kept — one signed otherwise, as a
// development build's or one from before the app was signed — waits for the
// person to answer that prompt (2026-11-24: a Developer ID build read its own
// items and its update's without one), and the window, which can't see it,
// asks this while a call is slow to answer so it can say what it waits for
// (web/src/lib/keychainPrompt.ts). It takes no turn with the other calls.
func (broker *CredentialBroker) Asking() bool {
	return systemPromptShowing()
}

// ReadyWebKitKey reads the key WebKit keeps in the keychain for the keys a
// page stores (its WebCrypto master key), before the page's step that has
// WebKit read it. WebKit's own read, when macOS asks first, stops the page's
// script until the prompt is answered, so the page can't say what it waits
// for; read here first, the prompt comes while the window still can. The
// key is only read, and dropped.
func (broker *CredentialBroker) ReadyWebKitKey() {
	readWebKitKey()
}

// Forget drops a profile's kept sign-in; one never kept is already gone.
func (broker *CredentialBroker) Forget(profile string) error {
	account, err := profileAccount(profile)
	if err != nil {
		return err
	}
	store := broker.storeFor(profile)
	if store == nil {
		return errCredentialStore
	}
	broker.mu.Lock()
	defer broker.mu.Unlock()
	if err := store.forget(account); err != nil {
		return err
	}
	noticeSignInKept(profile, "")
	return nil
}
