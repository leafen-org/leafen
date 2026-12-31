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

// The server's verified domains, which its administrator adds, verifies,
// gives to an SSO connection or none, and takes away (the server management
// page's single sign-on section). A domain is on the list once: one an SSO
// connection holds is refused to another, so no two connections sign in the
// same people.

var (
	errServerDomainInvalid  = errors.New(leafen.ErrorCodeSSODomainInvalid)
	errServerDomainTaken    = errors.New(leafen.ErrorCodeSSODomainTaken)
	errServerDomainNotFound = errors.New(leafen.ErrorCodeSSODomainNotFound)
)

func registerServerDomainRoutes(event *core.ServeEvent) {
	event.Router.POST(leafen.APIRoot+"/admin/sso/domains", addServerDomainRoute)
	event.Router.POST(leafen.APIRoot+"/admin/sso/domains/{domain}/verify", verifyServerDomainRoute)
	event.Router.PATCH(leafen.APIRoot+"/admin/sso/domains/{domain}", moveServerDomainRoute)
	event.Router.DELETE(leafen.APIRoot+"/admin/sso/domains/{domain}", removeServerDomainRoute)
}

func serverDomainResponse(row storedServerDomain) leafen.ServerDomainResponse {
	response := leafen.ServerDomainResponse{
		Domain: row.Domain, ConnectionID: row.ConnectionID, Status: row.Status, VerifiedAt: row.VerifiedAt,
	}
	if row.Status == leafen.SAMLDomainPending && row.Challenge != "" {
		response.RecordName = "_leafen-challenge." + row.Domain
		response.RecordValue = row.Challenge
		response.VerificationRecord = samlDomainVerificationRecord(row.Domain, row.Challenge)
		if row.CheckedAt > 0 {
			response.VerificationCheckedAt = row.CheckedAt
			response.VerificationErrorCode, response.VerificationFound = row.CheckCode, row.CheckFound
		}
	}
	return response
}

// requireSSOConnection is a connection that is there, or errSSOConnectionNotFound
// — as the server's own groups are (leafen.ServerCompanyGroupsID), which are
// under no connection.
func requireSSOConnection(app core.App, connectionID string) error {
	var found int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_sso_connections}} WHERE [[id]] = {:id} AND ` + leafen.SSOConnectionRowSQL("[[id]]")).
		Bind(dbx.Params{"id": connectionID}).Row(&found); err != nil {
		return err
	}
	if found != 1 {
		return leafen.ErrSSOConnectionNotHeld
	}
	return nil
}

func addServerDomainRoute(event *core.RequestEvent) error {
	input := leafen.ServerDomainInput{}
	if err := event.BindBody(&input); err != nil {
		return ssoAPIError(event, errServerDomainInvalid, "domain-bind")
	}
	// A request without what it needs is told which (internal/app/api_missing_input.go).
	if strings.TrimSpace(input.Domain) == "" {
		return leafen.RefuseMissingInput(event, leafen.ErrorCodeSSODomainInvalid, "domain", "the domain name to add, such as example.com.")
	}
	domain, err := leafen.NormalizeOrganizationDomain(input.Domain)
	if err != nil {
		return ssoAPIError(event, errServerDomainInvalid, "domain-normalize")
	}
	connectionID := strings.TrimSpace(input.ConnectionID)
	var stored storedServerDomain
	added := false
	err = event.App.RunInTransaction(func(txApp core.App) error {
		if connectionID != "" {
			if err := requireSSOConnection(txApp, connectionID); err != nil {
				return err
			}
		}
		token, err := leafen.NewAuthProviderToken("ldv_", 24)
		if err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		if added, err = addServerDomain(txApp, domain, connectionID, samlDomainChallengePrefix+token, now); err != nil {
			return err
		}
		if stored, err = serverDomain(txApp, domain); err != nil {
			return err
		}
		// One on the list already stays as it is — verified, or pending under
		// the record already given — and another connection's is refused.
		if !added && stored.ConnectionID != connectionID {
			return errServerDomainTaken
		}
		return nil
	})
	if err != nil {
		return ssoAPIError(event, err, "domain-add")
	}
	status := http.StatusCreated
	if !added {
		status = http.StatusOK
		leafen.AdministratorRequestChangedNothing(event)
	}
	return event.JSON(status, serverDomainResponse(stored))
}

// verifyServerDomainRoute looks the domain's record up: one that holds its
// challenge verifies it, and one that doesn't is kept on the domain with
// what was found instead and answered, not refused.
func verifyServerDomainRoute(event *core.RequestEvent) error {
	domain, err := leafen.NormalizeOrganizationDomain(event.Request.PathValue("domain"))
	if err != nil {
		return ssoAPIError(event, errServerDomainNotFound, "verify-domain")
	}
	stored, err := serverDomain(event.App, domain)
	if errors.Is(err, sql.ErrNoRows) {
		return ssoAPIError(event, errServerDomainNotFound, "verify-read")
	}
	if err != nil {
		return ssoAPIError(event, err, "verify-read")
	}
	if stored.Status == leafen.SAMLDomainVerified {
		leafen.AdministratorRequestChangedNothing(event)
		return event.JSON(http.StatusOK, serverDomainResponse(stored))
	}
	// Whoever keeps the domain's name servers reads the name asked for.
	if held, err := leafen.HeldBeforeServerUses(event, domain); held {
		return err
	}
	now := time.Now().UTC().UnixMilli()
	// The domain's name servers answer in their own time; kept after it is the one domain.
	leafen.GiveTurnsBack(event.Request)
	code, found := checkDomainChallenge(event.Request.Context(), domain, stored.Challenge)
	err = event.App.RunInTransaction(func(txApp core.App) error {
		if code != "" {
			return recordServerDomainCheck(txApp, domain, code, found, now)
		}
		if err := markServerDomainVerified(txApp, domain, stored.Challenge, now); err != nil {
			return err
		}
		if err := recordServerDomainCheck(txApp, domain, "", "", now); err != nil {
			return err
		}
		return enforceConnectionSSOOnDomain(txApp, stored.ConnectionID)
	})
	if err != nil {
		return ssoAPIError(event, err, "verify-write")
	}
	if stored, err = serverDomain(event.App, domain); err != nil {
		return ssoAPIError(event, err, "verify-reread")
	}
	return event.JSON(http.StatusOK, serverDomainResponse(stored))
}

// moveServerDomainRoute gives a domain to a connection, or to none.
func moveServerDomainRoute(event *core.RequestEvent) error {
	domain, err := leafen.NormalizeOrganizationDomain(event.Request.PathValue("domain"))
	if err != nil {
		return ssoAPIError(event, errServerDomainNotFound, "move-domain")
	}
	input := leafen.ServerDomainChangeInput{}
	if err := event.BindBody(&input); err != nil {
		return ssoAPIError(event, errServerDomainInvalid, "move-bind")
	}
	connectionID := strings.TrimSpace(input.ConnectionID)
	var stored storedServerDomain
	err = event.App.RunInTransaction(func(txApp core.App) error {
		current, err := serverDomain(txApp, domain)
		if errors.Is(err, sql.ErrNoRows) {
			return errServerDomainNotFound
		}
		if err != nil {
			return err
		}
		if current.ConnectionID == connectionID {
			stored = current
			leafen.AdministratorRequestChangedNothing(event)
			return nil
		}
		if connectionID != "" {
			if err := requireSSOConnection(txApp, connectionID); err != nil {
				return err
			}
		}
		if err := leafen.NoteCompanyDomainGone(txApp, domain, current.ConnectionID); err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_server_domains}} SET [[connection_id]] = {:connectionId}, [[updated_at]] = {:now}
			WHERE [[domain]] = {:domain}`).Bind(dbx.Params{"connectionId": connectionID, "now": now, "domain": domain}).Execute(); err != nil {
			return err
		}
		if current.Status == leafen.SAMLDomainVerified && connectionID != "" {
			if err := applyManagedUserSessionDeadlines(txApp, connectionID, now); err != nil {
				return err
			}
			if err := enforceConnectionSSOOnDomain(txApp, connectionID); err != nil {
				return err
			}
		}
		stored, err = serverDomain(txApp, domain)
		return err
	})
	if err != nil {
		return ssoAPIError(event, err, "move-write")
	}
	return event.JSON(http.StatusOK, serverDomainResponse(stored))
}

func removeServerDomainRoute(event *core.RequestEvent) error {
	domain, err := leafen.NormalizeOrganizationDomain(event.Request.PathValue("domain"))
	if err != nil {
		return ssoAPIError(event, errServerDomainNotFound, "remove-domain")
	}
	remove := func(txApp core.App) error {
		current, err := serverDomain(txApp, domain)
		if errors.Is(err, sql.ErrNoRows) {
			return errServerDomainNotFound
		}
		if err != nil {
			return err
		}
		if err := leafen.NoteCompanyDomainGone(txApp, domain, current.ConnectionID); err != nil {
			return err
		}
		_, err = txApp.DB().Delete(leafen.ServerDomainsTable, dbx.HashExp{"domain": domain}).Execute()
		return err
	}
	// Its people no longer log in by their company, and it is verified anew
	// before they do: a key's call asks its person
	// (internal/app/user_key_acting_ask.go).
	if err := leafen.RehearseBeforeAsking(event, remove); err != nil {
		return ssoAPIError(event, err, "remove-write")
	}
	if asked, err := leafen.AskBeforeActing(event); asked {
		return err
	}
	if err := event.App.RunInTransaction(remove); err != nil {
		return ssoAPIError(event, err, "remove-write")
	}
	return event.NoContent(http.StatusNoContent)
}

// enforceConnectionSSOOnDomain ends the ways in of the people a connection
// whose single sign-on is required of its domains' people now holds to it,
// once one more domain is its.
func enforceConnectionSSOOnDomain(app core.App, connectionID string) error {
	if connectionID == "" {
		return nil
	}
	enforcement, err := connectionSSOEnforcement(app, connectionID)
	if err != nil || enforcement != leafen.SAMLEnforcementVerifiedDomains {
		return err
	}
	return endAccessForSSOEnforcement(app, connectionID, enforcement)
}
