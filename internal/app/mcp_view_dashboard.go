package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A dashboard reads over MCP as Notion's fetch gives it (seen 2026-11-05): it
// has no source of its own, and names its rows of widgets, each with its view
// as fetch gives that view.

// mcpFetchedViewConfig is any view's configuration as fetch gives it, inside
// the reader's transaction.
func mcpFetchedViewConfig(
	app core.App,
	authority mcpAuthority,
	view notionMCPDataSourceView,
	dataSourceID string,
	properties []notionMCPDataSourceProperty,
	closed *mcpClosedViews,
) (map[string]any, error) {
	if view.Type == graphViewTypeDashboard {
		return mcpDashboardFetchConfig(app, authority, view, closed)
	}
	return mcpViewFetchConfig(app, view, dataSourceID, properties), nil
}

func mcpDashboardFetchConfig(app core.App, authority mcpAuthority, view notionMCPDataSourceView, closed *mcpClosedViews) (map[string]any, error) {
	raw, err := json.Marshal(view.Config)
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, row := range parseDashboardViewConfig(raw).DashboardRows {
		widgets := []map[string]any{}
		for _, widgetID := range row {
			fetched, found, err := mcpDashboardWidgetFetchConfig(app, authority, widgetID, closed)
			if err != nil {
				return nil, err
			}
			if !found {
				continue
			}
			widgets = append(widgets, map[string]any{
				"id": dashboardWidgetPublicID(view.ID, widgetID), "view": fetched,
				"viewUrl": "{{" + mcpViewURLPrefix + widgetID + "}}",
			})
		}
		if len(widgets) > 0 {
			rows = append(rows, map[string]any{"id": dashboardRowPublicID(view.ID, row), "widgets": widgets})
		}
	}
	return map[string]any{"name": view.Name, "rows": rows, "type": view.Type}, nil
}

// mcpDashboardWidgetFetchConfig reads a widget's view, a database in the
// trash's too, as its fetch does; one on a source the reader can't open, or
// one left out of its database, isn't listed, but among the closed, and one
// that is gone nowhere.
func mcpDashboardWidgetFetchConfig(app core.App, authority mcpAuthority, widgetID string, closed *mcpClosedViews) (map[string]any, bool, error) {
	location, err := loadMCPViewLocationToRead(app, widgetID)
	if errors.Is(err, errMCPScopeDenied) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if closed.shows(location.DataSourceID) {
		closed.add(location.Name)
		return nil, false, nil
	}
	fetched, found, err := mcpLocatedViewFetchConfig(app, authority, location)
	if err == nil && !found {
		closed.add(location.Name)
	}
	return fetched, found, err
}

// mcpLocatedViewFetchConfig reads a stored view as fetch gives it, false for
// one whose source the reader can't open.
func mcpLocatedViewFetchConfig(app core.App, authority mcpAuthority, location mcpViewLocation) (map[string]any, bool, error) {
	source, err := loadMCPDataSourceLocationToRead(app, location.DataSourceID)
	if err != nil {
		return nil, false, err
	}
	if opens, err := mcpSourceOpens(app, authority, source.PageID, source.ID); err != nil || !opens {
		return nil, false, err
	}
	properties, _, err := loadMCPDataSourceSchema(app, source, authority.PrincipalID)
	if err != nil {
		return nil, false, err
	}
	config := map[string]any{}
	if err := json.Unmarshal([]byte(location.Config), &config); err != nil || config == nil {
		return nil, false, failedBecause(errMCPToolFailed, err)
	}
	fetched, err := mcpFetchedViewConfig(app, authority, notionMCPDataSourceView{
		ID: location.ID, Name: location.Name, Type: location.Type, Config: config,
	}, location.DataSourceID, properties, nil)
	return fetched, err == nil, err
}

// notionMCPViewOutput is the view notion-create-view and notion-update-view
// made (their answer is notionMCPViewAnswer); warnings say what the configure
// string set that fetch doesn't show (mcp_view_configure_checks.go).
type notionMCPViewOutput struct {
	Result        string         `json:"result"`
	Object        string         `json:"object"`
	ID            string         `json:"id"`
	URL           string         `json:"url"`
	Name          string         `json:"name"`
	Type          string         `json:"type"`
	DataSourceURL string         `json:"data_source_url"`
	ParentPageID  string         `json:"parent_page_id"`
	Config        map[string]any `json:"config,omitempty"`
	Duplicate     bool           `json:"duplicate"`
	Warnings      []string       `json:"warnings,omitempty"`
}

// notionMCPViewAnswer is what notion-create-view and notion-update-view
// answer, as Notion's do (2026-11-21): the result, and warnings when there
// are any.
type notionMCPViewAnswer struct {
	Result   string   `json:"result"`
	Warnings []string `json:"warnings,omitempty"`
}

// mcpViewAnswered is the view's answer from what the tool made of it.
func mcpViewAnswered(answer *mcp.CallToolResult, output notionMCPViewOutput, err error) (*mcp.CallToolResult, notionMCPViewAnswer, error) {
	return answer, notionMCPViewAnswer{Result: output.Result, Warnings: output.Warnings}, err
}

// mcpViewWithResult adds what Notion's create and update say of a view (seen
// 2026-11-05) to the answer: a line naming it, and the view as fetch gives it,
// which its config is too — by property names, never the stored settings
// that name properties by Leafen's IDs. The line alone stands where the view
// can't be read back.
func mcpViewWithResult(
	ctx context.Context,
	app core.App,
	answer *mcp.CallToolResult,
	output notionMCPViewOutput,
	err error,
	line func(notionMCPViewOutput) string,
) (*mcp.CallToolResult, notionMCPViewOutput, error) {
	if err != nil {
		return answer, output, err
	}
	output.Config, output.Result = nil, line(output)
	authority, authorityErr := mcpAuthorityFromContext(ctx)
	if authorityErr != nil {
		return answer, output, nil
	}
	location, loadErr := loadMCPViewLocation(app, output.ID)
	if loadErr != nil {
		return answer, output, nil
	}
	config, found, readErr := mcpLocatedViewFetchConfig(app, authority, location)
	if readErr != nil || !found {
		return answer, output, nil
	}
	text, textErr := mcpFetchJSON(config)
	if textErr != nil {
		return answer, output, nil
	}
	output.Config = config
	output.Result = fmt.Sprintf("%s\n\n<view url=\"%s\">\n%s\n</view>", line(output), output.URL, text)
	return answer, output, nil
}

func mcpViewCreatedLine(view notionMCPViewOutput) string {
	return fmt.Sprintf("Created view \"%s\" (%s) — %s", view.Name, view.Type, view.URL)
}

func mcpViewUpdatedLine(view notionMCPViewOutput) string {
	return fmt.Sprintf("Updated view \"%s\" — %s", view.Name, view.URL)
}
