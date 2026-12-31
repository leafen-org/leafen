package app

import (
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var (
	errCommentInvalid          = errors.New(errorCodeCommentInvalid)
	errCommentParentScope      = errors.New(errorCodeCommentParentScope)
	errCommentBlockScope       = errors.New(errorCodeCommentBlockScope)
	errCommentNotFound         = errors.New(errorCodeCommentNotFound)
	errCommentIDConflict       = errors.New(errorCodeCommentIdConflict)
	errCommentRequestConflict  = errors.New(errorCodeCommentRequestConflict)
	errCommentRevisionConflict = errors.New(errorCodeCommentRevisionConflict)
	errCommentSnapshotChanged  = errors.New(errorCodeCommentSnapshotChanged)
	errCommentDeleteBusy       = errors.New(errorCodeCommentDeleteBusy)
	errCommentFailed           = errors.New(errorCodeCommentFailed)
	// A reply whose discussion was deleted after the screen that wrote it
	// read the discussion: the app's route answers it as the discussion gone
	// (comment_routes.go), and the public API and MCP as the parent they
	// already refuse.
	errCommentParentGone = errors.Join(errCommentParentScope, errCommentNotFound)
)

type commentAuthorization struct {
	Page   pageAuthorization
	Target nativeCommentTarget
}

type nativeCommentTarget struct {
	Kind          string
	ID            string
	StoragePageID string
}

func nativePageCommentTarget(pageID string) nativeCommentTarget {
	return nativeCommentTarget{Kind: commentTargetPage, ID: pageID, StoragePageID: pageID}
}

func authorizeDatabaseRowCommentTarget(
	app core.App,
	actorID, rowID string,
	requirement permissionRequirement,
) (commentAuthorization, databaseRowPageAuthority, error) {
	// A template takes comments in its window as a page does
	// (database_template_row_page.go). The page of a data source in the
	// trash shows its comments as a page in the trash does, which change
	// once it is restored.
	row, sourceInTrash, err := authorizeDatabaseRowPageRead(app, actorID, strings.TrimSpace(rowID))
	if err == nil && sourceInTrash && requirement != permissionWorkspaceRead {
		err = errDatabaseRowPageNotFound
	}
	// Read alone, an item takes no comment or suggestion of the person's, held
	// for a while or not: that is their refusal, not that the item isn't there.
	if requirement != permissionWorkspaceRead && pageAccessHeld(err) != "" &&
		roleApartFromHold(app, actorID, strings.TrimSpace(rowID)) == pageAccessRoleView {
		return commentAuthorization{}, databaseRowPageAuthority{}, permissionDenied()
	}
	if err != nil {
		return commentAuthorization{}, databaseRowPageAuthority{}, err
	}
	pending, err := notionDatabaseRowPageDeletionPending(app, row)
	if err != nil {
		return commentAuthorization{}, databaseRowPageAuthority{}, err
	}
	if pending {
		return commentAuthorization{}, databaseRowPageAuthority{}, errDatabaseRowPageNotFound
	}
	page, err := authorizeDatabaseRowComments(app, actorID, row, sourceInTrash, requirement)
	if err != nil {
		return commentAuthorization{}, databaseRowPageAuthority{}, err
	}
	if page.Page.Workspace.WorkspaceID != row.WorkspaceID ||
		page.Page.Workspace.OwnerID != row.OwnerID {
		return commentAuthorization{}, databaseRowPageAuthority{}, errDatabaseRowPageNotFound
	}
	return commentAuthorization{
		Page: page.Page,
		Target: nativeCommentTarget{
			Kind: commentTargetDatabaseRow, ID: row.RowID, StoragePageID: row.ContainerPageID,
		},
	}, row, nil
}

// authorizeDatabaseRowComments authorizes comment work on a database page: by
// the page holding its database, or by a share of its own. One that opens
// apart from its database (database_rows_apart.go) takes comments by its own
// role alone, whatever the database gives; in the trash with its data source
// it opens by the page holding the database, as any item there.
func authorizeDatabaseRowComments(
	app core.App, actorID string, row databaseRowPageAuthority, sourceInTrash bool, requirement permissionRequirement,
) (commentAuthorization, error) {
	if !sourceInTrash {
		apart, err := databaseRowsApart(app, []string{row.RowID})
		if err != nil {
			return commentAuthorization{}, err
		}
		if len(apart) > 0 {
			return authorizeDatabaseRowCommentGrant(app, actorID, row, requirement)
		}
	}
	page, err := authorizeCommentPage(app, actorID, row.ContainerPageID, requirement, "")
	if isPermissionDenied(err) {
		// A database page shared on its own takes comments by its share.
		return authorizeDatabaseRowCommentGrant(app, actorID, row, requirement)
	}
	return page, err
}

// unreadableCommentRow is why the person can't read a database page whose
// comments or suggestions they change, which its roads answer as missing; nil
// for one they read, and for one held for a while, which the change's own
// decision refuses by what they may do there.
func unreadableCommentRow(app core.App, actorID, rowID string) error {
	_, _, err := authorizeDatabaseRowCommentTarget(app, actorID, rowID, permissionWorkspaceRead)
	if pageAccessHeld(err) != "" {
		return nil
	}
	return err
}

// authorizeDatabaseRowCommentGrant authorizes comment work on a database
// page by its own share: reading needs view, writing needs comment.
func authorizeDatabaseRowCommentGrant(
	app core.App, actorID string, row databaseRowPageAuthority, requirement permissionRequirement,
) (commentAuthorization, error) {
	minimum := pageAccessRoleView
	if requirement != permissionWorkspaceRead {
		minimum = pageAccessRoleComment
	}
	grant, err := authorizeDatabaseRowPageGrant(app, actorID, row, minimum)
	if err != nil {
		return commentAuthorization{}, err
	}
	grant.Page, err = findRecordRemembered(app, pagesCollection, row.ContainerPageID)
	if errors.Is(err, sql.ErrNoRows) {
		return commentAuthorization{}, permissionDenied()
	}
	if err != nil {
		return commentAuthorization{}, err
	}
	if err := refuseCommentsDuringDeletion(app, row.ContainerPageID, ""); err != nil {
		return commentAuthorization{}, err
	}
	return commentAuthorization{Page: grant, Target: nativePageCommentTarget(row.ContainerPageID)}, nil
}

func validCommentIdentifier(value string) bool {
	return value != "" && value == strings.TrimSpace(value) &&
		len([]rune(value)) <= commentIdentifierRunes
}

// validCommentBlockIdentifier is validCommentIdentifier for a block's ID,
// which in an item copied from copies runs longer (graphBlockIDField).
func validCommentBlockIdentifier(value string) bool {
	return value != "" && value == strings.TrimSpace(value) &&
		len([]rune(value)) <= commentBlockIdentifierRunes
}

func authorizeCommentPage(
	app core.App,
	actorID, pageID string,
	requirement permissionRequirement,
	allowedDeletionJobID string,
) (commentAuthorization, error) {
	if !validCommentIdentifier(pageID) {
		return commentAuthorization{}, permissionDenied()
	}
	minimumRole := pageAccessRoleView
	if requirement != permissionWorkspaceRead {
		minimumRole = pageAccessRoleComment
	}
	page, err := decidedBesideHeldDatabase(app, pageID, func(app core.App) (pageAuthorization, error) {
		return authorizePageAccessRole(app, actorID, pageID, minimumRole)
	})
	if err != nil {
		return commentAuthorization{}, err
	}
	if err := refuseCommentsDuringDeletion(app, pageID, allowedDeletionJobID); err != nil {
		return commentAuthorization{}, err
	}
	return commentAuthorization{Page: page, Target: nativePageCommentTarget(pageID)}, nil
}

// refuseCommentsDuringDeletion refuses comment work on a page whose
// comments are being deleted, but for that deletion's own job.
func refuseCommentsDuringDeletion(app core.App, pageID, allowedDeletionJobID string) error {
	var pending int
	err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_comment_deletion_jobs}}
		WHERE [[page_id]]={:pageId} AND [[status]]={:pending} AND [[id]] != {:allowed}
	`).Bind(dbx.Params{
		"pageId": pageID, "pending": commentDeletionStatusPending, "allowed": allowedDeletionJobID,
	}).Row(&pending)
	if err != nil {
		return err
	}
	if pending != 0 {
		return errCommentDeleteBusy
	}
	return nil
}

// validateCommentAnchor checks where a new comment stands — a block it is
// sent with on its page, a thread it replies in on its page — and puts a
// reply where its thread's first comment stands (comment_reply_place.go). A
// reply's own block isn't asked after, as the screen sends none: a thread
// whose block a line join took away, its words standing in the line above,
// took the screen's replies, while the public API, sending the thread's
// block with one, heard "The block isn't on this page." (2026-12-02).
// A reply whose parent comment was deleted since its writer read it goes
// where its discussion now is (commentParentNow).
func validateCommentAnchor(
	app core.App,
	authorization commentAuthorization,
	blockID, parentID *string,
) error {
	if *blockID != "" && *parentID == "" {
		if !validCommentBlockIdentifier(*blockID) {
			return errCommentBlockScope
		}
		// A database page's blocks are its page's, under the row's ID.
		var count int
		err := app.DB().NewQuery(`
			SELECT COUNT(*) FROM {{leafen_blocks}}
			WHERE [[id]]={:id} AND [[workspace_id]]={:workspaceId} AND [[page_id]]={:targetId}
		`).Bind(dbx.Params{
			"id": *blockID, "workspaceId": authorization.Page.Workspace.WorkspaceID,
			"targetId": authorization.Target.ID,
		}).Row(&count)
		if err != nil {
			return err
		}
		if count != 1 {
			return errCommentBlockScope
		}
	}
	if *parentID == "" {
		return nil
	}
	if !validCommentIdentifier(*parentID) {
		return errCommentParentScope
	}
	var parent struct {
		WorkspaceID string `db:"workspace_id"`
		TargetKind  string `db:"target_kind"`
		TargetID    string `db:"target_id"`
		BlockID     string `db:"block_id"`
	}
	err := app.DB().NewQuery(`
		SELECT [[workspace_id]],[[target_kind]],[[target_id]],[[block_id]]
		FROM {{leafen_comments}} WHERE [[id]]={:id}
	`).Bind(dbx.Params{"id": *parentID}).One(&parent)
	if errors.Is(err, sql.ErrNoRows) {
		now, err := commentParentNow(app, authorization, *parentID)
		if err != nil {
			return err
		}
		*parentID = now
		return validateCommentAnchor(app, authorization, blockID, parentID)
	}
	if err != nil {
		return err
	}
	if parent.WorkspaceID != authorization.Page.Workspace.WorkspaceID ||
		parent.TargetKind != authorization.Target.Kind || parent.TargetID != authorization.Target.ID {
		return errCommentParentScope
	}
	if err := refuseClosedComment(app, authorization.Page.Workspace.PrincipalID, *parentID); errors.Is(err, errCommentNotFound) {
		return errCommentParentScope
	} else if err != nil {
		return err
	}
	*blockID = parent.BlockID
	return nil
}

// Who may change what of a comment: its words and its files are its
// writer's alone — no one else is offered its edit or taking a file out of
// another's comment; resolving or reopening its discussion is its
// writer's or one's who may edit the page; deleting it is its writer's or the
// workspace owner's at any role that may comment there — a member with full
// access, the page's maker too, can't delete another's. The comment's screens
// offer the same (web/src/components/comments/commentPermissions.ts).

// authorizeCommentChange answers an edit of a comment: its words and files
// for its writer alone, its resolved state also for one who may edit the page.
func authorizeCommentChange(
	authorization commentAuthorization, actorID, authorID string, input commentUpdateInput,
) error {
	if len(input.Body) != 0 && actorID != authorID {
		return permissionDenied()
	}
	if input.Resolved != nil {
		return authorizeCommentResolve(authorization, actorID, authorID)
	}
	return nil
}

func authorizeCommentResolve(
	authorization commentAuthorization,
	actorID, authorID string,
) error {
	if actorID == authorID || authorization.Page.AccessRole >= pageAccessRoleEdit {
		return nil
	}
	return permissionDenied()
}

func authorizeCommentDeletion(
	authorization commentAuthorization,
	actorID, authorID string,
) error {
	if actorID == authorID || authorization.Page.Workspace.Role == workspaceRoleOwner {
		return nil
	}
	return permissionDenied()
}
