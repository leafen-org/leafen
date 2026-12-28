package app

import (
	"errors"
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Server admin › Users shows the accounts only an administrator can say it of
// (account_belongings_choices.go) and takes what they choose; an agent of
// theirs reads and says the same, asking them first.

func init() {
	nativeOperationNotes[nativeOperationShape("GET /admin/accounts/belongings")] = "These accounts are guests of the server (from outside the organization) in the drive, the messenger " +
		"and the apps, for no other reason than a page shared with them, but for held: those are taken for the organization's people still, though only someone from outside made them members and nothing else says so. recorded are those the server's records show the organization let in, and came says how: administrator (madeBy names who made it), " +
		"companyLogin. unrecorded are those the records don't settle (came: signUp, provider, teamspaceLink or empty; workspaceInvitation or allowedDomain, " +
		"a workspace's member once and of none now), who may well be from outside or have left: ask about each by name, never move them all. " +
		"opens counts, by service, what opens to everyone of the organization. matters is false where no service or app on the server treats people from outside differently."
	nativeOperationNotes[nativeOperationShape("POST /admin/accounts/belongings")] = "userIds are accounts GET /admin/accounts/belongings lists; belongs is company (one of the organization's people from now on), " +
		"outside (from outside, and listed no more) or undecided (undoes what was chosen for them, which lists them again). changed names those it changed: one chosen for already as asked, or not listed, is left as it is."
}

func registerAccountBelongingRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/admin/accounts/belongings", readAdministratorAccountBelongings)
	event.Router.POST(apiRoot+"/admin/accounts/belongings", chooseAdministratorAccountBelongings)
}

func readAdministratorAccountBelongings(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	list, err := readAccountBelongings(event.Request.Context(), event.App)
	if err != nil {
		return administratorAccountMutationError(event, err, "belongings-read")
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, list)
}

func chooseAdministratorAccountBelongings(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	administrator, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := administratorAccountBelongingInput{}
	if err := event.BindBody(&input); err != nil {
		return administratorAccountBodyError(event, "accounts' belonging", err, "belongings-bind")
	}
	if len(input.UserIDs) == 0 || len(input.UserIDs) > administratorAccountBelongingsMost {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput,
			fmt.Sprintf("userIds names 1 to %d accounts GET /admin/accounts/belongings lists.", administratorAccountBelongingsMost))
	}
	ctx := event.Request.Context()
	// The services are asked before the transaction, which waits on no one.
	unplaced, _, err := accountsUnplaced(ctx, event.App)
	if err != nil {
		return administratorAccountMutationError(event, err, "belongings-read")
	}
	var changed []string
	choose := func(txApp core.App) (err error) {
		changed, err = chooseAccountBelongings(txApp, input.UserIDs, input.Belongs, administrator.Id, unplaced)
		return err
	}
	// It may open what the organization's people share with one another: a key's call asks its person.
	if err = rehearseBeforeAsking(event, choose); err == nil {
		if asked, askErr := askBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(choose)
	}
	if errors.Is(err, errAccountBelongingInput) {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "belongs is company, outside or undecided.")
	}
	if err != nil {
		return administratorAccountMutationError(event, err, "belongings-write")
	}
	if len(changed) == 0 {
		administratorRequestChangedNothing(event)
	} else {
		keptOwnAuditLine(event)
	}
	list, err := readAccountBelongings(ctx, event.App)
	if err != nil {
		return administratorAccountMutationError(event, err, "belongings-read")
	}
	list.Changed = changed
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, list)
}
