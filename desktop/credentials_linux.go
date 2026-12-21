//go:build linux && !android

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/zalando/go-keyring"
)

// keyringStore keeps sign-ins in the desktop's Secret Service (GNOME Keyring,
// KWallet): the items of one service. Where there is none, or it has no
// keyring yet, they are in a file beside the app's data only the person can
// read, as browsers keep them there; what was kept there goes to the Secret
// Service once it can.
type keyringStore struct{ service string }

func systemSecretStore() secretStore { return keyringStore{service: credentialService} }

// systemSharedSecretStore keeps other servers' sign-ins: Linux apps share no store,
// so they are the app's own as the rest.
func systemSharedSecretStore() secretStore { return keyringStore{service: credentialService} }

// systemAccountListStore keeps the list of other servers' accounts.
func systemAccountListStore() accountStore { return keyringStore{service: accountListService} }

// The Secret Service's own names.
const (
	secretServiceName = "org.freedesktop.secrets"
	secretServicePath = dbus.ObjectPath("/org/freedesktop/secrets")
	loginKeyring      = dbus.ObjectPath("/org/freedesktop/secrets/collection/login")
)

// secretServiceThere says whether the desktop runs a Secret Service, or
// starts one when asked, that has a keyring to keep items in: the person's
// login one or a default one. An account the desktop logs in without a
// password has none till an app has the person make one. Asking unlocks
// nothing and shows the person nothing.
var secretServiceThere = sync.OnceValue(func() bool {
	session, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	runs := false
	for _, ask := range []string{"ListNames", "ListActivatableNames"} {
		var names []string
		runs = runs || session.BusObject().Call("org.freedesktop.DBus."+ask, 0).Store(&names) == nil && slices.Contains(names, secretServiceName)
	}
	if !runs {
		return false
	}
	service := session.Object(secretServiceName, secretServicePath)
	if keyrings, err := service.GetProperty("org.freedesktop.Secret.Service.Collections"); err == nil {
		if paths, _ := keyrings.Value().([]dbus.ObjectPath); slices.Contains(paths, loginKeyring) {
			return true
		}
	}
	var chosen dbus.ObjectPath
	return service.Call("org.freedesktop.Secret.Service.ReadAlias", 0, "default").Store(&chosen) == nil && chosen != "" && chosen != "/"
})

// errSecretsAway: what the app put in the Secret Service is there yet, and the
// service isn't: one that isn't running, or has no keyring open.
var errSecretsAway = errors.New("the desktop's keyring, which keeps the login, isn't there now")

// load gives an item, and an error where it can't be told whether there is
// one, which is not that there is none.
func (store keyringStore) load(account string) (string, bool, error) {
	if !secretServiceThere() {
		kept, err := keptSecrets.peek()
		if err != nil {
			return "", false, err
		}
		if secret, found := kept.Secrets[store.service][account]; found {
			return secret, true, nil
		}
		if slices.Contains(kept.Names[store.service], account) {
			return "", false, errSecretsAway
		}
		return "", false, nil
	}
	kept, unread := keptSecrets.settle()
	if unread == nil {
		// What the service couldn't take yet of what was kept or let go of
		// while it was away, which is the later.
		if secret, found := kept.Secrets[store.service][account]; found {
			return secret, true, nil
		}
		if slices.Contains(kept.Gone[store.service], account) {
			return "", false, nil
		}
	}
	secret, err := keyring.Get(store.service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		// A later one may be in the file that couldn't be read.
		return "", false, unread
	}
	if err != nil {
		return "", false, err
	}
	return secret, true, nil
}

func (store keyringStore) save(account, secret string) error {
	if !secretServiceThere() {
		return keptSecrets.change(func(kept *secretsKept) {
			kept.name(store.service, account)
			if kept.Secrets[store.service] == nil {
				kept.Secrets[store.service] = map[string]string{}
			}
			kept.Secrets[store.service][account] = secret
		})
	}
	if err := keyring.Set(store.service, account, secret); err != nil {
		return err
	}
	return keptSecrets.change(func(kept *secretsKept) {
		kept.name(store.service, account)
		kept.unkeep(store.service, account)
	})
}

func (store keyringStore) forget(account string) error {
	there := secretServiceThere()
	if there {
		if err := keyring.Delete(store.service, account); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return err
		}
	}
	return keptSecrets.change(func(kept *secretsKept) {
		named := slices.Contains(kept.Names[store.service], account)
		leave(kept.Names, store.service, account)
		kept.unkeep(store.service, account)
		leave(kept.Gone, store.service, account)
		if !there && named {
			kept.Gone[store.service] = append(kept.Gone[store.service], account)
		}
	})
}

// list gives the accounts of the service's items. The Secret Service gives an
// app its items only by name, so the names are kept beside the app's data; a
// file that can't be read gives none, which is not that there are none.
func (store keyringStore) list() ([]string, error) {
	read := keptSecrets.peek
	if secretServiceThere() {
		read = keptSecrets.settle
	}
	kept, err := read()
	if err != nil {
		return nil, err
	}
	return slices.Clone(kept.Names[store.service]), nil
}

// secretsFile keeps the names of what the app put in the Secret Service, by
// service, and the sign-ins themselves where there is none. It is read whole
// and written whole, never over a file that couldn't be read: the names in it
// are the one way to the items in the service.
type secretsFile struct{ mu sync.Mutex }

var keptSecrets = &secretsFile{}

const secretsFileName = "sign-ins.json"

type secretsKept struct {
	Names   map[string][]string          `json:"names"`
	Secrets map[string]map[string]string `json:"secrets,omitempty"`
	// Gone are the items let go of while the Secret Service was away, which it
	// lets go of too once it is back.
	Gone map[string][]string `json:"gone,omitempty"`
}

// name has an item named as kept, and not let go of.
func (kept *secretsKept) name(service, account string) {
	if !slices.Contains(kept.Names[service], account) {
		kept.Names[service] = append(kept.Names[service], account)
	}
	leave(kept.Gone, service, account)
}

// unkeep takes an item's login out of the file, and the service out with its
// last.
func (kept *secretsKept) unkeep(service, account string) {
	delete(kept.Secrets[service], account)
	if len(kept.Secrets[service]) == 0 {
		delete(kept.Secrets, service)
	}
}

// leave takes an item's name out of a service's, and the service out with
// its last.
func leave(names map[string][]string, service, account string) {
	var left []string
	for _, each := range names[service] {
		if each != account {
			left = append(left, each)
		}
	}
	if len(left) == 0 {
		delete(names, service)
		return
	}
	names[service] = left
}

// open reads the file, and says why one that is there couldn't be.
func (file *secretsFile) open() (secretsKept, error) {
	kept := secretsKept{}
	path, err := besideData(secretsFileName)
	if err == nil {
		var data []byte
		if data, err = os.ReadFile(path); err == nil {
			err = json.Unmarshal(data, &kept)
		} else if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	}
	if kept.Names == nil {
		kept.Names = map[string][]string{}
	}
	if kept.Secrets == nil {
		kept.Secrets = map[string]map[string]string{}
	}
	if kept.Gone == nil {
		kept.Gone = map[string][]string{}
	}
	return kept, err
}

// peek reads the file as it is now.
func (file *secretsFile) peek() (secretsKept, error) {
	file.mu.Lock()
	defer file.mu.Unlock()
	return file.open()
}

// change reads the file, changes it and writes it back if that changed it;
// a file that couldn't be read stays as it is, and says why.
func (file *secretsFile) change(do func(*secretsKept)) error {
	file.mu.Lock()
	defer file.mu.Unlock()
	kept, err := file.open()
	if err != nil {
		return err
	}
	before, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	do(&kept)
	after, err := json.Marshal(kept)
	if err != nil || string(after) == string(before) {
		return err
	}
	return file.keep(after)
}

// settle hands the Secret Service, once it is there, what the file kept
// while it was away — a login kept then is the later one, and leaves the file
// as it goes there — and has it let go of what was let go of meanwhile. It
// gives the file as it is then, with what the service couldn't take yet, or
// why the file couldn't be read.
func (file *secretsFile) settle() (secretsKept, error) {
	kept, err := file.peek()
	if err != nil {
		return kept, err
	}
	type item struct{ service, account string }
	var moved, letGo []item
	for service, secrets := range kept.Secrets {
		for account, secret := range secrets {
			if keyring.Set(service, account, secret) == nil {
				moved = append(moved, item{service, account})
			}
		}
	}
	for service, gone := range kept.Gone {
		for _, account := range gone {
			if err := keyring.Delete(service, account); err == nil || errors.Is(err, keyring.ErrNotFound) {
				letGo = append(letGo, item{service, account})
			}
		}
	}
	if len(moved)+len(letGo) == 0 {
		return kept, nil
	}
	settled := func(kept *secretsKept) {
		for _, each := range moved {
			kept.name(each.service, each.account)
			kept.unkeep(each.service, each.account)
		}
		for _, each := range letGo {
			leave(kept.Gone, each.service, each.account)
		}
	}
	settled(&kept)
	return kept, file.change(settled)
}

// keep writes the file's new text in place of the old at once, on the disk
// before it takes the old one's name: a cut in power leaves the one or the
// other.
func (file *secretsFile) keep(data []byte) error {
	path, err := besideData(secretsFileName)
	if err != nil {
		return err
	}
	temporary := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	written, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := written.Write(data); err != nil {
		_ = written.Close()
		return err
	}
	if err := errors.Join(written.Sync(), written.Close()); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}
