package app

import (
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database item's page's lock and its archive, set by whoever may write
// the item: on the item as it was read (expectedAuthorityRevision) or, kept
// on a device until it could go (madeMsAgo), over no later change of the
// same (page_state_changes.go). One taken before under its ID is answered as
// taken, the item in the trash by now too: a page going sends them and the
// item's trash behind them, and each again as Leafen next opens there.

// databaseRowStateChange is a change of a database item's lock or archive.
type databaseRowStateChange struct {
	part pageStatePart
	// on locks or archives it; off takes it back.
	on         bool
	mutationID string
	revision   int
	pageStateChange
}

func databaseRowLockAsked(input databaseRowPageLockInput) (databaseRowStateChange, bool) {
	return databaseRowStateAsked(pageStateLock, input.Locked, input.MutationID, input.ExpectedAuthorityRevision, input.MadeMsAgo, input.After)
}

func databaseRowArchiveAsked(input databaseRowPageArchiveInput) (databaseRowStateChange, bool) {
	return databaseRowStateAsked(pageStateArchive, input.Archived, input.MutationID, input.ExpectedAuthorityRevision, input.MadeMsAgo, input.After)
}

// databaseRowStateAsked reads such a change as it was sent; false for one sent wrong.
func databaseRowStateAsked(part pageStatePart, on bool, mutationID string, revision int, madeMsAgo *int64, after []string) (databaseRowStateChange, bool) {
	mutationID = strings.TrimSpace(mutationID)
	change, fits := pageStateChangeAsked(mutationID, madeMsAgo, after)
	return databaseRowStateChange{part: part, on: on, mutationID: mutationID, revision: revision, pageStateChange: change},
		fits && len(mutationID) <= 128 && (madeMsAgo != nil || revision >= 1)
}

// databaseRowStateProblem is what such a change needs to say.
const databaseRowStateProblem = "give expectedAuthorityRevision, the page's row.authorityRevision as GET /database-rows/{rowId}/page answers it, or madeMsAgo with a mutationId"

// updateDatabaseRowPageLock locks a database page for everyone or unlocks
// it; everyone's own unlocks stay (page_lock_policy.go).
func updateDatabaseRowPageLock(app core.App, principalID, rowID string, input databaseRowPageLockInput) (databaseRowPageActionResponse, error) {
	asked, fits := databaseRowLockAsked(input)
	if !fits {
		return databaseRowPageActionResponse{}, errDatabaseRowPageConflict
	}
	return changeDatabaseRowState(app, principalID, rowID, asked)
}

// updateDatabaseRowPageArchive archives a database page or brings it back.
func updateDatabaseRowPageArchive(app core.App, principalID, rowID string, input databaseRowPageArchiveInput) (databaseRowPageActionResponse, error) {
	asked, fits := databaseRowArchiveAsked(input)
	if !fits {
		return databaseRowPageActionResponse{}, errDatabaseRowPageConflict
	}
	return changeDatabaseRowState(app, principalID, rowID, asked)
}

// changeDatabaseRowState makes the change. Whether the person may write the
// item is asked before its ID is: one who may no longer is told nothing of it.
func changeDatabaseRowState(app core.App, principalID, rowID string, asked databaseRowStateChange) (databaseRowPageActionResponse, error) {
	response := databaseRowPageActionResponse{}
	err := app.RunInTransaction(func(txApp core.App) error {
		authority, err := authorizeDatabaseRowPageInTrash(txApp, principalID, rowID, permissionWorkspaceWrite)
		if asked.part == pageStateLock && (errors.Is(err, errDatabaseRowPageNotFound) || err == nil && authority.TrashedAt == 0) {
			authority, err = authorizeDatabaseRowOrTemplatePage(txApp, principalID, rowID, permissionWorkspaceWrite)
		}
		if err != nil {
			return err
		}
		response = databaseRowPageActionResponse{
			RowID: rowID, ContainerPageID: authority.ContainerPageID, AuthorityRevision: authority.AuthorityRevision, Duplicate: true,
		}
		hash := databaseRowStateHash(rowID, asked.part, asked.on)
		if taken, err := databaseRowChangeTaken(txApp, principalID, rowID, asked.mutationID, hash); err != nil || taken {
			return err
		}
		if authority.TrashedAt != 0 {
			return errDatabaseRowPageInTrash
		}
		// A template's lock is its page record's, set last-wins (database_template_row_page.go).
		if !asked.Kept && !authority.Template && authority.AuthorityRevision != asked.revision {
			return errDatabaseRowPageConflict
		}
		already := authority.Locked == asked.on
		if asked.part == pageStateArchive {
			// A guest archives none, as a page's route refuses them (page_metadata_guest.go).
			if err := refuseDatabaseRowPageGuestArchive(txApp, principalID, authority, asked.on); err != nil {
				return err
			}
			already = (strings.TrimSpace(authority.ArchivedAt) != "") == asked.on
		}
		if goes, err := admitPageStateChange(txApp, rowID, asked.part, asked.pageStateChange, already); err != nil || !goes {
			return err
		}
		if asked.part == pageStateLock {
			err = setDatabaseRowPageLocked(txApp, rowID, asked.on, principalID)
		} else {
			_, err = applyDatabaseRowPageArchiveState(txApp, rowID, authority.WorkspaceID, authority.ContainerPageID, principalID,
				asked.on, time.Now().UTC().Format(time.RFC3339Nano))
		}
		if err != nil {
			return err
		}
		if err := notePageStateChange(txApp, rowID, asked.part, asked.pageStateChange); err != nil {
			return err
		}
		if !authority.Template {
			response.AuthorityRevision++
		}
		response.Duplicate = false
		if err := keepDatabaseRowChangeReceipt(txApp, principalID, rowID, asked.mutationID, hash, response.AuthorityRevision); err != nil || authority.Template {
			return err
		}
		if asked.part == pageStateLock {
			recordDatabaseRowPageLockWebhookEvent(txApp, authority, principalID, asked.on)
		}
		return announceDatabaseRowPageChange(txApp, rowID)
	})
	return response, err
}
