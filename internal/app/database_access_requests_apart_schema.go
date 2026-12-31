package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 1081 has a database in a page asked for beside the page itself,
// and beside another database in it: what lets one request for the same thing
// wait told them apart by their page alone, though a request has named the
// database it asks for since migration 919 (container_id), so whatever one
// person asked for second in a page failed. What waits now, one at most for
// each page, fits the index as it is made anew.

const waitingAccessRequestIndex = "idx_leafen_access_requests_pending"

func ensureNativeDatabaseAccessRequestsApart(app core.App) error {
	for _, statement := range []string{
		"DROP INDEX IF EXISTS `" + waitingAccessRequestIndex + "`",
		"CREATE UNIQUE INDEX `" + waitingAccessRequestIndex + "` ON `leafen_access_requests` " +
			"(`workspace_id`,`kind`,`page_id`,`container_id`,`requester_id`,`principal_id`) WHERE `status`='pending'",
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeDatabaseAccessRequestsApart(app)
}

func validateNativeDatabaseAccessRequestsApart(app core.App) error {
	made := ""
	if err := app.DB().NewQuery("SELECT COALESCE((SELECT `sql` FROM `sqlite_master` WHERE `type`='index' AND `name`='" + waitingAccessRequestIndex + "'), '')").
		Row(&made); err != nil {
		return err
	}
	if !strings.Contains(made, "UNIQUE") || !strings.Contains(made, "`container_id`") {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + waitingAccessRequestIndex + " doesn't tell a page's databases apart")
	}
	return nil
}
