package app

import (
	"context"
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A batch's documents mention one another by the IDs the batch keeps for
// their pages ([words](leafen-page:<page ID>)). A file that didn't come in —
// one the browser couldn't read, one the server refused, one left when the
// batch was cancelled — has no page (loadWorkspaceImportBatchPagesLeft), and
// a mention of it would read as a page that can't be found, its words gone.
// So as the batch ends, each such mention in the batch's pages becomes its
// words, the file's name where it had none: the words a person wrote stay,
// only the link goes. Where they stand is kept beside the batch's job
// (leafen_workspace_import_batch_unlinked) in the same change as the words,
// so an end stopped part way and taken again loses none, and the same files
// chosen again link them again before their pages are made, so a file that
// comes in then is mentioned where it was.

// endWorkspaceImportBatchReferences leaves, as a batch ends, nothing of it
// naming a file that didn't come in: no sub-page block in a body
// (dropWorkspaceImportBatchFailedSubPageBlocks), and no mention, which keeps
// its words. A stop asked for (ctx) ends it between pages; taken again, it
// goes on with what is left.
func (r *durableJobRunner) endWorkspaceImportBatchReferences(ctx context.Context, job storedJob) error {
	if err := r.dropWorkspaceImportBatchFailedSubPageBlocks(job); err != nil {
		return err
	}
	return r.unlinkWorkspaceImportBatchMissingMentions(ctx, job)
}

// workspaceImportUnlinkedMention is one mention turned into its words: the
// page holding it, the page ID it named, the words, and where they stand —
// in a block's text, from a position that keeps to them through edits
// around them (At); in a block's table cells or caption (Place "content"),
// or in a database cell (Place "cell", by Row and Property), as the
// Position-th piece of rich text there; or a page link block made a line of
// the page's name (Place "pagelink"). A sub-page block that left the body
// keeps its spot the same way (Place "subpage", by Container and After —
// workspace_import_batch_subpage_place.go), which its page made again takes
// rather than this relinking.
type workspaceImportUnlinkedMention struct {
	PageID   string `json:"pageId"`
	BlockID  string `json:"blockId,omitempty"`
	Target   string `json:"target"`
	At       string `json:"at,omitempty"`
	Words    string `json:"words"`
	Place    string `json:"place,omitempty"`
	Row      string `json:"row,omitempty"`
	Property string `json:"property,omitempty"`
	Position int    `json:"position,omitzero"`
	// Container and After are where a sub-page's block stood: the block
	// holding it ("" for the body) and the block before it ("" for first).
	Container string `json:"container,omitempty"`
	After     string `json:"after,omitempty"`
	// seq is its row's place among the batch's, read back.
	seq int
}

const (
	// workspaceImportRelinkPerTurn is how many kept mentions a turn links
	// again, so a large batch's never holds the database long.
	workspaceImportRelinkPerTurn = 2000
	// workspaceImportUnlinkWindow is how many blocks and cells of one page
	// one change turns into words, a large database's in several.
	workspaceImportUnlinkWindow = 500
)

// unlinkWorkspaceImportBatchMissingMentions turns the batch's mentions of its
// files that didn't come in into their words, page by page, each change
// keeping where its words stand as it writes them.
func (r *durableJobRunner) unlinkWorkspaceImportBatchMissingMentions(ctx context.Context, job storedJob) error {
	targets := []struct {
		PageID string `db:"page_id"`
		Name   string `db:"name"`
		Title  string `db:"title"`
	}{}
	if err := r.app.DB().NewQuery(`
		SELECT [[item]].[[page_id]], [[item]].[[name]], [[item]].[[title]] FROM {{leafen_workspace_import_batch_items}} AS [[item]]
		WHERE [[item]].[[job_id]] = {:jobId} AND [[item]].[[state]] IN ('failed', 'cancelled') AND [[item]].[[page_id]] <> ''
			AND NOT EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[id]] = [[item]].[[page_id]])
	`).Bind(dbx.Params{"jobId": job.ID}).All(&targets); err != nil || len(targets) == 0 {
		return err
	}
	// A mention without words takes its file's name; a page link, its page's.
	names, titles := make(map[string]string, len(targets)), make(map[string]string, len(targets))
	for _, target := range targets {
		name := path.Base(strings.TrimSpace(target.Name))
		if name == "" || name == "." || name == "/" {
			name = target.Title
		}
		names[target.PageID], titles[target.PageID] = name, strings.TrimSpace(target.Title)
		if titles[target.PageID] == "" {
			titles[target.PageID] = name
		}
	}
	// The batch's pages that may name one of them, each then read whole:
	// those the reference table says mention or link to one, those whose
	// text the table is still a moment behind (their text waits for it,
	// leafen_reminder_dirty_pages), and those whose blocks or title and text
	// cells hold one's ID, read without holding a write. Opening every page
	// of the batch, a file that didn't come in had each of its thousands of
	// pages read whole and written in turn.
	encodedNames, err := json.Marshal(slices.Collect(maps.Keys(names)))
	if err != nil {
		return err
	}
	pages := []string{}
	if err := r.app.DB().NewQuery(`
		SELECT [[item]].[[page_id]] FROM {{leafen_workspace_import_batch_items}} AS [[item]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[item]].[[page_id]]
		WHERE [[item]].[[job_id]] = {:jobId} AND [[item]].[[state]] = 'imported' AND [[item]].[[page_ready]] = 1
			AND [[item]].[[kind]] IN ('document', 'file', 'database')
			AND ([[item]].[[page_id]] IN (
					SELECT [[reference]].[[source_page_id]] FROM {{leafen_block_page_references}} AS [[reference]]
					WHERE [[reference]].[[workspace_id]] = [[page]].[[workspace]]
						AND [[reference]].[[target_page_id]] IN (SELECT [[value]] FROM json_each({:missing})))
				OR EXISTS (SELECT 1 FROM {{leafen_reminder_dirty_pages}} AS [[dirty]] WHERE [[dirty]].[[page_id]] = [[item]].[[page_id]])
				OR EXISTS (SELECT 1 FROM {{leafen_blocks}} AS [[block]], json_each({:missing}) AS [[missing]]
					WHERE [[block]].[[page_id]] = [[item]].[[page_id]] AND instr([[block]].[[content]], [[missing]].[[value]]) > 0)
				OR [[item]].[[kind]] = 'database' AND EXISTS (
					SELECT 1 FROM {{leafen_database_row_values}} AS [[cell]], json_each({:missing}) AS [[missing]]
					WHERE [[cell]].[[page_id]] = [[item]].[[page_id]] AND [[cell]].[[type]] IN ('title', 'rich_text')
						AND (instr([[cell]].[[spans]], [[missing]].[[value]]) > 0 OR instr([[cell]].[[value]], [[missing]].[[value]]) > 0)))
		ORDER BY [[item]].[[position]]
	`).Bind(dbx.Params{"jobId": job.ID, "missing": string(encodedNames)}).Column(&pages); err != nil {
		return err
	}
	// Each change writes the words and keeps where they stand together.
	change := func(unlink func(txApp core.App) ([]workspaceImportUnlinkedMention, error)) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return r.app.RunInTransaction(func(txApp core.App) error {
			kept, err := unlink(txApp)
			if err != nil {
				return err
			}
			return keepWorkspaceImportUnlinked(txApp, job.ID, kept)
		})
	}
	for _, pageID := range pages {
		if err := change(func(txApp core.App) ([]workspaceImportUnlinkedMention, error) {
			blocks := []string{}
			if err := txApp.DB().NewQuery(`SELECT [[id]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:pageId} ORDER BY [[id]]`).
				Bind(dbx.Params{"pageId": pageID}).Column(&blocks); err != nil {
				return nil, err
			}
			return unlinkWorkspaceImportPageMentions(txApp, pageID, blocks, names)
		}); err != nil {
			return err
		}
		for after, more := (workspaceImportStructureCursor{}), true; more; {
			if err := change(func(txApp core.App) ([]workspaceImportUnlinkedMention, error) {
				var kept []workspaceImportUnlinkedMention
				var err error
				kept, after, more, err = unlinkWorkspaceImportStructureMentions(txApp, pageID, names, after)
				return kept, err
			}); err != nil {
				return err
			}
		}
		if err := change(func(txApp core.App) ([]workspaceImportUnlinkedMention, error) {
			return unlinkWorkspaceImportPageLinks(txApp, pageID, titles)
		}); err != nil {
			return err
		}
	}
	return nil
}

// keepWorkspaceImportUnlinked keeps, after the batch's others, where a
// change left the words of its mentions.
func keepWorkspaceImportUnlinked(app core.App, jobID string, kept []workspaceImportUnlinkedMention) error {
	if len(kept) == 0 {
		return nil
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	var last int
	if err := app.DB().NewQuery(`
		SELECT COALESCE(MAX([[seq]]), 0) FROM {{leafen_workspace_import_batch_unlinked}} WHERE [[job_id]] = {:jobId}
	`).Bind(dbx.Params{"jobId": jobID}).Row(&last); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_import_batch_unlinked}} ([[job_id]], [[seq]], [[record_json]])
		SELECT {:jobId}, {:last} + CAST([[kept]].[[key]] AS INTEGER) + 1, [[kept]].[[value]]
		FROM json_each({:kept}) AS [[kept]]
	`).Bind(dbx.Params{"jobId": jobID, "last": last, "kept": string(encoded)}).Execute()
	return err
}

// relinkWorkspaceImportBatchMentions links again, a window of them a turn,
// the words a batch that ended left of its mentions, as its files come again
// (reopenWorkspaceImportBatch): words still as they were where they were
// become the mention again, and any a person changed stay words. Each page's
// are let go in the change that links them. It says whether it took any; a
// file that doesn't come in this time either leaves its words again as the
// batch ends.
func (r *durableJobRunner) relinkWorkspaceImportBatchMentions(ctx context.Context, job storedJob) (bool, error) {
	rows := []struct {
		Seq    int    `db:"seq"`
		Record string `db:"record_json"`
	}{}
	if err := r.app.DB().NewQuery(`
		SELECT [[seq]], [[record_json]] FROM {{leafen_workspace_import_batch_unlinked}}
		WHERE [[job_id]] = {:jobId} AND COALESCE(json_extract([[record_json]], '$.place'), '') <> {:subPage}
		ORDER BY [[seq]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"jobId": job.ID, "subPage": workspaceImportUnlinkedSubPage, "limit": workspaceImportRelinkPerTurn,
	}).All(&rows); err != nil || len(rows) == 0 {
		return false, err
	}
	byPage, order := map[string][]workspaceImportUnlinkedMention{}, []string{}
	for _, row := range rows {
		mention := workspaceImportUnlinkedMention{}
		// One that can't be read is let go with its page's, or alone.
		_ = json.Unmarshal([]byte(row.Record), &mention)
		mention.seq = row.Seq
		if _, seen := byPage[mention.PageID]; !seen {
			order = append(order, mention.PageID)
		}
		byPage[mention.PageID] = append(byPage[mention.PageID], mention)
	}
	for _, pageID := range order {
		if err := ctx.Err(); err != nil {
			return true, err
		}
		if err := r.app.RunInTransaction(func(txApp core.App) error {
			texts, structured, links, seqs := []workspaceImportUnlinkedMention{}, []workspaceImportUnlinkedMention{}, []workspaceImportUnlinkedMention{}, []int{}
			for _, mention := range byPage[pageID] {
				seqs = append(seqs, mention.seq)
				switch mention.Place {
				case "":
					texts = append(texts, mention)
				case "pagelink":
					links = append(links, mention)
				default:
					structured = append(structured, mention)
				}
			}
			if pageID != "" {
				if err := relinkWorkspaceImportPageMentions(txApp, pageID, texts); err != nil {
					return err
				}
				if err := relinkWorkspaceImportStructureMentions(txApp, pageID, structured); err != nil {
					return err
				}
				if err := relinkWorkspaceImportPageLinks(txApp, pageID, links); err != nil {
					return err
				}
			}
			encoded, err := json.Marshal(seqs)
			if err != nil {
				return err
			}
			_, err = txApp.DB().NewQuery(`
				DELETE FROM {{leafen_workspace_import_batch_unlinked}}
				WHERE [[job_id]] = {:jobId} AND [[seq]] IN (SELECT [[value]] FROM json_each({:seqs}))
			`).Bind(dbx.Params{"jobId": job.ID, "seqs": string(encoded)}).Execute()
			return err
		}); err != nil {
			return true, err
		}
	}
	return true, nil
}
