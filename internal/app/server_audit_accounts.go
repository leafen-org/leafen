package app

import (
	"cmp"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What was done to an account is in the server audit log a line for each,
// kept here alone. A line names the agent it was done through, as one of a
// setting or an app does, so that one that names none was done by the person
// themself; the lines kept before the column that has it name none either way,
// and nothing is made up for them.

// administratorAccountAudit is one such line.
type administratorAccountAudit struct {
	ActorID, TargetID, Action string
	// From and To are the account's status before and after.
	From, To  string
	Revision  int
	RequestID string
	At        int64
	// TargetEmail is the account's address, on the line of its deletion alone (deletionAuditEmail).
	TargetEmail string
	// Through is the agent's name where the app the line is written with
	// doesn't know the call it is for (pageHistoryConnectionOf), as a service's.
	Through string
	// HandedOn is what the account owned that others take over, on the line of its deletion alone.
	HandedOn []serverAuditHandedOn
}

func keepAdministratorAccountAudit(app core.App, line administratorAccountAudit) error {
	_, err := app.DB().Insert(administratorAccountAuditTable, dbx.Params{
		"id": core.GenerateDefaultRandomId(), "actor_id": line.ActorID, "target_user_id": line.TargetID,
		"action": line.Action, "from_status": line.From, "to_status": line.To,
		"revision": line.Revision, "request_id": line.RequestID, "created_at": line.At, "target_email": line.TargetEmail,
		"details": serverAuditDetails{Through: cmp.Or(line.Through, serverAuditAgent(app)), HandedOn: line.HandedOn}.kept(),
	}).Execute()
	return err
}

// recordAdministratorAccountAudit keeps an administrator action on an account.
func recordAdministratorAccountAudit(
	app core.App, actorID, targetID, action, fromStatus, toStatus string, revision int, requestID string, at int64,
) error {
	return keepAdministratorAccountAudit(app, administratorAccountAudit{ActorID: actorID, TargetID: targetID, Action: action,
		From: fromStatus, To: toStatus, Revision: revision, RequestID: requestID, At: at})
}

func ensureNativeAccountAuditDetailsSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{` + administratorAccountAuditTable + `}} ADD COLUMN [[details]] TEXT NOT NULL DEFAULT ''`).Execute(); err != nil {
		return err
	}
	return validateNativeAccountAuditDetailsSchema(app)
}

func validateNativeAccountAuditDetailsSchema(app core.App) error {
	return requireAuditDetails(app, administratorAccountAuditTable)
}

// requireAuditDetails says a table of the log's lines has no column of what they say beside before and after.
func requireAuditDetails(app core.App, table string) error {
	var count int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info({:table}) WHERE [[name]] = 'details' AND [[notnull]] = 1`).
		Bind(dbx.Params{"table": table}).Row(&count); err != nil {
		return err
	}
	if count != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + table + " has no details")
	}
	return nil
}
