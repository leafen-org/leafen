package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A published site's "복제": a visitor signed in to this server copies the
// page they are on, with the pages under it that the site shows, into the
// private pages of a workspace of theirs, where the site lets visitors
// duplicate it ("템플릿으로 복제", on by default); at a database published
// alone, the database alone (public_database_duplicate.go). The copy reads its pages
// through the site's link, not the workspace the visitor is outside of: the
// site must stay published and letting them duplicate while it runs, and the
// copy takes what the site shows alone, whoever makes it
// (page_duplication_site_reader.go).

const publicPageDuplicatePath = "/public/sites/{slug}/duplicate"

type publicPageDuplicateInput struct {
	RequestID   string `json:"requestId"`
	PageID      string `json:"pageId"`
	WorkspaceID string `json:"workspaceId"`
}

func registerPublicPageDuplicateRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+publicPageDuplicatePath, startPublicPageDuplicate).Bind(requestBodyLimit(pageDuplicationMaxBodyBytes))
}

func startPublicPageDuplicate(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	slug := strings.TrimSpace(event.Request.PathValue("slug"))
	input := publicPageDuplicateInput{}
	if err := event.BindBody(&input); err != nil {
		return pageDuplicationError(event, bodyRefusal(errPageDuplicationInvalid, "page duplication", err), "bind")
	}
	input.RequestID, input.PageID, input.WorkspaceID = strings.TrimSpace(input.RequestID), strings.TrimSpace(input.PageID), strings.TrimSpace(input.WorkspaceID)
	if slug == "" || input.RequestID == "" || input.PageID == "" || input.WorkspaceID == "" ||
		len([]rune(input.RequestID)) > maxPageDuplicationRequestIDRunes ||
		len(input.PageID) > maxWorkspacePermissionIdentifierLength || len(input.WorkspaceID) > maxWorkspacePermissionIdentifierLength {
		return pageDuplicationError(event, refuse(errPageDuplicationInvalid, "%s", firstNonempty(
			newIDProblem("requestId", input.RequestID, maxPageDuplicationRequestIDRunes),
			identifierFieldProblem("pageId", input.PageID, maxWorkspacePermissionIdentifierLength, true),
			identifierFieldProblem("workspaceId", input.WorkspaceID, maxWorkspacePermissionIdentifierLength, true), queryPathProblem)), "validate")
	}
	authority, err := authorizePublicSiteDuplicate(event.App, slug, input.PageID, time.Now().UTC())
	if errors.Is(err, errPublicVisibilityNotFound) {
		return pageDuplicationError(event, publicSiteDuplicateMissing(slug), "site")
	}
	if err != nil {
		return pageDuplicationError(event, err, "site")
	}
	admission, err := admitPageDuplicationWith(event.App, pageDuplicationFromApp, user.Id, input.PageID, pageDuplicationInput{
		RequestID: input.RequestID, DestinationWorkspaceID: input.WorkspaceID,
	}, "", authority.AuthorityID, "", false, 0)
	if errors.Is(err, errPageDuplicationNotFound) {
		// The site doesn't let its visitors duplicate the page (publicPageDuplicationOpen).
		err = errors.Join(err, publicSiteDuplicateMissing(slug))
	}
	if err != nil {
		return pageDuplicationError(event, err, "admit")
	}
	response, err := pageDuplicationResponseForJob(admission.Job, admission.Duplicate)
	if err != nil {
		return pageDuplicationError(event, err, "response")
	}
	if runner, ok := event.App.Store().Get(durableJobRunnerStoreKey).(*durableJobRunner); ok {
		runner.notify()
	}
	status := http.StatusAccepted
	if response.Status == pageDuplicationStatusCompleted || response.Status == pageDuplicationStatusFailed {
		status = http.StatusOK
	}
	return event.JSON(status, response)
}

// publicPageDuplicationSource is the page a visitor copies and its workspace,
// read through the site's link: published, letting visitors duplicate it,
// and showing the page.
func publicPageDuplicationSource(app core.App, linkID, pageID string) (pageAuthorization, workspaceAuthorization, error) {
	if err := publicPageDuplicationOpen(app, linkID, pageID); err != nil {
		return pageAuthorization{}, workspaceAuthorization{}, err
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return pageAuthorization{}, workspaceAuthorization{}, errors.Join(errPageDuplicationNotFound, err)
	}
	workspace, err := app.FindRecordById(workspacesCollection, page.GetString("workspace"))
	if err != nil || workspace.GetString("deletion_job_id") != "" || page.GetString("owner") != workspace.GetString("owner") {
		return pageAuthorization{}, workspaceAuthorization{}, errors.Join(errPageDuplicationNotFound, err)
	}
	authority := workspaceAuthorization{
		Workspace: workspace, WorkspaceID: workspace.Id, OwnerID: workspace.GetString("owner"),
		WorkspaceOwnerID: workspacePermissionOwnerID(workspace),
		Organization:     organizationAuthorization{OrganizationID: workspace.GetString("organization"), OwnerID: workspace.GetString("owner")},
	}
	return pageAuthorization{Workspace: authority, Page: page, AccessRole: pageAccessRoleView}, authority, nil
}

// publicPageDuplicationOpen fails unless the link's site is published, lets
// its visitors duplicate it and shows the page: its root, or the database
// its root holds published alone (public_database_duplicate.go), or a page
// its graph shows.
func publicPageDuplicationOpen(app core.App, linkID, pageID string) error {
	var open int
	err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_public_sites}} [[site]]
		JOIN {{leafen_public_share_links}} [[link]] ON [[link]].[[id]] = [[site]].[[share_link_id]]
		WHERE [[link]].[[id]] = {:link} AND [[link]].[[enabled]] = 1 AND [[site]].[[published]] = 1
			AND [[site]].[[allow_duplicate]] = 1
			AND ([[link]].[[root_page_id]] = {:page} OR EXISTS (
				SELECT 1 FROM {{leafen_public_share_graph_memberships}} [[member]]
				WHERE [[member]].[[share_link_id]] = [[link]].[[id]] AND [[member]].[[page_id]] = {:page}
					AND [[member]].[[state]] = 'complete' AND ` + publicGraphMemberShownSQL("[[member]]", "[[link]]") + `))
	`).Bind(dbx.Params{"link": linkID, "page": pageID}).Row(&open)
	if errors.Is(err, sql.ErrNoRows) || err == nil && open == 0 {
		return errPageDuplicationNotFound
	}
	if err != nil {
		return err
	}
	// Up, the site shows nothing all the same while its page is in the trash,
	// publishing is turned off, or the database it publishes alone is gone.
	sites, err := loadPublicSiteAuthorities(app, `[[link]].[[id]] = {:link}`, dbx.Params{"link": linkID})
	if err != nil {
		return err
	}
	if len(sites) != 1 {
		return errPageDuplicationNotFound
	}
	if _, err := authorizePublicVisibilityPages(app, sites[0], nil); errors.Is(err, errPublicVisibilityNotFound) {
		return errPageDuplicationNotFound
	} else if err != nil {
		return err
	}
	if trashed, err := loadPageTrashEffects(app, []string{pageID}); err != nil {
		return err
	} else if len(trashed) > 0 {
		return errPageDuplicationNotFound
	}
	return nil
}

// publicPageDuplicationChildSQL keeps a visitor's copy to the pages the site
// shows; empty for a copy within the visitor's own workspaces.
func publicPageDuplicationChildSQL(job storedPageDuplicationJob) (string, dbx.Params) {
	if job.SourcePublicLinkID == "" {
		return "", dbx.Params{}
	}
	return ` AND EXISTS (SELECT 1 FROM {{leafen_public_share_graph_memberships}} [[public_member]]
			WHERE [[public_member]].[[share_link_id]] = {:publicLinkId} AND [[public_member]].[[page_id]] = [[id]]
				AND [[public_member]].[[state]] = 'complete')`, dbx.Params{"publicLinkId": job.SourcePublicLinkID}
}

// sourceReadable checks the person may still read the pages the copy reads:
// for a visitor's copy, the site still lets them; for any other, the page it
// copies, which may be closed to them while the copy runs
// (page_duplication_closed.go).
func (job storedPageDuplicationJob) sourceReadable(app core.App) error {
	if job.SourcePublicLinkID != "" {
		if err := publicPageDuplicationOpen(app, job.SourcePublicLinkID, job.SourceRootPageID); err != nil {
			return refusedUnlessStorage(errPageDuplicationConflict, err)
		}
		return nil
	}
	// A guest reads it by its shares (page_duplication_guest.go).
	left, err := copyUnreadablePages(app, job.ActorID, job.sourceWorkspace(), []string{job.SourceRootPageID})
	if err != nil {
		return err
	}
	if len(left) > 0 {
		return errPageDuplicationConflict
	}
	return nil
}
