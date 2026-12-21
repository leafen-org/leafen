package messenger

import (
	"encoding/base64"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/store"
)

// sealedForTests stands in for the server's key: it hides a secret from a
// look at the file, and opens only what it sealed.
var sealedForTests = store.Keys{
	Seal: func(value string) (string, error) {
		return "k:" + base64.StdEncoding.EncodeToString([]byte(value)), nil
	},
	Unseal: func(sealed string) (string, error) {
		kept, is := strings.CutPrefix(sealed, "k:")
		if !is {
			return "", errors.New("sealed with another key")
		}
		plain, err := base64.StdEncoding.DecodeString(kept)
		return string(plain), err
	},
}
