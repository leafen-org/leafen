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
//
// A cleanup puts its page back in the trash too, whatever put it there: a
// database page's body with it, its row or its database's page in the
// trash (systemJobSubject.inTrash), as a page's own body is. Refused there,
// a replacement of a database page's body whose row went to the trash on
// the way left what it had put in beside what it was replacing, said taken
// out, and an addition tried its cleanup again every 30 seconds for good.

// workspaceImportCleanupSubject is the system at work in an import's
// workspace, for its cleanup.
func workspaceImportCleanupSubject(app core.App, workspaceID string) (systemJobSubject, error) {
	workspace, err := app.FindRecordById(workspacesCollection, workspaceID)
	if err != nil {
		return systemJobSubject{}, err
	}
	system := systemJobSubjectFor(workspace)
	system.inTrash = true
	return system, nil
}
