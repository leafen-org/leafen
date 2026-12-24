package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A source without a name is listed by the name the screen gives it — a new
// database, or a new data source in a database of several (the web's
// dataSourceDisplayTitle) — in its reader's language, and a search of the
// sources to link, relate to or move to finds it by that name as by any
// other: a list that shows "새 데이터베이스" answers "새", "새 데이터" and
// "데이터베이스" with it.

// The most databases one read of their sources asks for at once.
const databaseContainerPickerNamingBatch = 500

type databaseContainerPickerUntitledWords struct{ database, several string }

// databaseContainerPickerUntitledWordsIn are the names an untitled source is
// listed by in a language the server writes in, English for any other.
func databaseContainerPickerUntitledWordsIn(language string) databaseContainerPickerUntitledWords {
	words, known := notionSourceListWords[language]
	if !known {
		words = notionSourceListWords[accountLanguageEn]
	}
	return databaseContainerPickerUntitledWords{database: words.database, several: words.untitled}
}

// untitledShownNames are, by database, the name its untitled sources found
// among `read` are listed by: a new data source where the database is named
// by several (databaseContainerPickerNamingTitles), else a new database.
func (scope databaseContainerPickerScope) untitledShownNames(read []databaseContainerPickerCandidate) (map[string]string, error) {
	seen := map[string]bool{}
	ids := []any{}
	for _, candidate := range read {
		if strings.TrimSpace(candidate.Title) == "" && !seen[candidate.ID] {
			seen[candidate.ID] = true
			ids = append(ids, candidate.ID)
		}
	}
	names := make(map[string]string, len(ids))
	for start := 0; start < len(ids); start += databaseContainerPickerNamingBatch {
		batch := ids[start:min(len(ids), start+databaseContainerPickerNamingBatch)]
		titles, _, err := databaseContainerPickerNamingTitles(scope.app, scope.closer, batch)
		if err != nil {
			return nil, err
		}
		for _, id := range batch {
			containerID := id.(string)
			if len(titles[containerID]) > 1 {
				names[containerID] = scope.untitled.several
			} else {
				names[containerID] = scope.untitled.database
			}
		}
	}
	return names, nil
}

// databaseContainerPickerNamingTitles are, by database, the sources naming
// it in its order — one it shows from another database among them, marked
// so, where it opens to who the closer reads for
// (database_names_for_reader.go); one sent to the trash with its views
// doesn't count, as it doesn't for its database's name
// (databaseNamingSources). The databases of several sources, whether all of
// them are named or not, are listed beside them.
func databaseContainerPickerNamingTitles(
	app core.App, closer func() searchMentionCloser, ids []any,
) (map[string][]databaseSourceTitle, []string, error) {
	rows := []struct {
		ContainerID string `db:"container_id"`
		Title       string `db:"title"`
		Spans       string `db:"title_spans"`
		Gone        bool   `db:"gone"`
		From        string `db:"source_container_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[place]].[[container_id]], [[source]].[[title]], [[source]].[[title_spans]],
			` + databaseSourceGoneWithViewsSQL("[[place]].[[container_id]]", "[[place]].[[data_source_id]]") + ` AS [[gone]],
			[[place]].[[source_container_id]]
		FROM {{leafen_database_container_sources}} [[place]]
		JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]]=[[place]].[[data_source_id]]
		WHERE [[place]].[[container_id]] IN (` + inlineDatabaseInList("container", ids) + `)
		ORDER BY [[place]].[[container_id]], [[place]].[[position]], [[place]].[[data_source_id]]
	`).Bind(inlineDatabaseInParams("container", ids)).All(&rows); err != nil {
		return nil, nil, err
	}
	listed := map[string][]databaseNameSource{}
	for _, row := range rows {
		read := databaseNameSpansAsRead(closer, row.Title, decodeStoredTextSpans(row.Spans))
		listed[row.ContainerID] = append(listed[row.ContainerID], databaseNameSource{
			databaseNameRead: databaseNameRead{Title: containerNameSaidNow(app, row.ContainerID, read), Linked: row.From != ""}, Gone: row.Gone,
			Closed: row.From != "" && !linkedSourceNamed(closer, row.From),
		})
	}
	titles, several := map[string][]databaseSourceTitle{}, []string{}
	for containerID, sources := range listed {
		naming := databaseNamingSources(sources,
			func(source databaseNameSource) bool { return source.Gone }, func(source databaseNameSource) bool { return source.Linked })
		if len(naming) > 1 {
			several = append(several, containerID)
		}
		for _, source := range naming {
			if !source.Closed {
				titles[containerID] = append(titles[containerID], databaseSourceTitle{Title: source.Title, Linked: source.Linked})
			}
		}
	}
	return titles, several, nil
}
