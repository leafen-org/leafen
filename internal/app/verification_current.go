package app

import "time"

// Whether a verification a page or a database keeps still holds: the one
// rule every read asks. One that ran out stays on the page with who gave it
// and until when, so the page says it ran out and can be verified again; it
// counts as verified nowhere else.

// verificationCurrent reports whether a verification is there and has not
// run out.
func verificationCurrent(verifiedAt, expiresAt string, now time.Time) bool {
	if verifiedAt == "" {
		return false
	}
	if expiresAt == "" {
		return true
	}
	expires, err := time.Parse(time.RFC3339Nano, expiresAt)
	return err == nil && expires.After(now)
}

// verificationCurrentSQL is the same of a page's or a data source's columns.
func verificationCurrentSQL(table string) string {
	expiresAt := `COALESCE(` + table + `.[[verification_expires_at]], '')`
	return `(COALESCE(` + table + `.[[verified_at]], '') != '' AND (` + expiresAt + ` = ''
		OR unixepoch(` + expiresAt + `, 'subsec') > unixepoch('subsec')))`
}
