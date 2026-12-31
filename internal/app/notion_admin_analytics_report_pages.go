package app

import (
	"context"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notionAdminAnalyticsPageColumns are the content pages report's columns.
var notionAdminAnalyticsPageColumns = []string{
	"workspace_id", "start_date", "end_date", "page_id", "title", "teamspace", "created_by", "created_time",
	"last_edited_by", "last_edited_time", "page_views", "approx_unique_viewers", "page_edits",
}

type notionAdminAnalyticsPage struct {
	storedWorkspaceAnalyticsPage
	LastEditedBy string `db:"last_edited_by"`
	Edits        int    `db:"edits"`
	// Teamspace is the name of the one the page is in, "" for none and for one
	// the report's account isn't told of.
	Teamspace string `db:"-"`
}

// writeNotionAdminContentPages gives a row for every page and database page
// viewed or edited in the window, out of the trash and readable to the
// report's account, the most viewed first as the analytics screen lists them.
// Views and viewers are the ones the screen's content list counts, and edits
// are people's: an app's own aren't counted.
func writeNotionAdminContentPages(
	ctx context.Context, app core.App, workspaceID string, report notionAdminAnalyticsReport, window notionAdminAnalyticsWindow,
	write func(row []any) error,
) error {
	publicWorkspaceID, err := notionCompatibleWorkspaceID(workspaceID)
	if err != nil {
		return err
	}
	pages := []notionAdminAnalyticsPage{}
	if err := runReadSnapshot(ctx, app, func(readApp core.App) (err error) {
		pages, err = readNotionAdminContentPages(ctx, readApp, workspaceID, report, window)
		return err
	}); err != nil {
		return err
	}
	for _, page := range pages {
		if err := ctx.Err(); err != nil {
			return err
		}
		pageID, err := notionPagePublicID(app, page.ID)
		if err != nil {
			return err
		}
		if err := write([]any{
			publicWorkspaceID, report.StartDate, report.EndDate, pageID, page.Title, page.Teamspace,
			notionAdminAnalyticsPersonID(page.CreatedBy), workspaceAnalyticsStoredTime(page.Created),
			notionAdminAnalyticsPersonID(page.LastEditedBy), workspaceAnalyticsStoredTime(page.Updated),
			page.Views, page.UniqueViewers, page.Edits,
		}); err != nil {
			return err
		}
	}
	return nil
}

// notionAdminAnalyticsPersonID is a person's ID in the public API, "" for a
// page that keeps none.
func notionAdminAnalyticsPersonID(userID string) string {
	id, err := notionCompatibleUserID(userID)
	if userID == "" || err != nil {
		return ""
	}
	return id
}

func readNotionAdminContentPages(
	ctx context.Context, app core.App, workspaceID string, report notionAdminAnalyticsReport, window notionAdminAnalyticsWindow,
) ([]notionAdminAnalyticsPage, error) {
	params := window.params(workspaceID)
	params["pageIds"] = "[]"
	chosen := ""
	if len(report.PageIDs) > 0 {
		encoded, err := json.Marshal(report.PageIDs)
		if err != nil {
			return nil, err
		}
		params["pageIds"], chosen = string(encoded), ` AND [[seen]].[[id]] IN (SELECT [[value]] FROM json_each({:pageIds}))`
	}
	updatedMillis := `COALESCE([[item]].[[updated]], ` + keptPageUpdatedSQL("[[page]]") + `)`
	rows := []notionAdminAnalyticsPage{}
	if err := app.DB().NewQuery(`
		WITH [[seen]] AS (
			SELECT [[id]], SUM([[views]]) AS [[views]], SUM([[edits]]) AS [[edits]] FROM (
				SELECT [[page_id]] AS [[id]], [[total_views]] AS [[views]], 0 AS [[edits]] FROM {{leafen_page_analytics_daily}}
				WHERE [[workspace_id]] = {:workspaceId} AND ` + notionAdminAnalyticsDaysSQL + `
				UNION ALL
				SELECT [[row_id]], [[total_views]], 0 FROM {{leafen_row_page_analytics_daily}}
				WHERE [[workspace_id]] = {:workspaceId} AND ` + notionAdminAnalyticsDaysSQL + `
				UNION ALL
				SELECT [[page_id]], 0, 1 FROM {{leafen_page_history_versions}}
				WHERE ` + notionAdminAnalyticsEditsSQL() + ` AND [[actor_id]] IN (SELECT [[id]] FROM {{users}})
					AND NOT ` + integrationAccountSQL("[[actor_id]]") + `
			) GROUP BY [[id]]
		), [[viewers]] AS (
			SELECT [[id]], COUNT(*) AS [[viewers]] FROM (
				SELECT DISTINCT [[page_id]] AS [[id]], [[viewer_kind]] || ':' || [[viewer_key]] FROM {{leafen_page_analytics_unique_viewers}}
				WHERE [[workspace_id]] = {:workspaceId} AND ` + notionAdminAnalyticsDaysSQL + `
				UNION ALL
				SELECT DISTINCT [[row_id]], [[viewer_key]] FROM {{leafen_row_page_analytics_unique_viewers}}
				WHERE [[workspace_id]] = {:workspaceId} AND ` + notionAdminAnalyticsDaysSQL + `
			) GROUP BY [[id]]
		)
		SELECT [[page]].[[id]], COALESCE(` + databaseReadPageSQL("[[item]].[[data_source_id]]", "[[item]].[[container_page_id]]") + `, '') AS [[container_page_id]],
			CASE WHEN [[item]].[[row_id]] IS NULL THEN [[page]].[[title]] ELSE COALESCE((
				SELECT json_extract([[value]].[[value]], '$') FROM {{leafen_database_row_values}} [[value]]
				WHERE [[value]].[[row_id]] = [[item]].[[row_id]] AND [[value]].[[type]] = 'title' LIMIT 1
			), '') END AS [[title]],
			[[page]].[[teamspace_id]], ` + keptCreatedBySQL("[[page]].[[id]]", "[[page]]") + ` AS [[created_by]],
			` + keptLastEditedBySQL("[[page]].[[id]]", updatedMillis, "[[page]]") + ` AS [[last_edited_by]],
			CASE WHEN [[item]].[[row_id]] IS NULL THEN [[page]].[[created]]
				ELSE strftime('%Y-%m-%d %H:%M:%fZ', [[item]].[[created]] / 1000.0, 'unixepoch') END AS [[created]],
			CASE WHEN [[item]].[[row_id]] IS NULL THEN [[page]].[[updated]]
				ELSE strftime('%Y-%m-%d %H:%M:%fZ', [[item]].[[updated]] / 1000.0, 'unixepoch') END AS [[updated]],
			[[seen]].[[views]], [[seen]].[[edits]], COALESCE([[viewers]].[[viewers]], 0) AS [[unique_viewers]]
		FROM [[seen]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[seen]].[[id]]
		LEFT JOIN {{leafen_database_row_pages}} [[item]] ON [[item]].[[row_id]] = [[page]].[[id]]
		LEFT JOIN [[viewers]] ON [[viewers]].[[id]] = [[page]].[[id]]
		WHERE [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[notion_import_staging]] = 0
			AND ([[item]].[[row_id]] IS NULL AND [[page]].[[in_trash]] = 0 AND [[page]].[[data_source_id]] = ''
				OR [[item]].[[row_id]] IS NOT NULL AND ` + databaseRowNotTrashedSQL("[[item]].[[row_id]]") + `)` + chosen + `
		ORDER BY [[seen]].[[views]] DESC, [[updated]] DESC, [[page]].[[id]]
	`).WithContext(ctx).Bind(params).All(&rows); err != nil {
		return nil, err
	}
	teamspaces, err := notionAdminAnalyticsTeamspaceNames(ctx, app, workspaceID, report.ReaderID)
	if err != nil {
		return nil, err
	}
	kept := make([]notionAdminAnalyticsPage, 0, len(rows))
	for batch := range slices.Chunk(rows, workspaceAnalyticsContentBatch) {
		shown, err := shownNotionAdminContentPages(app, report, batch, teamspaces)
		if err != nil {
			return nil, err
		}
		kept = append(kept, shown...)
	}
	return kept, nil
}

// shownNotionAdminContentPages keeps the pages of a batch out of the trash
// with every page above them, in the teamspaces asked for and readable to the
// report's account, named as it reads them (readWorkspaceAnalyticsContent).
func shownNotionAdminContentPages(
	app core.App, report notionAdminAnalyticsReport, batch []notionAdminAnalyticsPage, teamspaces map[string]string,
) ([]notionAdminAnalyticsPage, error) {
	ids, anchors := make([]string, 0, len(batch)), make([]string, 0, len(batch))
	names := newListedNames()
	for index := range batch {
		ids = append(ids, batch[index].ID)
		anchors = append(anchors, workspaceAnalyticsAnchor(batch[index].storedWorkspaceAnalyticsPage))
		names.page(batch[index].ID, &batch[index].Title)
	}
	trashed, err := loadPageTrashEffects(app, ids)
	if err != nil {
		return nil, err
	}
	places, err := loadWorkspaceSearchPlaces(app, anchors)
	if err != nil {
		return nil, err
	}
	checks := &accessMemoApp{App: app, memo: map[any]accessMemoEntry{}}
	names.asRead(checks, report.ReaderID)
	kept, readable := make([]notionAdminAnalyticsPage, 0, len(batch)), map[string]bool{}
	for index, page := range batch {
		if _, inTrash := trashed[page.ID]; inTrash {
			continue
		}
		anchor, in := anchors[index], places[anchors[index]].Teamspaces
		if len(report.TeamspaceIDs) > 0 && !slices.ContainsFunc(in, func(id string) bool { return slices.Contains(report.TeamspaceIDs, id) }) {
			continue
		}
		allowed, asked := readable[anchor]
		if !asked {
			_, err := authorizePageAccessRole(checks, report.ReaderID, anchor, pageAccessRoleView)
			if err != nil && !isPermissionDenied(err) {
				return nil, err
			}
			allowed = err == nil
			readable[anchor] = allowed
		}
		if !allowed {
			continue
		}
		for _, id := range in {
			if page.Teamspace = teamspaces[id]; page.Teamspace != "" {
				break
			}
		}
		kept = append(kept, page)
	}
	return kept, nil
}

// notionAdminAnalyticsTeamspaceNames are the names of a workspace's
// teamspaces that the report's account is told, by their IDs: not a private
// one's it isn't in, though a page of it may be shared with it
// (teamspaceNamedTo).
func notionAdminAnalyticsTeamspaceNames(ctx context.Context, app core.App, workspaceID, readerID string) (map[string]string, error) {
	rows := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[name]] FROM {{leafen_teamspaces}} WHERE [[workspace_id]] = {:workspaceId} AND [[deleted_at]] = 0`).
		WithContext(ctx).Bind(dbx.Params{"workspaceId": workspaceID}).All(&rows); err != nil {
		return nil, err
	}
	checks := &accessMemoApp{App: app, memo: map[any]accessMemoEntry{}}
	named := make(map[string]string, len(rows))
	for _, row := range rows {
		told, err := teamspaceNamedTo(checks, readerID, workspaceID, row.ID)
		if err != nil {
			return nil, err
		}
		if told {
			named[row.ID] = row.Name
		}
	}
	return named, nil
}
