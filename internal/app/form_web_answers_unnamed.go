package app

import (
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The answers given to a form open to the web before such an answer was the
// web's (submitFormResponse): one sent while signed in, or with a person's
// key as an agent sends it, was kept in that person's name, though the form
// says it keeps no one's. Its page said who made it and last edited it, the
// database's version who changed it, the workspace's activity and the
// organization's audit log who made it, the person's edits that they edited
// the database then, and the automations' and the webhooks' events who set
// them off. Here, once, each is kept as an answer given now is: by "익명",
// or by no one where a visitor's answer names no one.
//
// An answer is found by what its form left under its ID: its receipt, its
// change and the events of the automations it set off. It is a web answer
// when its form was open to the web as it came: the form's audience then, as
// the organization's audit log tells its changes, or as it is where the log
// tells none, and one its form's own grant wrote is a member's answer to a
// form open to its workspace. A page the same person made another way has no
// such ID and stays theirs, as does an answer to a form open to its
// workspace, and an answer they edited since keeps that edit theirs. An answer nothing of its
// form names any more, its receipt and change gone with time and no
// automation having seen it, can't be told from a row its person added by
// hand, and stays as it is.
//
// The moments the answers kept without a name came are kept as well by when
// a sign-in or an agent's connection was last used: one used last as it
// answered says whose the answer of that moment is. A sign-in last used
// within a use interval of such a moment keeps the day of it alone, and every
// connection the minute, as one is kept now (mcp_connection_last_used.go).

const (
	// The web answers found, while this runs.
	formWebAnswersNamedTable = "leafen_form_web_answers_named"
	// The moments of the answers kept without a name, while this runs.
	formAnswerMomentsTable = "leafen_form_answer_moments"
	formAnswerMomentDay    = int64(24 * 60 * 60 * 1000)
	// How long after its automations' events an answer's version is written,
	// in the same transaction.
	formAnswerVersionWithin = int64(1000)
)

// formWebAnswerFound is an answer whose form left its ID, with the page its
// row is (row_id) and who that page says made it.
type formWebAnswerFound struct {
	Owner      string `db:"owner"`
	PageID     string `db:"page_id"`
	MutationID string `db:"mutation_id"`
	RowID      string `db:"row_id"`
	Cursor     int64  `db:"cursor"`
	At         int64  `db:"at"`
	Author     string `db:"author"`
	Found      bool   `db:"found"`
	Workspace  string `db:"workspace"`
}

// formAudienceChangeTold is one change of a form's audience, as the
// organization's audit log tells it (recordFormAudienceAudit).
type formAudienceChangeTold struct {
	Created int64  `db:"created"`
	From    string `db:"from_audience"`
	To      string `db:"to_audience"`
}

type formLinkAudiences struct {
	now     string
	changes []formAudienceChangeTold
	known   bool
}

// at is the form's audience at a moment: the last change before it, the one
// before the first change after it, or the audience now.
func (audiences formLinkAudiences) at(moment int64) string {
	before := ""
	for _, change := range audiences.changes {
		if change.Created > moment {
			if before == "" {
				return change.From
			}
			return before
		}
		before = change.To
	}
	if before != "" {
		return before
	}
	return audiences.now
}

func letGoOfFormWebAnswerRespondents(app core.App) error {
	answers := []formWebAnswerFound{}
	if err := app.DB().NewQuery(`SELECT [[answer]].[[owner]], [[answer]].[[page_id]], [[answer]].[[mutation_id]],
			[[answer]].[[row_id]], [[answer]].[[cursor]], [[answer]].[[at]],
			COALESCE([[row]].[[created_by]], '') AS [[author]], [[row]].[[id]] IS NOT NULL AS [[found]],
			COALESCE([[row]].[[workspace]], [[database]].[[workspace]], '') AS [[workspace]]
		FROM (SELECT [[owner]], [[page_id]], [[mutation_id]],
				COALESCE(NULLIF(MAX([[row_id]]), ''), 'form-' || substr([[mutation_id]], -64)) AS [[row_id]],
				MAX([[cursor]]) AS [[cursor]], MIN([[at]]) AS [[at]]
			FROM (SELECT [[owner]], [[page_id]], [[mutation_id]], [[cursor]], [[created]] AS [[at]],
					COALESCE(CASE WHEN json_valid([[counts_json]]) THEN json_extract([[counts_json]], '$.onlyRows[0]') END, '') AS [[row_id]]
				FROM {{leafen_graph_mutations}} WHERE ` + formAnswerReceiptIDs + `
				UNION ALL SELECT [[owner]], [[page_id]], [[mutation_id]], [[cursor]], [[created]], ''
				FROM {{leafen_graph_changes}} WHERE ` + formAnswerReceiptIDs + `
				UNION ALL SELECT [[owner]], [[page_id]], [[mutation_id]], 0, [[created]], [[row_id]]
				FROM {{leafen_database_automation_events}} WHERE ` + formAnswerReceiptIDs + ` AND [[event_type]] = 'row_added')
			GROUP BY [[owner]], [[page_id]], [[mutation_id]]) AS [[answer]]
		LEFT JOIN {{leafen_pages}} AS [[row]] ON [[row]].[[id]] = [[answer]].[[row_id]]
		LEFT JOIN {{leafen_pages}} AS [[database]] ON [[database]].[[id]] = [[answer]].[[page_id]]
		WHERE COALESCE([[row]].[[created_by]], '') NOT IN ('` + leafenAnonymousAuthorID + `', '` + leafenSystemAuthorID + `')
			AND ([[row]].[[id]] IS NULL OR [[row]].[[created_by]] != '')`).All(&answers); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`CREATE TABLE {{` + formWebAnswersNamedTable + `}} (
		[[owner]] TEXT NOT NULL, [[page_id]] TEXT NOT NULL, [[mutation_id]] TEXT NOT NULL,
		[[row_id]] TEXT NOT NULL, [[workspace_id]] TEXT NOT NULL, [[cursor]] INTEGER NOT NULL,
		[[person]] TEXT NOT NULL, [[interaction]] TEXT NOT NULL,
		PRIMARY KEY ([[owner]], [[page_id]], [[mutation_id]])) WITHOUT ROWID`).Execute(); err != nil {
		return err
	}
	audiences := map[string]formLinkAudiences{}
	for _, answer := range answers {
		person, err := formWebAnswerPerson(app, answer)
		if err != nil {
			return err
		}
		if person == "" {
			continue
		}
		linkID, _, _ := strings.Cut(strings.TrimPrefix(answer.MutationID, "form:"), ":")
		audience, seen := audiences[linkID]
		if !seen {
			if audience, err = loadFormLinkAudiences(app, linkID); err != nil {
				return err
			}
			audiences[linkID] = audience
		}
		if !audience.known || audience.at(answer.At) != formAudienceWeb {
			continue
		}
		if byForm, err := formAnswerWrittenByForm(app, answer); err != nil || byForm {
			if err != nil {
				return err
			}
			continue
		}
		if answer.Cursor == 0 {
			// Its change gone with time, its database's version is the one
			// its person wrote with it, as its events came.
			if _, err := queryRow(app.DB().NewQuery(`SELECT COALESCE(MIN([[version_cursor]]), 0) FROM {{leafen_page_history_versions}}
				WHERE [[page_id]] = {:page} AND [[actor_id]] = {:person} AND [[source]] = '`+pageHistoryEventGraph+`'
					AND [[created_at]] BETWEEN {:at} AND {:at} + {:within}`).Bind(dbx.Params{
				"page": answer.PageID, "person": person, "at": answer.At, "within": formAnswerVersionWithin,
			}), &answer.Cursor); err != nil {
				return err
			}
		}
		interaction := pageInteractionEventID(pageInteractionEdited, "content-graph",
			answer.PageID+"\x00"+person+"\x00"+answer.MutationID)
		if _, err := app.DB().NewQuery(`INSERT INTO {{` + formWebAnswersNamedTable + `}}
			([[owner]], [[page_id]], [[mutation_id]], [[row_id]], [[workspace_id]], [[cursor]], [[person]], [[interaction]])
			VALUES ({:owner}, {:page}, {:mutation}, {:row}, {:workspace}, {:cursor}, {:person}, {:interaction})`).Bind(dbx.Params{
			"owner": answer.Owner, "page": answer.PageID, "mutation": answer.MutationID, "row": answer.RowID,
			"workspace": answer.Workspace, "cursor": answer.Cursor, "person": person, "interaction": interaction,
		}).Execute(); err != nil {
			return err
		}
	}
	if err := keepFormWebAnswersUnnamed(app); err != nil {
		return err
	}
	if err := keepFormWebAnswerWebhooksUnnamed(app); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`DROP TABLE {{` + formWebAnswersNamedTable + `}}`).Execute(); err != nil {
		return err
	}
	if err := letGoOfFormAnswerMomentUses(app); err != nil {
		return err
	}
	return validateFormWebAnswerRespondentsLetGo(app)
}

// formWebAnswerPerson is who an answer is kept in the name of: its page's
// maker or, its page gone, whom its database's version or its events name.
// It is "" for an answer kept in no one's.
func formWebAnswerPerson(app core.App, answer formWebAnswerFound) (string, error) {
	person := answer.Author
	if !answer.Found && answer.Cursor > 0 {
		if _, err := queryRow(app.DB().NewQuery(`SELECT [[actor_id]] FROM {{leafen_page_history_versions}}
			WHERE [[page_id]] = {:page} AND [[version_cursor]] = {:cursor}`).
			Bind(dbx.Params{"page": answer.PageID, "cursor": answer.Cursor}), &person); err != nil {
			return "", err
		}
	}
	if !answer.Found && formAnswerNamesNoOne(person) {
		if _, err := queryRow(app.DB().NewQuery(`SELECT [[actor_id]] FROM {{leafen_database_automation_events}}
			WHERE [[owner]] = {:owner} AND [[page_id]] = {:page} AND [[mutation_id]] = {:mutation} AND [[actor_id]] != ''
			LIMIT 1`).Bind(dbx.Params{"owner": answer.Owner, "page": answer.PageID, "mutation": answer.MutationID}), &person); err != nil {
			return "", err
		}
	}
	if formAnswerNamesNoOne(person) {
		return "", nil
	}
	return person, nil
}

// formAnswerWrittenByForm says its form's own grant wrote an answer, as a
// member's answer to a form open to its workspace is: it set off its
// automations as no one, where a web answer kept in a name was written as
// its person.
func formAnswerWrittenByForm(app core.App, answer formWebAnswerFound) (bool, error) {
	byForm := false
	_, err := queryRow(app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_automation_events}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:page} AND [[mutation_id]] = {:mutation} AND [[actor_id]] = '')`).
		Bind(dbx.Params{"owner": answer.Owner, "page": answer.PageID, "mutation": answer.MutationID}), &byForm)
	return byForm, err
}

func formAnswerNamesNoOne(person string) bool {
	return person == "" || person == leafenAnonymousAuthorID || person == leafenSystemAuthorID
}

// loadFormLinkAudiences is a form's audience now and its changes as the
// organization's audit log tells them, oldest first. A form whose link is
// gone has none known.
func loadFormLinkAudiences(app core.App, linkID string) (formLinkAudiences, error) {
	link := struct {
		PageID   string `db:"page_id"`
		ViewID   string `db:"view_id"`
		Audience string `db:"audience"`
	}{}
	found, err := queryOne(app.DB().NewQuery(`SELECT [[page_id]], [[view_id]], [[audience]] FROM {{leafen_form_links}}
		WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": linkID}), &link)
	if err != nil || !found {
		return formLinkAudiences{}, err
	}
	audiences := formLinkAudiences{now: link.Audience, known: true}
	err = app.DB().NewQuery(`SELECT [[created]],
			COALESCE(json_extract([[metadata_json]], '$.from'), '') AS [[from_audience]],
			COALESCE(json_extract([[metadata_json]], '$.to'), '') AS [[to_audience]]
		FROM {{leafen_organization_audit_events}}
		WHERE [[subject_type]] = 'view' AND [[subject_id]] = {:view} AND [[action]] = 'database.form.audience_changed'
			AND json_valid([[metadata_json]]) AND json_extract([[metadata_json]], '$.pageId') = {:page}
		ORDER BY [[created]], [[id]]`).Bind(dbx.Params{"view": link.ViewID, "page": link.PageID}).All(&audiences.changes)
	return audiences, err
}

// keepFormWebAnswersUnnamed keeps each web answer found as an answer given
// now is kept.
func keepFormWebAnswersUnnamed(app core.App) error {
	named := `{{` + formWebAnswersNamedTable + `}}`
	anonymous := `'` + leafenAnonymousAuthorID + `'`
	letGo := ` SET [[request_hash]] = '` + formAnswerReceiptUnnamed + `' WHERE `
	statements := []string{
		// Its page stays the person's where they edited it since, as their
		// versions of it say: an answer writes none of its own page. The
		// page's first version, its making, and the versions that start its
		// history anew from its last editor are the answer's unless so.
		`UPDATE {{leafen_pages}} SET [[last_edited_by]] = ` + anonymous + `
			WHERE ([[id]], [[last_edited_by]]) IN (SELECT [[row_id]], [[person]] FROM ` + named + `)
			AND NOT ` + formWebAnswerEditedSince("{{leafen_pages}}.[[id]]", "{{leafen_pages}}.[[last_edited_by]]"),
		`UPDATE {{leafen_page_history_versions}} SET [[actor_id]] = ` + anonymous + `
			WHERE ([[page_id]], [[actor_id]]) IN (SELECT [[row_id]], [[person]] FROM ` + named + `)
			AND [[source]] = '` + pageHistoryVersionBaseline + `' AND ([[version_cursor]] = 0
				OR NOT ` + formWebAnswerEditedSince("{{leafen_page_history_versions}}.[[page_id]]", "{{leafen_page_history_versions}}.[[actor_id]]") + `)`,
		`UPDATE {{leafen_pages}} SET [[created_by]] = ` + anonymous + `
			WHERE ([[id]], [[created_by]]) IN (SELECT [[row_id]], [[person]] FROM ` + named + `)`,
		`UPDATE {{leafen_page_history_versions}} SET [[actor_id]] = ` + anonymous + `, [[connection_name]] = '', [[connection_id]] = ''
			WHERE ([[page_id]], [[version_cursor]], [[actor_id]]) IN (SELECT [[page_id]], [[cursor]], [[person]] FROM ` + named + ` WHERE [[cursor]] > 0)`,
		`UPDATE {{leafen_workspace_activity}} SET [[actor_id]] = ` + anonymous + `
			WHERE ([[workspace_id]], [[subject_id]], [[actor_id]]) IN (SELECT [[workspace_id]], [[row_id]], [[person]] FROM ` + named + `)
			AND [[page_id]] = [[subject_id]] AND [[action]] = 'create'`,
		`UPDATE {{leafen_organization_audit_events}} SET [[actor_id]] = ` + anonymous + `
			WHERE [[subject_type]] = 'page' AND ([[subject_id]], [[actor_id]]) IN (SELECT [[row_id]], [[person]] FROM ` + named + `)
			AND [[action]] = 'workspace.activity.create'`,
		`UPDATE {{leafen_page_interaction_revisions}} SET [[revision]] = [[revision]] + 1
			WHERE [[workspace_id]] IN (SELECT [[edit]].[[workspace_id]] FROM {{leafen_page_interactions}} AS [[edit]]
				WHERE [[edit]].[[event_id]] IN (SELECT [[interaction]] FROM ` + named + `))`,
		`DELETE FROM {{leafen_page_interactions}} WHERE [[event_id]] IN (SELECT [[interaction]] FROM ` + named + `)`,
		`UPDATE {{leafen_database_automation_events}} SET [[actor_id]] = ''
			WHERE ([[owner]], [[page_id]], [[mutation_id]], [[actor_id]]) IN (SELECT [[owner]], [[page_id]], [[mutation_id]], [[person]] FROM ` + named + `)`,
	}
	for _, table := range formAnswerReceiptTables {
		statements = append(statements, `UPDATE {{`+table+`}}`+letGo+`([[owner]], [[page_id]], [[mutation_id]])
			IN (SELECT [[owner]], [[page_id]], [[mutation_id]] FROM `+named+`)`)
	}
	statements = append(statements, `UPDATE {{leafen_jobs}}`+letGo+`[[kind]] = '`+databaseAutomationEventJobKind+`' AND
		([[page_id]], CASE WHEN json_valid([[payload_json]]) THEN json_extract([[payload_json]], '$.mutationId') END)
		IN (SELECT [[page_id]], [[mutation_id]] FROM `+named+`)`)
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// keepFormWebAnswerWebhooksUnnamed tells a web answer's page's making, in the
// webhooks' events still kept and the deliveries still to go or kept, by
// "익명", as an answer given now is told.
func keepFormWebAnswerWebhooksUnnamed(app core.App) error {
	told := []struct {
		ID      string `db:"id"`
		Authors string `db:"authors_json"`
		Person  string `db:"person"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[event]].[[id]], [[event]].[[authors_json]], [[named]].[[person]]
		FROM {{` + formWebAnswersNamedTable + `}} AS [[named]]
		JOIN {{leafen_webhook_events}} AS [[event]] ON [[event]].[[workspace_id]] = [[named]].[[workspace_id]]
			AND [[event]].[[type]] = '` + eventWebhookPageCreated + `' AND [[event]].[[entity_id]] = [[named]].[[row_id]]`).All(&told); err != nil {
		return err
	}
	for _, event := range told {
		authors := []map[string]any{}
		if json.Unmarshal([]byte(event.Authors), &authors) != nil || !formWebhookAuthorsName(authors, event.Person) {
			continue
		}
		kept := make([]map[string]any, 0, len(authors))
		for _, author := range authors {
			if author["id"] == event.Person {
				author = map[string]any{"id": leafenAnonymousAuthorID, "type": "person"}
			}
			if id, _ := author["id"].(string); id == "" || !formWebhookAuthorsName(kept, id) {
				kept = append(kept, author)
			}
		}
		encoded, err := json.Marshal(kept)
		if err != nil {
			return err
		}
		params := dbx.Params{"id": event.ID, "authors": string(encoded)}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_webhook_events}} SET [[authors_json]] = {:authors} WHERE [[id]] = {:id}`).
			Bind(params).Execute(); err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_webhook_deliveries}} SET [[body_json]] = json_set([[body_json]], '$.authors', json({:authors}))
			WHERE [[event_id]] = {:id} AND json_valid([[body_json]]) AND json_type([[body_json]], '$.authors') = 'array'`).
			Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// formWebAnswerEditedSince is true, in SQL, when the person edited the page
// after it was made: a version of theirs that isn't a baseline.
func formWebAnswerEditedSince(page, person string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_page_history_versions}} AS [[since]]
		WHERE [[since]].[[page_id]] = ` + page + ` AND [[since]].[[actor_id]] = ` + person + `
			AND [[since]].[[source]] != '` + pageHistoryVersionBaseline + `')`
}

func formWebhookAuthorsName(authors []map[string]any, id string) bool {
	for _, author := range authors {
		if author["id"] == id {
			return true
		}
	}
	return false
}

// letGoOfFormAnswerMomentUses keeps the day alone of a sign-in's last use
// that falls within a use interval of an answer kept without a name, the
// minute alone of every agent connection's, or its making where that is
// later, as a use is written now (writeMCPConnectionUse).
func letGoOfFormAnswerMomentUses(app core.App) error {
	statements := []string{`CREATE TABLE {{` + formAnswerMomentsTable + `}} ([[at]] INTEGER PRIMARY KEY)`}
	for _, table := range formAnswerReceiptTables {
		statements = append(statements, `INSERT OR IGNORE INTO {{`+formAnswerMomentsTable+`}}
			SELECT [[created]] FROM {{`+table+`}} WHERE `+formAnswerReceiptIDs+` AND [[request_hash]] = '`+formAnswerReceiptUnnamed+`'`)
	}
	statements = append(statements,
		`UPDATE {{leafen_auth_sessions}} SET [[last_used_at]] = [[last_used_at]] - [[last_used_at]] % {:day}
			WHERE [[last_used_at]] % {:day} != 0 AND EXISTS (SELECT 1 FROM {{`+formAnswerMomentsTable+`}}
				WHERE [[at]] BETWEEN {{leafen_auth_sessions}}.[[last_used_at]] - {:near} AND {{leafen_auth_sessions}}.[[last_used_at]] + {:near})`,
		`UPDATE {{leafen_mcp_connections}} SET [[last_used_at]] = MAX([[created]], [[last_used_at]] - [[last_used_at]] % {:minute})
			WHERE [[last_used_at]] % {:minute} != 0`,
		`DROP TABLE {{`+formAnswerMomentsTable+`}}`)
	params := dbx.Params{"day": formAnswerMomentDay, "near": authSessionUseInterval.Milliseconds(),
		"minute": mcpConnectionLastUsedResolutionMilliseconds}
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// validateFormWebAnswerRespondentsLetGo is its check: it left nothing of its
// own behind, and the tables it wrote are there.
func validateFormWebAnswerRespondentsLetGo(app core.App) error {
	for _, table := range []string{formWebAnswersNamedTable, formAnswerMomentsTable} {
		if app.HasTable(table) {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + table + " is left behind")
		}
	}
	for _, table := range []string{"leafen_pages", "leafen_page_history_versions", "leafen_workspace_activity",
		"leafen_organization_audit_events", "leafen_page_interactions", "leafen_webhook_events", "leafen_webhook_deliveries",
		"leafen_auth_sessions", "leafen_mcp_connections"} {
		if !app.HasTable(table) {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + table + " is missing")
		}
	}
	return nil
}
