package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// The same plan run again (what changed in Notion during the move comes): a
// migration keeps a ledger of what each Notion object it moved became, past
// the import job's own records. A run after the first starts from it, so the
// engine passes by what it already made and brings what is new; a row or a
// block Notion changed since the last run started takes Notion's values or
// text again, and a page Notion renamed takes its new title. A block the
// source deleted goes, unless somebody changed it in Leafen since; a page or
// row it no longer gives stays, named in the report
// (notion_migration_removed.go).

// The ledger also keeps each comment a run moved, by its source's ID, so a
// run again doesn't move it twice; comments aren't in the job's mappings.
const notionMigrationLedgerComment = "comment"

// preloadNotionMigrationLedger starts a run's job from what the migration's
// earlier runs made, a window of the ledger at a time
// (notion_migration_ledger_window.go).
func preloadNotionMigrationLedger(app core.App, migrationID, jobID string) error {
	now := time.Now().UTC().UnixMilli()
	return eachNotionMigrationLedgerWindow(app, migrationID, func(after, last string) error {
		_, err := app.DB().NewQuery(`
			INSERT OR IGNORE INTO {{leafen_notion_import_mappings}} ([[job_id]],[[source_id]],[[native_id]],[[kind]],[[created]])
			SELECT {:jobId}, [[source_id]], [[native_id]], [[kind]], {:now}
			FROM {{leafen_notion_migration_ledger}} WHERE [[migration_id]]={:migrationId}
				AND [[source_id]]>{:after} AND [[source_id]]<={:last}
				AND substr([[kind]],1,length({:taken}))!={:taken}
				AND [[kind]] NOT IN ({:comment},{:template},{:blockSource},{:asked},{:dataSourceById},{:viewById},{:options},{:conversion},{:pageChanged},{:pageRenamed},{:relations})
			ORDER BY [[source_id]], [[kind]]
		`).Bind(dbx.Params{
			"jobId": jobID, "migrationId": migrationID, "comment": notionMigrationLedgerComment,
			"template": notionMigrationLedgerTemplate, "blockSource": notionMigrationLedgerBlockSource,
			"asked": notionMigrationLedgerCommentsAsked, "dataSourceById": notionMigrationLedgerDataSourceByID,
			"viewById": notionMigrationLedgerViewByID, "options": notionMigrationLedgerOptions,
			"conversion": notionMigrationLedgerConversion, "pageChanged": notionMigrationLedgerPageChanged, "pageRenamed": notionMigrationLedgerPageRenamed,
			"relations": notionMigrationLedgerRelations, "taken": notionMigrationLedgerTaken, "after": after, "last": last, "now": now,
		}).Execute()
		return err
	})
}

// notionMigrationChangedSince reports whether Notion changed something after
// the run before started; only a run again asks.
func notionMigrationChangedSince(payload notionImportJobPayload, edited string) bool {
	if payload.MigrationRerunSince <= 0 || strings.TrimSpace(edited) == "" {
		return false
	}
	at, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(edited))
	return err == nil && notionMigrationEditedSince(at, payload.MigrationRerunSince)
}

// notionMigrationEditedSince says whether a source last changed at edited
// may have changed after a run that began at since, in milliseconds. Notion
// gives its times to the minute — a change at 19:40:45 reads 19:40:00 — so a
// time in the minute the run began counts as after it; else a run again
// would pass by a change made in that minute after the run began, and every
// run after it too, each beginning later (2026-11-17: a template changed at
// 19:40:45, after a run began at 19:40:06, stayed as it was run after run).
// What changed in that minute before the run began is read again once more.
// A bundle's times are exact (notion_bundle_exact_times.go), and all of it is
// made just before its run begins: counted by the minute, a bundle whose run
// began in the minute it was put in read as changed since, every time.
func notionMigrationEditedSince(edited time.Time, since int64) bool {
	at, minute := edited.UnixMilli(), time.Minute.Milliseconds()
	if since > 0 && at%minute == 0 {
		since -= since % minute
	}
	return since > 0 && at >= since
}

// notionMigrationRowEdited reads the time Notion last changed a staged row.
func notionMigrationRowEdited(source storedNotionSource) string {
	values := map[string]notionDatabaseRowValuePlan{}
	if json.Unmarshal([]byte(source.Text), &values) != nil {
		return ""
	}
	edited, _ := values[notionImportRowEditedKey].Value.(string)
	return edited
}

// syncNotionMigrationPageTitle gives a page made before Notion's new title,
// unless the plan names its own or the person changed it in Leafen; true when
// it took it. The title comes as the first run brings it
// (notionImportedPageTitleSpans): its formatting and its mentions, those of
// what this run brings naming their Notion objects until it is published
// (resolveNotionImportTitleSpans), so a page made since from its "@" hangs on
// it (notionImportFieldAnchor) and a mention of one the run brings is that
// page's, not its words.
func syncNotionMigrationPageTitle(
	app core.App, job storedJob, payload notionImportJobPayload, pageID string, source storedNotionSource, title string,
) (bool, error) {
	if payload.MigrationRerunSince <= 0 {
		return false, nil
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return false, refusedUnlessStorage(nil, err)
	}
	spans := []graphTextSpan{}
	if !strings.HasPrefix(source.SourceID, notionDatabaseRootPageSourceID("")) {
		if kept := decodeStoredTextSpans(notionImportedPageTitleSpans(source.Text, title)); len(kept) > 0 {
			spans = kept
		}
	}
	if err := pointNotionMigrationMentionsAtMade(app, job.ID, spans); err != nil {
		return false, err
	}
	// A data source's mention named spells it anew, as the first run's
	// publication did (resolveNotionImportTitleSpans).
	if len(spans) > 0 {
		title = spelledName(spans)
	}
	follows, err := notionMigrationNameFollows(app, payload, job.ID, source.SourceID, "page", page.GetString("title"), title)
	if err != nil || !follows {
		return false, err
	}
	if err := renameNotionMigrationPage(app, job, pageID, page.GetString("title"), title, &spans); err != nil {
		return true, err
	}
	return true, takeNotionMigrationSource(app, payload, job.ID, source.SourceID, "page")
}

// pointNotionMigrationMentionsAtMade points the page and database mentions of
// a title an earlier run brought what it made at it before the title is
// written, so the pages hanging on the title stay with it
// (settleTitleAnchoredPages) — written naming their Notion pages, the title
// would mention none of them and leave them hanging there unmentioned. Those
// this run makes are pointed at once it is published.
func pointNotionMigrationMentionsAtMade(app core.App, jobID string, spans []graphTextSpan) error {
	resolver := &notionImportReferenceResolver{app: app, jobID: jobID, resolved: map[string]string{}}
	for index := range spans {
		span := &spans[index]
		attribute, value := "pageId", span.PageID
		if span.Mention == "database" {
			attribute, value = "databaseId", span.DatabaseID
		}
		if span.BlockID != "" || !notionImportPendingReference(attribute, value) {
			continue
		}
		nativeID, err := resolver.resolve(attribute, value)
		if err != nil || nativeID == "" {
			if err != nil {
				return err
			}
			continue
		}
		if attribute == "pageId" {
			span.PageID = nativeID
		} else {
			span.DatabaseID = nativeID
		}
		if words, named, err := notionImportSourceMentionWords(app, attribute, nativeID); err != nil {
			return err
		} else if named {
			span.Text = words
		}
	}
	return nil
}

// renameNotionMigrationPage gives a page a new title, as long as it still has
// the one it was known by and isn't in the trash: with the spans given, or
// keeping those of the words it keeps when none are.
func renameNotionMigrationPage(app core.App, job storedJob, pageID, current, title string, spans *[]graphTextSpan) error {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if storageFailure(err) {
		return err
	}
	if err != nil || page.GetBool("in_trash") || strings.TrimSpace(page.GetString("title")) != strings.TrimSpace(current) {
		return nil
	}
	input := normalizePageMetadataInput(pageMetadataInput{
		Title: title, TitleSpans: spans, TitleEdited: true, ParentID: page.GetString("parent_id"), InTrash: false,
		MutationID: fmt.Sprintf("notion-migration-title-%s-%s", job.ID, pageID), BaseCursor: page.GetInt("cursor"),
	})
	if !validPageMetadataMutationInput(pageID, input) {
		return nil
	}
	// A page hanging on the title it no longer mentions stays there
	// unmentioned, as Notion's is when an integration took the mention out;
	// it is found again as such (notion_import_unmentioned_pages.go).
	defer keepingFieldAnchors(app)()
	_, status, err := applyPageMetadataTransaction(app, job.Owner, pageID, input, pageMetadataRequestHash(pageID, input))
	if err != nil {
		return err
	}
	if status != pageMetadataApplied {
		return fmt.Errorf("%w: page title %v", errNotionMigrationRestructure, status)
	}
	return nil
}

// rewriteNotionMigrationBlock gives a block made before the content and
// text the source changed since (notion_migration_source_change.go); true
// when the source had changed it.
func rewriteNotionMigrationBlock(
	app core.App, job storedJob, payload notionImportJobPayload, source storedNotionSource, blockID string,
	documents map[string]*notionYgoDocument, structuralDocuments map[string]*structuralMutationBatch,
) (bool, error) {
	plan, err := decodeNotionParagraphSourceText(source.Text)
	if err != nil {
		return false, err
	}
	if changed, err := notionMigrationBlockChanged(app, payload, source.SourceID, plan); err != nil || !changed {
		return false, err
	}
	stored, found, err := loadStoredNotionBlock(app, blockID)
	if err != nil || !found {
		return false, err
	}
	// A block turned into another kind since takes that kind with its content.
	blockType := notionStagedBlockType(source, &plan)
	if _, supported := graphBlockTypes[blockType]; !supported || stored.Type == graphBlockTypeTemplate {
		blockType = stored.Type
	}
	document, err := loadNotionYgoDocument(app, stored.PageID, documents)
	if err != nil {
		return false, err
	}
	if told, err := addedNotionBundleBlock(app, job, payload, source.SourceID, stored, document); err != nil {
		return false, err
	} else if told != nil && told.Theirs {
		return tellNotionMigrationBlockMore(app, job, payload, source, stored, told, plan.Content, structuralDocuments)
	}
	held, err := payload.heldBlock(app, job, source, stored, document.doc)
	if err != nil {
		return false, err
	}
	keepNotionImportBlockIcon(stored.Content, plan.Content)
	content := json.RawMessage(`{}`)
	if len(plan.Content) > 0 {
		if content, err = json.Marshal(plan.Content); err != nil {
			return false, err
		}
	}
	if stored.Type != graphBlockTypeTemplate {
		if err := writeNotionMigrationBlock(app, job, payload, stored, blockType, content, structuralDocuments); err != nil {
			return false, err
		}
	}
	if err := keepNotionMigrationBlockRewritten(app, payload.MigrationID, source, blockID, stored.PageID); err != nil {
		return false, err
	}
	if stored.Type == graphBlockTypeTemplate {
		content = json.RawMessage(stored.Content)
	}
	if _, text := graphTextBlockTypes[blockType]; !text && blockType != graphBlockTypeTemplate {
		return true, held.wrote(blockType, content, document.doc)
	}
	// Its new text is searched for once the turn's save keeps it
	// (saveNotionYgoDocuments).
	if length := document.doc.GetText(ygoBlockTextRootPrefix + blockID).Len(); length > 0 {
		document.doc.Transact(func(txn *crdt.Transaction) {
			txn.GetText(ygoBlockTextRootPrefix+blockID).Delete(txn, 0, length)
		})
	}
	if err := applyNotionSourceText(app, stored.PageID, blockID, source.Text, documents); err != nil {
		return false, err
	}
	return true, held.wrote(blockType, content, document.doc)
}

// updateNotionMigrationRow gives a row made before the values the source
// changed since — the cells the change names, or all when it names none —
// cell by cell, as editing the row does; a cell the source emptied is
// emptied (notion_migration_rerun_emptied.go).
func updateNotionMigrationRow(
	app core.App, job storedJob, payload notionImportJobPayload, source storedNotionSource, rowID string,
	change notionMigrationRowChange, mappings *notionApplyMappings, structuralDocuments map[string]*structuralMutationBatch, place *notionRowPlace,
) error {
	dataSourceID, found := mappings.nativeID(source.ParentSourceID, "data_source")
	if !found {
		return nil
	}
	// A split's row is where the first run put it, with its columns there
	// (notion_migration_split.go).
	var placed string
	if err := app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_rows}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": rowID}).Row(&placed); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	split := placed != "" && placed != dataSourceID
	if split {
		dataSourceID = placed
	}
	pageID, err := notionMigrationDataSourcePage(app, dataSourceID)
	if err != nil {
		return err
	}
	row, err := databaseRowPageMoveRow(app, pageID, rowID)
	if err != nil || row == nil {
		return err
	}
	values := map[string]notionDatabaseRowValuePlan{}
	if err := json.Unmarshal([]byte(source.Text), &values); err != nil {
		return err
	}
	properties, err := loadDatabasePropertyRecords(app, pageID)
	if err != nil {
		return err
	}
	held, err := payload.heldCells(app, job, change, rowID)
	if err != nil {
		return err
	}
	language := accountLanguageEn
	if held != nil {
		if language, err = serverTextLanguage(app, job.Owner, nil); err != nil {
			return err
		}
	}
	// What the run that last took the row gave one of its cells.
	heldBefore := func(propertySource string, property databasePropertyAuthority) (graphRowValue, error) {
		before, given := change.Before[propertySource]
		if held == nil || !given {
			return graphRowValue{}, nil
		}
		if before.Type != property.Type {
			before, _ = notionOptionValueAs(before, property.Type)
		}
		config, err := json.Marshal(property.Config)
		if err != nil {
			return graphRowValue{}, err
		}
		if place != nil && place.Value != nil {
			if before, err = place.Value(propertySource, before); err != nil {
				return graphRowValue{}, err
			}
		}
		if before, err = notionMergedOptionValue(app, place.run(), job.ID, propertySource, string(config), before); err != nil {
			return graphRowValue{}, err
		}
		encoded, err := json.Marshal(before.Value)
		return graphRowValue{Type: property.Type, Value: encoded, Spans: before.Spans}, err
	}
	for propertySource, value := range notionMigrationRowTaken(values, change.Emptied) {
		// Relations link once every database is in place; a number Notion
		// gave a row stays the one it had.
		if notionImportRowSpecialKey(propertySource) || value.Type == graphValueTypeRelation || value.Type == graphValueTypeUniqueID ||
			(change.Cells != nil && !change.Cells[propertySource]) {
			continue
		}
		propertyID, found := mappings.nativeID(propertySource, "property")
		if split {
			if propertyID, err = notionImportMappedID(app, job.ID, notionSplitColumnSource(propertySource, dataSourceID), "property"); err != nil {
				return err
			}
			found = propertyID != ""
		}
		// A property since changed, by the plan or a person, keeps its cells;
		// an option goes into another option type it stands for.
		property, known := properties[propertyID]
		if !found || !known {
			continue
		}
		if property.Type != value.Type {
			converted, fits := notionOptionValueAs(value, property.Type)
			if !fits {
				continue
			}
			value = converted
		}
		if _, emptied := change.Emptied[propertySource]; emptied {
			if err := emptyNotionMigrationCell(app, job.ID, propertySource, propertyID, property.Type, row.Values); err != nil {
				return err
			}
			if emptied, clears := row.Values[propertyID]; clears {
				before, err := heldBefore(propertySource, property)
				if err != nil {
					return err
				}
				held.wrote(language, property, propertyID, before, graphRowValue{Type: emptied.Type})
			}
			continue
		}
		config, err := json.Marshal(property.Config)
		if err != nil {
			return err
		}
		if place != nil && place.Value != nil {
			if value, err = place.Value(propertySource, value); err != nil {
				return err
			}
		}
		if value, err = notionMergedOptionValue(app, place.run(), job.ID, propertySource, string(config), value); err != nil {
			return err
		}
		resolved, _, err := notionImportResolvedRowValue(app, job, value)
		if err != nil || resolved == nil {
			if err != nil {
				return err
			}
			continue
		}
		encoded, err := json.Marshal(resolved)
		if err != nil {
			return err
		}
		row.Values[propertyID] = graphRowValue{Type: value.Type, Value: encoded, Spans: value.Spans}
		before, err := heldBefore(propertySource, property)
		if err != nil {
			return err
		}
		held.wrote(language, property, propertyID, before, row.Values[propertyID])
	}
	if len(row.Values) == 0 {
		return nil
	}
	batch, err := loadStructuralMutationBatch(app, pageID, structuralDocuments)
	if err != nil {
		return err
	}
	operations := []graphOperation{{Kind: graphOperationKindUpsertRow, Row: row}}
	if err := applyNotionGraphOperations(app, batch, payload.AuthorityOwnerID, job.WorkspaceID, pageID, job.Owner, operations); err != nil {
		return err
	}
	return remindNotionImportRows(app, job, pageID, operations, true)
}
