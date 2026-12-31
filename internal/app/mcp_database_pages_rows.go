package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The pages notion-create-pages makes in a data source are made in one
// change, all of them or none (createNotionDatabaseRowPages), and their
// bodies are written after it one by one, as under a page. Made one by one,
// each with its body, a server killed part way through kept the first of
// them with no answer sent — 10 and 25 of an agent's 60 (2026-11-29) — and
// the agent, sending the call again, made those twice. Cut before the change
// takes, the call made none, so it is sent again as it was; cut after it,
// it made them all, and its answer, when one can be sent, says the bodies
// left (mcpCreatedPagesPartly). They share the call's created time, as
// Notion's (createNotionDatabaseRowPages).

// mcpDatabaseRowsPlan is what a call's checks found for its pages, by their
// place in it: templates and what their pages are made without, icons and covers, the pages their bodies move in,
// and what reading their values said.
type mcpDatabaseRowsPlan struct {
	templates     []notionPageTemplateRequest
	leftOut       [][]mcpMarkdownWarning
	presentations []notionPagePresentationRequest
	moved         []mcpCreatePageMoves
	sent          mcpSentReferences
	said          []mcpMarkdownSaid
}

// makeMCPDatabaseRows makes a create-pages call's database pages, checked,
// in one change under parent, the data source dataSourceID, then writes
// their bodies.
func makeMCPDatabaseRows(
	ctx context.Context, app core.App, persistence *pocketBaseYgoPersistence, authority mcpAuthority,
	parent notionDatabaseRowPageAuthorization, dataSourceID string, definitions []notionMCPCreatePageDefinition, plan mcpDatabaseRowsPlan,
) (notionMCPCreatePagesOutput, error) {
	output := notionMCPCreatePagesOutput{Pages: make([]notionMCPCreatedPage, 0, len(definitions))}
	creations := make([]notionDatabaseRowPageCreation, 0, len(definitions))
	rowIDs := make([]string, 0, len(definitions))
	ids := mcpCreatedRowIDs(ctx, dataSourceID, len(definitions))
	for index, definition := range definitions {
		// Sent again with its key, the call answers with the pages it made (mcp_tool_idempotency.go).
		rowID, made, err := mcpCreatedRow(ctx, app, dataSourceID, ids[index])
		if err != nil {
			return notionMCPCreatePagesOutput{}, failedBecause(errMCPToolFailed, err)
		}
		output.said(index, append(plan.said[index].answer(), plan.leftOut[index]...))
		output.Pages = append(output.Pages, notionMCPCreatedPage{ID: rowID, URL: mcpPageURL(authority, rowID), Duplicate: made})
		if made {
			continue
		}
		properties := definition.Properties
		creations = append(creations, notionDatabaseRowPageCreation{
			Parent: parent, RowID: rowID, Template: plan.templates[index], Presentation: plan.presentations[index],
			Properties: func(txApp core.App, current notionDatabaseRowPageAuthorization) (notionRequestProperties, error) {
				values, err := mcpDatabasePageProperties(txApp, authority, current, properties, plan.sent, nil)
				return sortedNotionRequestProperties(values), err
			},
		})
		rowIDs = append(rowIDs, rowID)
	}
	written := make([]bool, len(definitions))
	for index, definition := range definitions {
		written[index] = definition.Content != ""
	}
	if made, err := createNotionDatabaseRowPages(ctx, persistence, mcpCreatedRowsMutation(ctx, rowIDs), creations); err != nil {
		if made {
			// All made, a template page's body not copied and no body written.
			left := mcpBodiesLeft{}
			for index := range definitions {
				if written[index] && !mcpBodyKept(app, output.Pages[index]) {
					left.without = append(left.without, index)
				}
			}
			return output, mcpCreatedPagesPartly(app, output.Pages, len(definitions), left, plan.sent.pageError(err))
		}
		// None made now; those the call given its key made before stay as they are.
		before := 0
		for before < len(output.Pages) && output.Pages[before].Duplicate {
			before++
		}
		return output, mcpCreatedPagesPartly(app, output.Pages[:before], len(definitions), mcpBodiesLeft{}, plan.sent.pageError(err))
	}
	for index, definition := range definitions {
		// One made before by the same call is without its body when that call was cut before writing it (mcpBodyKept).
		if !written[index] || mcpBodyKept(app, output.Pages[index]) {
			continue
		}
		warnings, err := writeMCPCreatedBody(ctx, app, output.Pages[index].ID, definition, plan.moved[index])
		if err != nil {
			// All made, those before it with their bodies (mcp_page_create_partial.go).
			return output, mcpCreatedPagesPartly(app, output.Pages, len(definitions), mcpBodilessFrom(app, output.Pages, written, index), err)
		}
		output.said(index, warnings)
	}
	return output, nil
}
