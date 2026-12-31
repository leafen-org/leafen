package app

import (
	"encoding/json"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The words under a database's title are its data source's description, as the
// Public API's databases and data sources give and take it: what people keep
// there for whoever works in the database — "one request, one row" — was seen
// by everyone but an agent (2026-12-29). A data source's fetch, and so its
// database's, gives it in the source's state, and notion-create-database and
// notion-update-data-source take it, as inline Markdown both ways.

// mcpDataSourceDescription is a data source's description in Markdown, "" for
// none.
func mcpDataSourceDescription(app core.App, authority mcpAuthority, location mcpDataSourceLocation) (string, error) {
	var words, spans string
	if err := app.DB().NewQuery(`SELECT [[description]], [[description_spans]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": location.ID}).Row(&words, &spans); err != nil {
		return "", err
	}
	if words == "" && spans == "" {
		return "", nil
	}
	return mcpPropertyMarkdown(words, decodeStoredTextSpans(spans), mcpPropertyMentions(app, authority, location.WorkspaceID)), nil
}

// mcpDescriptionFits refuses a description a data source can't keep.
func mcpDescriptionFits(written *string) error {
	if written != nil && utf8.RuneCountInString(*written) > maxGraphTextCharacters {
		return mcpInvalid("a description is at most %d characters", maxGraphTextCharacters)
	}
	return nil
}

// describeMCPDataSource puts the description a call gives on its change of
// the source: nil gives none, "" takes the one there away. Its mentions are
// named as the connection's Markdown names those of current, the page the
// source is on.
func describeMCPDataSource(
	app core.App, authority mcpAuthority, current pageAuthorization, sourceID string, written *string, operations []graphOperation,
) ([]graphOperation, error) {
	if written == nil {
		return operations, nil
	}
	words, spans, _ := mcpInlineMarkdownSpans(*written, mcpValueSitePages(app, authority, current))
	if len(spans) > 0 {
		var err error
		if spans, err = mcpPreparedPropertySpans(app, authority, current, spans); err != nil {
			return nil, err
		}
		if err = keepStoredMentionWords(app, spans, storedSourceDescriptionSpansSQL, dbx.Params{"id": sourceID}); err != nil {
			return nil, err
		}
		words = spelledName(spans)
	}
	encoded, _ := json.Marshal(words)
	kept, err := normalizeGraphRowValueSpans(graphValueTypeRichText, encoded, spans)
	if err != nil {
		return nil, err
	}
	for index, operation := range operations {
		if operation.Kind == graphOperationKindUpsertDataSource && operation.DataSource != nil && operation.DataSource.ID == sourceID {
			operations[index].DataSource.Description, operations[index].DataSource.DescriptionSpans = &words, kept
			return operations, nil
		}
	}
	return append(operations, graphOperation{Kind: graphOperationKindUpsertDataSource, DataSource: &graphDataSource{
		ID: sourceID, TitleOmitted: true, Description: &words, DescriptionSpans: kept,
	}}), nil
}
