package app

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1055's word on the accounts here. Until it, a member of any workspace
// another started was one of the company, whoever started it. Whoever was one
// by that alone and is none by the company's own word goes back to being from
// outside only where it shows that they are: an invitation to a page, or a
// service's own, made their account, or an administrator said so, or someone from outside let
// them in. The server's log has a line of each. Anyone else is held: they
// stay the company's, as they were, and the administrators see them among the
// accounts to choose for (account_belongings_choices.go) and are told once
// more. So is one whom an account let in that is deleted since, or that left
// the company with nothing kept of how it came, which may have been the
// company's then; and one whom an account a service's invitation made let in,
// which the service may know a member.
// The services aren't open yet as an update runs.

// accountAuditOutsideWord is the log's line of one whom someone from
// outside had made one of the company.
const accountAuditOutsideWord = "belongs-outside-word"

// memberByAnyoneSQL is true of an account that another made a member, as it
// counted until 1055, whoever that is: of a workspace it didn't start, as its
// owner too, or of an organization it doesn't own.
func memberByAnyoneSQL(user string) string {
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

// companyByAnyone is an account that counted as one of the company until
// 1055, with what shows whose it is.
type companyByAnyone struct {
	ID      string `db:"id"`
	Status  string `db:"status"`
	Outside bool   `db:"outside"`
}

// keepCompanyWordOnAccountsHere is 1055's word on them.
func keepCompanyWordOnAccountsHere(app core.App) error {
	ctx, now := context.Background(), time.Now().UTC().UnixMilli()
	before, err := companyByAnyoneHere(app)
	if err != nil {
		return err
	}
	services, err := serviceInvitedStandings(app)
	if err != nil {
		return err
	}
	let, held, err := letInFromOutsideHere(ctx, app, services)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(before))
	for _, one := range before {
		ids = append(ids, one.ID)
	}
	guests, err := guestsOf(ctx, app, ids, services)
	if err != nil {
		return err
	}
	unclear, err := letInByUnclear(ctx, app, ids)
	if err != nil {
		return err
	}
	for _, one := range before {
		if guests[one.ID] && (unclear[one.ID] || !one.Outside && !slices.Contains(let, one.ID)) {
			held = append(held, one.ID)
		}
	}
	if err := holdAccounts(app, held, now); err != nil {
		return err
	}
	// Who is held is the company's meanwhile, and so is whom they let in.
	if guests, err = guestsOf(ctx, app, ids, services); err != nil {
		return err
	}
	for _, one := range before {
		if !guests[one.ID] || one.Status == administratorAccountStatusDeleted {
			continue
		}
		state, err := loadAdministratorAccountState(app, one.ID)
		if err != nil {
			return err
		}
		if err := recordAdministratorAccountAudit(app, "", one.ID, accountAuditOutsideWord, state.Status, state.Status, state.Revision,
			accountAuditBelongingPrefix+core.GenerateDefaultRandomId(), now); err != nil {
			return err
		}
	}
	return passOnCompanysHere(ctx, app, now)
}

const (
	// invitedToServiceSQL is true of a [[person]] a service's own invitation made.
	invitedToServiceSQL = `EXISTS (SELECT 1 FROM {{leafen_account_joins}} [[came]] WHERE [[came]].[[user_id]] = [[person]].[[id]]
		AND [[came]].[[kind]] IN ('` + accountJoinServiceEmail + `', '` + accountJoinServiceLink + `'))`
	// shownOutsideSQL is true of a [[person]] of whom it shows that they came from outside.
	shownOutsideSQL = `(COALESCE((SELECT [[kept]].[[belongs]] FROM {{` + accountBelongingsTable + `}} [[kept]] WHERE [[kept]].[[user_id]] = [[person]].[[id]]), '') = '` + accountFromOutside + `'
		OR ` + madeAsPageGuestSQL + ` OR ` + invitedToServiceSQL + `)`
)

// companyByAnyoneHere are the accounts another made one of the company with
// no more to it: neither an administrator, nor an address of the company's,
// nor kept as the company's.
func companyByAnyoneHere(app core.App) ([]companyByAnyone, error) {
	const id = "[[person]].[[id]]"
	rows := []companyByAnyone{}
	err := app.DB().NewQuery(`SELECT ` + id + `, [[state]].[[status]],
			` + shownOutsideSQL + ` AS [[outside]]
		FROM {{users}} [[person]]
		JOIN {{leafen_administrator_account_states}} [[state]] ON [[state]].[[user_id]] = ` + id + `
		WHERE (` + memberByAnyoneSQL(id) + ` OR ` + accountBelongsSQL(id) + ` = '' AND NOT ` + invitedToServiceSQL + ` AND ` + workspaceMemberSQL(id) + `)
			AND lower([[person]].[[email]]) NOT LIKE '%@` + integrationEmailHost + `'
			AND NOT EXISTS (SELECT 1 FROM {{leafen_administrators}} [[admin]] WHERE [[admin]].[[user_id]] = ` + id + `)
			AND NOT ` + companyAddressSQL(id) + ` AND ` + accountBelongsSQL(id) + ` <> '` + accountOfCompany + `'
		ORDER BY ` + id).All(&rows)
	return rows, err
}

// letInFromOutsideHere keeps the accounts someone from outside let into a
// workspace of someone's from outside as from outside too, in the order they
// came, for each may have let in the next; held are those it can't be said
// of: of whoever let them in it doesn't show that they were from outside
// then, or a service may know them, or an address of theirs is one the
// company would let in too.
func letInFromOutsideHere(ctx context.Context, app core.App, services askStandings) (let, held []string, err error) {
	joins := []struct {
		UserID      string `db:"user_id"`
		Kind        string `db:"kind"`
		WorkspaceID string `db:"workspace_id"`
		InviterID   string `db:"inviter_id"`
		CreatedAt   int64  `db:"created_at"`
		StarterID   string `db:"starter_id"`
		Open        bool   `db:"open"`
	}{}
	unclear, err := unclearAccounts(ctx, app)
	if err != nil {
		return nil, nil, err
	}
	if err := app.DB().NewQuery(`SELECT [[came]].[[user_id]], [[came]].[[kind]], [[came]].[[workspace_id]], [[came]].[[inviter_id]], [[came]].[[created_at]],
			[[place]].[[owner]] AS [[starter_id]],
			COALESCE((SELECT [[line]].[[to_value]] FROM {{leafen_server_settings_audit_events}} [[line]] WHERE [[line]].[[field]] = 'signup_policy'
					AND [[line]].[[created_at]] <= [[came]].[[created_at]] ORDER BY [[line]].[[created_at]] DESC, [[line]].[[revision]] DESC LIMIT 1),
				(SELECT [[line]].[[from_value]] FROM {{leafen_server_settings_audit_events}} [[line]] WHERE [[line]].[[field]] = 'signup_policy'
					ORDER BY [[line]].[[created_at]], [[line]].[[revision]] LIMIT 1), '') = '` + administratorSignupPolicyPublic + `' AS [[open]]
		FROM {{leafen_account_joins}} [[came]] JOIN {{leafen_workspaces}} [[place]] ON [[place]].[[id]] = [[came]].[[workspace_id]]
		WHERE NOT EXISTS (SELECT 1 FROM {{` + accountBelongingsTable + `}} [[kept]] WHERE [[kept]].[[user_id]] = [[came]].[[user_id]])
		ORDER BY [[came]].[[created_at]], [[came]].[[user_id]]`).All(&joins); err != nil {
		return nil, nil, err
	}
	for _, join := range joins {
		if join.Open {
			// Whoever came while anyone could sign up is one of the company's.
			continue
		}
		invitation := accountJoin{Kind: join.Kind, WorkspaceID: join.WorkspaceID, InviterID: join.InviterID}
		outside, err := letInFromOutside(ctx, app, invitation, services)
		if err != nil {
			return nil, nil, err
		}
		if !outside {
			continue
		}
		// Whether by the documents alone, whatever a service may say.
		sure, err := letInFromOutside(ctx, app, invitation, noServiceStandings)
		if err != nil {
			return nil, nil, err
		}
		awaited, err := accountAwaitedByCompany(ctx, app, join.UserID, services)
		if err != nil {
			return nil, nil, err
		}
		if !sure || unclear[join.InviterID] || unclear[join.StarterID] || awaited {
			held = append(held, join.UserID)
			continue
		}
		if _, err := app.DB().NewQuery(`INSERT INTO {{` + accountBelongingsTable + `}} ([[user_id]], [[belongs]], [[why]], [[by_id]], [[kept_at]])
			VALUES ({:user}, '` + accountFromOutside + `', '` + accountBelongsByGuestInvitation + `', {:by}, {:at}) ON CONFLICT DO NOTHING`).
			Bind(dbx.Params{"user": join.UserID, "by": join.InviterID, "at": join.CreatedAt}).Execute(); err != nil {
			return nil, nil, err
		}
		let = append(let, join.UserID)
		delete(unclear, join.UserID)
	}
	return let, held, nil
}

// accountAwaitedByCompany is awaitedByCompany for any address that says
// where the account is from.
func accountAwaitedByCompany(ctx context.Context, app core.App, userID string, ask askStandings) (bool, error) {
	addresses := []string{}
	if err := app.DB().NewQuery(`SELECT [[email]] FROM {{leafen_account_emails}} WHERE [[user_id]] = {:user} AND ` + vouchedAccountEmailSQL("")).
		Bind(dbx.Params{"user": userID}).Column(&addresses); err != nil {
		return false, err
	}
	for _, address := range addresses {
		if awaited, err := awaitedByCompany(ctx, app, address, ask); err != nil || awaited {
			return awaited, err
		}
	}
	return false, nil
}

// unclearAccounts are those of whom it doesn't show that they were from
// outside: one deleted since, or one with nothing kept of how they came, as
// one of the company's people who left it is.
func unclearAccounts(ctx context.Context, app core.App) (map[string]bool, error) {
	ids, unclear := []string{}, map[string]bool{}
	if err := app.DB().NewQuery(`SELECT [[person]].[[id]] FROM {{users}} [[person]] JOIN {{leafen_administrator_account_states}} [[state]] ON [[state]].[[user_id]] = [[person]].[[id]]
		WHERE [[state]].[[status]] IN ('` + administratorAccountStatusDeleting + `', '` + administratorAccountStatusDeleted + `') OR NOT ` + shownOutsideSQL).
		WithContext(ctx).Column(&ids); err != nil {
		return nil, err
	}
	for _, id := range ids {
		unclear[id] = true
	}
	return unclear, nil
}

// letInByUnclear says whom of the accounts one of the unclear let in.
func letInByUnclear(ctx context.Context, app core.App, ids []string) (map[string]bool, error) {
	links, err := accountsLetIn(ctx, app, ids)
	if err != nil {
		return nil, err
	}
	unclear, err := unclearAccounts(ctx, app)
	if err != nil {
		return nil, err
	}
	by := map[string]bool{}
	for _, link := range links {
		if unclear[link.By] {
			by[link.Person] = true
		}
	}
	return by, nil
}

// passOnCompanysHere keeps what passed from one of the company to another
// until now as keepWorkspacePassedOn and keepOrganizationPassedOn do since.
func passOnCompanysHere(ctx context.Context, app core.App, now int64) error {
	passed := []struct {
		ID           string `db:"id"`
		Organization bool   `db:"organization"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]], 0 AS [[organization]] FROM {{leafen_workspaces}} WHERE [[workspace_owner]] NOT IN ('', [[owner]]) AND [[app_install_id]] = ''
		UNION ALL SELECT [[organization_id]], 1 FROM {{` + organizationStartersTable + `}} ORDER BY 2, 1`).WithContext(ctx).All(&passed); err != nil {
		return err
	}
	for _, one := range passed {
		pass := func() error { return keepWorkspacePassedOn(ctx, app, one.ID, "", now) }
		if one.Organization {
			pass = func() error { return keepOrganizationPassedOn(ctx, app, one.ID) }
		}
		if err := pass(); err != nil {
			return err
		}
	}
	return nil
}

// holdAccounts keeps the accounts as the company's until an administrator
// says, and has the administrators told of them.
func holdAccounts(app core.App, ids []string, now int64) error {
	if len(ids) == 0 {
		return nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`INSERT INTO {{` + accountBelongingsTable + `}} ([[user_id]], [[belongs]], [[why]], [[kept_at]], [[held]])
		SELECT DISTINCT [[value]], '` + accountOfCompany + `', '` + accountBelongsHeld + `', {:now}, 1 FROM json_each({:ids}) WHERE true
		ON CONFLICT ([[user_id]]) DO UPDATE SET [[belongs]] = excluded.[[belongs]], [[why]] = excluded.[[why]], [[by_id]] = '', [[kept_at]] = excluded.[[kept_at]], [[held]] = 1`).
		Bind(dbx.Params{"ids": string(encoded), "now": now}).Execute(); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_server_settings}} SET [[belongings_told_at]] = 0`).Execute()
	return err
}
