package app

import (
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether those with full access to a teamspace or a page see the
// part of another's history in what they hold: on until the organization's
// audit managers turn it
// off (account_history.go).

// accountHistoryPolicyOf is an organization's policy, on when never set — a
// policy that couldn't be read is an error, not that default.
func accountHistoryPolicyOf(app core.App, organizationID string) (accountHistoryPolicyResponse, error) {
	stored := struct {
		ScopedView bool `db:"scoped_view"`
		Revision   int  `db:"revision"`
	}{ScopedView: true}
	if _, err := queryOne(app.DB().NewQuery(`SELECT [[scoped_view]], [[revision]] FROM {{leafen_organization_account_history_policies}}
		WHERE [[organization_id]] = {:organization}`).Bind(dbx.Params{"organization": organizationID}), &stored); err != nil {
		return accountHistoryPolicyResponse{}, err
	}
	return accountHistoryPolicyResponse{OrganizationID: organizationID, ScopedView: stored.ScopedView, Revision: stored.Revision}, nil
}

func readAccountHistoryPolicyRoute(event *core.RequestEvent) error {
	authorization, ok := authorizeOrganizationAudit(event)
	if !ok {
		return nil
	}
	policy, err := accountHistoryPolicyOf(event.App, authorization.OrganizationID)
	if err != nil {
		return organizationAuditError(event, err, "account-history-policy")
	}
	return event.JSON(http.StatusOK, policy)
}

// updateAccountHistoryPolicyRoute sets the policy, by those who keep the
// audit log, the change in it.
func updateAccountHistoryPolicyRoute(event *core.RequestEvent) error {
	authorization, ok := authorizeOrganizationAudit(event)
	if !ok {
		return nil
	}
	input := accountHistoryPolicyInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeOrganizationAuditInvalid, refusalMessage("Check the account history policy.", bodyRefusalReason("account history policy", err)))
	}
	var response accountHistoryPolicyResponse
	unchanged := false
	change := func(txApp core.App) error {
		current, err := accountHistoryPolicyOf(txApp, authorization.OrganizationID)
		if err != nil {
			return err
		}
		if current.Revision != input.Revision {
			return errOrganizationPolicyRevisionChanged
		}
		// The policy it has already is no change: no new revision and no line, as an organization settings
		// change that leaves its settings as they are (organization_settings_unchanged.go).
		if unchanged = current.ScopedView == input.ScopedView; unchanged {
			response = current
			return nil
		}
		now := time.Now().UnixMilli()
		response = accountHistoryPolicyResponse{OrganizationID: authorization.OrganizationID, ScopedView: input.ScopedView, Revision: current.Revision + 1}
		if _, err := txApp.DB().NewQuery(`INSERT INTO {{leafen_organization_account_history_policies}}
			([[organization_id]], [[scoped_view]], [[revision]], [[updated_by]], [[updated_at]])
			VALUES ({:organization}, {:scoped}, {:revision}, {:by}, {:now})
			ON CONFLICT ([[organization_id]]) DO UPDATE SET [[scoped_view]] = excluded.[[scoped_view]], [[revision]] = excluded.[[revision]],
				[[updated_by]] = excluded.[[updated_by]], [[updated_at]] = excluded.[[updated_at]]`).
			Bind(dbx.Params{"organization": authorization.OrganizationID, "scoped": input.ScopedView, "revision": response.Revision,
				"by": authorization.PrincipalID, "now": now}).Execute(); err != nil {
			return err
		}
		return insertOrganizationAuditEvent(txApp, organizationAuditEvent{
			OrganizationID: authorization.OrganizationID, ActorID: authorization.PrincipalID, Action: "account_history.policy",
			TargetType: "organization", TargetID: authorization.OrganizationID, OccurredAt: now,
			Metadata: map[string]any{"scopedView": input.ScopedView, "from": current.ScopedView, "to": input.ScopedView},
		})
	}
	// A key's call asks its person only for a change that would be made
	// (user_key_acting_ask.go), none for the policy it has already.
	err := rehearseBeforeAsking(event, change)
	if err == nil {
		if unchanged {
			if held, askErr := askingNoOne(event); held {
				return askErr
			}
		}
		if asked, askErr := askBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(change)
	}
	if err != nil {
		return organizationAuditError(event, err, "account-history-policy")
	}
	return event.JSON(http.StatusOK, response)
}
