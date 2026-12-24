package app

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// peopleNamedPage is a page of a workspace that can name some of the people.
type peopleNamedPage struct {
	id     string
	people peopleNamedHere
}

// pagesNamingPeople are the workspace's pages that can name the people, in
// order, each with whom it names: read in one going over of what the pages
// hold however many people are asked for, so a hundred who come in at once
// cost what one does. Whom a page's text mentions is read of what the
// server keeps of it (projectPagePersonMentions); the text itself is read
// only where the server hasn't read it since it last changed.
func pagesNamingPeople(ctx context.Context, app core.App, workspaceID string, people peopleNamedHere) ([]peopleNamedPage, error) {
	found := map[string]peopleNamedHere{}
	name := func(pageID, id string) {
		if found[pageID] == nil {
			found[pageID] = peopleNamedHere{}
		}
		found[pageID][id] = people[id]
	}
	ids := slices.Sorted(maps.Keys(people))
	params := dbx.Params{"workspaceId": workspaceID}
	inWorkspace := ` WHERE [[workspace_id]] = {:workspaceId} AND `
	for _, query := range []string{
		`SELECT [[page_id]], [[content]] FROM {{leafen_blocks}}` + inWorkspace + people.markedSQL("[[content]]"),
		`SELECT [[page_id]], [[value]] || [[spans]] FROM {{leafen_database_row_values}}` + inWorkspace + peopleNamedInValueSQL(people),
		`SELECT [[page_id]], [[config]] FROM {{leafen_database_properties}}` + inWorkspace + people.markedSQL("[[config]]"),
		`SELECT [[page_id]], [[config]] FROM {{leafen_database_views}}` + inWorkspace + people.markedSQL("[[config]]"),
		`SELECT [[page_id]], [[title_spans]] || [[description_spans]] FROM {{leafen_data_sources}}` + inWorkspace +
			`(` + people.markedSQL("[[title_spans]]") + ` OR ` + people.markedSQL("[[description_spans]]") + `)`,
	} {
		if err := eachTextOfPage(ctx, app, query, params, func(pageID, text string) {
			for _, id := range ids {
				if strings.Contains(text, id) {
					name(pageID, id)
				}
			}
		}); err != nil {
			return nil, err
		}
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	params["ids"] = string(encoded)
	if err := eachTextOfPage(ctx, app, `
		SELECT DISTINCT [[mention]].[[page_id]], [[mention]].[[user_id]] FROM {{leafen_page_person_mentions}} [[mention]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[mention]].[[page_id]]
		WHERE [[page]].[[workspace]] = {:workspaceId} AND [[mention]].[[user_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`, params, name); err != nil {
		return nil, err
	}
	if err := eachTextOfPage(ctx, app, `
		SELECT [[page]].[[id]], '' FROM {{leafen_pages}} [[page]]
		WHERE [[page]].[[workspace]] = {:workspaceId}
			AND (NOT EXISTS (SELECT 1 FROM {{leafen_page_person_mention_baselines}} [[read]] WHERE [[read]].[[page_id]] = [[page]].[[id]])
				OR EXISTS (SELECT 1 FROM {{leafen_reminder_dirty_pages}} [[changed]] WHERE [[changed]].[[page_id]] = [[page]].[[id]]))
			AND `+peopleNamedInWordsSQL("[[page]].[[id]]", people), params, func(pageID, _ string) {
		for _, id := range ids {
			name(pageID, id)
		}
	}); err != nil {
		return nil, err
	}
	pages := make([]peopleNamedPage, 0, len(found))
	for _, id := range slices.Sorted(maps.Keys(found)) {
		pages = append(pages, peopleNamedPage{id: id, people: found[id]})
	}
	return pages, nil
}

// eachTextOfPage reads a query of pages and texts, one held at a time.
func eachTextOfPage(ctx context.Context, app core.App, query string, params dbx.Params, each func(pageID, text string)) error {
	rows, err := app.DB().NewQuery(query).WithContext(ctx).Bind(params).Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		pageID, text := "", ""
		if err := rows.Scan(&pageID, &text); err != nil {
			return err
		}
		each(pageID, text)
	}
	return rows.Err()
}
