package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

// What a linked database shows, read as the import comes to it
// (notion_import_linked_views.go): the data source each of its views shows,
// by what the import calls it, and the views, staged.

// notionImportLinkedSourceKey finds what the import calls a data source a
// linked view shows: its database, for a database's first, or the key of its
// others. It reports false when Notion won't say.
func notionImportLinkedSourceKey(
	ctx context.Context, client notionProviderClient, payload *notionImportJobPayload, dataSourceID string,
) (string, bool, error) {
	if key, known := payload.LinkedSourceKeys[dataSourceID]; known {
		return key, key != "", nil
	}
	remember := func(key string) (string, bool, error) {
		if payload.LinkedSourceKeys == nil {
			payload.LinkedSourceKeys = map[string]string{}
		}
		payload.LinkedSourceKeys[dataSourceID] = key
		return key, key != "", nil
	}
	source, err := client.dataSource(ctx, dataSourceID)
	if notionProviderRefused(err) {
		return remember("")
	}
	if err != nil {
		return "", false, err
	}
	databaseID := source.Parent.DatabaseID
	if source.Parent.Type != "database_id" || databaseID == "" {
		return remember("")
	}
	named := remember
	remember = func(key string) (string, bool, error) {
		if payload.LinkedSourceNames == nil {
			payload.LinkedSourceNames = map[string]string{}
		}
		payload.LinkedSourceNames[key] = notionObjectTitle(source)
		return named(key)
	}
	listed := struct {
		DataSources []notionProviderOtherDataSource `json:"data_sources"`
	}{}
	err = client.requestVersion(
		ctx, notionProviderDataSourceAPIVersion, http.MethodGet, "/v1/databases/"+url.PathEscape(databaseID), nil, &listed,
	)
	if notionProviderRefused(err) {
		return remember("")
	}
	if err != nil {
		return "", false, err
	}
	if len(listed.DataSources) > 0 && !notionImportSameID(listed.DataSources[0].ID, dataSourceID) {
		return remember(notionImportDataSourceKey(databaseID, dataSourceID))
	}
	return remember(databaseID)
}

// notionImportLinkedViewSources reads the views of a database block Notion
// refused and stages them, its title hidden as Notion hides it, or nothing
// when it is no linked database the import can follow; with them, each one
// whose source Notion won't give, reported, and unavailable when it had only
// such views.
func notionImportLinkedViewSources(
	ctx context.Context, client notionProviderClient, payload *notionImportJobPayload, databaseID string, titleHidden bool,
) (sources []stagedNotionSource, unavailable bool, err error) {
	ids, cursor := []string{}, ""
	for {
		page, err := client.databaseViews(ctx, databaseID, cursor)
		if notionProviderRefused(err) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		ids = append(ids, page.IDs...)
		if !page.HasMore {
			break
		}
		cursor = page.NextCursor
	}
	views, withheld := []stagedNotionSource{}, []stagedNotionSource{}
	for at := 0; at < len(ids); at++ {
		view, err := client.view(ctx, ids[at])
		if notionProviderRefused(err) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		// A dashboard shows no source of its own: its widgets, named by its
		// rows alone, show theirs (notion_import_dashboards.go).
		widgets := notionImportDashboardWidgets(view)
		ids = notionImportViewsWithWidgets(ids, widgets)
		if len(widgets) == 0 && (view.DataSourceID == nil || *view.DataSourceID == "") {
			continue
		}
		key, name := "", notionImportViewName(view.Name, view.Type)
		if len(widgets) == 0 {
			known := false
			if key, known, err = notionImportLinkedSourceKey(ctx, client, payload, *view.DataSourceID); err != nil {
				return nil, false, err
			}
			if !known {
				withheld = append(withheld, notionImportViewIssueSource(
					databaseID, notionImportViewSourceID(databaseID, view.ID), name, notionImportIssueLinkedSourceUnavailable, len(withheld),
				))
				continue
			}
			if notionMigrationSourceKey(key) == notionMigrationSourceKey(databaseID) {
				continue
			}
		}
		plan := notionImportViewPlan{
			ID: view.ID, Name: notionImportViewGivenName(view.Name), Type: view.Type, DataSourceKey: key, LinkedBlock: databaseID,
			DashboardViewID: notionImportViewDashboard(view),
			TitleHidden:     titleHidden, Filter: notionImportPresentJSON(view.Filter), Sorts: notionImportPresentJSON(view.Sorts),
			QuickFilters:  notionImportPresentJSON(view.QuickFilters),
			Configuration: notionImportPresentJSON(view.Configuration),
		}
		encoded, err := json.Marshal(plan)
		if err != nil {
			return nil, false, err
		}
		if len(encoded) > notionImportViewPlanBytes {
			plan.Filter, plan.Sorts, plan.QuickFilters, plan.Configuration, plan.Truncated = nil, nil, nil, nil, true
			if encoded, err = json.Marshal(plan); err != nil {
				return nil, false, err
			}
		}
		views = append(views, stagedNotionSource{
			SourceID: notionImportViewSourceID(databaseID, view.ID), Kind: "view", ParentSourceID: databaseID,
			Position: len(views), Title: name, Text: string(encoded),
		})
	}
	views = notionImportDashboardsWithSource(views)
	if len(views) == 0 {
		return nil, len(withheld) > 0, nil
	}
	return append(views, withheld...), false, nil
}
