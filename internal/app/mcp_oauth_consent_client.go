package app

import (
	"net/url"
	"strings"

	"golang.org/x/net/idna"
)

// What a consent card says of the program asking, besides the name it goes
// by: where the person's browser takes the code once they allow it, and
// what vouches for that name. Anyone may register a client here without
// signing in (/oauth/register), under any name and with any https address
// to return to — an app a person registers is the same, its name theirs to
// give — so a registered client's name is only what it calls itself, and a
// link to its consent is all it takes to ask. A client named by the address
// of its metadata document (Claude's published identity) is vouched for by
// that address's domain, which published its name and the addresses it
// returns to. The card shows both in place: the host the code goes to, and
// the domain or the lack of one beside the name, so the person sees the
// address it returns to. Only where the harm lies — a name nothing
// vouches for sending the code off the computer that started the connection
// — does the person tick that they know that address before allowing, once;
// a loopback return (Claude Code, Codex)
// or a published identity (Claude) keeps its steps as they are.

// oauthConsentReturnPlace is the host a consent's code goes back to, and
// whether that is a program on the computer that started the connection (a
// loopback address, which the browser following the answer reaches on its
// own computer).
func oauthConsentReturnPlace(redirectURI string) (string, bool) {
	parsed, err := url.Parse(redirectURI)
	if err != nil {
		return "", false
	}
	return consentHostName(parsed.Hostname()), mcpLoopbackHost(parsed.Host)
}

// consentHostName is a host as a person reads it to check it: lower case,
// without a closing dot, in its ASCII form, so a look-alike letter from
// another alphabet shows as the xn-- name it is.
func consentHostName(host string) string {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if ascii, err := idna.Lookup.ToASCII(host); err == nil && ascii != "" {
		return ascii
	}
	return host
}

// mcpOAuthConsentClientOf is the client as its consent card names it.
func mcpOAuthConsentClientOf(client storedMCPOAuthClient, redirectURI string) mcpOAuthConsentClient {
	host, here := oauthConsentReturnPlace(redirectURI)
	named := mcpOAuthConsentClient{ID: client.ID, Name: client.ClientName, ReturnHost: host, ReturnsHere: here}
	if mcpOAuthClientIDIsMetadataAddress(client.ID) {
		if address, err := url.Parse(client.ID); err == nil {
			named.VerifiedDomain = consentHostName(address.Hostname())
		}
	}
	named.ConfirmReturn = named.VerifiedDomain == "" && !here
	return named
}
