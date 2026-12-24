package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A linked database Notion shows as a page of its own — one a person turned
// into a page with its block menu ("페이지로 전환"), or one made so through
// the API (is_inline false) — stands in its page as a page block with its
// own name and icon, and opened heads with that name, then "↗ 〈source〉" and
// its view tabs; one without a name of its own is called "〈source〉 보기" in
// its page block, path and window, with no large title (seen 2026-12-01 in
// Chrome, two tabs at different times; as Leafen names a linked database
// turned into a page without a name of its own, database_turn_linked_name.go).
// Notion's API gives its block as the page's child_database, its database
// refused in the older version and read in the data source version with
// is_inline false, its name ("Untitled" for none) and its icon. The import
// brings it over as it brings a full-page database in a page
// (discoverNotionDatabaseChunk): a sub-page of kind database takes its
// block's place, named and with its icon and cover as Notion's, and the
// linked database's block goes in it, first, its name being its page's, as
// a linked database turned into a page in Leafen keeps it. Before
// 2026-12-02 the import made it a "↗ 〈source〉" block in its page, its own
// page and name gone. A run again brings one an earlier run made so into its
// page, as the source moved it (notion_migration_block_page_move.go), its
// block giving up the name it had there.

// notionImportRefusedFullPage is a database Notion refused in the older
// version that the data source version read as shown on a page of its own.
func notionImportRefusedFullPage(err error) (notionProviderObject, bool) {
	var refused *notionProviderLinkedRefusal
	if !errors.As(err, &refused) || refused.database.IsInline == nil || *refused.database.IsInline {
		return notionProviderObject{}, false
	}
	return refused.database, true
}

// presentedDatabase reads a database for its icon and cover: as the import
// reads it, or a linked one on a page of its own as the data source version
// read it.
func (client notionProviderClient) presentedDatabase(ctx context.Context, databaseID string) (notionProviderObject, error) {
	database, _, _, err := client.databaseForImport(ctx, databaseID)
	if linked, onPage := notionImportRefusedFullPage(err); onPage {
		return linked, nil
	}
	return database, err
}

// notionImportLinkedUnnamed says a linked database's name from Notion's API
// is none: "Untitled", as the API reads one never named (and one named so by
// hand), or nothing.
func notionImportLinkedUnnamed(title string) bool {
	title = strings.TrimSpace(title)
	return title == "" || title == notionUnnamedLinkedDatabaseTitle
}

// stageNotionImportLinkedFullPage stages a linked database shown on a page of
// its own, with its views: its page in its block's place, and its block in
// the page, first, with the page's hosted icon and cover. False, with
// nothing staged, when its block is staged nowhere else to take over.
func (r *durableJobRunner) stageNotionImportLinkedFullPage(
	job storedJob, payload notionImportJobPayload, database notionProviderObject, databaseID string, views []stagedNotionSource,
) (bool, error) {
	pageSourceID := notionDatabaseRootPageSourceID(databaseID)
	staged := storedNotionSource{}
	err := r.app.DB().NewQuery(`
		SELECT [[sequence]], [[source_id]], [[kind]], [[parent_source_id]], [[parent_kind]], [[position]], [[title]], [[text]]
		FROM {{leafen_notion_import_sources}} WHERE [[job_id]] = {:jobId} AND [[source_id]] = {:sourceId}
	`).Bind(dbx.Params{"jobId": job.ID, "sourceId": databaseID}).One(&staged)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (staged.Kind != "database" || staged.ParentSourceID == pageSourceID) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	block, err := encodeNotionParagraphSourcePlan(notionParagraphSourcePlan{
		Spans: []notionParagraphSpan{}, BlockType: graphBlockTypeParagraph, LinkedDatabase: true,
	})
	if err != nil {
		return false, err
	}
	files, fileIDs, err := notionImportPresentationFileSources(r.app, database, databaseID, true, true)
	if err != nil {
		return false, err
	}
	title := notionObjectTitle(database)
	if notionImportLinkedUnnamed(title) {
		title = notionImportLinkedPageName(r.app, job.Owner, payload, views)
	}
	payload.PendingFileIDs = append(payload.PendingFileIDs, fileIDs...)
	finishNotionImportDatabase(&payload)
	staging := append([]stagedNotionSource{{
		SourceID: databaseID, Kind: "block", ParentSourceID: pageSourceID, ParentKind: "page", Position: 0,
		Title: staged.Title, Text: block,
	}}, files...)
	return true, r.commitNotionDiscoveryTakingOver(job, payload, append(staging, views...), nil, &notionImportSourceTakeover{
		sourceID: databaseID, source: stagedNotionSource{
			SourceID: pageSourceID, Kind: "page", ParentSourceID: staged.ParentSourceID, ParentKind: staged.ParentKind,
			Position: staged.Position, Title: title, Text: notionImportPageSourceText(database),
		},
	})
}

// notionImportLinkedRoot stages a linked database on a page of its own that
// is itself a root — a bundle's Sprint board beside its task database — as
// one a page holds is, but in no page; it waits its turn among the databases,
// which makes its page of it (stageNotionImportLinkedFullPage).
func notionImportLinkedRoot(payload notionImportJobPayload, database notionProviderObject) stagedNotionSource {
	return stagedNotionSource{
		SourceID: database.ID, Kind: "database", Position: payload.RootIndex, Title: notionObjectTitle(database),
		Text: notionImportDatabaseSourceText(database, false),
	}
}

func notionImportLinkedRootWaits(payload notionImportJobPayload, rootID string) notionImportJobPayload {
	payload.RootIndex++
	payload.PendingDatabaseIDs = append(payload.PendingDatabaseIDs, rootID)
	return payload
}

// notionImportLinkedPageName is what the page of a linked database without a
// name of its own is called: its first view's source's name with "보기"
// after it, "새 데이터베이스 보기" for a source without one, in the language
// the person moving it reads, as the import names a source a database shows
// from another (untitledDatabaseSourcesNameIn).
func notionImportLinkedPageName(app core.App, personID string, payload notionImportJobPayload, views []stagedNotionSource) string {
	source := ""
	for _, view := range views {
		plan := notionImportViewPlan{}
		if view.Kind == "view" && json.Unmarshal([]byte(view.Text), &plan) == nil && plan.DataSourceKey != "" {
			source = strings.TrimSpace(payload.LinkedSourceNames[plan.DataSourceKey])
			break
		}
	}
	language, err := serverTextLanguage(app, personID, nil)
	// dropped read: words' language only; unread, they are in English
	if err != nil {
		language = accountLanguageEn
	}
	words, found := notionSourceListWords[language]
	if !found {
		words = notionSourceListWords[accountLanguageEn]
	}
	return fmt.Sprintf(words.view, cmpOr(source, words.database))
}

// linkedOwnPage is the page of its own a linked database's block stands at
// the top of, made by the import, and the name the run gave that page while
// it still has it; none for a block standing in another page.
func (linker *notionImportLinker) linkedOwnPage(linkedBlock string, block storedNotionBlock) (string, string, error) {
	pageID, err := linker.lookup(notionDatabaseRootPageSourceID(linkedBlock), "page")
	if err != nil || pageID == "" || block.PageID != pageID || block.ParentID != "" {
		return "", "", err
	}
	given, err := linker.linkedPageGiven(linkedBlock, pageID)
	return pageID, given, err
}

// linkedPageGiven is the title of a linked database's own page while it is
// the name this run gave it, "" once it is another — one a person wrote.
func (linker *notionImportLinker) linkedPageGiven(linkedBlock, pageID string) (string, error) {
	page, err := linker.app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return "", err
	}
	titles := []string{}
	if err := linker.app.DB().NewQuery(`
		SELECT [[title]] FROM {{leafen_notion_import_sources}} WHERE [[job_id]]={:jobId} AND [[source_id]]={:sourceId} AND [[kind]]='page'
	`).Bind(dbx.Params{"jobId": linker.job.ID, "sourceId": notionDatabaseRootPageSourceID(linkedBlock)}).Column(&titles); err != nil {
		return "", err
	}
	if len(titles) != 1 || titles[0] != page.GetString("title") {
		return "", nil
	}
	return titles[0], nil
}

// ownPageContent names a linked database standing at the top of its own page
// as Leafen's does there: with no name or icon of its own, its page holding
// them, and, for one without a name of its own, the name its page was given
// marked as given, so its page shows no large title while it keeps it
// (database_turn_linked_name.go). It says whether that changed content.
func (place *linkedViewPlace) ownPageContent(content map[string]any, given string) bool {
	changed := false
	for _, key := range []string{"linkedTitle", "linkedTitleSpans", "linkedIcon", "linkedIconType"} {
		if _, held := content[key]; held {
			delete(content, key)
			changed = true
		}
	}
	if notionImportLinkedUnnamed(place.title) && strings.TrimSpace(given) != "" && content["generatedPageTitle"] != given {
		content["generatedPageTitle"] = given
		changed = true
	}
	return changed
}

// beforeTurnContent names a linked database a run made in a page, which the
// source turned into a page of its own since, as Notion names it now: by its
// own name, or none for one without, for the turn into that page to give the
// page (notion_migration_database_page_turn.go), as the page-kind change
// does — one without a name of its own marks its page's name as given
// (database_turn_linked_name.go). It says whether that changed content.
func (place *linkedViewPlace) beforeTurnContent(content map[string]any, given string) bool {
	named := !notionImportLinkedUnnamed(place.title) && strings.TrimSpace(given) != ""
	if named && content["linkedTitle"] == given {
		return false
	}
	_, held := content["linkedTitle"]
	delete(content, "linkedTitle")
	delete(content, "linkedTitleSpans")
	if named {
		content["linkedTitle"] = given
	}
	return named || held
}

// fitLinkedOwnPage names the block an earlier run made for a linked
// database, once this run made it the page of its own Notion shows now: at
// the top of that page as Leafen's is there (ownPageContent), and still in
// another page as Notion names it, for the run's turn to bring it into its
// page (beforeTurnContent).
func (linker *notionImportLinker) fitLinkedOwnPage(plan notionImportViewPlan) error {
	if plan.LinkedBlock == "" {
		return nil
	}
	pageID, err := linker.lookup(notionDatabaseRootPageSourceID(plan.LinkedBlock), "page")
	if err != nil || pageID == "" {
		return err
	}
	place, err := linker.linkedViewPlace(plan)
	if err != nil || place == nil || place.gone || place.block.Type != graphBlockTypeInlineDatabase {
		return err
	}
	given, err := linker.linkedPageGiven(plan.LinkedBlock, pageID)
	if err != nil {
		return err
	}
	if place.ownPage == "" {
		// Only one standing where a run left it is turned; one somebody
		// moved in Leafen since keeps its name too.
		if stays, err := notionMigrationBlockStays(linker.app, linker.payload.MigrationID, plan.LinkedBlock, place.block.PageID); err != nil || !stays {
			return err
		}
	}
	content := map[string]any{}
	if err := json.Unmarshal([]byte(place.block.Content), &content); err != nil {
		return err
	}
	if place.ownPage == "" && !place.beforeTurnContent(content, given) || place.ownPage != "" && !place.ownPageContent(content, given) {
		return nil
	}
	block := &graphBlock{
		ID: place.block.ID, Position: place.block.Position, Type: graphBlockTypeInlineDatabase, Content: notionImportJSON(content),
	}
	if place.block.ParentID != "" {
		parentID := place.block.ParentID
		block.ParentID = &parentID
	}
	batch, err := loadStructuralMutationBatch(linker.app, place.block.PageID, linker.documents)
	if err != nil {
		return err
	}
	return applyNotionGraphOperationsWith(
		linker.app, batch, linker.payload.AuthorityOwnerID, linker.job.WorkspaceID, place.block.PageID, linker.job.Owner,
		[]graphOperation{{Kind: graphOperationKindUpsertBlock, Block: block}}, notionGraphApplyReferences{},
	)
}

// leaveLinkedOwnPage makes the page a linked database's block stood alone in,
// made by this run, an ordinary page once the block went because its source
// didn't come (dropLinkedBlock): it keeps its name and place in its page,
// where the report names what didn't come, as a database's page holding no
// database would not show.
func (linker *notionImportLinker) leaveLinkedOwnPage(place *linkedViewPlace) error {
	if place.ownPage == "" {
		return nil
	}
	page, err := linker.app.FindRecordById(pagesCollection, place.ownPage)
	if err != nil || !page.GetBool("notion_import_staging") || page.GetString("kind") != pageKindDatabase {
		return err
	}
	page.Set("kind", pageKindPage)
	return linker.app.Save(page)
}
