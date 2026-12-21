package v3

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
)

// Where a list read with no sign-in goes on from (anonymous_read.go openIn).
// It reads only so far each time, and may stop at an item it doesn't tell;
// the next page's token stands there all the same. So that a token tells
// nothing of such an item, neither its name nor its ID, it is the page's
// anchor sealed with a key of the server's, for the folder and the order it
// was given for: it is read back only for them, and no one can make one up.
// Like the addresses the server signs for a while (contentKey), the key is
// a new one each time the server starts, and a token from before is refused
// as any token that isn't one.

// pageSeal seals the tokens of lists read with no sign-in.
var pageSeal = func() cipher.AEAD {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	sealer, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return sealer
}()

// sealedFor is what a sealed token is bound to: the folder listed and the
// list's order, each of its keys and which way it goes.
func sealedFor(folder string, order []orderTerm) []byte {
	words := []string{folder}
	for _, term := range order {
		if term.descending {
			words = append(words, term.key+" desc")
		} else {
			words = append(words, term.key)
		}
	}
	return []byte(strings.Join(words, "\n"))
}

// sealAnchor is a page's token for a list read with no sign-in.
func sealAnchor(folder string, order []orderTerm, at *anchor) string {
	plain, _ := json.Marshal(at)
	nonce := make([]byte, pageSeal.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(pageSeal.Seal(nonce, nonce, plain, sealedFor(folder, order)))
}

// openAnchor reads such a token back, for the folder and the order it was
// given for and no other.
func openAnchor(token, folder string, order []orderTerm) (*anchor, bool) {
	if token == "" {
		return nil, true
	}
	sealed, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(sealed) < pageSeal.NonceSize() {
		return nil, false
	}
	size := pageSeal.NonceSize()
	plain, err := pageSeal.Open(nil, sealed[:size], sealed[size:], sealedFor(folder, order))
	if err != nil {
		return nil, false
	}
	return readAnchor(plain, len(order))
}
