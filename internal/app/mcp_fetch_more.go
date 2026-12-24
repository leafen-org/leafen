package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notion-fetch reads several pages in one call: its more_ids beside its id.
// Reading one a call, an agent asked what a database's rows say called it once
// a row, about sixty times, each answer repeating the data source's schema
// (2026-12-22). What more_ids names comes in its order after the page
// id names, each its title, address and text as its own fetch gives them, a
// data source's schema with the first of its pages alone; one that can't be
// read says why in its place, and the rest are read. An answer keeps to the
// length answers grow to (mcpNotionAnswerLength): those it has no room for
// are named in more_left, for another call.

// mcpFetchMoreMost is how many more_ids one call reads.
const mcpFetchMoreMost = 50

// notionMCPFetchedMore is one of what more_ids named.
type notionMCPFetchedMore struct {
	ID        string `json:"id"`
	Title     string `json:"title,omitempty"`
	URL       string `json:"url,omitempty"`
	Text      string `json:"text,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
	Error     string `json:"error,omitempty" jsonschema:"Why this one wasn't read"`
}

// mcpFetchMore adds what more_ids named to the answer of the page read first.
func mcpFetchMore(ctx context.Context, app core.App, output *notionMCPFetchOutput, input notionMCPFetchInput) error {
	ids := []string{}
	for _, id := range input.MoreIDs {
		if id = strings.TrimSpace(id); id != "" && id != strings.TrimSpace(input.ID) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	length, err := mcpAnswerLength(output)
	if err != nil {
		return failedBecause(errMCPToolFailed, err)
	}
	for index, id := range ids {
		if err := ctx.Err(); err != nil {
			return failedBecause(errMCPToolFailed, err)
		}
		more := notionMCPFetchedMore{ID: id}
		if _, read, err := fetchMCPNotionObject(ctx, app, id, input.IncludeDiscussions); err != nil {
			more.Error = mcpFetchMoreError(app, err)
		} else {
			more.Title, more.URL, more.Text, more.Truncated = read.Title, read.URL, read.Text, read.Truncated
		}
		size, err := mcpAnswerLength(more)
		if err != nil {
			return failedBecause(errMCPToolFailed, err)
		}
		// One at least comes, or a call for the rest would never get past it.
		if length += size + 1; length > mcpNotionAnswerLength && index > 0 {
			output.MoreLeft = ids[index:]
			return nil
		}
		output.More = append(output.More, more)
	}
	return nil
}

// mcpFetchMoreError is why one of them wasn't read, in the words its own
// fetch gives.
func mcpFetchMoreError(app core.App, err error) string {
	said := mcpRefusedFailure(err, mcpOwnWords(err.Error()))
	reason, bare := mcpBareReasons[strings.TrimSpace(said)]
	if bare && strings.Count(reason, "%s") == 1 {
		said = strings.TrimSpace(said) + ": " + fmt.Sprintf(reason, "notion-fetch")
	} else if bare {
		app.Logger().Warn("leafen mcp fetch of one of several failed", diagnosticCauseAttributes(err)...)
		said = strings.TrimSpace(said) + ": it couldn't be read this time; fetch it again"
	}
	return mcpOutwardIDs(app, said)
}

// checkMCPFetchMore refuses more of them than a call reads.
func checkMCPFetchMore(input notionMCPFetchInput) error {
	if len(input.MoreIDs) > mcpFetchMoreMost {
		return mcpInvalid("more_ids names at most %d: read the rest in another call", mcpFetchMoreMost)
	}
	return nil
}

type mcpSchemasShownKey struct{}

// withMCPSchemasOnce has a call's pages show each data source's schema once.
func withMCPSchemasOnce(ctx context.Context) context.Context {
	return context.WithValue(ctx, mcpSchemasShownKey{}, map[string]bool{})
}

// mcpSchemaShownAlready says whether the call has shown the data source's
// schema, and that it has from now on; a call that reads one page never has.
func mcpSchemaShownAlready(ctx context.Context, dataSourceID string) bool {
	shown, once := ctx.Value(mcpSchemasShownKey{}).(map[string]bool)
	already := once && shown[dataSourceID]
	if once {
		shown[dataSourceID] = true
	}
	return already
}
