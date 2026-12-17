package app

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A move going back takes a parent back before its children
// (advanceBlockMoveRollback), and a child waits inside its parent on the page
// it went to until a later window takes it: no one reads it there meanwhile,
// both pages held. Given up between the two (giveUpBlockMoveRollback), those
// children were left on that page under a parent now on the other one, and
// showed on neither. keepGivenUpBlockMoveInSight has them stand last on the
// page they are on instead, each once, in the order they stood in, as the
// blocks of a move under way stand there till their parent comes
// (nextBlockMoveForwardWindow), whatever is inside each going with it.
// Taking them after their parent instead is the very window that kept
// failing; this writes only the page they are on.
func keepGivenUpBlockMoveInSight(app core.App, job storedBlockMoveJob) error {
	// A copy goes back from its leaves up, and a move within one page has
	// every parent on it.
	if job.Operation == blockMoveOperationCopy || job.SourcePageID == job.DestinationPageID {
		return nil
	}
	// Most given-up moves have none: their stored blocks say so, before the
	// page's structure is read.
	params := dbx.Params{"jobId": job.ID, "ownerId": job.OwnerID, "pageId": job.DestinationPageID}
	var strayed int
	if err := app.DB().NewQuery(`
		SELECT EXISTS(
			SELECT 1 FROM {{leafen_block_move_items}} [[item]]
			JOIN {{leafen_blocks}} [[block]] ON [[block]].[[owner]]={:ownerId}
				AND [[block]].[[page_id]]={:pageId} AND [[block]].[[id]]=[[item]].[[block_id]]
			WHERE [[item]].[[job_id]]={:jobId} AND [[item]].[[moved]]=1
				AND COALESCE([[block]].[[parent_id]],'')<>''
				AND NOT EXISTS (
					SELECT 1 FROM {{leafen_blocks}} [[parent]]
					WHERE [[parent]].[[owner]]={:ownerId} AND [[parent]].[[page_id]]={:pageId}
						AND [[parent]].[[id]]=[[block]].[[parent_id]]))
	`).Bind(params).Row(&strayed); err != nil || strayed == 0 {
		return err
	}
	moved := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[block_id]] FROM {{leafen_block_move_items}}
		WHERE [[job_id]]={:jobId} AND [[moved]]=1
	`).Bind(params).Column(&moved); err != nil || len(moved) == 0 {
		return err
	}
	structures := newBlockMoveStructures()
	batch, err := structures.load(app, job.DestinationPageID)
	if err != nil {
		return err
	}
	document := newBlockMoveDocument(batch.doc)
	strays, entries := []string{}, map[string]structuralBlockMetadata{}
	for _, id := range moved {
		entry, exists, err := document.metadata.get(id)
		if err != nil {
			return err
		}
		if !exists || entry.ParentID == "" {
			continue
		}
		if _, parentHere, err := document.metadata.get(entry.ParentID); err != nil || parentHere {
			if err != nil {
				return err
			}
			continue
		}
		strays, entries[id] = append(strays, id), entry
	}
	if len(strays) == 0 {
		return nil
	}
	if err := sortBlockMoveTreeOrder(app, job, strays); err != nil {
		return err
	}
	leaving := map[string]map[string]struct{}{}
	for _, id := range strays {
		parentID := entries[id].ParentID
		if leaving[parentID] == nil {
			leaving[parentID] = map[string]struct{}{}
		}
		leaving[parentID][id] = struct{}{}
		document.reachesPastPage = document.reachesPastPage || graphBlockReachesPastPage(entries[id].Type)
	}
	parents := make([]string, 0, len(leaving))
	for parentID := range leaving {
		parents = append(parents, parentID)
	}
	sort.Strings(parents)
	for _, parentID := range parents {
		if err := document.removeAll(parentID, leaving[parentID]); err != nil {
			return err
		}
	}
	top, err := document.orders.entry("")
	if err != nil {
		return err
	}
	at := len(top.ids)
	document.doc.Transact(func(transaction *crdt.Transaction) {
		transaction.GetArray(blockOrderRoot("")).Insert(transaction, at, stringsToAny(strays))
		metadata := transaction.GetMap(ygoBlockMetadataRoot)
		for _, id := range strays {
			metadata.Set(transaction, id, map[string]any{
				"parentId": "", "type": entries[id].Type, "content": entries[id].Content,
			})
		}
	})
	document.orders.forget("")
	for _, id := range strays {
		entry := entries[id]
		entry.ParentID = ""
		document.metadata.set(id, entry)
	}
	if err := placeBlockMoveStraysOnTop(app, job, strays); err != nil {
		return err
	}
	if err := publishStructuralOrderProjection(
		app, batch.doc, job.OwnerID, job.DestinationPageID, "", job.ActorID,
	); err != nil {
		return err
	}
	if err := refreshDatabaseContainerPlacements(app, job.OwnerID, job.DestinationPageID); err != nil {
		return err
	}
	update := crdt.EncodeChangesSinceV1(batch.doc, batch.mark)
	if len(update) == 0 || len(update) > maxYgoUpdateBytes {
		return fmt.Errorf("page %s structural update size %d: %w", job.DestinationPageID, len(update), errBlockMoveConflict)
	}
	if err := appendYgoStructuralUpdate(app, job.DestinationPageID, update); err != nil {
		return err
	}
	if err := structures.keep(app, job.DestinationPageID, update); err != nil {
		return err
	}
	if err := recordBlockMoveGraphChange(
		app, job, job.DestinationPageID, update, true, "in-sight", storedGraphMutationReceipt{
			graphMutationCounts: graphMutationCounts{Blocks: len(strays)},
			graphChangedParts:   graphChangedParts{PageBlocks: !document.reachesPastPage},
		},
	); err != nil {
		return err
	}
	return markSearchDirtyByPageID(app, job.DestinationPageID)
}

// placeBlockMoveStraysOnTop has the stored blocks stand on their page's top
// level, as its structure now has them.
func placeBlockMoveStraysOnTop(app core.App, job storedBlockMoveJob, ids []string) error {
	now := time.Now().UTC().UnixMilli()
	for start := 0; start < len(ids); start += 200 {
		part := ids[start:min(start+200, len(ids))]
		params := dbx.Params{
			"ownerId": job.OwnerID, "pageId": job.DestinationPageID,
			"actorId": job.ActorID, "updated": now,
		}
		bindings := make([]string, len(part))
		for index, id := range part {
			key := fmt.Sprintf("block%d", index)
			params[key], bindings[index] = id, "{:"+key+"}"
		}
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_blocks}}
			SET [[parent_id]]='',[[last_edited_by]]={:actorId},[[updated]]={:updated}
			WHERE [[owner]]={:ownerId} AND [[page_id]]={:pageId}
				AND [[id]] IN (` + strings.Join(bindings, ",") + `)
		`).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// sortBlockMoveTreeOrder puts a move's blocks in the order they stood in
// where it took them from: by the places of the blocks they were inside,
// from the block the move started from down, then by their own; several
// blocks taken at once in the order the move names them (block_move_roots.go).
func sortBlockMoveTreeOrder(app core.App, job storedBlockMoveJob, ids []string) error {
	items := []struct {
		BlockID  string `db:"block_id"`
		ParentID string `db:"parent_id"`
		Position string `db:"position"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[block_id]],[[parent_id]],[[position]] FROM {{leafen_block_move_items}}
		WHERE [[job_id]]={:jobId}
	`).Bind(dbx.Params{"jobId": job.ID}).All(&items); err != nil {
		return err
	}
	placement, err := loadBlockMovePlacement(app, job.ID)
	if err != nil {
		return err
	}
	rank := make(map[string]int, len(placement.Roots))
	for index, root := range placement.Roots {
		rank[root] = index
	}
	type place struct{ parent, position string }
	places := make(map[string]place, len(items))
	for _, item := range items {
		places[item.BlockID] = place{item.ParentID, item.Position}
	}
	keys := make(map[string][]string, len(ids))
	for _, id := range ids {
		steps := []string{}
		for at, guard := id, 0; guard <= len(places); guard++ {
			step, known := places[at]
			if !known {
				break
			}
			// A position sorts before any longer one it begins (\x00 is
			// below every character of one), then by the block's id.
			key := step.position + "\x00" + at
			if index, root := rank[at]; root {
				key = fmt.Sprintf("\x00%010d", index)
			}
			steps = append(steps, key)
			at = step.parent
		}
		slices.Reverse(steps)
		keys[id] = steps
	}
	slices.SortStableFunc(ids, func(left, right string) int {
		return slices.Compare(keys[left], keys[right])
	})
	return nil
}
