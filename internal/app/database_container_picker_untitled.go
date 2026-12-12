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
		titles, err := databaseContainerPickerNamingTitles(scope.app, batch)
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
// so; one sent to the trash with its views doesn't count, as it doesn't for
// its database's name (databaseNamingSources).
func databaseContainerPickerNamingTitles(app core.App, ids []any) (map[string][]databaseSourceTitle, error) {
	rows := []struct {
		ContainerID string `db:"container_id"`
		Title       string `db:"title"`
		Gone        bool   `db:"gone"`
		Linked      bool   `db:"linked"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[place]].[[container_id]], [[source]].[[title]],
			` + databaseSourceGoneWithViewsSQL("[[place]].[[container_id]]", "[[place]].[[data_source_id]]") + ` AS [[gone]],
			[[place]].[[source_container_id]] != '' AS [[linked]]
		FROM {{leafen_database_container_sources}} [[place]]
		JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]]=[[place]].[[data_source_id]]
		WHERE [[place]].[[container_id]] IN (` + inlineDatabaseInList("container", ids) + `)
		ORDER BY [[place]].[[container_id]], [[place]].[[position]], [[place]].[[data_source_id]]
	`).Bind(inlineDatabaseInParams("container", ids)).All(&rows); err != nil {
		return nil, err
	}
	listed := map[string][]databaseNameSource{}
	for _, row := range rows {
		listed[row.ContainerID] = append(listed[row.ContainerID], databaseNameSource{
			databaseNameRead: databaseNameRead{Title: row.Title, Linked: row.Linked}, Gone: row.Gone,
		})
	}
	titles := map[string][]databaseSourceTitle{}
	for containerID, sources := range listed {
		for _, source := range databaseNamingSources(sources,
			func(source databaseNameSource) bool { return source.Gone }, func(source databaseNameSource) bool { return source.Linked }) {
			titles[containerID] = append(titles[containerID], databaseSourceTitle{Title: source.Title, Linked: source.Linked})
		}
	}
	return titles, nil
}
