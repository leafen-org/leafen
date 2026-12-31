package app

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Restoring a version from the other side of a page's turn into a wiki turns
// the page into what the version was, with every page the version held in it:
// a page takes back the wiki it was, its database with its properties, views
// and its pages' values as the version had them, and the pages under it at
// every depth are the wiki's again; a wiki restored to before it was one is a
// page again, its pages pages under it. What the version holds is restored on
// the page as a page either way — after the wiki is undone, or before the page
// turns into it — so what an ordinary restore does with a page's sub-pages
// holds here too, and restoring the version before the restore puts all of it
// back. The turn is a wiki change like a person's own (wiki_database_job.go),
// kept with the restore, so a server that stops in between carries it on.
// Someone whose access doesn't turn a page into a wiki or back restores the
// version's blocks alone, the page staying what it is
// (page_history_wiki_versions.go).

// pageHistoryRestoreShape is how a restore writes a version on its page.
type pageHistoryRestoreShape struct {
	// Now are the page's blocks before the restore.
	Now map[string]structuralBlockMetadata
	// At is the version's time, Then what it was of a wiki.
	At   int64
	Then pageHistoryWikiThen
	// StaysWiki is set when the page is a wiki, which it stays, and
	// StandsInVersion when the version holds that wiki's database. Becomes is
	// set when the page turns into the wiki the version was, Back when that
	// wiki's database comes back for it.
	StaysWiki, StandsInVersion, Becomes, Back bool
}

// shapePageHistoryRestore writes the version's blocks as the page holds its
// sub-pages now, and tells whether the restore turns the page into a wiki.
func shapePageHistoryRestore(
	app core.App, actorID string, authorization pageAuthorization, target pageHistoryMaterializedState, at int64,
	documents *pageHistoryDocuments,
) (pageHistoryRestoreShape, error) {
	shape := pageHistoryRestoreShape{Now: map[string]structuralBlockMetadata{}, At: at}
	page := authorization.Page
	current, _, found, err := documents.read(app, ygoStructuralStream, page.Id)
	if err != nil {
		return shape, err
	}
	if found {
		if shape.Now, err = structuralMetadata(current); err != nil {
			return shape, err
		}
	}
	metadata, err := structuralMetadata(target.Structural)
	if err != nil {
		return shape, err
	}
	wiki, err := loadWikiDatabaseOnPage(app, authorization.Workspace.OwnerID, page.Id)
	if err != nil {
		return shape, err
	}
	if shape.Then, err = readPageHistoryWikiThen(app, page.Id, wiki, metadata, at); err != nil {
		return shape, err
	}
	if shape.StaysWiki = len(wiki.Sources) > 0; shape.StaysWiki {
		_, shape.StandsInVersion = wiki.Blocks[shape.Then.BlockID]
		return shape, writePageHistoryAsWiki(app, page.Id, target, shape.Now, shape.Then, wiki)
	}
	if shape.Then.Wiki {
		if shape.Becomes, err = mayTurnPageHistoryWiki(app, actorID, page); err != nil {
			return shape, err
		}
	}
	if shape.Becomes && shape.Then.BlockID != "" {
		if shape.Back, err = wikiDatabaseMayComeBack(app, page.Id, shape.Then); err != nil {
			return shape, err
		}
	}
	return shape, writePageHistoryAsPage(
		app, authorization.Workspace.WorkspaceID, target, shape.Now, shape.Then, shape.Back,
	)
}

// mayTurnPageHistoryWiki reports whether the person may turn the page into a
// wiki, or back: with its full access, as their own change takes
// (wiki_guest.go), and a page of its own outside every wiki.
func mayTurnPageHistoryWiki(app core.App, actorID string, page *core.Record) (bool, error) {
	if page.GetString("data_source_id") != "" || isFullPageDatabase(page) {
		return false, nil
	}
	authorization, err := authorizePage(app, actorID, page.Id, permissionWorkspaceWrite)
	if err != nil {
		return false, refusedUnlessStorage(nil, err)
	}
	if authorization.AccessRole < pageAccessRoleFullAccess {
		return false, nil
	}
	within, err := pageWithinWiki(app, page.Id)
	return !within || page.GetBool("is_wiki"), err
}

// wikiDatabaseMayComeBack reports whether an undone wiki's database is still
// the page's to take back: on the page, or in the trash with its 30 days left.
func wikiDatabaseMayComeBack(app core.App, pageID string, then pageHistoryWikiThen) (bool, error) {
	kept := false
	err := app.DB().NewQuery(`
		SELECT EXISTS (
			SELECT 1 FROM {{leafen_database_containers}} AS [[container]]
			JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = {:sourceId} AND [[source]].[[page_id]] = {:pageId}
			WHERE [[container]].[[id]] = {:blockId} AND [[container]].[[page_id]] = {:pageId}
				AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}} AS [[trash]]
					WHERE [[trash]].[[container_id]] = [[container]].[[id]]
						AND ([[trash]].[[hold_ended_at]] != 0 OR [[trash]].[[expires_at]] <= {:now}))
		)
	`).Bind(dbx.Params{
		"sourceId": then.SourceID, "pageId": pageID, "blockId": then.BlockID, "now": time.Now().UTC().UnixMilli(),
	}).Row(&kept)
	return kept, err
}

// pageHistoryWikiRequestID names the wiki change a restore makes.
func pageHistoryWikiRequestID(requestID string) string {
	return "page-history-restore:" + childPageBlockDigest("wiki", requestID)
}

// turnPageHistoryRestoreIntoWiki starts, with the restore, turning the page
// into the wiki the version was.
func turnPageHistoryRestoreIntoWiki(
	app core.App, actorID, pageID, versionID string, input pageHistoryRestoreRequest,
	shape pageHistoryRestoreShape, names *wikiDatabaseNames,
) error {
	keeps := wikiDatabaseJobPayload{}
	if shape.Back {
		keeps.Back = &wikiDatabaseBack{
			BlockID: shape.Then.BlockID, SourceID: shape.Then.SourceID, VersionID: versionID, At: shape.At,
		}
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return err
	}
	if _, err := admitWikiMutationKeeping(app, actorID, pageID, wikiMutationInput{
		RequestID: pageHistoryWikiRequestID(input.RequestID), Operation: wikiOperationConvert,
		ExpectedRevision: page.GetInt("wiki_revision"), Names: names,
	}, keeps); err != nil || !shape.Back {
		return pageHistoryWikiRefusal(err)
	}
	return bringBackWikiDatabase(app, pageID, shape.Then)
}

// pageHistoryWikiRefusal is a wiki change's refusal as the restore that
// asked it is refused.
func pageHistoryWikiRefusal(err error) error {
	if errors.Is(err, errWikiConflict) || errors.Is(err, errWikiRevisionChanged) || errors.Is(err, errWikiNotFound) {
		return refuse(errPageHistoryRestoreConflict, "%s", firstNonempty(refusalReason(err),
			"the page can't turn into what the version was right now; try again"))
	}
	return err
}

// pageHistoryAfterWiki is the restore an undone wiki's change makes as its
// last step, once its page is a page again.
type pageHistoryAfterWiki struct {
	VersionID string                    `json:"versionId"`
	Input     pageHistoryRestoreRequest `json:"input"`
}

// undoWikiForPageHistory starts undoing the page's wiki when the version to
// restore is from when it was none, the restore its change's last step
// (publishWikiMutation), checked first as the restore checks it. It reports
// whether it did.
func undoWikiForPageHistory(
	app core.App, actorID, pageID, versionID string, input pageHistoryRestoreRequest,
) (bool, error) {
	started := false
	err := app.RunInTransaction(func(txApp core.App) error {
		authorization, err := authorizePageHistoryRestore(txApp, actorID, pageID)
		if err != nil {
			return err
		}
		if !authorization.Page.GetBool("is_wiki") {
			return nil
		}
		if _, err := loadPageHistoryRestoreReceipt(txApp, actorID, input.RequestID); !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		version, _, err := checkedPageHistoryRestore(txApp, actorID, authorization.Page, versionID, input, pageHistoryRestoreBy{})
		if err != nil {
			return err
		}
		state, err := materializePageHistoryParts(txApp, pageID, version.VersionCursor, pageHistoryReplayStructure)
		if err != nil {
			return err
		}
		metadata, err := structuralMetadata(state.Structural)
		if err != nil {
			return err
		}
		wiki, err := loadWikiDatabaseOnPage(txApp, authorization.Workspace.OwnerID, pageID)
		if err != nil {
			return err
		}
		then, err := readPageHistoryWikiThen(txApp, pageID, wiki, metadata, version.CreatedAt)
		if err != nil || then.Wiki {
			return err
		}
		if may, err := mayTurnPageHistoryWiki(txApp, actorID, authorization.Page); err != nil || !may {
			return err
		}
		_, err = admitWikiMutationKeeping(txApp, actorID, pageID, wikiMutationInput{
			RequestID: pageHistoryWikiRequestID(input.RequestID), Operation: wikiOperationUndo,
			ExpectedRevision: authorization.Page.GetInt("wiki_revision"),
		}, wikiDatabaseJobPayload{Restore: &pageHistoryAfterWiki{VersionID: versionID, Input: input}})
		started = err == nil
		return pageHistoryWikiRefusal(err)
	})
	return started, err
}

// restorePageHistoryAfterWiki makes the restore an undone wiki's change was
// started for, on the page it made of it.
func restorePageHistoryAfterWiki(app core.App, job storedWikiMutation) error {
	payload, err := loadWikiDatabaseJobPayload(app, job.ID)
	if err != nil || payload.Restore == nil {
		return err
	}
	_, err = restorePageHistoryVersion(
		app, job.ActorID, job.TargetPageID, payload.Restore.VersionID, payload.Restore.Input, pageHistoryRestoreBy{AfterWiki: true},
	)
	return err
}

// pageHistoryRestoreBy is what asked a restore beside the person's request.
type pageHistoryRestoreBy struct {
	// Names are what a wiki the restore makes anew names its database with,
	// in the person's language.
	Names *wikiDatabaseNames
	// AfterWiki marks the last step of an undone wiki's change
	// (restorePageHistoryAfterWiki): the page was checked against what the
	// person saw before that change, whose own versions came since.
	AfterWiki bool
	// LeavesHeld marks a restore that has waited for the operations holding
	// its sub-pages, and leaves those as they are (page_history_restore_stays.go).
	LeavesHeld bool
}

// leavesHeld is whether the restore goes on beside an operation holding one of
// the page's sub-pages: the last step of a wiki's change waits for none.
func (by pageHistoryRestoreBy) leavesHeld() bool { return by.LeavesHeld || by.AfterWiki }

// checkedPageHistoryRestore reads the version a restore asks for and the
// page's latest, refused where the page is locked for the person, keeps no
// such version, or changed since the person saw it.
func checkedPageHistoryRestore(
	app core.App, actorID string, page *core.Record, versionID string, input pageHistoryRestoreRequest, by pageHistoryRestoreBy,
) (storedPageHistoryVersion, int, error) {
	version := storedPageHistoryVersion{}
	if locked, err := pageLockedFor(app, page, actorID); err != nil {
		return version, 0, err
	} else if locked {
		return version, 0, errPageHistoryPageLocked
	}
	version, err := loadPageHistoryVersion(app, page.Id, versionID)
	if pageHistoryVersionMissing(err) {
		return version, 0, errPageHistoryVersionMissing
	}
	if err != nil {
		return version, 0, err
	}
	if start, err := pageHistoryStartCursor(app, page.Id); err != nil {
		return version, 0, err
	} else if version.VersionCursor < start {
		return version, 0, errPageHistoryVersionMissing
	}
	frontier, err := pageHistorySnapshotFrontier(app, page.Id)
	if err != nil {
		return version, 0, err
	}
	// The undoing of the wiki made for it is a newer version than it was asked over.
	if by.AfterWiki {
		return version, frontier, nil
	}
	if frontier != input.BaseRevision {
		return version, frontier, errPageHistoryRevisionChanged
	}
	return version, frontier, nil
}

// How long a restore's answer waits for the page to turn into what the
// version was; the turn goes on after it.
const pageHistoryWikiTurnWait = longJobCallMost

// awaitPageHistoryWiki waits for the wiki change a restore made, if it made
// one, and reports whether the page is what the version was: false while the
// change still goes. A change that failed left the page a page, with its
// sub-pages in it.
func (p *pocketBaseYgoPersistence) awaitPageHistoryWiki(
	ctx context.Context, actorID, requestID string, most time.Duration,
) (storedWikiMutation, bool, error) {
	base, err := loadStoredJobByRequest(p.app, actorID, pageHistoryWikiRequestID(requestID))
	if errors.Is(err, sql.ErrNoRows) {
		return storedWikiMutation{}, true, nil
	}
	if err != nil {
		return storedWikiMutation{}, false, err
	}
	p.notifyJobsAfterCommit()
	until, look := time.Now().Add(most), 20*time.Millisecond
	for {
		job, err := loadWikiMutationByID(p.app, base.ID, actorID)
		if err != nil || job.Status != durableJobStatusQueued {
			return job, err == nil, err
		}
		if !time.Now().Before(until) {
			return job, false, nil
		}
		select {
		case <-ctx.Done():
			return job, false, nil
		case <-time.After(look):
		}
		look = min(look*2, 500*time.Millisecond)
	}
}
