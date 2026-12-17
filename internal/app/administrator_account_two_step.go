package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An administrator turns off another account's 2-step verification when its
// person lost the authenticator and its recovery codes — the last way back
// for someone an organization asks for 2-step verification. It is the
// server's command's `leafen account reset-password --turn-off-two-step`, on
// the server's screen (Server admin › Users, the account's row) and
// through the API an agent calls: the account's authenticator, recovery
// codes and open 2-step sign-ins go (turnOffAccountTwoStep), the account's
// audit log keeps who did it, and its person is told by mail. An agent's
// call asks its person first, as every change of another account does
// (user_key_write_routes.go). The person turns it on again in their account's
// settings.

var errAdministratorAccountTwoStepOff = errors.New(errorCodeAdministratorAccountTwoStepOff)

const errorCodeAdministratorAccountTwoStepOff = "LEAFEN_ADMINISTRATOR_ACCOUNT_TWO_STEP_OFF"

func turnOffAdministratorAccountTwoStep(event *core.RequestEvent) error {
	input := administratorAccountMutationInput{}
	if err := event.BindBody(&input); err != nil {
		return administratorAccountBodyError(event, "account change", err, "two-step-bind")
	}
	actor, _ := authenticatedUser(event)
	return applyAdministratorAccountMutation(event, input.RequestID, input.ExpectedRevision, "two-step-off", "",
		func(txApp core.App, targetID string, state storedAdministratorAccountState) (string, error) {
			on, err := accountTwoStepOn(txApp, targetID)
			if err != nil {
				return "", err
			}
			if !on {
				return "", errAdministratorAccountTwoStepOff
			}
			if err := turnOffAccountTwoStep(txApp, targetID); err != nil {
				return "", err
			}
			// Its person is told once the change is kept: never for a rehearsal before asking.
			if transaction := txApp.TxInfo(); transaction != nil && actor != nil {
				facts := requestNoticeFacts(event)
				facts.ByAdministrator = accountLabel(actor)
				transaction.OnComplete(func(err error) error {
					if err == nil {
						if notice, ok := accountSecurityNoticeOf(event.App, targetID, securityChangeTwoStepOff, facts, event.Request); ok {
							sendAccountSecurityNoticeSoon(event.App, notice)
						}
					}
					return err
				})
			}
			return state.Status, nil
		})
}

// accountTwoStepOn says whether an account has a confirmed authenticator.
func accountTwoStepOn(app core.App, userID string) (bool, error) {
	on := 0
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_auth_mfa_factors}}
		WHERE [[owner_id]] = {:userId} AND [[verified_at]] > 0)`).Bind(dbx.Params{"userId": userID}).Row(&on)
	return on == 1, err
}

// turnOffAccountTwoStep takes an account's 2-step verification away: its
// authenticators, recovery codes and the 2-step sign-ins still open.
func turnOffAccountTwoStep(app core.App, userID string) error {
	for _, table := range []string{authMFAChallengesTable, authMFARecoveryCodesTable, authMFAFactorsTable} {
		if _, err := app.DB().Delete(table, dbx.HashExp{"owner_id": userID}).Execute(); err != nil {
			return err
		}
	}
	return nil
}
