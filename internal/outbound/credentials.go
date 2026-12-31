package outbound

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// Credentials people give an app — a mail account's user name and password
// — which a person types into a window Leafen draws outside the app's frame,
// and Leafen seals. The app never sees them: its worker writes
// {{credential:KEY.FIELD}} to a socket or a relay header whose entry names
// the credential, and Leafen fills it in a run made for that person; the
// fields marked secret are masked in what comes back (a user name, often in
// the mail itself, isn't). |quoted and |base64 after the field give it as a
// protocol needs it (an IMAP quoted string, SMTP's base64), and two fields
// joined, KEY.USER:PASSWORD|base64, give HTTP Basic's. One of several accounts
// a person gave is KEY:NAME.FIELD (accounts_named.go).

// SecretMin is the fewest characters a secret field holds: one shorter
// isn't masked, as it would mask the same letters everywhere. The windows'
// words name it (credential.short).
const SecretMin = 4

var (
	credentialPattern = regexp.MustCompile(`\{\{credential:(` + namedKey + `(?:` + nameApart + namedAs + `)?)\.(` + namedKey + `)(?::(` + namedKey + `))?(?:\|(quoted|base64))?\}\}`)

	// ErrCredentialRefused is a credential a run may not use where it asked.
	ErrCredentialRefused = errors.New("the credential can't be used here")
)

// Mentions says text names a credential.
func Mentions(text string) bool { return strings.Contains(text, "{{credential:") }

// Credentials fills a run's credentials and masks what it filled.
type Credentials struct {
	// Open is a credential's values by field for the person the run is
	// for, by what the app names it (KEY, or KEY:NAME), once the caller
	// found the app declares it, the administrator let people give it and
	// the person gave it; it notes the use.
	Open func(key string) (map[string]string, error)
	// Secret says a credential's field is marked secret.
	Secret func(key, field string) bool
	// Told says a run is told whom Leafen logged it in as with a credential
	// (its user), nil for none.
	Told func(key string) bool

	mu sync.Mutex
	// What it filled from secret fields, as written, to mask coming back.
	secrets []string
}

// Fill replaces each {{credential:KEY.FIELD}} with the person's value; the
// entry it goes to must name the credential.
func (filler *Credentials) Fill(text string, allowed []string) (string, error) {
	return filler.fill(text, allowed, false)
}

// Measure is how many bytes text comes to once filled, for a protocol that
// writes a length before the bytes (an IMAP literal); nothing is sent. Only
// fields not marked secret are measured, so a secret's length stays unknown
// to the run.
func (filler *Credentials) Measure(text string, allowed []string) (int, error) {
	filled, err := filler.fill(text, allowed, true)
	return len(filled), err
}

func (filler *Credentials) fill(text string, allowed []string, plainOnly bool) (string, error) {
	if filler == nil || filler.Open == nil {
		return "", fmt.Errorf("%w: only a run for a person carries their credentials", ErrCredentialRefused)
	}
	filler.mu.Lock()
	defer filler.mu.Unlock()
	secret := func(key, field string) bool { return filler.Secret != nil && filler.Secret(keyOf(key), field) }
	// Read anew for each text, and once for one that names it often: what its
	// person took back, or gave again, isn't what a run goes on with for its hour.
	opened, failure := map[string]map[string]string{}, error(nil)
	filled := credentialPattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := credentialPattern.FindStringSubmatch(match)
		key, field, paired, form := parts[1], parts[2], parts[3], parts[4]
		if !oneOf(keyOf(key), allowed) {
			failure = fmt.Errorf("%w: this address doesn't take the %s credential", ErrCredentialRefused, key)
			return ""
		}
		values, held := opened[key]
		if !held {
			var err error
			if values, err = filler.Open(key); err != nil {
				failure = err
				return ""
			}
			opened[key] = values
		}
		value, ok := values[field]
		if !ok {
			failure = fmt.Errorf("%w: the %s credential has no %s", ErrCredentialRefused, key, field)
			return ""
		}
		hidden := secret(key, field)
		if plainOnly && (hidden || paired != "" && secret(key, paired)) {
			failure = fmt.Errorf("%w: a secret field isn't measured", ErrCredentialRefused)
			return ""
		}
		filler.remember(hidden, value)
		if paired != "" {
			// Two fields as HTTP Basic joins them: "user:password".
			other, ok := values[paired]
			if !ok {
				failure = fmt.Errorf("%w: the %s credential has no %s", ErrCredentialRefused, key, paired)
				return ""
			}
			pairedHidden := secret(key, paired)
			filler.remember(pairedHidden, other)
			value, hidden = value+":"+other, hidden || pairedHidden
			filler.remember(hidden, value)
		}
		switch form {
		case "quoted":
			value = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`
		case "base64":
			value = base64.StdEncoding.EncodeToString([]byte(value))
		}
		filler.remember(hidden, value)
		return value
	})
	if failure != nil {
		return "", failure
	}
	if Mentions(filled) {
		return "", fmt.Errorf("%w: a credential named in the wrong form", ErrCredentialRefused)
	}
	return filled, nil
}

// namedIn are the credentials a text names, as it names them.
func namedIn(text string) []string {
	keys := []string{}
	for _, match := range credentialPattern.FindAllStringSubmatch(text, -1) {
		keys = append(keys, match[1])
	}
	return keys
}

func (filler *Credentials) remember(secret bool, value string) {
	if secret && len(value) >= SecretMin && !oneOf(value, filler.secrets) {
		filler.secrets = append(filler.secrets, value)
	}
}

// Pass masks what a socket sent for the run: each secret it filled becomes
// as many asterisks, so a protocol that counts bytes still can; an end that
// may be the start of one waits for the rest — however small the reads — and
// is masked when the connection ends.
func (filler *Credentials) Pass(pending []byte, ended bool) ([]byte, []byte) {
	if filler == nil {
		return pending, nil
	}
	filler.mu.Lock()
	defer filler.mu.Unlock()
	if len(filler.secrets) == 0 {
		return pending, nil
	}
	masked := append([]byte(nil), pending...)
	for _, secret := range filler.secrets {
		masked = bytes.ReplaceAll(masked, []byte(secret), bytes.Repeat([]byte("*"), len(secret)))
	}
	hold := 0
	for _, secret := range filler.secrets {
		for size := min(len(secret)-1, len(masked)); size > hold; size-- {
			if bytes.HasSuffix(masked, []byte(secret[:size])) {
				hold = size
				break
			}
		}
	}
	if ended {
		copy(masked[len(masked)-hold:], bytes.Repeat([]byte("*"), hold))
		return masked, nil
	}
	return masked[:len(masked)-hold], append([]byte(nil), masked[len(masked)-hold:]...)
}

// Values are the secrets the run filled, masked where the relay masks.
func (filler *Credentials) Values() []string {
	if filler == nil {
		return nil
	}
	filler.mu.Lock()
	defer filler.mu.Unlock()
	return append([]string(nil), filler.secrets...)
}
