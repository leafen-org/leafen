package app

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
)

// Who of the server's accounts is a guest of it, from outside the company it
// belongs to: one answer for every service beside the documents
// (account.Account.Guest), so that none of them shows a page's guest the
// company's people, nor takes someone from outside for one of them. The
// documents' part is read here, and each service that has members of its own
// says its part (account.Standings); whoever knows them a member anywhere
// makes them one of the company.
//
// Being let into a workspace makes someone one of the company only by the
// company's own word (service_account_letting_in.go): whoever has an account
// may start a workspace and bring others into it, someone from outside too,
// whose workspace says of no one that they are the company's. A workspace of
// one's own doesn't either, for whom an invitation made an account — to a
// page, or a service's own: the first sign-in starts one for whoever has
// none.
//
// Someone in nothing goes by how their account came to be
// (account_belongings.go): one the company made or let sign up stays the
// company's when a page is shared with them, which makes them no more than
// its organization's guest. The company making them a guest of its
// organization (guest_words.go), or a service's administrators one there, is
// a word on them all the same, and stands.

// workspaceMemberSQL is true of an account, the expression, that owns or is
// a member of a workspace of the documents: one the license counts a seat
// for (commercialLicenseMembers).
func workspaceMemberSQL(user string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[member_of]] WHERE [[member_of]].[[user_id]] = ` + user + `)
		OR EXISTS (SELECT 1 FROM {{leafen_workspaces}} [[owned]] WHERE [[owned]].[[deletion_job_id]] = ''
			AND ([[owned]].[[workspace_owner]] = ` + user + ` OR ([[owned]].[[workspace_owner]] = '' AND [[owned]].[[owner]] = ` + user + `))))`
}

// ownWorkspaceSQL is true of an account that is in a workspace it started,
// as its owner or, once it passed on, a member of it.
func ownWorkspaceSQL(user string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_workspaces}} [[started]] WHERE [[started]].[[owner]] = ` + user + ` AND [[started]].[[app_install_id]] = ''
		AND ([[started]].[[workspace_owner]] IN ('', ` + user + `) AND [[started]].[[deletion_job_id]] = ''
			OR EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[still_in]] WHERE [[still_in]].[[workspace_id]] = [[started]].[[id]] AND [[still_in]].[[user_id]] = ` + user + `)))`
}

// companyAddressSQL is true of an account that holds an address proven
// theirs on one of the server's verified domains: one of the company's own.
func companyAddressSQL(user string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_account_emails}} [[company_address]] WHERE [[company_address]].[[user_id]] = ` + user + `
		AND ` + provenAccountEmailSQL("[[company_address]].") + `
		AND lower(substr([[company_address]].[[email]], instr([[company_address]].[[email]], '@') + 1)) IN (` + serverVerifiedDomainsSQL() + `))`
}

// accountBelonging is what the documents know of where an account belongs,
// but for who let it in where (service_account_letting_in.go).
type accountBelonging struct {
	ID string `db:"id"`
	// Administrator is the server's.
	Administrator bool `db:"administrator"`
	// OwnWorkspace is in a workspace it started.
	OwnWorkspace bool `db:"own_workspace"`
	// OrganizationGuest is in an organization as its guest, as whoever a page
	// was shared with is, from then on.
	OrganizationGuest bool `db:"organization_guest"`
	// MadeGuest is one the company made a guest of an organization, by its
	// word on them (guest_words.go).
	MadeGuest bool `db:"made_guest"`
	// CompanyAddress holds a proven address of the company's.
	CompanyAddress bool `db:"company_address"`
	// Belongs is whether the account came as the company's own
	// (accountOfCompany) or from outside (accountFromOutside), "" where
	// nothing is kept of it (account_belongings.go).
	Belongs string `db:"belongs"`
	// AsBefore is one an update held (accountBelongsHeld), chosen for since
	// or not: kept as the company's, it is, whatever a service says, as it was.
	AsBefore bool `db:"as_before"`
	// JoinKind is the kind of invitation that made the account, "" for none,
	// and JoinService the service whose own it was (account_joins.go).
	JoinKind    string `db:"join_kind"`
	JoinService string `db:"join_service"`
}

// accountBelongingColumns reads an accountBelonging of the account the
// expression names.
func accountBelongingColumns(user string) string {
	return user + ` AS [[id]], EXISTS (SELECT 1 FROM {{leafen_administrators}} [[admin]] WHERE [[admin]].[[user_id]] = ` + user + `) AS [[administrator]],
		` + ownWorkspaceSQL(user) + ` AS [[own_workspace]], ` + organizationGuestSQL(user) + ` AS [[organization_guest]],
		` + guestWordSQL(user) + ` AS [[made_guest]],
		` + companyAddressSQL(user) + ` AS [[company_address]], ` + accountBelongsSQL(user) + ` AS [[belongs]],
		EXISTS (SELECT 1 FROM {{` + accountBelongingsTable + `}} [[held_belonging]] WHERE [[held_belonging]].[[user_id]] = ` + user + ` AND [[held_belonging]].[[held]] = 1) AS [[as_before]],
		COALESCE((SELECT [[came]].[[kind]] FROM {{leafen_account_joins}} [[came]] WHERE [[came]].[[user_id]] = ` + user + `), '') AS [[join_kind]],
		COALESCE((SELECT [[came]].[[service]] FROM {{leafen_account_joins}} [[came]] WHERE [[came]].[[user_id]] = ` + user + `), '') AS [[join_service]]`
}

// invitedToService is whether a service's own invitation made the account.
func (belonging accountBelonging) invitedToService() bool {
	return belonging.JoinKind == accountJoinServiceEmail || belonging.JoinKind == accountJoinServiceLink
}

// guest is the one place it is decided who is a guest of the server, from
// where the documents and the services have them, letIn being whether the
// company let them into something (accountsLetIn).
func (belonging accountBelonging) guest(letIn bool, said serviceStandings) bool {
	_, stranger := said.strangers[belonging.ID]
	if belonging.Administrator || belonging.CompanyAddress || letIn || said.members[belonging.ID] && !stranger {
		return false
	}
	if stranger {
		return true
	}
	// The company's making them a guest says more than how they came, or a workspace of their own.
	outside, toService := belonging.MadeGuest || belonging.Belongs == accountFromOutside, belonging.invitedToService()
	if belonging.OwnWorkspace && !outside && !toService {
		return false
	}
	if belonging.Belongs == accountOfCompany && !belonging.MadeGuest && (belonging.AsBefore || !said.guests[belonging.ID]) {
		return false
	}
	return outside || belonging.OrganizationGuest || said.guests[belonging.ID] || toService && said.silent[belonging.JoinService]
}

// serviceStandings is what the services said of some accounts: who is a
// member of one, who a guest, and which services couldn't say.
type serviceStandings struct {
	members, guests, silent map[string]bool
	// strangers are those whom only having signed up says anything of, by whom
	// an invitation let them in, "" for no one: set where that isn't the
	// company's word (companyKnows).
	strangers map[string]string
}

// askServiceStandings asks each service that has members of its own how the
// accounts stand in it.
func askServiceStandings(ctx context.Context, app core.App, userIDs []string) serviceStandings {
	said := serviceStandings{members: map[string]bool{}, guests: map[string]bool{}, silent: map[string]bool{}}
	if len(userIDs) == 0 {
		return said
	}
	for _, service := range mountedServices {
		if service.Standings.Of == nil {
			continue
		}
		// A service turned off says nothing of anyone: whoever came by its
		// invitations stays a guest, as while it doesn't answer (service_switches.go).
		if !ServiceOn(service.Name) {
			said.silent[service.Name] = true
			continue
		}
		standings, err := answerInTime(ctx, func(ctx context.Context) (map[string]account.Standing, error) {
			return service.Standings.Of(ctx, userIDs)
		})
		if err != nil {
			said.silent[service.Name] = true
		}
		noteSilentStanding(ctx, app, service.Name, err)
		for userID, standing := range standings {
			switch standing {
			case account.StandsAsMember:
				said.members[userID] = true
			case account.StandsAsGuest:
				said.guests[userID] = true
			}
		}
	}
	// An administrator who said someone is from outside knew them for a member
	// who came by themselves: that word stands while a service can't say so again.
	chosen := chosenOutside(ctx, app, said.members)
	came, known := cameAlone(ctx, app, chosen)
	for _, id := range chosen {
		if came[id] || !known {
			delete(said.members, id)
		}
	}
	return said
}

// chosenOutside are those of the services' members an administrator chose for
// as from outside (chooseAccountBelongings): none, or a few.
func chosenOutside(ctx context.Context, app core.App, members map[string]bool) []string {
	chosen := []string{}
	if len(members) == 0 {
		return chosen
	}
	// dropped read: unread, they stand as the services say, as before the choice
	encoded, err := json.Marshal(slices.Sorted(maps.Keys(members)))
	if err == nil {
		err = app.DB().NewQuery(`SELECT [[user_id]] FROM {{` + accountBelongingsTable + `}} WHERE [[belongs]] = '` + accountFromOutside + `'
			AND [[why]] = '` + accountBelongsChosen + `' AND [[user_id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
			WithContext(ctx).Bind(dbx.Params{"ids": string(encoded)}).Column(&chosen)
	}
	if err != nil {
		app.Logger().Warn("leafen: whom an administrator said is from outside couldn't be read", "error", err)
	}
	return chosen
}

// cameAlone says which of some of the services' members no service's own
// people let in (account.Standings' Alone): not one a service that says so
// says it isn't. known is false, and none is said, while a service can't say.
func cameAlone(ctx context.Context, app core.App, ids []string) (alone map[string]bool, known bool) {
	alone = map[string]bool{}
	if len(ids) == 0 {
		return alone, true
	}
	members := map[string]int{}
	for _, service := range servicesOn() {
		if service.Standings.Of == nil {
			continue
		}
		stand, err := answerInTime(ctx, func(ctx context.Context) (map[string]account.Standing, error) { return service.Standings.Of(ctx, ids) })
		came := map[string]bool{}
		if err == nil && service.Standings.Alone != nil {
			came, err = answerInTime(ctx, func(ctx context.Context) (map[string]bool, error) { return service.Standings.Alone(ctx, ids) })
		}
		noteSilentStanding(ctx, app, service.Name, err)
		if err != nil {
			return map[string]bool{}, false
		}
		for id, standing := range stand {
			if standing != account.StandsAsMember {
				continue
			}
			members[id]++
			alone[id] = came[id] && (alone[id] || members[id] == 1)
		}
	}
	maps.DeleteFunc(alone, func(_ string, only bool) bool { return !only })
	return alone, true
}

// noteSilentStanding records that a service couldn't say how accounts stand
// in it, once until it says again: it is asked at each read of the accounts.
// One under maintenance can't, which the server said as it started, with why.
func noteSilentStanding(ctx context.Context, app core.App, service string, err error) {
	key := "leafen.silentStanding." + service
	if err == nil {
		app.Store().Remove(key)
		return
	}
	if ctx.Err() != nil || app.Store().Has(key) || datafiles.Maintenance(service) != nil {
		return
	}
	app.Store().Set(key, true)
	logDurableJobDiagnostic(app, errorCodeAdministratorReadFailed, newDiagnosticReference(), "", "service_accounts.standing", service, err)
}

// serviceStandingsVersion changes with any service's word of how accounts
// stand in it, and as one stops or starts saying.
func serviceStandingsVersion(ctx context.Context) string {
	versions := []string{}
	for _, service := range servicesOn() {
		if service.Standings.Of == nil || service.Standings.Version == nil {
			continue
		}
		version, err := answerInTime(ctx, service.Standings.Version)
		if err != nil {
			version = "?"
		}
		versions = append(versions, service.Name+":"+version)
	}
	return strings.Join(versions, ",")
}

// ofCompany is whether someone who came by a service's invitation is one of
// the company's own (account.Arrival.Company): by an address proven theirs
// on its verified domains, or because anyone may sign up here.
func ofCompany(ctx context.Context, app core.App, userID string) (bool, error) {
	settings, err := loadAdministratorSettings(app)
	if err != nil {
		return false, err
	}
	if settings.SignupPolicy == administratorSignupPolicyPublic {
		return true, nil
	}
	company := false
	err = app.DB().NewQuery(`SELECT ` + companyAddressSQL("{:user}")).Bind(dbx.Params{"user": userID}).WithContext(ctx).Row(&company)
	return company, err
}
