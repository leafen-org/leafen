package app

// A database's own history lists its versions from its own updates
// (DatabaseHistoryDialog), and a page's history lists a page's by the
// minute: the changes of one minute are one version, a minute after them
// another. An update is a group of one person's changes to one thing within
// a window of ten minutes (workspaceActivityWindow), shown when it last
// changed, so a row edited at 6:01, 6:02 and 6:03 was one update at 6:03 and
// the database's history listed 6:02 nowhere, where the page's history
// lists all three, and a person expects the same of the database's. A
// database's own update — its rows', its views', its
// properties' and its own, those that name their source — keeps when its
// changes were, the last of each minute, ten at most in its window, and the
// history lists a version at each.

// workspaceActivityStoredTimes is what an entry writes of its group's times:
// its own, for a database's own change.
func workspaceActivityStoredTimes(entry workspaceActivityEntry) []int64 {
	if entry.Metadata.SourceID == "" {
		return nil
	}
	return []int64{entry.At}
}

// workspaceActivityTimesKept keeps in the metadata chosen for a group the
// times of both its own and the joining entry's, the last of each minute;
// an entry with none leaves chosen as it is.
func workspaceActivityTimesKept(chosen string) string {
	return `json_patch(` + chosen + `, CASE WHEN json_type(excluded.[[metadata_json]], '$.times') IS NULL THEN '{}'
		ELSE json_object('times', json((SELECT json_group_array([[at]]) FROM (
			SELECT MAX([[value]]) AS [[at]] FROM (
				SELECT [[value]] FROM json_each([[metadata_json]], '$.times')
				UNION ALL
				SELECT [[value]] FROM json_each(excluded.[[metadata_json]], '$.times')
			) GROUP BY [[value]] / 60000 ORDER BY [[at]])))) END)`
}
