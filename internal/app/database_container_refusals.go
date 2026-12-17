package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// What an inline database's block says to fix (request_refusal.go): the key
// of its content as the change names it — the sources it shows, the ones it
// links, the name and icon a linked database has of its own — and what it
// takes, after "Check the inline database content." and the like.

// databaseContainerProblem is why a database block's content doesn't read as
// one, which keys the server doesn't know may still stand in.
func databaseContainerProblem(err error) string {
	if reason := bodyRefusalReason("", err); strings.Contains(reason, " takes ") {
		return "content." + reason
	}
	return "content is a JSON object: dataSourceId, a data source's ID, viewId, the view it opens on, and what else a database's block keeps"
}

// databaseSourceListProblem is why a list of data sources' IDs a database's
// block names field isn't one.
func databaseSourceListProblem(field string) string {
	return fmt.Sprintf("content.%s is a list of data source IDs, each 1–%d bytes with no spaces at its ends", field, maxGraphIdentifierLength)
}

// databaseLinkedMembersProblem is why the data sources a database links beside
// its own aren't a list of them.
const databaseLinkedMembersProblem = `content.linkedMembers is a list of {"dataSourceId": the data source linked, "sourceContainerId": the block of the database it is in}`

// linkedDatabaseNameProblem is why a linked database's own name isn't one.
func linkedDatabaseNameProblem(title json.RawMessage, titled bool) string {
	text := ""
	switch {
	case !titled:
		return "content.linkedTitleSpans goes with content.linkedTitle: send both"
	case json.Unmarshal(title, &text) != nil:
		return "content.linkedTitle is text"
	case text == "":
		return "content.linkedTitle is empty: leave it out and the database shows its source's name"
	case strings.TrimSpace(text) != text:
		return "content.linkedTitle has spaces at its ends"
	}
	return fmt.Sprintf("content.linkedTitle is %d characters, over %d", utf8.RuneCountInString(text), maxGraphTitleRunes)
}

// databaseNameSpansProblem is why the formatting of a name a database's block
// keeps isn't one: a span refused, or a name they don't spell.
func databaseNameSpansProblem(field string, raw json.RawMessage, name string) string {
	spans := []graphTextSpan{}
	if err := json.Unmarshal(raw, &spans); err != nil {
		return fmt.Sprintf(`content.%s is a list of pieces of text, [{"text": "…"}]`, field)
	}
	problem := graphTitleSpansProblem("content."+field, spans, false)
	if spelling, misspelled := strings.CutSuffix(problem, " must spell title"); misspelled {
		return spelling + " must spell " + name
	}
	return problem
}

// linkedDatabaseIconProblem is why a linked database's own icon isn't one.
func linkedDatabaseIconProblem() string {
	kinds := strings.ReplaceAll(", "+graphNamesList(graphDataSourceIconTypes), ", "+graphDataSourceIconNone, "")
	return "content.linkedIcon goes with content.linkedIconType, one of " + strings.TrimPrefix(kinds, ", ") +
		", and holds its value; leave both out and the database shows its source's icon"
}

// graphInlineDatabaseLinkProblem says which of the two a database's block needs it lacks.
func graphInlineDatabaseLinkProblem(index int, content databaseContainerBlockContent) string {
	missing := "dataSourceId, the ID of the data source it shows,"
	if content.DataSourceID != "" {
		missing = "viewId, the ID of the view it opens on,"
	}
	return fmt.Sprintf("operations[%d].block.content.%s is empty", index, missing)
}

// dashboardLayoutProblem is why a dashboard's rows don't place its widgets.
func dashboardLayoutProblem(config json.RawMessage) string {
	if err := json.Unmarshal(config, &dashboardViewConfig{}); err != nil {
		return "config." + bodyRefusalReason("view", err)
	}
	return "config.dashboardRows lists each widget view's ID once, none empty and none the dashboard's own"
}

// dashboardSizesProblem is what a dashboard's row heights and widget widths
// hold beside its rows.
func dashboardSizesProblem(field string) string {
	if field == "dashboardRowHeights" {
		return fmt.Sprintf("config.dashboardRowHeights gives each row of dashboardRows its height: %d to %d whole pixels, 0 for its usual height or %d to fit its content",
			minDashboardRowHeight, maxDashboardRowHeight, dashboardRowFitsContent)
	}
	return fmt.Sprintf("config.dashboardWidgetWidths gives each widget of each row in dashboardRows its width, %v to %v", float64(minDashboardWidgetWidth), float64(maxDashboardWidgetWidth))
}
