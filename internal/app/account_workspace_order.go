package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The order a person dragged their workspaces to in the workspace menu
// follows them to every device (a workspace dragged in Chrome stands in
// its new place in a phone's "계정과 워크스페이스" too). It is kept with the
// account's display preferences (account_display_preferences.go), apart
// from them: the workspaces in the order dragged, those not named after them
// in the menu's own order; another server's or another account's group of the
// menu, which reads the person's list (account_switcher_lists.go), shows them
// so too. An order is the person's own workspaces: one named
// that isn't theirs — another account's, dragged in another account's group
// of the menu — is left out, and an order of none of theirs is refused, so
// what the person set stays as it was.

const (
	accountWorkspaceOrderPath      = "/account/workspace-order"
	accountWorkspaceOrderBodyBytes = 32 << 10
	accountWorkspaceOrderMax       = 500
	accountWorkspaceOrderIDBytes   = 128

	errorCodeAccountWorkspaceOrderInvalid = "LEAFEN_ACCOUNT_WORKSPACE_ORDER_INVALID"
	errorCodeAccountWorkspaceOrderFailed  = "LEAFEN_ACCOUNT_WORKSPACE_ORDER_FAILED"
)

type accountWorkspaceOrder struct {
	WorkspaceIDs []string `json:"workspaceIds"`
}

func registerAccountWorkspaceOrderRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+accountWorkspaceOrderPath, readAccountWorkspaceOrder)
	event.Router.PUT(apiRoot+accountWorkspaceOrderPath, saveAccountWorkspaceOrder).
		Bind(requestBodyLimit(accountWorkspaceOrderBodyBytes))
}

// validAccountWorkspaceOrder holds an order to distinct, bounded IDs.
func validAccountWorkspaceOrder(ids []string) bool {
	if len(ids) > accountWorkspaceOrderMax {
		return false
	}
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id == "" || len(id) > accountWorkspaceOrderIDBytes {
			return false
		}
		if _, repeated := seen[id]; repeated {
			return false
		}
		seen[id] = struct{}{}
	}
	return true
}

func loadAccountWorkspaceOrder(app core.App, ownerID string) (accountWorkspaceOrder, error) {
	var stored string
	err := app.DB().NewQuery(`
		SELECT [[workspace_order]] FROM {{leafen_account_display_preferences}} WHERE [[owner_id]] = {:ownerId}
	`).Bind(dbx.Params{"ownerId": ownerID}).Row(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return accountWorkspaceOrder{WorkspaceIDs: []string{}}, nil
	}
	if err != nil {
		return accountWorkspaceOrder{}, err
	}
	ids := []string{}
	if json.Unmarshal([]byte(stored), &ids) != nil || !validAccountWorkspaceOrder(ids) {
		ids = []string{}
	}
	return accountWorkspaceOrder{WorkspaceIDs: ids}, nil
}

func readAccountWorkspaceOrder(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	order, err := loadAccountWorkspaceOrder(event.App, user.Id)
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAccountWorkspaceOrderFailed,
			"Couldn't load the workspace order.", "account_workspace_order.read", "storage-read",
			errorCodeAccountWorkspaceOrderFailed, err,
		)
	}
	return event.JSON(http.StatusOK, order)
}

func saveAccountWorkspaceOrder(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := accountWorkspaceOrder{}
	if err := event.BindBody(&input); err != nil || input.WorkspaceIDs == nil || !validAccountWorkspaceOrder(input.WorkspaceIDs) {
		return apiError(event, http.StatusBadRequest, errorCodeAccountWorkspaceOrderInvalid, refusalMessage("Check the workspace order.",
			firstNonempty(requestBodyProblem("workspace order", err),
				fmt.Sprintf("workspaceIds lists each workspace's ID once, in the order they are to show, at most %d", accountWorkspaceOrderMax))))
	}
	if ready, err := ensureBootstrapVisibilityProjectionReadiness(
		event, user.Id, errorCodeAccountWorkspaceOrderFailed, "Couldn't save the workspace order.", "account_workspace_order.save",
	); !ready {
		return err
	}
	own, err := accountOwnWorkspaceOrder(event.App, user.Id, input.WorkspaceIDs)
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAccountWorkspaceOrderFailed,
			"Couldn't save the workspace order.", "account_workspace_order.save", "storage-read",
			errorCodeAccountWorkspaceOrderFailed, err,
		)
	}
	if len(own) == 0 && len(input.WorkspaceIDs) > 0 {
		return apiError(event, http.StatusBadRequest, errorCodeAccountWorkspaceOrderInvalid,
			"None of these workspaces is yours, so your workspace order stays as it was.")
	}
	input.WorkspaceIDs = own
	encoded, err := json.Marshal(input.WorkspaceIDs)
	if err == nil {
		_, err = event.App.DB().NewQuery(`
			INSERT INTO {{leafen_account_display_preferences}} ([[owner_id]], [[workspace_order]], [[updated_at]])
			VALUES ({:ownerId}, {:order}, {:updatedAt})
			ON CONFLICT ([[owner_id]]) DO UPDATE SET
				[[workspace_order]] = excluded.[[workspace_order]], [[updated_at]] = excluded.[[updated_at]]
		`).Bind(dbx.Params{"ownerId": user.Id, "order": string(encoded), "updatedAt": time.Now().UnixMilli()}).Execute()
	}
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAccountWorkspaceOrderFailed,
			"Couldn't save the workspace order.", "account_workspace_order.save", "storage-write",
			errorCodeAccountWorkspaceOrderFailed, err,
		)
	}
	return event.JSON(http.StatusOK, input)
}

// accountOwnWorkspaceOrder is an order kept to the workspaces the person is
// in, as the menu lists them (loadSwitcherWorkspaces), in the order given.
func accountOwnWorkspaceOrder(app core.App, userID string, ids []string) ([]string, error) {
	rows, guests, err := loadSwitcherWorkspaces(app, userID)
	if err != nil {
		return nil, err
	}
	theirs := make(map[string]bool, len(rows)+len(guests))
	for _, row := range append(rows, guests...) {
		theirs[row.ID] = true
	}
	own := make([]string, 0, len(ids))
	for _, id := range ids {
		if theirs[id] {
			own = append(own, id)
		}
	}
	return own, nil
}

// switcherWorkspacesInOrder puts a person's workspaces in the order they
// dragged them to: those it names first, as it names them, the rest after in
// their own order.
func switcherWorkspacesInOrder(workspaces []switcherListWorkspace, order []string) {
	at := make(map[string]int, len(order))
	for index, id := range order {
		at[id] = index
	}
	rank := func(id string) int {
		if index, named := at[id]; named {
			return index
		}
		return len(order)
	}
	sort.SliceStable(workspaces, func(left, right int) bool {
		return rank(workspaces[left].ID) < rank(workspaces[right].ID)
	})
}
