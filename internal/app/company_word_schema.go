package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1055: who lets someone into the company is told by the company's own word
// (service_account_letting_in.go), for which are kept by whom each came into
// a workspace, where that isn't who started it, and who started an
// organization that passed on. What the organizations' logs tell of those
// here is filled in: the last line that let each in.
//
// How an account came gets three more words (account_belongings.go), and
// whether it was held for an administrator to say (company_word_accounts.go),
// which stays once they have, for taking it back.

const nativeCompanyWordChecksum = "97764847b10cbab2cf9202e48b65eff9d444b0ae7873304ed537a3150a4309e2"

const (
	workspaceLetInTable       = "leafen_workspace_let_in"
	organizationStartersTable = "leafen_organization_starters"
)

// companyWordVersionSources move the number the services' accounts are
// followed by.
var companyWordVersionSources = []serviceAccountsVersionSource{
	accountBelongingsVersionSource,
	{workspaceLetInTable, "workspace_let_in", nil},
	{organizationStartersTable, "organization_starters", nil},
}

const (
	workspaceLetInLeftTrigger        = "leafen_workspace_let_in_left"
	organizationStartersPassedOnName = "leafen_organization_starters_passed_on"
)

func ensureNativeCompanyWordSchema(app core.App) error {
	const rebuilt = accountBelongingsTable + "_1055"
	statements := []string{
		"CREATE TABLE `" + workspaceLetInTable + "` (" +
			"`workspace_id` TEXT NOT NULL REFERENCES `leafen_workspaces` (`id`) ON DELETE CASCADE, " +
			"`user_id` TEXT NOT NULL REFERENCES `users` (`id`) ON DELETE CASCADE, " +
			"`by_id` TEXT NOT NULL CHECK (`by_id` <> ''), " +
			"`kept_at` INTEGER NOT NULL CHECK (`kept_at` > 0), " +
			"PRIMARY KEY (`workspace_id`, `user_id`, `by_id`))",
		"CREATE INDEX `idx_" + workspaceLetInTable + "_user` ON `" + workspaceLetInTable + "` (`user_id`)",
		"CREATE TABLE `" + organizationStartersTable + "` (" +
			"`organization_id` TEXT PRIMARY KEY NOT NULL REFERENCES `leafen_organizations` (`id`) ON DELETE CASCADE, " +
			"`user_id` TEXT NOT NULL CHECK (`user_id` <> ''))",
		`INSERT INTO {{` + workspaceLetInTable + `}} ([[workspace_id]], [[user_id]], [[by_id]], [[kept_at]])
			SELECT [[last]].[[workspace_id]], [[last]].[[user_id]], [[last]].[[by_id]], [[last]].[[kept_at]] FROM (
				SELECT [[place]].[[id]] AS [[workspace_id]], [[place]].[[owner]], [[in]].[[user_id]], [[line]].[[actor_id]] AS [[by_id]], MAX([[line]].[[created]]) AS [[kept_at]]
				FROM (SELECT [[workspace_id]], [[user_id]] FROM {{leafen_workspace_memberships}}
					UNION SELECT [[id]], [[workspace_owner]] FROM {{leafen_workspaces}} WHERE [[workspace_owner]] <> '') [[in]]
				JOIN {{leafen_workspaces}} [[place]] ON [[place]].[[id]] = [[in]].[[workspace_id]] AND [[place]].[[app_install_id]] = '' AND [[place]].[[owner]] <> [[in]].[[user_id]]
				JOIN {{users}} [[person]] ON [[person]].[[id]] = [[in]].[[user_id]]
				JOIN {{leafen_organization_audit_events}} [[line]] ON [[line]].[[subject_type]] IN ('workspace_member', 'workspace_owner') AND [[line]].[[subject_id]] = [[in]].[[user_id]]
					AND [[line]].[[workspace_id]] = [[place]].[[id]] AND [[line]].[[action]] IN ('workspace_member.add', 'workspace_owner.transfer')
				GROUP BY [[place]].[[id]], [[in]].[[user_id]]) [[last]]
			WHERE [[last]].[[by_id]] NOT IN ('', [[last]].[[user_id]], [[last]].[[owner]]) AND [[last]].[[kept_at]] > 0`,
		`INSERT INTO {{` + organizationStartersTable + `}} ([[organization_id]], [[user_id]])
			SELECT [[place]].[[id]], [[place]].[[starter]] FROM (
				SELECT [[organization]].[[id]], [[organization]].[[owner]], COALESCE(
					(SELECT [[line]].[[actor_id]] FROM {{leafen_organization_audit_events}} [[line]] WHERE [[line]].[[organization_id]] = [[organization]].[[id]]
						AND [[line]].[[action]] = 'organization.created' AND [[line]].[[actor_id]] <> '' ORDER BY [[line]].[[created]], [[line]].[[id]] LIMIT 1),
					(SELECT [[workspace]].[[owner]] FROM {{leafen_workspaces}} [[workspace]] WHERE [[workspace]].[[organization]] = [[organization]].[[id]]
						ORDER BY [[workspace]].[[created]], [[workspace]].[[id]] LIMIT 1), '') AS [[starter]]
				FROM {{leafen_organizations}} [[organization]]) [[place]]
			WHERE [[place]].[[starter]] NOT IN ('', [[place]].[[owner]])`,
		"CREATE TRIGGER `" + workspaceLetInLeftTrigger + "` AFTER DELETE ON `leafen_workspace_memberships` " +
			"WHEN NOT EXISTS (SELECT 1 FROM `leafen_workspaces` WHERE `id` = OLD.`workspace_id` AND `workspace_owner` = OLD.`user_id`) " +
			"BEGIN DELETE FROM `" + workspaceLetInTable + "` WHERE `workspace_id` = OLD.`workspace_id` AND `user_id` = OLD.`user_id`; END",
		"CREATE TRIGGER `" + organizationStartersPassedOnName + "` AFTER UPDATE OF `owner` ON `leafen_organizations` " +
			"WHEN OLD.`owner` <> NEW.`owner` AND OLD.`owner` <> '' " +
			"BEGIN INSERT OR IGNORE INTO `" + organizationStartersTable + "` (`organization_id`, `user_id`) VALUES (OLD.`id`, OLD.`owner`); END",
		"CREATE TABLE `" + rebuilt + "` (" +
			"`user_id` TEXT PRIMARY KEY NOT NULL REFERENCES `users` (`id`) ON DELETE CASCADE, " +
			"`belongs` TEXT NOT NULL CHECK (`belongs` IN ('company', 'outside')), " +
			"`why` TEXT NOT NULL CHECK (`why` IN ('administrator', 'sign_up', 'company_login', 'company_address', 'page_invitation', 'service_invitation', " +
			"'guest_invitation', 'left', 'held', 'chosen')), " +
			"`by_id` TEXT NOT NULL DEFAULT '', " +
			"`kept_at` INTEGER NOT NULL CHECK (`kept_at` > 0), " +
			"`held` INTEGER NOT NULL DEFAULT 0 CHECK (`held` IN (0, 1)))",
		"INSERT INTO `" + rebuilt + "` (`user_id`, `belongs`, `why`, `by_id`, `kept_at`) SELECT `user_id`, `belongs`, `why`, `by_id`, `kept_at` FROM `" + accountBelongingsTable + "`",
		"DROP TABLE `" + accountBelongingsTable + "`",
		"ALTER TABLE `" + rebuilt + "` RENAME TO `" + accountBelongingsTable + "`",
	}
	for _, trigger := range serviceAccountsVersionTriggers(companyWordVersionSources...) {
		statements = append(statements, trigger[1])
	}
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeCompanyWordSchema(app)
}

func validateNativeCompanyWordSchema(app core.App) error {
	var made int
	if err := app.DB().NewQuery(`SELECT (SELECT COUNT(*) FROM pragma_table_info('` + accountBelongingsTable + `') WHERE [[name]] = 'held')
			+ (SELECT COUNT(*) FROM pragma_table_info('` + workspaceLetInTable + `') WHERE [[name]] IN ('workspace_id', 'user_id', 'by_id', 'kept_at'))
			+ (SELECT COUNT(*) FROM pragma_table_info('` + organizationStartersTable + `') WHERE [[name]] IN ('organization_id', 'user_id'))
			+ (SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger' AND [[tbl_name]] IN ('` + accountBelongingsTable + `', '` + workspaceLetInTable + `', '` + organizationStartersTable + `'))
			+ (SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger' AND [[name]] IN ('` + workspaceLetInLeftTrigger + `', '` + organizationStartersPassedOnName + `'))`).
		Row(&made); err != nil {
		return err
	}
	if made != 1+4+2+3*len(companyWordVersionSources)+2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": who let someone into the company isn't kept")
	}
	return nil
}
