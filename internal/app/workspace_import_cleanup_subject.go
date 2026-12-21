package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// An import into a page someone already has — Markdown added to its body or
// put in place of it, a CSV's rows merged into its database — that ended,
// refused, failed or cancelled, takes out what it had put in and puts back
// what it took (its cleanup). That is the server's own work, not its
// importer's nor the workspace owner's as people (system_job_access.go): its
// permission subject is the system, which reaches every page of its
// workspace under the fences a page's state sets for anyone. Asked as the
// workspace's owner, the cleanup of an import into a teamspace the owner had
// not joined, or into a member's private page, was refused and tried again
// every 30 seconds for good — a replacement's hold on its page with it, so
// nothing could change the page again, cancelling or a restart included. The
// importer's own turns still ask the importer.

// workspaceImportCleanupSubject is the system at work in an import's
// workspace, for its cleanup.
func workspaceImportCleanupSubject(app core.App, workspaceID string) (systemJobSubject, error) {
	workspace, err := app.FindRecordById(workspacesCollection, workspaceID)
	if err != nil {
		return systemJobSubject{}, err
	}
	return systemJobSubjectFor(workspace), nil
}
