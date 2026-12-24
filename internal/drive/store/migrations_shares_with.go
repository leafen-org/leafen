package store

import "strings"

// ShareGiven and SharedWith read, of a row of activities called alias, a share
// someone made: that the row is one — access given straight to a person or a
// group, not the role of one who had it changed, nor what a folder or a shared
// drive's membership brings —, and whom it went to: "people/ID", "groups/ID",
// or the address of someone with no account then. A group's from before groups
// were written by their IDs is "", and what was opened to an organization or by
// a link names no one. The index of shares is on just these words, by which
// SQLite knows it answers them.
func ShareGiven(alias string) string {
	return called(alias, `~action = 'permissionChange' AND json_extract(~detail, '$.removedPermissions') IS NULL`)
}

// SharedWith is whom a share went to (ShareGiven).
func SharedWith(alias string) string {
	return called(alias, `COALESCE(json_extract(~detail, '$.addedPermissions[0].user.knownUser.personName'),
	json_extract(~detail, '$.addedPermissions[0].group.name'), json_extract(~detail, '$.addedPermissions[0].user.emailAddress'))`)
}

func called(alias, words string) string {
	if alias != "" {
		alias += "."
	}
	return strings.ReplaceAll(words, "~", alias)
}

// sharesWithWhom finds what was shared with someone, and by whom, which a
// search for what a person shared asks (v3/query_shared.go). It is made of the
// history as it is: nothing is written of who shared what, and nobody's access
// changes.
var sharesWithWhom = `
CREATE INDEX activities_shares_with ON activities(` + SharedWith("") + `, file_id, actor_id) WHERE ` + ShareGiven("") + `;
`
