package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A dashboard in Notion shows no data source of its own: its view names none,
// and its widgets, views of their own over any database, stand in its rows
// alone — a database's list of views leaves them out. So the import reads
// each widget its rows name after it and stages it as a view of the same
// database, whose dashboard it says it is in. A linked database that holds a
// dashboard and nothing else — a page's "Pipeline" or "Campaign dashboard" —
// stands on the source of the first of its widgets that came, and holds the
// others' beside it, as Leafen's own linked database holds the sources its
// views show (database_container_linked_members.go). A widget, or a tab, of a
// database with sources of its own that shows another database's source links
// that source to the database the same way.

// notionImportDashboardWidgets are the views a dashboard's rows name, in
// their order; none for another view.
func notionImportDashboardWidgets(view notionProviderView) []string {
	if view.Type != graphViewTypeDashboard {
		return nil
	}
	settings := struct {
		Rows []struct {
			Widgets []struct {
				ViewID string `json:"view_id"`
			} `json:"widgets"`
		} `json:"rows"`
	}{}
	if json.Unmarshal(view.Configuration, &settings) != nil {
		return nil
	}
	widgets := []string{}
	for _, row := range settings.Rows {
		for _, widget := range row.Widgets {
			if widget.ViewID != "" {
				widgets = append(widgets, widget.ViewID)
			}
		}
	}
	return widgets
}

// notionImportViewsWithWidgets are the views to read with a dashboard's
// widgets after them, each once: a source that lists its widgets among a
// database's views has named them already.
func notionImportViewsWithWidgets(ids, widgets []string) []string {
	for _, widget := range widgets {
		if !slices.ContainsFunc(ids, func(id string) bool { return notionImportSameID(id, widget) }) {
			ids = append(ids, widget)
		}
	}
	return ids
}

// notionImportWidgetsUnstaged leaves out the widgets the import has read
// before the dashboard that holds them.
func notionImportWidgetsUnstaged(app core.App, jobID, databaseID string, widgets []string) ([]string, error) {
	if len(widgets) == 0 {
		return nil, nil
	}
	staged := []string{}
	if err := app.DB().NewQuery(`SELECT [[source_id]] FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[parent_source_id]]={:databaseId} AND [[kind]]='view'`).
		Bind(dbx.Params{"jobId": jobID, "databaseId": databaseID}).Column(&staged); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(widgets, func(widget string) bool {
		return slices.Contains(staged, notionImportViewSourceID(databaseID, widget))
	}), nil
}

// notionImportViewDashboard is the dashboard a widget is in, or "".
func notionImportViewDashboard(view notionProviderView) string {
	if view.DashboardViewID == nil || view.Type == graphViewTypeDashboard {
		return ""
	}
	return *view.DashboardViewID
}

// notionImportDashboardsWithSource gives each dashboard of a linked database
// the source of its first widget, which its block stands on, and leaves out
// one none of whose widgets the import can follow.
func notionImportDashboardsWithSource(views []stagedNotionSource) []stagedNotionSource {
	plans := make([]notionImportViewPlan, len(views))
	for index, view := range views {
		_ = json.Unmarshal([]byte(view.Text), &plans[index])
	}
	kept := make([]stagedNotionSource, 0, len(views))
	for index, view := range views {
		plan := plans[index]
		if plan.Type == graphViewTypeDashboard && plan.DataSourceKey == "" {
			at := slices.IndexFunc(plans, func(widget notionImportViewPlan) bool {
				return widget.DataSourceKey != "" && notionImportSameID(widget.DashboardViewID, plan.ID)
			})
			if at < 0 {
				continue
			}
			plan.DataSourceKey = plans[at].DataSourceKey
			if encoded, err := json.Marshal(plan); err == nil {
				view.Text = string(encoded)
			}
		}
		view.Position = len(kept)
		kept = append(kept, view)
	}
	return kept
}

// dashboardSource has a linked database's dashboard stand on the source of
// the first of its widgets whose source came.
func (linker *notionImportLinker) dashboardSource(source storedNotionSource, plan *notionImportViewPlan) error {
	if plan.Type != graphViewTypeDashboard || plan.LinkedBlock == "" {
		return nil
	}
	view := notionProviderView{Type: plan.Type, Configuration: plan.Configuration}
	for _, widget := range notionImportDashboardWidgets(view) {
		staged, err := linker.stagedView(notionImportViewSourceID(source.ParentSourceID, widget))
		if err != nil {
			return err
		}
		if staged == nil || staged.DataSourceKey == "" {
			continue
		}
		if id, err := linker.lookup(staged.DataSourceKey, "data_source"); err != nil {
			return err
		} else if id != "" {
			plan.DataSourceKey = staged.DataSourceKey
			return nil
		}
	}
	return nil
}

// dashboardLeftBare reports whether a dashboard an earlier run made stands
// empty because that run read none of its widgets, so this one lays them out.
// One whose widgets a run made is the person's to empty.
func (linker *notionImportLinker) dashboardLeftBare(source storedNotionSource, plan notionImportViewPlan, viewID string) (bool, error) {
	widgets := notionImportDashboardWidgets(notionProviderView{Type: plan.Type, Configuration: plan.Configuration})
	if len(widgets) == 0 {
		return false, nil
	}
	for _, widget := range widgets {
		if made, err := linker.lookup(notionImportViewSourceID(source.ParentSourceID, widget), "view"); err != nil || made != "" {
			return false, err
		}
	}
	config := ""
	err := linker.app.DB().NewQuery(`SELECT [[config]] FROM {{leafen_database_views}} WHERE [[id]]={:id} AND [[type]]={:dashboard}`).
		Bind(dbx.Params{"id": viewID, "dashboard": graphViewTypeDashboard}).Row(&config)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && len(parseDashboardViewConfig([]byte(config)).DashboardRows) == 0, err
}

// widgetCame reports whether the source a staged widget shows came over: its
// database's own, or the one it links.
func (linker *notionImportLinker) widgetCame(source storedNotionSource, widget *notionImportViewPlan) (bool, error) {
	if widget == nil || widget.DataSourceKey == "" {
		return true, nil
	}
	if widget.LinkedBlock == "" && !notionImportViewLinksSource(source, *widget) {
		return true, nil
	}
	id, err := linker.lookup(widget.DataSourceKey, "data_source")
	return id != "", err
}

// notionImportViewLinksSource reports whether a view of a database with
// sources of its own shows another database's.
func notionImportViewLinksSource(source storedNotionSource, plan notionImportViewPlan) bool {
	if plan.LinkedBlock != "" || plan.DataSourceKey == "" {
		return false
	}
	database, _, _ := strings.Cut(plan.DataSourceKey, notionImportDataSourceKeyMarker)
	return notionMigrationSourceKey(database) != notionMigrationSourceKey(source.ParentSourceID)
}

// ownDatabasePlace is where a view of a database that shows another
// database's source goes: the database's own block, which links the source.
// None, reported, when that source didn't come; none for a database whose
// block isn't there any more.
func (linker *notionImportLinker) ownDatabasePlace(source storedNotionSource, plan notionImportViewPlan) (*linkedViewPlace, error) {
	blockID, err := linker.lookup(source.ParentSourceID+":block", "block")
	if err != nil || blockID == "" {
		return nil, err
	}
	at := plan
	at.LinkedBlock = source.ParentSourceID + ":block"
	place, err := linker.linkedViewPlace(at)
	if err != nil || place == nil || place.gone {
		return nil, err
	}
	if place.dataSourceID == "" {
		reason, subject, err := linker.linkedSourceMissing(plan, place)
		if err != nil {
			return nil, err
		}
		return nil, recordNotionImportLinkedViewIssue(linker.app, linker.job.ID, source.SourceID, cmpOr(subject, source.Title), reason)
	}
	place.own, place.ownPage, place.given = true, "", ""
	if plan.Primary {
		place.defaultView, err = linker.lookup(notionImportDefaultViewSourceID(source.ParentSourceID), "view")
	}
	return place, err
}

// dashboardLayout lays a dashboard's widgets out in Notion's rows, within
// Leafen's four widgets a row and twelve in all. A row keeps its height and
// each widget its share of the row.
func (linker *notionImportLinker) dashboardLayout(
	source storedNotionSource, plan notionImportViewPlan, config json.RawMessage, reasons notionImportViewReasons,
) (json.RawMessage, error) {
	settings := struct {
		Rows []struct {
			Height  float64 `json:"height"`
			Widgets []struct {
				ViewID string  `json:"view_id"`
				Width  float64 `json:"width"`
			} `json:"widgets"`
		} `json:"rows"`
	}{}
	if len(plan.Configuration) == 0 || json.Unmarshal(plan.Configuration, &settings) != nil {
		return config, nil
	}
	layout := dashboardViewConfig{}
	heights, widths := []float64{}, [][]float64{}
	sizedRows, sizedWidgets, placed := false, false, 0
	for _, row := range settings.Rows {
		ids, shares, total := []string{}, []float64{}, 0.0
		for _, widget := range row.Widgets {
			widgetSource := notionImportViewSourceID(source.ParentSourceID, widget.ViewID)
			staged, err := linker.stagedView(widgetSource)
			if err != nil {
				return nil, err
			}
			if came, err := linker.widgetCame(source, staged); err != nil {
				return nil, err
			} else if !came {
				// Its own line says why (dropLinkedBlock, ownDatabasePlace).
				continue
			}
			if staged == nil || !notionImportSameID(staged.DashboardViewID, plan.ID) ||
				len(ids) == maxDashboardWidgetsPerRow || placed == maxDashboardWidgets {
				reasons.add(notionImportIssueViewSettingOmitted)
				continue
			}
			widgetID, err := linker.viewID(widgetSource)
			if err != nil {
				return nil, err
			}
			ids = append(ids, widgetID)
			shares = append(shares, widget.Width)
			total += math.Max(widget.Width, 0)
			placed++
		}
		if len(ids) == 0 {
			continue
		}
		layout.DashboardRows = append(layout.DashboardRows, ids)
		height := 0.0
		if row.Height > 0 {
			height, sizedRows = math.Round(math.Min(math.Max(row.Height, minDashboardRowHeight), maxDashboardRowHeight)), true
		}
		heights = append(heights, height)
		rowWidths := make([]float64, 0, len(shares))
		for _, width := range shares {
			share := 1.0
			if width > 0 && total > 0 {
				share = math.Round(width*float64(len(shares))/total*1000) / 1000
				share = math.Min(math.Max(share, minDashboardWidgetWidth), maxDashboardWidgetWidth)
			}
			sizedWidgets = sizedWidgets || share != 1
			rowWidths = append(rowWidths, share)
		}
		widths = append(widths, rowWidths)
	}
	if sizedRows {
		layout.DashboardRowHeights = heights
	}
	if sizedWidgets {
		layout.DashboardWidgetWidths = widths
	}
	return dashboardConfigWithLayout(string(config), layout)
}
