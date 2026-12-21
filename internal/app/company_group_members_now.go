package app

// Who is on a company group's list now, in one place: the members of the
// list in use — a directory's new list is put together beside it, a
// generation ahead — whose place on it hasn't run out. A place a sign-in's
// groups claim gave lasts until a time of its own (sso_groups_claim.go): past
// it the person isn't counted anywhere, whether or not the sweep has taken
// the row yet. Every read of a group's people goes by it, and the triggers
// that tell of a change of them say the same (company_groups_in_use_schema.go).

// companyGroupMemberNowSQL is true of a row of the groups' lists, named by
// the first expression, that counts now in the group the second names.
func companyGroupMemberNowSQL(member, group string) string {
	return `(` + member + `.[[generation]] = ` + group + `.[[active_generation]] AND ` + companyGroupMemberKeptSQL(member) + `)`
}

// companyGroupMemberKeptSQL is true of such a row whose place hasn't run out.
func companyGroupMemberKeptSQL(member string) string {
	return `(` + member + `.[[expires_at]] = 0 OR ` + member + `.[[expires_at]] > ` + sqlNowMilliseconds + `)`
}

// sqlNowMilliseconds is the time now as the tables keep it.
const sqlNowMilliseconds = `CAST(unixepoch('subsec') * 1000 AS INTEGER)`
