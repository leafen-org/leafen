package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// withApprovedMemberInvitation says, on the answer to approving a request to
// add someone by address, what adding them directly says: whether it left
// an invitation waiting for them (no account had the address), whether its
// mail went, and its sign-up token, for the link the approver hands on where
// no mail carries it — an approval said nothing, and on a server without
// mail the invitation reached no one. Read again later, it says what became
// of the mail, as the invitation's row does: the server tries it after the
// approval's answer.
func withApprovedMemberInvitation(app core.App, request storedAccessRequest, response *accessRequestResponse) error {
	row := struct {
		MailStatus string `db:"mail_status"`
		MailError  string `db:"mail_error"`
		MailNextAt int64  `db:"mail_next_at"`
		SignupSeal string `db:"signup_seal"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[invitation]].[[mail_status]], COALESCE([[invitation]].[[mail_error]], '') AS [[mail_error]],
			[[invitation]].[[mail_next_at]], COALESCE([[signup]].[[token_cipher]], '') AS [[signup_seal]]
		FROM {{leafen_workspace_invitations}} [[invitation]]
		LEFT JOIN {{leafen_signup_invitations}} [[signup]]
			ON [[signup]].[[kind]] = 'workspace' AND [[signup]].[[source_id]] = [[invitation]].[[id]]
		WHERE [[invitation]].[[workspace_id]] = {:workspace} AND [[invitation]].[[email]] = {:email}
			AND [[invitation]].[[status]] = 'pending'
		LIMIT 1
	`).Bind(dbx.Params{"workspace": request.WorkspaceID, "email": request.PrincipalID}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	token, err := openInvitationCode(app, row.SignupSeal)
	if err != nil {
		return err
	}
	// As inviteWorkspaceMember counts one: its mail queued or sent — or, read
	// once every try failed, once the server had stopped sending mail when its
	// turn came, or once its data came back from a backup, tried.
	response.Invited, response.SignupToken = true, token
	response.InviteEmail = row.MailStatus == "pending" || row.MailStatus == "sent" || row.MailStatus == "failed" ||
		row.MailStatus == "skipped" && inviteMailUntried(row.MailError)
	response.MailFailed = response.InviteEmail && invitationMailFailed(row.MailStatus, row.MailError)
	response.MailWaitsUntil = inviteMailWaitsUntil(row.MailStatus, row.MailError, row.MailNextAt)
	return nil
}
