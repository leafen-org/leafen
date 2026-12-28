package app

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1052: whether each account came as one of the company's own or from
// outside (account_belongings.go), of those here already too, and when the
// administrators were told of the ones only they can say it of
// (account_belongings_notice.go).
//
// An update changes no one's reach: whoever the company's people were stays
// one and whoever was from outside stays outside. So an account is kept as
// the company's only where it is taken for one now and what is kept shows
// the company let it in: an administrator made it, or the company's login or
// directory did, or an address proven its own is the company's. One that is
// taken for one with nothing to show for it is left without a word: its
// invitation may be gone with the workspace it was to. One that an
// invitation to a page made is kept as from outside, by the invitation where
// it is there still. A sign-in provider's login kept none, so one it made is,
// where it is from outside now, by the organization's log, which has it let
// in for its address in the moment it was made.

const nativeAccountBelongingsChecksum = "ce3cdb5814848267afd3af4957f1820fe8fdcd9f934c44a2466b19c8d9890670"

// accountBelongingsVersionSource moves the number the services' accounts are
// followed by.
var accountBelongingsVersionSource = serviceAccountsVersionSource{accountBelongingsTable, "account_belongings", nil}

func ensureNativeAccountBelongingsSchema(app core.App) error {
	statements := []string{
		"CREATE TABLE `" + accountBelongingsTable + "` (" +
			"`user_id` TEXT PRIMARY KEY NOT NULL REFERENCES `users` (`id`) ON DELETE CASCADE, " +
			"`belongs` TEXT NOT NULL CHECK (`belongs` IN ('company', 'outside')), " +
			"`why` TEXT NOT NULL CHECK (`why` IN ('administrator', 'sign_up', 'company_login', 'company_address', 'page_invitation', 'service_invitation', 'chosen')), " +
			"`by_id` TEXT NOT NULL DEFAULT '', " +
			"`kept_at` INTEGER NOT NULL CHECK (`kept_at` > 0))",
		"ALTER TABLE `leafen_server_settings` ADD COLUMN `belongings_told_at` INTEGER NOT NULL DEFAULT 0 CHECK (`belongings_told_at` >= 0)",
	}
	for _, trigger := range serviceAccountsVersionTriggers(accountBelongingsVersionSource) {
		statements = append(statements, trigger[1])
	}
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeAccountBelongingsSchema(app)
}

func validateNativeAccountBelongingsSchema(app core.App) error {
	var made int
	if err := app.DB().NewQuery(`SELECT (SELECT COUNT(*) FROM pragma_table_info('` + accountBelongingsTable + `') WHERE [[name]] IN ('user_id', 'belongs', 'why', 'by_id', 'kept_at'))
			+ (SELECT COUNT(*) FROM pragma_table_info('leafen_server_settings') WHERE [[name]] = 'belongings_told_at')
			+ (SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger' AND [[tbl_name]] = '` + accountBelongingsTable + `')`).Row(&made); err != nil {
		return err
	}
	if made != 5+1+3 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": who of the accounts is the company's isn't kept")
	}
	return nil
}

// madeByAdministratorSQL is true of an account an administrator made, or
// that set the server up, by the server's log of what was done to accounts,
// which keeps its lines as long as the account.
func madeByAdministratorSQL(user string) string {
	return `EXISTS (SELECT 1 FROM {{` + administratorAccountAuditTable + `}} [[made_line]]
		WHERE [[made_line]].[[target_user_id]] = ` + user + ` AND [[made_line]].[[action]] IN ('create', 'setup'))`
}

// madeByCompanyLoginSQL is true of an account the company's directory sent,
// or that its login made with an address on a domain of the company's, now or
// before. A login open to anyone makes others' too, and those aren't it.
func madeByCompanyLoginSQL(user string) string {
	return `EXISTS (SELECT 1 FROM {{` + companyMadeAccountsTable + `}} [[company_made_line]]
		WHERE [[company_made_line]].[[owner_id]] = ` + user + ` AND ([[company_made_line]].[[domain_gone_from]] <> '' OR ` + companyAddressSQL(user) + `
			OR EXISTS (SELECT 1 FROM {{` + ssoPeopleTable + `}} [[sent]] WHERE [[sent]].[[user_id]] = ` + user + `)))`
}

// madeGuestsByCompany are the accounts one of the company, administering an
// organization, made a guest of it, which they are still, by the
// organization's log: someone from outside says it of no one.
func madeGuestsByCompany(ctx context.Context, app core.App, ask askStandings) (map[string]bool, error) {
	lines := []letIn{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[made_guest]].[[user]] AS [[person]], [[line]].[[actor_id]] AS [[by]] FROM {{leafen_organizations}} [[place]]
		CROSS JOIN {{leafen_organization_audit_events}} [[line]] ON [[line]].[[organization_id]] = [[place]].[[id]]
			AND [[line]].[[action]] = 'organization_settings.member_role' AND json_extract([[line]].[[metadata_json]], '$.to') = '` + organizationRoleGuest + `'
		CROSS JOIN {{leafen_organization_memberships}} [[made_guest]] ON [[made_guest]].[[organization]] = [[place]].[[id]]
			AND [[made_guest]].[[user]] = json_extract([[line]].[[metadata_json]], '$.userId') AND [[made_guest]].[[role]] = '` + organizationRoleGuest + `'`).
		WithContext(ctx).All(&lines); err != nil {
		return nil, err
	}
	by := []string{}
	for _, line := range lines {
		by = append(by, line.By)
	}
	slices.Sort(by)
	guests, err := guestsOf(ctx, app, slices.Compact(by), ask)
	made := map[string]bool{}
	for _, line := range lines {
		if !guests[line.By] {
			made[line.Person] = true
		}
	}
	return made, err
}

// madeAsPageGuestSQL is true of an account ([[person]]) that came first by a
// sign-in provider and that an organization let in as its guest, by a page
// shared with its address, in the moment it was made: the page's invitation
// made it. One a company's login made may be the company's all the same.
const madeAsPageGuestSQL = `(EXISTS (SELECT 1 FROM {{leafen_organization_audit_events}} [[let_in_line]]
		WHERE [[let_in_line]].[[subject_type]] = 'user' AND [[let_in_line]].[[subject_id]] = [[person]].[[id]]
			AND [[let_in_line]].[[action]] = 'organization_member.guest_admit' AND json_extract([[let_in_line]].[[metadata_json]], '$.via') = 'page_share_email'
			AND [[let_in_line]].[[created]] - CAST(round((julianday([[person]].[[created]]) - 2440587.5) * 86400000) AS INTEGER) BETWEEN 0 AND 1000)
	AND 'oauth_signin' = (SELECT [[first]].[[method]] FROM {{leafen_auth_audit_events}} [[first]] WHERE [[first]].[[owner_id]] = [[person]].[[id]]
		AND [[first]].[[outcome]] = 'success' ORDER BY [[first]].[[occurred_at]], [[first]].[[id]] LIMIT 1)
	AND [[person]].[[id]] NOT IN (SELECT [[owner_id]] FROM {{leafen_company_made_accounts}}))`

// keepBelongingsOfAccountsHere is the update's word on the accounts here,
// through today's rule of who is a guest (accountBelonging.guest).
func keepBelongingsOfAccountsHere(app core.App) error {
	const id = "[[person]].[[id]]"
	const invited = `EXISTS (SELECT 1 FROM {{leafen_account_joins}} [[came_by]] WHERE [[came_by]].[[user_id]] = ` + id + `)`
	ctx := context.Background()
	shown := `CASE WHEN ` + madeByAdministratorSQL(id) + ` THEN '` + accountBelongsByAdministrator + `'
		WHEN ` + madeByCompanyLoginSQL(id) + ` THEN '` + accountBelongsByCompanyLogin + `'
		WHEN ` + companyAddressSQL(id) + ` THEN '` + accountBelongsByCompanyAddress + `' END`
	params := dbx.Params{"now": time.Now().UTC().UnixMilli()}
	if _, err := app.DB().NewQuery(`INSERT INTO {{` + accountBelongingsTable + `}} ([[user_id]], [[belongs]], [[why]], [[by_id]], [[kept_at]])
		SELECT [[user_id]], '` + accountFromOutside + `', '` + accountBelongsByPageInvitation + `', [[inviter_id]], [[created_at]]
		FROM {{leafen_account_joins}} WHERE [[kind]] IN ('` + accountJoinPageEmail + `', '` + accountJoinPageLink + `')`).Execute(); err != nil {
		return err
	}
	here := []string{}
	if err := app.DB().NewQuery(`SELECT ` + id + ` FROM {{users}} [[person]] WHERE NOT ` + invited + ` AND ` + organizationGuestSQL(id)).Column(&here); err != nil {
		return err
	}
	guests, err := guestsOf(ctx, app, here, noServiceStandings)
	if err != nil {
		return err
	}
	made, err := madeGuestsByCompany(ctx, app, noServiceStandings)
	if err != nil {
		return err
	}
	for name, those := range map[string]map[string]bool{"guests": guests, "made": made} {
		encoded, err := json.Marshal(slices.Sorted(maps.Keys(those)))
		if err != nil {
			return err
		}
		params[name] = string(encoded)
	}
	const guest = id + ` IN (SELECT [[value]] FROM json_each({:guests}))`
	for _, statement := range []string{
		`INSERT INTO {{` + accountBelongingsTable + `}} ([[user_id]], [[belongs]], [[why]], [[kept_at]])
			SELECT ` + id + `, '` + accountFromOutside + `', '` + accountBelongsByPageInvitation + `', {:now} FROM {{users}} [[person]]
			WHERE NOT ` + invited + ` AND ` + guest + ` AND NOT ` + madeByAdministratorSQL(id) + ` AND ` + madeAsPageGuestSQL,
		`INSERT INTO {{` + accountBelongingsTable + `}} ([[user_id]], [[belongs]], [[why]], [[kept_at]])
			SELECT [[shown]].[[id]], '` + accountOfCompany + `', [[shown]].[[why]], {:now} FROM (
				SELECT ` + id + `, ` + shown + ` AS [[why]] FROM {{users}} [[person]]
				WHERE NOT ` + invited + ` AND NOT ` + guest + ` AND ` + id + ` NOT IN (SELECT [[value]] FROM json_each({:made}))
					AND lower([[person]].[[email]]) NOT LIKE '%@` + integrationEmailHost + `') [[shown]] WHERE [[shown]].[[why]] IS NOT NULL`,
	} {
		bound := dbx.Params{}
		for name, value := range params {
			if strings.Contains(statement, "{:"+name+"}") {
				bound[name] = value
			}
		}
		if _, err := app.DB().NewQuery(statement).Bind(bound).Execute(); err != nil {
			return err
		}
	}
	return nil
}
