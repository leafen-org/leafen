package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A replacement's blocks are named as an append's are
// (workspaceMarkdownOwnedBlocks).
const (
	workspaceMarkdownReplaceBlockPrefix       = "workspace-import-replace-"
	workspaceMarkdownReplaceLegacyBlockPrefix = "workspace-import-replace:"
)

func workspaceMarkdownReplaceBlocks(jobID string) workspaceMarkdownOwnedBlocks {
	return workspaceMarkdownOwnedBlocks{
		prefix: workspaceMarkdownReplacePrefix(jobID),
		legacy: workspaceMarkdownReplaceLegacyBlockPrefix + jobID + ":",
	}
}

type workspaceMarkdownReplaceLease struct {
	JobID        string `db:"job_id"`
	PageID       string `db:"page_id"`
	Owner        string `db:"owner"`
	WorkspaceID  string `db:"workspace_id"`
	PageRevision int    `db:"page_revision"`
	PageCursor   int    `db:"page_cursor"`
	Created      int64  `db:"created"`
}

// workspaceMarkdownReplaceSnapshot is a block of the page as a replacement an
// earlier release began kept it before taking it out (workspace_import_replace_cleanup.go).
type workspaceMarkdownReplaceSnapshot struct {
	BlockID  string `db:"block_id"`
	ParentID string `db:"parent_id"`
	Position string `db:"position"`
	Type     string `db:"type"`
	Content  string `db:"content"`
	Text     string `db:"text"`
	State    string `db:"state"`
}

func (r *durableJobRunner) createWorkspaceMarkdownReplace(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	// Markdown takes the place of a page's body, as a database page's body
	// takes it under its row's permission, while the page takes changes
	// (workspace_import_target_gone.go): asked as an append is.
	authorization, err := admitWorkspaceImportTarget(event.App, user.Id, workspaceID, pageID, "")
	if isPermissionDenied(err) {
		return workspaceImportPageRefused(event, user.Id, pageID, err, "authorize-replace")
	}
	if err != nil {
		return workspaceImportAPIError(event, err, "authorize-replace")
	}
	input := workspaceMarkdownReplaceInput{}
	if err := event.BindBody(&input); err != nil {
		return workspaceImportBodyRefused(event, "Markdown replace request", err)
	}
	input.RequestID = strings.TrimSpace(input.RequestID)
	if problem := firstNonempty(durableRequestIDProblem(input.RequestID), workspaceImportTextProblem("markdown", input.Markdown)); problem != "" {
		return workspaceImportRefused(event, problem)
	}
	return r.admitWorkspaceImport(event, user.Id, workspaceID, workspaceImportAdmission{
		Input: workspaceImportInput{
			RequestID: input.RequestID, Format: workspaceImportFormatMarkdown,
			Title: authorization.Page.GetString("title"), Markdown: input.Markdown,
		},
		TargetPageID:   pageID,
		Replace:        true,
		TargetRevision: authorization.Page.GetInt("revision"),
		TargetCursor:   authorization.Page.GetInt("cursor"),
	})
}

func workspaceMarkdownReplaceRequestHash(workspaceID, pageID, markdown string) string {
	digest := sha256.Sum256([]byte(strings.Join(
		[]string{"markdown-replace-v1", workspaceID, pageID, markdown}, "\x00",
	)))
	return hex.EncodeToString(digest[:])
}

func workspaceMarkdownReplacePrefix(jobID string) string {
	return workspaceMarkdownReplaceBlockPrefix + jobID + "-"
}

// workspaceMarkdownReplaceLeaseHeldSQL holds for a replacement's hold on
// its page (the lease row aliased) while its import is under way: however
// the import ends, its hold goes with it, a row left behind by an end that
// didn't take it out included (workspace_import_failure.go).
func workspaceMarkdownReplaceLeaseHeldSQL(lease string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_jobs}} AS [[lease_job]]
		WHERE [[lease_job]].[[id]] = ` + lease + `.[[job_id]] AND [[lease_job]].[[status]] = 'queued')`
}

func workspaceMarkdownReplacePageLeased(app core.App, pageID, allowedJobID string) (bool, error) {
	var jobID string
	err := app.DB().NewQuery(`
		SELECT [[lease]].[[job_id]] FROM {{leafen_workspace_import_replace_leases}} AS [[lease]]
		WHERE [[lease]].[[page_id]] = {:pageId} AND ` + workspaceMarkdownReplaceLeaseHeldSQL("[[lease]]") + `
	`).Bind(dbx.Params{"pageId": pageID}).Row(&jobID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return jobID != allowedJobID, nil
}

// refuseWhileWorkspaceMarkdownReplaces refuses a change to a page whose
// content a replace other than allowedJobID holds.
func refuseWhileWorkspaceMarkdownReplaces(app core.App, pageID, allowedJobID string) error {
	leased, err := workspaceMarkdownReplacePageLeased(app, pageID, allowedJobID)
	if err != nil {
		return err
	}
	if leased {
		return refusalOnPage(pageReplacingError(), pageID)
	}
	return nil
}

func insertWorkspaceMarkdownReplaceLease(
	app core.App,
	jobID string,
	authorization pageAuthorization,
	created int64,
) error {
	// A hold its ended import left behind holds nothing.
	if _, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_workspace_import_replace_leases}} AS [[lease]]
		WHERE [[lease]].[[page_id]] = {:pageId} AND NOT ` + workspaceMarkdownReplaceLeaseHeldSQL("[[lease]]") + `
	`).Bind(dbx.Params{"pageId": authorization.Page.Id}).Execute(); err != nil {
		return err
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_import_replace_leases}}
			([[job_id]], [[page_id]], [[owner]], [[workspace_id]], [[page_revision]], [[page_cursor]], [[created]])
		VALUES
			({:jobId}, {:pageId}, {:owner}, {:workspaceId}, {:revision}, {:cursor}, {:created})
	`).Bind(dbx.Params{
		"jobId": jobID, "pageId": authorization.Page.Id,
		"owner": authorization.Workspace.OwnerID, "workspaceId": authorization.Workspace.WorkspaceID,
		"revision": authorization.Page.GetInt("revision"), "cursor": authorization.Page.GetInt("cursor"),
		"created": created,
	}).Execute()
	return err
}

// authorizeWorkspaceMarkdownReplace admits a replacement's turn while its
// page takes changes; its cleanup puts the page back even in the trash
// (workspace_import_target_gone.go).
func authorizeWorkspaceMarkdownReplace(
	app core.App,
	job storedJob,
) (pageAuthorization, workspaceMarkdownReplaceLease, error) {
	authorization, lease, err := authorizeWorkspaceMarkdownReplaceAs(app, job, personAccessSubject(job.Owner))
	if lease.JobID != "" {
		if gone := workspaceImportTargetGone(app, job.PageID); gone != nil {
			return pageAuthorization{}, lease, gone
		}
	}
	return authorization, lease, err
}

// loadWorkspaceMarkdownReplaceLease is the hold a replacement keeps on its
// page, as the job names it.
func loadWorkspaceMarkdownReplaceLease(app core.App, job storedJob) (workspaceMarkdownReplaceLease, error) {
	lease := workspaceMarkdownReplaceLease{}
	if err := app.DB().NewQuery(`
		SELECT [[job_id]], [[page_id]], [[owner]], [[workspace_id]], [[page_revision]], [[page_cursor]], [[created]]
		FROM {{leafen_workspace_import_replace_leases}} WHERE [[job_id]] = {:jobId}
	`).Bind(dbx.Params{"jobId": job.ID}).One(&lease); err != nil {
		return lease, err
	}
	if lease.PageID != job.PageID || lease.WorkspaceID != job.WorkspaceID {
		return lease, workspaceImportStateErrorAt("replace-lease-identity")
	}
	return lease, nil
}

func authorizeWorkspaceMarkdownReplaceAs(
	app core.App,
	job storedJob,
	subject pageAccessSubject,
) (pageAuthorization, workspaceMarkdownReplaceLease, error) {
	lease, err := loadWorkspaceMarkdownReplaceLease(app, job)
	if err != nil {
		return pageAuthorization{}, lease, err
	}
	authorization, err := subject.authorizePageBody(app, job.PageID, permissionWorkspaceWrite)
	if err != nil || authorization.Workspace.WorkspaceID != job.WorkspaceID ||
		authorization.Workspace.OwnerID != lease.Owner ||
		authorization.Page.GetInt("revision") != lease.PageRevision ||
		authorization.Page.GetInt("cursor") != lease.PageCursor {
		if err != nil {
			return pageAuthorization{}, lease, err
		}
		return pageAuthorization{}, lease, workspaceImportTargetNotFreshError(nil, "replace-target-fence")
	}
	return authorization, lease, nil
}

// authorizeWorkspaceMarkdownReplaceCleanup admits a cleanup's turn that
// changes the page, as the system (workspace_import_cleanup_subject.go),
// while the page is as the replacement's hold found it.
func authorizeWorkspaceMarkdownReplaceCleanup(
	app core.App,
	job storedJob,
) (pageAuthorization, workspaceMarkdownReplaceLease, error) {
	system, err := workspaceImportCleanupSubject(app, job.WorkspaceID)
	if err != nil {
		return pageAuthorization{}, workspaceMarkdownReplaceLease{}, err
	}
	return authorizeWorkspaceMarkdownReplaceAs(app, job, system)
}

func workspaceMarkdownReplaceAuthorization(job storedJob) func(core.App) (pageAuthorization, error) {
	return func(txApp core.App) (pageAuthorization, error) {
		authorization, _, err := authorizeWorkspaceMarkdownReplace(txApp, job)
		return authorization, err
	}
}

func workspaceMarkdownReplaceCleanupAuthorization(job storedJob) func(core.App) (pageAuthorization, error) {
	return func(txApp core.App) (pageAuthorization, error) {
		authorization, _, err := authorizeWorkspaceMarkdownReplaceCleanup(txApp, job)
		return authorization, err
	}
}

func workspaceMarkdownReplaceMutationHooks(
	job storedJob,
	operations []graphOperation,
) (contentGraphMutationHooks, error) {
	canonical, err := json.Marshal(operations)
	if err != nil {
		return contentGraphMutationHooks{}, err
	}
	digest := sha256.Sum256(canonical)
	return contentGraphMutationHooks{
		Authorize:                   workspaceMarkdownReplaceAuthorization(job),
		WorkspaceImportReplaceJobID: job.ID,
		AllowTrashedPage:            true,
		ResolveRequestHash: func(core.App, pageAuthorization, *crdt.Doc) (string, error) {
			return hex.EncodeToString(digest[:]), nil
		},
	}, nil
}
