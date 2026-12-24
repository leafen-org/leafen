package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A new database's start window puts a template in it, or shows another
// database's data source in its place: the source it was made with is filled
// or goes. Whoever asks says what the source was made with — a board's
// status, a timeline's sample cards, a chart's second view — as only the
// screen that made it knows, and anything else in it was added since, here or
// on another screen: a row, a property, a view, words written in a row's page
// or on it. A source holding any is refused as it is, and stays whole.

// newDatabaseSource is a data source that holds only what it was made with.
type newDatabaseSource struct {
	titleID          string
	rows, properties []string
}

func errDatabaseFilled() error {
	return graphRefused(errorCodeGraphDatabaseFilled,
		"This database holds rows, properties or views added since it was made, so it was left as it is.",
		"make a new database for this, or name in madeWith what this one was made with, if that alone is in it")
}

// loadNewDatabaseSource reads what the source holds beside its title
// property and its first view, and refuses one that holds more than madeWith
// names, or what it names changed since it was made.
func loadNewDatabaseSource(app core.App, sourceID string, madeWith []string) (newDatabaseSource, error) {
	source := newDatabaseSource{}
	held := []struct {
		ID      string `db:"id"`
		Kind    string `db:"kind"`
		Changed bool   `db:"changed"`
	}{}
	// One more of each than is named tells there is another.
	if err := app.DB().NewQuery(`
		SELECT * FROM (SELECT [[id]], CASE [[type]] WHEN {:title} THEN 'title' ELSE 'property' END AS [[kind]], [[updated]] != [[created]] AS [[changed]]
			FROM {{leafen_database_properties}} WHERE [[data_source_id]] = {:id} LIMIT {:limit})
		UNION ALL
		SELECT * FROM (SELECT [[id]], 'row', [[updated]] != [[created]]
			OR EXISTS (SELECT 1 FROM {{leafen_blocks}} AS [[block]] WHERE [[block]].[[page_id]] = [[row]].[[id]])
			OR EXISTS (SELECT 1 FROM {{leafen_comments}} AS [[comment]] WHERE [[comment]].[[page_id]] = [[row]].[[id]])
			FROM {{leafen_database_rows}} AS [[row]] WHERE ` + databaseSourceRowsSQL("[[row]]", "{:id}") + ` LIMIT {:limit})
		UNION ALL
		SELECT * FROM (SELECT [[id]], 'view', 0 FROM {{leafen_database_views}}
			WHERE [[page_id]] = (SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id})
				AND [[data_source_id]] = {:id} AND [[container_id]] = '' LIMIT {:limit})
	`).Bind(dbx.Params{"id": sourceID, "title": graphValueTypeTitle, "limit": len(madeWith) + 2}).All(&held); err != nil {
		return source, err
	}
	views := []string{}
	for _, one := range held {
		switch {
		case one.Kind == "title":
			source.titleID = one.ID
		case one.Kind == "view":
			views = append(views, one.ID)
		case one.Changed || !slices.Contains(madeWith, one.ID):
			return source, errDatabaseFilled()
		case one.Kind == "row":
			source.rows = append(source.rows, one.ID)
		default:
			source.properties = append(source.properties, one.ID)
		}
	}
	if databaseViewsAdded(views, madeWith) {
		return source, errDatabaseFilled()
	}
	slices.Sort(source.rows)
	slices.Sort(source.properties)
	return source, nil
}

// databaseViewsAdded is whether there is a view beside those a database, or
// a linked view, was made with: the ones madeWith names, or its one where it
// names none of them.
func databaseViewsAdded(views, madeWith []string) bool {
	added := slices.DeleteFunc(slices.Clone(views), func(id string) bool { return slices.Contains(madeWith, id) })
	return len(added) > 1 || len(added) == 1 && len(views) > 1
}

// refuseFilledSourcesLeft refuses a database block's write that lets go of
// one of its own sources, saying what it was made with, where the source
// holds anything else.
func refuseFilledSourcesLeft(app core.App, block graphBlock, before, after databaseSourceStanding) error {
	if block.MadeWith == nil {
		return nil
	}
	for _, id := range before.own {
		if slices.Contains(after.own, id) {
			continue
		}
		if _, err := loadNewDatabaseSource(app, id, block.MadeWith); err != nil {
			return err
		}
	}
	return nil
}
