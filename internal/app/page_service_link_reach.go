package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who of some people can't open what a page's link names (the pages'
// provider's Reach): whether each can open it is all that is asked of them —
// what their card would say of it (pageLinkCard's CanOpen) —, so nothing of
// its title, content, icon or their role is read for anyone. They are judged
// together in one read scope, where what is the same for all of them — the
// page's and its workspace's records, the fences on its workspace, where a
// database is held and whether it is in the trash — is read once, and each
// person's own access is one check: the page's reading, a database row
// page's where it is one, and for a database in a page its own share where
// the page is closed to them.

// pageLinkReach is those of the people, in their order, who can't open what
// a link names.
func pageLinkReach(ctx context.Context, app core.App, thing pageLinkThing, people []string) ([]string, error) {
	opens, err := pageLinkOpener(app, thing)
	if err != nil {
		return nil, err
	}
	cant := []string{}
	for _, userID := range people {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		open := false
		if userID != "" && opens != nil {
			if open, err = opens(userID); err != nil {
				return nil, err
			}
		}
		if !open {
			cant = append(cant, userID)
		}
	}
	return cant, nil
}

// pageLinkOpener is how whether a person can open what a link names is read,
// in one read scope; nil where no one can — it names nothing here, or a
// database gone to the trash.
func pageLinkOpener(app core.App, thing pageLinkThing) (func(userID string) (bool, error), error) {
	if thing.id == "" {
		return nil, nil
	}
	memo := withAccessMemo(app)
	containerID := thing.id
	if thing.kind == pageLinkKindPage {
		// A link to the page a full-page database left as it turned inline
		// leads to the database (resolvePageLinkPage).
		place, signpost, err := loadDatabasePagePlace(memo, thing.id)
		if err != nil {
			return nil, err
		}
		if !signpost {
			return func(userID string) (bool, error) {
				opens, _, err := pageLinkOpens(memo, userID, thing.workspaceID, thing.id)
				return opens, err
			}, nil
		}
		containerID = place.ContainerID
	}
	held, found, err := pageLinkDatabasePlace(memo, containerID)
	if err != nil || !found {
		return nil, err
	}
	// A database in a page that is closed to someone may be shared with them
	// on its own (pageLinkDatabaseAlone).
	alone := thing.kind == pageLinkKindDatabase && !thing.fullPage
	return func(userID string) (bool, error) {
		opens, _, err := pageLinkOpens(memo, userID, thing.workspaceID, held.PageID)
		if err != nil || opens || !alone {
			return opens, err
		}
		_, err = pageAccessDespiteHold(authorizeDatabaseAlone(memo, userID, thing.pageID, thing.id, pageAccessRoleView))
		if isPermissionDenied(err) {
			return false, nil
		}
		return err == nil, err
	}, nil
}
