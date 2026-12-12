package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Turning a page into a wiki, or a wiki back into a page, takes the page's
// full access, a member's and a guest's alike: a guest given full access has
// "더 보기 › 위키로 전환", which makes the wiki, and its "위키 전환 취소"
// undoes it, while one given edit has no such row; a member given edit has it
// in neither the page's "더 보기" nor its sidebar row's menu, while one with
// full access has it in both. admitWikiMutation asks it
// of the page's widest role (page_access_policy.go), the one the page menu
// reads (pageReaderChrome.ts's pageMenuGuestRows); one without it is answered
// as for a page they can't change. Once admitted, the change carries on for
// the workspace's people by the workspace, and for a guest by that full access.

// authorizeWikiActor is whether the person who asked a wiki change still may
// follow it (change false) or carry it on (change true): the workspace's
// people as before, by the workspace, and a guest by their full access to
// the change's page.
func authorizeWikiActor(app core.App, actorID string, job storedWikiMutation, change bool) error {
	if change {
		_, err := wikiActorWorkspace(app, actorID, job.WorkspaceID, job.TargetPageID)
		return err
	}
	_, err := authorizeWorkspace(app, actorID, job.WorkspaceID, permissionWorkspaceRead)
	if !isPermissionDenied(err) {
		return err
	}
	_, guestErr := wikiActorWorkspace(app, actorID, job.WorkspaceID, job.TargetPageID)
	return guestErr
}

// wikiActorWorkspace is the workspace as a wiki change of the page writes in
// it for its asker: theirs to write in, or, for a guest with the page's full
// access, as the page gives it to them (authorizePage). The change holds its
// page from everyone while it runs (page_access_hold.go), its asker too.
func wikiActorWorkspace(app core.App, actorID, workspaceID, pageID string) (workspaceAuthorization, error) {
	workspace, err := authorizeWorkspace(app, actorID, workspaceID, permissionWorkspaceWrite)
	if !isPermissionDenied(err) {
		return workspace, err
	}
	authorization, pageErr := pageAccessDespiteHold(authorizePage(app, actorID, pageID, permissionWorkspaceRead))
	if pageErr != nil {
		return workspaceAuthorization{}, pageErr
	}
	if authorization.AccessRole < pageAccessRoleFullAccess || authorization.Workspace.WorkspaceID != workspaceID {
		return workspaceAuthorization{}, err
	}
	return authorization.Workspace, nil
}
