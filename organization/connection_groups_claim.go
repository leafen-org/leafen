package organization

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How a connection takes the groups its sign-ins' claim says
// (internal/app/sso_groups_claim.go): whether it does, the claim's name, the
// prefix of the groups taken, and how long a place a sign-in gives lasts.
// Turned off, the groups it filled stay and their people go as their places
// run out; the directory on over SCIM does the same.

var errGroupsClaimInvalid = errors.New(leafen.ErrorCodeSSOGroupsClaimInvalid)

func registerConnectionGroupsClaimRoutes(event *core.ServeEvent) {
	event.Router.PUT(leafen.APIRoot+"/admin/sso/connections/{connectionId}/groups-claim", setConnectionGroupsClaimRoute).
		Bind(leafen.RouteBodyLimit(leafen.SCIMMaxBodyBytes))
}

// groupsClaimAfter is the settings an input leaves: what it doesn't name
// stays as it was.
func groupsClaimAfter(settings leafen.SSOGroupsClaimSettings, input leafen.SSOGroupsClaimInput) (leafen.SSOGroupsClaimSettings, error) {
	if input.Enabled != nil {
		settings.Enabled = leafen.BoolInt(*input.Enabled)
	}
	if input.Claim != nil {
		settings.Claim = strings.TrimSpace(*input.Claim)
	}
	if input.Prefix != nil {
		settings.Prefix = strings.TrimSpace(*input.Prefix)
	}
	if input.ValidDays != nil {
		settings.ValidDays = *input.ValidDays
	}
	switch {
	case settings.Claim == "" || utf8.RuneCountInString(settings.Claim) > leafen.SSOGroupsClaimNameRunes:
		return settings, leafen.Refuse(errGroupsClaimInvalid, "claim is the claim's name, 1 to %d characters", leafen.SSOGroupsClaimNameRunes)
	case utf8.RuneCountInString(settings.Prefix) > leafen.SSOGroupsClaimPrefixRunes:
		return settings, leafen.Refuse(errGroupsClaimInvalid, "prefix is at most %d characters", leafen.SSOGroupsClaimPrefixRunes)
	case settings.ValidDays < 1 || settings.ValidDays > leafen.SSOGroupsClaimValidDaysMost:
		return settings, leafen.Refuse(errGroupsClaimInvalid, "validDays is 1 to %d", leafen.SSOGroupsClaimValidDaysMost)
	}
	return settings, nil
}

func saveConnectionGroupsClaim(app core.App, access ssoConnectionAccess, input leafen.SSOGroupsClaimInput) (changed bool, err error) {
	err = app.RunInTransaction(func(txApp core.App) error {
		before, err := leafen.ReadSSOGroupsClaimSettings(txApp, access.ConnectionID)
		if err != nil {
			return err
		}
		after, err := groupsClaimAfter(before, input)
		if err != nil || after == before {
			return err
		}
		changed = true
		if _, err := txApp.DB().NewQuery(`INSERT INTO {{leafen_sso_groups_claims}}
				([[connection_id]], [[enabled]], [[claim]], [[prefix]], [[valid_days]], [[updated_by]], [[created_at]], [[updated_at]])
			VALUES ({:connection}, {:enabled}, {:claim}, {:prefix}, {:days}, {:actor}, {:now}, {:now})
			ON CONFLICT ([[connection_id]]) DO UPDATE SET [[enabled]] = excluded.[[enabled]], [[claim]] = excluded.[[claim]],
				[[prefix]] = excluded.[[prefix]], [[valid_days]] = excluded.[[valid_days]], [[revision]] = [[revision]] + 1,
				[[updated_by]] = excluded.[[updated_by]], [[updated_at]] = excluded.[[updated_at]]`).Bind(dbx.Params{
			"connection": access.ConnectionID, "enabled": after.Enabled, "claim": after.Claim, "prefix": after.Prefix, "days": after.ValidDays,
			"actor": access.PrincipalID, "now": time.Now().UTC().UnixMilli(),
		}).Execute(); err != nil {
			return err
		}
		return recordConnectionAudit(txApp, access.ConnectionID, access.PrincipalID, "claim.configuration.updated", "connection", access.ConnectionID, nil)
	})
	return changed, err
}

func setConnectionGroupsClaimRoute(event *core.RequestEvent) error {
	access, ok := authorizeSSOConnection(event)
	if !ok {
		return nil
	}
	input := leafen.SSOGroupsClaimInput{}
	if err := event.BindBody(&input); err != nil {
		return groupsClaimError(event, leafen.BodyRefusal(errGroupsClaimInvalid, "groups claim", err), "groups-claim-bind")
	}
	if input == (leafen.SSOGroupsClaimInput{}) {
		return groupsClaimError(event, leafen.Refuse(errGroupsClaimInvalid, "name what to change: enabled, claim, prefix or validDays"), "groups-claim-empty")
	}
	// A key's call asks its person only for a change that would be made
	// (internal/app/user_key_acting_ask.go).
	if err := leafen.RehearseBeforeAsking(event, func(txApp core.App) error {
		_, err := saveConnectionGroupsClaim(txApp, access, input)
		return err
	}); err != nil {
		return groupsClaimError(event, err, "groups-claim-write")
	}
	if asked, err := leafen.AskBeforeActing(event); asked {
		return err
	}
	changed, err := saveConnectionGroupsClaim(event.App, access, input)
	if err != nil {
		return groupsClaimError(event, err, "groups-claim-write")
	}
	if !changed {
		leafen.AdministratorRequestChangedNothing(event)
	}
	response, err := leafen.SSOGroupsClaimOf(event.App, access.ConnectionID)
	if err != nil {
		return ssoAPIError(event, err, "groups-claim-reread")
	}
	return event.JSON(http.StatusOK, response)
}

func groupsClaimError(event *core.RequestEvent, err error, stage string) error {
	if errors.Is(err, errGroupsClaimInvalid) {
		return leafen.APIErrorWithCause(event, http.StatusBadRequest, leafen.ErrorCodeSSOGroupsClaimInvalid,
			leafen.RefusalMessage("Check the groups claim's settings.", leafen.RefusalReason(err)),
			"sso_connections", stage, leafen.ErrorCodeSSOGroupsClaimInvalid, err)
	}
	return ssoAPIError(event, err, stage)
}
