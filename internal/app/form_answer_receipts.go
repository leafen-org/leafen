package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The receipts of answers given without a name, from before an answer's
// digest left its respondent out (formSubmissionSemanticHash). Each held one
// with the person in it, which trying every member in turn tells whose it is,
// in the page's receipts and changes and in the automations' events and jobs
// the answer made: a page's newest receipt, its last changes and every event
// stay for as long as the page does. Those digests are let go, here, once.
//
// Whose answers they are is read from the answers themselves, not from the
// form, whose switch may have been turned since: an answer whose page says a
// person gave it keeps its receipt as it was. One whose page is gone, or
// whose receipt doesn't say which page it made, can't be told from one
// without a name and is let go with them.
//
// The answers are found by their receipts' IDs, read off the tables' own
// keys, and not by the forms' links: a page moved to another workspace takes
// its receipts and leaves its form's link behind. A server no form of which
// was ever answered reads the keys and writes nothing.
//
// The moments people opened such forms go too, down to the day
// (formVisitedAt); there the form as it stands says which, a visit being to
// the form.

// formAnswerReceiptUnnamed stands where such a digest stood. An answer sent
// again under its request then is the one that came (submitFormResponse),
// whatever it says: what it said before isn't known any more.
const formAnswerReceiptUnnamed = "2c134c421f9449ecf3c1cc942b6fa830864dfc0abde45e94864d65f39c618ca5"

const (
	formAnswerReceiptIDs = "[[mutation_id]] >= 'form:' AND [[mutation_id]] < 'form;'"
	// The answers, while this runs.
	formAnswersUnnamedTable = "leafen_form_answers_unnamed"
)

// formAnswerReceiptTables are where an answer's digest was kept under its ID.
var formAnswerReceiptTables = []string{"leafen_graph_mutations", "leafen_graph_changes", "leafen_database_automation_events"}

func letGoOfFormAnswerRespondents(app core.App) error {
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_form_visits}} SET [[visited_at]] = [[visited_at]] - [[visited_at]] % 86400000
		WHERE [[view_id]] IN (SELECT [[id]] FROM {{leafen_database_views}} WHERE [[type]] = 'form' AND json_valid([[config]])
			AND (COALESCE(json_extract([[config]], '$.leafenFormAudience') = '` + formAudienceWeb + `', 0)
				OR COALESCE(json_extract([[config]], '$.leafenForm.anonymous'), 0)))`).Execute(); err != nil {
		return err
	}
	answered := false
	for _, table := range formAnswerReceiptTables {
		if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{` + table + `}} WHERE ` + formAnswerReceiptIDs + `)`).Row(&answered); err != nil {
			return err
		}
		if answered {
			break
		}
	}
	if !answered {
		return nil
	}
	statements := []string{`CREATE TABLE {{` + formAnswersUnnamedTable + `}} (
		[[page_id]] TEXT NOT NULL, [[mutation_id]] TEXT NOT NULL, PRIMARY KEY ([[page_id]], [[mutation_id]])) WITHOUT ROWID`}
	for _, table := range formAnswerReceiptTables {
		statements = append(statements, `INSERT OR IGNORE INTO {{`+formAnswersUnnamedTable+`}}
			SELECT [[page_id]], [[mutation_id]] FROM {{`+table+`}} WHERE `+formAnswerReceiptIDs)
	}
	// An answer's page is the first row its receipt names, the row its event
	// was for or, for the oldest, the one named by its ID's digest.
	statements = append(statements, `DELETE FROM {{`+formAnswersUnnamedTable+`}} WHERE ([[page_id]], [[mutation_id]]) IN (
		SELECT [[answer]].[[page_id]], [[answer]].[[mutation_id]] FROM (
			SELECT [[page_id]], [[mutation_id]], CASE WHEN json_valid([[counts_json]]) THEN json_extract([[counts_json]], '$.onlyRows[0]') END AS [[row_id]]
			FROM {{leafen_graph_mutations}} WHERE `+formAnswerReceiptIDs+`
			UNION ALL SELECT [[page_id]], [[mutation_id]], [[row_id]] FROM {{leafen_database_automation_events}}
			WHERE `+formAnswerReceiptIDs+` AND [[event_type]] = 'row_added'
			UNION ALL SELECT [[page_id]], [[mutation_id]], 'form-' || substr([[mutation_id]], -64) FROM {{`+formAnswersUnnamedTable+`}}
		) AS [[answer]] CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[answer]].[[row_id]]
		WHERE [[page]].[[created_by]] NOT IN ('', '`+leafenAnonymousAuthorID+`'))`)
	letGo := ` SET [[request_hash]] = '` + formAnswerReceiptUnnamed + `' WHERE `
	for _, table := range formAnswerReceiptTables {
		statements = append(statements, `UPDATE {{`+table+`}}`+letGo+`[[rowid]] IN (SELECT [[rowid]] FROM {{`+table+`}}
			WHERE `+formAnswerReceiptIDs+` AND ([[page_id]], [[mutation_id]]) IN (SELECT [[page_id]], [[mutation_id]] FROM {{`+formAnswersUnnamedTable+`}}))`)
	}
	// The jobs that looked at what an answer set off name it in their payload.
	statements = append(statements, `UPDATE {{leafen_jobs}}`+letGo+`[[kind]] = '`+databaseAutomationEventJobKind+`' AND
		([[page_id]], CASE WHEN json_valid([[payload_json]]) THEN json_extract([[payload_json]], '$.mutationId') END)
		IN (SELECT [[page_id]], [[mutation_id]] FROM {{`+formAnswersUnnamedTable+`}})`,
		`DROP TABLE {{`+formAnswersUnnamedTable+`}}`)
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateFormAnswerRespondentsLetGo(app)
}

// validateFormAnswerRespondentsLetGo is its check: it left nothing of its own
// behind, and the tables it wrote are there.
func validateFormAnswerRespondentsLetGo(app core.App) error {
	if app.HasTable(formAnswersUnnamedTable) {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": the list of answers without a name is left behind")
	}
	for _, table := range append([]string{"leafen_jobs"}, formAnswerReceiptTables...) {
		if !app.HasTable(table) {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + table + " is missing")
		}
	}
	return nil
}
