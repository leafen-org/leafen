package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notePageEditedBeside notes an edit of a page that came by no change of its
// own — a sub-page put in its body or taken from it, blocks moved there, its
// shares changed, a template of its database written — as notePageContentEdited
// does, and keeps it as that person's edit too, as the page's own changes are
// (contentGraphMutationRecord.persist): the page keeps only its last editor,
// so once someone else edited it nothing told that the person had, and it went
// from their "최근 편집" (recent_edits_since_others.go).
func notePageEditedBeside(ctx context.Context, app core.App, pageID, actorID string) error {
	if err := notePageContentEdited(ctx, app, pageID, actorID); err != nil {
		return err
	}
	if strings.TrimSpace(actorID) == "" || actorID == leafenSystemAuthorID {
		return nil
	}
	// A page with no record of its own, or one still being brought in, is
	// noted nowhere (notePageRecordEdited).
	scope := pageInteractionScope{}
	err := app.DB().NewQuery(`
		SELECT [[workspace]].[[organization]] AS [[organization_id]], [[page]].[[workspace]] AS [[workspace_id]]
		FROM {{leafen_pages}} [[page]] JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[page]].[[workspace]]
		WHERE [[page]].[[id]] = {:pageId} AND [[page]].[[notion_import_staging]] = FALSE
	`).WithContext(ctx).Bind(dbx.Params{"pageId": pageID}).One(&scope)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return recordNotionAdminLegalHoldPageInteraction(app, pageEditedInteraction(
		"page-beside", pageID+"\x00"+actorID+"\x00"+core.GenerateDefaultRandomId(),
		scope.OrganizationID, scope.WorkspaceID, pageID, actorID, time.Now().UTC().UnixMilli(),
	))
}
