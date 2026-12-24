package main

import (
	"errors"
	"strings"
)

// The packaged app keeps its list of other servers' accounts in the
// platform's secret storage too, one item a server beside its sign-in, and
// its window reads and writes it here (web/src/lib/keptProfileList.ts): a
// phone's apps of one maker share that storage, so a server account added
// in one shows in the others. The window's own storage keeps the list too
// and is what it reads at once. The app's own server is each app's own and
// has no item here.

// accountListService names the items that hold the list.
const accountListService = "org.leafen.app.accounts"

// maxAccountEntryBytes bounds one server's entry: Windows' Credential
// Manager keeps 2,560 bytes an item.
const maxAccountEntryBytes = 2048

var errAccountEntryTooLarge = errors.New("the account entry is too large to keep")

// accountStore is a secret store whose items can be listed.
type accountStore interface {
	secretStore
	// list gives the accounts of every item the store keeps.
	list() ([]string, error)
}

// AccountList is the list as kept: each server's entry by its origin, and
// the place it is kept under — "" for the person's own app, a development
// build's data folder digest otherwise (appItemAccount), so that a window's
// storage one such build shares with another reads each one's list apart.
type AccountList struct {
	Place   string            `json:"place"`
	Entries map[string]string `json:"entries"`
}

// keptAccountOrigin gives the server an item of the list names for this
// build, or false for another build's item.
func keptAccountOrigin(account string) (string, bool) {
	name := account
	if digest := dataDigest(); digest != "" {
		var cut bool
		if name, cut = strings.CutSuffix(account, ":"+digest); !cut {
			return "", false
		}
	}
	origin, err := profileOrigin(name)
	if err != nil || origin != name {
		return "", false
	}
	// A development build's item is its origin and digest, which reads as a
	// second port: the person's own app never reads one, which macOS would
	// ask the person about.
	host := origin[strings.Index(origin, "://")+3:]
	if !strings.HasPrefix(host, "[") && strings.Count(host, ":") > 1 {
		return "", false
	}
	return origin, true
}

// accountItem checks that a profile is another server's origin and names
// its item in the list.
func accountItem(profile string) (string, error) {
	origin, err := profileOrigin(profile)
	if err != nil {
		return "", err
	}
	return appItemAccount(origin), nil
}

// ListAccounts gives the list of other servers' accounts as kept.
func (broker *CredentialBroker) ListAccounts() (AccountList, error) {
	if broker.accounts == nil {
		return AccountList{}, errCredentialStore
	}
	broker.mu.Lock()
	defer broker.mu.Unlock()
	accounts, err := broker.accounts.list()
	if err != nil {
		return AccountList{}, err
	}
	list := AccountList{Place: dataDigest(), Entries: map[string]string{}}
	for _, account := range accounts {
		origin, ours := keptAccountOrigin(account)
		if !ours {
			continue
		}
		entry, found, err := broker.accounts.load(account)
		if err != nil {
			// One that can't be read is not read as gone.
			return AccountList{}, err
		}
		if found {
			list.Entries[origin] = entry
		}
	}
	noticeServersReached(list.Entries, true)
	return list, nil
}

// KeepAccount keeps a server's entry in the list in place of the one kept before.
func (broker *CredentialBroker) KeepAccount(profile, entry string) error {
	account, err := accountItem(profile)
	if err != nil {
		return err
	}
	if entry == "" || len(entry) > maxAccountEntryBytes {
		return errAccountEntryTooLarge
	}
	if broker.accounts == nil {
		return errCredentialStore
	}
	broker.mu.Lock()
	defer broker.mu.Unlock()
	if err := broker.accounts.save(account, entry); err != nil {
		return err
	}
	origin, _ := profileOrigin(profile)
	noticeServersReached(map[string]string{origin: entry}, false)
	return nil
}

// DropAccount takes a server out of the list; one never kept is already out.
func (broker *CredentialBroker) DropAccount(profile string) error {
	account, err := accountItem(profile)
	if err != nil {
		return err
	}
	if broker.accounts == nil {
		return errCredentialStore
	}
	broker.mu.Lock()
	defer broker.mu.Unlock()
	return broker.accounts.forget(account)
}
