package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// Many pages asked for at once are made whole or not at all, and one
// transaction making a hundred of them held the one write connection for
// seconds on a small server: everyone else's saves waited behind it. They
// are made in steps instead (write_steps.go), out of sight as the pages of
// an import under way are, then all shown at once by one short write
// (showUnseenPages), which tells of them, places them and puts their blocks
// in their parent's body. Until then no one sees any of them, nothing is
// told of them, and a call that ends before it — refused, or failed — has
// those it made taken away again (removeUnseenPages). A server that ended
// part way takes them away as it starts again, known by their receipts: none
// was ever shown, and whoever asked for them had no answer.

const unseenPagesStoreKey = "leafen.unseenPages"

// unseenPages keeps a call making pages out of sight apart from the same
// call sent again, and from the server's own clearing as it starts.
type unseenPages struct {
	mu     sync.Mutex
	making map[string]chan struct{}
	// clearing is open while what an ended server left is taken away.
	clearing chan struct{}
}

func unseenPagesOf(app core.App) *unseenPages {
	return app.Store().GetOrSet(unseenPagesStoreKey, func() any {
		return &unseenPages{making: map[string]chan struct{}{}}
	}).(*unseenPages)
}

// alone waits until no other call of the same seed is making pages — one
// sent again while the first goes on finds what the first made — and until
// what an ended server left behind is cleared. done lets the next one go.
func (unseen *unseenPages) alone(ctx context.Context, seed string) (done func(), err error) {
	for {
		unseen.mu.Lock()
		other, going := unseen.making[seed]
		if unseen.clearing != nil {
			other, going = unseen.clearing, true
		}
		if !going {
			mine := make(chan struct{})
			unseen.making[seed] = mine
			unseen.mu.Unlock()
			return func() {
				unseen.mu.Lock()
				delete(unseen.making, seed)
				unseen.mu.Unlock()
				close(mine)
			}, nil
		}
		unseen.mu.Unlock()
		select {
		case <-other:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// showUnseenPages shows the pages a call made out of sight, in their order,
// where their making asked for them, which is asked again: their parent may
// have gone to the trash, or been closed to their maker, since. It answers
// why they can't be shown, having shown none.
func showUnseenPages(
	app core.App, principalID string, input pageCreationAdmissionInput, pageIDs []string,
) (pageCreationAdmissionStatus, error) {
	authorization, err := pageCreationWorkspace(app, principalID, input)
	if isPermissionDenied(err) {
		return pageCreationWorkspaceMissing, nil
	}
	if err != nil {
		return pageCreationApplied, err
	}
	teamspaceID, status, err := pageCreationPlace(app, principalID, authorization, input)
	if err != nil || status != pageCreationApplied {
		return status, err
	}
	place, position := "[[position]]", 0.0
	if input.ParentID != "" {
		// After what came to stand beside them meanwhile, as their blocks do.
		place = "{:position}"
		if err := app.DB().NewQuery(`
			SELECT COALESCE(MAX([[position]]), 0) + 1 FROM {{leafen_pages}}
			WHERE [[workspace]] = {:workspaceId} AND [[parent_id]] = {:parentId} AND [[notion_import_staging]] = FALSE
		`).Bind(dbx.Params{"workspaceId": input.WorkspaceID, "parentId": input.ParentID}).Row(&position); err != nil {
			return pageCreationApplied, err
		}
	}
	shownAt := types.NowDateTime()
	now := shownAt.Time().UnixMilli()
	interactions := make([]pageInteraction, 0, len(pageIDs))
	shown := make([]*core.Record, 0, len(pageIDs))
	for index, pageID := range pageIDs {
		// Made as they are shown, a millisecond apart: a screen asks for the
		// pages made since the newest it lists (bootstrap_new_pages.go). Its
		// parent named again, its private owner is its place's of now.
		result, err := app.DB().NewQuery(`
			UPDATE {{leafen_pages}} SET [[notion_import_staging]] = FALSE, [[teamspace_id]] = {:teamspaceId},
				[[created]] = {:created}, [[updated]] = {:created}, [[parent_id]] = [[parent_id]], [[position]] = ` + place + `
			WHERE [[id]] = {:id} AND [[workspace]] = {:workspaceId} AND [[notion_import_staging]] = TRUE
		`).Bind(dbx.Params{
			"id": pageID, "workspaceId": input.WorkspaceID, "teamspaceId": teamspaceID, "position": position + float64(index),
			"created": shownAt.Add(time.Duration(index+1-len(pageIDs)) * time.Millisecond).String(),
		}).Execute()
		if err := requireOneAffected(result, err); err != nil {
			return pageCreationApplied, err
		}
		page, err := app.FindRecordById(pagesCollection, pageID)
		if err != nil {
			return pageCreationApplied, err
		}
		shown = append(shown, page)
		interactions = append(interactions, pageCreatedInteraction(
			authorization.Organization.OrganizationID, authorization.WorkspaceID, pageID, principalID, now,
		))
	}
	if input.ParentID != "" {
		if _, err := keepPageDraft(app, input.ParentID); err != nil {
			return pageCreationApplied, err
		}
	}
	connection := pageHistoryConnectionOf(app)
	for _, page := range shown {
		tellPageCreatedToApps(app, page, connection)
		if err := recordWorkspacePageCreated(app, page, principalID, now); err != nil {
			return pageCreationApplied, err
		}
	}
	if err := recordNotionAdminLegalHoldPageInteraction(app, interactions...); err != nil {
		return pageCreationApplied, err
	}
	if err := markSearchDirtyRecords(app, shown); err != nil {
		return pageCreationApplied, err
	}
	return pageCreationApplied, placeMadeChildPageBlocks(
		app, authorization.OwnerID, authorization.WorkspaceID, input.ParentID, principalID, pageIDs,
	)
}

// removeUnseenPages takes away pages made out of sight that won't be shown,
// those still unseen, each in a transaction of its own that people's edits
// go before.
func removeUnseenPages(ctx context.Context, app core.App, pageIDs []string) error {
	for _, pageID := range pageIDs {
		if err := ctx.Err(); err != nil {
			return err
		}
		yieldToPeople(ctx)
		if err := app.RunInTransaction(func(txApp core.App) error {
			page, err := txApp.FindRecordById(pagesCollection, pageID)
			if err != nil {
				return ignoreNoRows(err)
			}
			if !page.GetBool("notion_import_staging") {
				return nil
			}
			for lane := range pagePermanentDeleteCleanupLaneCount {
				for more := true; more; {
					if more, err = cleanPagePermanentDeleteResidueLane(txApp, pageID, lane); err != nil {
						return err
					}
				}
			}
			if err := txApp.Delete(page); err != nil {
				return err
			}
			_, err = txApp.DB().NewQuery(`DELETE FROM {{leafen_mutation_receipts}} WHERE [[page]] = {:pageId}`).
				Bind(dbx.Params{"pageId": pageID}).Execute()
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// registerUnseenPages has a server that starts take away the pages an ended
// one was making out of sight, beside its first requests.
func registerUnseenPages(event *core.ServeEvent) {
	unseen, before, clearing := unseenPagesOf(event.App), time.Now().UTC(), make(chan struct{})
	unseen.mu.Lock()
	unseen.clearing = clearing
	unseen.mu.Unlock()
	cleared := func() {
		unseen.mu.Lock()
		unseen.clearing = nil
		unseen.mu.Unlock()
		close(clearing)
	}
	if !serverBackgroundOf(event.App).run("pages left unseen", func(ctx context.Context) {
		defer cleared()
		left := []string{}
		err := event.App.DB().NewQuery(`
			SELECT [[page]].[[id]] FROM {{leafen_workspaces}} [[workspace]]
			CROSS JOIN {{leafen_pages}} [[page]] INDEXED BY [[idx_leafen_pages_notion_staging]]
				ON [[page]].[[workspace]] = [[workspace]].[[id]] AND [[page]].[[notion_import_staging]] = TRUE
			WHERE [[page]].[[created]] < {:before} AND EXISTS (
				SELECT 1 FROM {{leafen_mutation_receipts}} [[receipt]]
				WHERE [[receipt]].[[page]] = [[page]].[[id]] AND [[receipt]].[[mutation_id]] LIKE {:made}
			)
		`).WithContext(ctx).Bind(dbx.Params{
			"before": before.Format("2006-01-02 15:04:05.000Z"), "made": mcpPageCreationRequestPrefix + "%",
		}).Column(&left)
		if err == nil {
			err = removeUnseenPages(ctx, event.App, left)
		}
		if err != nil && !errors.Is(err, context.Canceled) {
			event.App.Logger().Warn("leafen pages left unseen not removed", "pages", len(left), "error", err)
		}
	}) {
		cleared()
	}
}
