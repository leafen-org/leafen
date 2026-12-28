package directory

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory/store"
)

// The logs an administrator reads — this one of what administrators change,
// and a service's of what people do with its files — say from which address
// each thing was done from when an administrator turns that on: where someone
// is says whether they are at work, at home or on their way, so a server keeps
// none of it until it is told to, an updated one as a new one. One setting of
// the whole organization goes for every log. Turned off, nothing more is kept;
// what was kept stays with its events.

// logAddresses is that setting. Turning it on or off is an administrator's own
// to do, signed in, and so is reading the addresses (AddressTold): no key of
// theirs, an agent's or a program's, does either.
const logAddresses = store.LogAddresses

func logAddressesSetting() Setting {
	return Setting{Type: logAddresses, TopOnly: true, SignedIn: true, Since: "enabledTime", Defaults: Values{"enabled": false, "enabledTime": ""}}
}

// KeepsAddresses says whether the logs keep addresses now; a setting that
// can't be read keeps none.
func (directory *Directory) KeepsAddresses(ctx context.Context) bool {
	values, err := directory.Setting(ctx, "", logAddresses)
	return err == nil && values.Flag("enabled")
}

// AddressToKeep is where the request of a context came from, for a log to
// keep with what it did: "" while no administrator has it kept, or for a
// request no one sent.
func (directory *Directory) AddressToKeep(ctx context.Context) string {
	if address := account.AddressOf(ctx); address != "" && directory.KeepsAddresses(ctx) {
		return address
	}
	return ""
}

// ErrAddressesUntold is a key that asks for one address's events.
var ErrAddressesUntold = errors.New("directory: the addresses in the logs are told to an administrator logged in, not to a key of theirs")

// AddressTold is an event's address as a log tells it to whoever asks, whom
// the log's own route let in: to an administrator signed in, and to no key of
// theirs. hidden is one everyone behind the same port mapping has, which says
// nothing of who it was.
func (directory *Directory) AddressTold(who account.Identity, address string) (told string, hidden bool) {
	if address == "" || !signedIn(who) {
		return "", false
	}
	hides := directory.server().AddressHidden
	return address, hides != nil && hides(address)
}

// AddressAsked is the address whose events alone are asked for, typed by
// whoever asks, as a log keeps one.
func (directory *Directory) AddressAsked(who account.Identity, typed string) (string, error) {
	if typed != "" && !signedIn(who) {
		return "", ErrAddressesUntold
	}
	return account.WrittenAddress(typed), nil
}

// AddressesHidden says whether whoever asks came here from an address everyone
// behind the same port mapping has: the logs would keep that one of them all.
func (directory *Directory) AddressesHidden(ctx context.Context) bool {
	who, _ := account.FromContext(ctx)
	_, hidden := directory.AddressTold(who, account.AddressOf(ctx))
	return hidden
}

// signedIn says whether a request is a person's own, by their sign-in, not a
// key's, an app password's or an app's.
func signedIn(who account.Identity) bool {
	return who.UserID != "" && !who.Key() && who.PasswordID == "" && who.App.ID == ""
}
