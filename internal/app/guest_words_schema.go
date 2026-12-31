package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// This keeps whom the company made a guest of an organization, by whose word
// they are no one of the company's (guest_words.go). It stays as they leave
// the organization, and goes as they are made a member of it again, whichever
// way that is.

const nativeGuestWordsChecksum = "70e300c3f0397c55f19aa7603515f6543bd11cab1142e1a4b4a0740cda301299"

const (
	guestWordsTable = "leafen_organization_guest_words"

	guestWordsMemberTrigger   = "leafen_organization_guest_words_member"
	guestWordsAdmittedTrigger = "leafen_organization_guest_words_admitted"
)

// guestWordsVersionSource moves the number the services' accounts are
// followed by.
var guestWordsVersionSource = serviceAccountsVersionSource{guestWordsTable, "organization_guest_words", nil}

func ensureNativeGuestWordsSchema(app core.App) error {
	const takenBack = " ON `leafen_organization_memberships` WHEN NEW.`role` <> '" + organizationRoleGuest + "' " +
		"BEGIN DELETE FROM `" + guestWordsTable + "` WHERE `user_id` = NEW.`user` AND `organization_id` = NEW.`organization`; END"
	statements := []string{
		"CREATE TABLE `" + guestWordsTable + "` (" +
			"`user_id` TEXT NOT NULL REFERENCES `users` (`id`) ON DELETE CASCADE, " +
			"`organization_id` TEXT NOT NULL CHECK (`organization_id` <> ''), " +
			"`by_id` TEXT NOT NULL CHECK (`by_id` <> ''), " +
			"`kept_at` INTEGER NOT NULL CHECK (`kept_at` > 0), " +
			"PRIMARY KEY (`user_id`, `organization_id`))",
		"CREATE TRIGGER `" + guestWordsMemberTrigger + "` AFTER UPDATE OF `role`" + takenBack,
		"CREATE TRIGGER `" + guestWordsAdmittedTrigger + "` AFTER INSERT" + takenBack,
	}
	for _, trigger := range serviceAccountsVersionTriggers(guestWordsVersionSource) {
		statements = append(statements, trigger[1])
	}
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeGuestWordsSchema(app)
}

func validateNativeGuestWordsSchema(app core.App) error {
	var made int
	if err := app.DB().NewQuery(`SELECT (SELECT COUNT(*) FROM pragma_table_info('` + guestWordsTable + `') WHERE [[name]] IN ('user_id', 'organization_id', 'by_id', 'kept_at'))
			+ (SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger' AND [[tbl_name]] = '` + guestWordsTable + `')
			+ (SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger' AND [[name]] IN ('` + guestWordsMemberTrigger + `', '` + guestWordsAdmittedTrigger + `'))`).
		Row(&made); err != nil {
		return err
	}
	if made != 4+3+2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": whom the company made a guest isn't kept")
	}
	return nil
}
