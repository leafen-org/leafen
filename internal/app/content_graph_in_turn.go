package app

import (
	"fmt"
	"strings"
)

// A page's changes can come in one request, one after another (inTurn), each
// under its own mutation ID: the content route takes each in its turn as it
// takes one change alone (createContentGraphMutation), so one it took
// already — sent by itself too, and landed first — is answered as taken and
// it goes on to the next, and each sent again later by its own ID is answered
// as taken. That is how a page's changes not yet answered go as the page goes
// (the editor's nativeLeavingTogether.ts): sent apart then, two reach the
// server in either order; sent as one change made of them all under a new
// ID, each was taken again when it went again in its turn after the next
// opening, and a block's deletion among them was refused, the block gone
// already (2026-11-30: a new line's link picker closed by Escape as the tab
// closed, on a server answering in 400 ms; kept back instead, the line stayed
// on the server until the page was opened again in that browser). The first
// change refused stops the rest, refused as it would be alone, its place
// named (inTurn[n]). A change among them may write a row's values
// (content_graph_row_values_turn.go), a row's making may name the
// template it starts from, and what only a route of its own takes goes by
// that route in its turn (content_graph_route_turn.go).

// graphMutationsInTurn are the changes a request holds, in their turn: the
// request itself, or each of inTurn as a change of its own with its text;
// and what keeps them from being taken, or "". Their operations' kinds come
// without the spaces around them, before anything asks what they change: a
// check that looked before they were cut took one written with a space for
// none it knows (a column deleted past enforceDatabaseMutationDeletionBoundary).
func graphMutationsInTurn(input graphMutationInput) ([]graphMutationInput, string) {
	if len(input.InTurn) == 0 {
		trimGraphOperationKinds(input.Operations)
		return []graphMutationInput{input}, ""
	}
	if reason := graphMutationsInTurnRefusal(input); reason != "" {
		return nil, reason
	}
	changes := make([]graphMutationInput, 0, len(input.InTurn))
	for _, change := range input.InTurn {
		trimGraphOperationKinds(change.Operations)
		changes = append(changes, graphMutationInput{
			MutationID: strings.TrimSpace(change.MutationID), Operations: change.Operations, Words: change.Words, Typing: change.Typing,
			RowTemplates: change.RowTemplates,
		})
	}
	return changes, ""
}

func trimGraphOperationKinds(operations []graphOperation) {
	for index := range operations {
		operations[index].Kind = strings.TrimSpace(operations[index].Kind)
	}
}

// graphMutationsInTurnRefusal is what keeps a request's changes in turn from
// being taken, or "": they go alone, each a change of the page's content with
// its own ID.
func graphMutationsInTurnRefusal(input graphMutationInput) string {
	switch {
	case len(input.InTurn) > maxGraphMutationsInTurn:
		return fmt.Sprintf("inTurn holds %d changes, over %d: send them as more than one request", len(input.InTurn), maxGraphMutationsInTurn)
	case len(input.Operations) > 0 || input.BasePageCursor != nil || input.BaseGraphRevision != nil || input.PageTitle != nil ||
		len(input.TextUpdates) > 0 || input.PageKind != nil || input.ReplacesPage != nil || input.Words != "" || input.Typing != "" ||
		len(input.RowTemplates) > 0 || input.AsHeld:
		return "inTurn goes alone: each of its changes holds its own operations, the request none"
	}
	seen := make(map[string]struct{}, len(input.InTurn))
	for index, change := range input.InTurn {
		id := strings.TrimSpace(change.MutationID)
		if id == "" || len(id) > maxGraphIdentifierLength {
			return fmt.Sprintf("inTurn[%d].mutationId is a new id of yours, 1–%d bytes, so the same change sent again isn't made twice",
				index, maxGraphIdentifierLength)
		}
		if _, twice := seen[id]; twice {
			return fmt.Sprintf("inTurn[%d].mutationId %q names an earlier change of inTurn: each goes once", index, id)
		}
		seen[id] = struct{}{}
		if change.RowValues != nil && (len(change.Operations) > 0 || change.Words != "" || change.Typing != "" || len(change.RowTemplates) > 0) {
			return fmt.Sprintf("inTurn[%d].rowValues goes alone: a row's values are a change of their own, with no operations or text", index)
		}
		if reason := graphRouteTurnRefusal(change, fmt.Sprintf("inTurn[%d]", index)); reason != "" {
			return reason
		}
	}
	return ""
}

// graphChangesShapeRefusal is why an operation of the changes isn't one
// change of its kind (graphOperationShapeProblem), or nil. It is asked of
// them all before any is taken: the checks before saving read each
// operation's payload by its kind, so one sent without it — or with another
// in its place — was answered as the server's failure, not as the field to
// give.
func graphChangesShapeRefusal(changes []graphMutationInput, inTurn bool) error {
	for turn, change := range changes {
		for index, operation := range change.Operations {
			if err := graphOperationShapeProblem(index, operation); err != nil {
				return graphRefusalInTurn(err, inTurn, turn)
			}
		}
	}
	return nil
}

// graphRefusalInTurn names the change of inTurn a refusal is about, its
// field as inTurn[n]. names it; a change alone, err as it is.
func graphRefusalInTurn(err error, inTurn bool, turn int) error {
	if !inTurn {
		return err
	}
	return graphRefusalAt(err, fmt.Sprintf("inTurn[%d].", turn))
}
