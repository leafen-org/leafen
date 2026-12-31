package app

import (
	"context"
	"encoding/base64"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// contentGraphMutationRecord is what applying a page's content graph
// mutation (content_graph_mutation_owner.go) leaves for persisting it in the
// same transaction: its receipt, the page's edit, its notices, the work it
// sets off and its history and updates. Persisting it says whether it set off
// automations and which rows a person added, for the mutation to settle after
// it commits.
type contentGraphMutationRecord struct {
	pageID, principalID, teller, contentOwnerID, requestHash              string
	input                                                                 graphMutationInput
	hooks                                                                 contentGraphMutationHooks
	receipt                                                               *graphMutationReceipt
	dateCommand                                                           *databaseDateCommand
	historyDatabases                                                      *pageHistoryDatabaseCapture
	historyRows                                                           *pageHistoryRowCapture
	historyGraphDeltas                                                    []pageHistoryGraphDelta
	placedAgain                                                           []string
	createdAt                                                             int64
	interactionActorID, interactionOrganizationID, interactionWorkspaceID string
	automationAuthorization                                               pageAuthorization
	automationFacts                                                       databaseAutomationMutationFacts
	rowNotifications                                                      databaseRowNotificationPlan
	relationPairWork                                                      []databaseRelationPairWork
	lockOnly                                                              bool
	automationEventsAdmitted                                              *bool
	addedRows                                                             *[]string
}

func (m contentGraphMutationRecord) persist(operationContext context.Context, txApp core.App, update, stateVector []byte) error {
	m.receipt.StateVector = base64.StdEncoding.EncodeToString(stateVector)
	err := storeGraphMutationReceipt(
		operationContext, txApp, m.contentOwnerID, m.pageID, m.requestHash, *m.receipt, m.dateCommand,
		graphChangeParts(m.input, m.hooks, *m.receipt, m.historyDatabases, m.historyGraphDeltas, m.placedAgain), m.hooks.moveMade(), m.createdAt,
	)
	if err != nil {
		return err
	}
	// The change edits the page where its last edited time counts it.
	if err := noteGraphPageEdited(
		operationContext, txApp, m.pageID, m.principalID, *m.receipt, m.input.Operations, m.historyRows, m.hooks,
	); err != nil {
		return err
	}
	// Leafen's own upkeep is no page interaction; its version is Leafen's
	// (m.teller), and no app hears of it (content_graph_mutation_leafen_own.go).
	if m.interactionActorID != "" && !m.hooks.LeafenOwn {
		if err := recordNotionAdminLegalHoldPageInteraction(txApp, pageEditedInteraction(
			"content-graph", m.pageID+"\x00"+m.interactionActorID+"\x00"+m.input.MutationID,
			m.interactionOrganizationID, m.interactionWorkspaceID,
			m.pageID, m.interactionActorID, m.createdAt,
		)); err != nil {
			return err
		}
	}
	*m.automationEventsAdmitted, err = admitDatabaseAutomationEvents(
		txApp, m.automationAuthorization,
		m.principalID, m.input.MutationID, m.requestHash, m.automationFacts,
	)
	if err != nil {
		return err
	}
	if err := deliverDatabaseRowNotifications(operationContext, txApp, m.rowNotifications, m.createdAt); err != nil {
		return err
	}
	if err := admitDatabaseRowFollowerFanouts(txApp, m.rowNotifications, m.createdAt); err != nil {
		return err
	}
	if err := admitDatabaseRelationPairWork(
		txApp, m.contentOwnerID, m.interactionWorkspaceID, m.principalID, m.pageID+":"+m.input.MutationID,
		relationPairWorkBy(m.relationPairWork, m.principalID, m.hooks),
	); err != nil {
		return err
	}
	if m.interactionActorID != "" {
		if err := reconcileDatabaseDateReminders(
			operationContext, txApp, m.interactionWorkspaceID, m.pageID, m.interactionActorID,
			m.input.Operations, time.UnixMilli(m.createdAt),
		); err != nil {
			return err
		}
		if err := reconcileDatabaseDeadlines(
			operationContext, txApp, m.interactionWorkspaceID, m.pageID, m.interactionActorID,
			m.input.Operations, time.UnixMilli(m.createdAt),
		); err != nil {
			return err
		}
	}
	if err := insertStructuralGraphChangeContext(
		operationContext,
		txApp, m.contentOwnerID, m.pageID, m.input.MutationID, m.requestHash,
		m.receipt.Cursor, update, m.createdAt,
	); err != nil {
		return err
	}
	// Words the DLP policy held back stay out of the room (content_graph_mutation_words.go).
	publishGraphWordsAfterCommit(txApp, m.pageID, m.receipt.Cursor, wordsUnlessHeld(m.hooks.Words, !m.receipt.WordsStored), m.receipt.TextUpdate != "")
	databases, err := m.historyDatabases.finish(txApp)
	if err != nil {
		return err
	}
	// A person's change to a data source's properties, name or icon edits it
	// and its database, unless it is the database's own kept edit
	// (database_schema_edit_time.go).
	if graphChangeIsSomeones(m.principalID, m.hooks) && !databaseEditTimesKept(operationContext) {
		if err := noteDatabaseSchemasEdited(txApp, m.historyDatabases, databases, m.principalID, m.createdAt); err != nil {
			return err
		}
	}
	rows, err := m.historyRows.finish(txApp)
	if err != nil {
		return err
	}
	made := []string{}
	for _, change := range rows {
		if change.Change != pageHistoryChangeRowAdded {
			continue
		}
		if m.hooks.PersonChange {
			*m.addedRows = append(*m.addedRows, change.ID)
		}
		made = append(made, change.ID)
	}
	if err := shareMadePagesWithMaker(txApp, m.automationAuthorization, m.principalID, made, time.UnixMilli(m.createdAt)); err != nil {
		return err
	}
	// A page a person adds to a wiki goes last under the page above it (wiki_page_links.go).
	if err := placeAddedWikiPagesLast(txApp, *m.addedRows); err != nil {
		return err
	}
	rows = append(rows, m.hooks.HistoryRows...)
	return recordPageHistoryGraphMutation(
		txApp, m.pageID, m.teller, update, m.historyGraphDeltas, databases, rows,
		workspaceActivityGraphContext{Databases: m.historyDatabases, Rows: m.historyRows, LockOnly: m.lockOnly, CommentMarks: m.hooks.CommentMarks,
			KeepsEdits:  m.hooks.PreserveRowEditStamps,
			Maintenance: m.hooks.LeafenOwn, BecameDatabase: m.input.PageKind != nil && *m.input.PageKind == pageKindDatabase, PagesMadeRows: m.hooks.PagesMadeRows, WikiHome: m.hooks.WikiHomeMade},
	)
}
