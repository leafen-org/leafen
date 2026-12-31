package app

import (
	"context"
	"errors"
	"slices"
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
	filter := personAccountSQL("[[user]]", "[[state]]")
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
				AND [[group]].[[deleted_at]] = 0 AND ` + companyGroupMemberNowSQL("[[member]]", "[[group]]") + `
			WHERE [[member]].[[user_id]] = [[user]].[[id]] AND [[member]].[[group_id]] IN (` + among("group", wanted.Groups) + `))`
	}
	if strings.TrimSpace(wanted.Find) != "" {
		found := accountFoundSQL("[[user]]", wanted.Find, params)
		// An app told people by name alone would read their addresses off
		// whom each letter of one finds.
		if asking, _ := account.FromContext(ctx); asking.App.ID != "" {
			params["asking"] = asking.UserID
			found = `(` + accountNamedSQL("[[user]]", wanted.Find, params) + ` OR [[user]].[[id]] = {:asking} AND ` + found + `)`
		}
		filter += ` AND ` + found
	}
	if address := strings.TrimSpace(wanted.Address); address != "" {
		filter += ` AND (lower([[user]].[[email]]) = {:address} OR EXISTS (SELECT 1 FROM {{leafen_account_emails}} [[address]]
			WHERE [[address]].[[user_id]] = [[user]].[[id]] AND lower([[address]].[[email]]) = {:address} AND ` + provenAccountEmailSQL("[[address]].") + `))`
		params["address"] = strings.ToLower(address)
	}
	if named := strings.TrimSpace(wanted.Named); named != "" {
		filter += ` AND trim(lower([[user]].[[name]])) = {:named}`
		params["named"] = strings.ToLower(named)
	}
	if wanted.Off {
		filter += ` AND NOT ` + accountMayActSQL("[[user]].[[id]]")
	}
	rows := []struct {
		Email          string         `db:"email"`
		Proven         bool           `db:"proven"`
		Name           string         `db:"name"`
		Addresses      string         `db:"addresses"`
		Vouched        string         `db:"vouched"`
		Avatar         string         `db:"avatar"`
		Created        types.DateTime `db:"created"`
		MayAct         bool           `db:"may_act"`
		Title          string         `db:"title"`
		Department     string         `db:"department"`
		Division       string         `db:"division"`
		Organization   string         `db:"organization"`
		CostCenter     string         `db:"cost_center"`
		EmployeeNumber string         `db:"employee_number"`
		Manager        string         `db:"manager"`
		UserType       string         `db:"user_type"`
		WorkPhone      string         `db:"work_phone"`
		MobilePhone    string         `db:"mobile_phone"`
		AlternateEmail string         `db:"alternate_email"`
		accountBelonging
	}{}
	err := app.DB().NewQuery(`SELECT [[user]].[[email]], (` + provenAccountEmailSQL("[[user]].") + `) AS [[proven]],
			[[user]].[[name]], [[user]].[[profile_avatar]] AS [[avatar]], [[user]].[[created]],
			COALESCE((SELECT group_concat([[address]].[[email]], ' ') FROM {{leafen_account_emails}} [[address]]
				WHERE [[address]].[[user_id]] = [[user]].[[id]] AND [[address]].[[email]] <> [[user]].[[email]]
				AND ` + provenAccountEmailSQL("[[address]].") + `), '') AS [[addresses]],
			COALESCE((SELECT group_concat([[address]].[[email]], ' ') FROM {{leafen_account_emails}} [[address]]
				WHERE [[address]].[[user_id]] = [[user]].[[id]] AND ` + vouchedAccountEmailSQL("[[address]].") + `), '') AS [[vouched]],
			` + accountMayActSQL("[[user]].[[id]]") + ` AS [[may_act]],
			COALESCE([[person]].[[title]], '') AS [[title]], COALESCE([[person]].[[department]], '') AS [[department]],
			COALESCE([[person]].[[division]], '') AS [[division]], COALESCE([[person]].[[organization]], '') AS [[organization]],
			COALESCE([[person]].[[cost_center]], '') AS [[cost_center]], COALESCE([[person]].[[employee_number]], '') AS [[employee_number]],
			COALESCE((SELECT [[manager]].[[user_id]] FROM {{leafen_sso_people}} [[manager]] WHERE [[manager]].[[id]] = [[person]].[[manager_id]]
				AND [[manager]].[[connection_id]] = [[person]].[[connection_id]]), '') AS [[manager]],
			COALESCE([[person]].[[user_type]], '') AS [[user_type]], COALESCE([[person]].[[work_phone]], '') AS [[work_phone]],
			COALESCE([[person]].[[mobile_phone]], '') AS [[mobile_phone]], COALESCE([[person]].[[alternate_email]], '') AS [[alternate_email]],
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
	people := make([]accountBelonging, 0, len(rows))
	for _, row := range rows {
		people = append(people, row.accountBelonging)
	}
	guests, err := guestsAmong(ctx, app, people, askServiceStandings)
	if err != nil {
		return nil, err
	}
	accounts := make([]account.Account, 0, len(rows))
	for _, row := range rows {
		if row.AlternateEmail == row.Email {
			row.AlternateEmail = ""
		}
		accounts = append(accounts, account.Account{UserID: row.ID, Name: row.Name, Email: visibleAccountEmail(row.Email), Proven: row.Proven,
			Addresses: strings.Fields(row.Addresses), Vouched: strings.Fields(row.Vouched), Photo: accountPicturePath(row.Avatar), Suspended: !row.MayAct, Administrator: row.Administrator,
			Guest: guests[row.ID], Created: row.Created.Time().UTC().Truncate(time.Second),
			Place: account.Place{Title: row.Title, Department: row.Department, Division: row.Division, Organization: row.Organization,
				CostCenter: row.CostCenter, EmployeeNumber: row.EmployeeNumber, Manager: row.Manager, UserType: row.UserType,
				WorkPhone: dialed(row.WorkPhone), MobilePhone: dialed(row.MobilePhone), AlternateEmail: row.AlternateEmail}})
	}
	return accounts, nil
}

// personAccountSQL is true of a person's account, by its row and its state's:
// app and integration accounts aren't people, and one deleted, or going, is no
// one's.
func personAccountSQL(user, state string) string {
	return state + `.[[status]] NOT IN ('deleted', 'deleting') AND lower(` + user + `.[[email]]) NOT LIKE '%@` + integrationEmailHost + `'`
}

// accountFoundSQL is true of an account found by the beginning of a word of
// its name, or of an address of it; params takes what the words bind.
func accountFoundSQL(user, words string, params dbx.Params) string {
	params["start"] = escapeAdministratorAccountSearch(strings.ToLower(strings.TrimSpace(words))) + "%"
	return `(` + accountNamedSQL(user, words, params) + ` OR lower(` + user + `.[[email]]) LIKE {:start} ESCAPE '\'
		OR EXISTS (SELECT 1 FROM {{leafen_account_emails}} [[address]] WHERE [[address]].[[user_id]] = ` + user + `.[[id]]
			AND lower([[address]].[[email]]) LIKE {:start} ESCAPE '\' AND ` + provenAccountEmailSQL("[[address]].") + `))`
}

// accountNamedSQL is true of an account found by the beginning of a word of
// its name alone.
func accountNamedSQL(user, words string, params dbx.Params) string {
	params["word"] = "% " + escapeAdministratorAccountSearch(strings.ToLower(strings.TrimSpace(words))) + "%"
	return `' ' || lower(` + user + `.[[name]]) LIKE {:word} ESCAPE '\'`
}

// guestsOfServer are those of some accounts who are guests of the server
// (account.Account.Guest), as every service is told of each. The services are
// asked, so it is read outside a write.
func guestsOfServer(ctx context.Context, app core.App, userIDs []string) (map[string]bool, error) {
	guests := map[string]bool{}
	for some := range slices.Chunk(userIDs, account.MostAccounts) {
		found, err := serviceAccounts(ctx, app, account.AccountsWanted{IDs: some, Most: len(some)})
		if err != nil {
			return nil, err
		}
		for _, one := range found {
			if one.Guest {
				guests[one.UserID] = true
			}
		}
	}
	return guests, nil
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
// workspace and organization is), and the number the tables beside them move
// as a row comes, changes or goes (service_accounts_version_schema.go) —
// their pictures, places in the company, groups and the people on them,
// people an organization suspended, the members of workspaces and
// organizations, the addresses beside the accounts' own and those not proven
// yet, and the verified domains —, with the services' own word of their
// people, which tell a guest (service_account_guests.go). A connection's own
// number moves as it is renamed, which a group may be called by
// (company_group_names.go). A place on a group that runs out changes nothing
// in a table: the last one run out is read by its index, so the number moves
// as one does.
func serviceAccountsVersion(ctx context.Context, app core.App) (string, error) {
	var version string
	err := app.DB().NewQuery(`SELECT (SELECT [[revision]] FROM {{leafen_administrator_account_directory_authority}} WHERE [[id]] = 'default')
			|| '.' || (SELECT [[revision]] FROM {{` + serviceAccountsVersionTable + `}} WHERE [[id]] = 1)
			|| '.' || (SELECT COALESCE(SUM([[revision]]), 0) FROM {{leafen_sso_connections}})
			|| '.' || (SELECT COALESCE(MAX([[expires_at]]), 0) FROM {{leafen_company_group_members}}
				WHERE [[expires_at]] > 0 AND [[expires_at]] <= ` + sqlNowMilliseconds + `)`).WithContext(ctx).Row(&version)
	if err == nil {
		if said := serviceStandingsVersion(ctx); said != "" {
			version += "." + said
		}
	}
	return version, err
}

// dialed is a phone number a directory sent, as people write it: it may come
// as an address of the tel scheme (RFC 3966).
func dialed(number string) string { return strings.TrimPrefix(number, "tel:") }
