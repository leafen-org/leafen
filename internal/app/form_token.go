package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const formTokenPrefix = "lfm_"

func formToken(app core.App, linkID string) (string, error) {
	secret, err := administratorSettingsSecret(app)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("leafen-form-link-v1\x00" + linkID))
	return formTokenPrefix + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func validFormToken(token string) bool {
	if len(token) != len(formTokenPrefix)+43 || !strings.HasPrefix(token, formTokenPrefix) {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(token, formTokenPrefix))
	return err == nil && len(decoded) == sha256.Size
}

func formTokenDigest(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

// formLinkAddress is a form's whole address, as Copy form link copies it: the
// server's own address, as a page's public_url and the links a person opens
// name it (outwardServerOrigin), then /form/ and its token. An agent that
// configured the form hands it on as it is, building none.
func formLinkAddress(request *http.Request, token string) (string, error) {
	origin, err := outwardServerOrigin(request)
	if err != nil {
		return "", err
	}
	return origin + pagesAddress("/form/"+url.PathEscape(token)), nil
}
