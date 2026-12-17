package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A form's request no longer renews the sign-in it came on
// (validateBrowserSession), but before it did: a sign-in due for its daily
// renewal was renewed by the request that sent an anonymous answer, and its
// renewal — which the device list reads as a use (authSessionLastUsedSQL),
// beside the last use an upgrade already blurred near such answers
// (letGoOfFormAnswerMomentUses) — still kept the moment of the answer. The
// upgrade keeps the day alone of a renewal within a use interval of an answer
// kept without a name, and of the session's own change kept at that moment;
// a sign-in so kept is only due for its next renewal a little sooner.

// formAnswerRenewalMomentsTable holds the moments of the answers kept without
// a name while the upgrade runs; it is gone once it has.
const formAnswerRenewalMomentsTable = "leafen_form_answer_renewal_moments"

// letGoOfFormAnswerMomentRenewals keeps the day alone of each sign-in's
// renewal that falls within a use interval of an answer kept without a name,
// never before the sign-in was made.
func letGoOfFormAnswerMomentRenewals(app core.App) error {
	statements := []string{`CREATE TABLE {{` + formAnswerRenewalMomentsTable + `}} ([[at]] INTEGER PRIMARY KEY)`}
	// The answers' moments: those an upgrade let go of the digests of, and
	// every answer kept without a name, its row made by no one.
	for _, table := range formAnswerReceiptTables {
		statements = append(statements, `INSERT OR IGNORE INTO {{`+formAnswerRenewalMomentsTable+`}}
			SELECT [[created]] FROM {{`+table+`}} WHERE `+formAnswerReceiptIDs+` AND [[request_hash]] = '`+formAnswerReceiptUnnamed+`'`)
	}
	statements = append(statements, `INSERT OR IGNORE INTO {{`+formAnswerRenewalMomentsTable+`}}
			SELECT [[row]].[[created]] FROM {{leafen_pages}} AS [[page]]
			JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[page]].[[id]]
			WHERE [[page]].[[created_by]] = '`+leafenAnonymousAuthorID+`'`)
	statements = append(statements,
		`UPDATE {{leafen_auth_sessions}}
			SET [[updated_at]] = CASE WHEN [[updated_at]] = [[rotated_at]]
					THEN MAX([[created_at]], [[rotated_at]] - [[rotated_at]] % {:day}) ELSE [[updated_at]] END,
				[[rotated_at]] = MAX([[created_at]], [[rotated_at]] - [[rotated_at]] % {:day})
			WHERE [[rotated_at]] IS NOT NULL AND [[rotated_at]] % {:day} != 0 AND EXISTS (SELECT 1 FROM {{`+formAnswerRenewalMomentsTable+`}}
				WHERE [[at]] BETWEEN {{leafen_auth_sessions}}.[[rotated_at]] - {:near} AND {{leafen_auth_sessions}}.[[rotated_at]] + {:near})`,
		`DROP TABLE {{`+formAnswerRenewalMomentsTable+`}}`)
	params := dbx.Params{"day": formAnswerMomentDay, "near": authSessionUseInterval.Milliseconds()}
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// validateFormAnswerMomentRenewalsLetGo is its check: it left nothing of its
// own behind, and the tables it read and wrote are there.
func validateFormAnswerMomentRenewalsLetGo(app core.App) error {
	if app.HasTable(formAnswerRenewalMomentsTable) {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + formAnswerRenewalMomentsTable + " is left behind")
	}
	for _, table := range append([]string{"leafen_auth_sessions", "leafen_pages", "leafen_database_rows"}, formAnswerReceiptTables...) {
		if !app.HasTable(table) {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + table + " is missing")
		}
	}
	return nil
}
