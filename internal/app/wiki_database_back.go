package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A page that turns back into the wiki a version of it was
// (page_history_restore_wiki.go) takes back that wiki's database, which
// undoing the wiki sent to the trash: its name, properties and views as the
// version had them, and each page that was one of its pages with the values
// it had then — its owner, tags, verification and any other. A page that
// wasn't in the wiki then comes in as one does into a new wiki. The change
// otherwise goes as a page's turn into a wiki goes (wiki_database_job.go),
// each step kept, so one a stop cut goes on where it was.

// wikiDatabaseBack is the database a conversion takes back, with the version
// it reads it at, and how far it is.
type wikiDatabaseBack struct {
	BlockID   string `json:"blockId"`
	SourceID  string `json:"sourceId"`
	VersionID string `json:"versionId"`
	At        int64  `json:"at"`
	// AsThen is set once its name, properties and views are the version's.
	AsThen bool `json:"asThen,omitempty"`
	// RelatedThrough is the last page whose relations are back, by its ID.
	RelatedThrough string `json:"relatedThrough,omitempty"`
}

// bringBackWikiDatabase makes an undone wiki's database, on its page again,
// the wiki's: its Owner and Verification are the pair it was made with. A
// wiki takes no page rule, so those it has go with what they gave, as one
// someone deletes does: a share left without its rule was nobody's to find.
func bringBackWikiDatabase(app core.App, pageID string, then pageHistoryWikiThen) error {
	pair := verificationPairNames{}
	if err := app.DB().NewQuery(`
		SELECT {:source} AS [[id]],
			COALESCE((SELECT [[id]] FROM {{leafen_database_properties}}
				WHERE [[data_source_id]] = {:source} AND [[type]] = 'verification' ORDER BY [[position]], [[id]] LIMIT 1), '') AS [[verification]],
			COALESCE((SELECT [[id]] FROM {{leafen_database_properties}}
				WHERE [[data_source_id]] = {:source} AND [[type]] = 'person'
				ORDER BY [[id]] LIKE 'wiki-owner-%' DESC, [[position]], [[id]] LIMIT 1), '') AS [[owner]]
	`).Bind(dbx.Params{"source": then.SourceID}).One(&pair); err != nil {
		return err
	}
	result, err := app.DB().NewQuery(`
		UPDATE {{leafen_data_sources}}
		SET [[wiki]] = 1, [[wiki_owner_property_id]] = {:owner}, [[wiki_verification_property_id]] = {:verification}
		WHERE [[id]] = {:source} AND [[page_id]] = {:pageId}
	`).Bind(dbx.Params{
		"source": then.SourceID, "pageId": pageID, "owner": pair.Owner, "verification": pair.Verification,
	}).Execute()
	if err := requireOneAffected(result, err); err != nil {
		return err
	}
	rules, err := loadDatabasePageRulesOfSource(app, then.SourceID)
	if err != nil || len(rules) == 0 {
		return err
	}
	for _, rule := range rules {
		if err := deleteDatabasePageRule(app, rule.ID); err != nil {
			return err
		}
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return err
	}
	notePageSharingChangedAfterCommit(app, page.GetString("workspace_id"))
	recheckCollaborationAccessAfterCommit(app)
	return nil
}

// wikiDatabaseAsThen gives the database a conversion takes back its name,
// properties and views as the version had them, its pages not yet in it.
func (p *pocketBaseYgoPersistence) wikiDatabaseAsThen(
	ctx context.Context, job storedWikiMutation, payload wikiDatabaseJobPayload,
) error {
	back := *payload.Back
	version, err := loadPageHistoryVersion(p.app, job.TargetPageID, back.VersionID)
	if err != nil {
		return refusedUnlessStorage(errWikiConflict, err)
	}
	state, err := materializePageHistoryVersion(p.app, job.TargetPageID, version.VersionCursor)
	if err != nil {
		return err
	}
	scope := pageHistoryDatabaseScope{ContainerID: back.BlockID}
	if held, found := state.Databases[back.SourceID]; found {
		plan, err := planPageHistoryDatabaseRestore(
			p.app, job.ActorID, job.WorkspaceOwnerID, job.TargetPageID, back.SourceID, held,
			&pageHistoryThen{PageID: job.TargetPageID, Cursor: version.VersionCursor, At: back.At}, pageHistoryRestoreRequest{}, scope,
		)
		if err != nil {
			return err
		}
		// Pages put in it since, on the page as a database of its own, stay.
		plan.rows, plan.rowsBack, plan.rowsAway = nil, nil, nil
		plan.authorize = wikiJobAuthorization(job)
		if err := p.applyPageHistoryDatabaseRestore(ctx, job.ActorID, job.TargetPageID, job.ID, plan); err != nil {
			return err
		}
	}
	back.AsThen = true
	payload.Back = &back
	return p.goOnWithWikiDatabaseBack(job, payload)
}

// goOnWithWikiDatabaseBack keeps how far a conversion taking back a database
// is, and has it go on.
func (p *pocketBaseYgoPersistence) goOnWithWikiDatabaseBack(job storedWikiMutation, payload wikiDatabaseJobPayload) error {
	return p.app.RunInTransaction(func(txApp core.App) error {
		if err := saveWikiDatabaseJobPayload(txApp, job.ID, payload); err != nil {
			return err
		}
		return rescheduleWikiMutation(txApp, job.ID, job.Phase)
	})
}

// wikiSourcePropertyTypes are the types of a data source's live properties a
// version's values are given back in, its title apart: a page's name is its
// own, and no part of the wiki's version.
func wikiSourcePropertyTypes(app core.App, sourceID string) (map[string]string, error) {
	rows := []struct {
		ID   string `db:"id"`
		Type string `db:"type"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[property]].[[id]], [[property]].[[type]] FROM {{leafen_database_properties}} AS [[property]]
		WHERE [[property]].[[data_source_id]] = {:source} AND [[property]].[[type]] != 'title'
			AND ` + databasePropertyNotTrashedSQL("[[property]].[[id]]") + `
	`).Bind(dbx.Params{"source": sourceID}).All(&rows); err != nil {
		return nil, err
	}
	types := make(map[string]string, len(rows))
	for _, row := range rows {
		types[row.ID] = row.Type
	}
	return types, nil
}

// wikiPageValuesThen are the values a page had in the wiki at the version's
// time, none for a page that wasn't in it: those of the types asked for, or
// the relations alone.
func wikiPageValuesThen(app core.App, types map[string]string, pageID string, at int64, relations bool) (map[string]graphRowValue, error) {
	then, err := pageHistoryRowValuesAt(app, pageID, at)
	if err != nil {
		return nil, err
	}
	inWiki, asked := false, map[string]string{}
	for propertyID, valueType := range types {
		if _, held := then[propertyID]; held {
			inWiki = true
		}
		if (valueType == graphValueTypeRelation) == relations {
			asked[propertyID] = valueType
		}
	}
	if !inWiki {
		return nil, nil
	}
	return pageHistoryRowRestoreValues(asked, then)
}

// giveBackWikiPageValues puts in the rows a window of pages becomes the
// values each had in the wiki it was in then, its relations apart: the pages
// they name may not be the wiki's yet.
func (back *wikiDatabaseBack) giveBackWikiPageValues(app core.App, workspaceID string, operations []graphOperation) error {
	types, err := wikiSourcePropertyTypes(app, back.SourceID)
	if err != nil {
		return err
	}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertRow || operation.Row == nil {
			continue
		}
		values, err := wikiPageValuesThen(app, types, operation.Row.ID, back.At, false)
		if err != nil {
			return err
		}
		if err := leavePageHistoryGoneFiles(app, workspaceID, values); err != nil {
			return err
		}
		for propertyID, value := range values {
			operation.Row.Values[propertyID] = value
		}
	}
	return nil
}

// relateWikiPagesBack gives back the relations a window of the wiki's pages
// had then, once all of them are its pages, and reports whether none is left.
func (p *pocketBaseYgoPersistence) relateWikiPagesBack(
	ctx context.Context, job storedWikiMutation, payload wikiDatabaseJobPayload,
) (bool, error) {
	back := *payload.Back
	types, err := wikiSourcePropertyTypes(p.app, back.SourceID)
	if err != nil {
		return false, err
	}
	related := false
	for _, valueType := range types {
		related = related || valueType == graphValueTypeRelation
	}
	if !related {
		return true, nil
	}
	window := []string{}
	if err := p.app.DB().NewQuery(`
		SELECT [[page_id]] FROM {{leafen_wiki_mutation_items}}
		WHERE [[job_id]] = {:jobId} AND [[depth]] > 0 AND [[page_id]] > {:through}
		ORDER BY [[page_id]] LIMIT {:limit}
	`).Bind(dbx.Params{"jobId": job.ID, "through": back.RelatedThrough, "limit": maxWikiMutationItemsPerTurn}).Column(&window); err != nil {
		return false, err
	}
	if len(window) == 0 {
		return true, nil
	}
	digest := sha256.Sum256([]byte("wiki-relate-back\x00" + job.ID + "\x00" + window[0]))
	_, err = p.applyContentGraphMutationContext(ctx, job.ActorID, job.TargetPageID,
		graphMutationInput{MutationID: "wiki-relate-back:" + job.ID + ":" + window[0]},
		contentGraphMutationHooks{
			Authorize:                wikiJobAuthorization(job),
			SuppressAutomationEvents: true,
			SuppressNotifications:    true,
			ResolveRequestHash: func(core.App, pageAuthorization, *crdt.Doc) (string, error) {
				return hex.EncodeToString(digest[:]), nil
			},
			Prepare: func(txApp core.App, authorization pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				operations, err := wikiPageRelationsThen(txApp, job, back, authorization, types, window)
				return contentGraphMutationPreparation{Operations: operations, Deferred: err == nil && len(operations) == 0}, err
			},
		})
	if err != nil {
		return false, err
	}
	back.RelatedThrough = window[len(window)-1]
	payload.Back = &back
	return false, p.goOnWithWikiDatabaseBack(job, payload)
}

// wikiPageRelationsThen are the rows of the wiki's pages with the relations
// they had then, those that differ alone.
func wikiPageRelationsThen(
	app core.App, job storedWikiMutation, back wikiDatabaseBack, holder pageAuthorization, types map[string]string, pageIDs []string,
) ([]graphOperation, error) {
	operations := []graphOperation{}
	for _, pageID := range pageIDs {
		values, err := wikiPageValuesThen(app, types, pageID, back.At, true)
		if err != nil {
			return nil, err
		}
		if len(values) == 0 {
			continue
		}
		now, err := readPageHistoryRowValuesNow(app, pageID)
		if err != nil {
			return nil, err
		}
		if _, err := leavePageHistoryUnreachableRelations(app, job.ActorID, holder, values, now); err != nil {
			return nil, err
		}
		if !pageHistoryRowValuesDiffer(values, now) {
			continue
		}
		row, err := loadDatabaseRowPageAuthority(app, pageID)
		if err != nil {
			return nil, err
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertRow, Row: &graphDatabaseRow{
			ID: pageID, DataSourceID: back.SourceID, SubitemParentID: optionalDatabaseRowParent(row.SubitemParentID),
			Position: row.Position, Values: values,
		}})
	}
	return operations, nil
}
