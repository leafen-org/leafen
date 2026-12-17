package app

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const workspaceCSVMergeTargetsMaxQuery = 128

func registerWorkspaceCSVMergeRoutes(event *core.ServeEvent, jobs *durableJobRunner) {
	event.Router.GET(apiRoot+workspaceCSVMergeTargetsListPath, listWorkspaceCSVMergeTargets)
	event.Router.GET(apiRoot+workspaceCSVMergeTargetReadPath, readWorkspaceCSVMergeTarget)
	event.Router.POST(
		apiRoot+workspaceCSVMergeCreatePath,
		jobs.createWorkspaceCSVMerge,
	).Bind(requestBodyLimit(workspaceImportRequestBytes))
}

// listWorkspaceCSVMergeTargets are the databases a CSV's rows can join, and
// a file window's files: the workspace's databases the user may add rows to
// (database_added_rows.go — People never), most recently changed first, by
// title or on one page — a guest's alike, those shared with them to edit, by
// the one judgment each is admitted by (admitWorkspaceImportTarget), as
// Notion's guest's file windows list them, read on past the databases they
// may not add rows to (readWorkspaceCSVMergeTargets). Databases a CSV
// import made have no database block, so they are listed from their sources.
// workspaceCSVMergeTargetsProblem is why the databases a file may go into
// can't be listed as asked.
func workspaceCSVMergeTargetsProblem(query, pageID string, cursorOK bool) string {
	if !cursorOK {
		return queryCursorProblem
	}
	return firstNonempty(textFieldProblem("q", query, workspaceCSVMergeTargetsMaxQuery, false),
		identifierFieldProblem("pageId", pageID, maxGraphIdentifierLength, false), queryPathProblem)
}

func listWorkspaceCSVMergeTargets(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	values := event.Request.URL.Query()
	query := strings.TrimSpace(values.Get("q"))
	pageID := strings.TrimSpace(values.Get("pageId"))
	afterUpdated, afterID, cursorOK := parseWorkspaceCSVMergeTargetsCursor(strings.TrimSpace(values.Get("cursor")))
	if workspaceID == "" || utf8.RuneCountInString(query) > workspaceCSVMergeTargetsMaxQuery ||
		len(pageID) > maxGraphIdentifierLength || !cursorOK {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceImportInvalid, refusalMessage("Check the database search.",
			workspaceCSVMergeTargetsProblem(query, pageID, cursorOK)))
	}
	workspace, err := authorizeWorkspaceReader(event.App, user.Id, workspaceID)
	if isPermissionDenied(err) {
		return apiError(event, http.StatusForbidden, errorCodePermissionDenied, "You don't have permission to import.")
	}
	if err != nil {
		return workspaceImportAPIError(event, err, "csv-merge-targets")
	}
	list, err := readWorkspaceCSVMergeTargets(event.App, user.Id, workspace, csvMergeTargetsAsked{
		query: query, pageID: pageID, afterUpdated: afterUpdated, afterID: afterID,
	})
	if err != nil {
		return workspaceImportAPIError(event, err, "csv-merge-targets")
	}
	return event.JSON(http.StatusOK, list)
}

// parseWorkspaceCSVMergeTargetsCursor reads the last database a page of
// targets listed: when it changed and its ID.
func parseWorkspaceCSVMergeTargetsCursor(cursor string) (int64, string, bool) {
	if cursor == "" {
		return 0, "", true
	}
	updated, id, found := strings.Cut(cursor, ":")
	parsed, err := strconv.ParseInt(updated, 10, 64)
	if !found || err != nil || id == "" || len(id) > maxGraphIdentifierLength {
		return 0, "", false
	}
	return parsed, id, true
}
