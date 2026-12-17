package app

import (
	"context"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
)

// Who of the server's accounts is a guest of it, from outside the company it
// belongs to: one answer for every service beside the documents
// (account.Account.Guest), so that none of them shows a page's guest the
// company's people, nor takes someone from outside for one of them. The
// documents' part is read here, and each service that has members of its own
// says its part (account.Standings); whoever knows them a member anywhere
// makes them one of the company.
//
// A member is who the license counts a seat for (workspaceMemberSQL), but
// for a workspace of one's own: the first sign-in starts one for whoever has
// none, so someone whose invitation made their account — to a page, or a
// service's own — isn't a member by having started it, only by what another
// let them into.

// workspaceMemberSQL is true of an account, the expression, that owns or is
// a member of a workspace of the documents: one the license counts a seat
// for (commercialLicenseMembers).
func workspaceMemberSQL(user string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[member_of]] WHERE [[member_of]].[[user_id]] = ` + user + `)
		OR EXISTS (SELECT 1 FROM {{leafen_workspaces}} [[owned]] WHERE [[owned]].[[deletion_job_id]] = ''
			AND ([[owned]].[[workspace_owner]] = ` + user + ` OR ([[owned]].[[workspace_owner]] = '' AND [[owned]].[[owner]] = ` + user + `))))`
}

// madeMemberSQL is true of an account that another made a member: of a
// workspace it didn't start, as its owner too, or of an organization it
// doesn't own, in any part but a guest's.
func madeMemberSQL(user string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[given]]
			JOIN {{leafen_workspaces}} [[given_workspace]] ON [[given_workspace]].[[id]] = [[given]].[[workspace_id]]
			WHERE [[given]].[[user_id]] = ` + user + ` AND [[given_workspace]].[[owner]] <> ` + user + `)
		OR EXISTS (SELECT 1 FROM {{leafen_workspaces}} [[handed]] WHERE [[handed]].[[workspace_owner]] = ` + user + `
			AND [[handed]].[[owner]] <> ` + user + ` AND [[handed]].[[deletion_job_id]] = '')
		OR EXISTS (SELECT 1 FROM {{leafen_organization_memberships}} [[standing]]
			JOIN {{leafen_organizations}} [[standing_in]] ON [[standing_in]].[[id]] = [[standing]].[[organization]]
			WHERE [[standing]].[[user]] = ` + user + ` AND [[standing]].[[status]] = '` + organizationMemberStatusActive + `'
				AND [[standing]].[[role]] <> '` + organizationRoleGuest + `' AND [[standing_in]].[[owner]] <> ` + user + `))`
}

// companyAddressSQL is true of an account that holds an address proven
// theirs on one of the server's verified domains: one of the company's own.
func companyAddressSQL(user string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_account_emails}} [[company_address]] WHERE [[company_address]].[[user_id]] = ` + user + `
		AND ` + provenAccountEmailSQL("[[company_address]].") + `
		AND lower(substr([[company_address]].[[email]], instr([[company_address]].[[email]], '@') + 1)) IN (` + serverVerifiedDomainsSQL() + `))`
}

// accountBelonging is what the documents know of where an account belongs.
type accountBelonging struct {
	// Member is a workspace's owner or member, whoever made it one.
	Member bool `db:"member"`
	// MadeMember is a member by another's word.
	MadeMember bool `db:"made_member"`
	// OrganizationGuest is in an organization as its guest, as whoever a page
	// was shared with is, from then on.
	OrganizationGuest bool `db:"organization_guest"`
	// CompanyAddress holds a proven address of the company's.
	CompanyAddress bool `db:"company_address"`
	// JoinKind is the kind of invitation that made the account, "" for none,
	// and JoinService the service whose own it was (account_joins.go).
	JoinKind    string `db:"join_kind"`
	JoinService string `db:"join_service"`
}

// accountBelongingColumns reads an accountBelonging of the account the
// expression names.
func accountBelongingColumns(user string) string {
	return workspaceMemberSQL(user) + ` AS [[member]], ` + madeMemberSQL(user) + ` AS [[made_member]],
		EXISTS (SELECT 1 FROM {{leafen_organization_memberships}} [[guest_of]] WHERE [[guest_of]].[[user]] = ` + user + `
			AND [[guest_of]].[[role]] = '` + organizationRoleGuest + `') AS [[organization_guest]],
		` + companyAddressSQL(user) + ` AS [[company_address]],
		COALESCE((SELECT [[came]].[[kind]] FROM {{leafen_account_joins}} [[came]] WHERE [[came]].[[user_id]] = ` + user + `), '') AS [[join_kind]],
		COALESCE((SELECT [[came]].[[service]] FROM {{leafen_account_joins}} [[came]] WHERE [[came]].[[user_id]] = ` + user + `), '') AS [[join_service]]`
}

// guest is the one place it is decided who is a guest of the server, from
// where the documents and the services have them.
func (belonging accountBelonging) guest(administrator bool, said serviceStandings, userID string) bool {
	if administrator || belonging.CompanyAddress || belonging.MadeMember || said.members[userID] {
		return false
	}
	toPage := belonging.JoinKind == accountJoinPageEmail || belonging.JoinKind == accountJoinPageLink
	toService := belonging.JoinKind == accountJoinServiceEmail || belonging.JoinKind == accountJoinServiceLink
	if belonging.Member && !toPage && !toService {
		return false
	}
	return toPage || belonging.OrganizationGuest || said.guests[userID] || toService && said.silent[belonging.JoinService]
}

// serviceStandings is what the services said of some accounts: who is a
// member of one, who a guest, and which services couldn't say.
type serviceStandings struct {
	members, guests, silent map[string]bool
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
	return said
}

// noteSilentStanding records that a service couldn't say how accounts stand
// in it, once until it says again: it is asked at each read of the accounts.
func noteSilentStanding(ctx context.Context, app core.App, service string, err error) {
	key := "leafen.silentStanding." + service
	if err == nil {
		app.Store().Remove(key)
		return
	}
	if ctx.Err() != nil || app.Store().Has(key) {
		return
	}
	app.Store().Set(key, true)
	logDurableJobDiagnostic(app, errorCodeAdministratorReadFailed, newDiagnosticReference(), "", "service_accounts.standing", service, err)
}

// serviceStandingsVersion changes with any service's word of how accounts
// stand in it, and as one stops or starts saying.
func serviceStandingsVersion(ctx context.Context) string {
	versions := []string{}
	for _, service := range services {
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
