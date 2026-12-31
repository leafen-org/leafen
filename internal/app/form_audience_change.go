package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// setFormAudience is the one way a form's audience changes — opened to its
// workspace or to the web, or closed — whichever way the change comes in:
// the share menu's form settings, the view API's is_form_closed, an agent's
// FORM OPEN and FORM CLOSE or a form view it makes open, a Notion move
// opening the forms it brings, a server administrator closing a public
// form. It writes the link (saveFormLink) and, when the audience changed,
// puts the change in the organization's audit log with the audience before,
// as the link stood in the same transaction, and after
// (recordFormAudienceAudit), so an auditor asking when a form was opened to
// the web, and by whom, finds it whichever way it came in.
func setFormAudience(app core.App, link storedFormLink, tokenDigest, audience, actorID string) error {
	before, err := storedFormAudience(app, link.ID)
	if err != nil {
		return err
	}
	if audience == formAudienceWeb && before != formAudienceWeb {
		if err := refuseOpeningForm(app, link); err != nil {
			return err
		}
	}
	if err := saveFormLink(app, link, tokenDigest, audience); err != nil {
		return err
	}
	return recordFormAudienceAudit(app, link, actorID, before, audience)
}

// storedFormAudience is the audience a form's link has now: none for a form
// without a link yet.
func storedFormAudience(app core.App, linkID string) (string, error) {
	audience := ""
	err := app.DB().NewQuery(`SELECT [[audience]] FROM {{leafen_form_links}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": linkID}).Row(&audience)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && audience == "") {
		return formAudienceNone, nil
	}
	return audience, err
}

// loadStoredFormLinkByID is a workspace's form link by its own ID, as its
// public items list names it.
func loadStoredFormLinkByID(app core.App, workspaceID, linkID string) (storedFormLink, error) {
	link := storedFormLink{}
	err := app.DB().NewQuery(`
		SELECT [[id]], [[owner]], [[workspace_id]], [[page_id]], [[data_source_id]], [[view_id]],
			[[token_digest]], [[audience]], [[enabled]], [[submitter_access]], [[created_by]], [[created_at]], [[updated_at]]
		FROM {{leafen_form_links}}
		WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspaceId}
	`).Bind(dbx.Params{"id": linkID, "workspaceId": workspaceID}).One(&link)
	return link, err
}
