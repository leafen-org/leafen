package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's link blocks point at a page, a database or a comment. The editor
// asks what each target is for the person reading: the page that holds it,
// its current title and icon and whether it is in the trash, or that it
// cannot open, when the target is out of their reach or gone. Nothing about
// a target the person cannot open is returned but that.

const maxPageLinkTargets = 64

type pageLinkTargetRequest struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type pageLinkTarget struct {
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	Available bool   `json:"available"`
	// Copying says the target is a page of a copy not yet made, which shows
	// when it is.
	Copying bool `json:"copying,omitzero"`
	// InTrash says the page holding the target is in the trash: it still
	// opens, under the trash's banner, and the link says so ("휴지통에 있음").
	InTrash bool `json:"inTrash,omitzero"`
	// Archived says a page is archived, itself or with a page above it its
	// reader opens too (page_name_archive.go).
	Archived bool   `json:"archived,omitzero"`
	PageID   string `json:"pageId,omitempty"`
	BlockID  string `json:"blockId,omitempty"`
	Title    string `json:"title,omitempty"`
	Icon     string `json:"icon,omitempty"`
	IconType string `json:"iconType,omitempty"`
	// SourceTitles name a database without a name of several sources
	// (database_container_name.go).
	SourceTitles []databaseSourceTitle `json:"sourceTitles,omitempty"`
	// HasContent says a page's body holds anything: a link to a page the
	// reader's list doesn't hold, a database's page, draws the empty or the
	// lined document by it. zero kept: a
	// false draws the empty document, which a link that says nothing doesn't.
	HasContent bool `json:"hasContent,omitempty"`
	// A page's verification: a link to a verified page the reader's list
	// doesn't hold, a database's, draws its blue mark after its name
	// (page_name_verification.go).
	pageNameVerification
	// The comment a link to one opens, as its reader reads it, and who wrote
	// it (comment_page_links.go).
	Comment       *commentRecord        `json:"comment,omitempty"`
	ActorProfiles []commentActorProfile `json:"actorProfiles,omitempty"`
}

func registerPageLinkTargetRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+"/pages/{id}/link-targets", readPageLinkTargets)
}

func readPageLinkTargets(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := struct {
		Targets []pageLinkTargetRequest `json:"targets"`
	}{}
	if err := event.BindBody(&input); err != nil || len(input.Targets) == 0 || len(input.Targets) > maxPageLinkTargets {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the link targets.",
			firstNonempty(requestBodyProblem("list of link targets", err), workspaceImportListProblem("targets", len(input.Targets), maxPageLinkTargets))))
	}
	pageID := strings.TrimSpace(event.Request.PathValue("id"))
	current, err := authorizePage(event.App, user.Id, pageID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.")
	}
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeGraphReadFailed,
			"Couldn't read the link targets.", "page_link_targets", "authorize", errorCodeGraphReadFailed, err)
	}
	targets := make([]pageLinkTarget, 0, len(input.Targets))
	for index, request := range input.Targets {
		request.ID = strings.TrimSpace(request.ID)
		if request.ID == "" || len(request.ID) > maxWorkspacePermissionIdentifierLength {
			return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the link targets.",
				identifierFieldProblem(fmt.Sprintf("targets[%d].id", index), request.ID, maxWorkspacePermissionIdentifierLength, true)))
		}
		var target pageLinkTarget
		switch request.Kind {
		case "page":
			target, err = resolvePageLinkPage(event.App, user.Id, current, request.ID)
		case "database":
			target, err = resolvePageLinkDatabase(event.App, user.Id, current, request.ID)
		case "comment":
			target, err = resolvePageLinkComment(event.App, user.Id, current, request.ID)
		default:
			return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the link targets.",
				fmt.Sprintf("targets[%d].kind is page, database or comment, not %.80q", index, request.Kind)))
		}
		if err != nil {
			return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeGraphReadFailed,
				"Couldn't read the link targets.", "page_link_targets", "resolve", errorCodeGraphReadFailed, err)
		}
		target.Kind, target.ID = request.Kind, request.ID
		targets = append(targets, target)
	}
	if err := markArchivedPageLinkTargets(event.App, user.Id, targets); err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeGraphReadFailed,
			"Couldn't read the link targets.", "page_link_targets", "archive", errorCodeGraphReadFailed, err)
	}
	return event.JSON(http.StatusOK, map[string]any{"targets": targets})
}

// pageLinkReadable reports whether the person can open a page of the same
// workspace, a workspace page or a database row page, and whether it is in
// the trash.
func pageLinkReadable(app core.App, principalID string, current pageAuthorization, pageID string) (bool, bool, error) {
	opens, row, err := pageLinkOpens(app, principalID, current.Workspace.WorkspaceID, pageID)
	if err != nil || !opens {
		return false, false, err
	}
	if row != nil {
		return true, row.TrashedAt != 0, nil
	}
	trashed, err := pageInTrashPath(app, pageID)
	return err == nil, trashed, err
}

// pageLinkOpens says whether the person can open a page of a workspace, a
// workspace page or a database row page — with the row page's authority
// where it is one —, reading nothing more of it.
func pageLinkOpens(app core.App, principalID, workspaceID, pageID string) (bool, *databaseRowPageAuthority, error) {
	page, err := authorizePage(app, principalID, pageID, permissionWorkspaceRead)
	if err == nil {
		return page.Workspace.WorkspaceID == workspaceID, nil, nil
	}
	if !isPermissionDenied(err) {
		return false, nil, err
	}
	row, err := authorizeDatabaseRowPage(app, principalID, pageID, permissionWorkspaceRead)
	if isPermissionDenied(err) || errors.Is(err, errDatabaseRowPageNotFound) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	return row.WorkspaceID == workspaceID, &row, nil
}

func resolvePageLinkPage(app core.App, principalID string, current pageAuthorization, pageID string) (pageLinkTarget, error) {
	// A link to the page a full-page database left as it turned inline
	// leads to the database.
	place, signpost, err := loadDatabasePagePlace(app, pageID)
	if err != nil {
		return pageLinkTarget{}, err
	}
	if signpost {
		return resolvePageLinkDatabase(app, principalID, current, place.ContainerID)
	}
	readable, trashed, err := pageLinkReadable(app, principalID, current, pageID)
	if err != nil {
		return pageLinkTarget{}, err
	}
	if !readable {
		copying, err := pageDuplicationTargetToCome(app, pageID, current.Workspace.WorkspaceID)
		return pageLinkTarget{Copying: copying}, err
	}
	contents, err := pageContentsByID(app, []string{pageID})
	if err != nil {
		return pageLinkTarget{}, err
	}
	target := pageLinkTarget{Available: true, InTrash: trashed, PageID: pageID, HasContent: contents[pageID]}
	if page, err := app.FindRecordById(pagesCollection, pageID); storageFailure(err) {
		return pageLinkTarget{}, err
	} else if err == nil {
		// Its title as its reader reads it (page_name_mentions.go).
		target.Title, target.Icon, target.IconType = pageTitleAsRead(app, principalID, page), page.GetString("icon"), page.GetString("icon_type")
		target.pageNameVerification = pageNameVerificationOf(page)
		return target, nil
	}
	title := ""
	if err := app.DB().NewQuery(`
		SELECT [[value]] FROM {{leafen_database_row_values}} WHERE [[row_id]] = {:rowId} AND [[type]] = 'title' LIMIT 1
	`).Bind(dbx.Params{"rowId": pageID}).Row(&title); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return pageLinkTarget{}, err
	}
	_ = json.Unmarshal([]byte(title), &target.Title)
	return target, nil
}

// pageLinkDatabasePlace is the page and the block holding a database a link
// names, none for one gone to the trash or not there.
func pageLinkDatabasePlace(app core.App, containerID string) (pageLinkDatabaseHolder, bool, error) {
	container := pageLinkDatabaseHolder{}
	err := app.DB().NewQuery(`
		SELECT [[container]].[[page_id]], [[container]].[[block_id]] FROM {{leafen_database_containers}} AS [[container]]
		WHERE [[container]].[[id]] = {:containerId}
			AND NOT EXISTS (
				SELECT 1 FROM {{leafen_database_container_trash}} AS [[trash]]
				WHERE [[trash]].[[container_id]] = [[container]].[[id]]
			)
	`).Bind(dbx.Params{"containerId": containerID}).One(&container)
	if errors.Is(err, sql.ErrNoRows) {
		return container, false, nil
	}
	return container, err == nil, err
}

type pageLinkDatabaseHolder struct {
	PageID  string `db:"page_id"`
	BlockID string `db:"block_id"`
}

func resolvePageLinkDatabase(app core.App, principalID string, current pageAuthorization, containerID string) (pageLinkTarget, error) {
	container, found, err := pageLinkDatabasePlace(app, containerID)
	if err != nil || !found {
		return pageLinkTarget{}, err
	}
	readable, trashed, err := pageLinkReadable(app, principalID, current, container.PageID)
	if err != nil || !readable {
		return pageLinkTarget{}, err
	}
	target := pageLinkTarget{Available: true, InTrash: trashed, PageID: container.PageID, BlockID: container.BlockID}
	source := struct {
		Icon     string `db:"icon"`
		IconType string `db:"icon_type"`
	}{}
	err = app.DB().NewQuery(`
		SELECT ` + dataSourceIconSQL("[[source]]") + ` AS [[icon]], ` + dataSourceIconTypeSQL("[[source]]") + ` AS [[icon_type]]
		FROM {{leafen_database_container_sources}} AS [[member]]
		JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[member]].[[data_source_id]]
		WHERE [[member]].[[container_id]] = {:containerId}
		ORDER BY [[member]].[[position]], [[member]].[[data_source_id]] LIMIT 1
	`).Bind(dbx.Params{"containerId": containerID}).One(&source)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return pageLinkTarget{}, err
	}
	// Its name as its reader reads it (database_container_name.go).
	titles, sources, err := databaseContainerNamesAsRead(app, readerCloser(app, principalID), []string{containerID})
	if err != nil {
		return pageLinkTarget{}, err
	}
	target.Title, target.SourceTitles, target.Icon, target.IconType = titles[containerID], sources[containerID], source.Icon, source.IconType
	return target, nil
}

// resolvePageLinkComment is the page a comment is on, with the comment its
// address opens there as the person reads it (linkedComment): one they can't
// read there, and one gone with its discussion, is that page alone.
func resolvePageLinkComment(app core.App, principalID string, current pageAuthorization, commentID string) (pageLinkTarget, error) {
	pageID, err := linkedCommentPlace(app, current.Workspace.WorkspaceID, commentID)
	if err != nil || pageID == "" {
		return pageLinkTarget{}, err
	}
	target, err := resolvePageLinkPage(app, principalID, current, pageID)
	if err != nil || !target.Available {
		return target, err
	}
	comment, profiles, err := linkedComment(app, principalID, pageID, commentID)
	if err != nil || comment == nil {
		return target, err
	}
	target.PageID, target.BlockID, target.Comment, target.ActorProfiles = pageID, comment.BlockID, comment, profiles
	return target, nil
}
