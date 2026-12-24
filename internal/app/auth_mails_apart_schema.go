package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// This migration lets an account have several mails with a link open at once
// (auth_messages.go): it takes away the index that kept one row for an
// account and a kind of mail, and lets go of the links kept sealed so that
// the one mail could be written again, which nothing reads any more.
const (
	nativeAuthMailsApartVersion = 1037
	nativeAuthMailsApartName    = "native_auth_mails_apart"
	authMailOfAccountIndex      = "leafen_auth_messages_user_kind_v3_idx"
)

func ensureNativeAuthMailsApartSchema(app core.App) error {
	for _, statement := range []string{
		"DROP INDEX IF EXISTS `" + authMailOfAccountIndex + "`",
		"UPDATE `" + authMessagesTable + "` SET `token_cipher` = '' WHERE `token_cipher` <> ''",
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeAuthMailsApartSchema(app)
}

func validateNativeAuthMailsApartSchema(app core.App) error {
	var held int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM pragma_index_list({:table}) WHERE `name` = {:index}").
		Bind(dbx.Params{"table": authMessagesTable, "index": authMailOfAccountIndex}).Row(&held); err != nil {
		return err
	}
	if held != 0 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + authMessagesTable + " still keeps one mail for an account")
	}
	return nil
}
