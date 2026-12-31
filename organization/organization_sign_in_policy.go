package organization

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's owner may ask its members to sign in with a password and
// 2-step verification rather than by a registered device (the organization's
// policy comes first). Its members then can't join a device with a code, and
// a sign-in of theirs that hasn't gone through both — a device they joined
// so, a password's sign-in without 2-step verification — is held to its
// first steps until it has: choosing a password, turning on 2-step
// verification, or confirming it with the authenticator's code
// (internal/app/account_two_step_enrolment.go). Turning it on signs no one
// out, so a member who never had a password goes on from the device in
// hand; the setting says how many members have those steps ahead. Owners and
// guests are not asked, as single sign-on's enforcement leaves them, so no
// owner is locked out. Single sign-on only is the SAML provider's own
// enforcement.

const (
	organizationSignInPolicyPath         = "/organizations/{organizationId}/sign-in-policy"
	organizationSignInPolicyMaxBodyBytes = 1 << 10
	organizationSignInPasswordTwoStep    = "password_two_step"
)

// organizationSignInPolicy is whether the organization asks for a password
// and 2-step verification.
type organizationSignInPolicy struct {
	PasswordTwoStep bool `json:"passwordTwoStep"`
}

// organizationSignInPolicyState is the policy as answered, with how many of
// the members it asks have no password or no 2-step verification yet.
type organizationSignInPolicyState struct {
	PasswordTwoStep bool `json:"passwordTwoStep"`
	MembersToSetUp  int  `json:"membersToSetUp"`
}

func registerOrganizationSignInPolicyRoutes(event *core.ServeEvent) {
	event.Router.GET(leafen.APIRoot+organizationSignInPolicyPath, readOrganizationSignInPolicy)
	event.Router.PUT(leafen.APIRoot+organizationSignInPolicyPath, updateOrganizationSignInPolicy).
		Bind(leafen.RouteBodyLimit(organizationSignInPolicyMaxBodyBytes))
}

func authorizeOrganizationSignInPolicy(event *core.RequestEvent) (leafen.OrganizationAuthorization, bool) {
	user, ok := leafen.AuthenticatedUser(event)
	if !ok {
		_ = leafen.APIError(event, http.StatusUnauthorized, leafen.ErrorCodeUnauthorized, "Login required.")
		return leafen.OrganizationAuthorization{}, false
	}
	organizationID := strings.TrimSpace(event.Request.PathValue("organizationId"))
	authorization, err := leafen.AuthorizeOrganization(event.App, user.Id, organizationID, leafen.PermissionOrganizationOwner)
	if err != nil {
		_ = organizationSignInPolicyError(event, err, "authorization")
		return leafen.OrganizationAuthorization{}, false
	}
	return authorization, true
}

func loadOrganizationSignInPolicy(app core.App, organizationID string) (organizationSignInPolicyState, error) {
	policy := organizationSignInPolicyState{}
	err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM {{leafen_organization_sign_in_policies}}
			WHERE [[organization_id]] = {:organizationId} AND [[policy]] = {:policy}) > 0,
		(SELECT COUNT(*) FROM {{leafen_organization_memberships}} [[membership]]
			WHERE [[membership]].[[organization]] = {:organizationId} AND [[membership]].[[status]] = 'active'
				AND [[membership]].[[role]] NOT IN ('owner', 'guest')
				AND (`+leafen.AccountOwesPasswordSQL("[[membership]].[[user]]")+`
					OR NOT EXISTS (SELECT 1 FROM {{leafen_auth_mfa_factors}} [[factor]]
						WHERE [[factor]].[[owner_id]] = [[membership]].[[user]] AND [[factor]].[[type]] = 'totp'
							AND [[factor]].[[verified_at]] > 0)))`).
		Bind(dbx.Params{"organizationId": organizationID, "policy": organizationSignInPasswordTwoStep}).
		Row(&policy.PasswordTwoStep, &policy.MembersToSetUp)
	return policy, err
}

func readOrganizationSignInPolicy(event *core.RequestEvent) error {
	authorization, ok := authorizeOrganizationSignInPolicy(event)
	if !ok {
		return nil
	}
	policy, err := loadOrganizationSignInPolicy(event.App, authorization.OrganizationID)
	if err != nil {
		return organizationSignInPolicyError(event, err, "read")
	}
	return event.JSON(http.StatusOK, policy)
}

// updateOrganizationSignInPolicy turns the requirement on or off; turning it
// on holds its members' sign-ins that haven't gone through a password and
// 2-step verification to those steps, signing none out.
func updateOrganizationSignInPolicy(event *core.RequestEvent) error {
	authorization, ok := authorizeOrganizationSignInPolicy(event)
	if !ok {
		return nil
	}
	input := organizationSignInPolicy{}
	if err := event.BindBody(&input); err != nil {
		return leafen.APIError(event, http.StatusBadRequest, leafen.ErrorCodeOrganizationSettingsInvalid,
			leafen.RefusalMessage("Check the login policy.", leafen.RequestBodyProblem("login policy", err)))
	}
	now := time.Now().UTC().UnixMilli()
	change := func(txApp core.App) error {
		statement := `DELETE FROM {{leafen_organization_sign_in_policies}} WHERE [[organization_id]] = {:organizationId}`
		if input.PasswordTwoStep {
			statement = `INSERT INTO {{leafen_organization_sign_in_policies}}
				([[organization_id]], [[policy]], [[updated_by]], [[updated_at]])
				VALUES ({:organizationId}, {:policy}, {:updatedBy}, {:now})
				ON CONFLICT ([[organization_id]]) DO UPDATE SET [[policy]] = excluded.[[policy]],
					[[updated_by]] = excluded.[[updated_by]], [[updated_at]] = excluded.[[updated_at]]
				WHERE [[policy]] IS NOT excluded.[[policy]]`
		}
		result, err := txApp.DB().NewQuery(statement).Bind(dbx.Params{
			"organizationId": authorization.OrganizationID, "policy": organizationSignInPasswordTwoStep,
			"updatedBy": authorization.PrincipalID, "now": now,
		}).Execute()
		if err != nil {
			return err
		}
		// The requirement as it is already is no change: nothing written and no audit line, as an
		// organization settings change that leaves its settings as they are.
		if changed, err := result.RowsAffected(); err != nil || changed == 0 {
			return err
		}
		return leafen.RecordOrganizationAuditEvent(txApp, leafen.OrganizationAuditEvent{
			OrganizationID: authorization.OrganizationID, ActorID: authorization.PrincipalID,
			Action: "organization.sign_in_policy.update", TargetType: "organization", TargetID: authorization.OrganizationID,
			Metadata: map[string]any{"changes": []map[string]any{
				{"setting": organizationSignInPasswordTwoStep, "from": !input.PasswordTwoStep, "to": input.PasswordTwoStep},
			}}, OccurredAt: now,
		})
	}
	// A key's call asks its person only for a change that would be made
	// (internal/app/user_key_acting_ask.go).
	err := leafen.RehearseBeforeAsking(event, change)
	if err == nil {
		if asked, askErr := leafen.AskBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(change)
	}
	if err != nil {
		return organizationSignInPolicyError(event, err, "write")
	}
	if input.PasswordTwoStep {
		// The pages open on a sign-in it now holds close until its steps are done.
		leafen.RecheckCollaborationAccessAfterCommit(event.App)
	}
	policy, err := loadOrganizationSignInPolicy(event.App, authorization.OrganizationID)
	if err != nil {
		return organizationSignInPolicyError(event, err, "read")
	}
	return event.JSON(http.StatusOK, policy)
}

// passwordTwoStepAsked says whether an organization the person is an active
// member of — not its owner or a guest — asks for a password and 2-step
// verification. It keeps them from joining a device with a code
// (deviceSignInAllowed) and holds a sign-in of theirs to the steps it hasn't
// gone through (internal/app/account_two_step_enrolment.go).
func passwordTwoStepAsked(app core.App, userID string) (bool, error) {
	asked := 0
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_organization_memberships}} [[membership]]
		JOIN {{leafen_organization_sign_in_policies}} [[policy]] ON [[policy]].[[organization_id]] = [[membership]].[[organization]]
		WHERE [[membership]].[[user]] = {:userId} AND [[membership]].[[status]] = 'active'
			AND [[membership]].[[role]] NOT IN ('owner', 'guest') AND [[policy]].[[policy]] = {:policy}`).
		Bind(dbx.Params{"userId": userID, "policy": organizationSignInPasswordTwoStep}).Row(&asked)
	return asked > 0, err
}

// deviceSignInAllowed refuses a registered device's sign-in to a member of
// an organization that asks for a password and 2-step verification.
func deviceSignInAllowed(app core.App, userID string) error {
	asked, err := passwordTwoStepAsked(app, userID)
	if err != nil {
		return err
	}
	if asked {
		return leafen.ErrDeviceSignInRestricted
	}
	return nil
}

func organizationSignInPolicyError(event *core.RequestEvent, err error, stage string) error {
	if leafen.IsPermissionDenied(err) || errors.Is(err, sql.ErrNoRows) {
		return leafen.OrganizationRefused(event, err)
	}
	return leafen.APIErrorWithCause(
		event, http.StatusInternalServerError, leafen.ErrorCodeOrganizationSettingsInvalid,
		"Couldn't process the login policy.", "organization_sign_in_policy", stage,
		leafen.ErrorCodeOrganizationSettingsInvalid, err,
	)
}
