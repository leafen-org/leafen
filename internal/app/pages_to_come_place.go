package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// pageToComePlace is where a page to come goes: the block holding its place,
// in the body it stands in by now.
type pageToComePlace struct {
	PageID  string `db:"page_id"`
	OwnerID string `db:"owner"`
	Content string `db:"content"`
}

// placeOfPageToCome is an item's place, false once the block holding it is gone, or
// is no link to its page any more.
func placeOfPageToCome(app core.App, item pageToComeItem) (pageToComePlace, bool, error) {
	place := pageToComePlace{}
	err := app.DB().NewQuery(`
		SELECT [[page_id]], [[owner]], [[content]] FROM {{leafen_blocks}} WHERE [[id]]={:id} AND [[type]]={:type}
	`).Bind(dbx.Params{"id": item.BlockID, "type": graphBlockTypeLinkToPage}).One(&place)
	if errors.Is(err, sql.ErrNoRows) {
		return place, false, nil
	}
	if err != nil {
		return place, false, err
	}
	target := struct {
		ChildPageID string `json:"childPageId"`
	}{}
	_ = json.Unmarshal([]byte(place.Content), &target)
	return place, target.ChildPageID == item.SourcePageID, nil
}

// bring makes an item's page, or begins to: a copy of the page its place
// names, or, cut, that page itself out of the trash.
func (turn *pagesToComeTurnOf) bring(index int) (pageToComeOutcome, string, error) {
	item := turn.items[index]
	place, standing, err := placeOfPageToCome(turn.app, item)
	if err != nil || !standing {
		return pageToComeDone, "", err
	}
	pageID := item.BlockID
	if item.Asked.Moves {
		pageID = item.SourcePageID
	}
	page, err := turn.app.FindRecordById(pagesCollection, pageID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return pageToComeDone, "", err
	}
	switch {
	case err == nil && item.Asked.Moves && isDatabaseRowPageRecord(page):
		outcome, err := turn.bringRow(index, place, pageID)
		return outcome, "", err
	case err == nil && page.GetBool("in_trash"):
		outcome, err := turn.bringBack(index, place, page)
		return outcome, "", err
	case err == nil && !item.Asked.Moves && page.GetString("duplication_target_job_id") != "":
		// Taken back as it was being made and put in again: it is placed as it is done.
		turn.wait = pagesToComeLook
		return pageToComeWaits, "", nil
	case err == nil:
		// Cut, pasted once already or brought back since: linked to, as a page
		// not in the trash is.
		return pageToComeLink, "", nil
	case item.Asked.Moves:
		return pageToComeLink, "", nil
	}
	return turn.copy(index, place)
}

// copy begins the copy of the page an item's place names, under the ID of the
// block holding the place, which becomes the copy's.
func (turn *pagesToComeTurnOf) copy(index int, place pageToComePlace) (pageToComeOutcome, string, error) {
	item, app := turn.items[index], turn.app
	beside, waits, err := turn.beside(item)
	if err != nil || waits {
		turn.wait = rowPageDatabaseCopyWait
		return pageToComeWaits, "", err
	}
	input := pageDuplicationInput{
		// Named by the job, so a turn after a stop finds the copy it began.
		RequestID: pageToComeRequestID(turn.job.ID, index), DestinationParentID: place.PageID,
		WithoutContent: item.Asked.WithoutContent, Carried: item.Asked.KeepsName, BesideCopyJobIDs: beside,
	}
	if input.DestinationWorkspaceID, err = workspaceCopiedAcross(app, item.SourcePageID, place.PageID); err != nil {
		return pageToComeWaits, "", err
	}
	admission, err := admitPageDuplicationWith(app, pageDuplicationFromApp, turn.job.Owner, item.SourcePageID, input, "", "", item.BlockID, false, turn.job.Created)
	if err == nil {
		return pageToComeCopied, admission.Job.ID, nil
	}
	if errors.Is(err, errPageDuplicationSourceBusy) || errors.Is(err, errPageDuplicationWikiChanging) {
		return turn.waitTurn(index)
	}
	return turn.refused(index, place, err)
}

// workspaceCopiedAcross is the workspace of the page a copy goes into where
// the page it copies is in another, "" where it is in the same or gone.
func workspaceCopiedAcross(app core.App, sourcePageID, intoPageID string) (string, error) {
	var from, into string
	if err := app.DB().NewQuery(`SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": sourcePageID}).Row(&from); errors.Is(err, sql.ErrNoRows) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	if err := app.DB().NewQuery(`SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": intoPageID}).Row(&into); err != nil || into == from {
		return "", err
	}
	return into, nil
}

// waitTurn has the job look again at a page held a moment by other work, as
// many times as a database's copy does.
func (turn *pagesToComeTurnOf) waitTurn(index int) (pageToComeOutcome, string, error) {
	if turn.progress.Tries++; turn.progress.Tries >= rowPageDatabaseCopyMaxWaits {
		outcome, err := turn.leave(index)
		return outcome, "", err
	}
	turn.wait = rowPageDatabaseCopyWait
	if turn.progress.Tries >= rowPageDatabaseCopyQuickWaits {
		turn.wait = rowPageDatabaseCopySlowWait
	}
	return pageToComeWaits, "", nil
}

// refused is what becomes of an item refused: it waits out an operation
// holding the page or its place, and is left out otherwise. An error that is
// no refusal goes up.
func (turn *pagesToComeTurnOf) refused(index int, place pageToComePlace, refusal error) (pageToComeOutcome, string, error) {
	var failure *pageDuplicationFailure
	if !isPermissionDenied(refusal) && !destinationRefused(refusal) && !errors.As(refusal, &failure) && refusedAsHeld(refusal) == "" {
		return pageToComeWaits, "", refusal
	}
	turn.app.Logger().Info("page to come refused", "page", place.PageID, "source", turn.items[index].SourcePageID, "error", refusal)
	outcome, err := turn.leaveUnlessHeld(index, place)
	return outcome, "", err
}

func (turn *pagesToComeTurnOf) leaveUnlessHeld(index int, place pageToComePlace) (pageToComeOutcome, error) {
	for _, pageID := range []string{turn.items[index].SourcePageID, place.PageID} {
		busy, err := pageHeldForNow(turn.app, pageID)
		if err != nil {
			return pageToComeWaits, err
		}
		if busy != "" {
			turn.wait = heldJobWait(busy)
			return pageToComeWaits, nil
		}
	}
	return turn.leave(index)
}

// beside are the copies made beside an item's page that it is to name, and
// whether one of them is still to end, or to be asked for.
func (turn *pagesToComeTurnOf) beside(item pageToComeItem) ([]string, bool, error) {
	made, last := []string{}, turn.job.Created
	for _, requestID := range item.Asked.BesideRequestIDs {
		job, err := loadStoredJobByRequest(turn.app, turn.job.Owner, requestID)
		if errors.Is(err, sql.ErrNoRows) {
			if time.Since(time.UnixMilli(last)) < pagesToComeBesideWait {
				return nil, true, nil
			}
			continue
		}
		if err != nil || job.Status == durableJobStatusQueued {
			return nil, true, err
		}
		last = max(last, job.Updated)
		// One that failed, or that isn't theirs into this page, is named by none.
		refusal := pageDuplicationBesideRefusal(turn.app, turn.job.Owner, pageDuplicationInput{
			DestinationParentID: turn.job.PageID, BesideCopyJobIDs: []string{job.ID},
		})
		if refusal != nil && !errors.Is(refusal, errPageDuplicationInvalid) {
			return nil, true, refusal
		}
		if refusal == nil {
			made = append(made, job.ID)
		}
	}
	return made, false, nil
}

// bringBack takes the page of an item out of the trash into its place: the
// page cut, or the copy that went there as its paste was taken back.
func (turn *pagesToComeTurnOf) bringBack(index int, place pageToComePlace, page *core.Record) (pageToComeOutcome, error) {
	item := turn.items[index]
	status := pageMetadataApplied
	err := turn.app.RunInTransaction(func(txApp core.App) error {
		into, err := txApp.FindRecordById(pagesCollection, place.PageID)
		if err != nil {
			return err
		}
		if err := putPageInItsPlace(txApp, place.OwnerID, into.GetString("workspace"), place.PageID, item.BlockID, page.Id, turn.job.Owner); err != nil {
			return err
		}
		input := normalizePageMetadataInput(pageMetadataInput{
			Title: page.GetString("title"), ParentID: place.PageID, InTrash: false,
			MutationID: pageToComeRequestID(turn.job.ID, index), BaseCursor: page.GetInt("cursor"),
		})
		_, status, err = applyPageMetadataTransactionWithLock(
			txApp, personAccessSubject(turn.job.Owner), page.Id, input, pageMetadataRequestHash(page.Id, input), pageLockEnforced,
		)
		if err == nil && status != pageMetadataApplied {
			return errChildPageBlockPageChange
		}
		if err != nil {
			return err
		}
		return alignPageCome(txApp, place.OwnerID, into.GetString("workspace"), place.PageID, page.Id)
	})
	switch {
	case err == nil:
		return pageToComeDone, nil
	case status == pageMetadataCursorConflict:
		// Changed as it was read: read again.
		return pageToComeWaits, nil
	case status == pageMetadataReplacementLocked:
		outcome, _, err := turn.waitTurn(index)
		return outcome, err
	case status == pageMetadataApplied && !isPageInTrashRefusal(err):
		outcome, _, err := turn.refused(index, place, err)
		return outcome, err
	}
	turn.app.Logger().Info("page to come not taken out of the trash", "page", place.PageID, "source", page.Id, "status", int(status))
	return turn.leaveUnlessHeld(index, place)
}

// leave ends an item that can't come: a copy's place stays a link to its
// page, and a page cut goes back where it was cut from, its place gone with
// it, or stays in the trash where it can't.
func (turn *pagesToComeTurnOf) leave(index int) (pageToComeOutcome, error) {
	item := turn.items[index]
	if !item.Asked.Moves {
		return pageToComeLeft, nil
	}
	page, err := turn.app.FindRecordById(pagesCollection, item.SourcePageID)
	if errors.Is(err, sql.ErrNoRows) {
		return pageToComeLink, nil
	}
	if err != nil {
		return pageToComeWaits, err
	}
	inTrash, isRow := page.GetBool("in_trash"), isDatabaseRowPageRecord(page)
	if isRow {
		if inTrash, err = databaseRowTrashedAlone(turn.app, page.Id); err != nil {
			return pageToComeWaits, err
		}
	}
	if !inTrash {
		return pageToComeLink, nil
	}
	back := turn.app.RunInTransaction(func(txApp core.App) error {
		if err := turn.takePlaceAway(txApp, item); err != nil {
			return err
		}
		if isRow {
			return putCutRowBack(txApp, turn.job.Owner, page.Id)
		}
		return setChildPageTrash(txApp, turn.job.Owner, item.SourcePageID, false, pageToComeRequestID(turn.job.ID, index)+":back")
	})
	if back == nil {
		turn.progress.Left.PutBack++
		return pageToComeLeft, nil
	}
	if sqliteOperationalErrorClass(back) != sqliteOperationalNone {
		return pageToComeWaits, back
	}
	turn.app.Logger().Warn("cut page not put back", "source", item.SourcePageID, "error", back)
	turn.progress.Left.InTrash++
	return pageToComeLeft, turn.app.RunInTransaction(func(txApp core.App) error { return turn.takePlaceAway(txApp, item) })
}

// placed looks after a copy that is done: one whose place was gone from the
// page it was made in went to the trash (placeCopyToCome), and comes back out
// where its place stands, put in again or moved to another page meanwhile.
func (turn *pagesToComeTurnOf) placed(index int) error {
	item := turn.items[index]
	page, err := turn.app.FindRecordById(pagesCollection, item.BlockID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !page.GetBool("in_trash") {
		return nil
	}
	place, standing, err := placeOfPageToCome(turn.app, item)
	if err != nil || !standing {
		return err
	}
	_, err = turn.bringBack(index, place, page)
	return err
}

func (turn *pagesToComeTurnOf) takePlaceAway(app core.App, item pageToComeItem) error {
	place, standing, err := placeOfPageToCome(app, item)
	if err != nil || !standing {
		return err
	}
	into, err := app.FindRecordById(pagesCollection, place.PageID)
	if err != nil {
		return err
	}
	return changePlaceOfPageToCome(app, place.OwnerID, into.GetString("workspace"), place.PageID, item.BlockID, turn.job.Owner,
		func(structuralBlockMetadata) []graphOperation {
			return []graphOperation{{Kind: graphOperationKindDeleteBlock, Deletion: &graphBlockDelete{BlockID: item.BlockID}}}
		})
}

func pageToComeRequestID(jobID string, index int) string {
	return fmt.Sprintf("%s:%s:%d", pagesToComeJobKind, jobID, index)
}

// putPageInItsPlace puts a sub-page's block where the block holding its place
// stands: that block becomes it where it has the page's ID, and goes otherwise.
func putPageInItsPlace(app core.App, ownerID, workspaceID, parentPageID, placeID, pageID, actorID string) error {
	return changePlaceOfPageToCome(app, ownerID, workspaceID, parentPageID, placeID, actorID, func(place structuralBlockMetadata) []graphOperation {
		block := &graphBlock{ID: pageID, Type: graphBlockTypeChildPage, Content: childPageBlockContent(pageID)}
		if place.ParentID != "" {
			block.ParentID = &place.ParentID
		}
		if placeID == pageID {
			return []graphOperation{{Kind: graphOperationKindUpsertBlock, Block: block}}
		}
		block.AfterID = &placeID
		return []graphOperation{
			{Kind: graphOperationKindUpsertBlock, Block: block},
			{Kind: graphOperationKindDeleteBlock, Deletion: &graphBlockDelete{BlockID: placeID}},
		}
	})
}

// alignPageCome gives a page that came into a body its place in the sidebar.
func alignPageCome(app core.App, ownerID, workspaceID, parentPageID, pageID string) error {
	doc, _, err := loadYgoStructuralDoc(app, parentPageID)
	if err != nil {
		return err
	}
	metadata, err := structuralMetadata(doc)
	if err != nil {
		return err
	}
	return alignChildPageSidebar(app, doc, metadata, ownerID, workspaceID, parentPageID, []string{pageID})
}

// changePlaceOfPageToCome changes a page's body where the place of a page to
// come stands, if it does.
func changePlaceOfPageToCome(
	app core.App, ownerID, workspaceID, pageID, placeID, actorID string, change func(structuralBlockMetadata) []graphOperation,
) error {
	batch, err := loadStructuralMutationBatch(app, pageID, map[string]*structuralMutationBatch{})
	if err != nil {
		return err
	}
	metadata, err := structuralMetadata(batch.doc)
	if err != nil {
		return err
	}
	place, stands := metadata[placeID]
	if !stands || place.Type != graphBlockTypeLinkToPage {
		return nil
	}
	operations := change(place)
	starts := map[string]struct{}{}
	for _, operation := range operations {
		if operation.Block == nil || operation.Block.ID != placeID {
			continue
		}
		// It stays where it stands: after the block before it.
		order, err := structuralOrder(batch.doc, place.ParentID)
		if err != nil {
			return err
		}
		if index := structuralIndex(order, placeID); index > 0 {
			operation.Block.AfterID = &order[index-1]
		} else {
			starts[placeID] = struct{}{}
		}
	}
	history, err := changeServerBlocks(app, batch, ownerID, workspaceID, pageID, actorID, operations, starts)
	if err != nil {
		return err
	}
	return saveServerStructuralBatch(app, ownerID, pageID, actorID, "child-page-block:"+placeID, batch, history)
}

// placeCopyToCome puts a copy the job began in its place as it is done, and
// says whether the copy is one of the job's. One whose place was taken away
// as it was made goes to the trash with it, as those that came before it did.
func placeCopyToCome(app core.App, job storedPageDuplicationJob, target *core.Record) (bool, error) {
	var ours int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_jobs}} AS [[copy]] JOIN {{leafen_jobs}} AS [[paste]]
			ON [[paste]].[[kind]]={:kind} AND [[paste]].[[id]]=substr([[copy]].[[request_id]], {:from}, 36)
		WHERE [[copy]].[[id]]={:id} AND substr([[copy]].[[request_id]], 1, {:until})={:prefix}
	`).Bind(dbx.Params{
		"kind": pagesToComeJobKind, "id": job.ID, "prefix": pagesToComeJobKind + ":",
		"from": len(pagesToComeJobKind) + 2, "until": len(pagesToComeJobKind) + 1,
	}).Row(&ours); err != nil || ours == 0 {
		return false, err
	}
	parentID := target.GetString("parent_id")
	if err := putPageInItsPlace(app, job.OwnerID, job.WorkspaceID, parentID, target.Id, target.Id, job.ActorID); err != nil {
		return true, err
	}
	doc, _, err := loadYgoStructuralDoc(app, parentID)
	if err != nil {
		return true, err
	}
	metadata, err := structuralMetadata(doc)
	if err != nil {
		return true, err
	}
	if !isChildPageBlock(target.Id, metadata[target.Id]) {
		applyPageTrashState(target, true, "")
		return true, app.Save(target)
	}
	if err := alignChildPageSidebar(app, doc, metadata, job.OwnerID, job.WorkspaceID, parentID, []string{target.Id}); err != nil {
		return true, err
	}
	return true, notePageEditedBeside(context.Background(), app, parentID, job.ActorID)
}

// tellPlacesArePlainLinks has the page's readers read again the blocks that
// held the places of pages that won't come, links from now on.
func tellPlacesArePlainLinks(app core.App, pageID string, blockIDs []string) error {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	noted := &serverBlocksNoted{}
	noted.add(blockIDs...)
	return recordServerGraphBlocksChange(app, page.GetString("owner"), pageID,
		pagesToComeJobKind+":"+newDiagnosticReference(), crdt.EncodeStateAsUpdateV1(crdt.New(), nil), noted)
}
