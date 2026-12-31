package app

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var (
	errAdministratorAccountExists   = errors.New(errorCodeAdministratorAccountExists)
	errAdministratorAccountNotFound = errors.New(errorCodeAdministratorAccountNotFound)
)

func registerAdministratorAccountRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+"/admin/accounts", createAdministratorManagedAccount)
	event.Router.PUT(apiRoot+"/admin/accounts/{accountId}/password", resetAdministratorManagedAccountPassword)
	registerAdministratorAccountDirectoryRoutes(event)
	registerAccountBelongingRoutes(event)
	registerServerAuditRoutes(event)
	registerAdministratorServiceRoutes(event)
	registerAdministratorAccountStateRoutes(event)
	registerAdministratorAccountDeviceRoutes(event)
	registerAdministratorAccountCleanupRoutes(event)
	registerAccountPasswordStateRoutes(event)
	registerAdministratorDeviceCodeRoutes(event)
}

func createAdministratorManagedAccount(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	administrator, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := administratorAccountInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the account details.", bodyRefusalReason("new account", err)))
	}
	email, emailOK := normalizeEmailIdentity(input.Email)
	input.Email = email
	input.Name = strings.TrimSpace(input.Name)
	if administratorGivesPassword(input.Password) {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, errorAdministratorSetsNoPassword)
	}
	if !emailOK || input.Name == "" || len(input.Name) > maxAuthNameLength {
		problem := accountNameProblem("name", input.Name)
		if !emailOK {
			problem = accountEmailProblem
		}
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the account details.", problem))
	}

	var account *core.Record
	if held, answer := heldBeforeKey(event, keySaysAccount, "new", input.Email); held {
		return answer
	}
	// A password nobody knows, hashed before the transaction
	// (password_outside_transaction.go): its person chooses theirs from the
	// account's link (administrator_account_links.go).
	hashed := unknownAccountPassword(event.App)
	err := event.App.RunInTransaction(func(txApp core.App) error {
		if _, findErr := findAccountByEmail(txApp, input.Email); findErr == nil {
			return errAdministratorAccountExists
		} else if !errors.Is(findErr, sql.ErrNoRows) {
			return findErr
		}
		users, findErr := txApp.FindCollectionByNameOrId("users")
		if findErr != nil {
			return findErr
		}
		account = core.NewRecord(users)
		account.SetEmail(input.Email)
		hashed.set(account)
		account.Set("name", input.Name)
		account.SetVerified(true)
		if saveErr := txApp.Save(account); saveErr != nil {
			return saveErr
		}
		// Whoever an administrator makes an account for is one of the company's, whatever is shared with them.
		if err := keepAccountBelonging(txApp, account.Id, accountOfCompany, accountBelongsByAdministrator, administrator.Id); err != nil {
			return err
		}
		// Where people can't sign up, an invited address joins once an
		// administrator makes its account.
		if err := admitVerifiedEmailInvitations(txApp, account); err != nil {
			return err
		}
		if err := markAccountPasswordUnknown(txApp, account.Id); err != nil {
			return err
		}
		if err := setMustChangePasswordInTransaction(
			txApp, account.Id, administrator.Id, accountPasswordReasonCreated,
		); err != nil {
			return err
		}
		keptOwnAuditLine(event)
		return recordAdministratorAccountAudit(txApp, administrator.Id, account.Id, "create", "",
			administratorAccountStatusActive, 1, "create", time.Now().UTC().UnixMilli())
	})
	if errors.Is(err, errAdministratorAccountExists) {
		return apiError(event, http.StatusConflict, errorCodeAdministratorAccountExists, "This email is already in use.")
	}
	if err != nil || account == nil {
		if storageError, ok := authStorageAPIError(
			event, err, "administrator_account.create", "storage-write",
		); ok {
			return storageError
		}
		return apiErrorWithCause(
			event, http.StatusConflict, errorCodeAdministratorAccountCreateFailed,
			"Couldn't create the account.", "administrator_account.create", "storage-write",
			"ADMINISTRATOR_ACCOUNT_CREATE_FAILED", err,
		)
	}
	managed, err := loadManagedAdministratorAccount(event.App, account.Id)
	if err != nil {
		return administratorAccountMutationError(event, err, "create-read")
	}
	answer := administratorAccountMutation{Account: managed}
	administratorAccountLink(event, account, administrator, false, &answer)
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusCreated, answer)
}

func resetAdministratorManagedAccountPassword(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	administrator, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	targetID := strings.TrimSpace(event.Request.PathValue("accountId"))
	if targetID == administrator.Id {
		return apiError(event, http.StatusConflict, errorCodeAdministratorAccountSelfReset, "Your own password can't be reset through this route.")
	}
	input := administratorAccountPasswordInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the password.", bodyRefusalReason("password reset", err)))
	}
	input.RequestID = strings.TrimSpace(input.RequestID)
	// The administrator never knows the new password either: the account's
	// password becomes one nobody knows, and its person chooses a new one from
	// the link the answer carries (administrator_account_links.go).
	if administratorGivesPassword(input.Password) {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, errorAdministratorSetsNoPassword)
	}
	if targetID == "" || input.RequestID == "" || input.ExpectedRevision < 1 ||
		len([]rune(input.RequestID)) > administratorAccountRequestIDRunes {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the password.",
			firstNonempty(newIDProblem("requestId", input.RequestID, administratorAccountRequestIDRunes), revisionReadAdminAccount)))
	}
	// The request is the same again by its id alone: a link made is never
	// kept, so a replay answers none.
	hash, err := administratorAccountPasswordMutationHash(event.App, administratorAccountLinkMadeReason)
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAdministratorAccountPasswordResetFailed,
			"Couldn't reset the password.", "administrator_account.password_reset",
			"secret-read", "ADMINISTRATOR_ACCOUNT_PASSWORD_RESET_FAILED", err,
		)
	}

	release := acquireProductOperationLock(administratorAccountLockNamespace, targetID)
	defer release()
	replayed := false
	var target *core.Record
	// Hashed before the transaction (password_outside_transaction.go).
	hashed := unknownAccountPassword(event.App)
	reset := func(txApp core.App) error {
		current, findErr := txApp.FindRecordById("users", targetID)
		if errors.Is(findErr, sql.ErrNoRows) || current == nil {
			return errAdministratorAccountNotFound
		}
		if findErr != nil {
			return findErr
		}
		state, stateErr := loadAdministratorAccountState(txApp, targetID)
		if stateErr != nil {
			return stateErr
		}
		if state.RequestID == input.RequestID {
			if state.RequestHash != hash {
				return errAdministratorAccountIdentityReused
			}
			replayed = true
			return nil
		}
		// The owner's account is its owner's alone (administrator_account_role.go).
		if err := refuseServerOwnerAccount(txApp, administrator.Id, targetID); err != nil {
			return err
		}
		if refused := administratorAccountRevisionRefusal(state, input.ExpectedRevision); refused != nil {
			return refused
		}
		hashed.set(current)
		if saveErr := txApp.Save(current); saveErr != nil {
			return saveErr
		}
		target = current
		if unknownErr := markAccountPasswordUnknown(txApp, current.Id); unknownErr != nil {
			return unknownErr
		}
		// Every way in ends, its AI connections too (account_access_end.go).
		if _, revokeErr := endAccountAccess(txApp, current.Id); revokeErr != nil {
			return revokeErr
		}
		if stateErr := setMustChangePasswordInTransaction(
			txApp, current.Id, administrator.Id, accountPasswordReasonReset,
		); stateErr != nil {
			return stateErr
		}
		now := time.Now().UTC().UnixMilli()
		result, stateErr := txApp.DB().NewQuery(`UPDATE {{leafen_administrator_account_states}}
			SET [[revision]]=[[revision]]+1,[[request_id]]={:requestId},[[request_hash]]={:requestHash},
				[[updated_by]]={:actorId},[[updated_at]]={:updated}
			WHERE [[user_id]]={:targetId} AND [[revision]]={:revision}`).Bind(dbx.Params{
			"requestId": input.RequestID, "requestHash": hash, "actorId": administrator.Id,
			"updated": now, "targetId": targetID, "revision": input.ExpectedRevision,
		}).Execute()
		if stateErr != nil {
			return stateErr
		}
		changed, stateErr := result.RowsAffected()
		if stateErr != nil || changed != 1 {
			return refusedUnlessStorage(errAdministratorAccountRevision, stateErr)
		}
		stateErr = recordAdministratorAccountAudit(txApp, administrator.Id, targetID, "password-reset",
			state.Status, state.Status, input.ExpectedRevision+1, input.RequestID, now)
		if stateErr == nil {
			keptOwnAuditLine(event)
		}
		return stateErr
	}
	// It ends the account's every sign-in, as the screen's confirmation says:
	// a key's call asks its person once the reset would be made
	// (user_key_acting_ask.go).
	err = rehearseBeforeAsking(event, reset)
	if err == nil {
		if held, answer := heldBeforeKey(event, keySaysAccount, targetID, accountCalled(event.App, targetID)); held {
			return answer
		}
		if asked, askErr := askBeforeActing(event); asked {
			return askErr
		}
		replayed, target = false, nil
		err = event.App.RunInTransaction(reset)
	}
	if errors.Is(err, errAdministratorAccountNotFound) {
		return apiError(event, http.StatusNotFound, errorCodeAdministratorAccountNotFound, "Account not found.")
	}
	if errors.Is(err, errAdministratorAccountIdentityReused) || errors.Is(err, errAdministratorAccountRevision) ||
		errors.Is(err, errAdministratorAccountServerOwner) {
		return administratorAccountMutationError(event, err, "password-reset")
	}
	if err != nil {
		if storageError, ok := authStorageAPIError(
			event, err, "administrator_account.password_reset", "storage-write",
		); ok {
			return storageError
		}
		return apiErrorWithCause(
			event, http.StatusConflict, errorCodeAdministratorAccountPasswordResetFailed,
			"Couldn't reset the password.", "administrator_account.password_reset",
			"storage-write", "ADMINISTRATOR_ACCOUNT_PASSWORD_RESET_FAILED", err,
		)
	}
	// Its person is told by mail, and by whom (2026-10-26: nothing went).
	if !replayed {
		facts := requestNoticeFacts(event)
		facts.ByAdministrator = accountLabel(administrator)
		if notice, ok := accountSecurityNoticeOf(event.App, targetID, securityChangePasswordResetBy, facts, event.Request); ok {
			sendAccountSecurityNoticeSoon(event.App, notice)
		}
	}
	managed, err := loadManagedAdministratorAccount(event.App, targetID)
	if err != nil {
		return administratorAccountMutationError(event, err, "password-reset-read")
	}
	answer := administratorAccountMutation{Account: managed, Replayed: replayed}
	if replayed {
		// The same request sent again changed nothing more.
		administratorRequestChangedNothing(event)
	}
	if !replayed && target != nil {
		administratorAccountLink(event, target, administrator, true, &answer)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, answer)
}

// administratorTemporaryPassword is the password given, or — none given,
// or an empty one — a temporary one Leafen makes, answered once: the server
// machine's reset command's (account_command.go), for whoever runs Leafen on
// the data folder, who can read all of it anyway. An administrator in the
// server's settings or through its API hands a link instead
// (administrator_account_links.go).
func administratorTemporaryPassword(input *string) (string, *string, error) {
	if input != nil && *input != "" {
		password := *input
		if !authPasswordAcceptable(password) {
			return "", nil, errors.New(errorCodeInvalidInput)
		}
		return password, nil, nil
	}
	password, err := newMadePassword("Temp-")
	if err != nil {
		return "", nil, err
	}
	return password, &password, nil
}

// newMadePassword is the one place a password nobody holds yet is made: a
// temporary one (its prefix says so) or a person's own new one
// (accountNewPassword). It passes every password rule.
func newMadePassword(prefix string) (string, error) {
	random := make([]byte, 18)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(random) + "!9", nil
}
