package app

import (
	"context"
	"errors"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type readableProductFileReference struct {
	Kind       string `db:"owner_kind"`
	OwnerID    string `db:"owner_id"`
	PageID     string `db:"page_id"`
	PropertyID string `db:"property_id"`
	TargetKind string `db:"target_kind"`
	TargetID   string `db:"target_id"`
}

// A page-only guest may read a file while an active reference displays it
// on a page they can still read. This grants no workspace writes and is
// rechecked when a previously issued download capability is used.
func authorizeReferencedProductFileRead(app core.App, principalID, workspaceID, fileID string) (workspaceAuthorization, error) {
	var authorization workspaceAuthorization
	err := runReadSnapshot(context.Background(), app, func(txApp core.App) error {
		var err error
		authorization, err = authorizeReferencedProductFileReadAt(txApp, principalID, workspaceID, fileID, false)
		return err
	})
	return authorization, err
}

// authorizeReferencedProductFileReadAt finds a page showing the file that the
// person may read, or one whose versions, which name it, they may read;
// wide, for a workspace's member (product_file_member_read.go), its trash and
// templates count too. A page in the trash still shows its files to whoever
// can open it.
func authorizeReferencedProductFileReadAt(app core.App, principalID, workspaceID, fileID string, wide bool) (workspaceAuthorization, error) {
	if _, err := authorizeWorkspaceReader(app, principalID, workspaceID); err != nil {
		return workspaceAuthorization{}, err
	}
	const window = 64
	cursor, sight := readableProductFileReference{}, newDatabaseValueSight(app, principalID)
	for {
		rows := []readableProductFileReference{}
		err := app.DB().NewQuery(`
			SELECT DISTINCT [[reference]].[[owner_kind]], [[reference]].[[owner_id]], [[reference]].[[page_id]],
				[[reference]].[[property_id]],
				COALESCE([[comment]].[[target_kind]], '') AS [[target_kind]],
				COALESCE([[comment]].[[target_id]], '') AS [[target_id]]
			FROM {{leafen_file_references}} [[reference]]
			LEFT JOIN {{leafen_comments}} [[comment]] ON [[reference]].[[owner_kind]] = {:commentKind}
				AND [[comment]].[[id]] = [[reference]].[[owner_id]]
				AND [[comment]].[[workspace_id]] = [[reference]].[[workspace_id]]
				AND [[comment]].[[page_id]] = [[reference]].[[page_id]]
			WHERE [[reference]].[[file_id]] = {:fileId} AND [[reference]].[[workspace_id]] = {:workspaceId}
				AND ([[reference]].[[owner_kind]], [[reference]].[[owner_id]], [[reference]].[[page_id]], [[reference]].[[property_id]])
					> ({:kind}, {:ownerId}, {:pageId}, {:propertyId})
			ORDER BY [[reference]].[[owner_kind]], [[reference]].[[owner_id]], [[reference]].[[page_id]], [[reference]].[[property_id]]
			LIMIT {:window}
		`).Bind(dbx.Params{
			"fileId": fileID, "workspaceId": workspaceID, "commentKind": productFileReferenceOwnerComment,
			"kind": cursor.Kind, "ownerId": cursor.OwnerID, "pageId": cursor.PageID, "propertyId": cursor.PropertyID, "window": window,
		}).All(&rows)
		if err != nil {
			return workspaceAuthorization{}, err
		}
		deniedPages, closedHistories := map[string]bool{}, map[string]bool{}
		for _, reference := range rows {
			// A database's look shows where it reads as on (undo_hold_apart.go).
			if reference.Kind == productFileReferenceOwnerDataSourceIcon || reference.Kind == productFileReferenceOwnerDataSourceCover {
				if reference.PageID, err = databaseReadPage(app, reference.OwnerID, reference.PageID); err != nil {
					return workspaceAuthorization{}, err
				}
			}
			pageID := referencedProductFileReadPage(reference, wide)
			history := reference.Kind == productFileReferenceOwnerPageHistory
			if pageID == "" || deniedPages[pageID] || history && closedHistories[pageID] {
				continue
			}
			if reference.Kind == productFileReferenceOwnerComment {
				if err := refuseCommentsDuringDeletion(app, reference.PageID, ""); err == errCommentDeleteBusy {
					continue
				} else if err != nil {
					return workspaceAuthorization{}, err
				}
			}
			// What a property's access rule keeps from them opens by nothing of
			// its page (product_file_closed_values.go): told first, as a value in
			// many pages is told for all.
			if !history {
				if shown, err := referencedFileShown(sight, pageID, fileID, reference); err != nil {
					return workspaceAuthorization{}, err
				} else if !shown {
					continue
				}
			}
			authorization, err := authorizeReferencedFilePage(app, principalID, pageID)
			if isPermissionDenied(err) {
				deniedPages[pageID] = true
				continue
			}
			if err != nil {
				return workspaceAuthorization{}, err
			}
			// What a page's versions hold opens to whoever may read them
			// (page_history_contents_access.go), not to its every reader.
			if history && authorization.AccessRole < pageAccessRoleComment {
				closedHistories[pageID] = true
				continue
			}
			if history {
				if shown, err := referencedFileShown(sight, pageID, fileID, reference); err != nil {
					return workspaceAuthorization{}, err
				} else if !shown {
					continue
				}
			}
			if authorization.Workspace.WorkspaceID == workspaceID {
				return authorization.Workspace, nil
			}
		}
		if len(rows) < window {
			if shown, err := openedStepShowsFile(app, principalID, workspaceID, fileID); err != nil {
				return workspaceAuthorization{}, err
			} else if shown {
				return authorizeWorkspaceReader(app, principalID, workspaceID)
			}
			return workspaceAuthorization{}, permissionDenied()
		}
		cursor = rows[len(rows)-1]
	}
}

func authorizeReferencedFilePage(app core.App, principalID, pageID string) (pageAuthorization, error) {
	authorization, err := authorizePage(app, principalID, pageID, permissionWorkspaceRead)
	if err != nil || !isDatabaseRowPageRecord(authorization.Page) {
		return authorization, err
	}
	// A template's body reads as its database's page, as the template editor
	// opens it (2026-11-26: a file in a template's body opened for no one,
	// its uploader neither — a template is no row —, and a copy into another
	// workspace couldn't take it).
	if isDatabaseTemplatePageRecord(authorization.Page) {
		return authorizeDatabaseTemplateBody(app, principalID, pageID, pageAccessRoleView)
	}
	row, err := loadDatabaseRowPageAuthority(app, pageID)
	if errors.Is(err, errDatabaseRowPageNotFound) {
		return pageAuthorization{}, permissionDenied()
	}
	if err != nil {
		return pageAuthorization{}, err
	}
	pending, err := notionDatabaseRowPageDeletionPending(app, row)
	if err != nil {
		return pageAuthorization{}, err
	}
	if pending {
		return pageAuthorization{}, permissionDenied()
	}
	return authorizeDatabaseRowPageRecord(app, principalID, row, pageAccessRoleView)
}

func referencedProductFileReadPage(reference readableProductFileReference, wide bool) string {
	switch reference.Kind {
	case productFileReferenceOwnerBlockTrash, productFileReferenceOwnerTemplate:
		if wide {
			return reference.PageID
		}
	case productFileReferenceOwnerPageHistory:
		// To one who may read the page's versions alone, a guest too. A file
		// they only name (productFileReferenceOwnerPageHistoryNamed) opens to
		// nobody by it.
		return reference.PageID
	case productFileReferenceOwnerBlock, productFileReferenceOwnerPageIcon, productFileReferenceOwnerPageCover,
		productFileReferenceOwnerDataSourceIcon, productFileReferenceOwnerDataSourceCover,
		productFileReferenceOwnerDatabaseView, productFileReferenceOwnerDatabaseProperty:
		return reference.PageID
	case productFileReferenceOwnerRow, productFileReferenceOwnerDatabaseRowPageIcon:
		return reference.OwnerID
	case productFileReferenceOwnerComment:
		if reference.TargetKind == commentTargetDatabaseRow {
			return reference.TargetID
		}
		if reference.TargetKind == commentTargetPage {
			return reference.PageID
		}
	}
	return ""
}

// productFileReferenceShownPageSQL names the page the reference aliased
// shows its file on, as referencedProductFileReadPage reads it wide: a
// database item's value or icon on the item, a comment on a database item on
// the item, anything else — a block, its trash or its history, a template's
// body, an icon or a cover — on the page the reference names.
func productFileReferenceShownPageSQL(alias string) string {
	return `(CASE WHEN ` + alias + `.[[owner_kind]] IN ('` + productFileReferenceOwnerRow + `','` +
		productFileReferenceOwnerDatabaseRowPageIcon + `') THEN ` + alias + `.[[owner_id]]
		WHEN ` + alias + `.[[owner_kind]] = '` + productFileReferenceOwnerComment + `' THEN COALESCE(
			(SELECT [[shown_comment]].[[target_id]] FROM {{leafen_comments}} [[shown_comment]]
				WHERE [[shown_comment]].[[id]] = ` + alias + `.[[owner_id]]
					AND [[shown_comment]].[[target_kind]] = '` + commentTargetDatabaseRow + `'), ` + alias + `.[[page_id]])
		ELSE ` + alias + `.[[page_id]] END)`
}
