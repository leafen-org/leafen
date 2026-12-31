package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A site's header names pages of the site its owner chose. One that is in the
// site no more — in the trash, moved out of it, or its sharing unlinked from
// the pages above it — is left out of the header its visitors read, and the
// site stands as it is; the site keeps the choice, so a page brought back is
// in the header again where it was.

// publicSiteNavigationShown is the header's pages that the site shows now, in
// their order. They are asked together, as most sites' all stand, and by
// halves only where one of them doesn't.
func publicSiteNavigationShown(app core.App, authorization publicVisibilityAuthorization, pageIDs []string) ([]string, error) {
	if len(pageIDs) == 0 {
		return []string{}, nil
	}
	_, err := authorizePublicVisibilityPages(app, storedPublicShareAuthority{
		LinkID: authorization.AuthorityID, WorkspaceID: authorization.WorkspaceID, RootPageID: authorization.RootPageID,
		RootContainerID: authorization.RootContainerID, SourceRevision: authorization.SourceRevision,
	}, pageIDs)
	if err == nil {
		return pageIDs, nil
	}
	if !errors.Is(err, errPublicVisibilityNotFound) {
		return nil, err
	}
	if len(pageIDs) == 1 {
		return []string{}, nil
	}
	half := len(pageIDs) / 2
	first, err := publicSiteNavigationShown(app, authorization, pageIDs[:half])
	if err != nil {
		return nil, err
	}
	rest, err := publicSiteNavigationShown(app, authorization, pageIDs[half:])
	return slices.Concat(first, rest), err
}

// publicSiteNavigationLeftOut is, for whoever changes the site, the pages of
// its header that are in it no more, each by name, so its style editor shows
// them to be taken off: gone from under the page published as they stand now,
// though the site takes a page put back in a moment later.
func publicSiteNavigationLeftOut(ctx context.Context, app core.App, readerID, workspaceID, rootPageID string, pageIDs []string) ([]publicMutationSiteLeftOut, error) {
	if len(pageIDs) == 0 {
		return nil, nil
	}
	above, err := loadPagesAccessAncestorIDs(app, workspaceID, pageIDs)
	if err != nil {
		return nil, err
	}
	trashed, err := loadPageTrashEffects(app, append([]string{rootPageID}, pageIDs...))
	if err != nil {
		return nil, err
	}
	// The page published in the trash takes all of it with it, and brings it back.
	_, rootTrashed := trashed[rootPageID]
	gone := []string{}
	for _, pageID := range pageIDs {
		if _, off := trashed[pageID]; !slices.Contains(above[pageID], rootPageID) || off && !rootTrashed {
			gone = append(gone, pageID)
		}
	}
	if len(gone) == 0 {
		return nil, nil
	}
	titles, err := loadPageTitles(ctx, app, readerID, workspaceID, gone)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(gone)
	if err != nil {
		return nil, err
	}
	// Deleted for good, a page is no one's to open, though it is held for a while.
	standing := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_pages}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND NOT ` + deletionHeldSQL("[[id]]")).
		WithContext(ctx).Bind(dbx.Params{"ids": string(encoded)}).Column(&standing); err != nil {
		return nil, err
	}
	left := make([]publicMutationSiteLeftOut, 0, len(gone))
	for _, pageID := range gone {
		page := publicMutationSiteLeftOut{PageID: pageID, Deleted: !slices.Contains(standing, pageID)}
		if !page.Deleted {
			page.Title = titles[pageID]
		}
		left = append(left, page)
	}
	return left, nil
}
