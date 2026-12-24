package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// An invited address hears of its workspace invitation by email when the
// server sends email, as a page invitation does: once, retried a few times,
// and within the limits page and workspace invitations share per inviter and
// per address, in its turn past them (invitation_mail_line.go). An
// invitation cancelled or taken up meanwhile, or an address an account
// verifies, is no longer mailed.
// The invitation's row in the workspace's People says whether its mail
// failed (invitationMailFailed). A try that changes that after the invite's
// answer tells the open screens of the workspace
// (workspace_invitations_follow.go), so an open People list and the line
// above it say so within about a second.

type storedWorkspaceInvitationEmail struct {
	ID          string `db:"id"`
	WorkspaceID string `db:"workspace_id"`
	InviterID   string `db:"inviter_id"`
	Email       string `db:"email"`
	Language    string `db:"language"`
	Status      string `db:"status"`
	Attempts    int    `db:"mail_attempts"`
	MailError   string `db:"mail_error"`
}

// nextWorkspaceInvitationEmailDue is when the next invitation email is due,
// or -1.
func nextWorkspaceInvitationEmailDue(ctx context.Context, app core.App) (int64, error) {
	var due int64 = -1
	err := app.DB().NewQuery(`
		SELECT COALESCE(MIN([[mail_next_at]]), -1) FROM {{leafen_workspace_invitations}} WHERE [[mail_status]] = 'pending'
	`).WithContext(ctx).Row(&due)
	return due, err
}

// pruneSettledWorkspaceInvitations forgets invitations taken up or
// cancelled long enough ago that no limit counts them.
func pruneSettledWorkspaceInvitations(ctx context.Context, app core.App, now time.Time) error {
	_, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_workspace_invitations}}
		WHERE [[rowid]] IN (
			SELECT [[rowid]] FROM {{leafen_workspace_invitations}}
			WHERE [[status]] != 'pending' AND [[updated_at]] < {:before} AND [[mail_status]] != 'pending'
			ORDER BY [[updated_at]], [[id]] LIMIT {:limit}
		)
	`).WithContext(ctx).Bind(dbx.Params{
		"before": now.Add(-notificationEmailRetention).UnixMilli(), "limit": notificationEmailCleanupLimit,
	}).Execute()
	return err
}

// sendDueWorkspaceInvitationEmails sends the invitation emails that are
// due. Only an unsent one is retried, so an uncertain send never repeats.
func sendDueWorkspaceInvitationEmails(ctx context.Context, app core.App, now time.Time) error {
	if err := pruneSettledWorkspaceInvitations(ctx, app, now); err != nil {
		return err
	}
	rows := []storedWorkspaceInvitationEmail{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[workspace_id]], [[inviter_id]], [[email]], [[language]], [[status]], [[mail_attempts]],
			COALESCE([[mail_error]], '') AS [[mail_error]]
		FROM {{leafen_workspace_invitations}}
		WHERE [[mail_status]] = 'pending' AND [[mail_next_at]] <= {:now} AND NOT ` + inviteMailWaitingSQL("mail_status", "mail_error") + `
		ORDER BY [[mail_next_at]], [[id]] LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{"now": now.UnixMilli(), "limit": pageInviteEmailBatch}).All(&rows); err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	// What became of a mail is written though the server is stopping.
	settling := context.WithoutCancel(ctx)
	// Every row here is pending, and its row says the mail failed where an earlier try did.
	settle := func(row storedWorkspaceInvitationEmail, status, code string, attempts int, next int64) error {
		_, err := app.DB().NewQuery(`
			UPDATE {{leafen_workspace_invitations}} SET [[mail_status]] = {:status}, [[mail_error]] = {:code},
				[[mail_attempts]] = {:attempts}, [[mail_next_at]] = {:next}, [[updated_at]] = {:now}
			WHERE [[id]] = {:id}
		`).WithContext(settling).Bind(dbx.Params{
			"status": status, "code": code, "attempts": attempts, "next": next, "now": now.UnixMilli(), "id": row.ID,
		}).Execute()
		if err == nil && invitationMailFailed(status, code) != invitationMailFailed("pending", row.MailError) {
			noteWorkspaceInvitationsChangedAfterCommit(app, row.WorkspaceID)
		}
		return err
	}
	ending := func(row storedWorkspaceInvitationEmail) error {
		_, err := app.DB().NewQuery(`UPDATE {{leafen_workspace_invitations}} SET [[mail_error]] = {:ending} WHERE [[id]] = {:id}`).
			WithContext(ctx).Bind(dbx.Params{"ending": delivery.MailEnding, "id": row.ID}).Execute()
		return err
	}
	retry := func(row storedWorkspaceInvitationEmail, code string) error {
		if row.Attempts+1 >= pageInviteEmailMaxAttempts {
			return settle(row, "failed", code, row.Attempts+1, now.UnixMilli())
		}
		return settle(row, "pending", code, row.Attempts+1, now.Add(time.Minute<<row.Attempts).UnixMilli())
	}
	settings, err := loadAdministratorSettings(app)
	if err != nil {
		return err
	}
	configured := notificationEmailConfigured(settings)
	password := ""
	var passwordErr error
	if configured {
		password, passwordErr = decryptAdministratorSetting(app, settings.SMTPPasswordCipher)
	}
	turnErrors := []error{}
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(turnErrors, err)...)
		}
		// The server went down as its mail's end was sent (sendQueuedSMTP).
		if row.MailError == delivery.MailEnding {
			turnErrors = append(turnErrors, settle(row, "failed", delivery.MailUncertain, row.Attempts+1, now.UnixMilli()))
			continue
		}
		if !configured {
			turnErrors = append(turnErrors, settle(row, "skipped", "email_unavailable", row.Attempts, 0))
			continue
		}
		if row.Status != "pending" {
			turnErrors = append(turnErrors, settle(row, "skipped", "invitation_settled", row.Attempts, 0))
			continue
		}
		if account, err := pageShareEmailAccount(app, row.WorkspaceID, row.Email); err != nil {
			turnErrors = append(turnErrors, err)
			continue
		} else if account != "" {
			turnErrors = append(turnErrors, settle(row, "skipped", "account_exists", row.Attempts, 0))
			continue
		}
		if passwordErr != nil {
			turnErrors = append(turnErrors, retry(row, "smtp_settings_unreadable"))
			continue
		}
		message, err := buildWorkspaceInvitationEmail(app, settings, row)
		if err != nil {
			turnErrors = append(turnErrors, err)
			continue
		}
		outcome, sendErr := sendQueuedSMTP(ctx, settings, password, row.Email, message, func() error { return ending(row) })
		switch outcome {
		case smtpDeliveryStopped:
			turnErrors = append(turnErrors, sendErr)
		case smtpDeliveryAccepted:
			turnErrors = append(turnErrors, holdSettleAfterSend(ctx, app, "workspace-invitation.send", now.Add(emailSettleHold),
				func() error { return settle(row, "sent", "", row.Attempts+1, now.UnixMilli()) }))
		case smtpDeliveryUncertain:
			logNotificationEmailFailure(app, "workspace-invite-delivery-uncertain", sendErr)
			turnErrors = append(turnErrors, holdSettleAfterSend(ctx, app, "workspace-invitation.send", now.Add(emailSettleHold),
				func() error { return settle(row, "failed", delivery.MailUncertain, row.Attempts+1, now.UnixMilli()) }))
		default:
			logNotificationEmailFailure(app, "workspace-invite-delivery-failed", sendErr)
			turnErrors = append(turnErrors, retry(row, "delivery_failed"))
		}
	}
	return errors.Join(turnErrors...)
}

// buildWorkspaceInvitationEmail writes the invitation: who invited the
// address to which workspace, and the server's address when it has one,
// where signing up with the address joins it.
func buildWorkspaceInvitationEmail(app core.App, settings storedAdministratorSettings,
	row storedWorkspaceInvitationEmail) ([]byte, error) {
	workspace, err := app.FindRecordById(workspacesCollection, row.WorkspaceID)
	if err != nil {
		return nil, err
	}
	inviter, err := app.FindRecordById("users", row.InviterID)
	if err != nil {
		return nil, err
	}
	name := notificationEmailLine(accountLabel(inviter), notificationEmailTitleRunes)
	workspaceName := quotedEmailWorkspaceName(row.Language, notificationEmailLine(workspace.GetString("name"), notificationEmailTitleRunes))
	link := othersLinkOrigin()
	if link != "" {
		// The link carries the invitation's sign-up token, which makes the
		// account where sign-up is closed (signup_invitations.go), with the
		// mark that proves the address it came to (invitation_mail_mark.go).
		token, err := signupInvitationToken(app, signupInvitationWorkspace, row.ID)
		if err == nil && token != "" {
			token, err = mailedInvitationCode(app, token)
		}
		if err != nil {
			return nil, err
		}
		if token != "" {
			link += "/#invitation=" + token
		}
	}
	// The inviter's note follows the opening line, as a page invitation's.
	var note string
	if err := app.DB().NewQuery(`SELECT [[invite_message]] FROM {{leafen_workspace_invitations}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": row.ID}).Row(&note); err != nil {
		return nil, err
	}
	note = strings.ReplaceAll(strings.ReplaceAll(note, "\r\n", "\n"), "\r", "\n")
	if note != "" {
		note = strings.ReplaceAll(note, "\n", "\r\n") + "\r\n\r\n"
	}
	var subject string
	var body strings.Builder
	if row.Language == accountLanguageKo {
		subject = name + "님이 " + workspaceName + "에 회원님을 초대했습니다"
		body.WriteString(nameWithEmail(name, inviter.Email(), "") + "님이 리펜의 " + workspaceName +
			"에 회원님을 멤버로 초대했습니다.\r\n\r\n")
		body.WriteString(note)
		body.WriteString("이 주소(" + row.Email + ")로 가입하면 워크스페이스에 들어갑니다.\r\n")
		body.WriteString(delivery.InvitationLinkLine(row.Language, link))
		body.WriteString("\r\n--\r\n이 초대를 기대하지 않았다면 이 메일은 무시해도 됩니다.\r\n")
	} else {
		subject = name + " invited you to " + workspaceName
		body.WriteString(nameWithEmail(name, inviter.Email(), " ") + " invited you to join " + workspaceName +
			" on Leafen as a member.\r\n\r\n")
		body.WriteString(note)
		body.WriteString("Sign up with this address (" + row.Email + ") to join it.\r\n")
		body.WriteString(delivery.InvitationLinkLine(row.Language, link))
		body.WriteString("\r\n--\r\nIf you didn’t expect this invitation, you can ignore this email.\r\n")
	}
	workspaceLabel, workspaceIcon, people, err := invitationMailWorkspace(app, workspace, row.Language)
	if err != nil {
		return nil, err
	}
	sentence := name + " invited you to join " + workspaceLabel + " as a member."
	if row.Language == accountLanguageKo {
		sentence = name + "님이 " + workspaceLabel + "에 회원님을 멤버로 초대했습니다."
	}
	return writeLeafenMail(settings, row.Email, delivery.Mail{
		Subject: subject, Language: row.Language, Plain: body.String(), Origin: othersLinkOrigin(), Narrow: true,
		Body: invitationMailBody(invitationMailPage{
			Language: row.Language, Inviter: name, InviterEmail: strings.TrimSpace(inviter.Email()), Sentence: sentence,
			Name: workspaceLabel, Link: link, Nowhere: strings.TrimSpace(delivery.InvitationLinkLine(row.Language, "")),
			Note:      strings.TrimSpace(strings.ReplaceAll(note, "\r\n", "\n")),
			Address:   invitationMailAddressLine(row.Language, row.Email, true),
			Workspace: workspaceLabel, WorkIcon: workspaceIcon, WorkPeople: people,
		}),
	}), nil
}

// invitationMailAction is an invitation mail's button, to the way in its link
// opens; none without one.
func invitationMailAction(language, link string) delivery.MailAction {
	if link == "" {
		return delivery.MailAction{}
	}
	if language == accountLanguageKo {
		return delivery.MailAction{Label: "초대 수락", URL: link}
	}
	return delivery.MailAction{Label: "Accept invitation", URL: link}
}
