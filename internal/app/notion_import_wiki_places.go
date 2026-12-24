package app

import (
	"encoding/json"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Where an imported wiki's pages sit in it. A wiki's pages are its database's
// rows; each names the page it sits under as its parent — the wiki, another
// of its pages, or a block in either's body —, which an ordinary database's
// row never does. In Leafen a page of a wiki sits under the page its row
// names (wiki_subpage_pair.go), and the sidebar lists the pages under one in
// the order of their links in its body (notion_import_listed_places.go).
// Before, every page of an imported wiki sat at its top, in no order.

// notionImportRowUnderKey carries among a wiki's row's staged values what it
// sits under; no property source ID has its form.
const notionImportRowUnderKey = "leafen:row-under"

// stageNotionImportRowUnder stages the page or block a wiki's page sits
// under, for one not at the wiki's top.
func stageNotionImportRowUnder(values map[string]notionDatabaseRowValuePlan, row notionProviderObject) {
	if id := row.Parent.PageID + row.Parent.BlockID; id != "" {
		values[notionImportRowUnderKey] = notionDatabaseRowValuePlan{Type: "under", Value: id}
	}
}

// notionImportWikiPage is a page of a wiki the job made that has no place in
// the wiki yet, and the page it sits under, "" for one the import didn't make.
type notionImportWikiPage struct {
	RowID      string `db:"row_id"`
	SourceID   string `db:"data_source_id"`
	WikiPageID string `db:"wiki_page_id"`
	HolderID   string `db:"holder_id"`
}

// placeNotionImportWikiPages puts the pages of the wikis the job made under
// the pages they sit under, each in the sidebar where its link stands in the
// body of the page above it. A page that has a place — a run before put it
// there, or a person moved it — keeps it.
func placeNotionImportWikiPages(app core.App, job storedJob, payload notionImportJobPayload) error {
	// Most imports hold no wiki, and none of their rows is read for it.
	var wikis bool
	if err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_notion_import_sources}}
			WHERE [[job_id]] = {:jobId} AND [[kind]] = 'database' AND ` + notionImportWikiMarkedSQL("[[text]]") + `)
	`).Bind(dbx.Params{"jobId": job.ID}).Row(&wikis); err != nil || !wikis {
		return err
	}
	pages := []notionImportWikiPage{}
	if err := app.DB().NewQuery(`
		SELECT [[row]].[[id]] AS [[row_id]], [[row]].[[data_source_id]], [[wiki]].[[page_id]] AS [[wiki_page_id]],
			COALESCE((SELECT [[above]].[[native_id]] FROM {{leafen_notion_import_mappings}} AS [[above]]
				WHERE [[above]].[[job_id]] = {:jobId} AND [[above]].[[kind]] = 'row' AND [[above]].[[source_id]] = [[source]].[[under]]),
				(SELECT [[holding]].[[page_id]] FROM {{leafen_notion_import_mappings}} AS [[above]]
				JOIN {{leafen_blocks}} AS [[holding]] ON [[holding]].[[id]] = [[above]].[[native_id]]
				WHERE [[above]].[[job_id]] = {:jobId} AND [[above]].[[kind]] = 'block' AND [[above]].[[source_id]] = [[source]].[[under]]),
				'') AS [[holder_id]]
		FROM (
			SELECT [[source_id]], [[sequence]],
				CASE WHEN json_valid([[text]]) THEN json_extract([[text]], {:under}) END AS [[under]]
			FROM {{leafen_notion_import_sources}} WHERE [[job_id]] = {:jobId} AND [[kind]] = 'row'
		) AS [[source]]
		JOIN {{leafen_notion_import_mappings}} AS [[mapping]] ON [[mapping]].[[job_id]] = {:jobId}
			AND [[mapping]].[[source_id]] = [[source]].[[source_id]] AND [[mapping]].[[kind]] = 'row'
		JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[mapping]].[[native_id]]
		JOIN {{leafen_data_sources}} AS [[wiki]] ON [[wiki]].[[id]] = [[row]].[[data_source_id]] AND [[wiki]].[[wiki]] = 1
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[row]].[[id]] AND [[page]].[[position]] = 0
		ORDER BY [[source]].[[sequence]]
	`).Bind(dbx.Params{
		"jobId": job.ID, "under": `$."` + notionImportRowUnderKey + `".value`,
	}).All(&pages); err != nil || len(pages) == 0 {
		return err
	}
	if err := nestNotionImportWikiPages(app, job, payload, pages); err != nil {
		return err
	}
	under := map[string][]string{}
	for _, page := range pages {
		holder := page.HolderID
		if holder == "" {
			holder = page.WikiPageID
		}
		under[holder] = append(under[holder], page.RowID)
	}
	places := map[string]float64{}
	for holder, pageIDs := range under {
		if err := orderNotionImportWikiPages(app, holder, pageIDs, places); err != nil {
			return err
		}
	}
	encoded, err := json.Marshal(places)
	if err != nil {
		return err
	}
	cursor, err := nextWorkspaceUserStateCursor(app, payload.AuthorityOwnerID)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_pages}} SET [[cursor]] = {:cursor}, [[position]] = (
			SELECT [[place]].[[value]] FROM json_each({:places}) AS [[place]] WHERE [[place]].[[key]] = {{leafen_pages}}.[[id]])
		WHERE [[id]] IN (SELECT [[key]] FROM json_each({:places}))
	`).Bind(dbx.Params{"cursor": cursor, "places": string(encoded)}).Execute()
	return err
}

// nestNotionImportWikiPages puts each page that sits under another page of
// its wiki there, by its row.
func nestNotionImportWikiPages(app core.App, job storedJob, payload notionImportJobPayload, pages []notionImportWikiPage) error {
	writes, wikiOf := map[string]*databaseRowWrites{}, map[string]string{}
	for _, page := range pages {
		if page.HolderID == "" || page.HolderID == page.WikiPageID || page.HolderID == page.RowID {
			continue
		}
		wiki := writes[page.WikiPageID]
		if wiki == nil {
			wiki = newDatabaseRowWrites(app, payload.AuthorityOwnerID, nil)
			writes[page.WikiPageID] = wiki
		}
		if _, read := wikiOf[page.HolderID]; !read {
			above := []string{}
			if err := app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_rows}} WHERE [[id]] = {:id}`).
				Bind(dbx.Params{"id": page.HolderID}).Column(&above); err != nil {
				return err
			}
			wikiOf[page.HolderID] = ""
			if len(above) > 0 {
				wikiOf[page.HolderID] = above[0]
			}
		}
		if wikiOf[page.HolderID] != page.SourceID {
			continue
		}
		row, found, err := wiki.row(page.SourceID, page.RowID)
		if err != nil {
			return err
		}
		if found {
			holder := page.HolderID
			row.SubitemParentID = &holder
		}
	}
	batches := map[string]*structuralMutationBatch{}
	for wikiPageID, wiki := range writes {
		if len(wiki.operations) == 0 {
			continue
		}
		batch, err := loadStructuralMutationBatch(app, wikiPageID, batches)
		if err != nil {
			return err
		}
		if err := applyNotionGraphOperations(
			app, batch, payload.AuthorityOwnerID, job.WorkspaceID, wikiPageID, job.Owner, wiki.operations,
		); err != nil {
			return err
		}
	}
	return saveStructuralMutationBatches(app, job.Owner, batches)
}

// orderNotionImportWikiPages gives the pages newly under a page of a wiki
// their places in the sidebar: where their links stand in its body, among
// the pages that have one, and those its body doesn't list after them all.
func orderNotionImportWikiPages(app core.App, holderID string, pageIDs []string, places map[string]float64) error {
	doc, _, err := loadYgoStructuralDoc(app, holderID)
	if err != nil {
		return err
	}
	listed, err := wikiPageLinkOrder(doc)
	if err != nil {
		return err
	}
	newly := make(map[string]bool, len(pageIDs))
	for _, id := range pageIDs {
		newly[id] = true
	}
	placed := []childPageSibling{}
	encoded, err := json.Marshal(append(append([]string{}, listed...), pageIDs...))
	if err != nil {
		return err
	}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[position]] FROM {{leafen_pages}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&placed); err != nil {
		return err
	}
	positions := make(map[string]float64, len(placed))
	for _, page := range placed {
		positions[page.ID] = page.Position
	}
	order, inBody := []string{}, map[string]bool{}
	for _, id := range append(listed, pageIDs...) {
		if _, live := positions[id]; live && !inBody[id] && (newly[id] || positions[id] != 0) {
			inBody[id] = true
			order = append(order, id)
		}
	}
	// Each run of new pages goes between the placed ones around it: 1, 2, 3 …
	// where none stands. No place is 0, which is a page's with none yet.
	previous := 0.0
	for index := 0; index < len(order); {
		if !newly[order[index]] {
			previous = positions[order[index]]
			index++
			continue
		}
		end := index
		for end < len(order) && newly[order[end]] {
			end++
		}
		step := 1.0
		if end < len(order) {
			if next := positions[order[end]]; next > previous {
				step = (next - previous) / float64(end-index+1)
			}
		}
		for ; index < end; index++ {
			if previous += step; previous == 0 {
				previous = step / 2
			}
			places[order[index]] = previous
		}
	}
	return nil
}

// wikiPageLinkOrder lists the pages of a wiki a body lists, by their links in
// reading order, those inside other blocks included.
func wikiPageLinkOrder(doc *crdt.Doc) ([]string, error) {
	metadata, err := structuralMetadata(doc)
	if err != nil {
		return nil, err
	}
	links := []string{}
	for id, entry := range metadata {
		if marked, _ := entry.Content[wikiPageLinkMark].(bool); marked && entry.Type == graphBlockTypeLinkToPage {
			links = append(links, id)
		}
	}
	if len(links) == 0 {
		return nil, nil
	}
	sort.Strings(links)
	pages, listed := []string{}, map[string]bool{}
	for _, id := range searchBlocksInReadingOrder(doc, links) {
		if page, _ := metadata[id].Content["childPageId"].(string); page != "" && !listed[page] {
			listed[page] = true
			pages = append(pages, page)
		}
	}
	return pages, nil
}
