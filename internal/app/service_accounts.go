package app

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"leafen.org/leafen/internal/account"
)

// The server's accounts as a service beside the documents reads them
// (account.Checks.Accounts): people's, by address, a page at a time — the
// list the administrator's users page shows (administrator_account_directory.go),
// without what is the documents' alone — each with the place in the company
// its directory sends over SCIM (sso_people_profile_schema.go). One in
// several connections has the place of the one that keeps it active, the
// newest first.

var errServiceAccountsAfter = errors.New("the page of accounts to go on from can't be read")

func serviceAccounts(ctx context.Context, app core.App, wanted account.AccountsWanted) ([]account.Account, error) {
	// App and integration accounts aren't people; one deleted, or going, is no one's.
	filter := `[[state]].[[status]] NOT IN ('deleted', 'deleting') AND lower([[user]].[[email]]) NOT LIKE '%@` + integrationEmailHost + `'`
	params := dbx.Params{"limit": max(1, min(wanted.Most, account.MostAccounts))}
	if wanted.After != "" {
		email, id, ok := account.AfterAccount(wanted.After)
		if !ok {
			return nil, errServiceAccountsAfter
		}
		filter += ` AND (lower([[user]].[[email]]), [[user]].[[id]]) > ({:afterEmail}, {:afterId})`
		params["afterEmail"], params["afterId"] = email, id
	}
	among := func(named string, values []string) string {
		names := []string{}
		for at, value := range values {
			name := named + strconv.Itoa(at)
			names, params[name] = append(names, "{:"+name+"}"), value
		}
		return strings.Join(names, ", ")
	}
	if len(wanted.IDs) > 0 {
		filter += ` AND [[user]].[[id]] IN (` + among("id", wanted.IDs) + `)`
	}
	if len(wanted.Groups) > 0 {
		filter += ` AND EXISTS (SELECT 1 FROM {{leafen_company_group_members}} [[member]]
			JOIN {{leafen_company_groups}} [[group]] ON [[group]].[[id]] = [[member]].[[group_id]]
				AND [[group]].[[active_generation]] = [[member]].[[generation]] AND [[group]].[[deleted_at]] = 0
			WHERE [[member]].[[user_id]] = [[user]].[[id]] AND [[member]].[[group_id]] IN (` + among("group", wanted.Groups) + `))`
	}
	if find := strings.ToLower(strings.TrimSpace(wanted.Find)); find != "" {
		filter += ` AND (' ' || lower([[user]].[[name]]) LIKE {:word} ESCAPE '\' OR lower([[user]].[[email]]) LIKE {:start} ESCAPE '\'
			OR EXISTS (SELECT 1 FROM {{leafen_account_emails}} [[address]] WHERE [[address]].[[user_id]] = [[user]].[[id]]
				AND lower([[address]].[[email]]) LIKE {:start} ESCAPE '\' AND ` + provenAccountEmailSQL("[[address]].") + `))`
		params["word"], params["start"] = "% "+escapeAdministratorAccountSearch(find)+"%", escapeAdministratorAccountSearch(find)+"%"
	}
	rows := []struct {
		ID             string         `db:"id"`
		Email          string         `db:"email"`
		Proven         bool           `db:"proven"`
		Name           string         `db:"name"`
		Addresses      string         `db:"addresses"`
		Avatar         string         `db:"avatar"`
		Created        types.DateTime `db:"created"`
		MayAct         bool           `db:"may_act"`
		Administrator  bool           `db:"administrator"`
		Title          string         `db:"title"`
		Department     string         `db:"department"`
		Division       string         `db:"division"`
		Organization   string         `db:"organization"`
		CostCenter     string         `db:"cost_center"`
		EmployeeNumber string         `db:"employee_number"`
		Manager        string         `db:"manager"`
		accountBelonging
	}{}
	err := app.DB().NewQuery(`SELECT [[user]].[[id]], [[user]].[[email]], (` + provenAccountEmailSQL("[[user]].") + `) AS [[proven]],
			[[user]].[[name]], [[user]].[[profile_avatar]] AS [[avatar]], [[user]].[[created]],
			COALESCE((SELECT group_concat([[address]].[[email]], ' ') FROM {{leafen_account_emails}} [[address]]
				WHERE [[address]].[[user_id]] = [[user]].[[id]] AND [[address]].[[email]] <> [[user]].[[email]]
				AND ` + provenAccountEmailSQL("[[address]].") + `), '') AS [[addresses]],
			` + accountMayActSQL("[[user]].[[id]]") + ` AS [[may_act]],
			EXISTS (SELECT 1 FROM {{leafen_administrators}} [[admin]] WHERE [[admin]].[[user_id]] = [[user]].[[id]]) AS [[administrator]],
			COALESCE([[person]].[[title]], '') AS [[title]], COALESCE([[person]].[[department]], '') AS [[department]],
			COALESCE([[person]].[[division]], '') AS [[division]], COALESCE([[person]].[[organization]], '') AS [[organization]],
			COALESCE([[person]].[[cost_center]], '') AS [[cost_center]], COALESCE([[person]].[[employee_number]], '') AS [[employee_number]],
			COALESCE((SELECT [[manager]].[[user_id]] FROM {{leafen_sso_people}} [[manager]] WHERE [[manager]].[[id]] = [[person]].[[manager_id]]
				AND [[manager]].[[connection_id]] = [[person]].[[connection_id]]), '') AS [[manager]],
			` + accountBelongingColumns("[[user]].[[id]]") + `
		FROM {{users}} [[user]]
		JOIN {{leafen_administrator_account_states}} [[state]] ON [[state]].[[user_id]] = [[user]].[[id]]
		LEFT JOIN {{leafen_sso_people}} [[person]] ON [[person]].[[id]] = (SELECT [[each]].[[id]] FROM {{leafen_sso_people}} [[each]]
			WHERE [[each]].[[user_id]] = [[user]].[[id]] ORDER BY [[each]].[[active]] DESC, [[each]].[[updated_at]] DESC, [[each]].[[id]] LIMIT 1)
		WHERE ` + filter + `
		ORDER BY lower([[user]].[[email]]), [[user]].[[id]] LIMIT {:limit}`).Bind(params).WithContext(ctx).All(&rows)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	said := askServiceStandings(ctx, app, ids)
	accounts := make([]account.Account, 0, len(rows))
	for _, row := range rows {
		accounts = append(accounts, account.Account{UserID: row.ID, Name: row.Name, Email: visibleAccountEmail(row.Email), Proven: row.Proven,
			Addresses: strings.Fields(row.Addresses), Photo: accountPicturePath(row.Avatar), Suspended: !row.MayAct, Administrator: row.Administrator,
			Guest: row.guest(row.Administrator, said, row.ID), Created: row.Created.Time().UTC().Truncate(time.Second),
			Place: account.Place{Title: row.Title, Department: row.Department, Division: row.Division, Organization: row.Organization,
				CostCenter: row.CostCenter, EmployeeNumber: row.EmployeeNumber, Manager: row.Manager}})
	}
	return accounts, nil
}

// accountPicturePath is where the picture an account shows answers, "" for
// one shown by the first letter of its name, or by an emoji.
func accountPicturePath(avatar string) string {
	if icon, drawn := accountAvatarIconName(avatar); drawn {
		return accountAvatarIconPath(icon)
	}
	if accountPhotoID(avatar) != "" {
		return avatar
	}
	return ""
}

// serviceAccountsVersion changes with any change to what serviceAccounts
// reads or to who is in the company's groups: the accounts' own revision
// (their names, addresses and states, the administrators, and whose each
// workspace and organization is), their pictures', how many places in the
// company, groups and people an organization suspended there are and when the
// last of each changed, and so the members of workspaces and organizations
// and the verified domains, with the services' own word of their people,
// which tell a guest (service_account_guests.go). A connection's administrator is let in
// though its directory turned them off (accountMayActSQL), so they count too.
// The addresses beside the accounts' own, and those the server hasn't proven
// yet, keep no time of their change: their rows' numbers and lengths are
// summed as well as counted, so one address put in another's place, or one
// proven as another is claimed, shows.
func serviceAccountsVersion(ctx context.Context, app core.App) (string, error) {
	var version string
	err := app.DB().NewQuery(`SELECT (SELECT [[revision]] FROM {{leafen_administrator_account_directory_authority}} WHERE [[id]] = 'default')
			|| '.' || (SELECT COALESCE(SUM([[revision]]), 0) FROM {{leafen_account_profile_state}})
			|| '.' || (SELECT COUNT(*) || '.' || COALESCE(MAX([[updated_at]]), 0) FROM {{leafen_sso_people}})
			|| '.' || (SELECT COUNT(*) || '.' || COALESCE(MAX([[updated_at]]), 0) || '.' || COALESCE(SUM([[active_generation]]), 0) FROM {{leafen_company_groups}})
			|| '.' || (SELECT COUNT(*) FROM {{leafen_company_group_members}})
			|| '.' || (SELECT COUNT(*) || '.' || COALESCE(MAX([[suspended_at]]), 0) FROM {{leafen_managed_user_suspensions}})
			|| '.' || (SELECT COUNT(*) || '.' || COALESCE(MAX([[created_at]]), 0) FROM {{leafen_sso_connection_administrators}})
			|| '.' || (SELECT COUNT(*) || '.' || COALESCE(SUM([[rowid]]), 0) || '.' || COALESCE(SUM(length([[email]])), 0)
				FROM {{leafen_account_emails}} WHERE [[verified]] = 1)
			|| '.' || (SELECT COUNT(*) || '.' || COALESCE(SUM([[rowid]]), 0) || '.' || COALESCE(SUM(length([[email]])), 0)
				FROM {{leafen_unproven_account_emails}})
			|| '.' || (SELECT COUNT(*) || '.' || COALESCE(MAX([[updated]]), 0) || '.' || COALESCE(SUM([[rowid]]), 0) FROM {{leafen_workspace_memberships}})
			|| '.' || (SELECT COUNT(*) || '.' || COALESCE(MAX([[updated]]), '') || '.' || COALESCE(SUM([[rowid]]), 0) FROM {{leafen_organization_memberships}})
			|| '.' || (SELECT COUNT(*) || '.' || COALESCE(MAX([[updated_at]]), 0) || '.' || COALESCE(SUM([[rowid]]), 0)
				FROM {{leafen_server_domains}} WHERE [[status]] = 'verified')`).WithContext(ctx).Row(&version)
	if err == nil {
		if said := serviceStandingsVersion(ctx); said != "" {
			version += "." + said
		}
	}
	return version, err
}
