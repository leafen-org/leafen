package app

import (
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1076: the databases an earlier version brought from Notion or a file whose
// cells say verified and whose pages don't. The start only notes them; the
// server has them name their pairs, and their pages follow their cells, as it
// runs (database_verification_follow.go): a million rows held a start for a
// minute and a half.

const (
	nativeVerificationFollowChecksum = "08ee91cf505541e22d775680b5fb707381c8a5d5663f9913402c165a34039401"
	verificationFollowIndex          = "idx_leafen_data_sources_verification_follow"
)

func ensureNativeVerificationFollowSchema(app core.App) error {
	for _, statement := range []string{
		`ALTER TABLE {{leafen_data_sources}} ADD COLUMN [[verification_follow]] TEXT NOT NULL DEFAULT ''`,
		`CREATE INDEX [[` + verificationFollowIndex + `]] ON {{leafen_data_sources}} ([[verification_follow]], [[id]]) WHERE [[verification_follow]] != ''`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeVerificationFollowSchema(app)
}

func validateNativeVerificationFollowSchema(app core.App) error {
	var made int
	if err := app.DB().NewQuery(`SELECT (SELECT COUNT(*) FROM pragma_table_info('leafen_data_sources') WHERE [[name]] = 'verification_follow' AND [[notnull]] = 1)
		+ (SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'index' AND [[name]] = {:index})`).
		Bind(dbx.Params{"index": verificationFollowIndex}).Row(&made); err != nil {
		return err
	}
	if made != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// noteEarlierVerifications notes the databases to go through. One an import
// still brings names its own pair as the import ends. Those that name a
// property deleted for good name it no more (unnameVerificationProperty): they
// were made here, another Verification of theirs never their pages', and stay so.
func noteEarlierVerifications(app core.App) error {
	unnamed, err := unnamedVerifications(app, `NOT EXISTS (SELECT 1 FROM {{leafen_pages}} AS [[holding]]
		WHERE [[holding]].[[id]] = [[source]].[[page_id]] AND [[holding]].[[notion_import_staging]])`, nil)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(unnamed))
	for _, found := range unnamed {
		ids = append(ids, found.ID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	gone := func(column string) string {
		return `UPDATE {{leafen_data_sources}} SET [[` + column + `]] = '' WHERE [[wiki]] = 0 AND [[` + column + `]] != ''
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_properties}} AS [[property]] WHERE [[property]].[[id]] = {{leafen_data_sources}}.[[` + column + `]])`
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_data_sources}} SET [[verification_follow]] = {:follow} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}));
		` + gone("wiki_verification_property_id") + `;
		` + gone("wiki_owner_property_id")).
		Bind(dbx.Params{"follow": verificationFollowNaming, "ids": string(encoded)}).Execute()
	return err
}
