//go:build windows

package main

import (
	"errors"
	"strings"

	"github.com/danieljoos/wincred"
	"github.com/zalando/go-keyring"
)

// keyringStore keeps sign-ins in Windows' Credential Manager: the items of
// one service.
type keyringStore struct{ service string }

func platformSecretStore() secretStore { return keyringStore{service: credentialService} }

// sharedSecretStore keeps other servers' sign-ins: Windows' apps share no
// store, so they are the app's own as the rest.
func sharedSecretStore() secretStore { return keyringStore{service: credentialService} }

// accountListStore keeps the list of other servers' accounts.
func accountListStore() accountStore { return keyringStore{service: accountListService} }

func (store keyringStore) load(account string) (string, bool, error) {
	secret, err := keyring.Get(store.service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return secret, true, nil
}

func (store keyringStore) save(account, secret string) error {
	return keyring.Set(store.service, account, secret)
}

func (store keyringStore) forget(account string) error {
	if err := keyring.Delete(store.service, account); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}

// list gives the accounts of the service's items, which go-keyring names
// "<service>:<account>".
func (store keyringStore) list() ([]string, error) {
	prefix := store.service + ":"
	items, err := wincred.FilteredList(prefix + "*")
	if err != nil {
		return nil, err
	}
	var accounts []string
	for _, item := range items {
		if account, found := strings.CutPrefix(item.TargetName, prefix); found && account != "" {
			accounts = append(accounts, account)
		}
	}
	return accounts, nil
}
