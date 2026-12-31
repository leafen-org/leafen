package app

import (
	"net/http"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An administrator's deletion of an account that owns something waits first
// for who takes each over, and changes nothing about the account until they
// are chosen and an administrator has it go on (the cleanup's commit): it
// logs in as before, and only its cleanup is kept beside it. An account that
// owns nothing is deleted as it is asked. Either way the account is locked
// here, at the moment its deletion begins (beginAccountCleanup), and the
// deletion can be canceled until the first thing it owned is handed on
// (cancelAdministratorAccountCleanup), one that was locked while it waited
// too, as each was before.

// accountDeletionContinued is the audit line of a deletion that had stopped
// going on, with who takes over what is left.
const accountDeletionContinued = "delete-continue"

// accountDeletionCanceled is the audit line of a deletion canceled once the
// account was locked.
const accountDeletionCanceled = "delete-cancel"

// errAdministratorAccountCleanupWaits refuses another deletion of an account
// whose own waits for its successors.
var errAdministratorAccountCleanupWaits = refuse(errAdministratorAccountRevision, "its deletion already waits for who takes over what it owns; "+
	"GET /admin/accounts/{accountId}/cleanup/{jobId} follows it (cleanupJobId in GET /admin/accounts), and POST the same path + /cancel cancels it")

// accountOwnsForSuccessors says whether an account owns a workspace or an
// organization, which someone takes over before it is deleted.
func accountOwnsForSuccessors(app core.App, userID string) (bool, error) {
	owns := false
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_workspaces}} WHERE [[workspace_owner]]={:userId})
		OR EXISTS (SELECT 1 FROM {{leafen_organizations}} WHERE [[owner]]={:userId})`).Bind(dbx.Params{"userId": userID}).Row(&owns)
	return owns, err
}

// keepAccountCleanupWaiting keeps an account's waiting cleanup beside it, the
// account itself, and so its revision, as it was.
func keepAccountCleanupWaiting(app core.App, userID, jobID string) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_administrator_account_states}} SET [[cleanup_job_id]]={:jobId} WHERE [[user_id]]={:userId}`).
		Bind(dbx.Params{"jobId": jobID, "userId": userID}).Execute()
	return err
}

// beginAccountCleanup locks the account its cleanup deletes: every way in
// ends, its AI connections too (account_access_end.go), and the log keeps
// who began it. company is what companyWord said of it before the
// transaction.
func beginAccountCleanup(app core.App, state storedAdministratorAccountState, job storedJob, actorID string, company bool) error {
	targetID, now := job.PageID, time.Now().UTC().UnixMilli()
	if err := keepAccountLeaving(app, targetID, company); err != nil {
		return err
	}
	if _, err := endAccountAccess(app, targetID); err != nil {
		return err
	}
	result, err := app.DB().NewQuery(`UPDATE {{leafen_administrator_account_states}}
		SET [[status]]='deleting',[[revision]]=[[revision]]+1,[[request_id]]={:requestId},[[request_hash]]={:requestHash},
			[[cleanup_job_id]]={:jobId},[[updated_by]]={:actorId},[[updated_at]]={:updated}
		WHERE [[user_id]]={:targetId} AND [[revision]]={:revision} AND [[status]]={:status}`).Bind(dbx.Params{
		"requestId": job.RequestID, "requestHash": job.RequestHash, "jobId": job.ID, "actorId": actorID,
		"updated": now, "targetId": targetID, "revision": state.Revision, "status": state.Status,
	}).Execute()
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return refusedUnlessStorage(errAdministratorAccountRevision, err)
	}
	handedOn, err := accountCleanupHandsOn(app, job.ID)
	if err != nil {
		return err
	}
	return keepAdministratorAccountAudit(app, administratorAccountAudit{ActorID: actorID, TargetID: targetID, Action: "delete-start",
		From: state.Status, To: administratorAccountStatusDeleting, Revision: state.Revision + 1, RequestID: job.RequestID, At: now,
		TargetEmail: deletionAuditEmail(app, targetID), HandedOn: handedOn})
}

// continueAccountCleanupAudit keeps that a deletion that had stopped goes on.
func continueAccountCleanupAudit(app core.App, targetID, actorID string, job storedJob, revision int) error {
	handedOn, err := accountCleanupHandsOn(app, job.ID)
	if err != nil {
		return err
	}
	return keepAdministratorAccountAudit(app, administratorAccountAudit{ActorID: actorID, TargetID: targetID, Action: accountDeletionContinued,
		From: administratorAccountStatusDeleting, To: administratorAccountStatusDeleting, Revision: revision,
		RequestID: job.RequestID + ":" + core.GenerateDefaultRandomId(), At: time.Now().UTC().UnixMilli(), HandedOn: handedOn})
}

// accountCleanupHandsOn is what a cleanup is about to hand on, and to whom,
// the first of many.
func accountCleanupHandsOn(app core.App, jobID string) ([]serverAuditHandedOn, error) {
	rows := []struct {
		Name string `db:"resource_name"`
		ToID string `db:"successor_user_id"`
	}{}
	err := app.DB().NewQuery(`SELECT [[resource_name]],[[successor_user_id]] FROM {{leafen_administrator_account_cleanup_assignments}}
		WHERE [[job_id]]={:jobId} AND [[status]]='assigned' ORDER BY [[resource_type]] DESC,[[resource_name]],[[resource_id]] LIMIT {:limit}`).
		Bind(dbx.Params{"jobId": jobID, "limit": serverAuditThingsMost}).All(&rows)
	handedOn := make([]serverAuditHandedOn, 0, len(rows))
	for _, row := range rows {
		handedOn = append(handedOn, serverAuditHandedOn{Name: row.Name, ToID: row.ToID})
	}
	return handedOn, err
}

// refuseHandingOnThatStops refuses to begin while what was chosen can't be
// done any more — a successor's account was turned off or deleted since, or a
// workspace is being deleted by its owner: begun, the cleanup would stop with
// the account locked.
func refuseHandingOnThatStops(app core.App, jobID string) error {
	stops := struct {
		Successors int `db:"successors"`
		Workspaces int `db:"workspaces"`
	}{}
	if err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM {{leafen_administrator_account_cleanup_assignments}} [[assignment]]
			WHERE [[assignment]].[[job_id]]={:jobId} AND [[assignment]].[[status]]='assigned' AND NOT EXISTS (
				SELECT 1 FROM {{leafen_administrator_account_states}} [[successor]]
				WHERE [[successor]].[[user_id]]=[[assignment]].[[successor_user_id]] AND [[successor]].[[status]]='active')) AS [[successors]],
		(SELECT COUNT(*) FROM {{leafen_administrator_account_cleanup_assignments}} [[assignment]]
			JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]]=[[assignment]].[[resource_id]]
			WHERE [[assignment]].[[job_id]]={:jobId} AND [[assignment]].[[resource_type]]='workspace' AND [[assignment]].[[status]]='assigned'
				AND [[workspace]].[[deletion_job_id]]<>'') AS [[workspaces]]`).
		Bind(dbx.Params{"jobId": jobID}).One(&stops); err != nil {
		return err
	}
	switch {
	case stops.Successors > 0:
		return refuse(errAdministratorAccountTransferInvalid, "someone chosen to take over can't log in any more; choose another account that can (PATCH assignments)")
	case stops.Workspaces > 0:
		return refuse(errAdministratorAccountTransferInvalid, "a workspace the account owns is being deleted, and this goes on once that one is gone")
	}
	return nil
}

// administratorCleanupCancelRefusal is why a cleanup as it is can't be
// canceled, or nil: until something the account owned is handed on, or its own
// rows are being deleted, nothing of it is gone.
func administratorCleanupCancelRefusal(app core.App, job storedJob, payload administratorAccountCleanupPayload) error {
	if payload.SelfDeletion {
		return refuse(errAdministratorCleanupRevision, "the account's own person or its organization began the deletion, and it isn't canceled here")
	}
	begun := !slices.Contains([]string{durableJobStatusQueued, durableJobStatusFailed, administratorAccountCleanupWaitingStatus}, job.Status) ||
		payload.Phase == administratorAccountCleanupPhaseAccount || payload.Phase == administratorAccountCleanupPhaseCompleted
	if !begun {
		if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_administrator_account_cleanup_assignments}}
			WHERE [[job_id]]={:jobId} AND [[status]]='completed')`).Bind(dbx.Params{"jobId": job.ID}).Row(&begun); err != nil {
			return err
		}
	}
	if begun {
		return refuse(errAdministratorCleanupRevision, "what the account had is being transferred or deleted, or is already, so it can't be canceled any more; the cleanup is %s (phase %s)",
			administratorCleanupStatus(job), payload.Phase)
	}
	return nil
}

// cancelAdministratorAccountCleanup cancels an account's deletion. An
// account locked by it goes back to what it was, on or turned off, and its
// person logs in again: what let them in ended with the lock, as it does for
// one turned off.
func cancelAdministratorAccountCleanup(event *core.RequestEvent) error {
	job, ok := authorizeAdministratorAccountCleanup(event)
	if !ok {
		return nil
	}
	actor, _ := authenticatedUser(event)
	input := administratorAccountCleanupCommitInput{}
	if err := event.BindBody(&input); err != nil {
		return administratorAccountBodyError(event, "account cleanup", err, "cleanup-cancel-bind")
	}
	if input.ExpectedRevision < 1 {
		return administratorAccountMutationError(event, errAdministratorCleanupRevisionMissing, "cleanup-cancel-validate")
	}
	if job.PageID == actor.Id {
		return administratorAccountMutationError(event, errAdministratorAccountSelfMutation, "cleanup-self")
	}
	release := acquireProductOperationLock(administratorAccountLockNamespace, job.PageID)
	defer release()
	unlocks, unasked := false, false
	change := func(txApp core.App) error {
		unlocks = false
		current, err := loadStoredJob(txApp, job.ID, job.Owner)
		if err != nil {
			return err
		}
		if current.Status == durableJobStatusCanceled {
			// The same request sent again changes nothing more.
			administratorRequestChangedNothing(event)
			return nil
		}
		payload, err := decodeAdministratorAccountCleanupPayload(current)
		if err != nil {
			return errAdministratorCleanupRevision
		}
		if refused := administratorCleanupCancelRefusal(txApp, current, payload); refused != nil {
			return refused
		}
		if payload.Revision != input.ExpectedRevision {
			return errAdministratorCleanupRevision
		}
		if err := refuseServerOwnerAccount(txApp, actor.Id, payload.TargetUserID); err != nil {
			return err
		}
		state, err := loadAdministratorAccountState(txApp, payload.TargetUserID)
		if err != nil {
			return err
		}
		if err := dropAccountCleanup(txApp, current, payload); err != nil {
			return err
		}
		if unlocks = state.Status == administratorAccountStatusDeleting; !unlocks {
			administratorRequestChangedNothing(event)
			return keepAccountCleanupWaiting(txApp, payload.TargetUserID, "")
		}
		if unasked {
			return errAdministratorCleanupRevision
		}
		keptOwnAuditLine(event)
		return unlockAccountFromCleanup(txApp, state, current, actor.Id)
	}
	// A key's call asks its person only where the account's person can log in
	// again by it (user_key_acting_ask.go).
	err := rehearseBeforeAsking(event, change)
	if err == nil {
		if !unlocks {
			unasked = userKeyAsksWhereItActs(event)
			if held, askErr := askingNoOne(event); held {
				return askErr
			}
		} else if asked, askErr := askBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(change)
	}
	if err != nil {
		return administratorAccountCleanupError(event, err, "cleanup-cancel")
	}
	response, err := administratorAccountCleanupResponse(event.App, job, "")
	if err != nil {
		return administratorAccountMutationError(event, err, "cleanup-cancel-response")
	}
	return event.JSON(http.StatusOK, response)
}

// dropAccountCleanup ends a cleanup canceled, and forgets what it had
// listed to be handed on.
func dropAccountCleanup(app core.App, job storedJob, payload administratorAccountCleanupPayload) error {
	if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_administrator_account_cleanup_assignments}} WHERE [[job_id]]={:jobId}`).
		Bind(dbx.Params{"jobId": job.ID}).Execute(); err != nil {
		return err
	}
	return updateAdministratorAccountCleanupPayload(app, job, payload, payload.Revision+1, durableJobStatusCanceled)
}

// dropWaitingAccountCleanup ends the cleanup that waited beside an account
// whose person, or organization, deletes it now.
func dropWaitingAccountCleanup(app core.App, state storedAdministratorAccountState) error {
	if state.CleanupJobID == "" {
		return nil
	}
	job, err := loadStoredJob(app, state.CleanupJobID, "")
	if err != nil {
		return err
	}
	payload, err := decodeAdministratorAccountCleanupPayload(job)
	if err != nil {
		return err
	}
	return dropAccountCleanup(app, job, payload)
}

// unlockAccountFromCleanup gives an account its deletion locked back what it
// was before it.
func unlockAccountFromCleanup(app core.App, state storedAdministratorAccountState, job storedJob, actorID string) error {
	before, now := administratorAccountStatusActive, time.Now().UTC().UnixMilli()
	disabled := false
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_administrator_account_audit_events}}
		WHERE [[target_user_id]]={:targetId} AND [[request_id]]={:requestId} AND [[from_status]]='disabled')`).
		Bind(dbx.Params{"targetId": state.UserID, "requestId": job.RequestID}).Row(&disabled); err != nil {
		return err
	}
	if disabled {
		before = administratorAccountStatusDisabled
	}
	if err := forgetAccountLeaving(app, state.UserID); err != nil {
		return err
	}
	result, err := app.DB().NewQuery(`UPDATE {{leafen_administrator_account_states}}
		SET [[status]]={:status},[[revision]]=[[revision]]+1,[[cleanup_job_id]]='',[[updated_by]]={:actorId},[[updated_at]]={:updated}
		WHERE [[user_id]]={:targetId} AND [[status]]='deleting' AND [[cleanup_job_id]]={:jobId}`).Bind(dbx.Params{
		"status": before, "actorId": actorID, "updated": now, "targetId": state.UserID, "jobId": job.ID,
	}).Execute()
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return refusedUnlessStorage(errAdministratorCleanupRevision, err)
	}
	return keepAdministratorAccountAudit(app, administratorAccountAudit{ActorID: actorID, TargetID: state.UserID, Action: accountDeletionCanceled,
		From: administratorAccountStatusDeleting, To: before, Revision: state.Revision + 1, RequestID: job.RequestID + ":cancel", At: now})
}
