package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block move or copy is judged at its press by the rights its pages give
// the person asking (admitBlockMoveOf, refuseBlockLeavingPage): a member's
// and a guest's alike, and their agent's as theirs. While it runs, when its
// maker reads it back, and when the same request comes again, it asks one
// question again: may they still write where it goes and in the page a move
// leaves, and read the page a copy reads? The workspace's people answer by
// the workspace, as before; anyone else — a guest the pages are shared with
// — by the pages, as they stand. Before, all three asked the workspace's
// write alone, so a guest's move, copy or "페이지로 전환" that the press let
// through went back at its first window and its read answered "not found".

// authorizeBlockMoveActor is a permission denial once the job's maker may no
// longer carry it on.
func authorizeBlockMoveActor(app core.App, job storedBlockMoveJob) error {
	writes, reads := []string{job.DestinationPageID}, []string{}
	switch {
	case job.Operation != blockMoveOperationCopy:
		writes = append(writes, job.SourcePageID)
	case !job.crossWorkspace():
		reads = append(reads, job.SourcePageID)
	}
	if err := blockMoveActorMay(app, job.ActorID, job.WorkspaceID, permissionWorkspaceWrite, writes, reads); err != nil {
		return err
	}
	// A copy from another workspace still reads its source there.
	if job.crossWorkspace() {
		return blockMoveActorMay(app, job.ActorID, job.sourceWorkspace(), permissionWorkspaceRead, nil, []string{job.SourcePageID})
	}
	return nil
}

// blockMoveActorMay is whether the actor has the workspace's requirement or,
// failing it, may write the pages writes names and read those reads names.
func blockMoveActorMay(
	app core.App, actorID, workspaceID string, requirement permissionRequirement, writes, reads []string,
) error {
	_, err := authorizeWorkspace(app, actorID, workspaceID, requirement)
	if !isPermissionDenied(err) {
		return err
	}
	scope, err := pagesAsTheyStand(app, workspaceID, actorID, append(append([]string{}, writes...), reads...)...)
	if err != nil {
		return err
	}
	// One under way goes on through the trash, for a page's guest as for the
	// workspace's people above (copy_into_trashed_page.go).
	leaveTrashAside(scope)
	for _, pages := range []struct {
		ids         []string
		requirement permissionRequirement
	}{{writes, permissionWorkspaceWrite}, {reads, permissionWorkspaceRead}} {
		for _, pageID := range pages.ids {
			if _, err := pageAccessDespiteHold(authorizePageBody(scope, actorID, pageID, pages.requirement)); err != nil {
				return err
			}
		}
	}
	return nil
}

// pagesAsTheyStand is a read scope that judges a workspace's pages as they
// stand, without the fence block moves and copies put on their pages while
// they run: that fence keeps writes off content on its way — a move fences
// both its pages, a copy the very page it copies from — not out the people a
// running move or copy asks about. The pages named are let through
// authorizePageBody's own look at the fence too.
func pagesAsTheyStand(app core.App, workspaceID, principalID string, pageIDs ...string) (*accessMemoApp, error) {
	scope := &accessMemoApp{App: app, memo: map[any]accessMemoEntry{}}
	fences, err := workspacePageFences(scope, workspaceID)
	if err != nil {
		return nil, err
	}
	fences.Moving = false
	scope.memo[pageFencesMemoKey{workspaceID: workspaceID}] = accessMemoEntry{value: fences}
	for _, pageID := range pageIDs {
		scope.memo[blockMoveFenceMemoKey{principalID: principalID, pageID: pageID}] = accessMemoEntry{value: false}
	}
	return scope, nil
}

// copyMakerSubject is whoever a running copy copies for, reading the files of
// the workspace it copies from as its pages stand (pagesAsTheyStand): held a
// moment, by the copy itself or by someone moving a block there, a page's
// files are theirs as before. Asked as anyone is, a database couldn't be
// copied into another workspace with a picture in a template's body, which
// the copy's own fence kept from it, and a file met in such a moment would be
// taken for one closed to them and left out with nothing said.
type copyMakerSubject struct {
	personAccessSubject
	workspaceID string
}

// sourceReader is who a page's copy reads its files as, a visitor's copy
// aside (copyPageDuplicationFile).
func (job storedPageDuplicationJob) sourceReader() pageAccessSubject {
	return copyMakerSubject{personAccessSubject(job.ActorID), job.sourceWorkspace()}
}

func (maker copyMakerSubject) readWorkspaceFile(app core.App, fileID string) (*core.Record, error) {
	// The pages that show it, a template's database's page among them.
	pageIDs := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]] FROM {{leafen_file_references}} WHERE [[file_id]]={:fileId}
		UNION SELECT [[template]].[[page_id]] FROM {{leafen_file_references}} AS [[reference]]
			JOIN {{leafen_database_templates}} AS [[template]] ON [[template]].[[id]]=[[reference]].[[page_id]]
			WHERE [[reference]].[[file_id]]={:file}
	`).Bind(dbx.Params{"fileId": fileID, "file": fileID}).Column(&pageIDs); err != nil {
		return nil, err
	}
	reading, err := pagesAsTheyStand(app, maker.workspaceID, maker.actorID(), pageIDs...)
	if err != nil {
		return nil, err
	}
	record, err := maker.personAccessSubject.readWorkspaceFile(reading, fileID)
	if !isPermissionDenied(err) {
		return record, err
	}
	// A guest's reading is decided in a snapshot of its own, apart from this scope.
	if _, err := authorizeReferencedProductFileReadAt(reading, maker.actorID(), maker.workspaceID, fileID, false); err != nil {
		return nil, err
	}
	return loadAccessWorkspaceFile(reading, fileID)
}
