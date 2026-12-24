package app

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A content change's receipt as its page keeps it, in the same room
// transaction as the change (content_graph_mutation_owner.go): the cursor it
// takes and the row a replay of its mutation ID answers from
// (storedGraphMutationReplay).

type storedGraphMutation struct {
	MutationID  string `db:"mutation_id"`
	RequestHash string `db:"request_hash"`
	Cursor      int    `db:"cursor"`
	CountsJSON  string `db:"counts_json"`
	StateVector string `db:"state_vector"`
}

type storedGraphMutationReceipt struct {
	graphMutationCounts
	TextUpdate         string                    `json:"textUpdate,omitempty"`
	Page               *graphPageMutationReceipt `json:"page,omitempty"`
	MergedBlockContent bool                      `json:"mergedBlockContent,omitzero"`
	DateUndo           *databaseDateCommand      `json:"dateUndo,omitempty"`
	DependencyShifts   int                       `json:"dependencyShifts,omitzero"`
	// DependencyShiftTasks tells the moved rows are tasks.
	DependencyShiftTasks bool `json:"dependencyShiftTasks,omitzero"`
	// DependencyShiftsDenied counts the rows left where they were because
	// the writer may not change them.
	DependencyShiftsDenied int `json:"dependencyShiftsDenied,omitzero"`
	// RelationsEmptied are the relations made another type, by ID, and how
	// many cells of each lost their links (database_relations_emptied.go).
	RelationsEmptied map[string]int `json:"relationsEmptied,omitempty"`
	// MoveMade is what a row's move made in the database it went into, for
	// the move that undoes it (database_row_page_move_made.go).
	MoveMade *databaseRowPageMoveMade `json:"moveMade,omitempty"`
	// What the change alone changed in its page's graph, when that is its
	// rows and its databases' sources, views and properties
	// (content_graph_changed_rows.go).
	graphChangedParts
}

// storedGraphMutationReplay finds the change a page already took under a
// mutation ID and answers with its receipt as a duplicate. The same ID sent
// with another request is a conflict.
func storedGraphMutationReplay(
	app core.App,
	ownerID string,
	pageID string,
	mutationID string,
	requestHash string,
) (graphMutationReceipt, bool, error) {
	var stored storedGraphMutation
	err := app.DB().NewQuery(`
		SELECT [[mutation_id]], [[request_hash]], [[cursor]], [[counts_json]], [[state_vector]]
		FROM {{leafen_graph_mutations}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[mutation_id]] = {:mutationId}
	`).Bind(dbx.Params{"owner": ownerID, "pageId": pageID, "mutationId": mutationID}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return graphMutationReceipt{}, false, nil
	}
	if err != nil {
		return graphMutationReceipt{}, false, err
	}
	if stored.RequestHash != requestHash {
		return graphMutationReceipt{}, false, graphConflictError(
			errorCodeGraphMutationIDReused, "This ID was used for a different content change.",
		)
	}
	storedReceipt := storedGraphMutationReceipt{}
	if err := json.Unmarshal([]byte(stored.CountsJSON), &storedReceipt); err != nil {
		return graphMutationReceipt{}, false, err
	}
	dateCommand := ""
	if storedReceipt.DateUndo != nil {
		dateCommand = stored.MutationID
	}
	return graphMutationReceipt{
		MutationID: stored.MutationID, Cursor: stored.Cursor,
		Counts: storedReceipt.graphMutationCounts, Duplicate: true,
		StateVector: stored.StateVector, TextUpdate: storedReceipt.TextUpdate,
		Page: storedReceipt.Page, MergedBlockContent: storedReceipt.MergedBlockContent,
		DateCommand: dateCommand, DependencyShifts: storedReceipt.DependencyShifts,
		DependencyShiftTasks: storedReceipt.DependencyShiftTasks, DependencyShiftsDenied: storedReceipt.DependencyShiftsDenied,
		RelationsEmptied: storedReceipt.RelationsEmptied,
	}, true, nil
}

// nextGraphMutationCursor is the cursor a page's next change takes, one past
// the last its receipts hold.
func nextGraphMutationCursor(txApp core.App, ownerID string, pageID string) (int, error) {
	var lastCursor int
	if err := txApp.DB().NewQuery(`
		SELECT COALESCE(MAX([[cursor]]), 0)
		FROM {{leafen_graph_mutations}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId}
	`).Bind(dbx.Params{"owner": ownerID, "pageId": pageID}).Row(&lastCursor); err != nil {
		return 0, err
	}
	return lastCursor + 1, nil
}

// storedGraphMutationRequestHash is the request hash a page's receipt under
// a mutation ID holds, and whether it holds one.
func storedGraphMutationRequestHash(txApp core.App, ownerID, pageID, mutationID string) (string, bool, error) {
	var hashes []string
	err := txApp.DB().NewQuery(`
		SELECT [[request_hash]] FROM {{leafen_graph_mutations}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[mutation_id]] = {:mutationId}
		LIMIT 1
	`).Bind(dbx.Params{"owner": ownerID, "pageId": pageID, "mutationId": mutationID}).Column(&hashes)
	if err != nil || len(hashes) == 0 {
		return "", false, err
	}
	return hashes[0], true, nil
}

// storeGraphMutationReceipt keeps a change's receipt under its mutation ID
// and request: its counts, what it told the writer, the date command it can
// undo and what it alone changed in its page's graph
// (content_graph_changed_rows.go), with the page's state vector after it.
func storeGraphMutationReceipt(
	ctx context.Context,
	txApp core.App,
	ownerID string,
	pageID string,
	requestHash string,
	receipt graphMutationReceipt,
	dateUndo *databaseDateCommand,
	changed graphChangedParts,
	moveMade *databaseRowPageMoveMade,
	createdAt int64,
) error {
	countsJSON, err := json.Marshal(storedGraphMutationReceipt{
		graphMutationCounts:    receipt.Counts,
		TextUpdate:             receipt.TextUpdate,
		Page:                   receipt.Page,
		MergedBlockContent:     receipt.MergedBlockContent,
		DateUndo:               dateUndo,
		DependencyShifts:       receipt.DependencyShifts,
		DependencyShiftTasks:   receipt.DependencyShiftTasks,
		DependencyShiftsDenied: receipt.DependencyShiftsDenied,
		RelationsEmptied:       receipt.RelationsEmptied,
		graphChangedParts:      changed,
		MoveMade:               moveMade,
	})
	if err != nil {
		return err
	}
	_, err = txApp.DB().NewQuery(`
		INSERT INTO {{leafen_graph_mutations}}
			([[owner]], [[page_id]], [[mutation_id]], [[request_hash]], [[cursor]], [[counts_json]], [[state_vector]], [[created]])
		VALUES
			({:owner}, {:pageId}, {:mutationId}, {:requestHash}, {:cursor}, {:countsJSON}, {:stateVector}, {:created})
	`).Bind(dbx.Params{
		"owner": ownerID, "pageId": pageID, "mutationId": receipt.MutationID,
		"requestHash": requestHash, "cursor": receipt.Cursor, "countsJSON": string(countsJSON),
		"stateVector": receipt.StateVector, "created": createdAt,
	}).WithContext(ctx).Execute()
	return err
}

// changeTextAsRead is the text a change wrote, a Yjs update in base64 as its
// receipt gives it, as the change's writer reads the page
// (collaboration_reader_mentions.go): a mention they sent back in marks, as
// they had read it, is written with its page's title again, which the answer
// told them.
func changeTextAsRead(app core.App, writerID, pageID, textUpdate string) string {
	update, err := base64.StdEncoding.DecodeString(textUpdate)
	if err != nil || len(update) == 0 {
		return textUpdate
	}
	return base64.StdEncoding.EncodeToString(collaborationReaderUpdates(app, writerID)(openPageTextRoom(app, pageID), update))
}
