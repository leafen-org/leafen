package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A door that doesn't take a credential of Leafen's own says what it is and
// where it is taken, not only that it is no good: told that alone, an agent
// took its key for revoked or the route for broken (an MCP key or a person's
// login sent to the Notion-compatible API, a personal access token sent to
// the MCP). Which credentials a door takes stays its own (the bearer reads of
// notion_page_authorization.go and mcp_transport.go); each door's refusal
// names what it takes (notionUnauthorized, writeMCPUnauthorized).

type leafenCredentialKind int

const (
	leafenCredentialOther leafenCredentialKind = iota
	leafenCredentialMCPKey
	leafenCredentialAppToken
	leafenCredentialLogin
	leafenCredentialNotionToken
)

// leafenCredentialKindOf reads which credential a token is: by its prefix,
// or a person's login where this server signed it for one of its people.
func leafenCredentialKindOf(app core.App, token string) leafenCredentialKind {
	switch {
	case token == "":
		return leafenCredentialOther
	case strings.HasPrefix(token, userKeyPrefix):
		return leafenCredentialMCPKey
	case strings.HasPrefix(token, mcpOAuthAccessPrefix):
		return leafenCredentialAppToken
	case strings.HasPrefix(token, notionAdminTokenSecretPrefix):
		return leafenCredentialOther
	case strings.HasPrefix(token, internalConnectionSecretPrefix):
		// A personal access token's prefix starts as an API token connection's.
		return leafenCredentialNotionToken
	}
	// dropped read: unread, the token is named as no credential of Leafen's and only its door's own refusal words go out — it is refused either way
	if record, err := app.FindAuthRecordByToken(token, core.TokenTypeAuth); err == nil && record.Collection().Name == "users" {
		return leafenCredentialLogin
	}
	return leafenCredentialOther
}

// use says what the credential is and where it is taken, or "" for one
// that isn't Leafen's own.
func (kind leafenCredentialKind) use() string {
	switch kind {
	case leafenCredentialMCPKey:
		return "a Leafen MCP key, for this server's MCP (" + nativeMCPPath + ")"
	case leafenCredentialAppToken:
		return "an app's Leafen OAuth token, for this server's own API (" + apiRoot + ") and MCP (" + nativeMCPPath + ")"
	case leafenCredentialLogin:
		return "a Leafen login's token, for this server's own API (" + apiRoot + ")"
	case leafenCredentialNotionToken:
		return "a Notion-compatible integration's token, for this server's Notion-compatible API (" + pagesNotionAPIRoot +
			", or " + notionAPIRoot + " as before)"
	}
	return ""
}
