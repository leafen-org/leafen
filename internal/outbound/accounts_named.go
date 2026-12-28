package outbound

import (
	"regexp"
	"strings"
)

// A person may connect several accounts of one login (oauth.go), or give
// several of one credential (credentials.go) — their work's calendar and their
// own. The app names each: KEY:NAME wherever it writes KEY, as in
// {{oauth:example:work}}. KEY alone is the one it had before accounts had
// names, and is never one of the others: an app that names none acts as no
// account it wasn't told of, whichever its person lets go of.

const (
	namedKey  = `[a-z][a-zA-Z0-9_-]{0,47}`
	namedAs   = `[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}`
	nameApart = ":"
)

var accountNamed = regexp.MustCompile(`^(` + namedKey + `)(?:` + nameApart + `(` + namedAs + `))?$`)

// AccountNamed reads KEY or KEY:NAME: a login or credential of the app's, and
// which account of it, "" for KEY alone.
func AccountNamed(named string) (key, account string, ok bool) {
	parts := accountNamed.FindStringSubmatch(named)
	if parts == nil {
		return "", "", false
	}
	return parts[1], parts[2], true
}

// keyOf is the login or credential a name is of.
func keyOf(named string) string {
	key, _, _ := strings.Cut(named, nameApart)
	return key
}

// NameAccount is the name of an account of a login or credential, KEY for "".
func NameAccount(key, account string) string {
	if account == "" {
		return key
	}
	return key + nameApart + account
}

// Named is what the app calls the account the login is for now: Key, or KEY:NAME.
func (provider Provider) Named() string { return NameAccount(provider.Key, provider.Account) }
