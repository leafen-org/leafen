package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
)

// A company's server is offered its own address first: Tailscale's free
// plan isn't for business, and a
// company's network often blocks it or forbids a public address. A server
// looks like a company's when the administrator choosing its address mails
// from a domain of their own — not one of the common free webmail services —
// or when an organization on it has verified a domain or SAML domain
// (account.OwnDomain says which domains are a free service's).

// companyServer says whether the server looks like a company's.
func companyServer(app core.App, email string) bool {
	if account.OwnDomain(email) != "" {
		return true
	}
	verified := 0
	// dropped read: what the reach screen suggests only; unread, the server
	// is suggested what a person's is.
	_, _ = queryRow(app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_server_domains}} WHERE [[status]] = 'verified'`), &verified)
	return verified > 0
}
