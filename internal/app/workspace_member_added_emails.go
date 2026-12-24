package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// Someone with an account here whom a workspace's owner adds joins at once,
// and hears of it by email when the server sends email: who added them to
// which workspace,
// the owner's note, and a link that opens that workspace — named in the
// address (workspacePath) as the inbox's notice is, so signing in on the way
// lands there and not in the workspace last shown (2026-12-02: the bare
// server address opened the last one). Once per addition, within the
// limits invitations keep and in its turn past them
// (invitation_mail_line.go); an addition made again within a day of its email
// isn't mailed again, and one the person has left before it goes isn't sent.
// Each addition leaves a line in the person's inbox as well
// (workspace_member_added_notices.go).

type storedWorkspaceMemberAddedEmail struct {
	WorkspaceID string `db:"workspace_id"`
	UserID      string `db:"user_id"`
	ActorID     string `db:"actor_id"`
	Language    string `db:"language"`
	Message     string `db:"invite_message"`
	Attempts    int    `db:"mail_attempts"`
	MailError   string `db:"mail_error"`
}

// queueWorkspaceMemberAddedEmail records that the actor added the person,
// with the actor's note, and queues its email when the server sends email.
func queueWorkspaceMemberAddedEmail(app core.App, workspaceID, actorID, memberID, message string, now time.Time) error {
	member, err := app.FindRecordById("users", memberID)
	if err != nil {
		return err
	}
	nowMillis := now.UnixMilli()
	mail := inviteMailStart{Status: "none", At: nowMillis}
	if address := member.Email(); address != "" {
		if mail, err = inviteEmailStart(app, inviteMailAdded, actorID, address, now); err != nil {
			return err
		}
	}
	language, err := serverTextLanguage(app, memberID, nil)
	if err != nil {
		return err
	}
	// Added again within a day of its email, the person isn't mailed again.
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_membership_notifications}}
			([[workspace_id]], [[user_id]], [[kind]], [[created]], [[actor_id]], [[language]], [[invite_message]],
			 [[mail_status]], [[mail_attempts]], [[mail_next_at]], [[mail_error]])
		VALUES ({:workspace}, {:user}, 'member_added', {:now}, {:actor}, {:language}, {:message}, {:status}, 0, {:at}, {:reason})
		ON CONFLICT ([[workspace_id]], [[user_id]], [[kind]]) DO UPDATE SET
			[[actor_id]] = excluded.[[actor_id]], [[language]] = excluded.[[language]],
			[[invite_message]] = excluded.[[invite_message]],
			[[mail_status]] = CASE WHEN [[mail_status]] = 'pending' OR ([[mail_status]] = 'sent' AND MAX([[created]], [[mail_next_at]]) > {:dayAgo})
				THEN [[mail_status]] ELSE excluded.[[mail_status]] END,
			[[mail_attempts]] = CASE WHEN [[mail_status]] = 'pending' OR ([[mail_status]] = 'sent' AND MAX([[created]], [[mail_next_at]]) > {:dayAgo})
				THEN [[mail_attempts]] ELSE 0 END,
			[[mail_next_at]] = CASE WHEN [[mail_status]] = 'pending' OR ([[mail_status]] = 'sent' AND MAX([[created]], [[mail_next_at]]) > {:dayAgo})
				THEN [[mail_next_at]] ELSE excluded.[[mail_next_at]] END,
			[[mail_error]] = CASE WHEN [[mail_status]] = 'pending' OR ([[mail_status]] = 'sent' AND MAX([[created]], [[mail_next_at]]) > {:dayAgo})
				THEN [[mail_error]] ELSE excluded.[[mail_error]] END,
			[[created]] = CASE WHEN [[mail_status]] = 'pending' OR ([[mail_status]] = 'sent' AND MAX([[created]], [[mail_next_at]]) > {:dayAgo})
				THEN [[created]] ELSE excluded.[[created]] END
	`).Bind(dbx.Params{
		"workspace": workspaceID, "user": memberID, "now": nowMillis, "actor": actorID, "language": language,
		"message": message, "status": mail.Status, "reason": mail.Reason, "at": mail.At, "dayAgo": nowMillis - 24*time.Hour.Milliseconds(),
	}).Execute(); err != nil {
		return err
	}
	if mail.Status == "pending" {
		notifyNotificationEmailRunnerAfterCommit(app)
	}
	// Each addition is a line in the inbox too (workspace_member_added_notices.go).
	return notifyWorkspaceMemberAdded(app, workspaceID, actorID, memberID, now)
}

// nextWorkspaceMemberAddedEmailDue is when the next added email is due, or -1.
func nextWorkspaceMemberAddedEmailDue(ctx context.Context, app core.App) (int64, error) {
	var due int64 = -1
	err := app.DB().NewQuery(`
		SELECT COALESCE(MIN([[mail_next_at]]), -1) FROM {{leafen_workspace_membership_notifications}}
		WHERE [[mail_status]] = 'pending'
	`).WithContext(ctx).Row(&due)
	return due, err
}

// sendDueWorkspaceMemberAddedEmails sends the added emails that are due.
// Only an unsent one is retried, so an uncertain send never repeats.
func sendDueWorkspaceMemberAddedEmails(ctx context.Context, app core.App, now time.Time) error {
	rows := []storedWorkspaceMemberAddedEmail{}
	if err := app.DB().NewQuery(`
		SELECT [[workspace_id]], [[user_id]], [[actor_id]], [[language]], [[invite_message]], [[mail_attempts]],
			COALESCE([[mail_error]], '') AS [[mail_error]]
		FROM {{leafen_workspace_membership_notifications}}
		WHERE [[mail_status]] = 'pending' AND [[mail_next_at]] <= {:now} AND NOT ` + inviteMailWaitingSQL("mail_status", "mail_error") + `
		ORDER BY [[mail_next_at]], [[workspace_id]], [[user_id]] LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{"now": now.UnixMilli(), "limit": pageInviteEmailBatch}).All(&rows); err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	// What became of a mail is written though the server is stopping.
	settling := context.WithoutCancel(ctx)
	settle := func(row storedWorkspaceMemberAddedEmail, status, code string, attempts int, next int64) error {
		_, err := app.DB().NewQuery(`
			UPDATE {{leafen_workspace_membership_notifications}} SET [[mail_status]] = {:status}, [[mail_error]] = {:code},
				[[mail_attempts]] = {:attempts}, [[mail_next_at]] = {:next}
			WHERE [[workspace_id]] = {:workspace} AND [[user_id]] = {:user} AND [[kind]] = 'member_added'
		`).WithContext(settling).Bind(dbx.Params{
			"status": status, "code": code, "attempts": attempts, "next": next, "workspace": row.WorkspaceID, "user": row.UserID,
		}).Execute()
		return err
	}
	ending := func(row storedWorkspaceMemberAddedEmail) error {
		_, err := app.DB().NewQuery(`
			UPDATE {{leafen_workspace_membership_notifications}} SET [[mail_error]] = {:ending}
			WHERE [[workspace_id]] = {:workspace} AND [[user_id]] = {:user} AND [[kind]] = 'member_added'
		`).WithContext(ctx).Bind(dbx.Params{"ending": delivery.MailEnding, "workspace": row.WorkspaceID, "user": row.UserID}).Execute()
		return err
	}
	retry := func(row storedWorkspaceMemberAddedEmail, code string) error {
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
		var memberships int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_workspace_memberships}}
			WHERE [[workspace_id]] = {:workspace} AND [[user_id]] = {:user}`).
			Bind(dbx.Params{"workspace": row.WorkspaceID, "user": row.UserID}).Row(&memberships); err != nil {
			turnErrors = append(turnErrors, err)
			continue
		}
		if memberships == 0 {
			turnErrors = append(turnErrors, settle(row, "skipped", "membership_ended", row.Attempts, 0))
			continue
		}
		// Nor to an account being deleted, deleted or suspended
		// (sendNotificationEmailBatch).
		if active, err := accountMayAct(app, row.UserID); err != nil {
			turnErrors = append(turnErrors, err)
			continue
		} else if !active {
			turnErrors = append(turnErrors, settle(row, "skipped", "recipient_inactive", row.Attempts, 0))
			continue
		}
		if passwordErr != nil {
			turnErrors = append(turnErrors, retry(row, "smtp_settings_unreadable"))
			continue
		}
		recipient, message, err := buildWorkspaceMemberAddedEmail(app, settings, row)
		if errors.Is(err, sql.ErrNoRows) {
			// The person, the actor or the workspace is gone.
			turnErrors = append(turnErrors, settle(row, "skipped", "account_missing", row.Attempts, 0))
			continue
		} else if err != nil {
			turnErrors = append(turnErrors, err)
			continue
		}
		if recipient == "" {
			turnErrors = append(turnErrors, settle(row, "skipped", "address_missing", row.Attempts, 0))
			continue
		}
		outcome, sendErr := sendQueuedSMTP(ctx, settings, password, recipient, message, func() error { return ending(row) })
		switch outcome {
		case smtpDeliveryStopped:
			turnErrors = append(turnErrors, sendErr)
		case smtpDeliveryAccepted:
			turnErrors = append(turnErrors, holdSettleAfterSend(ctx, app, "workspace-added.send", now.Add(emailSettleHold),
				func() error { return settle(row, "sent", "", row.Attempts+1, now.UnixMilli()) }))
		case smtpDeliveryUncertain:
			logNotificationEmailFailure(app, "workspace-added-delivery-uncertain", sendErr)
			turnErrors = append(turnErrors, holdSettleAfterSend(ctx, app, "workspace-added.send", now.Add(emailSettleHold),
				func() error { return settle(row, "failed", delivery.MailUncertain, row.Attempts+1, now.UnixMilli()) }))
		default:
			logNotificationEmailFailure(app, "workspace-added-delivery-failed", sendErr)
			turnErrors = append(turnErrors, retry(row, "delivery_failed"))
		}
	}
	return errors.Join(turnErrors...)
}

// buildWorkspaceMemberAddedEmail writes the email: who added the person to
// which workspace, the note, and the workspace's link when the server has a
// public address.
func buildWorkspaceMemberAddedEmail(app core.App, settings storedAdministratorSettings,
	row storedWorkspaceMemberAddedEmail) (string, []byte, error) {
	member, err := app.FindRecordById("users", row.UserID)
	if err != nil {
		return "", nil, err
	}
	recipient := member.Email()
	if recipient == "" {
		return "", nil, nil
	}
	workspace, err := app.FindRecordById(workspacesCollection, row.WorkspaceID)
	if err != nil {
		return "", nil, err
	}
	actor, err := app.FindRecordById("users", row.ActorID)
	if err != nil {
		return "", nil, err
	}
	name := notificationEmailLine(accountLabel(actor), notificationEmailTitleRunes)
	workspaceName := quotedEmailWorkspaceName(row.Language, notificationEmailLine(workspace.GetString("name"), notificationEmailTitleRunes))
	link := othersLinkOrigin()
	if link != "" {
		// Written in ASCII, as mail programs find a link in plain text: a
		// name in other letters goes percent-encoded, which the app reads the same.
		link += escapeNonASCII(workspacePath(app, row.WorkspaceID, "/"))
	}
	note := strings.ReplaceAll(strings.ReplaceAll(row.Message, "\r\n", "\n"), "\r", "\n")
	if note != "" {
		note = strings.ReplaceAll(note, "\n", "\r\n") + "\r\n\r\n"
	}
	var subject string
	var body strings.Builder
	if row.Language == accountLanguageKo {
		subject = name + "님이 " + workspaceName + "에 회원님을 추가했습니다"
		body.WriteString(nameWithEmail(name, actor.Email(), "") + "님이 리펜의 " + workspaceName +
			"에 회원님을 멤버로 추가했습니다.\r\n\r\n")
		body.WriteString(note)
		if link != "" {
			body.WriteString("이 링크에서 워크스페이스가 열립니다:\r\n" + link + "\r\n")
		} else {
			body.WriteString("리펜을 열면 워크스페이스 목록에 있습니다.\r\n")
		}
		body.WriteString("\r\n--\r\n이 메일은 회원님이 워크스페이스에 추가되어 보냈습니다.\r\n")
	} else {
		subject = name + " added you to " + workspaceName
		body.WriteString(nameWithEmail(name, actor.Email(), " ") + " added you to " + workspaceName +
			" on Leafen as a member.\r\n\r\n")
		body.WriteString(note)
		if link != "" {
			body.WriteString("This link opens the workspace:\r\n" + link + "\r\n")
		} else {
			body.WriteString("Open Leafen to find it in your workspaces.\r\n")
		}
		body.WriteString("\r\n--\r\nYou’re getting this email because you were added to a workspace.\r\n")
	}
	open := delivery.MailAction{}
	if link != "" {
		open = delivery.MailAction{Label: "Open workspace", URL: link}
		if row.Language == accountLanguageKo {
			open.Label = "워크스페이스 열기"
		}
	}
	return recipient, writeLeafenMail(settings, recipient, delivery.Mail{
		Subject: subject, Language: row.Language, Plain: body.String(), Origin: othersLinkOrigin(), Action: open,
	}), nil
}
