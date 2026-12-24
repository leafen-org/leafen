package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1043: an account a company made keeps the connection that held the domain of
// its address as that domain left it (noteCompanyDomainGone), so deleting the
// connection afterwards lets the account go as it would have before. Nothing
// is written for a domain that left before this: which connection had it isn't
// kept anywhere, and an update gives no account a way in it didn't have.

func ensureNativeCompanyDomainGoneSchema(app core.App) error {
	if _, err := app.DB().NewQuery("ALTER TABLE `" + companyMadeAccountsTable +
		"` ADD COLUMN `domain_gone_from` TEXT NOT NULL DEFAULT ''").Execute(); err != nil {
		return err
	}
	return validateNativeCompanyDomainGoneSchema(app)
}

func validateNativeCompanyDomainGoneSchema(app core.App) error {
	columns := 0
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM pragma_table_info({:table}) WHERE `name` = 'domain_gone_from' AND `notnull` = 1").
		Bind(dbx.Params{"table": companyMadeAccountsTable}).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + companyMadeAccountsTable + " doesn't keep which connection a company's domain left")
	}
	return nil
}
