// Package ids makes and reads the messenger's IDs, which keep Slack's shape
// so that bots and scripts that hold IDs keep working: a letter saying what
// the thing is, then upper-case letters and digits.
//
// A person is named by their Leafen account: U and the account's ID in upper
// case, so no table pairs a person with their ID. A bot's user, which belongs
// to an app's installation and to no account, is a U-ID the messenger makes;
// so a U-ID's shape never says whether it is a person — the store's register
// of users does. Everything else the messenger makes gets its kind's letter
// and 15 random characters. IDs brought over from a Slack export keep their
// original value; the length of an ID says nothing about where it came from,
// so the store's unique keys, not the shape, keep a made ID from meeting a
// brought one.
package ids

import (
	"crypto/rand"
	"fmt"
	"strings"
)

// Kind is the letter an ID starts with.
type Kind byte

const (
	User         Kind = 'U'
	Channel      Kind = 'C'
	Group        Kind = 'G'
	Direct       Kind = 'D'
	File         Kind = 'F'
	Bot          Kind = 'B'
	App          Kind = 'A'
	UserGroup    Kind = 'S'
	Workspace    Kind = 'T'
	Organization Kind = 'E'
)

// randomLength is how many characters follow the letter of a made ID.
const randomLength = 15

const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// kinds are the letters New makes IDs of.
const kinds = "UCGDFBASTE"

// New is a fresh ID of a kind; a fresh U-ID is a bot's user, a person's ID
// being their account's (OfAccount).
func New(kind Kind) (string, error) {
	if !strings.ContainsRune(string(kinds), rune(kind)) {
		return "", fmt.Errorf("ids: no kind %q", kind)
	}
	return Named(string(rune(kind)), randomLength)
}

// Named is a fresh ID of something the Web API names by more than a letter — a
// tab (Ct), a draft (Dr), a list's column (Col) — with as many random
// characters after it as asked.
func Named(prefix string, length int) (string, error) {
	id := []byte(prefix)
	random := make([]byte, 2*length)
	for len(id) < len(prefix)+length {
		if _, err := rand.Read(random); err != nil {
			return "", err
		}
		for _, b := range random {
			// Bytes past the last whole run of the alphabet are skipped, so
			// every character is equally likely.
			if int(b) >= 256-256%len(alphabet) || len(id) == len(prefix)+length {
				continue
			}
			id = append(id, alphabet[int(b)%len(alphabet)])
		}
	}
	return string(id), nil
}

// OfAccount is the messenger's ID of a Leafen account.
func OfAccount(accountID string) string {
	return string(User) + strings.ToUpper(accountID)
}

// Account is the Leafen account a U-ID would name if it is a person's, false
// when it is not of OfAccount's shape. A bot's user has the same shape, so only
// the store's register of users says whether the ID is a person's.
func Account(userID string) (string, bool) {
	if len(userID) < 2 || userID[0] != byte(User) {
		return "", false
	}
	rest := userID[1:]
	for _, c := range rest {
		if !strings.ContainsRune(alphabet, c) {
			return "", false
		}
	}
	return strings.ToLower(rest), true
}
