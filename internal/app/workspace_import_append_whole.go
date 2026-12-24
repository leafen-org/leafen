package app

import (
	"context"
	"strconv"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Markdown added to a page's end goes in at once, as a page's content is
// replaced at once (workspace_import_replace_swap.go): all of it is one write
// (writeRoomWhole), so a copy, an export, a read or a version of the page has
// the text added whole or none of it, and one stopped before leaves nothing
// on the page. Added a turn at a time, a copy made meanwhile ended wherever
// the text had got to, and nothing said so.
//
// One write holds the one write connection, and with it everyone's saving,
// as long as its text takes. Text longer than workspaceMarkdownAddWholeItems
// goes in part by part instead, each part a write of its own with how far
// the text has got kept in it: the server ending between two leaves neither
// a part lost nor one put in twice. Others save between the parts, and what
// takes the page whole waits for the last (page_text_coming_in.go). An
// import refused or cancelled with parts in takes them out again, as its
// cleanup does with whatever it put in. The parts' versions carry the first
// one's time, so the page's history lists them as the one change they are.
//
// Text that fills an empty page an import was asked to go under is that
// import's own page, and goes in a turn at a time, as a page an import
// makes does; so does what an earlier release began to add.

const (
	// workspaceMarkdownAddWholeItems is how many blocks of text at most go
	// in as one write, and workspaceMarkdownAddWholeBytes how much of their
	// staged text.
	workspaceMarkdownAddWholeItems = 2000
	workspaceMarkdownAddWholeBytes = 2 << 20
	// workspaceMarkdownAddPartItems and workspaceMarkdownAddPartBytes are how
	// much of longer text one part takes at most: about as much as a small
	// server writes in a second. Smaller parts keep others waiting no less, as
	// a save waits its own time too, and leave twice the versions behind.
	workspaceMarkdownAddPartItems = 700
	workspaceMarkdownAddPartBytes = 1 << 20
)

// addsText says the import adds Markdown to a page's end, in one write or in
// parts, and has some to add yet.
func (payload workspaceImportJobPayload) addsText() bool {
	return payload.AppendToExistingPage && !payload.FillsPlace && payload.MergeDataSourceID == "" &&
		payload.Format == workspaceImportFormatMarkdown &&
		(payload.Phase == workspaceImportPhaseStaged || payload.Phase == workspaceImportPhaseApply && payload.AddsInParts)
}

func (r *durableJobRunner) addWorkspaceMarkdown(
	ctx context.Context, job storedJob, payload workspaceImportJobPayload,
) error {
	if r.ygo == nil || workspaceImportPrimaryRootPageID(payload) != job.PageID {
		return workspaceImportStateErrorAt("append-page-owner")
	}
	source, err := loadStoredWorkspaceImportSource(r.app, job.ID)
	if err != nil {
		return refusedUnlessStorage(workspaceImportStateErrorAt("append-source"), err)
	}
	// Each part's own piece of it is held to its hash as it is read.
	if !payload.SourceVerified {
		if err := verifyWorkspaceImportSource(r.app.DataDir(), source); err != nil {
			return err
		}
	}
	return r.ygo.writeRoomWhole(ctx, job.PageID, func(ctx context.Context, ygo *pocketBaseYgoPersistence, txApp core.App) error {
		current, err := loadStoredJob(txApp, job.ID, job.Owner)
		if err != nil || current.Status != durableJobStatusQueued {
			return err
		}
		payload, err := decodeWorkspaceImportPayload(current)
		if err != nil {
			return err
		}
		if payload.CancelRequested {
			payload.Phase = workspaceImportPhaseCleanup
			return r.updateWorkspaceImportPayload(txApp, current, payload, current.Cursor, current.Processed, false)
		}
		if !payload.addsText() {
			return workspaceImportStateErrorAt("append-phase")
		}
		if _, err := authorizeWorkspaceImportTarget(txApp, current.Owner, current.WorkspaceID, current.PageID, ""); err != nil {
			return err
		}
		offset, err := strconv.ParseInt(current.Cursor, 10, 64)
		if err != nil {
			return workspaceImportStateErrorAt("append-cursor")
		}
		// The versions of its parts are the first one's moment.
		since := payload.AddsSince
		if since == 0 {
			since = r.clock.now().UnixMilli()
		}
		since = holdPageHistoryTransactionMoment(txApp, since)
		part := workspaceMarkdownPart{offset: offset, chunk: payload.ChunkIndex}
		if payload.AddsInParts || current.Total > workspaceMarkdownAddWholeItems || source.SourceBytes > workspaceMarkdownAddWholeBytes {
			part.items, part.bytes = workspaceMarkdownAddPartItems, workspaceMarkdownAddPartBytes
		}
		added := workspaceMarkdownSwap{
			ctx: ctx, app: txApp, ygo: ygo, job: current, adds: true, from: part.chunk, written: map[string]struct{}{},
		}
		taken, err := added.put(source, part)
		if err != nil {
			return err
		}
		if taken.last {
			// It is made with its last write, and is cancelled no more.
			return added.finish(r, payload)
		}
		if err := hangWorkspaceImportSubPages(txApp, current.Owner, current.PageID, added.fields); err != nil {
			return err
		}
		payload.Phase, payload.SourceVerified = workspaceImportPhaseApply, true
		payload.AddsInParts, payload.AddsSince, payload.ChunkIndex = true, since, taken.chunk
		return r.updateWorkspaceImportPayload(
			txApp, current, payload, strconv.FormatInt(taken.offset, 10), current.Processed+taken.items, true,
		)
	})
}

// workspaceMarkdownAddAnchors has a part's blocks go where the text goes on,
// whatever became of the blocks before it: people go on changing the page
// between two parts, and one that follows a block taken away meanwhile, or
// moved to another place, would be refused, and all of the text with it. The
// first such block follows the last of the text still at the page's top, or
// the page's last block, and one inside a block gone goes to the top.
func workspaceMarkdownAddAnchors(app core.App, job storedJob, operations []graphOperation) ([]graphOperation, error) {
	placed, named := map[string]bool{}, map[string]bool{}
	for _, operation := range operations {
		if operation.Block != nil {
			placed[operation.Block.ID] = true
		}
	}
	for _, operation := range operations {
		if block := operation.Block; block != nil {
			for _, id := range []*string{block.ParentID, block.AfterID} {
				if id != nil && !placed[*id] {
					named[*id] = true
				}
			}
		}
	}
	if len(named) == 0 {
		return operations, nil
	}
	ids := make([]any, 0, len(named))
	for id := range named {
		ids = append(ids, id)
	}
	standing := []struct {
		ID       string `db:"id"`
		ParentID string `db:"parent_id"`
	}{}
	if err := app.DB().Select("id", "parent_id").From("leafen_blocks").
		Where(dbx.HashExp{"page_id": job.PageID}).AndWhere(dbx.In("id", ids...)).All(&standing); err != nil {
		return nil, err
	}
	parents := make(map[string]string, len(standing))
	for _, block := range standing {
		parents[block.ID] = block.ParentID
	}
	if len(parents) == len(named) && !workspaceMarkdownAnchorsMoved(operations, placed, parents) {
		return operations, nil
	}
	// The last of the text at the page's top, or the page's last block there.
	last := []string{}
	owned := workspaceMarkdownAppendBlocks(job.ID)
	if err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:pageId} AND [[parent_id]] = ''
		ORDER BY (` + owned.sql("[[id]]") + `) DESC, [[position]] DESC, [[id]] DESC LIMIT 1
	`).Bind(owned.bind(dbx.Params{"pageId": job.PageID})).Column(&last); err != nil {
		return nil, err
	}
	var tail *string
	if len(last) > 0 {
		tail = &last[0]
	}
	anchored := make([]graphOperation, len(operations))
	for index, operation := range operations {
		anchored[index] = operation
		if operation.Block == nil {
			continue
		}
		block := *operation.Block
		if block.ParentID != nil && !placed[*block.ParentID] {
			if _, stands := parents[*block.ParentID]; !stands {
				block.ParentID = nil
			}
		}
		parentID := ""
		if block.ParentID != nil {
			parentID = *block.ParentID
		}
		if block.AfterID != nil && !placed[*block.AfterID] {
			if under, stands := parents[*block.AfterID]; !stands || under != parentID {
				block.AfterID = nil
				if parentID != "" {
					after, err := workspaceMarkdownLastUnder(app, job.PageID, parentID)
					if err != nil {
						return nil, err
					}
					block.AfterID = after
				}
			}
		}
		if parentID == "" {
			if block.AfterID == nil {
				block.AfterID = tail
			}
			tail = &block.ID
		}
		anchored[index].Block = &block
	}
	return anchored, nil
}

// workspaceMarkdownAnchorsMoved says a block named to be followed stands in
// another place than what is to follow it.
func workspaceMarkdownAnchorsMoved(operations []graphOperation, placed map[string]bool, parents map[string]string) bool {
	for _, operation := range operations {
		block := operation.Block
		if block == nil || block.AfterID == nil || placed[*block.AfterID] {
			continue
		}
		parentID := ""
		if block.ParentID != nil {
			parentID = *block.ParentID
		}
		if parents[*block.AfterID] != parentID {
			return true
		}
	}
	return false
}

// workspaceMarkdownLastUnder is the last block inside a block; nil for none.
func workspaceMarkdownLastUnder(app core.App, pageID, parentID string) (*string, error) {
	last := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:pageId} AND [[parent_id]] = {:parentId}
		ORDER BY [[position]] DESC, [[id]] DESC LIMIT 1
	`).Bind(dbx.Params{"pageId": pageID, "parentId": parentID}).Column(&last); err != nil || len(last) == 0 {
		return nil, err
	}
	return &last[0], nil
}
