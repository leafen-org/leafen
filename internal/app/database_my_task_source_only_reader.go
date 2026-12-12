package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// myTaskSourceOnlyReader is whether only the person reading "내 작업" opens
// the page holding a task's database: one of their own private pages no one
// else is given, with no live web link (pageOnlyReaderOpens). Its tasks'
// source then wears a small filled lock at its icon's foot, as an update
// line does for such a page (workspace_activity_only_reader.go).
func myTaskSourceOnlyReader(ctx context.Context, app core.App, principalID, pageID string) (bool, error) {
	authorization, err := authorizePage(app, principalID, pageID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return workspaceActivityOnlyReader(nil).of(app, principalID, &authorization)
}
