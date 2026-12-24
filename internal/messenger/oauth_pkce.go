package messenger

import (
	"crypto/sha256"
	"encoding/base64"
	"net/url"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// PKCE for an app's installing address: an app that opted in
// (oauth_config.pkce_enabled, for good) may trade its code with the verifier of
// the code's challenge alone, without its client secret, and may send people
// back to an address of its own scheme (a desktop app's), only with a
// challenge. Such an address — and, for an app that opted in, this computer's —
// is a desktop one, which asks for no bot: people alone let the app in. A
// verifier given is always checked.

// pkceSendsBack refuses sending people back to a desktop address with the
// app's bot asked for, and to an address of the app's own scheme without a
// code challenge.
func pkceSendsBack(manifest appdoc.Manifest, redirect, challenge string, bot []string) error {
	if appdoc.Desktop(redirect, manifest.OAuth.PKCE) && len(bot) > 0 {
		return slackapi.Refuse("bot_scopes_on_non_web_redirect")
	}
	if back, err := url.Parse(redirect); err == nil && back.Scheme != "https" && back.Scheme != "http" && challenge == "" {
		return slackapi.Refuse("invalid_code_challenge")
	}
	return nil
}

// codeProved says whether a code is traded by its app: by the verifier of
// its challenge, checked whenever given or the client secret isn't, or by
// the client secret (checked before).
func codeProved(granted store.Grant, verifier, secret string) error {
	if granted.Challenge != "" && (verifier != "" || secret == "") {
		if sum := sha256.Sum256([]byte(verifier)); base64.RawURLEncoding.EncodeToString(sum[:]) != granted.Challenge {
			return slackapi.Refuse("invalid_code_verifier")
		}
		return nil
	}
	if secret == "" {
		return slackapi.Refuse("bad_client_secret")
	}
	return nil
}
