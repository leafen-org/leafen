package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// pageNameVerification is a page's verification as a place naming the page
// reads it, to draw the blue mark after its name (in the
// "@", "[[" and page link menus, a mention, a link to the page and a piece
// of a path): when it was verified, and until when. The page's own record
// holds it for any page — a database's page verified by its database's
// Verification property too, whose value the record follows
// (schema_baseline.json, leafen_wiki_verification_value_*) — so a database's
// page, which no reader's page list carries, is read with it wherever the
// app reads that page's name from the server.
type pageNameVerification struct {
	VerifiedAt            string `json:"verifiedAt,omitempty" db:"verified_at"`
	VerificationExpiresAt string `json:"verificationExpiresAt,omitempty" db:"verification_expires_at"`
}

// pageNameVerificationOf reads a page's verification from its record.
func pageNameVerificationOf(page *core.Record) pageNameVerification {
	if page == nil {
		return pageNameVerification{}
	}
	return pageNameVerification{
		VerifiedAt:            page.GetString("verified_at"),
		VerificationExpiresAt: page.GetString("verification_expires_at"),
	}
}
