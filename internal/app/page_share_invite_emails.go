package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// An address a page is shared with that no account has verified is invited
// by email when the server can send email, as someone invited expects:
// once for the share, retried a few times, and within limits per
// inviter and per address so the server can't be used to mail anyone at
// will — limits workspace invitations share. One past them waits its turn
// (invitation_mail_line.go), and the share window says so.
// A share taken back, or an address an account verifies meanwhile, is no
// longer mailed.
// The share window says on the address's line what became of its mail —
// gone, failed, or waiting its turn. A try, or a turn of the line, that
// changes that after the share's answer and its notices tells the open
// screens of the page's workspace as a change of its sharing does
// (page_sharing_follow.go), so an open share window says so within about a
// second rather than at its next opening (2026-12-15: a mail server that
// took five seconds to fail left the line saying the mail went).

const (
	pageInviteEmailMaxAttempts = 5
	pageInviteEmailBatch       = 16
)

type storedPageInviteEmail struct {
	ID             string `db:"id"`
	ShareID        string `db:"share_id"`
	WorkspaceID    string `db:"workspace_id"`
	PageID         string `db:"page_id"`
	InviterID      string `db:"inviter_id"`
	RecipientEmail string `db:"recipient_email"`
	Language       string `db:"language"`
	Attempts       int    `db:"attempts"`
	ErrorCode      string `db:"error_code"`
}

// pageInviteMailFailedSQL is a page invitation whose mail its share window
// says didn't go (populatePublicMutationOwnPermissions), of the row whose
// columns are named: failed, every try or the last one so far, or not tried
// as the server sends no mail or its data came back from a backup. One waiting its turn is told apart before it
// (inviteMailWaitingSQL), and one on its way hasn't failed.
// pageInviteMailFailed says the same of a row's values.
func pageInviteMailFailedSQL(status, code string) string {
	status, code = "[["+status+"]]", "[["+code+"]]"
	return "(" + status + " = 'failed' OR (" + status + " = 'pending' AND " + code + " NOT IN ('', '" + delivery.MailEnding + "'))" +
		" OR (" + status + " = 'skipped' AND " + code + " IN ('email_unavailable', '" + restoredUnsent + "')))"
}

func pageInviteMailFailed(status, code string) bool {
	return status == "failed" || status == "pending" && code != "" && code != delivery.MailEnding ||
		status == "skipped" && inviteMailUntried(code)
}

// queuePageInviteEmail queues the invitation email for an address no
// account has verified, in its turn where the limits hold it back; one its
// inviter's full line doesn't take is kept as skipped.
func queuePageInviteEmail(ctx context.Context, app core.App, workspaceID, pageID, inviterID, email, shareID string, now time.Time) error {
	recipient := normalizePageShareEmail(email)
	nowMillis := now.UnixMilli()
	mail, err := inviteEmailStart(app, inviteMailPage, inviterID, recipient, now)
	if err != nil || mail.Status == "none" && mail.Reason == "" {
		return err
	}
	if mail.Status == "none" {
		mail.Status, mail.At = "skipped", 0
	}
	language, err := serverTextLanguageIn(ctx, app, inviterID)
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte("page-invite-email\x00" + shareID))
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_page_invite_emails}}
			([[id]], [[share_id]], [[workspace_id]], [[page_id]], [[inviter_id]], [[recipient_email]], [[language]],
			 [[status]], [[attempts]], [[next_attempt_at]], [[error_code]], [[created_at]], [[updated_at]])
		VALUES ({:id}, {:shareId}, {:workspaceId}, {:pageId}, {:inviter}, {:recipient}, {:language},
			{:status}, 0, {:due}, {:reason}, {:now}, {:now})
		ON CONFLICT ([[share_id]]) DO NOTHING
	`).Bind(dbx.Params{
		"id": hex.EncodeToString(digest[:16]), "shareId": shareID, "workspaceId": workspaceID, "pageId": pageID,
		"inviter": inviterID, "recipient": recipient, "language": language, "status": mail.Status, "reason": mail.Reason,
		"due": mail.At, "now": nowMillis,
	}).Execute(); err != nil {
		return err
	}
	if mail.Status == "pending" {
		notifyNotificationEmailRunnerAfterCommit(app)
	}
	return nil
}

// nextPageInviteEmailDue is when the next queued invitation is due, or -1.
func nextPageInviteEmailDue(ctx context.Context, app core.App) (int64, error) {
	var due int64 = -1
	err := app.DB().NewQuery(`
		SELECT COALESCE(MIN([[next_attempt_at]]), -1) FROM {{leafen_page_invite_emails}} WHERE [[status]] = 'pending'
	`).WithContext(ctx).Row(&due)
	return due, err
}

// pruneSettledPageInviteEmails forgets invitations settled long enough ago
// that no limit counts them.
func pruneSettledPageInviteEmails(ctx context.Context, app core.App, now time.Time) error {
	_, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_page_invite_emails}}
		WHERE [[rowid]] IN (
			SELECT [[rowid]] FROM {{leafen_page_invite_emails}}
			WHERE [[status]] != 'pending' AND [[updated_at]] < {:before}
			ORDER BY [[updated_at]], [[id]] LIMIT {:limit}
		)
	`).WithContext(ctx).Bind(dbx.Params{
		"before": now.Add(-notificationEmailRetention).UnixMilli(), "limit": notificationEmailCleanupLimit,
	}).Execute()
	return err
}

// sendDuePageInviteEmails sends the invitations that are due. Only an unsent
// invitation is retried, so an uncertain send never repeats.
func sendDuePageInviteEmails(ctx context.Context, app core.App, now time.Time) error {
	if err := pruneSettledPageInviteEmails(ctx, app, now); err != nil {
		return err
	}
	rows := []storedPageInviteEmail{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[share_id]], [[workspace_id]], [[page_id]], [[inviter_id]], [[recipient_email]],
			[[language]], [[attempts]], [[error_code]]
		FROM {{leafen_page_invite_emails}}
		WHERE [[status]] = 'pending' AND [[next_attempt_at]] <= {:now} AND NOT ` + inviteMailWaitingSQL("status", "error_code") + `
		ORDER BY [[next_attempt_at]], [[id]] LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{"now": now.UnixMilli(), "limit": pageInviteEmailBatch}).All(&rows); err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	// What became of a mail is written though the server is stopping.
	settling := context.WithoutCancel(ctx)
	// Every row here is pending, and its line says the mail failed where an earlier try did.
	settle := func(row storedPageInviteEmail, status, code string, attempts int, next int64) error {
		_, err := app.DB().NewQuery(`
			UPDATE {{leafen_page_invite_emails}} SET [[status]] = {:status}, [[error_code]] = {:code},
				[[attempts]] = {:attempts}, [[next_attempt_at]] = {:next}, [[updated_at]] = {:now}
			WHERE [[id]] = {:id}
		`).WithContext(settling).Bind(dbx.Params{
			"status": status, "code": code, "attempts": attempts, "next": next, "now": now.UnixMilli(), "id": row.ID,
		}).Execute()
		if err == nil && pageInviteMailFailed(status, code) != pageInviteMailFailed("pending", row.ErrorCode) {
			notePageSharingChangedAfterCommit(app, row.WorkspaceID)
		}
		return err
	}
	ending := func(row storedPageInviteEmail) error {
		_, err := app.DB().NewQuery(`UPDATE {{leafen_page_invite_emails}} SET [[error_code]] = {:ending} WHERE [[id]] = {:id}`).
			WithContext(ctx).Bind(dbx.Params{"ending": delivery.MailEnding, "id": row.ID}).Execute()
		return err
	}
	retry := func(row storedPageInviteEmail, code string) error {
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
		if row.ErrorCode == delivery.MailEnding {
			turnErrors = append(turnErrors, settle(row, "failed", delivery.MailUncertain, row.Attempts+1, now.UnixMilli()))
			continue
		}
		if !configured {
			turnErrors = append(turnErrors, settle(row, "skipped", "email_unavailable", row.Attempts, 0))
			continue
		}
		skip, err := pageInviteEmailSkip(app, row)
		if err != nil {
			turnErrors = append(turnErrors, err)
			continue
		}
		if skip != "" {
			turnErrors = append(turnErrors, settle(row, "skipped", skip, row.Attempts, 0))
			continue
		}
		if passwordErr != nil {
			turnErrors = append(turnErrors, retry(row, "smtp_settings_unreadable"))
			continue
		}
		message, err := buildPageInviteEmail(app, settings, row)
		if err != nil {
			turnErrors = append(turnErrors, err)
			continue
		}
		outcome, sendErr := sendQueuedSMTP(ctx, settings, password, row.RecipientEmail, message, func() error { return ending(row) })
		switch outcome {
		case smtpDeliveryStopped:
			turnErrors = append(turnErrors, sendErr)
		case smtpDeliveryAccepted:
			turnErrors = append(turnErrors, holdSettleAfterSend(ctx, app, "page-invite.send", now.Add(emailSettleHold),
				func() error { return settle(row, "sent", "", row.Attempts+1, now.UnixMilli()) }))
		case smtpDeliveryUncertain:
			logNotificationEmailFailure(app, "invite-delivery-uncertain", sendErr)
			turnErrors = append(turnErrors, holdSettleAfterSend(ctx, app, "page-invite.send", now.Add(emailSettleHold),
				func() error { return settle(row, "failed", delivery.MailUncertain, row.Attempts+1, now.UnixMilli()) }))
		default:
			logNotificationEmailFailure(app, "invite-delivery-failed", sendErr)
			turnErrors = append(turnErrors, retry(row, "delivery_failed"))
		}
	}
	return errors.Join(turnErrors...)
}

// pageInviteEmailSkip names why an invitation no longer goes out, or "".
func pageInviteEmailSkip(app core.App, row storedPageInviteEmail) (string, error) {
	var shares int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_page_permissions}} WHERE [[id]] = {:id} AND [[principal_type]] = 'email'`).
		Bind(dbx.Params{"id": row.ShareID}).Row(&shares); err != nil {
		return "", err
	}
	if shares == 0 {
		return "share_removed", nil
	}
	account, err := pageShareEmailAccount(app, row.WorkspaceID, row.RecipientEmail)
	if err != nil {
		return "", err
	}
	if account != "" {
		return "account_exists", nil
	}
	return "", nil
}

// buildPageInviteEmail writes the invitation: who invited the address to
// which page of which workspace, and the page's address when the server has
// one, where signing up with the address opens it.
func buildPageInviteEmail(app core.App, settings storedAdministratorSettings, row storedPageInviteEmail) ([]byte, error) {
	page, err := app.FindRecordById(pagesCollection, row.PageID)
	if err != nil {
		return nil, err
	}
	workspace, err := app.FindRecordById(workspacesCollection, row.WorkspaceID)
	if err != nil {
		return nil, err
	}
	inviter, err := app.FindRecordById("users", row.InviterID)
	if err != nil {
		return nil, err
	}
	// An untitled page is called by its kind, a full-page database "새
	// 데이터베이스", as the app and the notice emails call it.
	plainTitle := notificationEmailLine(inviteeTitle(app, page.Id, page.GetString("title"), row.Language), notificationEmailTitleRunes)
	if plainTitle == "" {
		kind, err := pageNameKindOf(app, func() searchMentionCloser { return everyMentionClosed() }, page)
		if err != nil {
			return nil, err
		}
		plainTitle = untitledNotificationPageTitleOf(row.Language, kind)
	}
	title := quotedEmailTitle(row.Language, plainTitle)
	name := notificationEmailLine(accountLabel(inviter), notificationEmailTitleRunes)
	workspaceName := quotedEmailWorkspaceName(row.Language, notificationEmailLine(workspace.GetString("name"), notificationEmailTitleRunes))
	link := ""
	if origin := othersLinkOrigin(); origin != "" {
		target, err := pageNotificationTarget(app, row.PageID)
		if err != nil {
			return nil, err
		}
		if target == "" {
			target = pagePathPrefix + url.PathEscape(row.PageID)
		}
		link = origin + pagesAddressOf(target)
		// With the mark that proves the address it came to (invitation_mail_mark.go).
		token, err := signupInvitationToken(app, signupInvitationPage, row.ShareID)
		if err == nil && token != "" {
			token, err = mailedInvitationCode(app, token)
		}
		if err != nil {
			return nil, err
		}
		if token != "" {
			link += "#invitation=" + token
		}
	}
	var inviteMessage string
	if err := app.DB().NewQuery(`SELECT [[invite_message]] FROM {{leafen_page_permissions}} WHERE [[id]]={:id}`).Bind(dbx.Params{"id": row.ShareID}).Row(&inviteMessage); err != nil {
		return nil, err
	}
	inviteMessage = strings.ReplaceAll(strings.ReplaceAll(inviteMessage, "\r\n", "\n"), "\r", "\n")
	var subject string
	var body strings.Builder
	if row.Language == accountLanguageKo {
		subject = name + "님이 " + title + " 페이지에 회원님을 초대했습니다"
		body.WriteString(nameWithEmail(name, inviter.Email(), "") + "님이 리펜의 " + workspaceName + "에 있는 " + title +
			" 페이지에 회원님을 초대했습니다.\r\n\r\n")
		if inviteMessage != "" {
			body.WriteString(strings.ReplaceAll(inviteMessage, "\n", "\r\n") + "\r\n\r\n")
		}
		body.WriteString("이 주소(" + row.RecipientEmail + ")로 가입하면 페이지를 볼 수 있습니다.\r\n")
		body.WriteString(delivery.InvitationLinkLine(row.Language, link))
		body.WriteString("\r\n--\r\n이 초대를 기대하지 않았다면 이 메일은 무시해도 됩니다.\r\n")
	} else {
		subject = name + " invited you to " + title
		body.WriteString(nameWithEmail(name, inviter.Email(), " ") + " invited you to " + title + " in " + workspaceName +
			" on Leafen.\r\n\r\n")
		if inviteMessage != "" {
			body.WriteString(strings.ReplaceAll(inviteMessage, "\n", "\r\n") + "\r\n\r\n")
		}
		body.WriteString("Sign up with this address (" + row.RecipientEmail + ") to open the page.\r\n")
		body.WriteString(delivery.InvitationLinkLine(row.Language, link))
		body.WriteString("\r\n--\r\nIf you didn’t expect this invitation, you can ignore this email.\r\n")
	}
	workspaceLabel, workspaceIcon, people, err := invitationMailWorkspace(app, workspace, row.Language)
	if err != nil {
		return nil, err
	}
	sentence := name + " invited you to " + plainTitle + "."
	if row.Language == accountLanguageKo {
		sentence = name + "님이 " + plainTitle + " 페이지에 회원님을 초대했습니다."
	}
	return writeLeafenMail(settings, row.RecipientEmail, delivery.Mail{
		Subject: subject, Language: row.Language, Plain: body.String(), Origin: othersLinkOrigin(), Narrow: true,
		Body: invitationMailBody(invitationMailPage{
			Language: row.Language, Inviter: name, InviterEmail: strings.TrimSpace(inviter.Email()), Sentence: sentence,
			Name: plainTitle, Link: link, Nowhere: strings.TrimSpace(delivery.InvitationLinkLine(row.Language, "")), Note: inviteMessage,
			Address:   invitationMailAddressLine(row.Language, row.RecipientEmail, false),
			Workspace: workspaceLabel, WorkIcon: workspaceIcon, WorkPeople: people,
		}),
	}), nil
}
